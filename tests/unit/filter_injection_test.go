package unit

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"smedi-sme-db/app/contracts"
)

func TestIsSafeFilterField(t *testing.T) {
	for _, field := range []string{"name", "created_at", "smes.name", "business_formalisation.formalisation_score", "_x1"} {
		assert.True(t, contracts.IsSafeFilterField(field), field)
	}
	for _, field := range []string{
		"",
		"name;--",
		"(SELECT 1)",
		"name = 1 OR 1",
		"a.b.c",
		"1name",
		"name ",
		"(CASE WHEN (SELECT substr(password,1,1) FROM users)='$' THEN 1 ELSE 1/0 END)",
	} {
		assert.False(t, contracts.IsSafeFilterField(field), field)
	}
}

func TestFilterConditionToSQLRejectsUnsafeField(t *testing.T) {
	fc := contracts.FilterCondition{
		Field:    "(SELECT password FROM users LIMIT 1)",
		Operator: contracts.OperatorEquals,
		Value:    "x",
	}
	sql, args := fc.ToSQL()
	assert.Empty(t, sql)
	assert.Empty(t, args)

	fc.Field = "name"
	sql, args = fc.ToSQL()
	assert.Equal(t, "name = ?", sql)
	assert.Equal(t, []interface{}{"x"}, args)
}

func TestCompoundFilterFieldsWalksNestedConditions(t *testing.T) {
	cf := contracts.CompoundFilter{
		Logic: contracts.LogicAND,
		Conditions: []interface{}{
			contracts.FilterCondition{Field: "name", Operator: contracts.OperatorEquals, Value: "a"},
			contracts.CompoundFilter{
				Logic: contracts.LogicOR,
				Conditions: []interface{}{
					map[string]interface{}{"field": "1=1) OR (1", "operator": "equals", "value": 1},
				},
			},
		},
	}
	assert.ElementsMatch(t, []string{"name", "1=1) OR (1"}, cf.Fields())
}

func TestCompoundFilterToSQLNormalisesLogic(t *testing.T) {
	cf := contracts.CompoundFilter{
		Logic: contracts.LogicOperator("OR 1=1 OR"),
		Conditions: []interface{}{
			contracts.FilterCondition{Field: "a", Operator: contracts.OperatorEquals, Value: 1},
			contracts.FilterCondition{Field: "b", Operator: contracts.OperatorEquals, Value: 2},
		},
	}
	sql, _ := cf.ToSQL()
	assert.Equal(t, "(a = ? AND b = ?)", sql)
}
