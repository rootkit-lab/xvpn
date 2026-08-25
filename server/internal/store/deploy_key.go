package store

import "time"

// ProjectDeployKey é uma chave SSH do repositório (Settings → Deploy keys),
// distinta de ForgeSSHKey (chaves do usuário). ACL só naquele bare; ReadOnly
// bloqueia git-receive-pack.
type ProjectDeployKey struct {
	ID          uint   `gorm:"primaryKey"`
	ProjectID   uint   `gorm:"uniqueIndex:idx_project_deploy_fp;not null;index"`
	Title       string `gorm:"not null;size:255"`
	PublicKey   string `gorm:"type:text;not null"`
	Fingerprint string `gorm:"uniqueIndex:idx_project_deploy_fp;not null;size:128"`
	ReadOnly    bool   `gorm:"not null;default:true"`
	LastUsedAt  *time.Time
	CreatedAt   time.Time
}
