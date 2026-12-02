package openrtb_test

import (
	"encoding/json"
	"reflect"
	"testing"

	. "github.com/Unity-Technologies/openrtb/v4"
)

func TestNative(t *testing.T) {
	var subject *Native
	if err := fixture("native", &subject); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	exp := &Native{
		Request: json.RawMessage(`"PAYLOAD"`),
		Ver:     "2",
	}
	if got := subject; !reflect.DeepEqual(exp, got) {
		t.Errorf("expected %+v, got %+v", exp, got)
	}
}
