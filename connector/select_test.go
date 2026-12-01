package connector

import (
	"context"
	"encoding/json"
	"sort"
	"testing"

	"github.com/hasura/ndc-elasticsearch/types"
	"github.com/hasura/ndc-sdk-go/v2/schema"
	"github.com/stretchr/testify/assert"
)

// An object or nested field is fetched whole, and the selected sub-fields are
// picked from it after the search. Elasticsearch drops every object that has
// none of the requested paths from a filtered _source, so requesting only the
// selected sub-fields would lose objects whose selected fields are all missing.
func TestSelectFetchesWholeObjectForNestedSelection(t *testing.T) {
	var fields schema.QueryFields
	assert.NoError(t, json.Unmarshal([]byte(`{
		"caseId": {"type": "column", "column": "caseId"},
		"officers": {"type": "column", "column": "officers", "fields": {
			"type": "array", "fields": {"type": "object", "fields": {
				"employeeId": {"type": "column", "column": "employeeId"},
				"address": {"type": "column", "column": "address", "fields": {
					"type": "object", "fields": {
						"city": {"type": "column", "column": "city"}
					}
				}}
			}}
		}}
	}`), &fields))

	source, selected, err := prepareSelectFields(context.Background(), fields, &types.PostProcessor{}, "")
	assert.NoError(t, err)
	sort.Strings(source)
	assert.Equal(t, []string{"caseId", "officers"}, source)

	// The selection used to project the response still lists only the
	// selected sub-fields, at every level.
	officers := selected["officers"].Fields
	assert.Len(t, officers, 2)
	assert.Equal(t, "employeeId", officers["employeeId"].Name)
	assert.Equal(t, map[string]types.Field{"city": {Name: "city"}}, officers["address"].Fields)
}

// An explain request runs the same query, but its _source lists only the
// selected scalar fields, because the explain response returns the raw hits.
func TestExplainQueryListsOnlySelectedFields(t *testing.T) {
	tt := test{group: "payments", name: "query_with_variables"}
	initTest(t, &tt)
	ParseConfigurationToSchema(tt.state.Configuration, tt.state)
	ctx := context.WithValue(context.Background(), "postProcessor", &types.PostProcessor{})

	query, err := prepareElasticsearchExplainQuery(ctx, tt.ndcRequest, tt.state, tt.ndcRequest.Collection)
	assert.NoError(t, err)
	assert.Equal(t, []string{
		"_id",
		"customer_id",
		"timestamp",
		"transaction_details.currency",
		"transaction_details.item_id",
		"transaction_id",
	}, query["_source"])

	// Everything apart from _source is the query that executeQuery runs.
	ctx = context.WithValue(context.Background(), "postProcessor", &types.PostProcessor{})
	want, err := prepareElasticsearchQuery(ctx, tt.ndcRequest, tt.state, tt.ndcRequest.Collection)
	assert.NoError(t, err)
	delete(query, "_source")
	delete(want, "_source")
	assert.Equal(t, want, query)
}

func TestSelectedSourcePathsListsScalarFieldsAtEveryLevel(t *testing.T) {
	var fields schema.QueryFields
	assert.NoError(t, json.Unmarshal([]byte(`{
		"caseId": {"type": "column", "column": "caseId"},
		"officers": {"type": "column", "column": "officers", "fields": {
			"type": "array", "fields": {"type": "object", "fields": {
				"employeeId": {"type": "column", "column": "employeeId"},
				"address": {"type": "column", "column": "address", "fields": {
					"type": "object", "fields": {
						"city": {"type": "column", "column": "city"}
					}
				}}
			}}
		}}
	}`), &fields))

	paths, err := selectedSourcePaths(fields, "")
	assert.NoError(t, err)
	sort.Strings(paths)
	assert.Equal(t, []string{"caseId", "officers.address.city", "officers.employeeId"}, paths)
}

func TestRowSetSummaryHoldsNoDocumentValues(t *testing.T) {
	summary := rowSetSummary([]schema.RowSet{
		{Rows: []map[string]any{{"secret": "a"}, {"secret": "b"}}},
		{Rows: []map[string]any{}},
	})
	assert.Equal(t, map[string]any{"row_sets": 2, "rows": 2}, summary)
}

// An object that has none of the selected fields is kept, with the selected
// fields set to null, and fields that were not selected are not returned.
func TestExtractDocumentKeepsObjectWithoutSelectedFields(t *testing.T) {
	selected := map[string]types.Field{
		"officers": {Name: "officers", Fields: map[string]types.Field{
			"employeeId": {Name: "employeeId"},
		}},
	}
	var source map[string]interface{}
	assert.NoError(t, json.Unmarshal([]byte(`{"officers": [{"employeeId": "id-a", "label": "a"}, {"label": "no-id"}]}`), &source))

	got, err := json.Marshal(extractDocument(source, selected))
	assert.NoError(t, err)
	assert.JSONEq(t, `{"officers": [{"employeeId": "id-a"}, {"employeeId": null}]}`, string(got))
}
