package jsonschema

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
)

// Shaper lets a type whose MarshalJSON writes a different shape than its struct
// tags declare the shape the schema should describe. It returns a zero value of
// a type whose tags mirror the wire form.
//
// Reflecting over a custom marshaler's own fields would describe the struct
// rather than the JSON, so the generator refuses such a type unless it
// implements this. The refusal is the point: a silently wrong schema is worse
// than no schema, and it would be wrong in exactly the place a consumer trusts.
type Shaper interface {
	JSONSchemaShape() any
}

// Options names the document the generator produces.
type Options struct {
	ID          string
	Title       string
	Description string
}

var (
	marshalerType = reflect.TypeOf((*json.Marshaler)(nil)).Elem()
	shaperType    = reflect.TypeOf((*Shaper)(nil)).Elem()
	rawType       = reflect.TypeOf(json.RawMessage(nil))
)

// For generates a schema document for a Go type. Named struct types are hoisted
// into $defs and referenced, which keeps a recursive type such as an
// application content tree finite and keeps a repeated one described once.
func For(target reflect.Type, opts Options) (*Schema, error) {
	generator := &generator{defs: Defs{}, names: map[reflect.Type]string{}, taken: map[string]reflect.Type{}}
	body, err := generator.schemaFor(target, "$")
	if err != nil {
		return nil, err
	}
	document := *generator.inlineRoot(body)
	document.Version = Vocabulary
	document.ID = opts.ID
	document.Title = opts.Title
	document.Description = opts.Description
	if len(generator.defs) > 0 {
		document.Defs = generator.defs
	}
	return &document, nil
}

// inlineRoot puts the root type's own body at the top of the document instead of
// a reference into $defs. A published schema should open with the shape it
// describes; a document whose root is "$ref" reads as indirection for no gain,
// and the constants that identify a document could then only be pinned by
// reaching into a definition.
//
// A definition nothing else refers to is removed, since the body replaced it. A
// recursive type keeps its definition, because its own descendants still point
// at it.
func (g *generator) inlineRoot(body *Schema) *Schema {
	name, isRef := strings.CutPrefix(body.Ref, "#/$defs/")
	if !isRef {
		return body
	}
	definition, ok := g.defs[name]
	if !ok {
		return body
	}
	if g.referenceCount(body.Ref) == 0 {
		delete(g.defs, name)
	}
	inlined := *definition
	inlined.Title = ""
	return &inlined
}

// referenceCount counts uses of a reference from inside $defs, which is every
// use except the root's own.
func (g *generator) referenceCount(ref string) int {
	count := 0
	var walk func(*Schema)
	walk = func(schema *Schema) {
		if schema == nil {
			return
		}
		if schema.Ref == ref {
			count++
		}
		for _, property := range schema.Properties {
			walk(property)
		}
		walk(schema.Items)
		walk(schema.AdditionalProperties)
	}
	for _, definition := range g.defs {
		walk(definition)
	}
	return count
}

type generator struct {
	defs  Defs
	names map[reflect.Type]string
	taken map[string]reflect.Type
	// stack carries the field path being generated, so an unsupported type is
	// reported where a reader can find it rather than by Go type name alone.
	stack []string
}

func (g *generator) schemaFor(target reflect.Type, path string) (*Schema, error) {
	g.stack = append(g.stack, path)
	defer func() { g.stack = g.stack[:len(g.stack)-1] }()

	if target == rawType {
		return &Schema{}, nil
	}
	if shape, ok := g.shapeOf(target); ok {
		return g.schemaFor(shape, path)
	}
	if err := g.rejectOpaqueMarshaler(target); err != nil {
		return nil, err
	}

	switch target.Kind() {
	case reflect.Pointer:
		return g.schemaFor(target.Elem(), path)
	case reflect.Bool:
		return &Schema{Type: TypeSet{"boolean"}}, nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return &Schema{Type: TypeSet{"integer"}}, nil
	case reflect.Float32, reflect.Float64:
		return &Schema{Type: TypeSet{"number"}}, nil
	case reflect.String:
		return &Schema{Type: TypeSet{"string"}}, nil
	case reflect.Interface:
		// An "any" field accepts whatever the producer put there. An empty
		// schema says exactly that, rather than pretending to a shape.
		return &Schema{}, nil
	case reflect.Slice, reflect.Array:
		if target.Kind() == reflect.Slice && target.Elem().Kind() == reflect.Uint8 {
			return &Schema{Type: TypeSet{"string"}}, nil
		}
		items, err := g.schemaFor(target.Elem(), path+"[]")
		if err != nil {
			return nil, err
		}
		return &Schema{Type: TypeSet{"array"}, Items: items}, nil
	case reflect.Map:
		if target.Key().Kind() != reflect.String {
			return nil, g.errorf("map key is %s, and JSON object keys are strings", target.Key().Kind())
		}
		values, err := g.schemaFor(target.Elem(), path+"{}")
		if err != nil {
			return nil, err
		}
		schema := &Schema{Type: TypeSet{"object"}}
		// A map to "any" constrains nothing, so saying so adds noise.
		if values.isPermissive() {
			return schema, nil
		}
		schema.AdditionalProperties = values
		return schema, nil
	case reflect.Struct:
		return g.structSchema(target, path)
	default:
		return nil, g.errorf("%s is not representable in JSON", target.Kind())
	}
}

// structSchema hoists a named struct into $defs and returns a reference to it.
// The definition is registered before its fields are generated so that a type
// that reaches itself resolves rather than recursing forever.
func (g *generator) structSchema(target reflect.Type, path string) (*Schema, error) {
	if target.Name() == "" {
		return g.structBody(target, path)
	}
	if name, ok := g.names[target]; ok {
		return &Schema{Ref: "#/$defs/" + name}, nil
	}
	name := g.defName(target)
	g.names[target] = name
	g.taken[name] = target
	g.defs[name] = &Schema{}
	body, err := g.structBody(target, path)
	if err != nil {
		return nil, err
	}
	body.Title = target.Name()
	*g.defs[name] = *body
	return &Schema{Ref: "#/$defs/" + name}, nil
}

func (g *generator) structBody(target reflect.Type, path string) (*Schema, error) {
	schema := &Schema{Type: TypeSet{"object"}, Properties: Defs{}}
	if err := g.collectFields(target, path, schema); err != nil {
		return nil, err
	}
	if len(schema.Properties) == 0 {
		schema.Properties = nil
	}
	sort.Strings(schema.Required)
	return schema, nil
}

// collectFields mirrors encoding/json's field walk: unexported and "-" fields
// are skipped, and an embedded struct without a JSON name contributes its own
// fields to the enclosing object.
func (g *generator) collectFields(target reflect.Type, path string, schema *Schema) error {
	for index := 0; index < target.NumField(); index++ {
		field := target.Field(index)
		tag := field.Tag.Get("json")
		if tag == "-" {
			continue
		}
		name, options := parseTag(tag)
		if field.Anonymous && name == "" {
			embedded := field.Type
			throughPointer := false
			for embedded.Kind() == reflect.Pointer {
				embedded, throughPointer = embedded.Elem(), true
			}
			if embedded.Kind() == reflect.Struct {
				// An embedded pointer contributes nothing at all when it is
				// nil, so none of the fields it promotes can be required. The
				// enclosing object legitimately encodes as {}, and a schema that
				// demanded those members would reject it.
				before := len(schema.Required)
				if err := g.collectFields(embedded, path, schema); err != nil {
					return err
				}
				if throughPointer {
					schema.Required = schema.Required[:before]
				}
				continue
			}
		}
		if !field.IsExported() {
			continue
		}
		if name == "" {
			name = field.Name
		}
		if _, exists := schema.Properties[name]; exists {
			return g.errorf("field %q is declared twice", name)
		}

		property, err := g.fieldSchema(field, options, path+"."+name)
		if err != nil {
			return err
		}
		// A field may opt into carrying the one sentence a consumer cannot infer
		// from its type or name. The text comes from the type that produces the
		// output, so it cannot drift from the field it describes the way a
		// hand-written schema would. A field without the tag stays undescribed.
		property.Description = field.Tag.Get("description")
		schema.Properties[name] = property

		// The contract distinguishes an absent optional field from a present
		// zero value, and the omit options are exactly what decide which a
		// field is. omitzero is the struct-valued counterpart of omitempty:
		// omitempty never omits a struct, so a Reported carrier has to declare
		// omitzero to be optional, and the schema must agree or it will demand
		// a property the encoder does not write. A field the producer emits
		// every run yet that stored documents may lack says so with the
		// contract tag instead, because leaving it out of the output would
		// change the answer.
		if !options.has("omitempty") && !options.has("omitzero") && !declaredOptional(field) {
			schema.Required = append(schema.Required, name)
		}
	}
	return nil
}

func (g *generator) fieldSchema(field reflect.StructField, options tagOptions, path string) (*Schema, error) {
	property, err := g.quotedOrPlainSchema(field, options, path)
	if err != nil {
		return nil, err
	}
	// A required field of a nil-able kind still encodes as null when the
	// producer left it nil. docs/json-contract.md says so for
	// collections, and a version pointer relies on it, so the schema admits null
	// rather than rejecting output the CLIs legitimately write.
	if !options.has("omitempty") && !options.has("omitzero") {
		if isNilable(field.Type) {
			return nullable(property), nil
		}
		return property, nil
	}
	// An omit option decides only whether the field is written, and for a
	// pointer it governs the pointer. What the encoder writes for a set pointer
	// is the pointed-to value, so a set pointer to a nil slice or map encodes as
	// null: omitting never applies to the collection behind it. A direct slice
	// or map with an omit option is omitted when nil, so its present form is
	// never null, and a set pointer to a struct or scalar is never null either.
	if pointerToNilable(field.Type) {
		return nullable(property), nil
	}
	return property, nil
}

// quotedOrPlainSchema applies the ",string" option the way encoding/json does.
//
// The option quotes only strings, booleans, and numbers. encoding/json ignores
// it for every other kind, so describing such a field as a string would be a
// confident lie: a []int with the option still encodes as an array.
func (g *generator) quotedOrPlainSchema(field reflect.StructField, options tagOptions, path string) (*Schema, error) {
	if options.has("string") && quotable(field.Type) {
		return &Schema{Type: TypeSet{"string"}}, nil
	}
	return g.schemaFor(field.Type, path)
}

// nullable widens a schema to admit null.
//
// A reference cannot simply gain "null" in its type: "$ref" beside "type" means
// both constraints hold, and a reference to an object is never null. The
// nullable form of a reference is therefore a choice between the reference and
// null.
func nullable(property *Schema) *Schema {
	if property.Ref != "" {
		return &Schema{AnyOf: []*Schema{{Ref: property.Ref}, {Type: TypeSet{"null"}}}}
	}
	if len(property.Type) == 0 {
		// An unconstrained schema already admits null.
		return property
	}
	widened := *property
	widened.Type = append(append(TypeSet{}, property.Type...), "null")
	return &widened
}

// quotable reports whether encoding/json honours the ",string" option for a
// type. A pointer is followed, because the option applies to the pointed-at
// value.
func quotable(target reflect.Type) bool {
	for target.Kind() == reflect.Pointer {
		target = target.Elem()
	}
	switch target.Kind() {
	case reflect.String, reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return true
	default:
		return false
	}
}

// rejectOpaqueMarshaler refuses a type whose JSON is written by hand without a
// declared shape. See Shaper.
func (g *generator) rejectOpaqueMarshaler(target reflect.Type) error {
	if !implements(target, marshalerType) {
		return nil
	}
	return g.errorf("%s implements json.Marshaler, so its JSON shape is not its struct shape; "+
		"give it a JSONSchemaShape method returning a value with the tags it actually writes", target)
}

func (g *generator) shapeOf(target reflect.Type) (reflect.Type, bool) {
	if !implements(target, shaperType) {
		return nil, false
	}
	// Allocate the receiver. A zero *T is nil and panics when invoking a
	// value-receiver method through its promoted pointer method set.
	receiver := reflect.New(target)
	if target.Kind() == reflect.Pointer {
		receiver = reflect.New(target.Elem())
	}
	value := receiver.Interface().(Shaper).JSONSchemaShape()
	return reflect.TypeOf(value), true
}

// implements reports whether the type or its pointer satisfies an interface,
// matching how encoding/json looks for a marshaler on an addressable value.
func implements(target, iface reflect.Type) bool {
	return target.Implements(iface) || reflect.PointerTo(target).Implements(iface)
}

// defName is the $defs key for a type. The package-qualified Go name is stable
// and readable; a collision between packages falls back to the import path so
// two different types can never share one definition.
func (g *generator) defName(target reflect.Type) string {
	name := sanitize(target.String())
	if existing, taken := g.taken[name]; !taken || existing == target {
		return name
	}
	return sanitize(strings.TrimPrefix(target.PkgPath(), "github.com/hajekt2/ccmlens/") + "." + target.Name())
}

func sanitize(name string) string {
	return strings.NewReplacer("/", ".", "[", "-", "]", "-", "*", "", " ", "").Replace(name)
}

// errorf reports a failure at the deepest path reached. Each stack entry
// already carries its full path, so naming the innermost one locates the field
// without restating every ancestor.
func (g *generator) errorf(format string, args ...any) error {
	where := "$"
	if len(g.stack) > 0 {
		where = g.stack[len(g.stack)-1]
	}
	return fmt.Errorf("%s: %s", where, fmt.Sprintf(format, args...))
}

func (s *Schema) isPermissive() bool {
	return s.Ref == "" && len(s.Type) == 0 && s.Properties == nil && s.Items == nil && s.Enum == nil
}

func isNilable(target reflect.Type) bool {
	switch target.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Map:
		return true
	default:
		return false
	}
}

// pointerToNilable reports whether a field is a pointer whose pointed-to value
// is itself nil-able, so that a set pointer can encode null. Pointers are
// followed through every level: a set pointer to a nil pointer is also null.
func pointerToNilable(target reflect.Type) bool {
	if target.Kind() != reflect.Pointer {
		return false
	}
	for target.Kind() == reflect.Pointer {
		target = target.Elem()
	}
	switch target.Kind() {
	case reflect.Slice, reflect.Map:
		return true
	default:
		return false
	}
}

type tagOptions []string

// contractTag names what a field says about the published schema, as opposed to
// the "json" tag that says what the encoder writes.
const contractTag = "jsonschema"

// declaredOptional reports a field that the producer emits on every run but the
// published contract still treats as optional.
//
// The omit options cannot say this, because they change the output: a count that
// has to read zero would disappear with omitempty. What has to stay open is the
// consumer's check. A document saved before the field was added has no such
// member, and the published rule is that a minor release adds optional fields a
// consumer ignores, so a schema that demanded a new member would reject a stored
// document that nothing about the release invalidated.
func declaredOptional(field reflect.StructField) bool {
	return tagOptions(strings.Split(field.Tag.Get(contractTag), ",")).has("optional")
}

func parseTag(tag string) (string, tagOptions) {
	parts := strings.Split(tag, ",")
	if len(parts) == 0 {
		return "", nil
	}
	return parts[0], tagOptions(parts[1:])
}

func (o tagOptions) has(name string) bool {
	for _, option := range o {
		if option == name {
			return true
		}
	}
	return false
}
