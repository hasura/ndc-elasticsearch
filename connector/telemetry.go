package connector

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/hasura/ndc-elasticsearch/types"
	"github.com/hasura/ndc-sdk-go/v2/schema"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// JSONAttribute creates a OpenTelemetry attribute with JSON data
func JSONAttribute(key string, data any) attribute.KeyValue {
	switch d := data.(type) {
	case json.RawMessage:
		return attribute.String(key, string(d))
	default:
		jsonBytes, _ := json.Marshal(data)
		return attribute.String(key, string(jsonBytes))
	}
}

// DebugJSONAttributes create OpenTelemetry attributes with JSON data.
// They are only visible on debug mode
func DebugJSONAttributes(data map[string]any, isDebug bool) []attribute.KeyValue {
	if !isDebug || len(data) == 0 {
		return []attribute.KeyValue{}
	}

	attrs := []attribute.KeyValue{}
	for k, v := range data {
		attrs = append(attrs, JSONAttribute(k, v))
	}
	return attrs
}

// AddSpanEvent adds an event to the span with the given name and data.
func addSpanEvent(span trace.Span, logger *slog.Logger, name string, data map[string]any, options ...trace.EventOption) {
	logger.Debug(name, slog.Any("data", data))
	attrs := DebugJSONAttributes(data, isDebug(logger))
	span.AddEvent(name, append(options, trace.WithAttributes(attrs...))...)
}

// rowSetSummary describes a query response by its size. The raw Elasticsearch
// response is not logged: it holds document values, and for object and nested
// fields it holds whole objects, including fields that were not selected.
func rowSetSummary(rowSets []schema.RowSet) map[string]any {
	rows := 0
	for _, rowSet := range rowSets {
		rows += len(rowSet.Rows)
	}
	return map[string]any{
		"row_sets": len(rowSets),
		"rows":     rows,
	}
}

// isDebug returns true if the logger is in debug mode
func isDebug(logger *slog.Logger) bool {
	return logger.Enabled(context.TODO(), slog.LevelDebug)
}

// setDatabaseAttribute sets database attributes in the span.
func setDatabaseAttribute(span trace.Span, state *types.State, index string, query string) {
	elasticsearchInfo := state.ElasticsearchInfo

	if clusterName, ok := elasticsearchInfo["cluster_name"]; ok {
		span.SetAttributes(attribute.String("db.elasticsearch.cluster.name", clusterName.(string)))
	}
	if instanceID, ok := elasticsearchInfo["name"]; ok {
		span.SetAttributes(attribute.String("db.instance.id", instanceID.(string)))
	}
	span.SetAttributes(
		attribute.String("db.operation", "search"),
		attribute.String("http.request.method", "POST"),
		attribute.String("db.elasticsearch.path_parts.index", index),
		attribute.String("db.statement", query),
		attribute.String("db.system", "elasticsearch"),
	)
}
