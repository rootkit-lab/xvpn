package provision

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	mongoDockerImage = "mongo:7"
	mongoDockerNet   = "xvpn-apps"
)

// MongoRoleSpec is a native MongoDB role grant (Atlas-like).
type MongoRoleSpec struct {
	Role string `json:"role"`
	DB   string `json:"db"`
}

var mongoIdentRe = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

func validMongoIdent(s string) bool {
	return mongoIdentRe.MatchString(s) && !strings.HasPrefix(strings.ToLower(s), "system.")
}

func mongoContainerName(slug string) string {
	return "xvpn-svc-" + slug + "-mongo"
}

func mongoHostname(slug string) string {
	return "svc-" + slug + ".corp.ihuull.com"
}

func (spec SvcSpec) mongoURIHost(auth bool) string {
	host := net.JoinHostPort(spec.Bind, strconv.Itoa(int(spec.Port)))
	if !auth || spec.Password == "" {
		return "mongodb://" + host + "/admin"
	}
	return "mongodb://root:" + escapeMongoURI(spec.Password) + "@" + host + "/admin?authSource=admin"
}

func (spec SvcSpec) mongoURIInContainer(auth bool) string {
	if !auth || spec.Password == "" {
		return "mongodb://127.0.0.1:27017/admin"
	}
	return "mongodb://root:" + escapeMongoURI(spec.Password) + "@127.0.0.1:27017/admin?authSource=admin"
}

func escapeMongoURI(s string) string {
	r := strings.NewReplacer(
		"%", "%25", ":", "%3A", "/", "%2F", "?", "%3F",
		"#", "%23", "[", "%5B", "]", "%5D", "@", "%40",
	)
	return r.Replace(s)
}

func authMarkerPath(slug string) string {
	return filepath.Join(svcDir(slug), ".auth-ok")
}

func mongoVolumeInitialized(r SvcRunner, slug string) (bool, error) {
	data := filepath.Join(svcDir(slug), "data")
	for _, name := range []string{"WiredTiger", "storage.bson", "journal"} {
		ok, err := r.FileExists(filepath.Join(data, name))
		if err != nil {
			return false, err
		}
		if ok {
			return true, nil
		}
	}
	return false, nil
}

func mongoNet(spec SvcSpec) string {
	n := strings.TrimSpace(spec.DockerNetwork)
	if n == "" {
		return mongoDockerNet
	}
	return n
}

func ensureMongoDockerNet(r SvcRunner, netName string) error {
	if _, err := r.LookPath("docker"); err != nil {
		return fmt.Errorf("docker não encontrado (mongo gerenciado usa %s)", mongoDockerImage)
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

// applyMongoDocker sobe mongo:7 (Ubuntu 24.04 não tem apt `mongodb`).
func applyMongoDocker(r SvcRunner, spec SvcSpec) error {
	if spec.Port == 27017 {
		return fmt.Errorf("mongo gerenciado não usa 27017")
	}
	netName := mongoNet(spec)
	if err := ensureMongoDockerNet(r, netName); err != nil {
		return err
	}
	dir := svcDir(spec.Slug)
	if err := r.MkdirAll(filepath.Join(dir, "data"), 0o750); err != nil {
		return fmt.Errorf("criando dir do serviço: %w", err)
	}
	needBootstrap := spec.Password != ""
	markerOK := false
	if needBootstrap {
		ok, err := r.FileExists(authMarkerPath(spec.Slug))
		if err != nil {
			return err
		}
		markerOK = ok
	}
	withAuth := needBootstrap && markerOK
	if err := startMongoContainer(r, spec, withAuth); err != nil {
		return err
	}
	if needBootstrap && !markerOK {
		return bootstrapMongoRoot(r, spec)
	}
	return nil
}

func startMongoContainer(r SvcRunner, spec SvcSpec, withAuth bool) error {
	cname := mongoContainerName(spec.Slug)
	_, _ = r.Run("docker", "rm", "-f", cname)
	if _, err := r.Run("docker", "pull", mongoDockerImage); err != nil {
		return fmt.Errorf("pull %s: %w", mongoDockerImage, err)
	}
	data := filepath.Join(svcDir(spec.Slug), "data")
	args := []string{
		"run", "-d",
		"--name", cname,
		"--network", mongoNet(spec),
		"--network-alias", mongoHostname(spec.Slug),
		"--restart", "unless-stopped",
		"-v", data + ":/data/db",
		"-p", fmt.Sprintf("%s:%d:27017", spec.Bind, spec.Port),
		mongoDockerImage,
	}
	if withAuth {
		args = append(args, "--auth")
	}
	if _, err := r.Run("docker", args...); err != nil {
		return fmt.Errorf("docker run mongo: %w", err)
	}
	return waitMongoContainer(r, cname, 30*time.Second)
}

func waitMongoContainer(r SvcRunner, cname string, timeout time.Duration) error {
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

func stopMongoDocker(r SvcRunner, spec SvcSpec) error {
	if _, err := r.LookPath("docker"); err != nil {
		return nil
	}
	cname := mongoContainerName(spec.Slug)
	_, _ = r.Run("docker", "rm", "-f", cname)
	return nil
}

func bootstrapMongoRoot(r SvcRunner, spec SvcSpec) error {
	if spec.Password == "" {
		return nil
	}
	marker := authMarkerPath(spec.Slug)
	ok, err := r.FileExists(marker)
	if err != nil {
		return err
	}
	if ok {
		return nil
	}
	if err := waitMongoReady(r, spec, false, 30*time.Second); err != nil {
		return err
	}
	// Volume reutilizado (reaplicar após falha parcial): root já existe.
	if init, err := mongoVolumeInitialized(r, spec.Slug); err != nil {
		return err
	} else if init {
		if err := waitMongoReady(r, spec, true, 10*time.Second); err == nil {
			return r.WriteFile(marker, "ok\n", 0o640)
		}
	}
	eval := fmt.Sprintf(
		`db.getSiblingDB("admin").createUser({user:"root",pwd:%s,roles:[{role:"root",db:"admin"}]})`,
		jsonQuote(spec.Password),
	)
	if _, err := runMongosh(r, spec, false, eval); err != nil {
		if !strings.Contains(err.Error(), "already exists") && !strings.Contains(err.Error(), "DuplicateKey") {
			return fmt.Errorf("bootstrap root mongo: %w", err)
		}
	}
	if err := startMongoContainer(r, spec, true); err != nil {
		return err
	}
	if err := waitMongoReady(r, spec, true, 30*time.Second); err != nil {
		return err
	}
	return r.WriteFile(marker, "ok\n", 0o640)
}

func waitMongoReady(r SvcRunner, spec SvcSpec, auth bool, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var last error
	for time.Now().Before(deadline) {
		_, err := runMongosh(r, spec, auth, `db.runCommand({ping:1})`)
		if err == nil {
			return nil
		}
		last = err
		time.Sleep(500 * time.Millisecond)
	}
	if last == nil {
		last = fmt.Errorf("timeout")
	}
	return fmt.Errorf("mongo não respondeu: %w", last)
}

func runMongosh(r SvcRunner, spec SvcSpec, auth bool, eval string) (string, error) {
	cname := mongoContainerName(spec.Slug)
	uri := spec.mongoURIInContainer(auth)
	if _, err := r.LookPath("docker"); err == nil {
		out, err := r.Run("docker", "exec", cname, "mongosh", "--quiet", uri, "--eval", eval)
		if err == nil {
			return out, nil
		}
		// Container may still be starting — fall through to host URI.
	}
	bin, err := r.LookPath("mongosh")
	if err != nil {
		bin, err = r.LookPath("mongo")
		if err != nil {
			return "", fmt.Errorf("mongosh/mongo não encontrado (nem via docker exec)")
		}
	}
	return r.Run(bin, "--quiet", spec.mongoURIHost(auth), "--eval", eval)
}

func jsonQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func applyMongoAdmin(r SvcRunner, spec SvcSpec) error {
	if spec.Kind != "mongo" {
		return fmt.Errorf("mongo-admin só para kind=mongo")
	}
	if spec.Port == 27017 {
		return fmt.Errorf("mongo gerenciado não usa 27017")
	}
	op := strings.ToLower(strings.TrimSpace(spec.Op))
	switch op {
	case "ensure-db":
		return mongoEnsureDB(r, spec)
	case "create-user":
		return mongoCreateUser(r, spec)
	case "drop-user":
		return mongoDropUser(r, spec)
	case "metrics":
		return mongoCollectMetrics(r, spec)
	default:
		return fmt.Errorf("op mongo-admin inválida")
	}
}

// mongoCollectMetrics prints one JSON line to stdout (captured by ApplySvcOut).
func mongoCollectMetrics(r SvcRunner, spec SvcSpec) error {
	eval := `(function(){
  var s = db.serverStatus();
  var data = 0, index = 0;
  var dbs = db.adminCommand({listDatabases:1});
  if (dbs && dbs.databases) {
    dbs.databases.forEach(function(d){
      try {
        var st = db.getSiblingDB(d.name).stats();
        data += (st.dataSize||0);
        index += (st.indexSize||0);
      } catch (e) {}
    });
  }
  return JSON.stringify({
    connections: {
      current: (s.connections&&s.connections.current)||0,
      available: (s.connections&&s.connections.available)||0
    },
    mem_mb: {
      resident: (s.mem&&s.mem.resident)||0,
      virtual: (s.mem&&s.mem.virtual)||0
    },
    storage_engine: (s.storageEngine&&s.storageEngine.name)||"",
    data_size: data,
    index_size: index
  });
})()`
	out, err := runMongosh(r, spec, true, eval)
	if err != nil {
		return err
	}
	line := strings.TrimSpace(out)
	// mongosh may print warnings before the JSON — keep the last {...} line.
	if i := strings.LastIndex(line, "{"); i >= 0 {
		line = line[i:]
	}
	if _, err := fmt.Fprintln(os.Stdout, line); err != nil {
		return err
	}
	return nil
}

func mongoEnsureDB(r SvcRunner, spec SvcSpec) error {
	name := strings.TrimSpace(spec.Database)
	if !validMongoIdent(name) {
		return fmt.Errorf("nome de database inválido")
	}
	eval := fmt.Sprintf(`db.getSiblingDB(%s).createCollection("_xvpn")`, jsonQuote(name))
	_, err := runMongosh(r, spec, true, eval)
	return err
}

func mongoCreateUser(r SvcRunner, spec SvcSpec) error {
	user := strings.TrimSpace(spec.Username)
	pass := spec.UserPassword
	if !validMongoIdent(user) || user == "root" {
		return fmt.Errorf("username Mongo inválido")
	}
	if len(pass) < 8 {
		return fmt.Errorf("senha Mongo demasiado curta")
	}
	if len(spec.Roles) == 0 {
		return fmt.Errorf("roles obrigatórios")
	}
	var roles []string
	for _, g := range spec.Roles {
		role := strings.TrimSpace(g.Role)
		db := strings.TrimSpace(g.DB)
		if !validMongoIdent(db) {
			return fmt.Errorf("db inválido em role")
		}
		switch role {
		case "read", "readWrite", "dbAdmin":
		default:
			return fmt.Errorf("role Mongo inválido: %s", role)
		}
		roles = append(roles, fmt.Sprintf(`{role:%s,db:%s}`, jsonQuote(role), jsonQuote(db)))
	}
	eval := fmt.Sprintf(
		`db.getSiblingDB("admin").createUser({user:%s,pwd:%s,roles:[%s]})`,
		jsonQuote(user), jsonQuote(pass), strings.Join(roles, ","),
	)
	_, err := runMongosh(r, spec, true, eval)
	return err
}

func mongoDropUser(r SvcRunner, spec SvcSpec) error {
	user := strings.TrimSpace(spec.Username)
	if !validMongoIdent(user) || user == "root" {
		return fmt.Errorf("username Mongo inválido")
	}
	eval := fmt.Sprintf(`db.getSiblingDB("admin").dropUser(%s)`, jsonQuote(user))
	_, err := runMongosh(r, spec, true, eval)
	return err
}
