package connector

import (
	"context"
	"encoding/json"
	"sort"

	"github.com/hasura/ndc-elasticsearch/types"
	"github.com/hasura/ndc-sdk-go/v2/connector"
	"github.com/hasura/ndc-sdk-go/v2/schema"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

func (c *Connector) QueryExplain(ctx context.Context, configuration *types.Configuration, state *types.State, request *schema.QueryRequest) (*schema.ExplainResponse, error) {
	span := trace.SpanFromContext(ctx)
	response, err := executeQueryExplainRequest(ctx, state, request, span)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		return nil, err
	}
	return response, nil
}

// prepareElasticsearchExplainQuery prepares the query for an explain request.
// It is the query that executeQuery runs, except that _source lists only the
// selected scalar fields. A query fetches whole object and nested fields and
// picks the selected fields itself, but the explain response returns the raw
// search hits, so with the whole objects it would hold fields that were not
// selected.
func prepareElasticsearchExplainQuery(ctx context.Context, request *schema.QueryRequest, state *types.State, index string) (map[string]interface{}, error) {
	dslQuery, err := prepareElasticsearchQuery(ctx, request, state, index)
	if err != nil {
		return nil, err
	}
	if len(request.Query.Fields) != 0 {
		source, err := selectedSourcePaths(request.Query.Fields, "")
		if err != nil {
			return nil, err
		}
		sort.Strings(source)
		dslQuery["_source"] = source
	}
	return dslQuery, nil
}

func executeQueryExplainRequest(ctx context.Context, state *types.State, request *schema.QueryRequest, span trace.Span) (*schema.ExplainResponse, error) {
	ctx = context.WithValue(ctx, "postProcessor", &types.PostProcessor{})
	logger := connector.GetLogger(ctx)
	index := request.Collection

	prepareContext, prepareSpan := state.Tracer.Start(ctx, "prepare_elasticsearch_query_explain")
	defer prepareSpan.End()

	dslQuery, err := prepareElasticsearchExplainQuery(prepareContext, request, state, index)
	if err != nil {
		prepareSpan.SetStatus(codes.Error, err.Error())
		return nil, err
	}

	// Prepare query with variables if present
	if len(request.Variables) != 0 {
		_, variableSpan := state.Tracer.Start(ctx, "prepare_query_explain_with_variables")
		defer variableSpan.End()

		addSpanEvent(variableSpan, logger, "prepare_query_explain_with_variables", map[string]any{
			"variables": request.Variables,
		})
		dslQuery, err = executeQueryWithVariables(request.Variables, dslQuery)
		if err != nil {
			variableSpan.SetStatus(codes.Error, err.Error())
			return nil, err
		}
		variableSpan.End()
	}

	// Execute the elasticsearch query
	searchContext, searchSpan := state.Tracer.Start(ctx, "database_request")
	defer searchSpan.End()

	queryJson, _ := json.Marshal(dslQuery)
	setDatabaseAttribute(span, state, index, string(queryJson))
	addSpanEvent(searchSpan, logger, "search_elasticsearch", map[string]any{
		"elasticsearch_request": dslQuery,
	})
	res, err := state.Client.ExplainSearch(searchContext, index, dslQuery)

	if err != nil {
		searchSpan.SetStatus(codes.Error, err.Error())
		return nil, schema.UnprocessableContentError("failed to execute query", map[string]any{
			"error": err.Error(),
		})
	}
	searchSpan.End()

	prettyQueryJson, err := json.MarshalIndent(dslQuery, "", "  ")
	if err != nil {
		return nil, schema.UnprocessableContentError("failed to marshal query to JSON", map[string]any{
			"error": err.Error(),
		})
	}

	prettyResponseJson, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		return nil, schema.UnprocessableContentError("failed to marshal response to JSON", map[string]any{
			"error": err.Error(),
		})
	}

	return &schema.ExplainResponse{
		Details: schema.ExplainResponseDetails{
			"query_profile": string(prettyResponseJson),
			"query":         string(prettyQueryJson),
		},
	}, nil
}
