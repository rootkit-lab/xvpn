// Package objectstore implements content-addressed blob storage for implant
// artefacts (harvest JSON, profile dumps). Same layout as marketplace
// (blobs/<2hex>/<sha256>) but with a smaller size ceiling and a dedicated
// root so marketplace paths never collide (xcorp/xvpn#87).
package objectstore

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// MaxObjectSize caps a single upload (64 MiB). Harvest JSON profiles stay
// well under this; the ceiling prevents one request from filling the volume.
const MaxObjectSize = 64 << 20 // 64 MiB

// ErrObjectTooLarge is returned by Put when the body exceeds MaxObjectSize.
var ErrObjectTooLarge = errors.New("object exceeds maximum allowed size")

// ErrNotFound is returned by Open/Stat when the blob is missing.
var ErrNotFound = errors.New("object not found")

// Store is a concurrent-safe content-addressed blob store on disk.
type Store struct {
	root    string
	maxSize int64
}

// NewStore ensures blobs/ and tmp/ exist under root.
func NewStore(root string) (*Store, error) {
	if root == "" {
		return nil, errors.New("object store root directory is empty")
	}
	for _, dir := range []string{filepath.Join(root, "blobs"), filepath.Join(root, "tmp")} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return nil, fmt.Errorf("creating directory %q: %w", dir, err)
		}
	}
	return &Store{root: root, maxSize: MaxObjectSize}, nil
}

// PutResult describes a persisted blob.
type PutResult struct {
	SHA256  string
	Size    int64
	RelPath string
	Existed bool // true when an identical blob was already on disk
}

// Put hashes r and writes blobs/<2hex>/<sha>. Dedupes identical content.
func (s *Store) Put(r io.Reader) (PutResult, error) {
	tmp, err := os.CreateTemp(filepath.Join(s.root, "tmp"), "upload-*")
	if err != nil {
		return PutResult{}, fmt.Errorf("creating temp upload file: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	hasher := sha256.New()
	limited := io.LimitReader(r, s.maxSize+1)
	written, copyErr := io.Copy(io.MultiWriter(tmp, hasher), limited)
	closeErr := tmp.Close()
	if copyErr != nil {
		return PutResult{}, fmt.Errorf("writing upload: %w", copyErr)
	}
	if closeErr != nil {
		return PutResult{}, fmt.Errorf("closing temp upload file: %w", closeErr)
	}
	if written > s.maxSize {
		return PutResult{}, ErrObjectTooLarge
	}

	sum := hex.EncodeToString(hasher.Sum(nil))
	relPath := blobRelPath(sum)
	finalPath := filepath.Join(s.root, relPath)

	if st, err := os.Stat(finalPath); err == nil {
		return PutResult{SHA256: sum, Size: st.Size(), RelPath: relPath, Existed: true}, nil
	} else if !os.IsNotExist(err) {
		return PutResult{}, fmt.Errorf("checking existing blob: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(finalPath), 0o750); err != nil {
		return PutResult{}, fmt.Errorf("creating blob directory: %w", err)
	}
	if err := os.Rename(tmpPath, finalPath); err != nil {
		return PutResult{}, fmt.Errorf("publishing blob: %w", err)
	}
	return PutResult{SHA256: sum, Size: written, RelPath: relPath, Existed: false}, nil
}

// Open returns a read-only handle for the blob identified by sha256 hex.
func (s *Store) Open(sha256Hex string) (*os.File, error) {
	rel, err := s.relPathForSHA(sha256Hex)
	if err != nil {
		return nil, err
	}
	abs, err := s.AbsPath(rel)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("opening blob: %w", err)
	}
	return f, nil
}

// Stat returns size of the blob or ErrNotFound.
func (s *Store) Stat(sha256Hex string) (int64, error) {
	rel, err := s.relPathForSHA(sha256Hex)
	if err != nil {
		return 0, err
	}
	abs, err := s.AbsPath(rel)
	if err != nil {
		return 0, err
	}
	st, err := os.Stat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, ErrNotFound
		}
		return 0, fmt.Errorf("statting blob: %w", err)
	}
	return st.Size(), nil
}

// Remove deletes the blob by sha256. Idempotent if missing.
func (s *Store) Remove(sha256Hex string) error {
	rel, err := s.relPathForSHA(sha256Hex)
	if err != nil {
		return err
	}
	abs, err := s.AbsPath(rel)
	if err != nil {
		return err
	}
	if err := os.Remove(abs); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("removing blob: %w", err)
	}
	return nil
}

// AbsPath resolves relPath under root with traversal defense.
func (s *Store) AbsPath(relPath string) (string, error) {
	abs := filepath.Join(s.root, relPath)
	rootWithSep := filepath.Clean(s.root) + string(filepath.Separator)
	if !strings.HasPrefix(abs, rootWithSep) {
		return "", fmt.Errorf("blob path %q escapes store root", relPath)
	}
	return abs, nil
}

func (s *Store) relPathForSHA(sha256Hex string) (string, error) {
	sum := strings.ToLower(strings.TrimSpace(sha256Hex))
	if len(sum) != 64 {
		return "", fmt.Errorf("invalid sha256 length")
	}
	for _, c := range sum {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return "", fmt.Errorf("invalid sha256 hex")
		}
	}
	return blobRelPath(sum), nil
}

func blobRelPath(sum string) string {
	return filepath.Join("blobs", sum[:2], sum)
}
