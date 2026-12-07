package provision

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

const (
	defaultXContainerNginxDir     = "/etc/nginx/xvpn-containers.d"
	defaultXContainerTtydNginxDir = "/etc/nginx/xvpn-containers-ttyd.d"
	defaultXContainerDataRoot     = "/opt/xvpn/data/xcontainers"
	defaultXContainerTtydBin      = "/opt/xvpn/bin/ttyd"
	defaultXContainerUnitDir      = "/etc/systemd/system"
	defaultXContainerEmptyHTMLDir = "/var/www/xcontainers-default"
	defaultXContainerGitRoot      = "/opt/xvpn/data/git"
	defaultXContainerDockerNet    = "xvpn-apps"
)

var (
	xcNameRe          = regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}[a-z0-9]$`)
	xcImageRe         = regexp.MustCompile(`^[a-z0-9]+(/[a-z0-9._-]+)?:[A-Za-z0-9._-]{1,64}$`)
	xcRegistryImageRe = regexp.MustCompile(`^registry\.corp\.ihuull\.com/[a-z0-9-]+/[a-z0-9-]+:[A-Za-z0-9._-]{1,64}$`)
	xcMemRe           = regexp.MustCompile(`^[0-9]+[mMgG]$`)
	xcCPURe           = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)
	xcUnitRe          = regexp.MustCompile(`^xvpn-xc-ttyd-[a-z][a-z0-9-]{1,30}[a-z0-9]\.service$`)
	xcRefRe           = regexp.MustCompile(`^[A-Za-z0-9._/-]{1,128}$`)
)

var allowedXContainerImages = map[string]struct{}{
	"ubuntu:24.04": {},
	"ubuntu:22.04": {},
	"nginx:alpine": {},
}

// AllowedXContainerImages devolve a allowlist ordenada (UI/settings).
func AllowedXContainerImages() []string {
	out := make([]string, 0, len(allowedXContainerImages))
	for img := range allowedXContainerImages {
		out = append(out, img)
	}
	sort.Strings(out)
	return out
}

// XcExtraPort is a container→host publish for extras.
type XcExtraPort struct {
	ContainerPort uint16 `json:"container_port"`
	HostPort      uint16 `json:"host_port"`
}

// XcSpec é o JSON do subcomando xc-apply (stdin).
type XcSpec struct {
	Action     string            `json:"action"` // create | start | stop | delete | deploy
	Name       string            `json:"name"`
	Image      string            `json:"image,omitempty"`
	HostPort   uint16            `json:"host_port,omitempty"`
	ExtraPorts []XcExtraPort     `json:"extra_ports,omitempty"`
	TtydPort   uint16            `json:"ttyd_port,omitempty"`
	CPULimit   string            `json:"cpu_limit,omitempty"`
	MemLimit   string            `json:"mem_limit,omitempty"`
	Container  string            `json:"container,omitempty"`
	DeployMode string            `json:"deploy_mode,omitempty"` // static | image
	BarePath   string            `json:"bare_path,omitempty"`
	DeployRef  string            `json:"deploy_ref,omitempty"`
	MountWWW   bool              `json:"mount_www,omitempty"`
	Env        map[string]string `json:"env,omitempty"`
	// DockerNetwork is xvpn-cli-<client-slug> (#55). Empty → legacy xvpn-apps.
	DockerNetwork string `json:"docker_network,omitempty"`
	// Exposure is public | vpn (#55). vpn skips public *.container.ihuull.com nginx.
	Exposure string `json:"exposure,omitempty"`
}

// XcRunner isola docker/nginx/systemd/git para testes.
type XcRunner interface {
	LookPath(bin string) (string, error)
	MkdirAll(path string, perm os.FileMode) error
	Docker(args ...string) error
	DockerOutput(args ...string) (string, error)
	WriteFile(path, content string, perm os.FileMode) error
	Remove(path string) error
	RemoveAll(path string) error
	Git(args ...string) error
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

func (osXcRunner) RemoveAll(path string) error {
	return os.RemoveAll(path)
}

func (osXcRunner) Git(args ...string) error {
	bin, err := exec.LookPath("git")
	if err != nil {
		return err
	}
	cmd := exec.Command(bin, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

func (osXcRunner) HostCmd(name string, args ...string) error {
	base := filepath.Base(name)
	switch base {
	case "nginx":
		if len(args) != 1 || args[0] != "-t" {
			return fmt.Errorf("nginx recusado")
		}
	case "systemctl":
		if !xcSystemctlAllowed(args) {
			return fmt.Errorf("systemctl recusado")
		}
	case "tar":
		if !xcTarAllowed(args) {
			return fmt.Errorf("tar recusado")
		}
	default:
		return fmt.Errorf("comando recusado")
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

func xcTarAllowed(args []string) bool {
	// tar -xf <file> -C <dir>
	if len(args) != 4 || args[0] != "-xf" || args[2] != "-C" {
		return false
	}
	return filepath.IsAbs(args[1]) && filepath.IsAbs(args[3])
}

func xcSystemctlAllowed(args []string) bool {
	if len(args) == 2 && args[0] == "reload" && args[1] == "nginx" {
		return true
	}
	if len(args) == 1 && args[0] == "daemon-reload" {
		return true
	}
	if len(args) == 3 && (args[0] == "enable" || args[0] == "disable") && args[1] == "--now" {
		return xcUnitRe.MatchString(args[2])
	}
	if len(args) == 2 && (args[0] == "start" || args[0] == "stop") {
		return xcUnitRe.MatchString(args[1])
	}
	return false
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
	ttydNginx := defaultXContainerTtydNginxDir
	switch spec.Action {
	case "create", "start":
		return xcUpsert(r, spec, cname, nginxDir, ttydNginx, dataRoot)
	case "deploy":
		return xcDeploy(r, spec, cname, nginxDir, ttydNginx, dataRoot)
	case "stop":
		_ = r.Docker("stop", cname)
		_ = xcStopTtyd(r, spec.Name)
		return xcWriteNginx(r, nginxDir, ttydNginx, spec, false)
	case "delete":
		_ = r.Docker("rm", "-f", cname)
		_ = xcStopTtyd(r, spec.Name)
		_ = r.Remove(filepath.Join(defaultXContainerUnitDir, ttydUnitName(spec.Name)))
		_ = r.HostCmd("systemctl", "daemon-reload")
		_ = r.Remove(filepath.Join(nginxDir, spec.Name+".conf"))
		_ = r.Remove(filepath.Join(ttydNginx, spec.Name+".conf"))
		_ = xcReloadNginx(r)
		home := filepath.Join(dataRoot, spec.Name)
		_ = r.RemoveAll(home)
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
	case "create", "start", "stop", "delete", "deploy":
	default:
		return XcSpec{}, fmt.Errorf("action inválida")
	}
	if spec.Action == "create" || spec.Action == "start" || spec.Action == "deploy" {
		if spec.Image == "" {
			spec.Image = store.DefaultXContainerImage
		}
		if err := validateXContainerImage(spec.Image); err != nil {
			return XcSpec{}, err
		}
		if spec.HostPort < store.XContainerPortMin || spec.HostPort > store.XContainerPortMax {
			return XcSpec{}, fmt.Errorf("porta fora da faixa %d–%d", store.XContainerPortMin, store.XContainerPortMax)
		}
		if len(spec.ExtraPorts) > store.MaxXContainerExtraPorts {
			return XcSpec{}, fmt.Errorf("máximo %d portas extras", store.MaxXContainerExtraPorts)
		}
		seen := map[uint16]struct{}{}
		for _, ep := range spec.ExtraPorts {
			if !store.ValidXContainerExtraPort(int(ep.ContainerPort)) {
				return XcSpec{}, fmt.Errorf("porta container %d fora da allowlist", ep.ContainerPort)
			}
			if ep.HostPort < store.XContainerPortMin || ep.HostPort > store.XContainerPortMax {
				return XcSpec{}, fmt.Errorf("host_port extra fora da faixa")
			}
			if ep.HostPort == spec.HostPort {
				return XcSpec{}, fmt.Errorf("host_port extra colide com primary")
			}
			if _, ok := seen[ep.ContainerPort]; ok {
				return XcSpec{}, fmt.Errorf("porta container duplicada")
			}
			seen[ep.ContainerPort] = struct{}{}
		}
		if spec.TtydPort != 0 && (spec.TtydPort < store.XContainerTtydPortMin || spec.TtydPort > store.XContainerTtydPortMax) {
			return XcSpec{}, fmt.Errorf("ttyd_port fora da faixa %d–%d", store.XContainerTtydPortMin, store.XContainerTtydPortMax)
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
		env, err := store.NormalizeXContainerEnv(spec.Env)
		if err != nil {
			return XcSpec{}, err
		}
		spec.Env = env
		if spec.Action == "deploy" {
			mode := strings.TrimSpace(strings.ToLower(spec.DeployMode))
			if mode != store.XContainerDeployStatic && mode != store.XContainerDeployImage {
				return XcSpec{}, fmt.Errorf("deploy_mode inválido")
			}
			spec.DeployMode = mode
			if spec.DeployRef == "" {
				spec.DeployRef = "main"
			}
			if !xcRefRe.MatchString(spec.DeployRef) {
				return XcSpec{}, fmt.Errorf("deploy_ref inválido")
			}
			if mode == store.XContainerDeployStatic {
				bare := strings.TrimSpace(spec.BarePath)
				if bare == "" || !filepath.IsAbs(bare) || !strings.HasSuffix(bare, ".git") {
					return XcSpec{}, fmt.Errorf("bare_path inválido")
				}
				rel, err := filepath.Rel(filepath.Clean(defaultXContainerGitRoot), filepath.Clean(bare))
				if err != nil || strings.HasPrefix(rel, "..") {
					return XcSpec{}, fmt.Errorf("bare_path fora do git root")
				}
				spec.BarePath = filepath.Clean(bare)
				spec.Image = "nginx:alpine"
				spec.MountWWW = true
			}
		}
	}
	return spec, nil
}

func validateXContainerImage(image string) error {
	if _, ok := allowedXContainerImages[image]; ok {
		return nil
	}
	if xcRegistryImageRe.MatchString(image) {
		return nil
	}
	if !xcImageRe.MatchString(image) {
		return fmt.Errorf("imagem inválida")
	}
	return fmt.Errorf("imagem fora da allowlist")
}

func dockerContainerName(name string) string {
	return "xvpn-xc-" + name
}

// xcPullRegistryImage pulls via registry.corp; on auth failure falls back to the
// same-host registry:2 on 127.0.0.1:5000 (no JWE) and retags to the canonical name.
func xcPullRegistryImage(r XcRunner, image string) error {
	err := r.Docker("pull", image)
	if err == nil {
		return nil
	}
	local := strings.Replace(image, "registry.corp.ihuull.com/", "127.0.0.1:5000/", 1)
	if local == image {
		return fmt.Errorf("pull registry (publique a imagem via CI ou use mode static): %w", err)
	}
	if err2 := r.Docker("pull", local); err2 != nil {
		return fmt.Errorf("pull registry (publique a imagem via CI ou use mode static): %w", err)
	}
	if err3 := r.Docker("tag", local, image); err3 != nil {
		return fmt.Errorf("tag registry local→canon: %w", err3)
	}
	return nil
}

func ttydUnitName(name string) string {
	return "xvpn-xc-ttyd-" + name + ".service"
}

func xcDockerNet(spec XcSpec) string {
	n := strings.TrimSpace(spec.DockerNetwork)
	if n == "" {
		return defaultXContainerDockerNet
	}
	return n
}

func xcUpsert(r XcRunner, spec XcSpec, cname, nginxDir, ttydNginx, dataRoot string) error {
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
	if err := r.MkdirAll(ttydNginx, 0o755); err != nil {
		return err
	}
	// Pull before rm so a failed registry pull does not leave the instance without a container.
	if strings.HasPrefix(spec.Image, "registry.corp.ihuull.com/") {
		if err := xcPullRegistryImage(r, spec.Image); err != nil {
			return err
		}
	}
	netName := xcDockerNet(spec)
	_ = r.Docker("rm", "-f", cname)
	_ = r.Docker("network", "create", netName)
	args := []string{
		"run", "-d",
		"--name", cname,
		"--restart", "unless-stopped",
		"--network", netName,
		"--add-host", "host.docker.internal:host-gateway",
		"--cpus", spec.CPULimit,
		"--memory", spec.MemLimit,
		"--security-opt", "no-new-privileges:true",
		"--cap-drop", "ALL",
		"--cap-add", "CHOWN",
		"--cap-add", "SETUID",
		"--cap-add", "SETGID",
		"--cap-add", "DAC_OVERRIDE",
		"--cap-add", "NET_BIND_SERVICE",
		"-p", fmt.Sprintf("127.0.0.1:%d:80", spec.HostPort),
		"-v", home + ":/data",
	}
	if spec.MountWWW {
		www := filepath.Join(home, "www")
		if err := r.MkdirAll(www, 0o755); err != nil {
			return err
		}
		args = append(args, "-v", www+":/usr/share/nginx/html:ro")
	}
	for _, ep := range spec.ExtraPorts {
		args = append(args, "-p", fmt.Sprintf("127.0.0.1:%d:%d", ep.HostPort, ep.ContainerPort))
	}
	if len(spec.Env) > 0 {
		keys := make([]string, 0, len(spec.Env))
		for k := range spec.Env {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			args = append(args, "-e", k+"="+spec.Env[k])
		}
	}
	args = append(args, spec.Image)
	if strings.HasPrefix(spec.Image, "ubuntu:") && !spec.MountWWW {
		args = append(args, "sleep", "infinity")
	}
	if err := r.Docker(args...); err != nil {
		return err
	}
	if err := xcWriteNginx(r, nginxDir, ttydNginx, spec, true); err != nil {
		return err
	}
	if spec.TtydPort > 0 {
		return xcEnsureTtyd(r, spec)
	}
	return xcStopTtyd(r, spec.Name)
}

func xcWriteNginx(r XcRunner, nginxDir, ttydNginx string, spec XcSpec, enable bool) error {
	path := filepath.Join(nginxDir, spec.Name+".conf")
	ttydPath := filepath.Join(ttydNginx, spec.Name+".conf")
	if !enable || spec.HostPort == 0 {
		_ = r.Remove(path)
		_ = r.Remove(ttydPath)
		return xcReloadNginx(r)
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf(`# Gerado por xc-apply — não edite.
# %s → 127.0.0.1:%d (PLAN.md §5 / Fase 72)
`, spec.Name, spec.HostPort))
	if strings.EqualFold(strings.TrimSpace(spec.Exposure), store.XContainerNetworkVPN) {
		b.WriteString("# exposure=vpn — sem server block público\n")
	} else {
		b.WriteString(xcPublicServerBlock(spec.Name+".container.ihuull.com", spec.HostPort))
		for _, ep := range spec.ExtraPorts {
			fqdn := fmt.Sprintf("%s-%d.container.ihuull.com", spec.Name, ep.ContainerPort)
			b.WriteString("\n")
			b.WriteString(fmt.Sprintf("# %s → 127.0.0.1:%d (container :%d)\n", fqdn, ep.HostPort, ep.ContainerPort))
			b.WriteString(xcPublicServerBlock(fqdn, ep.HostPort))
		}
	}
	if err := r.WriteFile(path, b.String(), 0o644); err != nil {
		return err
	}
	if spec.TtydPort > 0 {
		if err := r.WriteFile(ttydPath, xcTtydServerBlock(spec.Name, spec.TtydPort), 0o644); err != nil {
			return err
		}
	} else {
		_ = r.Remove(ttydPath)
	}
	return xcReloadNginx(r)
}

func xcPublicServerBlock(serverName string, hostPort uint16) string {
	return fmt.Sprintf(`server {
    listen 66.29.147.100:443 ssl http2;
    server_name %s;

    ssl_certificate     /etc/letsencrypt/live/container.ihuull.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/container.ihuull.com/privkey.pem;
    ssl_protocols TLSv1.2 TLSv1.3;

    add_header X-Content-Type-Options "nosniff" always;
    add_header Referrer-Policy "strict-origin-when-cross-origin" always;

    client_max_body_size 32m;

    error_page 502 503 504 =200 /xcontainers-empty.html;
    location = /xcontainers-empty.html {
        internal;
        alias %s/index.html;
    }

    location / {
        proxy_pass http://127.0.0.1:%d;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_read_timeout 300s;
        proxy_send_timeout 300s;
        proxy_intercept_errors on;
    }
}
`, serverName, defaultXContainerEmptyHTMLDir, hostPort)
}

func xcDeploy(r XcRunner, spec XcSpec, cname, nginxDir, ttydNginx, dataRoot string) error {
	home := filepath.Join(dataRoot, spec.Name)
	if err := r.MkdirAll(home, 0o750); err != nil {
		return err
	}
	if spec.DeployMode == store.XContainerDeployStatic {
		www := filepath.Join(home, "www")
		_ = r.RemoveAll(www)
		if err := r.MkdirAll(www, 0o755); err != nil {
			return err
		}
		tarPath := filepath.Join(home, ".deploy.tar")
		_ = r.Remove(tarPath)
		if err := r.Git("--git-dir="+spec.BarePath, "archive", "--format=tar", "-o", tarPath, spec.DeployRef); err != nil {
			return fmt.Errorf("git archive: %w", err)
		}
		if err := r.HostCmd("tar", "-xf", tarPath, "-C", www); err != nil {
			_ = r.Remove(tarPath)
			return fmt.Errorf("tar extract: %w", err)
		}
		_ = r.Remove(tarPath)
		indexPath := filepath.Join(www, "index.html")
		if _, err := os.Stat(indexPath); err != nil {
			_ = r.WriteFile(indexPath, `<!DOCTYPE html><html lang="pt-BR"><head><meta charset="utf-8"/><title>Deploy</title></head><body><h1>XCONTAINERS</h1><p>Deploy static OK — adicione <code>index.html</code> na raiz do repositório.</p></body></html>
`, 0o644)
		}
		spec.Image = "nginx:alpine"
		spec.MountWWW = true
	}
	return xcUpsert(r, spec, cname, nginxDir, ttydNginx, dataRoot)
}

func xcTtydServerBlock(name string, ttydPort uint16) string {
	return fmt.Sprintf(`# Gerado por xc-apply — console ttyd (só VPN).
# xc-%s.corp → 127.0.0.1:%d
server {
    listen 10.66.66.1:443 ssl http2;
    server_name xc-%s.corp.ihuull.com;

    ssl_certificate     /etc/letsencrypt/live/corp.ihuull.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/corp.ihuull.com/privkey.pem;
    ssl_protocols TLSv1.2 TLSv1.3;

    allow 10.66.66.0/24;
    allow 10.66.80.0/20;
    deny all;

    location / {
        proxy_pass http://127.0.0.1:%d;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_read_timeout 3600s;
        proxy_send_timeout 3600s;
    }
}
`, name, ttydPort, name, ttydPort)
}

func xcShellForImage(image string) string {
	if strings.HasPrefix(image, "nginx:") {
		return "/bin/sh"
	}
	return "/bin/bash"
}

func xcEnsureTtyd(r XcRunner, spec XcSpec) error {
	ttydBin := defaultXContainerTtydBin
	if _, err := r.LookPath(ttydBin); err != nil {
		if p, err2 := r.LookPath("ttyd"); err2 == nil {
			ttydBin = p
		} else {
			return fmt.Errorf("ttyd não encontrado (%s)", defaultXContainerTtydBin)
		}
	}
	unit := filepath.Join(defaultXContainerUnitDir, ttydUnitName(spec.Name))
	shell := xcShellForImage(spec.Image)
	cname := dockerContainerName(spec.Name)
	body := fmt.Sprintf(`[Unit]
Description=XCONTAINERS ttyd console for %s
After=docker.service
Requires=docker.service

[Service]
Type=simple
ExecStart=%s -W -i 127.0.0.1 -p %d docker exec -it %s %s
Restart=on-failure
RestartSec=2

[Install]
WantedBy=multi-user.target
`, spec.Name, ttydBin, spec.TtydPort, cname, shell)
	if err := r.WriteFile(unit, body, 0o644); err != nil {
		return err
	}
	if err := r.HostCmd("systemctl", "daemon-reload"); err != nil {
		return err
	}
	return r.HostCmd("systemctl", "enable", "--now", ttydUnitName(spec.Name))
}

func xcStopTtyd(r XcRunner, name string) error {
	unit := ttydUnitName(name)
	_ = r.HostCmd("systemctl", "disable", "--now", unit)
	_ = r.Remove(filepath.Join(defaultXContainerUnitDir, unit))
	_ = r.HostCmd("systemctl", "daemon-reload")
	return nil
}

func xcReloadNginx(r XcRunner) error {
	if err := r.HostCmd("nginx", "-t"); err != nil {
		return fmt.Errorf("nginx -t: %w", err)
	}
	return r.HostCmd("systemctl", "reload", "nginx")
}

// AllocateXContainerPort escolhe a menor porta livre na faixa HTTP.
func AllocateXContainerPort(used []int) (int, error) {
	return allocatePortInRange(used, store.XContainerPortMin, store.XContainerPortMax)
}

// AllocateXContainerTtydPort escolhe porta livre para ttyd.
func AllocateXContainerTtydPort(used []int) (int, error) {
	return allocatePortInRange(used, store.XContainerTtydPortMin, store.XContainerTtydPortMax)
}

func allocatePortInRange(used []int, min, max int) (int, error) {
	busy := make(map[int]struct{}, len(used))
	for _, p := range used {
		busy[p] = struct{}{}
	}
	for p := min; p <= max; p++ {
		if _, ok := busy[p]; !ok {
			return p, nil
		}
	}
	return 0, fmt.Errorf("sem portas livres (%d–%d)", min, max)
}

// ParseHostPort is a tiny helper for tests/docs.
func ParseHostPort(s string) (int, error) {
	return strconv.Atoi(s)
}
