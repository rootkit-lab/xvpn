//go:build windows

package helper

import (
	"fmt"
	"log/slog"

	"golang.org/x/sys/windows/registry"
)

// lanmanGuestAuthKey: Windows 10 1709+ bloqueia SMB guest inseguro por
// defeito — os shares XVPN são guest+force user (auth = VPN, PLAN.md
// §6.9). Sem esta DWORD, Explorer falha com erros genéricos
// («dispositivo não está funcionando» / path not found).
const lanmanGuestAuthKey = `SYSTEM\CurrentControlSet\Services\LanmanWorkstation\Parameters`

const lanmanGuestAuthValue = "AllowInsecureGuestAuth"

// enableWindowsSMBGuestAuth grava AllowInsecureGuestAuth=1 (LocalSystem
// no Service). Idempotente. Chamado após Connect — a GUI sem privilégio
// não consegue escrever HKLM.
func enableWindowsSMBGuestAuth() {
	if err := setAllowInsecureGuestAuth(); err != nil {
		slog.Warn("enable windows smb guest auth failed", "err", err)
		return
	}
	slog.Info("windows smb insecure guest auth enabled")
}

func setAllowInsecureGuestAuth() error {
	key, _, err := registry.CreateKey(registry.LOCAL_MACHINE, lanmanGuestAuthKey, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return fmt.Errorf("abrindo %s: %w", lanmanGuestAuthKey, err)
	}
	defer key.Close()

	if cur, _, err := key.GetIntegerValue(lanmanGuestAuthValue); err == nil && cur == 1 {
		return nil
	}
	if err := key.SetDWordValue(lanmanGuestAuthValue, 1); err != nil {
		return fmt.Errorf("gravando %s: %w", lanmanGuestAuthValue, err)
	}
	return nil
}
