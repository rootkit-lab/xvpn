package provision

import (
	"os"
	"strings"
	"testing"
)

type fakeSvcRunner struct {
	bins     map[string]string
	writes   map[string]string
	mkdirs   []string
	syscalls []string
	pkgs     []string
}

func newFakeSvc() *fakeSvcRunner {
	return &fakeSvcRunner{
		bins:   map[string]string{"redis-server": "/usr/bin/redis-server", "docker": "/usr/bin/docker"},
		writes: map[string]string{},
	}
}

func (f *fakeSvcRunner) LookPath(bin string) (string, error) {
	if p, ok := f.bins[bin]; ok {
		return p, nil
	}
	return "", os.ErrNotExist
}
func (f *fakeSvcRunner) InstallPackage(pkg string) error {
	f.pkgs = append(f.pkgs, pkg)
	f.bins[strings.TrimSuffix(pkg, "-server")] = "/usr/bin/" + pkg
	if pkg == "redis-server" {
		f.bins["redis-server"] = "/usr/bin/redis-server"
	}
	if pkg == "rabbitmq-server" {
		f.bins["rabbitmq-server"] = "/usr/sbin/rabbitmq-server"
	}
	if pkg == "nginx" {
		f.bins["nginx"] = "/usr/sbin/nginx"
	}
	return nil
}
func (f *fakeSvcRunner) WriteFile(path, content string, _ os.FileMode) error {
	f.writes[path] = content
	return nil
}
func (f *fakeSvcRunner) MkdirAll(path string, _ os.FileMode) error {
	f.mkdirs = append(f.mkdirs, path)
	return nil
}
func (f *fakeSvcRunner) Chmod(string, os.FileMode) error { return nil }
func (f *fakeSvcRunner) FileExists(path string) (bool, error) {
	_, ok := f.writes[path]
	return ok, nil
}
func (f *fakeSvcRunner) RemoveFile(path string) error {
	delete(f.writes, path)
	return nil
}
func (f *fakeSvcRunner) Systemctl(args ...string) error {
	f.syscalls = append(f.syscalls, strings.Join(args, " "))
	return nil
}
func (f *fakeSvcRunner) Run(name string, args ...string) (string, error) {
	f.syscalls = append(f.syscalls, name+" "+strings.Join(args, " "))
	joined := name + " " + strings.Join(args, " ")
	if strings.Contains(joined, "network inspect") {
		return "", os.ErrNotExist
	}
	if strings.Contains(joined, "inspect") && strings.Contains(joined, "State.Running") {
		return "true", nil
	}
	return "{ ok: 1 }", nil
}

func TestParseSvcSpec_RejectsUnsafeBindAndReservedPort(t *testing.T) {
	cases := []string{
		`{"action":"apply","slug":"cache","kind":"redis","bind":"0.0.0.0","port":6379}`,
		`{"action":"apply","slug":"cache","kind":"redis","bind":"1.2.3.4","port":6379}`,
		`{"action":"apply","slug":"db","kind":"mongo","bind":"10.66.66.1","port":27017}`,
		`{"action":"apply","slug":"api","kind":"lb","bind":"10.66.66.1","port":8080,"backends":["10.66.66.1:9000"]}`,
		`{"action":"apply","slug":"x","kind":"redis","bind":"10.66.66.1","port":6379}`,
	}
	for _, raw := range cases {
		if _, err := ParseSvcSpec([]byte(raw)); err == nil {
			t.Fatalf("deveria rejeitar %s", raw)
		}
	}
}

func TestParseSvcSpec_AcceptsWG0AndLoopback(t *testing.T) {
	for _, bind := range []string{"10.66.66.1", "127.0.0.1", "10.66.66.9"} {
		_, err := ParseSvcSpec([]byte(`{"action":"apply","slug":"cache","kind":"redis","bind":"` + bind + `","port":6379,"password":"s"}`))
		if err != nil {
			t.Fatalf("bind %s: %v", bind, err)
		}
	}
}

func TestApplyService_RedisBindsOnlyGivenIP(t *testing.T) {
	f := newFakeSvc()
	raw := `{"action":"apply","slug":"cache","kind":"redis","bind":"10.66.66.1","port":6379,"password":"segredo"}`
	if err := ApplyService(f, strings.NewReader(raw)); err != nil {
		t.Fatal(err)
	}
	conf := f.writes["/opt/xvpn/data/svc/cache/redis.conf"]
	if !strings.Contains(conf, "bind 10.66.66.1") {
		t.Fatalf("bind ausente: %s", conf)
	}
	if strings.Contains(conf, "0.0.0.0") {
		t.Fatal("config não pode mencionar 0.0.0.0")
	}
	if !strings.Contains(conf, "requirepass segredo") {
		t.Fatal("senha ausente")
	}
	unit := f.writes["/etc/systemd/system/xvpn-svc-cache.service"]
	if !strings.Contains(unit, "/usr/bin/redis-server") {
		t.Fatalf("unit: %s", unit)
	}
	joined := strings.Join(f.syscalls, ";")
	if !strings.Contains(joined, "enable --now xvpn-svc-cache.service") {
		t.Fatalf("systemctl: %v", f.syscalls)
	}
}

func TestApplyService_MongoUsesDockerNotApt(t *testing.T) {
	f := newFakeSvc()
	raw := `{"action":"apply","slug":"appdb","kind":"mongo","bind":"10.66.66.1","port":27018,"password":"root-secret-ok"}`
	if err := ApplyService(f, strings.NewReader(raw)); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(f.syscalls, "\n")
	if strings.Contains(joined, "apt") || len(f.pkgs) > 0 {
		t.Fatalf("não deve usar apt: pkgs=%v calls=%s", f.pkgs, joined)
	}
	if !strings.Contains(joined, "docker pull mongo:7") {
		t.Fatalf("pull ausente: %s", joined)
	}
	if !strings.Contains(joined, "xvpn-svc-appdb-mongo") {
		t.Fatalf("container name: %s", joined)
	}
	if !strings.Contains(joined, "-p 10.66.66.1:27018:27017") {
		t.Fatalf("publish: %s", joined)
	}
	if !strings.Contains(joined, "--network xvpn-apps") {
		t.Fatalf("rede: %s", joined)
	}
	if _, ok := f.writes["/opt/xvpn/data/svc/appdb/.auth-ok"]; !ok {
		t.Fatal("marker .auth-ok ausente")
	}
	if !strings.Contains(joined, "--auth") {
		t.Fatalf("recreate com --auth: %s", joined)
	}
}

func TestApplyService_MongoClientDockerNetwork(t *testing.T) {
	f := newFakeSvc()
	raw := `{"action":"apply","slug":"tenantdb","kind":"mongo","bind":"10.66.66.1","port":27019,"password":"root-secret-ok","docker_network":"xvpn-cli-acme"}`
	if err := ApplyService(f, strings.NewReader(raw)); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(f.syscalls, "\n")
	if !strings.Contains(joined, "--network xvpn-cli-acme") {
		t.Fatalf("rede cliente: %s", joined)
	}
}

func TestApplyService_MongoAdminCreateUser(t *testing.T) {
	f := newFakeSvc()
	raw := `{"action":"mongo-admin","op":"create-user","slug":"appdb","kind":"mongo","bind":"10.66.66.1","port":27018,"password":"root-secret-ok","username":"app","user_password":"app-secret-ok","roles":[{"role":"readWrite","db":"appdata"}]}`
	if err := ApplyService(f, strings.NewReader(raw)); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(f.syscalls, "\n")
	if !strings.Contains(joined, "docker exec") || !strings.Contains(joined, "createUser") {
		t.Fatalf("create-user via docker exec: %s", joined)
	}
}

func TestApplyService_StopRemovesMongoContainer(t *testing.T) {
	f := newFakeSvc()
	if err := ApplyService(f, strings.NewReader(`{"action":"stop","slug":"appdb","kind":"mongo","bind":"10.66.66.1","port":27018}`)); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(f.syscalls, "\n")
	if !strings.Contains(joined, "docker rm -f xvpn-svc-appdb-mongo") {
		t.Fatalf("stop: %s", joined)
	}
}

func TestApplyService_StopRemovesUnit(t *testing.T) {
	f := newFakeSvc()
	f.writes["/etc/systemd/system/xvpn-svc-cache.service"] = "unit"
	if err := ApplyService(f, strings.NewReader(`{"action":"stop","slug":"cache","kind":"redis","bind":"10.66.66.1","port":6379}`)); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.writes["/etc/systemd/system/xvpn-svc-cache.service"]; ok {
		t.Fatal("unit deveria ter sido removida")
	}
}

func TestApplyService_LBRejectsZeroBackend(t *testing.T) {
	f := newFakeSvc()
	err := ApplyService(f, strings.NewReader(`{"action":"apply","slug":"edge","kind":"lb","bind":"10.66.66.1","port":9080,"backends":["0.0.0.0:80"]}`))
	if err == nil {
		t.Fatal("backend 0.0.0.0 deveria falhar")
	}
}
