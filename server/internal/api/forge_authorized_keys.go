package api

import (
	"context"
	"fmt"
	"strings"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

const maxForgeSSHKeysPerUser = 32

// renderForgeAuthorizedKeys monta o authorized_keys global do usuário Unix
// `git`. Cada linha força command= para o shell do forge com o username do
// painel — o sshd não concede shell interativo. Deploy keys usam
// identity `deploy-<id>` (ACL só naquele bare).
func (a *App) renderForgeAuthorizedKeys() (string, error) {
	var keys []store.ForgeSSHKey
	if err := a.Store.DB.Order("id").Find(&keys).Error; err != nil {
		return "", err
	}
	var deployKeys []store.ProjectDeployKey
	if err := a.Store.DB.Order("id").Find(&deployKeys).Error; err != nil {
		return "", err
	}
	if len(keys) == 0 && len(deployKeys) == 0 {
		return "", nil
	}

	userIDs := make(map[uint]struct{})
	for _, k := range keys {
		userIDs[k.UserID] = struct{}{}
	}
	ids := make([]uint, 0, len(userIDs))
	for id := range userIDs {
		ids = append(ids, id)
	}
	byID := map[uint]store.User{}
	if len(ids) > 0 {
		var users []store.User
		if err := a.Store.DB.Where("id IN ?", ids).Find(&users).Error; err != nil {
			return "", err
		}
		for _, u := range users {
			byID[u.ID] = u
		}
	}

	shell := "/opt/xvpn/bin/xvpn-git-shell"
	if a.Config != nil && strings.TrimSpace(a.Config.GitShellPath) != "" {
		shell = strings.TrimSpace(a.Config.GitShellPath)
	}

	lines := make([]string, 0, len(keys)+len(deployKeys))
	seen := make(map[string]bool, len(keys)+len(deployKeys))
	for _, k := range keys {
		u, ok := byID[k.UserID]
		if !ok || u.Username == "" {
			continue
		}
		line := authorizedKeyLine(shell, u.Username, k.PublicKey, seen)
		if line != "" {
			lines = append(lines, line)
		}
	}
	for _, k := range deployKeys {
		ident := fmt.Sprintf("deploy-%d", k.ID)
		line := authorizedKeyLine(shell, ident, k.PublicKey, seen)
		if line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n"), nil
}

func authorizedKeyLine(shell, identity, publicKey string, seen map[string]bool) string {
	line := strings.TrimSpace(publicKey)
	if line == "" || identity == "" {
		return ""
	}
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return ""
	}
	id := fields[0] + " " + fields[1]
	if seen[id] {
		return ""
	}
	seen[id] = true
	opts := fmt.Sprintf(`environment="LC_ALL=C LANG=C",command="%s %s",no-port-forwarding,no-X11-forwarding,no-agent-forwarding,no-pty`, shell, identity)
	return opts + " " + line
}

func (a *App) applyForgeAuthorizedKeys(ctx context.Context) error {
	if a.UserProvisioner == nil {
		return nil
	}
	content, err := a.renderForgeAuthorizedKeys()
	if err != nil {
		return err
	}
	return a.UserProvisioner.ApplyGitSSHKeys(ctx, content)
}
