package openrtb_test

import (
	"encoding/json"
	"reflect"
	"testing"

	. "github.com/Unity-Technologies/openrtb/v4"
)

type eid struct {
	Source string `json:"source"`
	ID     string `json:"id"`
}

type builderUserExt struct {
	Eids []eid     `json:"eids,omitempty"`
	RP   *rpTarget `json:"rp,omitempty"`
}

type rpTarget struct {
	Target map[string][]string `json:"target,omitempty"`
}

type consentExt struct {
	Consent string `json:"consent,omitempty"`
}

type eidsOnly struct {
	Eids []eid `json:"eids"`
}

type embedded struct {
	Shared string `json:"shared"`
}

// Consent is exported so an embedded *Consent can be allocated by reflection, as encoding/json requires.
type Consent struct {
	Consent string `json:"consent,omitempty"`
}

type withEmbedded struct {
	embedded
	*Consent
	Own     int    `json:"own,omitempty"`
	Ignored string `json:"-"`
}

type withUnexportedEmbeddedPointer struct {
	*consentExt
}

type rpFields struct {
	ZoneID int `json:"zone_id,omitempty"`
}

// rubiconStyle tags an unexported embedded struct, which encoding/json encodes under that name.
type rubiconStyle struct {
	rpFields `json:"rp,omitempty"`
}

func TestExtension_UnmarshalJSON(t *testing.T) {
	tests := []struct {
		name    string
		data    string
		want    Extension
		wantErr bool
	}{
		{name: "an object keeps each value as raw JSON", data: `{"a":1,"b":{"c":"d"}}`, want: Extension{"a": json.RawMessage(`1`), "b": json.RawMessage(`{"c":"d"}`)}},
		{name: "an empty object is an empty extension", data: `{}`, want: Extension{}},
		{name: "null is no extension", data: `null`, want: nil},
		{name: "a non-object is an error", data: `"x"`, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got Extension
			err := json.Unmarshal([]byte(tt.data), &got)

			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && !reflect.DeepEqual(tt.want, got) {
				t.Errorf("got %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestExtension_MarshalJSON(t *testing.T) {
	tests := []struct {
		name string
		ext  func(t *testing.T) Extension
		want string
	}{
		{
			name: "an empty extension is omitted",
			ext:  func(*testing.T) Extension { return nil },
			want: `{"fd":0,"tid":"t"}`,
		},
		{
			name: "values put by several structs are encoded as one object",
			ext: func(t *testing.T) Extension {
				var e Extension
				mustPut(t, &e, builderUserExt{Eids: []eid{{Source: "s", ID: "1"}}})
				mustPut(t, &e, consentExt{Consent: "c"})
				return e
			},
			want: `{"fd":0,"tid":"t","ext":{"consent":"c","eids":[{"source":"s","id":"1"}]}}`,
		},
		{
			name: "raw values pass through as they arrived",
			ext: func(t *testing.T) Extension {
				var e Extension
				if err := json.Unmarshal([]byte(`{"x":{"y" : 1}}`), &e); err != nil {
					t.Fatal(err)
				}
				return e
			},
			want: `{"fd":0,"tid":"t","ext":{"x":{"y":1}}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := json.Marshal(Source{TransactionID: "t", Ext: tt.ext(t)})
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestPut(t *testing.T) {
	tests := []struct {
		name    string
		start   Extension
		v       any
		want    Extension
		wantErr bool
	}{
		{
			name:  "a struct adds its keys and leaves others alone",
			start: Extension{"other": 1},
			v:     consentExt{Consent: "c"},
			want:  Extension{"other": 1, "consent": "c"},
		},
		{
			name:  "an omitempty field at its zero value deletes its key",
			start: Extension{"consent": "old", "other": 1},
			v:     consentExt{},
			want:  Extension{"other": 1},
		},
		{
			name: `embedded structs are flattened and json:"-" is skipped`,
			v:    withEmbedded{embedded: embedded{Shared: "s"}, Consent: &Consent{Consent: "c"}, Own: 2, Ignored: "x"},
			want: Extension{"shared": "s", "consent": "c", "own": 2},
		},
		{
			name: "a nil embedded pointer contributes nothing",
			v:    withEmbedded{embedded: embedded{Shared: "s"}},
			want: Extension{"shared": "s"},
		},
		{
			name: "a tagged unexported embedded struct is written under its tag",
			v:    rubiconStyle{rpFields{ZoneID: 7}},
			want: Extension{"rp": rpFields{ZoneID: 7}},
		},
		{
			name:  "a nil pointer writes nothing",
			start: Extension{"other": 1},
			v:     (*consentExt)(nil),
			want:  Extension{"other": 1},
		},
		{
			name:    "a non-struct is an error",
			v:       map[string]int{"a": 1},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := tt.start
			err := Put(&e, tt.v)

			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && !reflect.DeepEqual(tt.want, e) {
				t.Errorf("got %#v, want %#v", e, tt.want)
			}
		})
	}
}

func TestParseExt(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    Extension
		wantErr bool
	}{
		{name: "an object becomes its raw keys", raw: `{"a":1}`, want: Extension{"a": json.RawMessage(`1`)}},
		{name: "invalid JSON is an error", raw: `{`, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseExt([]byte(tt.raw))

			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && !reflect.DeepEqual(tt.want, got) {
				t.Errorf("got %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestExtOf(t *testing.T) {
	tests := []struct {
		name    string
		v       any
		want    Extension
		wantErr bool
	}{
		{name: "a struct becomes its keys", v: consentExt{Consent: "c"}, want: Extension{"consent": "c"}},
		{name: "a non-struct is an error", v: 1, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ExtOf(tt.v)

			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && !reflect.DeepEqual(tt.want, got) {
				t.Errorf("got %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestPutRaw(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    Extension
		wantErr bool
	}{
		{name: "an object's keys are added as raw JSON", raw: `{"dte":{"t":1}}`, want: Extension{"other": 1, "dte": json.RawMessage(`{"t":1}`)}},
		{name: "null is an error", raw: `null`, wantErr: true},
		{name: "a non-object is an error", raw: `[1]`, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := Extension{"other": 1}
			err := PutRaw(&e, json.RawMessage(tt.raw))

			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && !reflect.DeepEqual(tt.want, e) {
				t.Errorf("got %#v, want %#v", e, tt.want)
			}
		})
	}
}

func TestGet(t *testing.T) {
	eids := []eid{{Source: "s", ID: "1"}}
	tests := []struct {
		name    string
		ext     Extension
		get     func(Extension) (any, error)
		want    any
		wantErr bool
	}{
		{
			name: "a struct reads only the keys it has fields for",
			ext:  Extension{"eids": eids, "consent": "c", "rp": &rpTarget{}},
			get:  func(e Extension) (any, error) { return Get[eidsOnly](e) },
			want: eidsOnly{Eids: eids},
		},
		{
			name: "raw JSON is decoded into the field",
			ext:  Extension{"eids": json.RawMessage(`[{"source":"s","id":"1"}]`)},
			get:  func(e Extension) (any, error) { return Get[eidsOnly](e) },
			want: eidsOnly{Eids: eids},
		},
		{
			name: "a value of another type is converted by a round trip of that key",
			ext:  Extension{"eids": []map[string]string{{"source": "s", "id": "1"}}},
			get:  func(e Extension) (any, error) { return Get[eidsOnly](e) },
			want: eidsOnly{Eids: eids},
		},
		{
			name: "missing keys leave their fields at the zero value",
			ext:  Extension{"other": 1},
			get:  func(e Extension) (any, error) { return Get[consentExt](e) },
			want: consentExt{},
		},
		{
			name: "embedded fields are filled, allocating embedded pointers",
			ext:  Extension{"shared": "s", "consent": "c", "own": json.RawMessage(`2`)},
			get:  func(e Extension) (any, error) { return Get[withEmbedded](e) },
			want: withEmbedded{embedded: embedded{Shared: "s"}, Consent: &Consent{Consent: "c"}, Own: 2},
		},
		{
			name: "a pointer type is returned allocated",
			ext:  Extension{"consent": "c"},
			get:  func(e Extension) (any, error) { return Get[*consentExt](e) },
			want: &consentExt{Consent: "c"},
		},
		{
			name:    "a value that cannot become the field is an error",
			ext:     Extension{"consent": json.RawMessage(`{}`)},
			get:     func(e Extension) (any, error) { return Get[consentExt](e) },
			wantErr: true,
		},
		{
			name: "a tagged unexported embedded struct is read from its tag",
			ext:  Extension{"rp": json.RawMessage(`{"zone_id":7}`)},
			get:  func(e Extension) (any, error) { return Get[rubiconStyle](e) },
			want: rubiconStyle{rpFields{ZoneID: 7}},
		},
		{
			name:    "a nil embedded pointer to an unexported struct cannot be filled",
			ext:     Extension{"consent": "c"},
			get:     func(e Extension) (any, error) { return Get[withUnexportedEmbeddedPointer](e) },
			wantErr: true,
		},
		{
			name:    "a non-struct is an error",
			ext:     Extension{},
			get:     func(e Extension) (any, error) { return Get[int](e) },
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.get(tt.ext)

			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && !reflect.DeepEqual(tt.want, got) {
				t.Errorf("got %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestGet_SameTypeSharesTheValue(t *testing.T) {
	eids := []eid{{Source: "s", ID: "1"}}
	got, err := Get[eidsOnly](Extension{"eids": eids})
	if err != nil {
		t.Fatal(err)
	}
	if &got.Eids[0] != &eids[0] {
		t.Error("a value already of the field's type should be assigned, not copied")
	}
}

func TestDecode(t *testing.T) {
	tests := []struct {
		name    string
		v       any
		want    any
		wantErr bool
	}{
		{name: "fills the struct pointed to and keeps fields with no key", v: &builderUserExt{RP: &rpTarget{}}, want: &builderUserExt{Eids: []eid{{Source: "s", ID: "1"}}, RP: &rpTarget{}}},
		{name: "a non-pointer is an error", v: builderUserExt{}, wantErr: true},
		{name: "a pointer to a non-struct is an error", v: new(int), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Decode(Extension{"eids": json.RawMessage(`[{"source":"s","id":"1"}]`)}, tt.v)

			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && !reflect.DeepEqual(tt.want, tt.v) {
				t.Errorf("got %#v, want %#v", tt.v, tt.want)
			}
		})
	}
}

func TestValue(t *testing.T) {
	tests := []struct {
		name    string
		ext     Extension
		want    int
		wantOK  bool
		wantErr bool
	}{
		{name: "a present key is read as the type asked for", ext: Extension{"n": json.RawMessage(`3`)}, want: 3, wantOK: true},
		{name: "a missing key is reported missing", ext: Extension{}},
		{name: "a present key of the wrong shape is an error", ext: Extension{"n": "x"}, wantOK: true, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok, err := Value[int](tt.ext, "n")

			if (err != nil) != tt.wantErr || ok != tt.wantOK || (!tt.wantErr && got != tt.want) {
				t.Errorf("got (%v, %v, %v), want (%v, %v, err %v)", got, ok, err, tt.want, tt.wantOK, tt.wantErr)
			}
		})
	}
}

func mustPut(t *testing.T, e *Extension, v any) {
	t.Helper()
	if err := Put(e, v); err != nil {
		t.Fatal(err)
	}
}
