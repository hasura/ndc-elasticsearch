package connector

import (
	"fmt"
	"strings"

	"github.com/hasura/ndc-elasticsearch/internal"
	"github.com/hasura/ndc-elasticsearch/types"
	"github.com/hasura/ndc-sdk-go/v2/schema"
)

// prepareFilterQuery prepares a filter query based on the given expression.
func prepareFilterQuery(expression schema.Expression, state *types.State, collection string) (map[string]interface{}, error) {
	filter := make(map[string]interface{})
	columnPath, predicate := getPredicate(expression)

	switch expr := predicate.Interface().(type) {
	case *schema.ExpressionUnaryComparisonOperator:
		column, err := comparisonColumn(expr.Column, columnPath)
		if err != nil {
			return nil, err
		}
		return handleExpressionUnaryComparisonOperator(expr, column, state, collection)
	case *schema.ExpressionBinaryComparisonOperator:
		column, err := comparisonColumn(expr.Column, columnPath)
		if err != nil {
			return nil, err
		}
		return handleExpressionBinaryComparisonOperator(expr, column, state, collection)
	case *schema.ExpressionAnd:
		return buildAndClauseQuery(expr.Expressions, state, collection)
	case *schema.ExpressionOr:
		return buildOrClauseQuery(expr.Expressions, state, collection)
	case *schema.ExpressionNot:
		res, err := prepareFilterQuery(expr.Expression, state, collection)
		if err != nil {
			return nil, err
		}

		filter["bool"] = map[string]interface{}{
			"must_not": res,
		}
		return filter, nil
	default:
		return nil, schema.UnprocessableContentError("invalid predicate type", map[string]any{
			"expression": expression,
		})
	}
}

// buildAndClauseQuery constructs an Elasticsearch boolean query with "must" conditions
// from a list of expressions. In Elasticsearch, "must" conditions are equivalent to AND logic.
//
// Note: An empty AND clause is treated as a match_all query according to the NDC Spec,
// which matches all documents in Elasticsearch.
// We don't need to handle this explicitly because Elasticsearch treats an empty "must" as a match_all.
func buildAndClauseQuery(expressions []schema.Expression, state *types.State, collection string) (map[string]interface{}, error) {
	queries := make([]map[string]interface{}, 0)
	for _, expr := range expressions {
		res, err := prepareFilterQuery(expr, state, collection)
		if err != nil {
			return nil, err
		}
		queries = append(queries, res)
	}

	queries = groupNestedQueriesByPath(queries, "must")

	filter := make(map[string]interface{})
	filter["bool"] = map[string]interface{}{
		"must": queries,
	}
	return filter, nil
}

// buildOrClauseQuery constructs an Elasticsearch boolean query with "should" conditions
// from a list of expressions. In Elasticsearch, "should" conditions are equivalent to OR logic.
func buildOrClauseQuery(expressions []schema.Expression, state *types.State, collection string) (map[string]interface{}, error) {
	if isEmptyOrClause(expressions) {
		// an empty `or` clause is equivalent to a simple `false` clause according to the NDC Spec
		// elasiticsearch does not have this behaviour inbuilt
		// it treats an empty `or` clause  as a match all
		// so, we explicitly add a `must_not` condition to negate the match all
		return map[string]interface{}{
			"bool": map[string]interface{}{
				"must_not": map[string]interface{}{
					"match_all": map[string]interface{}{},
				},
			},
		}, nil
	}
	
	queries := make([]map[string]interface{}, 0)
	for _, expr := range expressions {
		res, err := prepareFilterQuery(expr, state, collection)
		if err != nil {
			return nil, err
		}
		queries = append(queries, res)
	}

	queries = groupNestedQueriesByPath(queries, "should")

	filter := make(map[string]interface{})
	filter["bool"] = map[string]interface{}{
		"should": queries,
	}
	return filter, nil
}

func isEmptyOrClause(expressions []schema.Expression) bool {
	return len(expressions) == 0
}

// getPredicate checks if a schema.Expression has nested filtering
// if it does, it traverses the schema.Expression recursively until it finds a non-nested query predicate
func getPredicate(expression schema.Expression) (string, schema.Expression) {
	if nested, fieldName := requiresNestedFiltering(expression); nested {
		expressionPredicate, ok := expression["predicate"].(schema.Expression)
		if !ok {
			return "", nil
		}

		columnPathPostfix, predicate := getPredicate(expressionPredicate)
		return fmt.Sprintf("%s.%s", fieldName, columnPathPostfix), predicate
	}
	switch expr := expression.Interface().(type) {
	case *schema.ExpressionUnaryComparisonOperator:
		return comparisonColumnName(expr.Column), expression
	case *schema.ExpressionBinaryComparisonOperator:
		return comparisonColumnName(expr.Column), expression
	}

	return "", expression
}

func requiresNestedFiltering(predicate schema.Expression) (requiresNestedFiltering bool, nestedFieldName string) {
	inCollection, ok := predicate["in_collection"].(schema.ExistsInCollection)
	if !ok {
		return false, ""
	}
	collection, err := inCollection.AsNestedCollection()
	if err != nil {
		return false, ""
	}
	return true, collection.ColumnName
}

// comparisonColumnName returns the column name of a column comparison target, or "" for other targets.
func comparisonColumnName(target schema.ComparisonTarget) string {
	column, err := target.AsColumn()
	if err != nil {
		return ""
	}
	return column.Name
}

// comparisonColumn resolves a column comparison target and sets its field path to the resolved column path.
func comparisonColumn(target schema.ComparisonTarget, columnPath string) (*schema.ComparisonTargetColumn, error) {
	column, err := target.AsColumn()
	if err != nil {
		return nil, schema.UnprocessableContentError("unsupported comparison target", map[string]any{
			"error": err.Error(),
		})
	}
	column.FieldPath = strings.Split(columnPath, ".")
	return column, nil
}

// handleExpressionUnaryComparisonOperator processes the unary comparison operator expression.
func handleExpressionUnaryComparisonOperator(expr *schema.ExpressionUnaryComparisonOperator, column *schema.ComparisonTargetColumn, state *types.State, collection string) (map[string]interface{}, error) {
	if expr.Operator == "is_null" {
		if len(column.FieldPath) == 0 || column.FieldPath[len(column.FieldPath)-1] != column.Name {
			// if the column name is not the last element in fieldPath, we'll add it so that the fieldpath is complete
			column.FieldPath = append(column.FieldPath, column.Name)
		}

		return isNullQuery(state, strings.Join(column.FieldPath, "."), collection)
	}
	return nil, schema.UnprocessableContentError("invalid unary comparison operator", map[string]any{
		"operator": expr.Operator,
	})
}

// isNullQuery matches documents where fieldName is missing or null.
func isNullQuery(state *types.State, fieldName string, collection string) (map[string]interface{}, error) {
	return prepareNestedQuery(state, isNullLeaf(fieldName), fieldName, collection)
}

// isNullLeaf is isNullQuery without the nested queries around it.
func isNullLeaf(fieldName string) map[string]interface{} {
	return map[string]interface{}{"bool": map[string]interface{}{"must_not": map[string]interface{}{
		"exists": map[string]interface{}{"field": fieldName},
	}}}
}

// nullLiteralQuery builds the query for a comparison with a literal null, such
// as `_eq: null` in GraphQL. Elasticsearch rejects a null in a leaf query, so
// the comparison is rewritten:
//   - term, match and match_phrase with null match documents where the field is
//     missing or null, the same as is_null.
//   - terms keeps its non-null values and also matches documents where the
//     field is missing or null if the list contains null.
//   - any other operator with null matches no documents.
//
// A null variable is handled in replaceVariables instead and always matches no
// documents, so that a source row without a join key joins to nothing.
// handled is false when the value has no null to rewrite.
func nullLiteralQuery(
	operator string,
	value interface{},
	fieldPath string,
	queryField string,
	state *types.State,
	collection string,
) (filter map[string]interface{}, handled bool, err error) {
	if operator == "terms" {
		values, isList := value.([]interface{})
		if !isList {
			if value == nil {
				return matchNoneQuery(), true, nil
			}
			return nil, false, nil
		}
		nonNull := make([]interface{}, 0, len(values))
		for _, v := range values {
			if v != nil {
				nonNull = append(nonNull, v)
			}
		}
		if len(nonNull) == len(values) {
			return nil, false, nil
		}
		filter := isNullLeaf(fieldPath)
		if len(nonNull) != 0 {
			filter = map[string]interface{}{"bool": map[string]interface{}{"should": []map[string]interface{}{
				{"terms": map[string]interface{}{queryField: nonNull}},
				filter,
			}}}
		}
		// Wrap both clauses in one nested query, so that for a nested field they
		// test the same nested object, and groupNestedQueriesByPath can still
		// merge them with other conditions on that object.
		filter, err := prepareNestedQuery(state, filter, fieldPath, collection)
		return filter, true, err
	}

	if value != nil {
		return nil, false, nil
	}
	switch operator {
	case "term", "match", "match_phrase":
		filter, err := isNullQuery(state, fieldPath, collection)
		return filter, true, err
	default:
		return matchNoneQuery(), true, nil
	}
}

func matchNoneQuery() map[string]interface{} {
	return map[string]interface{}{"match_none": map[string]interface{}{}}
}

// handleExpressionBinaryComparisonOperator processes the binary comparison operator expression.
func handleExpressionBinaryComparisonOperator(
	expr *schema.ExpressionBinaryComparisonOperator,
	column *schema.ComparisonTargetColumn,
	state *types.State,
	collection string,
) (map[string]interface{}, error) {
	if len(column.FieldPath) == 0 || column.FieldPath[len(column.FieldPath)-1] != column.Name {
		// if the column name is not the last element in fieldPath, we'll add it so that the fieldpath is complete
		column.FieldPath = append(column.FieldPath, column.Name)
	}

	fieldPath := strings.Join(column.FieldPath, ".")
	fieldType, fieldSubTypes, _, err := state.Configuration.GetFieldProperties(collection, fieldPath)
	if err != nil {
		return nil, schema.UnprocessableContentError("unable to get field types", map[string]any{
			"fieldPath": fieldPath,
			"index":     collection,
		})
	}

	bestFieldOrSubField, operatorFound := internal.GetBestFieldOrSubFieldForQuery(fieldPath, fieldType, fieldSubTypes, expr.Operator)
	if !operatorFound {
		return nil, schema.UnprocessableContentError("invalid binary comaparison operator", map[string]any{
			"expression": expr.Operator,
		})
	}

	if scalar, ok := expr.Value.Interface().(*schema.ComparisonValueScalar); ok {
		if filter, handled, err := nullLiteralQuery(expr.Operator, scalar.Value, fieldPath, bestFieldOrSubField, state, collection); handled {
			return filter, err
		}
	}

	value, err := evalComparisonValue(expr.Value, bestFieldOrSubField, expr.Operator)
	if err != nil {
		return nil, err
	}

	filter := map[string]interface{}{
		expr.Operator: value,
	}

	filter, err = prepareNestedQuery(state, filter, fieldPath, collection)

	if err != nil {
		return nil, err
	}

	return filter, nil
}

// joinFieldPath joins the fieldPath and columnName to form a fully qualified field path.
// It also checks if the field is nested and returns the nested path.
func joinFieldPath(state *types.State, fieldPath []string, columnName string, collection string) (string, string) {
	nestedPath := ""

	if nestedFields, ok := state.NestedFields[collection]; ok {
		if _, ok := nestedFields.(map[string]string)[columnName]; ok {
			nestedPath = columnName
		}
	}

	joinedPath := columnName

	for _, field := range fieldPath {
		joinedPath = joinedPath + "." + field

		// Check if the joined path is nested.
		if nestedFields, ok := state.NestedFields[collection]; ok {
			if _, ok := nestedFields.(map[string]string)[joinedPath]; ok {
				nestedPath = nestedPath + "." + field
			}
		}
	}

	return joinedPath, nestedPath
}

// groupNestedQueriesByPath groups Elasticsearch nested queries that share the same top-level
// nested path into a single nested query. Multiple conditions targeting the same nested path
// are merged into one nested query with a bool clause containing all inner conditions,
// ensuring they are evaluated against the same nested document rather than independently.
func groupNestedQueriesByPath(queries []map[string]interface{}, boolClause string) []map[string]interface{} {
	type slot struct {
		isNested     bool
		path         string
		innerQueries []map[string]interface{}
		rawQuery     map[string]interface{}
	}

	slots := make([]*slot, 0, len(queries))
	pathToSlot := make(map[string]*slot)

	for _, q := range queries {
		nested, hasNested := q["nested"].(map[string]interface{})
		if hasNested {
			path, hasPath := nested["path"].(string)
			innerQuery, hasInner := nested["query"].(map[string]interface{})
			if hasPath && hasInner {
				if s, seen := pathToSlot[path]; seen {
					s.innerQueries = append(s.innerQueries, innerQuery)
					continue
				}
				s := &slot{
					isNested:     true,
					path:         path,
					innerQueries: []map[string]interface{}{innerQuery},
				}
				pathToSlot[path] = s
				slots = append(slots, s)
				continue
			}
		}
		slots = append(slots, &slot{rawQuery: q})
	}

	result := make([]map[string]interface{}, 0, len(slots))
	for _, s := range slots {
		if !s.isNested {
			result = append(result, s.rawQuery)
			continue
		}
		if len(s.innerQueries) == 1 {
			result = append(result, map[string]interface{}{
				"nested": map[string]interface{}{
					"path":  s.path,
					"query": s.innerQueries[0],
				},
			})
		} else {
			result = append(result, map[string]interface{}{
				"nested": map[string]interface{}{
					"path": s.path,
					"query": map[string]interface{}{
						"bool": map[string]interface{}{
							boolClause: s.innerQueries,
						},
					},
				},
			})
		}
	}
	return result
}

func prepareNestedQuery(
	state *types.State,
	filter map[string]interface{},
	fieldPath string,
	collection string,
) (map[string]interface{}, error) {
	isNested, err := state.Configuration.IsFieldNested(collection, fieldPath)
	if err != nil {
		return nil, err
	}
	if isNested {
		var nestedFilter map[string]interface{} = make(map[string]interface{})
		nestedFilter["nested"] = map[string]interface{}{
			"path":  fieldPath,
			"query": filter,
		}

		filter = nestedFilter
	}
	splitFieldPath := strings.Split(fieldPath, ".")
	if len(splitFieldPath) == 1 {
		return filter, nil
	}
	return prepareNestedQuery(state, filter, strings.Join(splitFieldPath[:len(splitFieldPath)-1], "."), collection)
}

// evalComparisonValue evaluates the comparison value for scalar and variable type.
func evalComparisonValue(comparisonValue schema.ComparisonValue, columnName string, operator string) (map[string]interface{}, error) {
	switch compValue := comparisonValue.Interface().(type) {
	case *schema.ComparisonValueScalar:
		if operator == "range" {
			validValue, err := processRangeValue(compValue.Value)
			if err != nil {
				return nil, err
			}
			return map[string]interface{}{columnName: validValue}, nil
		}
		return map[string]interface{}{columnName: compValue.Value}, nil
	case *schema.ComparisonValueVariable:
		return map[string]interface{}{columnName: types.Variable(compValue.Name)}, nil
	default:
		return nil, schema.UnprocessableContentError("invalid type of comparison value", map[string]any{
			"value": comparisonValue["type"],
		})
	}
}

// processRangeValue processes the range value for a range comparison.
// It checks if the range value is valid and returns the valid range value.
// If the range value is invalid, it returns an error.
func processRangeValue(rangeValue interface{}) (map[string]interface{}, error) {
	if rangeValue == nil {
		return nil, schema.UnprocessableContentError("invalid range value", nil)
	}

	rangeMap, ok := rangeValue.(map[string]interface{})
	if !ok {
		return nil, schema.UnprocessableContentError("invalid range value", nil)
	}

	// Remove empty range values
	for key, value := range rangeMap {
		if valueStr, ok := value.(string); ok && valueStr == "" {
			delete(rangeMap, key)
		}
	}

	return rangeMap, nil
}
