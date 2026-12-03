package services

import (
	"fmt"

	"github.com/goravel/framework/facades"
)

// jsonArrayElementType is the SQL type of the values stored in a JSON array column.
type jsonArrayElementType string

const (
	jsonArrayText jsonArrayElementType = "text"
	jsonArrayInt  jsonArrayElementType = "int"
)

// addToJSONArray atomically appends value to a JSON array column unless it is already present.
// It returns true if the value was added. Doing this in one UPDATE avoids lost updates when two
// users join at the same time (the previous read-modify-write overwrote each other).
//
// table and column must be trusted identifiers (never user input).
func addToJSONArray(table, column string, id uint, value interface{}, elemType jsonArrayElementType) (bool, error) {
	sql := fmt.Sprintf(
		`UPDATE %[1]s SET %[2]s = (COALESCE(%[2]s::jsonb, '[]'::jsonb) || jsonb_build_array(?::%[3]s))::json
		 WHERE id = ? AND NOT (COALESCE(%[2]s::jsonb, '[]'::jsonb) @> jsonb_build_array(?::%[3]s))`,
		table, column, elemType,
	)
	result, err := facades.Orm().Query().Exec(sql, value, id, value)
	if err != nil {
		return false, err
	}
	return result.RowsAffected > 0, nil
}

// removeFromJSONArray atomically removes every occurrence of value from a JSON array column.
// It returns true if the value was present.
//
// table and column must be trusted identifiers (never user input).
func removeFromJSONArray(table, column string, id uint, value interface{}, elemType jsonArrayElementType) (bool, error) {
	sql := fmt.Sprintf(
		`UPDATE %[1]s SET %[2]s = COALESCE(
		    (SELECT json_agg(e) FROM jsonb_array_elements(%[2]s::jsonb) e WHERE e <> to_jsonb(?::%[3]s)),
		    '[]'::json)
		 WHERE id = ? AND COALESCE(%[2]s::jsonb, '[]'::jsonb) @> jsonb_build_array(?::%[3]s)`,
		table, column, elemType,
	)
	result, err := facades.Orm().Query().Exec(sql, value, id, value)
	if err != nil {
		return false, err
	}
	return result.RowsAffected > 0, nil
}

// jsonArrayLength returns the number of elements in a JSON array column.
func jsonArrayLength(table, column string, id uint) int {
	var row struct {
		Count int `gorm:"column:count"`
	}
	sql := fmt.Sprintf(`SELECT COALESCE(json_array_length(%[2]s), 0) AS count FROM %[1]s WHERE id = ?`, table, column)
	if err := facades.Orm().Query().Raw(sql, id).Scan(&row); err != nil {
		return 0
	}
	return row.Count
}

// AddProcurementInterest records that an MSME is interested in a procurement notice.
func AddProcurementInterest(noticeID uint, smeIdentifier string) (added bool, count int, err error) {
	added, err = addToJSONArray("procurement_notices", "interested_smes", noticeID, smeIdentifier, jsonArrayText)
	if err != nil {
		return false, 0, err
	}
	return added, jsonArrayLength("procurement_notices", "interested_smes", noticeID), nil
}

// RemoveProcurementInterest withdraws an MSME's interest in a procurement notice.
func RemoveProcurementInterest(noticeID uint, smeIdentifier string) (count int, err error) {
	if _, err = removeFromJSONArray("procurement_notices", "interested_smes", noticeID, smeIdentifier, jsonArrayText); err != nil {
		return 0, err
	}
	return jsonArrayLength("procurement_notices", "interested_smes", noticeID), nil
}
