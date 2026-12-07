package provision

import (
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	postgresDockerImage = "postgres:16-alpine"
	postgresDockerNet   = "xvpn-apps"
	// PostgresDefaultUser is the bootstrap role (POSTGRES_USER).
	PostgresDefaultUser = "xcorp"
	// PostgresDefaultDB is the bootstrap database (POSTGRES_DB).
	PostgresDefaultDB = "xcorp"
)

var postgresIdentRe = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]{0,62}$`)

func validPostgresIdent(s string) bool {
	return postgresIdentRe.MatchString(s)
}

func postgresContainerName(slug string) string {
	return "xvpn-svc-" + slug + "-postgres"
}

func postgresHostname(slug string) string {
	return "svc-" + slug + ".corp.ihuull.com"
}

// PostgresDataDir is the on-host data root for a managed instance:
// /opt/xvpn/data/svc/postgres/<slug>
func PostgresDataDir(slug string) string {
	return filepath.Join(svcDataRoot, "postgres", slug)
}

func postgresNet(spec SvcSpec) string {
	n := strings.TrimSpace(spec.DockerNetwork)
	if n == "" {
		return postgresDockerNet
	}
	return n
}

// NormalizePostgresSpec fills default user/db for apply/stop payloads.
func NormalizePostgresSpec(spec *SvcSpec) {
	if spec == nil {
		return
	}
	if strings.TrimSpace(spec.Username) == "" {
		spec.Username = PostgresDefaultUser
	}
	if strings.TrimSpace(spec.Database) == "" {
		spec.Database = PostgresDefaultDB
	}
}

// PostgresConnectionURI builds a libpq URI (sslmode=disable — intranet only).
func PostgresConnectionURI(user, password, listen string, port uint16, dbname string) string {
	if strings.TrimSpace(user) == "" {
		user = PostgresDefaultUser
	}
	if strings.TrimSpace(dbname) == "" {
		dbname = PostgresDefaultDB
	}
	host := net.JoinHostPort(listen, strconv.Itoa(int(port)))
	u := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(user, password),
		Host:   host,
		Path:   "/" + dbname,
	}
	q := u.Query()
	q.Set("sslmode", "disable")
	u.RawQuery = q.Encode()
	return u.String()
}

// BuildPostgresApplySpec creates a validated apply payload for kind=postgres.
func BuildPostgresApplySpec(slug, bind string, port uint16, password, database, username, dockerNetwork string) (SvcSpec, error) {
	if port == 0 {
		port = 5432
	}
	if username == "" {
		username = PostgresDefaultUser
	}
	if database == "" {
		database = PostgresDefaultDB
	}
	if !validSvcSlug(slug) {
		return SvcSpec{}, fmt.Errorf("slug inválido")
	}
	if !validPostgresIdent(username) {
		return SvcSpec{}, fmt.Errorf("username postgres inválido")
	}
	if !validPostgresIdent(database) {
		return SvcSpec{}, fmt.Errorf("database postgres inválido")
	}
	if password == "" {
		return SvcSpec{}, fmt.Errorf("password obrigatória")
	}
	if err := validateSvcBind(bind); err != nil {
		return SvcSpec{}, err
	}
	if reason, ok := reservedPorts[port]; ok {
		return SvcSpec{}, fmt.Errorf("porta %d reservada (%s)", port, reason)
	}
	return SvcSpec{
		Action:        "apply",
		Slug:          strings.ToLower(strings.TrimSpace(slug)),
		Kind:          "postgres",
		Bind:          bind,
		Port:          port,
		Password:      password,
		Username:      username,
		Database:      database,
		DockerNetwork: strings.TrimSpace(dockerNetwork),
	}, nil
}

func ensurePostgresDockerNet(r SvcRunner, netName string) error {
	if _, err := r.LookPath("docker"); err != nil {
		return fmt.Errorf("docker não encontrado (postgres gerenciado usa %s)", postgresDockerImage)
	}
	out, err := r.Run("docker", "network", "inspect", netName)
	if err == nil && strings.TrimSpace(out) != "" {
		return nil
	}
	_, err = r.Run("docker", "network", "create", netName)
	if err != nil && !strings.Contains(err.Error(), "already exists") {
		return fmt.Errorf("rede %s: %w", netName, err)
	}
	return nil
}

// applyPostgresDocker sobe postgres:16-alpine (bind só wg0/loopback).
func applyPostgresDocker(r SvcRunner, spec SvcSpec) error {
	NormalizePostgresSpec(&spec)
	if !validPostgresIdent(spec.Username) {
		return fmt.Errorf("username postgres inválido")
	}
	if !validPostgresIdent(spec.Database) {
		return fmt.Errorf("database postgres inválido")
	}
	if spec.Password == "" {
		return fmt.Errorf("password obrigatória para postgres")
	}
	netName := postgresNet(spec)
	if err := ensurePostgresDockerNet(r, netName); err != nil {
		return err
	}
	dir := PostgresDataDir(spec.Slug)
	if err := r.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("criando dir do serviço: %w", err)
	}
	return startPostgresContainer(r, spec)
}

func startPostgresContainer(r SvcRunner, spec SvcSpec) error {
	cname := postgresContainerName(spec.Slug)
	_, _ = r.Run("docker", "rm", "-f", cname)
	if _, err := r.Run("docker", "pull", postgresDockerImage); err != nil {
		return fmt.Errorf("pull %s: %w", postgresDockerImage, err)
	}
	data := PostgresDataDir(spec.Slug)
	args := []string{
		"run", "-d",
		"--name", cname,
		"--network", postgresNet(spec),
		"--network-alias", postgresHostname(spec.Slug),
		"--restart", "unless-stopped",
		"-e", "POSTGRES_USER=" + spec.Username,
		"-e", "POSTGRES_PASSWORD=" + spec.Password,
		"-e", "POSTGRES_DB=" + spec.Database,
		"-v", data + ":/var/lib/postgresql/data",
		"-p", fmt.Sprintf("%s:%d:5432", spec.Bind, spec.Port),
		postgresDockerImage,
	}
	if _, err := r.Run("docker", args...); err != nil {
		return fmt.Errorf("docker run postgres: %w", err)
	}
	return waitPostgresContainer(r, cname, 30*time.Second)
}

func waitPostgresContainer(r SvcRunner, cname string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var last error
	for time.Now().Before(deadline) {
		out, err := r.Run("docker", "inspect", "-f", "{{.State.Running}}", cname)
		if err == nil && strings.TrimSpace(out) == "true" {
			return nil
		}
		last = err
		time.Sleep(500 * time.Millisecond)
	}
	if last == nil {
		last = fmt.Errorf("timeout")
	}
	return fmt.Errorf("container %s não ficou running: %w", cname, last)
}

func stopPostgresDocker(r SvcRunner, spec SvcSpec) error {
	if _, err := r.LookPath("docker"); err != nil {
		return nil
	}
	cname := postgresContainerName(spec.Slug)
	_, _ = r.Run("docker", "rm", "-f", cname)
	return nil
}
