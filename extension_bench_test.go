package openrtb_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/Unity-Technologies/openrtb/v4"
)

// rawExt is the v3 Extension: bytes that must be encoded before they are assigned.
type rawExt json.RawMessage

func (e rawExt) MarshalJSON() ([]byte, error) { return json.RawMessage(e).MarshalJSON() }

func (e *rawExt) UnmarshalJSON(data []byte) error { return (*json.RawMessage)(e).UnmarshalJSON(data) }

type benchSKAdN struct {
	Version    string   `json:"version"`
	Versions   []string `json:"versions"`
	SourceApp  string   `json:"sourceapp"`
	SKAdNetIDs []string `json:"skadnetids"`
	SKOverlay  *int8    `json:"skoverlay,omitempty"`
}

type benchBuilderExt struct {
	SKAdN          *benchSKAdN `json:"skadn,omitempty"`
	ClickableVideo int         `json:"clickable_video,omitempty"`
	DeepLinking    int         `json:"deeplinking,omitempty"`
	GPID           string      `json:"gpid,omitempty"`
}

type benchRewardedExt struct {
	Reward int `json:"is_rewarded_inventory,omitempty"`
}

type benchGPIDOnly struct {
	GPID string `json:"gpid"`
}

type benchRawImp struct {
	ID  string `json:"id"`
	Ext rawExt `json:"ext,omitempty"`
}

type benchImp struct {
	ID  string            `json:"id"`
	Ext openrtb.Extension `json:"ext,omitempty"`
}

var benchDTEBlob = json.RawMessage(`{"dte":{"tier":2,"score":0.83}}`)

func benchBuilder() benchBuilderExt {
	ids := make([]string, 30)
	for i := range ids {
		ids[i] = fmt.Sprintf("id%02d.skadnetwork", i)
	}
	on := int8(1)
	return benchBuilderExt{
		SKAdN:          &benchSKAdN{Version: "4.0", Versions: []string{"2.0", "2.1", "2.2", "3.0", "4.0"}, SourceApp: "1234567890", SKAdNetIDs: ids, SKOverlay: &on},
		ClickableVideo: 1,
		DeepLinking:    1,
		GPID:           "/game/placement",
	}
}

// mergeRaw is how a later step adds to a v3 ext today (mz-exchange's dte.MergeExtBlob).
func mergeRaw(ext []byte, add []byte) ([]byte, error) {
	base := map[string]json.RawMessage{}
	if len(ext) > 0 {
		if err := json.Unmarshal(ext, &base); err != nil {
			return nil, err
		}
	}
	var kv map[string]json.RawMessage
	if err := json.Unmarshal(add, &kv); err != nil {
		return nil, err
	}
	for k, v := range kv {
		base[k] = v
	}
	return json.Marshal(base)
}

func BenchmarkExtension_OneStruct(b *testing.B) {
	builder := benchBuilder()

	b.Run("v3 raw", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			ext, err := json.Marshal(builder)
			if err != nil {
				b.Fatal(err)
			}
			if _, err := json.Marshal(benchRawImp{ID: "1", Ext: rawExt(ext)}); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("v4 map", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			imp := benchImp{ID: "1"}
			if err := openrtb.Put(&imp.Ext, builder); err != nil {
				b.Fatal(err)
			}
			if _, err := json.Marshal(imp); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkExtension_ThreeContributors(b *testing.B) {
	builder := benchBuilder()
	rewarded := benchRewardedExt{Reward: 1}

	b.Run("v3 raw", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			ext, err := json.Marshal(builder)
			if err != nil {
				b.Fatal(err)
			}
			add, err := json.Marshal(rewarded)
			if err != nil {
				b.Fatal(err)
			}
			if ext, err = mergeRaw(ext, add); err != nil {
				b.Fatal(err)
			}
			if ext, err = mergeRaw(ext, benchDTEBlob); err != nil {
				b.Fatal(err)
			}
			if _, err := json.Marshal(benchRawImp{ID: "1", Ext: rawExt(ext)}); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("v4 map", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			imp := benchImp{ID: "1"}
			if err := openrtb.Put(&imp.Ext, builder); err != nil {
				b.Fatal(err)
			}
			if err := openrtb.Put(&imp.Ext, rewarded); err != nil {
				b.Fatal(err)
			}
			if err := openrtb.PutRaw(&imp.Ext, benchDTEBlob); err != nil {
				b.Fatal(err)
			}
			if _, err := json.Marshal(imp); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkExtension_ReadOneKeyFromAResponse(b *testing.B) {
	ext, err := json.Marshal(benchBuilder())
	if err != nil {
		b.Fatal(err)
	}
	payload := []byte(fmt.Sprintf(`{"id":"1","ext":%s}`, ext))

	b.Run("v3 raw", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			var imp benchRawImp
			if err := json.Unmarshal(payload, &imp); err != nil {
				b.Fatal(err)
			}
			var gpid benchGPIDOnly
			if err := json.Unmarshal(imp.Ext, &gpid); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("v4 map", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			var imp benchImp
			if err := json.Unmarshal(payload, &imp); err != nil {
				b.Fatal(err)
			}
			if _, err := openrtb.Get[benchGPIDOnly](imp.Ext); err != nil {
				b.Fatal(err)
			}
		}
	})
}
