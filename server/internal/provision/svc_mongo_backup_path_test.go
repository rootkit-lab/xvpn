package provision

import "testing"

func TestValidMongoBackupPath(t *testing.T) {
	ok := []string{
		"/opt/xvpn/backups",
		"/opt/xvpn/backups/cli-legacy/svc-appdb",
		"/opt/xvpn/backups/cli-legacy/svc-appdb/20260829-120000",
	}
	for _, p := range ok {
		if !validMongoBackupPath(p) {
			t.Fatalf("want ok: %s", p)
		}
	}
	bad := []string{
		"/tmp/x",
		"/opt/xvpn/backups/../etc",
		"/opt/xvpn/backups/cli-legacy/svc-appdb/evil",
		"/opt/xvpn/data/svc/appdb",
	}
	for _, p := range bad {
		if validMongoBackupPath(p) {
			t.Fatalf("want bad: %s", p)
		}
	}
}
