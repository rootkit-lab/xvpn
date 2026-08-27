//go:build windows

package opener

import (
	"fmt"
	"log/slog"
	"os/exec"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

func openURL(url string) error {
	return shellOpen(url)
}

func openSMBShare(host, share string) error {
	unc := fmt.Sprintf(`\\%s\%s`, host, share)
	// Sessão anónima (null) — NÃO usar /user:guest: a conta Guest do
	// Windows costuma estar desactivada e devolve «Não foi possível
	// localizar o nome de usuário» (erro 2221) mesmo com Samba guest ok.
	if err := mapAnonymousShare(unc); err != nil {
		slog.Warn("map anonymous share failed", "unc", unc, "err", err)
	}
	if err := shellOpen(unc); err != nil {
		return fmt.Errorf("abrindo %s: %w — confirme AllowInsecureGuestAuth=1 (helper/NSIS)", unc, err)
	}
	return nil
}

func ensureSMBMounted(host, share string) error {
	return mapAnonymousShare(fmt.Sprintf(`\\%s\%s`, host, share))
}

func unmountServerSMBShares(host string) error {
	hide := &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	for _, arg := range []string{
		fmt.Sprintf(`\\%s\*`, host),
		fmt.Sprintf(`\\%s\shared`, host),
	} {
		cmd := exec.Command("net", "use", arg, "/delete", "/y")
		cmd.SysProcAttr = hide
		_ = cmd.Run()
	}
	return nil
}

// mapAnonymousShare: net use sem utilizador local — Samba map to guest.
func mapAnonymousShare(unc string) error {
	hide := &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	// Ordem: apaga mapeamento velho (guest falhado) e cria null session.
	del := exec.Command("net", "use", unc, "/delete", "/y")
	del.SysProcAttr = hide
	_ = del.Run()

	cmd := exec.Command("net", "use", unc, "/persistent:no")
	cmd.SysProcAttr = hide
	out, err := cmd.CombinedOutput()
	msg := strings.ToLower(string(out))
	if err == nil || strings.Contains(msg, "already") || strings.Contains(msg, "já") {
		return nil
	}
	// Fallback explícito user vazio (alguns builds do net.exe).
	cmd = exec.Command("net", "use", unc, "", "/user:", "/persistent:no")
	cmd.SysProcAttr = hide
	out, err = cmd.CombinedOutput()
	msg = strings.ToLower(string(out))
	if err == nil || strings.Contains(msg, "already") || strings.Contains(msg, "já") {
		return nil
	}
	return fmt.Errorf("mapeando %s (anónimo): %s", unc, strings.TrimSpace(string(out)))
}

func shellOpen(target string) error {
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, file, nil, nil, windows.SW_SHOWNORMAL)
}
