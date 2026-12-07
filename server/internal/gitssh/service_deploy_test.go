package gitssh

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/forge"
	"github.com/rootkit-lab/xvpn/server/internal/store"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestDeployKeyACL(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "t.db")), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(
		&store.ForgeOrganization{}, &store.Project{}, &store.ProjectDeployKey{},
	); err != nil {
		t.Fatal(err)
	}
	org := store.ForgeOrganization{Slug: "xcorp", Name: "X"}
	if err := db.Create(&org).Error; err != nil {
		t.Fatal(err)
	}
	proj := store.Project{OrganizationID: org.ID, Slug: "lab", Name: "Lab", SocialGroupID: 1}
	proj.Organization = org
	if err := db.Create(&proj).Error; err != nil {
		t.Fatal(err)
	}
	key := store.ProjectDeployKey{
		ProjectID: proj.ID, Title: "ro", PublicKey: "ssh-ed25519 AAAA",
		Fingerprint: "fp", ReadOnly: true,
	}
	if err := db.Create(&key).Error; err != nil {
		t.Fatal(err)
	}

	root := t.TempDir()
	if err := forge.InitBare(root, "xcorp/lab"); err != nil {
		t.Fatal(err)
	}
	svc := &Service{Access: &Access{DB: db, GitDir: root}}

	var stderr bytes.Buffer
	err = svc.Run("deploy-"+itoaU(key.ID), "git-receive-pack 'xcorp/lab.git'", bytes.NewReader(nil), &bytes.Buffer{}, &stderr)
	if err != ErrAccessDenied {
		t.Fatalf("read_only deveria negar receive-pack, veio %v", err)
	}
	err = svc.Run("deploy-"+itoaU(key.ID), "git-upload-pack 'xcorp/other.git'", bytes.NewReader(nil), &bytes.Buffer{}, &stderr)
	if err != ErrAccessDenied && err != ErrNotFound {
		t.Fatalf("outro repo deveria negar, veio %v", err)
	}

	_ = db.Model(&key).Update("read_only", false).Error
	// receive-pack com stdin vazio tipicamente falha no git — mas não deve ser ErrAccessDenied
	err = svc.Run("deploy-"+itoaU(key.ID), "git-receive-pack 'xcorp/lab.git'", bytes.NewReader(nil), &bytes.Buffer{}, &stderr)
	if err == ErrAccessDenied {
		t.Fatal("read/write não deveria ErrAccessDenied")
	}
}

func itoaU(n uint) string {
	const digits = "0123456789"
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = digits[n%10]
		n /= 10
	}
	return string(b[i:])
}

func TestParseDeployIdentity(t *testing.T) {
	if id, ok := ParseDeployIdentity("deploy-42"); !ok || id != 42 {
		t.Fatalf("got %d %v", id, ok)
	}
	if _, ok := ParseDeployIdentity("alice"); ok {
		t.Fatal("user não é deploy")
	}
}
