package openrtb

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"unsafe"
)

// Extension is an OpenRTB ext object: its top-level keys mapped to values that are encoded only
// with the rest of the payload. Keys decoded from JSON hold a json.RawMessage until something reads them.
//
// Any number of structs can share one Extension: Put writes a struct's fields under their json
// names and leaves every other key alone, and Get reads any struct back out of whichever keys are present.
type Extension map[string]any

// UnmarshalJSON keeps each top-level value as raw JSON, so a key is decoded only if something reads it.
func (e *Extension) UnmarshalJSON(data []byte) error {
	if e == nil {
		return errors.New("openrtb.Extension: UnmarshalJSON on nil pointer")
	}
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		*e = nil
		return nil
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("openrtb.Extension: %w", err)
	}
	ext := make(Extension, len(raw))
	for k, v := range raw {
		ext[k] = v
	}
	*e = ext
	return nil
}

// ParseExt decodes a raw JSON object into an Extension, keeping each value as raw JSON.
func ParseExt(raw []byte) (Extension, error) {
	var e Extension
	if err := json.Unmarshal(raw, &e); err != nil {
		return nil, err
	}
	return e, nil
}

// MustParseExt is ParseExt for literals known to be valid, such as test fixtures; it panics on invalid JSON.
func MustParseExt(raw string) Extension {
	e, err := ParseExt([]byte(raw))
	if err != nil {
		panic(err)
	}
	return e
}

// Set stores v under key.
func (e *Extension) Set(key string, v any) {
	if *e == nil {
		*e = Extension{}
	}
	(*e)[key] = v
}

// Delete removes key.
func (e Extension) Delete(key string) {
	delete(e, key)
}

// Put writes v's fields into e under their json names, by the encoding/json rules for tags, "-",
// omitempty and embedded structs. A field omitempty would drop deletes its key, so v decides its own
// keys and nothing else. v must be a struct or a pointer to one; a nil pointer writes nothing.
func Put(e *Extension, v any) error {
	rv := reflect.ValueOf(v)
	for rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return fmt.Errorf("openrtb.Put: %T is not a struct", v)
	}

	if !rv.CanAddr() {
		addressable := reflect.New(rv.Type()).Elem()
		addressable.Set(rv)
		rv = addressable
	}

	if *e == nil {
		*e = Extension{}
	}
	for _, f := range cachedFields(rv.Type()) {
		fv, ok := fieldByIndex(rv, f.index)
		if !ok {
			continue
		}
		if f.omitEmpty && isEmptyValue(fv) {
			delete(*e, f.name)
			continue
		}
		(*e)[f.name] = exported(fv).Interface()
	}
	return nil
}

// ExtOf is a new Extension holding v's fields, by the rules of Put.
func ExtOf(v any) (Extension, error) {
	var e Extension
	if err := Put(&e, v); err != nil {
		return nil, err
	}
	return e, nil
}

// PutRaw writes the top-level keys of a raw JSON object into e, each kept as raw JSON.
func PutRaw(e *Extension, raw json.RawMessage) error {
	var kv map[string]json.RawMessage
	if err := json.Unmarshal(raw, &kv); err != nil {
		return fmt.Errorf("openrtb.PutRaw: %w", err)
	}
	if kv == nil {
		return errors.New("openrtb.PutRaw: JSON null is not an object")
	}
	if *e == nil {
		*e = make(Extension, len(kv))
	}
	for k, v := range kv {
		(*e)[k] = v
	}
	return nil
}

// Get builds a T from the keys of e that T has fields for, whoever put them there. A value already of
// the field's type is assigned as is, raw JSON is decoded into the field, and any other value is
// converted by a JSON round trip of that one key. T must be a struct or a pointer to one.
func Get[T any](e Extension) (T, error) {
	var out T
	target := reflect.ValueOf(&out).Elem()
	if target.Kind() == reflect.Pointer {
		target.Set(reflect.New(target.Type().Elem()))
		target = target.Elem()
	}
	if err := fill(e, target); err != nil {
		return out, fmt.Errorf("openrtb.Get: %w", err)
	}
	return out, nil
}

// Decode fills the struct v points to from e, by the rules of Get, leaving fields with no key as they are.
func Decode(e Extension, v any) error {
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return fmt.Errorf("openrtb.Decode: %T is not a non-nil pointer", v)
	}
	if err := fill(e, rv.Elem()); err != nil {
		return fmt.Errorf("openrtb.Decode: %w", err)
	}
	return nil
}

func fill(e Extension, target reflect.Value) error {
	if target.Kind() != reflect.Struct {
		return fmt.Errorf("%s is not a struct", target.Type())
	}
	for _, f := range cachedFields(target.Type()) {
		val, ok := e[f.name]
		if !ok {
			continue
		}
		dst, err := allocFieldByIndex(target, f.index)
		if err == nil {
			err = assign(dst, val)
		}
		if err != nil {
			return fmt.Errorf("%q: %w", f.name, err)
		}
	}
	return nil
}

// Value returns the value under key as a T, by the same rules Get applies to a field.
func Value[T any](e Extension, key string) (T, bool, error) {
	var out T
	val, ok := e[key]
	if !ok {
		return out, false, nil
	}
	if err := assign(reflect.ValueOf(&out).Elem(), val); err != nil {
		return out, true, fmt.Errorf("openrtb.Value: %q: %w", key, err)
	}
	return out, true, nil
}

var rawMessageType = reflect.TypeOf(json.RawMessage(nil))

func assign(dst reflect.Value, val any) error {
	dst = exported(dst)
	if val == nil {
		dst.Set(reflect.Zero(dst.Type()))
		return nil
	}
	if raw, ok := val.(json.RawMessage); ok && dst.Type() != rawMessageType {
		return json.Unmarshal(raw, dst.Addr().Interface())
	}

	src := reflect.ValueOf(val)
	if src.Type().AssignableTo(dst.Type()) {
		dst.Set(src)
		return nil
	}
	b, err := json.Marshal(val)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, dst.Addr().Interface())
}

type extField struct {
	name      string
	index     []int
	omitEmpty bool
	tagged    bool
	depth     int
}

var fieldCache sync.Map // reflect.Type -> []extField

func cachedFields(t reflect.Type) []extField {
	if f, ok := fieldCache.Load(t); ok {
		return f.([]extField)
	}
	f, _ := fieldCache.LoadOrStore(t, typeFields(t))
	return f.([]extField)
}

// typeFields lists the fields encoding/json would encode for t, with embedded structs flattened and
// name clashes settled the same way: the shallowest field wins, a tagged one breaks a tie, and an
// unbroken tie drops the name.
func typeFields(t reflect.Type) []extField {
	var all []extField
	collectFields(t, nil, 0, map[reflect.Type]bool{}, &all)

	byName := map[string][]extField{}
	var order []string
	for _, f := range all {
		if _, seen := byName[f.name]; !seen {
			order = append(order, f.name)
		}
		byName[f.name] = append(byName[f.name], f)
	}

	fields := make([]extField, 0, len(order))
	for _, name := range order {
		if f, ok := dominantField(byName[name]); ok {
			fields = append(fields, f)
		}
	}
	return fields
}

func collectFields(t reflect.Type, index []int, depth int, visiting map[reflect.Type]bool, out *[]extField) {
	if visiting[t] {
		return
	}
	visiting[t] = true
	defer delete(visiting, t)

	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		ft := sf.Type
		if ft.Kind() == reflect.Pointer {
			ft = ft.Elem()
		}
		if sf.Anonymous {
			if !sf.IsExported() && ft.Kind() != reflect.Struct {
				continue
			}
		} else if !sf.IsExported() {
			continue
		}

		tag := sf.Tag.Get("json")
		if tag == "-" {
			continue
		}
		name, opts, _ := strings.Cut(tag, ",")
		fieldIndex := append(append([]int(nil), index...), i)

		if sf.Anonymous && name == "" && ft.Kind() == reflect.Struct {
			collectFields(ft, fieldIndex, depth+1, visiting, out)
			continue
		}
		tagged := name != ""
		if !tagged {
			name = sf.Name
		}
		*out = append(*out, extField{
			name:      name,
			index:     fieldIndex,
			omitEmpty: hasOption(opts, "omitempty"),
			tagged:    tagged,
			depth:     depth,
		})
	}
}

func dominantField(candidates []extField) (extField, bool) {
	minDepth := candidates[0].depth
	for _, f := range candidates[1:] {
		minDepth = min(minDepth, f.depth)
	}

	var shallowest []extField
	for _, f := range candidates {
		if f.depth == minDepth {
			shallowest = append(shallowest, f)
		}
	}
	if len(shallowest) == 1 {
		return shallowest[0], true
	}

	var tagged []extField
	for _, f := range shallowest {
		if f.tagged {
			tagged = append(tagged, f)
		}
	}
	if len(tagged) == 1 {
		return tagged[0], true
	}
	return extField{}, false
}

func hasOption(opts, option string) bool {
	for opts != "" {
		var opt string
		opt, opts, _ = strings.Cut(opts, ",")
		if opt == option {
			return true
		}
	}
	return false
}

// fieldByIndex reads a possibly embedded field, reporting false when a nil embedded pointer hides it.
func fieldByIndex(v reflect.Value, index []int) (reflect.Value, bool) {
	for i, x := range index {
		if i > 0 && v.Kind() == reflect.Pointer {
			if v.IsNil() {
				return reflect.Value{}, false
			}
			v = v.Elem()
		}
		v = v.Field(x)
	}
	return v, true
}

// allocFieldByIndex reaches a possibly embedded field for writing, allocating nil embedded pointers on the way.
func allocFieldByIndex(v reflect.Value, index []int) (reflect.Value, error) {
	for i, x := range index {
		if i > 0 && v.Kind() == reflect.Pointer {
			if v.IsNil() {
				if !v.CanSet() {
					return reflect.Value{}, fmt.Errorf("cannot set embedded pointer to unexported struct %s", v.Type().Elem())
				}
				v.Set(reflect.New(v.Type().Elem()))
			}
			v = v.Elem()
		}
		v = v.Field(x)
	}
	return v, nil
}

// exported lifts the read-only flag reflect puts on a field reached through an unexported embedded
// struct, which encoding/json encodes under the struct's tag; v must be addressable.
func exported(v reflect.Value) reflect.Value {
	if v.CanInterface() || !v.CanAddr() {
		return v
	}
	return reflect.NewAt(v.Type(), unsafe.Pointer(v.UnsafeAddr())).Elem()
}

func isEmptyValue(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Array, reflect.Map, reflect.Slice, reflect.String:
		return v.Len() == 0
	case reflect.Bool:
		return !v.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return v.Int() == 0
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return v.Uint() == 0
	case reflect.Float32, reflect.Float64:
		return v.Float() == 0
	case reflect.Interface, reflect.Pointer:
		return v.IsNil()
	default:
		return false
	}
}
