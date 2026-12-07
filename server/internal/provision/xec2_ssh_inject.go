package provision

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

type XEC2SSHInjectPayload struct {
	DiskPath  string `json:"disk_path"`
	LinuxUser string `json:"linux_user"`
	PublicKey string `json:"public_key"`
}

var PrivilegedXEC2SSHInject func(payload XEC2SSHInjectPayload) error

func ApplyXEC2SSHInject(r XEC2Runner, stdin io.Reader) error {
	var p XEC2SSHInjectPayload
	if err := json.NewDecoder(stdin).Decode(&p); err != nil {
		return fmt.Errorf("xec2 ssh-inject: invalid JSON: %w", err)
	}
	drv := &XEC2Driver{Runner: r}
	return drv.InjectSSHAuthorizedKey(p.DiskPath, p.LinuxUser, p.PublicKey)
}

func FormatXEC2InjectError(err error) string {
	if err == nil {
		return ""
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "supermin"), strings.Contains(msg, "libguestfs"):
		return "Falha ao abrir o disco da VM (libguestfs). Confirme que a instância está stopped; inject corre como root via xvpn-user-provision."
	case strings.Contains(msg, "refuse inject"):
		return "Inject recusado: clone o disco da instância antes de injectar a chave."
	case strings.Contains(msg, "invalid linux user"), strings.Contains(msg, "invalid public key"):
		return "Parâmetros de inject inválidos (utilizador ou chave pública)."
	case strings.Contains(msg, "qcow2 missing"), strings.Contains(msg, "no such file"):
		return "Disco da instância não encontrado — pare a VM e tente de novo."
	default:
		return "Falha ao injectar chave SSH no disco. Verifique que a instância está stopped e tente novamente."
	}
}
