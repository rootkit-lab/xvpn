package monitor

import (
	"testing"
	"time"

	"github.com/rootkit-lab/xvpn/server/internal/store"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestCollectHostMetrics(t *testing.T) {
	m, err := CollectHostMetrics()
	if err != nil {
		t.Fatal(err)
	}
	if m.MemTotalBytes <= 0 {
		t.Fatalf("mem total = %d", m.MemTotalBytes)
	}
	if m.UptimeSeconds <= 0 {
		t.Fatalf("uptime = %d", m.UptimeSeconds)
	}
	if m.DiskAvailGB < 0 || m.DiskUsedPct < 0 || m.DiskUsedPct > 100.1 {
		t.Fatalf("disk used=%v avail=%v", m.DiskUsedPct, m.DiskAvailGB)
	}
}

func TestUpsertControlNodeMetric(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&store.MeshServer{}, &store.MonitorNodeMetric{}); err != nil {
		t.Fatal(err)
	}
	if err := UpsertControlNodeMetric(db); err != nil {
		t.Fatal(err)
	}
	var n int64
	_ = db.Model(&store.MonitorNodeMetric{}).Count(&n)
	if n != 0 {
		t.Fatalf("expected no-op without control row, got %d", n)
	}
	srv := store.MeshServer{
		BitLaunchID: "local-control", Hostname: "control",
		Role: store.ServerRoleControl, WgIP: "10.66.66.1", Status: "ok",
	}
	if err := db.Create(&srv).Error; err != nil {
		t.Fatal(err)
	}
	if err := UpsertControlNodeMetric(db); err != nil {
		t.Fatal(err)
	}
	var row store.MonitorNodeMetric
	if err := db.Where("mesh_server_id = ?", srv.ID).First(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.ReportedAt.IsZero() || time.Since(row.ReportedAt) > time.Minute {
		t.Fatalf("reported_at = %v", row.ReportedAt)
	}
	if row.MemTotalBytes <= 0 {
		t.Fatalf("mem = %d", row.MemTotalBytes)
	}
	// Second call updates same row.
	if err := UpsertControlNodeMetric(db); err != nil {
		t.Fatal(err)
	}
	_ = db.Model(&store.MonitorNodeMetric{}).Count(&n)
	if n != 1 {
		t.Fatalf("want 1 metric row, got %d", n)
	}
}
