package contract

import (
	"bytes"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"gopkg.in/yaml.v3"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// Schema is a minimal, deterministic OpenAPI 3.1.0 JSON Schema representation.
type Schema struct {
	Ref                  string             `yaml:"$ref,omitempty"`
	Type                 string             `yaml:"type,omitempty"`
	Format               string             `yaml:"format,omitempty"`
	Nullable             bool               `yaml:"nullable,omitempty"`
	Description          string             `yaml:"description,omitempty"`
	Enum                 []string           `yaml:"enum,omitempty"`
	Items                *Schema            `yaml:"items,omitempty"`
	Properties           map[string]*Schema `yaml:"properties,omitempty"`
	Required             []string           `yaml:"required,omitempty"`
	AdditionalProperties *bool              `yaml:"additionalProperties,omitempty"`
}

// OpenAPISpec represents the generated OpenAPI 3.1.0 contract document.
type OpenAPISpec struct {
	OpenAPI    string                       `yaml:"openapi"`
	Info       OpenAPIInfo                  `yaml:"info"`
	Servers    []OpenAPIServer              `yaml:"servers"`
	Paths      map[string]map[string]*OpDoc `yaml:"paths"`
	Components OpenAPIComponents            `yaml:"components"`
}

type OpenAPIInfo struct {
	Title       string `yaml:"title"`
	Version     string `yaml:"version"`
	Description string `yaml:"description"`
}

type OpenAPIServer struct {
	URL         string `yaml:"url"`
	Description string `yaml:"description"`
}

type OpenAPIComponents struct {
	SecuritySchemes map[string]SecurityScheme `yaml:"securitySchemes"`
	Schemas         map[string]*Schema        `yaml:"schemas"`
}

type SecurityScheme struct {
	Type         string `yaml:"type"`
	Scheme       string `yaml:"scheme"`
	BearerFormat string `yaml:"bearerFormat,omitempty"`
}

type OpDoc struct {
	OperationID string                 `yaml:"operationId"`
	Tags        []string               `yaml:"tags"`
	Summary     string                 `yaml:"summary"`
	Security    []map[string][]string  `yaml:"security,omitempty"`
	Parameters  []ParameterDoc         `yaml:"parameters,omitempty"`
	RequestBody *RequestBodyDoc        `yaml:"requestBody,omitempty"`
	Responses   map[string]ResponseDoc `yaml:"responses"`
}

type ParameterDoc struct {
	Name     string  `yaml:"name"`
	In       string  `yaml:"in"`
	Required bool    `yaml:"required"`
	Schema   *Schema `yaml:"schema"`
}

type RequestBodyDoc struct {
	Required bool                    `yaml:"required"`
	Content  map[string]MediaTypeDoc `yaml:"content"`
}

type ResponseDoc struct {
	Description string                  `yaml:"description"`
	Content     map[string]MediaTypeDoc `yaml:"content,omitempty"`
}

type MediaTypeDoc struct {
	Schema *Schema `yaml:"schema"`
}

// SchemaRegistry reflects Go types into deterministic OpenAPI 3.1 schemas.
type SchemaRegistry struct {
	schemas  map[string]*Schema
	visiting map[string]bool
}

func NewSchemaRegistry() *SchemaRegistry {
	return &SchemaRegistry{
		schemas:  make(map[string]*Schema),
		visiting: make(map[string]bool),
	}
}

var (
	uuidType        = reflect.TypeOf(uuid.UUID{})
	timeType        = reflect.TypeOf(time.Time{})
	deletedAtType   = reflect.TypeOf(gorm.DeletedAt{})
	datatypesJSONTy = reflect.TypeOf(datatypes.JSON{})
)

func boolPtr(v bool) *bool { return &v }

func (r *SchemaRegistry) RefFor(t reflect.Type) *Schema {
	if t == nil {
		return &Schema{Type: "object", AdditionalProperties: boolPtr(true)}
	}
	return r.schemaForType(t)
}

func (r *SchemaRegistry) schemaForType(t reflect.Type) *Schema {
	if t == nil {
		return &Schema{Type: "object", AdditionalProperties: boolPtr(true)}
	}
	if t.Kind() == reflect.Ptr {
		inner := r.schemaForType(t.Elem())
		if inner.Ref != "" {
			return &Schema{Ref: inner.Ref, Nullable: true}
		}
		cp := *inner
		cp.Nullable = true
		return &cp
	}

	switch t {
	case uuidType:
		return &Schema{Type: "string", Format: "uuid"}
	case timeType:
		return &Schema{Type: "string", Format: "date-time"}
	case deletedAtType:
		return &Schema{Type: "string", Format: "date-time", Nullable: true}
	case datatypesJSONTy:
		return &Schema{Type: "object", AdditionalProperties: boolPtr(true), Nullable: true}
	}

	switch t.Kind() {
	case reflect.String:
		return &Schema{Type: "string"}
	case reflect.Bool:
		return &Schema{Type: "boolean"}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return &Schema{Type: "integer"}
	case reflect.Float32, reflect.Float64:
		return &Schema{Type: "number"}
	case reflect.Slice, reflect.Array:
		if t.Elem().Kind() == reflect.Uint8 {
			// []byte / raw JSON
			return &Schema{Type: "object", AdditionalProperties: boolPtr(true), Nullable: true}
		}
		return &Schema{
			Type:  "array",
			Items: r.schemaForType(t.Elem()),
		}
	case reflect.Map:
		return &Schema{
			Type:                 "object",
			AdditionalProperties: boolPtr(true),
		}
	case reflect.Interface:
		return &Schema{
			Type:                 "object",
			AdditionalProperties: boolPtr(true),
		}
	case reflect.Struct:
		name := schemaNameForType(t)
		if name == "" {
			return r.buildObjectSchema(t)
		}
		if _, exists := r.schemas[name]; !exists && !r.visiting[name] {
			r.visiting[name] = true
			r.schemas[name] = r.buildObjectSchema(t)
			delete(r.visiting, name)
		}
		return &Schema{Ref: "#/components/schemas/" + name}
	default:
		return &Schema{Type: "object", AdditionalProperties: boolPtr(true)}
	}
}

func schemaNameForType(t reflect.Type) string {
	raw := t.Name()
	if raw == "" {
		return ""
	}
	// Strip generic type arguments like CodeEnvelope[github.com/.../types.Host]
	if idx := strings.IndexByte(raw, '['); idx > 0 {
		base := raw[:idx]
		inner := raw[idx+1 : len(raw)-1]
		inner = sanitizeGenericArg(inner)
		return base + "_" + inner
	}
	return raw
}

func sanitizeGenericArg(s string) string {
	isSlice := strings.HasPrefix(s, "[]")
	s = strings.TrimPrefix(s, "[]")
	s = strings.TrimPrefix(s, "*")

	if strings.HasPrefix(s, "map[") {
		if strings.HasSuffix(s, "]int") {
			return "IntMap"
		}
		return "MapObject"
	}

	if slash := strings.LastIndexByte(s, '/'); slash >= 0 {
		s = s[slash+1:]
	}
	if dot := strings.LastIndexByte(s, '.'); dot >= 0 {
		s = s[dot+1:]
	}
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "Any"
	}
	if isSlice {
		b.WriteString("List")
	}
	return b.String()
}

func (r *SchemaRegistry) buildObjectSchema(t reflect.Type) *Schema {
	props := make(map[string]*Schema)
	reqSet := make(map[string]struct{})
	r.collectStructFields(t, props, reqSet)

	req := make([]string, 0, len(reqSet))
	for k := range reqSet {
		req = append(req, k)
	}
	sort.Strings(req)

	return &Schema{
		Type:       "object",
		Properties: props,
		Required:   req,
	}
}

func (r *SchemaRegistry) collectStructFields(t reflect.Type, props map[string]*Schema, reqSet map[string]struct{}) {
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}

		jsonTag := f.Tag.Get("json")
		if jsonTag == "-" {
			continue
		}

		// Inline anonymous embedded structs (matching encoding/json behavior)
		if f.Anonymous && jsonTag == "" {
			ft := f.Type
			if ft.Kind() == reflect.Ptr {
				ft = ft.Elem()
			}
			if ft.Kind() == reflect.Struct && ft != timeType && ft != deletedAtType {
				r.collectStructFields(ft, props, reqSet)
				continue
			}
		}

		name, omitempty := parseJSONTag(f.Name, jsonTag)
		if name == "" {
			continue
		}

		fieldSchema := r.schemaForType(f.Type)
		props[name] = fieldSchema

		binding := f.Tag.Get("binding")
		validate := f.Tag.Get("validate")
		isBindingRequired := strings.Contains(binding, "required") || strings.Contains(validate, "required")
		if isBindingRequired || (!omitempty && f.Type.Kind() != reflect.Ptr) {
			reqSet[name] = struct{}{}
		}
	}
}

func parseJSONTag(fieldName, tag string) (string, bool) {
	if tag == "" {
		return fieldName, false
	}
	parts := strings.Split(tag, ",")
	name := parts[0]
	if name == "" {
		name = fieldName
	}
	omitempty := false
	for _, opt := range parts[1:] {
		if opt == "omitempty" {
			omitempty = true
		}
	}
	return name, omitempty
}

// RenderOpenAPIYAML encodes spec into deterministic YAML with a generated-file banner.
func RenderOpenAPIYAML(spec *OpenAPISpec) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("# Code generated by server/cmd/gen-contract; DO NOT EDIT.\n")
	buf.WriteString("# Regenerate via: make gen-contract\n\n")
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(spec); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// RenderTypeScript emits a strictly typed, Prettier-formatted TypeScript contract
// matching the OpenAPI 3.1 schemas and route registry.
func RenderTypeScript(spec *OpenAPISpec) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("// Code generated by server/cmd/gen-contract; DO NOT EDIT.\n")
	buf.WriteString("// Single source of truth: Go DTO types + live Gin routes (server/openapi/openapi.yaml).\n")
	buf.WriteString("// Regenerate via: make gen-contract\n\n")

	names := make([]string, 0, len(spec.Components.Schemas))
	for name := range spec.Components.Schemas {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		schema := spec.Components.Schemas[name]
		writeTSSchemaInterface(&buf, name, schema)
		buf.WriteString("\n")
	}

	buf.WriteString("export interface OpenAPIComponents {\n")
	buf.WriteString("  schemas: {\n")
	for _, name := range names {
		fmt.Fprintf(&buf, "    %s: %s;\n", name, name)
	}
	buf.WriteString("  };\n")
	buf.WriteString("}\n\n")

	// Emit route map sorted deterministically by path then method
	type routeRow struct {
		path   string
		method string
		op     *OpDoc
	}
	var rows []routeRow
	for p, methods := range spec.Paths {
		for m, op := range methods {
			rows = append(rows, routeRow{path: p, method: strings.ToUpper(m), op: op})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].path == rows[j].path {
			return rows[i].method < rows[j].method
		}
		return rows[i].path < rows[j].path
	})

	buf.WriteString("export interface ApiEndpoints {\n")
	for _, row := range rows {
		key := fmt.Sprintf("%s %s", row.method, row.path)
		fmt.Fprintf(&buf, "  '%s': {\n", key)
		fmt.Fprintf(&buf, "    method: '%s';\n", row.method)
		fmt.Fprintf(&buf, "    path: '%s';\n", row.path)
		if row.op.RequestBody != nil {
			if mt, ok := row.op.RequestBody.Content["application/json"]; ok && mt.Schema != nil {
				fmt.Fprintf(&buf, "    request: %s;\n", tsTypeExpr(mt.Schema))
			}
		}
		for _, status := range []string{"200", "201"} {
			if resp, ok := row.op.Responses[status]; ok {
				if mt, ok := resp.Content["application/json"]; ok && mt.Schema != nil {
					fmt.Fprintf(&buf, "    response: %s;\n", tsTypeExpr(mt.Schema))
					break
				}
			}
		}
		buf.WriteString("  };\n")
	}
	buf.WriteString("}\n\n")
	buf.WriteString("export type ApiEndpointKey = keyof ApiEndpoints;\n")

	return buf.Bytes(), nil
}

func writeTSSchemaInterface(buf *bytes.Buffer, name string, s *Schema) {
	if s.Type != "object" || len(s.Properties) == 0 {
		fmt.Fprintf(buf, "export type %s = %s;\n", name, tsTypeExpr(s))
		return
	}

	reqSet := make(map[string]bool, len(s.Required))
	for _, r := range s.Required {
		reqSet[r] = true
	}

	keys := make([]string, 0, len(s.Properties))
	for k := range s.Properties {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	fmt.Fprintf(buf, "export interface %s {\n", name)
	for _, k := range keys {
		prop := s.Properties[k]
		opt := "?"
		if reqSet[k] {
			opt = ""
		}
		fmt.Fprintf(buf, "  %s%s: %s;\n", tsPropName(k), opt, tsTypeExpr(prop))
	}
	buf.WriteString("}\n")
}

func tsPropName(name string) string {
	for i, r := range name {
		valid := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_' || r == '$' || (i > 0 && r >= '0' && r <= '9')
		if !valid {
			return fmt.Sprintf("'%s'", name)
		}
	}
	if name == "" {
		return "''"
	}
	return name
}

func tsTypeExpr(s *Schema) string {
	if s == nil {
		return "unknown"
	}
	var base string
	if s.Ref != "" {
		base = strings.TrimPrefix(s.Ref, "#/components/schemas/")
	} else {
		switch s.Type {
		case "string":
			if len(s.Enum) > 0 {
				quoted := make([]string, len(s.Enum))
				for i, e := range s.Enum {
					quoted[i] = fmt.Sprintf("'%s'", e)
				}
				base = strings.Join(quoted, " | ")
			} else {
				base = "string"
			}
		case "integer", "number":
			base = "number"
		case "boolean":
			base = "boolean"
		case "array":
			item := tsTypeExpr(s.Items)
			if strings.Contains(item, " | ") {
				base = fmt.Sprintf("Array<%s>", item)
			} else {
				base = item + "[]"
			}
		case "object":
			if len(s.Properties) > 0 {
				reqSet := make(map[string]bool, len(s.Required))
				for _, r := range s.Required {
					reqSet[r] = true
				}
				keys := make([]string, 0, len(s.Properties))
				for k := range s.Properties {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				parts := make([]string, 0, len(keys))
				for _, k := range keys {
					opt := "?"
					if reqSet[k] {
						opt = ""
					}
					parts = append(parts, fmt.Sprintf("%s%s: %s", tsPropName(k), opt, tsTypeExpr(s.Properties[k])))
				}
				base = "{ " + strings.Join(parts, "; ") + " }"
			} else {
				base = "Record<string, unknown>"
			}
		default:
			base = "unknown"
		}
	}
	if s.Nullable {
		return base + " | null"
	}
	return base
}
