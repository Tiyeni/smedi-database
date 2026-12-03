package opportunities

import (
	"fmt"
	"smedi-sme-db/app/auth"
	inertiaHelper "smedi-sme-db/app/http/inertia"
	"smedi-sme-db/app/models"
	"smedi-sme-db/app/services"
	"time"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
)

// OpportunitiesPageController handles the opportunities page for SME users
type OpportunitiesPageController struct {
	smeService       *services.SmeService
	dashboardService *services.DashboardService
}

// NewOpportunitiesPageController creates a new opportunities page controller
func NewOpportunitiesPageController() *OpportunitiesPageController {
	return &OpportunitiesPageController{
		smeService:       services.NewSmeService(),
		dashboardService: services.NewDashboardService(),
	}
}

// OpportunityItem represents a simplified procurement notice for display
type OpportunityItem struct {
	ID                     uint     `json:"id"`
	RefNo                  string   `json:"ref_no"`
	Organization           string   `json:"organization"`
	ProcuredBy             string   `json:"procured_by"`
	ProcurementType        string   `json:"procurement_type"`
	MarketApproach         string   `json:"market_approach"`
	Invitation             string   `json:"invitation"`
	Details                string   `json:"details"`
	ApplicationDetails     string   `json:"application_details"`
	OpenDate               string   `json:"open_date"`
	CloseDate              string   `json:"close_date"`
	MinimumQualifyingScore int      `json:"minimum_qualifying_score"`
	Classification         []string `json:"classification"`
	QualifyingDistricts    []string `json:"qualifying_districts"`
	IsOpen                 bool     `json:"is_open"`
	DaysRemaining          int      `json:"days_remaining"`
	HasShownInterest       bool     `json:"has_shown_interest"`
	InterestedCount        int      `json:"interested_count"`
}

// Index renders the opportunities page
func (c *OpportunitiesPageController) Index(ctx http.Context) http.Response {
	// Get the authenticated user
	user := auth.GetPermissionHelper().GetAuthenticatedUser(ctx)
	if user == nil {
		return ctx.Response().Redirect(http.StatusFound, "/login")
	}

	// Get user's linked SME
	sme, err := c.smeService.GetSmeByUserEmail(user.Email)
	if err != nil || sme == nil {
		return inertiaHelper.Render(ctx, "Opportunities/Index", map[string]interface{}{
			"upcomingOpportunities": []OpportunityItem{},
			"pastOpportunities":     []OpportunityItem{},
			"formalisationScore":    0,
			"userName":              user.Name,
			"smeName":               "",
			"error":                 "No MSME linked to your account",
			"calendarEvents":        c.dashboardService.GetEventsForDistrict(""),
		})
	}

	// Get formalisation score
	formalisation, _ := c.smeService.GetBusinessFormalisation(sme.ID)
	formalisationScore := 0
	if formalisation != nil {
		formalisationScore = formalisation.FormalisationScore
	}

	// Get district for filtering
	district := ""
	if sme.District != nil {
		district = *sme.District
	}

	// Fetch opportunities where minimum_qualifying_score <= formalisation_score and is_published = true
	var allOpportunities []models.ProcurementNotice
	query := facades.Orm().Query().
		Where("is_published = ?", true).
		Where("minimum_qualifying_score <= ?", formalisationScore).
		Order("close_date DESC")

	if err := query.Find(&allOpportunities); err != nil {
		facades.Log().Error("Error fetching opportunities", map[string]interface{}{
			"error": err.Error(),
		})
	}

	now := time.Now()
	upcomingOpportunities := make([]OpportunityItem, 0)
	pastOpportunities := make([]OpportunityItem, 0)

	for _, opp := range allOpportunities {
		closeDate := opp.CloseDate.StdTime()
		openDate := opp.OpenDate.StdTime()
		isOpen := closeDate.After(now) && openDate.Before(now)
		daysRemaining := 0
		if closeDate.After(now) {
			daysRemaining = int(closeDate.Sub(now).Hours() / 24)
		}

		// Check if district qualifies (if qualifying_districts is empty, all districts qualify)
		qualifies := true
		if len(opp.QualifyingDistricts) > 0 && district != "" {
			qualifies = false
			for _, d := range opp.QualifyingDistricts {
				if d == district {
					qualifies = true
					break
				}
			}
		}

		if !qualifies {
			continue
		}

		// Check if this SME has shown interest
		hasShownInterest := false
		smeIdentifier := sme.UsmeNumber // Use USME number as identifier
		if smeIdentifier == "" {
			smeIdentifier = fmt.Sprintf("%d", sme.ID) // Fallback to ID if no USME number
		}
		for _, interestedSme := range opp.InterestedSmes {
			if interestedSme == smeIdentifier {
				hasShownInterest = true
				break
			}
		}

		item := OpportunityItem{
			ID:                     opp.ID,
			RefNo:                  opp.RefNo,
			Organization:           opp.Organization,
			ProcuredBy:             opp.ProcuredBy,
			ProcurementType:        opp.ProcurementType,
			MarketApproach:         opp.MarketApproach,
			Invitation:             opp.Invitation,
			Details:                opp.Details,
			ApplicationDetails:     opp.ApplicationDetails,
			OpenDate:               opp.OpenDate.ToDateString(),
			CloseDate:              opp.CloseDate.ToDateString(),
			MinimumQualifyingScore: opp.MinimumQualifyingScore,
			Classification:         opp.Classification,
			QualifyingDistricts:    opp.QualifyingDistricts,
			IsOpen:                 isOpen,
			DaysRemaining:          daysRemaining,
			HasShownInterest:       hasShownInterest,
			InterestedCount:        len(opp.InterestedSmes),
		}

		if closeDate.After(now) {
			upcomingOpportunities = append(upcomingOpportunities, item)
		} else {
			pastOpportunities = append(pastOpportunities, item)
		}
	}

	// Get calendar events for the sidebar
	calendarEvents := c.dashboardService.GetEventsForDistrictWithAttendance(district, sme.ID)

	return inertiaHelper.Render(ctx, "Opportunities/Index", map[string]interface{}{
		"upcomingOpportunities": upcomingOpportunities,
		"pastOpportunities":     pastOpportunities,
		"formalisationScore":    formalisationScore,
		"userName":              user.Name,
		"smeName":               sme.Name,
		"usmeNumber":            sme.UsmeNumber,
		"classification":        sme.Classification,
		"district":              district,
		"calendarEvents":        calendarEvents,
		"smeId":                 sme.ID,
	})
}

// ShowInterest allows an SME to show interest in a procurement opportunity
func (c *OpportunitiesPageController) ShowInterest(ctx http.Context) http.Response {
	opportunityID := ctx.Request().RouteInt("id")
	if opportunityID == 0 {
		return ctx.Response().Status(400).Json(map[string]interface{}{
			"error": "Invalid opportunity ID",
		})
	}

	// Get the authenticated user
	user := auth.GetPermissionHelper().GetAuthenticatedUser(ctx)
	if user == nil {
		return ctx.Response().Status(401).Json(map[string]interface{}{
			"error": "Unauthorized",
		})
	}

	// Get user's linked SME
	sme, err := c.smeService.GetSmeByUserEmail(user.Email)
	if err != nil || sme == nil {
		return ctx.Response().Status(400).Json(map[string]interface{}{
			"error": "No MSME linked to your account",
		})
	}

	// Get the opportunity
	var opportunity models.ProcurementNotice
	if err := facades.Orm().Query().Where("id = ?", opportunityID).First(&opportunity); err != nil {
		return ctx.Response().Status(404).Json(map[string]interface{}{
			"error": "Opportunity not found",
		})
	}

	// The MSME must be eligible: same rules as the opportunities list.
	if reason := c.interestIneligibility(&opportunity, sme); reason != "" {
		return ctx.Response().Status(403).Json(map[string]interface{}{
			"error": reason,
		})
	}

	added, count, err := services.AddProcurementInterest(opportunity.ID, smeInterestIdentifier(sme))
	if err != nil {
		facades.Log().Error("Error updating opportunity interest", map[string]interface{}{
			"error":          err.Error(),
			"opportunity_id": opportunityID,
			"sme_id":         sme.ID,
		})
		return ctx.Response().Status(500).Json(map[string]interface{}{
			"error": "Failed to show interest",
		})
	}

	message := "Interest shown successfully"
	if !added {
		message = "Already showing interest"
	}
	return ctx.Response().Status(200).Json(map[string]interface{}{
		"message":            message,
		"has_shown_interest": true,
		"interested_count":   count,
	})
}

// WithdrawInterest allows an SME to withdraw interest from a procurement opportunity
func (c *OpportunitiesPageController) WithdrawInterest(ctx http.Context) http.Response {
	opportunityID := ctx.Request().RouteInt("id")
	if opportunityID == 0 {
		return ctx.Response().Status(400).Json(map[string]interface{}{
			"error": "Invalid opportunity ID",
		})
	}

	// Get the authenticated user
	user := auth.GetPermissionHelper().GetAuthenticatedUser(ctx)
	if user == nil {
		return ctx.Response().Status(401).Json(map[string]interface{}{
			"error": "Unauthorized",
		})
	}

	// Get user's linked SME
	sme, err := c.smeService.GetSmeByUserEmail(user.Email)
	if err != nil || sme == nil {
		return ctx.Response().Status(400).Json(map[string]interface{}{
			"error": "No MSME linked to your account",
		})
	}

	// Get the opportunity
	var opportunity models.ProcurementNotice
	if err := facades.Orm().Query().Where("id = ?", opportunityID).First(&opportunity); err != nil {
		return ctx.Response().Status(404).Json(map[string]interface{}{
			"error": "Opportunity not found",
		})
	}

	count, err := services.RemoveProcurementInterest(opportunity.ID, smeInterestIdentifier(sme))
	if err != nil {
		facades.Log().Error("Error updating opportunity interest", map[string]interface{}{
			"error":          err.Error(),
			"opportunity_id": opportunityID,
			"sme_id":         sme.ID,
		})
		return ctx.Response().Status(500).Json(map[string]interface{}{
			"error": "Failed to withdraw interest",
		})
	}

	return ctx.Response().Status(200).Json(map[string]interface{}{
		"message":            "Interest withdrawn successfully",
		"has_shown_interest": false,
		"interested_count":   count,
	})
}

// smeInterestIdentifier is the value stored in procurement_notices.interested_smes for an MSME.
func smeInterestIdentifier(sme *models.Sme) string {
	if sme.UsmeNumber != "" {
		return sme.UsmeNumber
	}
	return fmt.Sprintf("%d", sme.ID)
}

// interestIneligibility returns why the MSME may not show interest in the opportunity, or ""
// if it may. Mirrors the filtering in Index: published, currently open, minimum formalisation
// score met, and the MSME's district qualifies.
func (c *OpportunitiesPageController) interestIneligibility(opp *models.ProcurementNotice, sme *models.Sme) string {
	if !opp.IsPublished {
		return "Opportunity not found"
	}
	now := time.Now()
	if !(opp.CloseDate.StdTime().After(now) && opp.OpenDate.StdTime().Before(now)) {
		return "This opportunity is not open"
	}

	score := 0
	if formalisation, _ := c.smeService.GetBusinessFormalisation(sme.ID); formalisation != nil {
		score = formalisation.FormalisationScore
	}
	if score < opp.MinimumQualifyingScore {
		return "Your formalisation score does not meet this opportunity's minimum"
	}

	if len(opp.QualifyingDistricts) > 0 && sme.District != nil && *sme.District != "" {
		for _, d := range opp.QualifyingDistricts {
			if d == *sme.District {
				return ""
			}
		}
		return "Your district does not qualify for this opportunity"
	}
	return ""
}
