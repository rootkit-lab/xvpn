package gitssh

import (
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/forge"
)

func TestDiffHeads(t *testing.T) {
	before := map[string]string{
		"refs/heads/main": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		"refs/heads/old":  "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
	}
	after := map[string]string{
		"refs/heads/main": "cccccccccccccccccccccccccccccccccccccccc",
		"refs/heads/feat": "dddddddddddddddddddddddddddddddddddddddd",
	}
	updates := diffHeads(before, after)
	if len(updates) != 3 {
		t.Fatalf("updates: %+v", updates)
	}
	want := map[string]forge.RefUpdate{
		"refs/heads/main": {Ref: "refs/heads/main", OldHex: before["refs/heads/main"], NewHex: after["refs/heads/main"]},
		"refs/heads/feat": {Ref: "refs/heads/feat", OldHex: forgeZeroOID(), NewHex: after["refs/heads/feat"]},
		"refs/heads/old":  {Ref: "refs/heads/old", OldHex: before["refs/heads/old"], NewHex: forgeZeroOID()},
	}
	for _, u := range updates {
		exp, ok := want[u.Ref]
		if !ok {
			t.Fatalf("unexpected ref %s", u.Ref)
		}
		if u.OldHex != exp.OldHex || u.NewHex != exp.NewHex {
			t.Fatalf("%s: got %+v want %+v", u.Ref, u, exp)
		}
	}
}

func forgeZeroOID() string {
	return "0000000000000000000000000000000000000000"
}
