package connector

import (
	"context"

	"github.com/hasura/ndc-elasticsearch/types"
	"github.com/hasura/ndc-sdk-go/v2/schema"
)

// prepareSelectFields prepares the fields to be selected from the
// Elasticsearch document.
func prepareSelectFields(
	ctx context.Context,
	fields schema.QueryFields,
	postProcessor *types.PostProcessor,
	parentField string,
) (
	[]string,
	map[string]types.Field,
	error,
) {
	source := make([]string, 0)
	selectedFields := make(map[string]types.Field)

	for fieldName, fieldData := range fields {
		columnData, err := fieldData.AsColumn()
		if err != nil {
			return nil, nil, schema.UnprocessableContentError(
				"relationship has not been supported yet",
				map[string]interface{}{"value": fieldData},
			)
		}

		column := columnData.Column
		field := types.Field{
			Name: column,
		}

		// If the field has a parent field, update the column name
		if parentField != "" {
			column = parentField + "." + columnData.Column
		} else {
			// If the column is "_id", update the post processor
			if columnData.Column == "_id" {
				postProcessor.IsIDSelected = true
			}
		}

		if columnData.Fields == nil {
			source = append(source, column)
		} else {
			_, nestedSelectFields, err := prepareNestedSelectField(ctx, columnData.Fields, postProcessor, column)
			if err != nil {
				return nil, nil, err
			}
			field.Fields = nestedSelectFields
			// Fetch the whole object and pick the selected fields in
			// extractDocument. If only the selected sub-fields were requested,
			// Elasticsearch would drop every object that has none of them, so
			// an object whose selected fields are all missing would disappear
			// from the result instead of being returned with null fields.
			source = append(source, column)
		}

		selectedFields[fieldName] = field
	}

	return source, selectedFields, nil
}

// selectedSourcePaths returns the _source path of every selected scalar field,
// without the object and nested fields that contain them. A _source filtered
// by these paths holds no field that was not selected, but it also drops every
// object that has none of the selected fields.
func selectedSourcePaths(fields schema.QueryFields, parentField string) ([]string, error) {
	paths := make([]string, 0, len(fields))
	for _, fieldData := range fields {
		columnData, err := fieldData.AsColumn()
		if err != nil {
			return nil, schema.UnprocessableContentError(
				"relationship has not been supported yet",
				map[string]interface{}{"value": fieldData},
			)
		}
		column := columnData.Column
		if parentField != "" {
			column = parentField + "." + column
		}
		if columnData.Fields == nil {
			paths = append(paths, column)
			continue
		}
		nestedPaths, err := selectedNestedSourcePaths(columnData.Fields, column)
		if err != nil {
			return nil, err
		}
		paths = append(paths, nestedPaths...)
	}
	return paths, nil
}

func selectedNestedSourcePaths(field schema.NestedField, parentField string) ([]string, error) {
	switch nestedField := field.Interface().(type) {
	case *schema.NestedObject:
		return selectedSourcePaths(nestedField.Fields, parentField)
	case *schema.NestedArray:
		return selectedNestedSourcePaths(nestedField.Fields, parentField)
	default:
		return nil, schema.UnprocessableContentError(
			"invalid nested field",
			map[string]any{"value": field},
		)
	}
}

// prepareNestedSelectField prepares the nested select field for the given context.
// It recursively prepares the select fields for nested objects and arrays.
func prepareNestedSelectField(
	ctx context.Context,
	field schema.NestedField,
	postProcessor *types.PostProcessor,
	parentField string,
) (
	[]string,
	map[string]types.Field,
	error,
) {
	switch nestedField := field.Interface().(type) {
	case *schema.NestedObject:
		return prepareSelectFields(ctx, nestedField.Fields, postProcessor, parentField)
	case *schema.NestedArray:
		return prepareNestedSelectField(ctx, nestedField.Fields, postProcessor, parentField)
	default:
		return nil, nil, schema.UnprocessableContentError(
			"invalid nested field",
			map[string]any{"value": field},
		)
	}
}
