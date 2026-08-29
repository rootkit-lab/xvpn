package store

import (
	"path/filepath"
	"testing"
)

func TestServiceAccountAPIKeyRoundTrip(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}

	u := User{Username: "ops", PasswordHash: "x", Role: RoleSuperAdmin}
	if err := st.DB.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	sa, err := CreateServiceAccount(st.DB, "ci-bot", u.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if sa.PublicID == "" || sa.ID == 0 {
		t.Fatalf("sa incompleta: %+v", sa)
	}
	key, secret, err := CreateAPIKeyForSA(st.DB, sa.ID, []string{"status"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if secret == "" || key.Hash == secret {
		t.Fatal("secret deve existir e não ser o hash")
	}
	gotKey, gotSA, err := LookupAPIKeyBySecret(st.DB, secret)
	if err != nil {
		t.Fatal(err)
	}
	if gotKey.ID != key.ID || gotSA.ID != sa.ID {
		t.Fatalf("lookup mismatch key=%d sa=%d", gotKey.ID, gotSA.ID)
	}
	if _, _, err := LookupAPIKeyBySecret(st.DB, "xvpn_naoexiste"); err != ErrAPIKeyInvalid {
		t.Fatalf("esperava ErrAPIKeyInvalid, got %v", err)
	}
}
