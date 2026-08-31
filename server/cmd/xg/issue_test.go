package main

import "testing"

func TestAppendMarkdownImages(t *testing.T) {
	got := appendMarkdownImages("hello", []string{"![a.png](/api/x)", "![b.png](/api/y)"})
	want := "hello\n\n![a.png](/api/x)\n![b.png](/api/y)"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if appendMarkdownImages("", []string{"![a.png](/u)"}) != "![a.png](/u)" {
		t.Fatal("empty body")
	}
	if appendMarkdownImages("x", nil) != "x" {
		t.Fatal("nil lines")
	}
}

func TestStringSliceFlag(t *testing.T) {
	var s stringSlice
	if err := s.Set("a.png"); err != nil {
		t.Fatal(err)
	}
	if err := s.Set("b.png"); err != nil {
		t.Fatal(err)
	}
	if len(s) != 2 || s[0] != "a.png" || s[1] != "b.png" {
		t.Fatalf("%v", s)
	}
}
