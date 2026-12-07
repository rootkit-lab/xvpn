package store

import (
	"encoding/json"
	"testing"
)

func TestFlexUintIDsUnmarshal(t *testing.T) {
	var a FlexUintIDs
	if err := json.Unmarshal([]byte(`[1,2]`), &a); err != nil || len(a) != 2 || a[0] != 1 {
		t.Fatalf("array: %v %v", a, err)
	}
	var b FlexUintIDs
	if err := json.Unmarshal([]byte(`2`), &b); err != nil || len(b) != 1 || b[0] != 2 {
		t.Fatalf("scalar: %v %v", b, err)
	}
	var c FlexUintIDs
	if err := json.Unmarshal([]byte(`null`), &c); err != nil || len(c) != 0 {
		t.Fatalf("null: %v %v", c, err)
	}
	raw, err := json.Marshal(FlexUintIDs(nil))
	if err != nil || string(raw) != "[]" {
		t.Fatalf("marshal nil: %s %v", raw, err)
	}
}
