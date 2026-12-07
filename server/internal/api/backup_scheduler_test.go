package api

import (
	"testing"
	"time"

	"github.com/rootkit-lab/xvpn/server/internal/store"
	"github.com/rootkit-lab/xvpn/server/internal/wireguard"
)

func TestBackupSchedulerVPNEdge(t *testing.T) {
	app, _, _ := setupGitApp(t)
	eng := &fakeBackupEngine{}
	app.Backup = eng
	app.Config.BackupDir = t.TempDir()
	app.Config.MarketplaceDataDir = t.TempDir()

	settings, err := app.loadBackupSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.AutoVPNEnabled = true
	settings.TriggerUsername = "rootkit"
	settings.VPNDebounceMin = 5
	if err := app.Store.DB.Save(&settings).Error; err != nil {
		t.Fatal(err)
	}
	u := createTestUserWithRole(t, app, "rootkit", "senha-rootkit-ok", store.RoleSuperAdmin)
	dev := store.Device{UserID: u.ID, Name: "lap", PublicKey: "pub-rootkit-sched", AllowedIP: "10.66.80.99/32"}
	if err := app.Store.DB.Create(&dev).Error; err != nil {
		t.Fatal(err)
	}
	if err := app.Store.DB.Create(&store.BackupDestination{
		Name: "sched-nas", Kind: store.BackupKindSFTP, Endpoint: "nas", Path: "/bk",
		Enabled: true, Secret: `{"password":"x","sftp_user":"u","sftp_host":"nas","sftp_path":"/bk"}`,
	}).Error; err != nil {
		t.Fatal(err)
	}

	wg, ok := app.WG.(*fakePeerManager)
	if !ok {
		t.Fatal("wg fake")
	}
	if err := wg.AddPeer(wireguard.PeerSpec{PublicKey: dev.PublicKey, AllowedIP: dev.AllowedIP}); err != nil {
		t.Fatal(err)
	}
	wg.setHandshake(dev.PublicKey, time.Now().UTC())

	st := app.backupState()
	st.wasOnline = false
	app.tickBackupScheduler(t.Context())
	var n int64
	if err := app.Store.DB.Model(&store.BackupJob{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("esperava 1 job vpn, got %d", n)
	}

	app.tickBackupScheduler(t.Context())
	if err := app.Store.DB.Model(&store.BackupJob{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("debounce deveria bloquear, jobs=%d", n)
	}
}
