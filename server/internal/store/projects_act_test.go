package store

import "testing"

func TestNormalizeActPlatforms(t *testing.T) {
	got, err := NormalizeActPlatforms([]string{
		" ubuntu-latest=registry.corp/xcorp/xvpn:ci-1 ",
		"ubuntu-22.04=other:2",
	})
	if err != nil || len(got) != 2 || got[0] != "ubuntu-latest=registry.corp/xcorp/xvpn:ci-1" {
		t.Fatalf("normalize: %v err=%v", got, err)
	}
	if _, err := NormalizeActPlatforms([]string{"bad"}); err != ErrInvalidActPlatform {
		t.Fatalf("expected invalid platform error, got %v", err)
	}
	if out, err := NormalizeActPlatforms(nil); err != nil || out != nil {
		t.Fatalf("empty input: %v err=%v", out, err)
	}
}
