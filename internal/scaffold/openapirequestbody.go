// This file implements the `nexler update` retrofit for openapi.go's request
// body: a route registered without ReqContentType (and with nothing but path
// parameters in its Request struct) used to get a requestBody keyed by "",
// which freezes Swagger UI when that operation is expanded.
package scaffold

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// openAPIOldRequestBody is the exact request-body block openapi.go.tmpl
// generated before hasBodyFields existed.
const openAPIOldRequestBody = `				reqSchemaName := schemaName(op.ReqType)
				schemas[reqSchemaName] = jsonSchema(op.ReqType)
				operation["requestBody"] = map[string]any{
					"required": true,
					"content": map[string]any{
						op.ReqContentType: map[string]any{
							"schema": map[string]any{"$ref": "#/components/schemas/" + reqSchemaName},
						},
					},
				}
`

// openAPINewRequestBody is the same block as openapi.go.tmpl carries now.
const openAPINewRequestBody = `				reqSchemaName := schemaName(op.ReqType)
				reqSchema := jsonSchema(op.ReqType)
				// A request body needs a media type. A route with none
				// declared (ReqContentType empty) and nothing but path
				// parameters in its Request struct — the usual
				// body-less DELETE / action POST — has no body to
				// document: a requestBody keyed by "" makes Swagger UI
				// freeze when the operation is expanded. If it does have
				// fields beyond the path ones, it is a JSON body.
				contentType := op.ReqContentType
				if contentType == "" && hasBodyFields(reqSchema, pathParamSet) {
					contentType = "application/json"
				}
				if contentType != "" {
					schemas[reqSchemaName] = reqSchema
					operation["requestBody"] = map[string]any{
						"required": true,
						"content": map[string]any{
							contentType: map[string]any{
								"schema": map[string]any{"$ref": "#/components/schemas/" + reqSchemaName},
							},
						},
					}
				}
`

const openAPIHasBodyFieldsFunc = `// hasBodyFields reports whether schema has any property that is not one of
// the route's path parameters (those are documented as parameters, not body).
func hasBodyFields(schema map[string]any, pathParams map[string]bool) bool {
	props, _ := schema["properties"].(map[string]any)
	for name := range props {
		if !pathParams[name] {
			return true
		}
	}
	return false
}

`

// ensureOpenAPIRequestBody patches an existing app's openapi.go so an
// operation with no declared request media type and only path parameters
// gets no requestBody (and one with body fields defaults to JSON), by
// replacing the one known-exact block rather than regenerating the file:
// some apps extend openapi.go by hand. A file that no longer has the old
// block is an error naming what to change by hand, never a guess.
func ensureOpenAPIRequestBody(appDir string) (bool, error) {
	p := filepath.Join(appDir, "openapi", "openapi.go")
	raw, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	content := string(raw)
	if strings.Contains(content, "hasBodyFields") {
		return false, nil
	}
	if !strings.Contains(content, "type Operation struct {") {
		// Not a nexler openapi.go (or hand-rewritten beyond recognition);
		// ensureOpenAPITaskFields already reports that.
		return false, nil
	}
	if strings.Count(content, openAPIOldRequestBody) != 1 {
		return false, fmt.Errorf("%s: can't find the generated request-body block in Spec — has it been hand-edited? "+
			"Skip the \"requestBody\" entry when op.ReqContentType is empty and the Request struct has only path parameters "+
			"(a requestBody keyed by \"\" freezes Swagger UI); see openapi.go.tmpl in nexler", p)
	}
	// Insert before schemaName's doc comment when it is there, so the
	// comment stays attached to schemaName.
	anchor := "func schemaName(v any) string {"
	if doc := "// schemaName returns the Go type's own name, used as the OpenAPI\n" +
		"// component schema name (e.g. \"GetHealthResponse\").\n" + anchor; strings.Count(content, doc) == 1 {
		anchor = doc
	}
	if strings.Count(content, anchor) != 1 {
		return false, fmt.Errorf("%s: can't find %q to add hasBodyFields before — add that helper by hand (see openapi.go.tmpl in nexler)", p, anchor)
	}
	content = strings.Replace(content, openAPIOldRequestBody, openAPINewRequestBody, 1)
	content = strings.Replace(content, anchor, openAPIHasBodyFieldsFunc+anchor, 1)
	return true, writeGoFile(p, content)
}
