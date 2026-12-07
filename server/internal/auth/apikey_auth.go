package auth

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/rootkit-lab/xvpn/server/internal/store"
	"gorm.io/gorm"
)

// ForgeAPIPath reports whether path is allowed for forge-scoped ApiKeys
// (xg CLI surface). Machine tokens must not reach /me/devices, social, etc.
func ForgeAPIPath(path string) bool {
	path = strings.TrimPrefix(path, "/")
	if strings.HasPrefix(path, "api/") {
		path = strings.TrimPrefix(path, "api/")
	}
	switch {
	case path == "auth/me", path == "status":
		return true
	case path == "projects", strings.HasPrefix(path, "projects/"):
		return true
	case path == "orgs", strings.HasPrefix(path, "orgs/"):
		return true
	case path == "xgit", strings.HasPrefix(path, "xgit/"):
		return true
	case path == "search", strings.HasPrefix(path, "search/"):
		return true
	// GitHub-compat (release-please / Octokit) — #187
	case path == "graphql", path == "v3", strings.HasPrefix(path, "v3/"):
		return true
	case path == "user", path == "repos", strings.HasPrefix(path, "repos/"):
		return true
	default:
		return false
	}
}

// Context keys for machine auth (/api/v1).
const (
	ContextAuthKindKey         = "xvpn_auth_kind"
	ContextServiceAccountIDKey = "xvpn_sa_id"
	ContextServiceAccountPID   = "xvpn_sa_public_id"
	ContextAPIKeyScopesKey     = "xvpn_api_scopes"
	ContextAPIKeyIDKey         = "xvpn_api_key_id"
	ContextAPIKeyPID           = "xvpn_api_key_public_id"

	AuthKindJWE    = "jwe"
	AuthKindAPIKey = "apikey"
)

// MachineCredentialFromRequest returns an API key secret from
// Authorization: Bearer xvpn_… or X-Api-Key.
func MachineCredentialFromRequest(c *gin.Context) string {
	if h := strings.TrimSpace(c.GetHeader("X-Api-Key")); h != "" {
		return h
	}
	tok := TokenFromRequest(c)
	if strings.HasPrefix(tok, store.APIKeySecretPrefix) {
		return tok
	}
	return ""
}

// RequireJWEOrAPIKey accepts human JWE (same as RequireAuth) or a platform
// API key. Sets AuthKind and SA context when machine auth succeeds.
func RequireJWEOrAPIKey(tm *TokenManager, db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		if secret := MachineCredentialFromRequest(c); secret != "" {
			key, sa, err := store.LookupAPIKeyBySecret(db, secret)
			if err != nil {
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "api key inválida ou revogada"})
				return
			}
			c.Set(ContextAuthKindKey, AuthKindAPIKey)
			c.Set(ContextServiceAccountIDKey, sa.ID)
			c.Set(ContextServiceAccountPID, sa.PublicID)
			c.Set(ContextAPIKeyIDKey, key.ID)
			c.Set(ContextAPIKeyPID, key.PublicID)
			c.Set(ContextAPIKeyScopesKey, key.Scopes)
			// Synthetic identity for handlers that expect user fields.
			c.Set(ContextUserIDKey, uint(0))
			c.Set(ContextUsernameKey, sa.PublicID)
			c.Set(ContextRoleKey, store.RoleMember)
			c.Next()
			return
		}

		token := TokenFromRequest(c)
		if token == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "credenciais ausentes"})
			return
		}
		claims, err := tm.Parse(token)
		if err != nil {
			if ck := cookieToken(c); ck != "" && ck != token {
				claims, err = tm.Parse(ck)
			}
		}
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "sessão inválida ou expirada"})
			return
		}
		c.Set(ContextAuthKindKey, AuthKindJWE)
		c.Set(ContextUserIDKey, claims.UserID)
		c.Set(ContextUsernameKey, claims.Username)
		c.Set(ContextRoleKey, claims.Role)
		if len(claims.Audience) > 0 {
			c.Set(ContextAudienceKey, string(claims.Audience[0]))
		}
		if claims.Repo != "" {
			c.Set(ContextRepoKey, claims.Repo)
		}
		c.Next()
	}
}

// AuthKindFromContext returns jwe|apikey (empty if unset).
func AuthKindFromContext(c *gin.Context) string {
	v, _ := c.Get(ContextAuthKindKey)
	s, _ := v.(string)
	return s
}

// RequireJWEOnly rejects API-key callers (admin mutations for SA CRUD).
func RequireJWEOnly() gin.HandlerFunc {
	return func(c *gin.Context) {
		if AuthKindFromContext(c) == AuthKindAPIKey {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "esta operação exige sessão humana (JWE)"})
			return
		}
		c.Next()
	}
}

// RequireAPIKeyScope blocks API-key callers missing scope. JWE callers pass.
func RequireAPIKeyScope(scope string) gin.HandlerFunc {
	return RequireAPIKeyAnyScope(scope)
}

// RequireAPIKeyAnyScope allows API-key callers with any of the listed scopes
// (or "*"). JWE callers pass.
func RequireAPIKeyAnyScope(scopes ...string) gin.HandlerFunc {
	allowed := make(map[string]struct{}, len(scopes))
	for _, s := range scopes {
		allowed[s] = struct{}{}
	}
	return func(c *gin.Context) {
		if AuthKindFromContext(c) != AuthKindAPIKey {
			c.Next()
			return
		}
		v, _ := c.Get(ContextAPIKeyScopesKey)
		got, _ := v.([]string)
		for _, s := range got {
			if s == "*" {
				c.Next()
				return
			}
			if _, ok := allowed[s]; ok {
				c.Next()
				return
			}
		}
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "api key sem escopo necessário"})
	}
}

// RequireForgeAuth accepts human JWE (same as RequireAuth) or a forge-capable
// ApiKey: scope forge|*, ServiceAccount.UserID set, path on the forge allowlist.
// Used by the main /api authed group so xg can run with XGIT_TOKEN=xvpn_… (#186).
func RequireForgeAuth(tm *TokenManager, db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		if secret := MachineCredentialFromRequest(c); secret != "" {
			key, sa, err := store.LookupAPIKeyBySecret(db, secret)
			if err != nil {
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "api key inválida ou revogada"})
				return
			}
			if !store.APIKeyHasAnyScope(key.Scopes, store.ScopeForge) {
				c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "api key sem escopo forge"})
				return
			}
			if sa.UserID == nil || *sa.UserID == 0 {
				c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "service account sem utilizador forge (forge_username)"})
				return
			}
			if !ForgeAPIPath(c.Request.URL.Path) {
				c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "api key só vale no forge"})
				return
			}
			var user store.User
			if err := db.First(&user, *sa.UserID).Error; err != nil {
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "utilizador forge da service account indisponível"})
				return
			}
			c.Set(ContextAuthKindKey, AuthKindAPIKey)
			c.Set(ContextServiceAccountIDKey, sa.ID)
			c.Set(ContextServiceAccountPID, sa.PublicID)
			c.Set(ContextAPIKeyIDKey, key.ID)
			c.Set(ContextAPIKeyPID, key.PublicID)
			c.Set(ContextAPIKeyScopesKey, key.Scopes)
			c.Set(ContextUserIDKey, user.ID)
			c.Set(ContextUsernameKey, user.Username)
			c.Set(ContextRoleKey, user.Role)
			c.Next()
			return
		}

		token := TokenFromRequest(c)
		if token == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "credenciais ausentes"})
			return
		}
		claims, err := tm.Parse(token)
		if err != nil {
			if ck := cookieToken(c); ck != "" && ck != token {
				claims, err = tm.Parse(ck)
			}
		}
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "sessão inválida ou expirada"})
			return
		}
		c.Set(ContextAuthKindKey, AuthKindJWE)
		c.Set(ContextUserIDKey, claims.UserID)
		c.Set(ContextUsernameKey, claims.Username)
		c.Set(ContextRoleKey, claims.Role)
		if len(claims.Audience) > 0 {
			c.Set(ContextAudienceKey, string(claims.Audience[0]))
		}
		if claims.Repo != "" {
			c.Set(ContextRepoKey, claims.Repo)
		}
		c.Next()
	}
}
