package connector

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/hasura/ndc-elasticsearch/types"
	"github.com/hasura/ndc-sdk-go/v2/schema"
	"github.com/stretchr/testify/assert"
)

// nullLiteralTestState loads the payments fixture configuration, which has a
// keyword field (payments.payment_status), a text field with a keyword
// sub-field (customers.name) and a nested field (user_behavior.actions).
func nullLiteralTestState(t *testing.T) *types.State {
	t.Helper()
	configurationB, err := os.ReadFile(filepath.Join("../testdata/unit_tests/query_tests", "payments", "configuration.json"))
	assert.NoError(t, err)
	var configuration types.Configuration
	assert.NoError(t, json.Unmarshal(configurationB, &configuration))
	state := &types.State{
		SupportedSortFields:      make(map[string]interface{}),
		SupportedAggregateFields: make(map[string]interface{}),
		SupportedFilterFields:    make(map[string]interface{}),
		ElasticsearchInfo:        make(map[string]interface{}),
		NestedFields:             make(map[string]interface{}),
		Configuration:            &configuration,
	}
	ParseConfigurationToSchema(state.Configuration, state)
	return state
}

func comparison(column string, operator string, value string) string {
	return `{"type": "binary_comparison_operator", "column": {"type": "column", "name": "` + column + `", "path": []},
		"operator": "` + operator + `", "value": {"type": "scalar", "value": ` + value + `}}`
}

func TestNullLiteralComparison(t *testing.T) {
	isNullPaymentStatus := `{"bool": {"must_not": {"exists": {"field": "payment_status"}}}}`
	tests := []struct {
		name       string
		collection string
		expression string
		want       string
	}{
		{
			name:       "term null matches missing or null",
			collection: "payments",
			expression: comparison("payment_status", "term", "null"),
			want:       isNullPaymentStatus,
		},
		{
			name:       "match null matches missing or null",
			collection: "payments",
			expression: comparison("payment_status", "match", "null"),
			want:       isNullPaymentStatus,
		},
		{
			name:       "match_phrase null matches missing or null",
			collection: "payments",
			expression: comparison("payment_status", "match_phrase", "null"),
			want:       isNullPaymentStatus,
		},
		{
			name:       "term null on a text field checks the field, not its keyword sub-field",
			collection: "customers",
			expression: comparison("name", "term", "null"),
			want:       `{"bool": {"must_not": {"exists": {"field": "name"}}}}`,
		},
		{
			name:       "not term null matches documents that have a value",
			collection: "payments",
			expression: `{"type": "not", "expression": ` + comparison("payment_status", "term", "null") + `}`,
			want:       `{"bool": {"must_not": ` + isNullPaymentStatus + `}}`,
		},
		{
			name:       "terms with values and null matches the values or missing or null",
			collection: "payments",
			expression: comparison("payment_status", "terms", `["paid", null]`),
			want: `{"bool": {"should": [
				{"terms": {"payment_status": ["paid"]}},
				` + isNullPaymentStatus + `
			]}}`,
		},
		{
			name:       "terms with only null matches missing or null",
			collection: "payments",
			expression: comparison("payment_status", "terms", `[null]`),
			want:       isNullPaymentStatus,
		},
		{
			name:       "terms null matches nothing",
			collection: "payments",
			expression: comparison("payment_status", "terms", "null"),
			want:       `{"match_none": {}}`,
		},
		{
			name:       "prefix null matches nothing",
			collection: "payments",
			expression: comparison("payment_status", "prefix", "null"),
			want:       `{"match_none": {}}`,
		},
		{
			name:       "range null matches nothing",
			collection: "payments",
			expression: comparison("payment_status", "range", "null"),
			want:       `{"match_none": {}}`,
		},
		{
			name:       "term null on a nested field is checked inside the nested query",
			collection: "user_behavior",
			expression: `{"type": "exists", "in_collection": {"type": "nested_collection", "column_name": "actions", "arguments": {}},
				"predicate": ` + comparison("action_type", "term", "null") + `}`,
			want: `{"nested": {"path": "actions", "query":
				{"bool": {"must_not": {"exists": {"field": "actions.action_type"}}}}}}`,
		},
		{
			name:       "terms with values and null on a nested field tests both inside one nested query",
			collection: "user_behavior",
			expression: `{"type": "exists", "in_collection": {"type": "nested_collection", "column_name": "actions", "arguments": {}},
				"predicate": ` + comparison("action_type", "terms", `["click", null]`) + `}`,
			want: `{"nested": {"path": "actions", "query": {"bool": {"should": [
				{"terms": {"actions.action_type": ["click"]}},
				{"bool": {"must_not": {"exists": {"field": "actions.action_type"}}}}
			]}}}}`,
		},
		{
			name:       "terms with null on a nested field is merged with another condition on the same nested object",
			collection: "user_behavior",
			expression: `{"type": "and", "expressions": [
				{"type": "exists", "in_collection": {"type": "nested_collection", "column_name": "actions", "arguments": {}},
					"predicate": ` + comparison("action_type", "terms", `["click", null]`) + `},
				{"type": "exists", "in_collection": {"type": "nested_collection", "column_name": "actions", "arguments": {}},
					"predicate": ` + comparison("metadata", "match", `"mobile"`) + `}]}`,
			want: `{"bool": {"must": [{"nested": {"path": "actions", "query": {"bool": {"must": [
				{"bool": {"should": [
					{"terms": {"actions.action_type": ["click"]}},
					{"bool": {"must_not": {"exists": {"field": "actions.action_type"}}}}
				]}},
				{"match": {"actions.metadata": "mobile"}}
			]}}}}]}}`,
		},
		{
			name:       "terms without null is unchanged",
			collection: "payments",
			expression: comparison("payment_status", "terms", `["paid"]`),
			want:       `{"terms": {"payment_status": ["paid"]}}`,
		},
		{
			name:       "falsy non-null term is unchanged",
			collection: "payments",
			expression: comparison("payment_status", "term", `""`),
			want:       `{"term": {"payment_status": ""}}`,
		},
	}

	state := nullLiteralTestState(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var expression schema.Expression
			assert.NoError(t, json.Unmarshal([]byte(tt.expression), &expression))

			filter, err := prepareFilterQuery(expression, state, tt.collection)
			assert.NoError(t, err)

			got, err := json.Marshal(filter)
			assert.NoError(t, err)
			assert.JSONEq(t, tt.want, string(got))
		})
	}
}
