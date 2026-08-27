//go:build !windows

package helper

// RunPrivileged inicia o helper em foreground (systemd no Linux usa
// ExecStart=… --helper; o SCM do Windows vive em run_windows.go).
func RunPrivileged() error {
	h, err := New()
	if err != nil {
		return err
	}
	return h.Run()
}
