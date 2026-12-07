package provision

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

type fakeXcRunner struct {
	dockerCalls     [][]string
	files           map[string]string
	dirs            map[string]bool
	hostCalls       [][]string
	failDocker      map[string]bool
	failDockerExact map[string]bool
}

func (f *fakeXcRunner) LookPath(bin string) (string, error) {
	if bin == "ttyd" || strings.HasSuffix(bin, "/ttyd") {
		return "/opt/xvpn/bin/ttyd", nil
	}
	return "/bin/" + bin, nil
}
func (f *fakeXcRunner) RemoveAll(path string) error {
	for k := range f.files {
		if strings.HasPrefix(k, path) {
			delete(f.files, k)
		}
	}
	return nil
}
func (f *fakeXcRunner) Git(args ...string) error {
	f.hostCalls = append(f.hostCalls, append([]string{"git"}, args...))
	return nil
}
func (f *fakeXcRunner) MkdirAll(path string, _ os.FileMode) error {
	if f.dirs == nil {
		f.dirs = map[string]bool{}
	}
	f.dirs[path] = true
	return nil
}
func (f *fakeXcRunner) Docker(args ...string) error {
	f.dockerCalls = append(f.dockerCalls, append([]string{}, args...))
	key := strings.Join(args, " ")
	if f.failDockerExact[key] {
		return fmt.Errorf("docker %s failed", key)
	}
	if len(args) > 0 && f.failDocker[args[0]] {
		return fmt.Errorf("docker %s failed", args[0])
	}
	return nil
}
func (f *fakeXcRunner) DockerOutput(args ...string) (string, error) {
	f.dockerCalls = append(f.dockerCalls, append([]string{}, args...))
	return "", nil
}
func (f *fakeXcRunner) WriteFile(path, content string, _ os.FileMode) error {
	if f.files == nil {
		f.files = map[string]string{}
	}
	f.files[path] = content
	return nil
}
func (f *fakeXcRunner) Remove(path string) error {
	delete(f.files, path)
	return nil
}
func (f *fakeXcRunner) HostCmd(name string, args ...string) error {
	f.hostCalls = append(f.hostCalls, append([]string{name}, args...))
	return nil
}

func TestAllocateXContainerPort(t *testing.T) {
	p, err := AllocateXContainerPort([]int{20000, 20001})
	if err != nil || p != 20002 {
		t.Fatalf("got %d %v", p, err)
	}
	used := make([]int, 0, store.XContainerPortMax-store.XContainerPortMin+1)
	for i := store.XContainerPortMin; i <= store.XContainerPortMax; i++ {
		used = append(used, i)
	}
	if _, err := AllocateXContainerPort(used); err == nil {
		t.Fatal("esperava esgotamento")
	}
}

func TestApplyXContainerCreate(t *testing.T) {
	r := &fakeXcRunner{}
	dir := t.TempDir()
	nginx := filepath.Join(dir, "nginx")
	data := filepath.Join(dir, "data")
	spec := XcSpec{
		Action: "create", Name: "hello", Image: "ubuntu:24.04", HostPort: 20005,
		ExtraPorts: []XcExtraPort{{ContainerPort: 3000, HostPort: 20006}},
		TtydPort:   20100, CPULimit: "1", MemLimit: "512m",
	}
	raw, _ := json.Marshal(spec)
	if err := ApplyXContainer(r, bytes.NewReader(raw), nginx, data); err != nil {
		t.Fatal(err)
	}
	if len(r.dockerCalls) < 2 {
		t.Fatalf("docker calls: %v", r.dockerCalls)
	}
	run := r.dockerCalls[len(r.dockerCalls)-1]
	joined := strings.Join(run, " ")
	if !strings.Contains(joined, "127.0.0.1:20005:80") {
		t.Fatalf("publish ausente: %s", joined)
	}
	if !strings.Contains(joined, "127.0.0.1:20006:3000") {
		t.Fatalf("extra publish ausente: %s", joined)
	}
	if !strings.Contains(joined, "--memory 512m") {
		t.Fatalf("mem: %s", joined)
	}
	if !strings.Contains(joined, "--network xvpn-apps") {
		t.Fatalf("rede xvpn-apps ausente: %s", joined)
	}
	if !strings.Contains(joined, "host.docker.internal:host-gateway") {
		t.Fatalf("host-gateway ausente: %s", joined)
	}
	conf := filepath.Join(nginx, "hello.conf")
	body, ok := r.files[conf]
	if !ok || !strings.Contains(body, "hello.container.ihuull.com") {
		t.Fatalf("nginx conf: %v %q", ok, body)
	}
	if !strings.Contains(body, "hello-3000.container.ihuull.com") {
		t.Fatalf("extra server_name ausente: %q", body)
	}
	if !strings.Contains(body, "listen 66.29.147.100:443 ssl http2") {
		t.Fatalf("esperava listen no IP público: %q", body)
	}
	if !strings.Contains(body, "xcontainers-empty.html") {
		t.Fatalf("esperava error_page default: %q", body)
	}
	if !strings.Contains(joined, "sleep infinity") {
		t.Fatalf("ubuntu deve usar sleep: %s", joined)
	}
	ttydConf := filepath.Join(defaultXContainerTtydNginxDir, "hello.conf")
	tb, ok := r.files[ttydConf]
	if !ok || !strings.Contains(tb, "xc-hello.corp.ihuull.com") {
		t.Fatalf("ttyd nginx: %v %q", ok, tb)
	}
	if !strings.Contains(tb, "listen 10.66.66.1:443") {
		t.Fatalf("ttyd deve escutar só wg0: %q", tb)
	}
}

func TestApplyXContainerClientDockerNetworkAndVPNExposure(t *testing.T) {
	r := &fakeXcRunner{}
	dir := t.TempDir()
	nginx := filepath.Join(dir, "nginx")
	data := filepath.Join(dir, "data")
	spec := XcSpec{
		Action: "create", Name: "priv", Image: "ubuntu:24.04", HostPort: 20010,
		TtydPort: 20110, CPULimit: "1", MemLimit: "512m",
		DockerNetwork: "xvpn-cli-acme", Exposure: store.XContainerNetworkVPN,
	}
	raw, _ := json.Marshal(spec)
	if err := ApplyXContainer(r, bytes.NewReader(raw), nginx, data); err != nil {
		t.Fatal(err)
	}
	run := r.dockerCalls[len(r.dockerCalls)-1]
	joined := strings.Join(run, " ")
	if !strings.Contains(joined, "--network xvpn-cli-acme") {
		t.Fatalf("rede cliente ausente: %s", joined)
	}
	conf := filepath.Join(nginx, "priv.conf")
	body := r.files[conf]
	if strings.Contains(body, "listen 66.29.147.100") {
		t.Fatalf("vpn não deve publicar nginx público: %q", body)
	}
	if !strings.Contains(body, "exposure=vpn") {
		t.Fatalf("marcador vpn ausente: %q", body)
	}
}

func TestApplyXContainerEnvAndUpgrade(t *testing.T) {
	r := &fakeXcRunner{}
	dir := t.TempDir()
	spec := XcSpec{
		Action: "create", Name: "app", Image: "nginx:alpine", HostPort: 20020,
		TtydPort: 20120, CPULimit: "1", MemLimit: "1g",
		Env: map[string]string{"PORT": "80", "DATABASE_URL": "mongodb://u:p@svc-x.corp:27018/db"},
	}
	raw, _ := json.Marshal(spec)
	if err := ApplyXContainer(r, bytes.NewReader(raw), filepath.Join(dir, "nginx"), filepath.Join(dir, "data")); err != nil {
		t.Fatal(err)
	}
	run := r.dockerCalls[len(r.dockerCalls)-1]
	joined := strings.Join(run, " ")
	if !strings.Contains(joined, "-e DATABASE_URL=mongodb://u:p@svc-x.corp:27018/db") {
		t.Fatalf("env ausente: %s", joined)
	}
	if !strings.Contains(joined, "-e PORT=80") {
		t.Fatalf("PORT ausente: %s", joined)
	}
	body := r.files[filepath.Join(dir, "nginx", "app.conf")]
	if !strings.Contains(body, `proxy_set_header Upgrade $http_upgrade`) {
		t.Fatalf("Upgrade header: %q", body)
	}
	if !strings.Contains(body, `Connection "upgrade"`) {
		t.Fatalf("Connection upgrade: %q", body)
	}
}

func TestApplyXContainerDeployStatic(t *testing.T) {
	r := &fakeXcRunner{}
	dir := t.TempDir()
	nginx := filepath.Join(dir, "nginx")
	data := filepath.Join(dir, "data")
	bare := "/opt/xvpn/data/git/xcorp/lab.git"
	spec := XcSpec{
		Action: "deploy", Name: "site", Image: "ubuntu:24.04", HostPort: 20010,
		TtydPort: 20110, DeployMode: "static", BarePath: bare, DeployRef: "main",
		CPULimit: "1", MemLimit: "512m",
	}
	raw, _ := json.Marshal(spec)
	if err := ApplyXContainer(r, bytes.NewReader(raw), nginx, data); err != nil {
		t.Fatal(err)
	}
	run := r.dockerCalls[len(r.dockerCalls)-1]
	joined := strings.Join(run, " ")
	if !strings.Contains(joined, "nginx:alpine") {
		t.Fatalf("deploy static deve usar nginx: %s", joined)
	}
	if !strings.Contains(joined, "/usr/share/nginx/html:ro") {
		t.Fatalf("mount www ausente: %s", joined)
	}
	gitJoined := ""
	for _, c := range r.hostCalls {
		gitJoined += strings.Join(c, " ") + "\n"
	}
	if !strings.Contains(gitJoined, "archive") {
		t.Fatalf("esperava git archive: %s", gitJoined)
	}
}

func TestApplyXContainerImagePullFailsKeepsNoRm(t *testing.T) {
	r := &fakeXcRunner{failDocker: map[string]bool{"pull": true}}
	dir := t.TempDir()
	spec := XcSpec{
		Action: "deploy", Name: "site", Image: "registry.corp.ihuull.com/wiz/lab:latest",
		HostPort: 20011, TtydPort: 20111, DeployMode: "image", DeployRef: "latest",
		CPULimit: "1", MemLimit: "512m",
	}
	raw, _ := json.Marshal(spec)
	if err := ApplyXContainer(r, bytes.NewReader(raw), filepath.Join(dir, "nginx"), filepath.Join(dir, "data")); err == nil {
		t.Fatal("esperava falha no pull")
	}
	for _, c := range r.dockerCalls {
		joined := strings.Join(c, " ")
		if strings.HasPrefix(joined, "rm ") {
			t.Fatalf("não deve rm antes de pull OK: %v", r.dockerCalls)
		}
	}
}

func TestXcPullRegistryImageFallsBackToLoopback(t *testing.T) {
	r := &fakeXcRunner{
		failDockerExact: map[string]bool{"pull registry.corp.ihuull.com/wiz/lab:latest": true},
	}
	img := "registry.corp.ihuull.com/wiz/lab:latest"
	if err := xcPullRegistryImage(r, img); err != nil {
		t.Fatal(err)
	}
	joined := ""
	for _, c := range r.dockerCalls {
		joined += strings.Join(c, " ") + "\n"
	}
	if !strings.Contains(joined, "pull 127.0.0.1:5000/wiz/lab:latest") {
		t.Fatalf("esperava pull loopback: %s", joined)
	}
	if !strings.Contains(joined, "tag 127.0.0.1:5000/wiz/lab:latest "+img) {
		t.Fatalf("esperava tag canon: %s", joined)
	}
}

func TestApplyXContainerRejectsBadImage(t *testing.T) {
	r := &fakeXcRunner{}
	spec := XcSpec{Action: "create", Name: "hello", Image: "evil/root:latest", HostPort: 20000}
	raw, _ := json.Marshal(spec)
	if err := ApplyXContainer(r, bytes.NewReader(raw), t.TempDir(), t.TempDir()); err == nil {
		t.Fatal("esperava rejeição de imagem")
	}
}
