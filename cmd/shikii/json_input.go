package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// decodeStrictObject is the one reader of a JSON object an agent sends (the CLI's standard input and the HTTP bodies behind the MCP
// tools). Unknown keys are refused, and the refusal is an *unknownFieldError: it says which object held the key, which fields that
// object takes and where a field of that name does belong, so the agent's next call can be right. Decoding and trailing data are
// returned separately so each entry keeps its own errors. The error is worded here (jsonReadError) and nowhere else: an entry
// puts its own words in front of it and never rewords it, so every entry answers the same input with the same sentence.
func decodeStrictObject(data []byte, target any) (err error, extra bool) {
	// A byte order mark before the JSON (a file an editor saved, sent through a pipe) is not part of it: it was answered with
	// "malformed (at byte 3)", which names no cause an agent can see.
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	// encoding/json reads a byte that is not UTF-8 as U+FFFD without an error, and what an agent sends as an observation is kept as a
	// source: it would be saved changed and reported complete. Refuse it, where it is.
	if err := checkJSONText(data); err != nil {
		return err, false
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(target); err != nil {
		return jsonReadError(err, data, target), false
	}
	if err := notAnObject(data, target); err != nil {
		return err, false
	}
	if err := duplicateKeyError(data, target); err != nil {
		return err, false
	}
	var trailing any
	return nil, dec.Decode(&trailing) != io.EOF
}

// checkJSONText refuses text that encoding/json would silently replace with U+FFFD.
func checkJSONText(data []byte) error {
	if at := firstInvalidUTF8(data); at >= 0 {
		return fmt.Errorf("the JSON is not valid UTF-8 (the first bad byte is byte %d): send the text as UTF-8; shikii keeps what it is sent as it was, so it does not replace the byte", at+1)
	}
	if at := unpairedSurrogate(data); at >= 0 {
		return fmt.Errorf("the JSON has an unpaired surrogate at byte %d: send a complete Unicode character or a pair of escapes", at+1)
	}
	return nil
}

// unpairedSurrogate returns the first unmatched UTF-16 escape, or -1. Skip escaped
// backslashes and leave malformed escape syntax to the JSON decoder.
func unpairedSurrogate(data []byte) int {
	unit := func(b []byte) rune {
		if len(b) < 6 || b[0] != '\\' || b[1] != 'u' {
			return -1
		}
		n, err := strconv.ParseUint(string(b[2:6]), 16, 16)
		if err != nil {
			return -1
		}
		return rune(n)
	}
	for i := 0; i < len(data); i++ {
		if data[i] != '\\' {
			continue
		}
		if r := unit(data[i:]); utf16.IsSurrogate(r) {
			if utf16.DecodeRune(r, unit(data[i+6:])) == utf8.RuneError {
				return i
			}
			i += 11 // both six-byte escapes
		} else {
			i++ // skip the escaped byte
		}
	}
	return -1
}

// firstInvalidUTF8 is the offset of the first byte of data that is not part of valid UTF-8, or -1.
func firstInvalidUTF8(data []byte) int {
	for i := 0; i < len(data); {
		r, size := utf8.DecodeRune(data[i:])
		if r == utf8.RuneError && size <= 1 {
			return i
		}
		i += size
	}
	return -1
}

// noJSON reports whether an input holds no JSON at all: nothing, white space, or a byte order mark with nothing after it. The
// entries that answer an empty standard input with their forms ask this, so a mark alone gets the same answer as nothing.
func noJSON(data []byte) bool {
	return len(bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))) == 0
}

// decodeObject reads the JSON object of an entry that passes over keys it does not know: the decision API (decide, label, tune),
// which the MCP tools shikii_decide, shikii_label and shikii_tune reach, and the entries the page calls (redo, the tune actions,
// restoring answers, wiki claims). What it cannot read is worded by the same reader as decodeStrictObject. Before, these entries
// read their bodies on their own and answered in encoding/json's words ("bad json: json: cannot unmarshal string into Go struct
// field .inputs of type map[string]string").
func decodeObject(body io.Reader, target any) error {
	data, err := io.ReadAll(body)
	if err != nil {
		return err // the transport's own failure (a body over its limit): the entry answers it
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")) // a byte order mark before the JSON is not part of it, as in decodeStrictObject
	if err := checkJSONText(data); err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(target); err != nil {
		return jsonReadError(err, data, target)
	}
	if err := notAnObject(data, target); err != nil {
		return err
	}
	if err := duplicateKeyError(data, target); err != nil {
		return err
	}
	var trailing any
	if dec.Decode(&trailing) != io.EOF {
		return errors.New("send exactly one JSON object, with nothing after it")
	}
	return nil
}

// writeBodyErr answers a body decodeObject could not read: 413 with the bound when it was over it, otherwise 400 in the reader's
// words. Each entry wrote its own answer, and only decide said that the body was too large (audit of 0.31.0).
func writeBodyErr(w http.ResponseWriter, err error) {
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		writeErr(w, 413, fmt.Errorf("body larger than %d bytes", tooBig.Limit))
		return
	}
	writeErr(w, 400, fmt.Errorf("bad json: %w", err))
}

// notAnObject refuses null where an object goes. encoding/json reads null into any value without a word, so the entry went on
// with an empty request and answered about a field that was missing.
func notAnObject(data []byte, target any) error {
	if bytes.HasPrefix(bytes.TrimLeftFunc(data, unicode.IsSpace), []byte("null")) {
		return &fieldTypeError{Want: jsonShapeName(reflect.TypeOf(target)), Got: "null"}
	}
	return nil
}

// jsonReadError puts a failure to read an agent's JSON in the words of the JSON. Before, each entry worded it or did not: work
// said where the JSON was malformed, while reflect, wiki and the HTTP bodies passed on encoding/json's "invalid character '}'
// looking for beginning of object key string", and an input that was cut off came back as "unexpected EOF" everywhere (audit of
// 0.31.0). What comes back is one of the reader's own answers: a *malformedJSONError, a *fieldTypeError (also for no JSON at all
// and for null) or an *unknownFieldError; anything else keeps its cause behind "cannot read the JSON".
func jsonReadError(err error, data []byte, target any) error {
	var wrongType *json.UnmarshalTypeError
	var syntax *json.SyntaxError
	var badTime *time.ParseError
	switch {
	case errors.As(err, &badTime):
		// encoding/json returns time's own words ('parsing time "2026-11-15" as "2006-01-02T15:04:05Z07:00": cannot parse "" as
		// "T"'), which name neither the field nor its form (Codex sent a date alone as observed_at, 2026-11-15)
		var value any
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.UseNumber()
		field := ""
		if dec.Decode(&value) == nil {
			field = timeFieldPath(value, reflect.TypeOf(target), "", badTime.Value, 0)
		}
		return &timeValueError{Field: field, Got: badTime.Value}
	case errors.As(err, &wrongType):
		return &fieldTypeError{Field: indexedJSONPath(wrongType.Field, reflect.TypeOf(target)), Want: jsonShapeName(wrongType.Type), Got: wrongType.Value}
	case errors.As(err, &syntax):
		return &malformedJSONError{Offset: syntax.Offset}
	case errors.Is(err, io.ErrUnexpectedEOF):
		// the input stops inside its value (a here-document or a pipe that was cut): the place is where the text ends
		return &malformedJSONError{Offset: int64(len(bytes.TrimRightFunc(data, unicode.IsSpace))), Ends: true}
	case errors.Is(err, io.EOF):
		// no JSON at all (an empty body; the CLI answers an empty standard input before the reader is asked)
		return &fieldTypeError{Want: jsonShapeName(reflect.TypeOf(target)), Got: "nothing"}
	}
	explained := explainUnknownField(err, data, target)
	var unknown *unknownFieldError
	switch {
	case errors.As(explained, &unknown):
		return unknown
	case strings.HasPrefix(err.Error(), "json: unknown field "): // a key the walk could not place (a type that reads its own JSON)
		return fmt.Errorf("the JSON has an unknown key: %s", strings.TrimPrefix(err.Error(), "json: unknown field "))
	}
	return fmt.Errorf("cannot read the JSON: %v", err)
}

// timeValueError is a time that is not in the form a time field reads, with the field that held it.
type timeValueError struct {
	Field string // the path of the value, e.g. observation.observed_at; "" when the walk could not place it
	Got   string // what was sent
}

func (e *timeValueError) Error() string {
	where := "a time"
	if e.Field != "" {
		where = e.Field
	}
	return fmt.Sprintf("%s takes a date and time in RFC 3339, for example \"2026-11-15T09:30:00Z\" or \"2026-11-15T09:30:00+09:00\"; %q is not one", where, e.Got)
}

var timeType = reflect.TypeOf(time.Time{})

// timeFieldPath walks the decoded input along the target's type and returns the path of the first time field that holds want.
func timeFieldPath(value any, t reflect.Type, path, want string, depth int) string {
	if t == nil || depth > 32 {
		return ""
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == timeType {
		if s, ok := value.(string); ok && s == want {
			return path
		}
		return ""
	}
	switch t.Kind() {
	case reflect.Struct:
		object := jsonObjectType(t)
		entries, ok := value.(map[string]any)
		if object == nil || !ok {
			return ""
		}
		fields := jsonFieldsOf(object)
		keys := make([]string, 0, len(entries))
		for key := range entries {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if f, known := jsonFieldNamed(fields, key); known {
				if found := timeFieldPath(entries[key], f.typ, joinJSONPath(path, key), want, depth+1); found != "" {
					return found
				}
			}
		}
	case reflect.Slice, reflect.Array:
		list, _ := value.([]any)
		for i, element := range list {
			if found := timeFieldPath(element, t.Elem(), path+"["+strconv.Itoa(i)+"]", want, depth+1); found != "" {
				return found
			}
		}
	case reflect.Map:
		entries, _ := value.(map[string]any)
		keys := make([]string, 0, len(entries))
		for key := range entries {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if found := timeFieldPath(entries[key], t.Elem(), joinJSONPath(path, key), want, depth+1); found != "" {
				return found
			}
		}
	}
	return ""
}

// malformedJSONError is JSON that does not parse, with the place where the reading stopped.
type malformedJSONError struct {
	Offset int64 // how many bytes were read when the reading stopped
	Ends   bool  // the input ended there, before its value was closed
}

func (e *malformedJSONError) Error() string {
	if e.Ends {
		return fmt.Sprintf("the JSON is malformed (at byte %d: the input ends there, before the JSON is closed; send the whole object)", e.Offset)
	}
	return fmt.Sprintf("the JSON is malformed (at byte %d)", e.Offset)
}

// fieldTypeError is a value of the wrong JSON type, in the words of the JSON: encoding/json says "cannot unmarshal string into Go
// struct field workRequest.result.evidence of type []string", which names the program's types to an agent that sent JSON.
type fieldTypeError struct {
	Field string // the path of the value, e.g. result.evidence; "" is the whole input
	Want  string // what goes there
	Got   string // what was sent: string, number, object, array, bool
}

func (e *fieldTypeError) Error() string {
	if e.Field == "" {
		return fmt.Sprintf("pass the JSON as %s (got %s)", e.Want, e.Got)
	}
	return fmt.Sprintf("pass the JSON %s as %s (got %s)", e.Field, e.Want, e.Got)
}

// indexedJSONPath writes encoding/json's path of a value (notes.0.sources) the way the refusal of an unknown key writes a place
// (notes[0].sources): one way for both, so an agent reads them alike. The path is walked along the target's type, and a number is
// written as an index only where that type has an array. Everywhere else it is a key and stays one: a key 1 of an object read
// into a map was written measurements[1], as if the agent had sent an array (audit of 0.31.0).
func indexedJSONPath(path string, t reflect.Type) string {
	if path == "" {
		return ""
	}
	out := ""
	for _, part := range strings.Split(path, ".") {
		for t != nil && t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		if t != nil && (t.Kind() == reflect.Slice || t.Kind() == reflect.Array) {
			if _, err := strconv.Atoi(part); err == nil {
				out += "[" + part + "]"
				t = t.Elem()
				continue
			}
		}
		out = joinJSONPath(out, part)
		switch {
		case t == nil:
		case t.Kind() == reflect.Map:
			t = t.Elem()
		case jsonObjectType(t) != nil:
			if f, known := jsonFieldNamed(jsonFieldsOf(jsonObjectType(t)), part); known {
				t = f.typ
			} else {
				t = nil
			}
		default:
			t = nil // the type no longer says what is here: what follows is written as keys
		}
	}
	return out
}

// jsonShapeName says what JSON a Go type is read from.
func jsonShapeName(t reflect.Type) string {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Struct, reflect.Map:
		return "an object {\u2026}"
	case reflect.Slice, reflect.Array:
		return "an array [\u2026]"
	case reflect.String:
		return "a string"
	case reflect.Bool:
		return "true / false"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return "an integer"
	case reflect.Float32, reflect.Float64:
		return "a number"
	}
	return t.String()
}

// unknownFieldError is a refused key with what the agent needs to fix it. encoding/json names only the key; the place and the
// fields come from walking the same input along the target's type, so they can never drift from what the decoder accepts.
type unknownFieldError struct {
	Field   string   // the key as it was sent
	Path    string   // the object that held it: "" is the top level, otherwise e.g. notes[0].edits[0]
	Allowed []string // the fields that object takes, in declaration order
	Homes   []string // other objects of the same request that take a field of this name, e.g. work or wiki[]
	Hint    string   // where the values of that object come from (objectHints); Homes is not looked up when there is one
}

// objectHints says where the values of an object come from, for the objects an agent fills from a prepare reply. Without it, an
// unknown key there was answered with the other objects that take a key of that name: Codex sent the page_id of a prepared
// maintenance task in work.maintenance[], was told page_id is a field of maintenance (the argument of another operation, maintain),
// and reviewed the page through that operation instead of the task prepare had given it (2026-11-15).
var objectHints = map[reflect.Type]string{
	reflect.TypeOf(workMaintenance{}): "ref is the ref of a maintenance task in the prepare reply, such as maintenance1; the page and revision of that task come with it, so send only ref and reason; send blocked: true with the reason only when none of the page's original evidence can be read (when part can be read, send a review whose reason names what was not checked), and the batch then moves on past that page",
}

func (e *unknownFieldError) Error() string {
	where := "at the top level"
	if e.Path != "" {
		where = "in " + e.Path
	}
	text := fmt.Sprintf("unknown field %q %s; the fields there: %s", e.Field, where, strings.Join(e.Allowed, ", "))
	if e.Hint != "" {
		text += "; " + e.Hint
	}
	if len(e.Homes) > 0 {
		text += fmt.Sprintf("; %q is a field of %s", e.Field, strings.Join(e.Homes, ", "))
	}
	if e.Field == "project" && e.Path == "" {
		// The MCP server takes project out before the handlers read the arguments, so a project that reaches a reader came from the
		// CLI or the HTTP endpoint, which work on one project: the folder they run in.
		text += "; project is an argument of the MCP tools: here, run the command in the project's folder (for a worktree, the original project) and leave project out"
	}
	return text
}

// explainUnknownField turns encoding/json's `json: unknown field "x"` into an *unknownFieldError. Any other error, and an unknown key
// the walk cannot place (a type that reads its own JSON), is returned unchanged.
func explainUnknownField(err error, data []byte, target any) error {
	const prefix = "json: unknown field "
	if err == nil || !strings.HasPrefix(err.Error(), prefix) {
		return err
	}
	field, quoteErr := strconv.Unquote(strings.TrimPrefix(err.Error(), prefix))
	if quoteErr != nil {
		return err
	}
	var value any
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if dec.Decode(&value) != nil {
		return err
	}
	root := reflect.TypeOf(target)
	found := unknownFieldIn(value, root, "", field, 0)
	if found == nil {
		return err
	}
	here := indexlessPath(found.Path)
	for _, home := range fieldHomes(root, field) {
		if found.Hint == "" && home != here && len(found.Homes) < 3 {
			found.Homes = append(found.Homes, home)
		}
	}
	return found
}

type jsonField struct {
	name string
	typ  reflect.Type
}

var jsonUnmarshalerType = reflect.TypeFor[json.Unmarshaler]()

// jsonObjectType is the struct a JSON object is decoded into, or nil when the type reads its own JSON (time.Time, json.RawMessage)
// or is not a struct.
func jsonObjectType(t reflect.Type) reflect.Type {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct || t.Implements(jsonUnmarshalerType) || reflect.PointerTo(t).Implements(jsonUnmarshalerType) {
		return nil
	}
	return t
}

// jsonFieldsOf lists the keys encoding/json reads into a struct, in declaration order: exported fields under their tag names, and the
// fields of embedded structs in place.
func jsonFieldsOf(t reflect.Type) []jsonField {
	var out []jsonField
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		tag := f.Tag.Get("json")
		if tag == "-" {
			continue
		}
		name, _, _ := strings.Cut(tag, ",")
		if f.Anonymous && name == "" {
			if embedded := jsonObjectType(f.Type); embedded != nil {
				out = append(out, jsonFieldsOf(embedded)...)
				continue
			}
		}
		if !f.IsExported() {
			continue
		}
		if name == "" {
			name = f.Name
		}
		out = append(out, jsonField{name: name, typ: f.Type})
	}
	return out
}

// jsonFieldNamed finds a key the way encoding/json does: the exact name first, then any case.
func jsonFieldNamed(fields []jsonField, key string) (jsonField, bool) {
	for _, f := range fields {
		if f.name == key {
			return f, true
		}
	}
	for _, f := range fields {
		if strings.EqualFold(f.name, key) {
			return f, true
		}
	}
	return jsonField{}, false
}

func joinJSONPath(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

// unknownFieldIn walks the decoded input along the target's type and returns the first object holding the unknown key (keys are
// visited in sorted order, the object itself before the objects inside it).
func unknownFieldIn(value any, t reflect.Type, path, field string, depth int) *unknownFieldError {
	if depth > 32 {
		return nil
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Struct:
		object := jsonObjectType(t)
		entries, ok := value.(map[string]any)
		if object == nil || !ok {
			return nil
		}
		fields := jsonFieldsOf(object)
		if _, sent := entries[field]; sent {
			if _, known := jsonFieldNamed(fields, field); !known {
				allowed := make([]string, len(fields))
				for i, f := range fields {
					allowed[i] = f.name
				}
				return &unknownFieldError{Field: field, Path: path, Allowed: allowed, Hint: objectHints[t]}
			}
		}
		keys := make([]string, 0, len(entries))
		for key := range entries {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if f, known := jsonFieldNamed(fields, key); known {
				if found := unknownFieldIn(entries[key], f.typ, joinJSONPath(path, key), field, depth+1); found != nil {
					return found
				}
			}
		}
	case reflect.Slice, reflect.Array:
		list, ok := value.([]any)
		if !ok {
			return nil
		}
		for i, element := range list {
			if found := unknownFieldIn(element, t.Elem(), path+"["+strconv.Itoa(i)+"]", field, depth+1); found != nil {
				return found
			}
		}
	case reflect.Map:
		entries, ok := value.(map[string]any)
		if !ok {
			return nil
		}
		keys := make([]string, 0, len(entries))
		for key := range entries {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if found := unknownFieldIn(entries[key], t.Elem(), joinJSONPath(path, key), field, depth+1); found != nil {
				return found
			}
		}
	}
	return nil
}

// fieldHomes lists the objects of a request type that take a field of this name, as paths without indexes ("" is the top level,
// wiki[] an element of the wiki list), nearest first.
func fieldHomes(t reflect.Type, field string) []string {
	var homes []string
	seen := map[string]bool{}
	var walk func(t reflect.Type, path string, onPath map[reflect.Type]bool, depth int)
	walk = func(t reflect.Type, path string, onPath map[reflect.Type]bool, depth int) {
		for t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		switch t.Kind() {
		case reflect.Struct:
			object := jsonObjectType(t)
			if object == nil || onPath[object] || depth > 8 {
				return
			}
			onPath[object] = true
			defer delete(onPath, object)
			fields := jsonFieldsOf(object)
			for _, f := range fields {
				if f.name == field && path != "" && !seen[path] {
					seen[path] = true
					homes = append(homes, path)
				}
			}
			for _, f := range fields {
				walk(f.typ, joinJSONPath(path, f.name), onPath, depth+1)
			}
		case reflect.Slice, reflect.Array:
			walk(t.Elem(), path+"[]", onPath, depth)
		case reflect.Map:
			walk(t.Elem(), path+".*", onPath, depth)
		}
	}
	walk(t, "", map[reflect.Type]bool{}, 0)
	sort.SliceStable(homes, func(i, j int) bool { return strings.Count(homes[i], ".") < strings.Count(homes[j], ".") })
	return homes
}

// indexlessPath turns notes[0].edits[2] into notes[].edits[], the form fieldHomes uses.
func indexlessPath(path string) string {
	var out strings.Builder
	inIndex := false
	for _, r := range path {
		switch {
		case r == '[':
			inIndex = true
			out.WriteRune(r)
		case r == ']':
			inIndex = false
			out.WriteRune(r)
		case !inIndex:
			out.WriteRune(r)
		}
	}
	return out.String()
}

// duplicateKeyError is the refusal of JSON that holds the same key twice in one object (nil when it does not): both readers say it in the
// same words. encoding/json keeps the later value (and merges two objects), so the other one would be dropped without a word.
func duplicateKeyError(data []byte, target any) error {
	return duplicateKeyErrorWithin(data, target, "")
}

// duplicateKeyErrorWithin is duplicateKeyError for JSON that is a part of a larger message: within names that part (params), and the
// place a key is found twice is written from it ("in params", "in params.arguments"), not from the top level of the part, which is not
// the top level of the message.
func duplicateKeyErrorWithin(data []byte, target any, within string) error {
	path, key, found := firstDuplicateKey(data, target)
	if !found {
		return nil
	}
	where := "at the top level"
	switch {
	case within != "" && strings.HasPrefix(path, "["):
		where = "in " + within + path
	case within != "" && path != "":
		where = "in " + within + "." + path
	case within != "":
		where = "in " + within
	case path != "":
		where = "in " + path
	}
	return fmt.Errorf("the JSON has the key %q twice %s: send each key once (only one of the values would be kept)", key, where)
}

// firstDuplicateKey finds the first object of the first JSON value in data that holds the same key twice. The type the JSON is read
// into says what counts as the same: encoding/json fills the field of a struct from a key of any case (`result` and `RESULT` are one
// field), while the keys of a map that differ in case are different keys. In an object read into a struct every key is compared with
// its case folded (a key that is no field is dropped by encoding/json, but two such keys that differ in case are refused too); where
// the type is not known (an interface) only the same text counts. The empty key is a key like any other (found says whether one was
// found, since the key itself may be empty). The place is kept as a stack of its parts and written only when a key is found twice:
// written at every level, a body nested 10,000 deep held the square of its depth in paths.
func firstDuplicateKey(data []byte, target any) (path, key string, found bool) {
	dec := json.NewDecoder(bytes.NewReader(data))
	var parts []string // ".key" or "[i]"
	place := func() string {
		var b strings.Builder
		for i, p := range parts {
			if i == 0 && strings.HasPrefix(p, ".") {
				p = p[1:]
			}
			b.WriteString(p)
		}
		return b.String()
	}
	failed := false // json.Decoder.More reports true after a failed Token: without this a body that is not valid JSON never ends
	var walk func(t reflect.Type) bool
	walk = func(t reflect.Type) bool {
		for t != nil && t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		tok, err := dec.Token()
		if err != nil {
			failed = true
			return false
		}
		switch tok {
		case json.Delim('{'):
			fields := structFields(t)
			seen := map[string]bool{}
			for !failed && dec.More() {
				k, err := dec.Token()
				if err != nil {
					failed = true
					return false
				}
				name, _ := k.(string)
				same := name
				if fields != nil {
					same = foldedKey(name)
				}
				if seen[same] {
					path, key = place(), name
					return true
				}
				seen[same] = true
				parts = append(parts, "."+name)
				if walk(memberType(t, fields, name)) {
					return true
				}
				parts = parts[:len(parts)-1]
			}
			if failed {
				return false
			}
			if _, err := dec.Token(); err != nil { // a closing bracket of the other kind ([1}): stop here, not at every level above
				failed = true
				return false
			}
		case json.Delim('['):
			var elem reflect.Type
			if t != nil && (t.Kind() == reflect.Slice || t.Kind() == reflect.Array) {
				elem = t.Elem()
			}
			for i := 0; !failed && dec.More(); i++ {
				parts = append(parts, "["+strconv.Itoa(i)+"]")
				if walk(elem) {
					return true
				}
				parts = parts[:len(parts)-1]
			}
			if failed {
				return false
			}
			if _, err := dec.Token(); err != nil { // a closing bracket of the other kind ([1}): stop here, not at every level above
				failed = true
				return false
			}
		}
		return false
	}
	found = walk(reflect.TypeOf(target))
	return path, key, found
}

// structFields maps the JSON name of each field of a struct type (nil for any other type) to its type.
func structFields(t reflect.Type) map[string]reflect.Type {
	if t == nil || t.Kind() != reflect.Struct {
		return nil
	}
	fields := map[string]reflect.Type{}
	for _, f := range reflect.VisibleFields(t) {
		if !f.IsExported() || f.Anonymous {
			continue
		}
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "-" {
			continue
		}
		if name == "" {
			name = f.Name
		}
		fields[name] = f.Type
	}
	return fields
}

// memberType is the type of the value under the key name: a field of the struct (the exact name first, then one of any case, as
// encoding/json does), or the element of a map; nil when it is not known.
func memberType(t reflect.Type, fields map[string]reflect.Type, name string) reflect.Type {
	if fields != nil {
		if ft, ok := fields[name]; ok {
			return ft
		}
		for fieldName, ft := range fields {
			if strings.EqualFold(fieldName, name) {
				return ft
			}
		}
		return nil
	}
	if t != nil && t.Kind() == reflect.Map {
		return t.Elem()
	}
	return nil
}

// foldedKey writes each rune as the smallest rune of its simple case folding orbit: two keys are equal under strings.EqualFold exactly
// when their folded keys are equal. Keys are looked up in a map by it, so the check takes time in proportion to the number of keys.
func foldedKey(s string) string {
	var b strings.Builder
	for _, r := range s {
		m := r
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			m = min(m, f)
		}
		b.WriteRune(m)
	}
	return b.String()
}
