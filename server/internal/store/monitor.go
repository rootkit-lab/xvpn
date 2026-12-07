package store

import "time"

// MonitorCheck guarda o último resultado de um probe (Fase 67.5 — xmonitor).
type MonitorCheck struct {
	ID        uint      `gorm:"primaryKey"`
	Slug      string    `gorm:"uniqueIndex;not null"`
	Name      string    `gorm:"not null"`
	Status    string    `gorm:"not null"` // ok, warn, critical, skipped
	Summary   string    `gorm:"not null;default:''"`
	Detail    string    `gorm:"not null;default:''"`
	CheckedAt time.Time `gorm:"index"`
}

// MonitorNodeMetric é o último relatório de métricas de um peer mesh
// (POST /api/xmonitor/report com token do agente).
// Campos novos (CPU/mem/uptime/rede) são opcionais — agentes antigos só
// enviam load/disco; zeros / ausência = UI mostra "—".
type MonitorNodeMetric struct {
	ID            uint      `gorm:"primaryKey"`
	MeshServerID  uint      `gorm:"uniqueIndex;not null"`
	Hostname      string    `gorm:"not null;default:''"`
	Load1         float64   `gorm:"not null;default:0"`
	DiskUsedPct   float64   `gorm:"not null;default:0"`
	DiskAvailGB   float64   `gorm:"not null;default:0"`
	CPUPct        float64   `gorm:"not null;default:0"`
	MemUsedBytes  int64     `gorm:"not null;default:0"`
	MemTotalBytes int64     `gorm:"not null;default:0"`
	UptimeSeconds int64     `gorm:"not null;default:0"`
	NetRxBytes    int64     `gorm:"not null;default:0"`
	NetTxBytes    int64     `gorm:"not null;default:0"`
	ReportedAt    time.Time `gorm:"index"`
}
