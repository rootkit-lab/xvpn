package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/rootkit-lab/xvpn/server/internal/auth"
	"github.com/rootkit-lab/xvpn/server/internal/forge"
	"github.com/rootkit-lab/xvpn/server/internal/provision"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

const codespaceIdle = 30 * time.Minute

var codespaceHostRe = regexp.MustCompile(`^cs-([a-f0-9]{12})\.corp\.(ihuull\.com|localhost)$`)

func codespaceRuntimeHost(host string) string {
	h, _, err := net.SplitHostPort(host)
	if err != nil {
		h = host
	}
	m := codespaceHostRe.FindStringSubmatch(strings.ToLower(h))
	if len(m) < 2 {
		return ""
	}
	return m[1]
}

func codespaceRuntimeURL(id string) string {
	return "https://cs-" + id + ".corp.ihuull.com"
}

func codespaceLoginURL(returnTo string) string {
	u, err := url.Parse("https://xauth.ihuull.com/login")
	if err != nil {
		return "https://xauth.ihuull.com/login"
	}
	if safe := auth.SafeReturnURL(returnTo); safe != "" {
		q := u.Query()
		q.Set("return", safe)
		u.RawQuery = q.Encode()
	}
	return u.String()
}

func hashCodespaceToken(tok string) string {
	sum := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(sum[:])
}

func newCodespaceToken() (string, error) {
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}

func (a *App) maybeCodespaceProxy() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := codespaceRuntimeHost(c.Request.Host)
		if id == "" {
			c.Next()
			return
		}
		if isCodespaceGinPath(c.Request.URL.Path) {
			c.Next()
			return
		}
		a.serveCodespaceRuntime(c, id)
		c.Abort()
	}
}

func (a *App) serveCodespaceRuntime(c *gin.Context, id string) {
	token := auth.TokenFromRequest(c)
	if token == "" {
		c.Redirect(http.StatusFound, codespaceLoginURL(codespaceRuntimeURL(id)+c.Request.URL.RequestURI()))
		return
	}
	claims, err := a.Tokens.Parse(token)
	if err != nil {
		c.Redirect(http.StatusFound, codespaceLoginURL(codespaceRuntimeURL(id)))
		return
	}
	if auth.IsPackagesScoped(claims) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "token só vale no registry de packages"})
		return
	}
	var user store.User
	if err := a.Store.DB.First(&user, claims.UserID).Error; err != nil {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	var cs store.CodeSpace
	if err := a.Store.DB.Where("public_id = ?", id).First(&cs).Error; err != nil {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	if cs.UserID != user.ID && !store.HasProduct(user.Role, user.Products, store.ProductForge) {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	if cs.Kind != store.CodespaceKindRemote || cs.Status != store.CodespaceRunning || cs.HostPort < provision.CodespacePortMin {
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "codespace parado"})
		return
	}
	now := time.Now()
	_ = a.Store.DB.Model(&cs).Update("last_active_at", now).Error
	target, err := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", cs.HostPort))
	if err != nil {
		c.AbortWithStatus(http.StatusBadGateway)
		return
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	base := proxy.Director
	connTok := a.codespaceConnectionToken(id)
	proxy.Director = func(req *http.Request) {
		base(req)
		prepareCodespaceUpstream(req, connTok)
	}
	proxy.ModifyResponse = filterCodespaceSetCookie
	proxy.ServeHTTP(c.Writer, c.Request)
}

const vscodeTokenCookie = "vscode-tkn"

// prepareCodespaceUpstream tira a sessão ihuull do IDE e autentica o
// openvscode via cookie vscode-tkn. Injetar ?tkn= em todo request faz o
// servidor 302 para / (para esconder o token) e o proxy recolocava o
// parâmetro — ERR_TOO_MANY_REDIRECTS.
func prepareCodespaceUpstream(req *http.Request, connTok string) {
	req.Header.Del("Authorization")
	keep := make([]string, 0, 4)
	hasVSCodeTkn := false
	for _, ck := range req.Cookies() {
		if ck.Name == auth.SessionCookieName {
			continue
		}
		if ck.Name == vscodeTokenCookie {
			hasVSCodeTkn = true
			if connTok != "" {
				ck.Value = connTok
			}
		}
		keep = append(keep, ck.Name+"="+ck.Value)
	}
	if connTok != "" && !hasVSCodeTkn {
		keep = append(keep, vscodeTokenCookie+"="+connTok)
	}
	if len(keep) == 0 {
		req.Header.Del("Cookie")
	} else {
		req.Header.Set("Cookie", strings.Join(keep, "; "))
	}
	if connTok != "" {
		req.Header.Set("X-Connection-Token", connTok)
	}
	q := req.URL.Query()
	if q.Get("tkn") != "" {
		q.Del("tkn")
		req.URL.RawQuery = q.Encode()
	}
}

func filterCodespaceSetCookie(resp *http.Response) error {
	if resp == nil {
		return nil
	}
	cookies := resp.Cookies()
	resp.Header.Del("Set-Cookie")
	for _, ck := range cookies {
		if ck.Name == auth.SessionCookieName || !strings.HasPrefix(ck.Name, "vscode") {
			continue
		}
		resp.Header.Add("Set-Cookie", ck.String())
	}
	return nil
}

func (a *App) codespaceConnectionToken(id string) string {
	if a == nil || a.Tokens == nil {
		return ""
	}
	sum := a.Tokens.HMACHex("cs-conn:" + id)
	if len(sum) < 32 {
		return ""
	}
	return sum[:32]
}

func (a *App) allocateCodespacePort() (int, error) {
	var used []int
	_ = a.Store.DB.Model(&store.CodeSpace{}).Where("status = ? AND host_port > 0", store.CodespaceRunning).Pluck("host_port", &used)
	taken := map[int]struct{}{}
	for _, p := range used {
		taken[p] = struct{}{}
	}
	for p := provision.CodespacePortMin; p <= provision.CodespacePortMax; p++ {
		if _, ok := taken[p]; ok {
			continue
		}
		if !codespacePortBindable(p) {
			continue
		}
		return p, nil
	}
	return 0, fmt.Errorf("sem porta livre")
}

// codespacePortBindable probes 127.0.0.1:p so orphan Docker/proxy holding the
// port (DB desync — #105) is skipped even when code_spaces has no running row.
func codespacePortBindable(port int) bool {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return false
	}
	_ = ln.Close()
	return true
}

func (a *App) runningCodespaceCount() int64 {
	var n int64
	_ = a.Store.DB.Model(&store.CodeSpace{}).Where("status = ?", store.CodespaceRunning).Count(&n)
	return n
}

// gcOrphanCodespaces asks cs-apply to remove Docker containers labeled
// xvpn.codespace whose public id is not in code_spaces. Best-effort.
func (a *App) gcOrphanCodespaces(ctx context.Context) {
	if a == nil || a.UserProvisioner == nil || a.Store == nil {
		return
	}
	var ids []string
	_ = a.Store.DB.Model(&store.CodeSpace{}).Pluck("public_id", &ids)
	raw, err := json.Marshal(provision.CsSpec{Action: "gc", KeepIDs: ids})
	if err != nil {
		return
	}
	if err := a.UserProvisioner.ApplyCodespace(ctx, string(raw)); err != nil {
		slog.Warn("codespace gc falhou", "err", err)
	}
}

func (a *App) maybeIdleStop(cs *store.CodeSpace) {
	if cs.Kind != store.CodespaceKindRemote || cs.Status != store.CodespaceRunning {
		return
	}
	if cs.LastActiveAt == nil || time.Since(*cs.LastActiveAt) < codespaceIdle {
		return
	}
	_ = a.applyCodespace(context.Background(), cs, "stop", 0, "", "", nil)
	cs.Status = store.CodespaceStopped
	cs.HostPort = 0
	cs.GitTokenHash = ""
	_ = a.Store.DB.Model(cs).Updates(map[string]any{"status": cs.Status, "host_port": 0, "git_token_hash": ""}).Error
}

func (a *App) remoteWorkspace(cs store.CodeSpace) string {
	return filepath.Join(a.codespacesDir(), filepath.FromSlash(cs.RelPath), "workspace")
}

func (a *App) applyCodespace(ctx context.Context, cs *store.CodeSpace, action string, port int, token, cloneURL string, bootstrap *provision.CsAgentBootstrap) error {
	if a.UserProvisioner == nil {
		return errCodespaceProvision
	}
	bare := ""
	branch := ""
	if action == "create" || (action == "start" && token != "") {
		var proj store.Project
		if err := a.Store.DB.First(&proj, cs.ProjectID).Error; err != nil {
			return err
		}
		if action == "create" {
			p, err := forge.RepoPath(a.gitDir(), a.projectRepo(proj))
			if err != nil {
				return err
			}
			bare = p
			branch = cs.Branch
		}
		if cloneURL == "" {
			cloneURL = a.projectCloneURL(proj)
		}
	}
	spec := provision.CsSpec{
		Action:          action,
		ID:              cs.PublicID,
		Workspace:       a.remoteWorkspace(*cs),
		BarePath:        bare,
		Branch:          branch,
		Image:           cs.Image,
		Port:            uint16(port),
		CloneURL:        cloneURL,
		GitUser:         "codespace-" + cs.PublicID,
		GitToken:        token,
		ConnectionToken: a.codespaceConnectionToken(cs.PublicID),
	}
	var owner store.User
	if err := a.Store.DB.First(&owner, cs.UserID).Error; err == nil {
		if name, email, ok := provision.CodespaceGitIdentity(owner.Username); ok {
			spec.GitAuthor = name
			spec.GitEmail = email
		}
	}
	if spec.Image == "" {
		spec.Image = provision.DefaultCodespaceImage
	}
	if action == "create" {
		spec.Env = a.codespaceRuntimeEnvs(cs.ProjectID)
		spec.AgentBootstrap = bootstrap
	}
	spec.DemoName = cs.DemoName
	raw, err := json.Marshal(spec)
	if err != nil {
		return err
	}
	if err := a.UserProvisioner.ApplyCodespace(ctx, string(raw)); err != nil {
		slog.Error("codespace apply falhou", "action", action, "id", cs.PublicID, "err", err)
		return err
	}
	return nil
}

var errCodespaceProvision = fmt.Errorf("provisionador de codespace indisponível")

// codespacePublicError maps cs-apply failures to a short UI message without
// leaking tokens, absolute paths, or full docker stderr.
func codespacePublicError(err error) string {
	if err == nil {
		return "não foi possível iniciar o codespace"
	}
	if errors.Is(err, errCodespaceProvision) {
		return "provisionador de codespace indisponível"
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "unable to find image") ||
		strings.Contains(msg, "pull access denied") ||
		strings.Contains(msg, "ihuull/codespace"):
		return "imagem ihuull/codespace em falta no host — ./server/deploy/codespace/build-push.sh (docs/runbooks/codespaces.md)"
	case strings.Contains(msg, "nginx") || strings.Contains(msg, "unknown directive"):
		return "falha ao aplicar nginx demo do codespace"
	case strings.Contains(msg, "clone_url"):
		return "clone_url do codespace inválida"
	case strings.Contains(msg, "bare"):
		return "repositório bare inacessível"
	case strings.Contains(msg, "porta fora") || strings.Contains(msg, "sem porta"):
		return "sem porta livre para codespace"
	case strings.Contains(msg, "docker não encontrado"):
		return "docker indisponível no host"
	default:
		return "não foi possível iniciar o codespace"
	}
}
