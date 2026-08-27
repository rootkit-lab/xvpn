package provision

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

const (
	defaultXContainerNginxDir = "/etc/nginx/xvpn-containers.d"
	defaultXContainerDataRoot = "/opt/xvpn/data/xcontainers"
)

var (
	xcNameRe  = regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}[a-z0-9]$`)
	xcImageRe = regexp.MustCompile(`^[a-z0-9]+(/[a-z0-9._-]+)?:[A-Za-z0-9._-]{1,64}$`)
	xcMemRe   = regexp.MustCompile(`^[0-9]+[mMgG]$`)
	xcCPURe   = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)
)

var allowedXContainerImages = map[string]struct{}{
	"ubuntu:24.04": {},
	"ubuntu:22.04": {},
	"nginx:alpine": {},
}

// XcSpec é o JSON do subcomando xc-apply (stdin).
type XcSpec struct {
	Action    string `json:"action"` // create | start | stop | delete
	Name      string `json:"name"`
	Image     string `json:"image,omitempty"`
	HostPort  uint16 `json:"host_port,omitempty"`
	CPULimit  string `json:"cpu_limit,omitempty"`
	MemLimit  string `json:"mem_limit,omitempty"`
	Container string `json:"container,omitempty"` // docker name
}

// XcRunner isola docker/nginx para testes.
type XcRunner interface {
	LookPath(bin string) (string, error)
	MkdirAll(path string, perm os.FileMode) error
	Docker(args ...string) error
	DockerOutput(args ...string) (string, error)
	WriteFile(path, content string, perm os.FileMode) error
	Remove(path string) error
	HostCmd(name string, args ...string) error
}

type osXcRunner struct{}

// NewXcRunner devolve o runner de produção.
func NewXcRunner() XcRunner { return osXcRunner{} }

func (osXcRunner) LookPath(bin string) (string, error) { return exec.LookPath(bin) }

func (osXcRunner) MkdirAll(path string, perm os.FileMode) error {
	return os.MkdirAll(path, perm)
}

func (osXcRunner) Docker(args ...string) error {
	_, err := dockerCombined(args...)
	return err
}

func (osXcRunner) DockerOutput(args ...string) (string, error) {
	return dockerCombined(args...)
}

func (osXcRunner) WriteFile(path, content string, perm os.FileMode) error {
	return os.WriteFile(path, []byte(content), perm)
}

func (osXcRunner) Remove(path string) error {
	return os.Remove(path)
}

func (osXcRunner) HostCmd(name string, args ...string) error {
	base := filepath.Base(name)
	if base == "nginx" && (len(args) != 1 || args[0] != "-t") {
		return fmt.Errorf("nginx recusado")
	}
	if base == "systemctl" && !(len(args) == 2 && args[0] == "reload" && args[1] == "nginx") {
		return fmt.Errorf("systemctl recusado")
	}
	bin, err := exec.LookPath(name)
	if err != nil {
		return err
	}
	cmd := exec.Command(bin, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %s", name, strings.TrimSpace(string(out)))
	}
	return nil
}

// ApplyXContainer lê JSON do stdin e aplica create/start/stop/delete.
func ApplyXContainer(r XcRunner, stdin io.Reader, nginxDir, dataRoot string) error {
	if nginxDir == "" {
		nginxDir = defaultXContainerNginxDir
	}
	if dataRoot == "" {
		dataRoot = defaultXContainerDataRoot
	}
	raw, err := io.ReadAll(stdin)
	if err != nil {
		return fmt.Errorf("lendo stdin: %w", err)
	}
	var spec XcSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		return fmt.Errorf("JSON inválido")
	}
	spec, err = validateXcSpec(spec)
	if err != nil {
		return err
	}
	cname := dockerContainerName(spec.Name)
	switch spec.Action {
	case "create", "start":
		return xcUpsert(r, spec, cname, nginxDir, dataRoot)
	case "stop":
		_ = r.Docker("stop", cname)
		return xcWriteNginx(r, nginxDir, spec.Name, 0, false)
	case "delete":
		_ = r.Docker("rm", "-f", cname)
		_ = r.Remove(filepath.Join(nginxDir, spec.Name+".conf"))
		_ = xcReloadNginx(r)
		home := filepath.Join(dataRoot, spec.Name)
		_ = os.RemoveAll(home)
		return nil
	default:
		return fmt.Errorf("action inválida")
	}
}

func validateXcSpec(spec XcSpec) (XcSpec, error) {
	spec.Action = strings.TrimSpace(strings.ToLower(spec.Action))
	spec.Name = strings.TrimSpace(strings.ToLower(spec.Name))
	if !xcNameRe.MatchString(spec.Name) {
		return XcSpec{}, fmt.Errorf("nome inválido")
	}
	switch spec.Action {
	case "create", "start", "stop", "delete":
	default:
		return XcSpec{}, fmt.Errorf("action inválida")
	}
	if spec.Action == "create" || spec.Action == "start" {
		if spec.Image == "" {
			spec.Image = store.DefaultXContainerImage
		}
		if err := validateXContainerImage(spec.Image); err != nil {
			return XcSpec{}, err
		}
		if spec.HostPort < store.XContainerPortMin || spec.HostPort > store.XContainerPortMax {
			return XcSpec{}, fmt.Errorf("porta fora da faixa %d–%d", store.XContainerPortMin, store.XContainerPortMax)
		}
		if spec.CPULimit == "" {
			spec.CPULimit = "1"
		}
		if !xcCPURe.MatchString(spec.CPULimit) {
			return XcSpec{}, fmt.Errorf("cpu_limit inválido")
		}
		if spec.MemLimit == "" {
			spec.MemLimit = "512m"
		}
		if !xcMemRe.MatchString(spec.MemLimit) {
			return XcSpec{}, fmt.Errorf("mem_limit inválido")
		}
	}
	return spec, nil
}

func validateXContainerImage(image string) error {
	if !xcImageRe.MatchString(image) {
		return fmt.Errorf("imagem inválida")
	}
	if _, ok := allowedXContainerImages[image]; !ok {
		return fmt.Errorf("imagem fora da allowlist")
	}
	return nil
}

func dockerContainerName(name string) string {
	return "xvpn-xc-" + name
}

func xcUpsert(r XcRunner, spec XcSpec, cname, nginxDir, dataRoot string) error {
	if _, err := r.LookPath("docker"); err != nil {
		return fmt.Errorf("docker não encontrado")
	}
	home := filepath.Join(dataRoot, spec.Name)
	if err := r.MkdirAll(home, 0o750); err != nil {
		return err
	}
	if err := r.MkdirAll(nginxDir, 0o755); err != nil {
		return err
	}
	_ = r.Docker("rm", "-f", cname)
	publish := fmt.Sprintf("127.0.0.1:%d:80", spec.HostPort)
	args := []string{
		"run", "-d",
		"--name", cname,
		"--restart", "unless-stopped",
		"--cpus", spec.CPULimit,
		"--memory", spec.MemLimit,
		"--security-opt", "no-new-privileges:true",
		"--cap-drop", "ALL",
		"--cap-add", "CHOWN",
		"--cap-add", "SETUID",
		"--cap-add", "SETGID",
		"--cap-add", "DAC_OVERRIDE",
		"--cap-add", "NET_BIND_SERVICE",
		"-p", publish,
		"-v", home + ":/data",
		spec.Image,
	}
	// Ubuntu allowlist: shell idle (VM-like). nginx:alpine keeps image CMD.
	if strings.HasPrefix(spec.Image, "ubuntu:") {
		args = append(args, "sleep", "infinity")
	}
	if err := r.Docker(args...); err != nil {
		return err
	}
	return xcWriteNginx(r, nginxDir, spec.Name, spec.HostPort, true)
}

func xcWriteNginx(r XcRunner, nginxDir, name string, port uint16, enable bool) error {
	path := filepath.Join(nginxDir, name+".conf")
	if !enable || port == 0 {
		_ = r.Remove(path)
		return xcReloadNginx(r)
	}
	body := fmt.Sprintf(`# Gerado por xc-apply — não edite.
# %s → 127.0.0.1:%d (PLAN.md §5 / Fase 72)
server {
    listen 66.29.147.100:443 ssl http2;
    server_name %s.container.ihuull.com;

    ssl_certificate     /etc/letsencrypt/live/container.ihuull.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/container.ihuull.com/privkey.pem;
    ssl_protocols TLSv1.2 TLSv1.3;

    add_header X-Content-Type-Options "nosniff" always;
    add_header Referrer-Policy "strict-origin-when-cross-origin" always;

    client_max_body_size 32m;

    location / {
        proxy_pass http://127.0.0.1:%d;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_read_timeout 300s;
        proxy_send_timeout 300s;
    }
}
`, name, port, name, port)
	if err := r.WriteFile(path, body, 0o644); err != nil {
		return err
	}
	return xcReloadNginx(r)
}

func xcReloadNginx(r XcRunner) error {
	if err := r.HostCmd("nginx", "-t"); err != nil {
		return fmt.Errorf("nginx -t: %w", err)
	}
	return r.HostCmd("systemctl", "reload", "nginx")
}

// AllocateXContainerPort escolhe a menor porta livre na faixa.
func AllocateXContainerPort(used []int) (int, error) {
	busy := make(map[int]struct{}, len(used))
	for _, p := range used {
		busy[p] = struct{}{}
	}
	for p := store.XContainerPortMin; p <= store.XContainerPortMax; p++ {
		if _, ok := busy[p]; !ok {
			return p, nil
		}
	}
	return 0, fmt.Errorf("sem portas livres (%d–%d)", store.XContainerPortMin, store.XContainerPortMax)
}

// ParseHostPort is a tiny helper for tests/docs.
func ParseHostPort(s string) (int, error) {
	return strconv.Atoi(s)
}
