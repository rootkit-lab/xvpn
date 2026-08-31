package objectstore

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return s
}

func TestPut_ComputesHashAndPersists(t *testing.T) {
	s := newTestStore(t)
	content := []byte(`{"cookies":[],"profile":"Default"}`)

	res, err := s.Put(bytes.NewReader(content))
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if res.Size != int64(len(content)) || res.Existed {
		t.Fatalf("unexpected result: %+v", res)
	}
	if len(res.SHA256) != 64 {
		t.Fatalf("sha256: %q", res.SHA256)
	}

	got, err := os.ReadFile(filepath.Join(s.root, res.RelPath))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, content) {
		t.Fatal("persisted content mismatch")
	}
}

func TestPut_Deduplicates(t *testing.T) {
	s := newTestStore(t)
	content := []byte("same-bytes")
	first, err := s.Put(bytes.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Put(bytes.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	if !second.Existed || first.SHA256 != second.SHA256 {
		t.Fatalf("dedupe failed: %+v vs %+v", first, second)
	}
	var n int
	_ = filepath.WalkDir(filepath.Join(s.root, "blobs"), func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			n++
		}
		return nil
	})
	if n != 1 {
		t.Fatalf("expected 1 blob file, got %d", n)
	}
}

func TestPut_RejectsOversized(t *testing.T) {
	s := newTestStore(t)
	s.maxSize = 8
	_, err := s.Put(strings.NewReader("1234567890"))
	if err != ErrObjectTooLarge {
		t.Fatalf("want ErrObjectTooLarge, got %v", err)
	}
}

func TestOpenStatRemove(t *testing.T) {
	s := newTestStore(t)
	res, err := s.Put(strings.NewReader("payload"))
	if err != nil {
		t.Fatal(err)
	}
	size, err := s.Stat(res.SHA256)
	if err != nil || size != 7 {
		t.Fatalf("Stat: size=%d err=%v", size, err)
	}
	f, err := s.Open(res.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	buf := make([]byte, 16)
	n, _ := f.Read(buf)
	if string(buf[:n]) != "payload" {
		t.Fatalf("Open read: %q", buf[:n])
	}
	if err := s.Remove(res.SHA256); err != nil {
		t.Fatal(err)
	}
	if err := s.Remove(res.SHA256); err != nil {
		t.Fatalf("idempotent Remove: %v", err)
	}
	if _, err := s.Stat(res.SHA256); err != ErrNotFound {
		t.Fatalf("want ErrNotFound after Remove, got %v", err)
	}
}

func TestAbsPath_RejectsEscape(t *testing.T) {
	s := newTestStore(t)
	if _, err := s.AbsPath("../../etc/passwd"); err == nil {
		t.Fatal("expected escape rejection")
	}
}

func TestRelPathForSHA_RejectsBad(t *testing.T) {
	s := newTestStore(t)
	if _, err := s.Open("abc"); err == nil {
		t.Fatal("expected invalid sha")
	}
	if _, err := s.Open(strings.Repeat("g", 64)); err == nil {
		t.Fatal("expected non-hex rejection")
	}
}
