package openrtb_test

import (
	"encoding/json"
	"fmt"

	"github.com/Unity-Technologies/openrtb/v4"
)

// Three steps build one imp.ext without sharing a struct, and a fourth reads part of it in its own shape.
func ExampleExtension() {
	type skadnExt struct {
		SKAdN struct {
			Version string   `json:"version"`
			IDs     []string `json:"skadnetids"`
		} `json:"skadn"`
		GPID string `json:"gpid,omitempty"`
	}
	type rewardedExt struct {
		Reward int `json:"is_rewarded_inventory,omitempty"`
	}
	type gpidOnly struct {
		GPID string `json:"gpid"`
	}

	imp := openrtb.Impression{ID: "1"}

	// The request builder.
	var skadn skadnExt
	skadn.SKAdN.Version = "4.0"
	skadn.SKAdN.IDs = []string{"a.skadnetwork"}
	skadn.GPID = "/game/placement"
	_ = openrtb.Put(&imp.Ext, skadn)

	// A later step with its own struct, which knows nothing of skadn.
	_ = openrtb.Put(&imp.Ext, rewardedExt{Reward: 1})

	// A traffic-shaping step holding an opaque blob.
	_ = openrtb.PutRaw(&imp.Ext, json.RawMessage(`{"dte":{"tier":2}}`))

	// A reader that only cares about one key.
	gpid, _ := openrtb.Get[gpidOnly](imp.Ext)
	fmt.Println(gpid.GPID)

	// Everything is encoded once, with the imp.
	b, _ := json.Marshal(struct {
		Ext openrtb.Extension `json:"ext"`
	}{imp.Ext})
	fmt.Println(string(b))

	// Output:
	// /game/placement
	// {"ext":{"dte":{"tier":2},"gpid":"/game/placement","is_rewarded_inventory":1,"skadn":{"version":"4.0","skadnetids":["a.skadnetwork"]}}}
}
