//go:build windows

package helper

import (
	"context"
	"fmt"
	"log/slog"

	"golang.org/x/sys/windows/svc"
)

// WindowsServiceName é o nome passado a sc.exe / SVC Control Manager —
// alinhado à unit systemd no Linux (xvpn-client-helper).
const WindowsServiceName = "xvpn-client-helper"

// WindowsServiceDisplayName aparece em services.msc.
const WindowsServiceDisplayName = "XVPN Client Helper"

// RunPrivileged é o entrypoint do modo --helper no Windows: se o processo
// foi lançado pelo SCM, corre como Service; senão, foreground (dev/debug).
func RunPrivileged() error {
	isService, err := svc.IsWindowsService()
	if err != nil {
		return fmt.Errorf("detectando Windows Service: %w", err)
	}
	// Antes do IPC: Samba guest (PLAN.md §6.9) exige AllowInsecureGuestAuth
	// no Windows 10+ — LocalSystem consegue gravar HKLM sem UAC do user.
	enableWindowsSMBGuestAuth()
	if isService {
		slog.Info("starting as windows service", "name", WindowsServiceName)
		return svc.Run(WindowsServiceName, &windowsHelperService{})
	}
	h, err := New()
	if err != nil {
		return err
	}
	return h.Run()
}

// windowsHelperService implementa svc.Handler para o helper privilegiado.
type windowsHelperService struct{}

func (s *windowsHelperService) Execute(_ []string, r <-chan svc.ChangeRequest, changes chan<- svc.Status) (bool, uint32) {
	const accepts = svc.AcceptStop | svc.AcceptShutdown
	changes <- svc.Status{State: svc.StartPending}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		h, err := New()
		if err != nil {
			errCh <- err
			return
		}
		errCh <- h.RunContext(ctx)
	}()

	changes <- svc.Status{State: svc.Running, Accepts: accepts}

	var errno uint32
loop:
	for {
		select {
		case err := <-errCh:
			if err != nil {
				slog.Error("helper service stopped with error", "err", err)
				errno = 1
			}
			break loop
		case c := <-r:
			switch c.Cmd {
			case svc.Interrogate:
				changes <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				changes <- svc.Status{State: svc.StopPending}
				cancel()
			default:
				slog.Warn("unexpected service control", "cmd", c.Cmd)
			}
		}
	}

	changes <- svc.Status{State: svc.Stopped}
	return false, errno
}
