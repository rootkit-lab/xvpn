package provision

import (
	"encoding/json"
	"fmt"
	"net"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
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

func (spec SvcSpec) mongoURI(auth bool) string {
	host := net.JoinHostPort(spec.Bind, strconv.Itoa(int(spec.Port)))
	if !auth || spec.Password == "" {
		return "mongodb://" + host + "/admin"
	}
	user := "root"
	pass := escapeMongoURI(spec.Password)
	return "mongodb://" + user + ":" + pass + "@" + host + "/admin?authSource=admin"
}

func escapeMongoURI(s string) string {
	r := strings.NewReplacer(
		"%", "%25", ":", "%3A", "/", "%2F", "?", "%3F",
		"#", "%23", "[", "%5B", "]", "%5D", "@", "%40",
	)
	return r.Replace(s)
}

func renderMongo(spec SvcSpec, dir string) (string, svcFile, string, string, error) {
	if spec.Port == 27017 {
		return "", svcFile{}, "", "", fmt.Errorf("mongo gerenciado não usa 27017")
	}
	auth := ""
	if spec.Password != "" {
		auth = "security:\n  authorization: enabled\n"
	}
	body := fmt.Sprintf(`# Gerado por xvpn-user-provision svc-apply. Não edite.
storage:
  dbPath: %s
net:
  bindIp: %s
  port: %d
processManagement:
  fork: false
%s`, filepath.Join(dir, "data"), spec.Bind, spec.Port, auth)
	unit := fmt.Sprintf(`[Unit]
Description=xvpn managed mongo (%s)
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStart={{BIN}} --config %s
Restart=on-failure
RestartSec=3

[Install]
WantedBy=multi-user.target
`, spec.Slug, filepath.Join(dir, "mongod.conf"))
	return "mongod", svcFile{name: "mongod.conf", body: body}, unit, "mongodb", nil
}

func renderMongoNoAuth(spec SvcSpec, dir string) (string, svcFile, string, string, error) {
	noPass := spec
	noPass.Password = ""
	return renderMongo(noPass, dir)
}

func authMarkerPath(slug string) string {
	return filepath.Join(svcDir(slug), ".auth-ok")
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
	dir := svcDir(spec.Slug)
	if err := waitMongoReady(r, spec, false, 20*time.Second); err != nil {
		return err
	}
	eval := fmt.Sprintf(
		`db.getSiblingDB("admin").createUser({user:"root",pwd:%s,roles:[{role:"root",db:"admin"}]})`,
		jsonQuote(spec.Password),
	)
	if _, err := runMongosh(r, spec.mongoURI(false), eval); err != nil {
		// User may already exist from a previous partial bootstrap.
		if !strings.Contains(err.Error(), "already exists") && !strings.Contains(err.Error(), "DuplicateKey") {
			return fmt.Errorf("bootstrap root mongo: %w", err)
		}
	}
	_, confAuth, _, _, err := renderMongo(spec, dir)
	if err != nil {
		return err
	}
	if err := r.WriteFile(filepath.Join(dir, confAuth.name), confAuth.body, 0o640); err != nil {
		return err
	}
	if err := r.Systemctl("restart", unitName(spec.Slug)); err != nil {
		return err
	}
	if err := waitMongoReady(r, spec, true, 20*time.Second); err != nil {
		return err
	}
	return r.WriteFile(marker, "ok\n", 0o640)
}

func waitMongoReady(r SvcRunner, spec SvcSpec, auth bool, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var last error
	for time.Now().Before(deadline) {
		_, err := runMongosh(r, spec.mongoURI(auth), `db.runCommand({ping:1})`)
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

func runMongosh(r SvcRunner, uri, eval string) (string, error) {
	bin, err := r.LookPath("mongosh")
	if err != nil {
		bin, err = r.LookPath("mongo")
		if err != nil {
			return "", fmt.Errorf("mongosh/mongo não encontrado")
		}
	}
	return r.Run(bin, "--quiet", uri, "--eval", eval)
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
	default:
		return fmt.Errorf("op mongo-admin inválida")
	}
}

func mongoEnsureDB(r SvcRunner, spec SvcSpec) error {
	name := strings.TrimSpace(spec.Database)
	if !validMongoIdent(name) {
		return fmt.Errorf("nome de database inválido")
	}
	eval := fmt.Sprintf(`db.getSiblingDB(%s).createCollection("_xvpn")`, jsonQuote(name))
	_, err := runMongosh(r, spec.mongoURI(true), eval)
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
	_, err := runMongosh(r, spec.mongoURI(true), eval)
	return err
}

func mongoDropUser(r SvcRunner, spec SvcSpec) error {
	user := strings.TrimSpace(spec.Username)
	if !validMongoIdent(user) || user == "root" {
		return fmt.Errorf("username Mongo inválido")
	}
	eval := fmt.Sprintf(`db.getSiblingDB("admin").dropUser(%s)`, jsonQuote(user))
	_, err := runMongosh(r, spec.mongoURI(true), eval)
	return err
}
