package api

import (
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestMRReviewParentRootResolution(t *testing.T) {
	// parent de topo → root = parent
	top := store.MergeRequestReview{ID: 10, ParentID: nil}
	rootID := top.ID
	if top.ParentID != nil {
		rootID = *top.ParentID
	}
	if rootID != 10 {
		t.Fatalf("top-level root = %d, want 10", rootID)
	}

	// reply a uma reply → sobe para o pai de topo
	parentOfReply := uint(10)
	nested := store.MergeRequestReview{ID: 20, ParentID: &parentOfReply}
	rootID = nested.ID
	if nested.ParentID != nil {
		rootID = *nested.ParentID
	}
	if rootID != 10 {
		t.Fatalf("nested root = %d, want 10", rootID)
	}
}
