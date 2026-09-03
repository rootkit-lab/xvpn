package provision

import (
	"strings"
	"testing"
)

func TestBuildPostgresApplySpec_DefaultsAndURI(t *testing.T) {
	spec, err := BuildPostgresApplySpec("gitdb", "10.66.66.1", 0, "s3cret-ok", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if spec.Kind != "postgres" || spec.Port != 5432 {
		t.Fatalf("spec: %+v", spec)
	}
	if spec.Username != PostgresDefaultUser || spec.Database != PostgresDefaultDB {
		t.Fatalf("defaults user/db: %s/%s", spec.Username, spec.Database)
	}
	if PostgresDataDir(spec.Slug) != "/opt/xvpn/data/svc/postgres/gitdb" {
		t.Fatalf("data dir: %s", PostgresDataDir(spec.Slug))
	}
	uri := PostgresConnectionURI(spec.Username, spec.Password, spec.Bind, spec.Port, spec.Database)
	if !strings.HasPrefix(uri, "postgres://xcorp:") {
		t.Fatalf("uri prefix: %s", uri)
	}
	if !strings.Contains(uri, "@10.66.66.1:5432/xcorp?") {
		t.Fatalf("uri host/db: %s", uri)
	}
	if !strings.Contains(uri, "sslmode=disable") {
		t.Fatalf("sslmode: %s", uri)
	}
}

func TestBuildPostgresApplySpec_CustomDBAndRejects(t *testing.T) {
	spec, err := BuildPostgresApplySpec("xgit", "127.0.0.1", 5433, "pw", "xgit_prod", "xgit_app", "xvpn-cli-acme")
	if err != nil {
		t.Fatal(err)
	}
	if spec.Database != "xgit_prod" || spec.Username != "xgit_app" || spec.DockerNetwork != "xvpn-cli-acme" {
		t.Fatalf("custom: %+v", spec)
	}
	uri := PostgresConnectionURI(spec.Username, "p@ss:word", "10.66.66.1", 5433, spec.Database)
	if !strings.Contains(uri, "p%40ss%3Aword") {
		t.Fatalf("password should be url-escaped: %s", uri)
	}

	if _, err := BuildPostgresApplySpec("x", "10.66.66.1", 5432, "pw", "", "", ""); err == nil {
		t.Fatal("short slug should fail")
	}
	if _, err := BuildPostgresApplySpec("okdb", "0.0.0.0", 5432, "pw", "", "", ""); err == nil {
		t.Fatal("0.0.0.0 bind should fail")
	}
	if _, err := BuildPostgresApplySpec("okdb", "10.66.66.1", 5432, "", "", "", ""); err == nil {
		t.Fatal("empty password should fail")
	}
	if _, err := BuildPostgresApplySpec("okdb", "10.66.66.1", 22, "pw", "", "", ""); err == nil {
		t.Fatal("reserved port should fail")
	}
	if _, err := BuildPostgresApplySpec("okdb", "10.66.66.1", 5432, "pw", "bad-name", "", ""); err == nil {
		t.Fatal("hyphen in db name should fail")
	}
}

func TestParseSvcSpec_AcceptsPostgres(t *testing.T) {
	raw := `{"action":"apply","slug":"gitdb","kind":"postgres","bind":"10.66.66.1","port":5432,"password":"s","username":"xcorp","database":"xcorp"}`
	spec, err := ParseSvcSpec([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if spec.Kind != "postgres" {
		t.Fatalf("kind=%s", spec.Kind)
	}
}

func TestApplyService_PostgresUsesDockerAlpine(t *testing.T) {
	f := newFakeSvc()
	raw := `{"action":"apply","slug":"gitdb","kind":"postgres","bind":"10.66.66.1","port":5432,"password":"root-secret-ok"}`
	if err := ApplyService(f, strings.NewReader(raw)); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(f.syscalls, "\n")
	if strings.Contains(joined, "apt") || len(f.pkgs) > 0 {
		t.Fatalf("não deve usar apt: pkgs=%v calls=%s", f.pkgs, joined)
	}
	if !strings.Contains(joined, "docker pull postgres:16-alpine") {
		t.Fatalf("pull ausente: %s", joined)
	}
	if !strings.Contains(joined, "xvpn-svc-gitdb-postgres") {
		t.Fatalf("container name: %s", joined)
	}
	if !strings.Contains(joined, "-p 10.66.66.1:5432:5432") {
		t.Fatalf("publish: %s", joined)
	}
	if !strings.Contains(joined, "POSTGRES_USER=xcorp") || !strings.Contains(joined, "POSTGRES_DB=xcorp") {
		t.Fatalf("env defaults: %s", joined)
	}
	if !strings.Contains(joined, "/opt/xvpn/data/svc/postgres/gitdb:/var/lib/postgresql/data") {
		t.Fatalf("volume: %s", joined)
	}
	found := false
	for _, d := range f.mkdirs {
		if d == "/opt/xvpn/data/svc/postgres/gitdb" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("mkdirs: %v", f.mkdirs)
	}
}

func TestApplyService_StopRemovesPostgresContainer(t *testing.T) {
	f := newFakeSvc()
	if err := ApplyService(f, strings.NewReader(`{"action":"stop","slug":"gitdb","kind":"postgres","bind":"10.66.66.1","port":5432}`)); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(f.syscalls, "\n")
	if !strings.Contains(joined, "docker rm -f xvpn-svc-gitdb-postgres") {
		t.Fatalf("stop: %s", joined)
	}
}
