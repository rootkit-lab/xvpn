package monitor

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
	"gorm.io/gorm"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

// HostMetrics is a snapshot of local host counters for XMONITOR self-report.
type HostMetrics struct {
	Load1         float64
	DiskUsedPct   float64
	DiskAvailGB   float64
	CPUPct        float64
	MemUsedBytes  int64
	MemTotalBytes int64
	UptimeSeconds int64
	NetRxBytes    int64
	NetTxBytes    int64
}

// CollectHostMetrics reads /proc + Statfs (Linux control-plane).
func CollectHostMetrics() (HostMetrics, error) {
	var m HostMetrics
	load, err := readLoad1()
	if err != nil {
		return m, err
	}
	m.Load1 = load
	used, avail, err := readRootDisk()
	if err != nil {
		return m, err
	}
	m.DiskUsedPct = used
	m.DiskAvailGB = avail
	memUsed, memTotal, err := readMem()
	if err != nil {
		return m, err
	}
	m.MemUsedBytes = memUsed
	m.MemTotalBytes = memTotal
	up, err := readUptime()
	if err != nil {
		return m, err
	}
	m.UptimeSeconds = up
	rx, tx, err := readNetTotals()
	if err != nil {
		return m, err
	}
	m.NetRxBytes = rx
	m.NetTxBytes = tx
	m.CPUPct = sampleCPUPct(100 * time.Millisecond)
	return m, nil
}

// UpsertControlNodeMetric ensures a control MeshServer row exists metrics and
// writes the latest host snapshot. Caller should ensure the control row exists
// (SeedControlPlaneServer); if missing, this is a no-op (nil error).
func UpsertControlNodeMetric(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	var srv store.MeshServer
	err := db.Where("role = ?", store.ServerRoleControl).First(&srv).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	hm, err := CollectHostMetrics()
	if err != nil {
		return err
	}
	row := store.MonitorNodeMetric{
		MeshServerID:  srv.ID,
		Hostname:      srv.Hostname,
		Load1:         hm.Load1,
		DiskUsedPct:   hm.DiskUsedPct,
		DiskAvailGB:   hm.DiskAvailGB,
		CPUPct:        hm.CPUPct,
		MemUsedBytes:  hm.MemUsedBytes,
		MemTotalBytes: hm.MemTotalBytes,
		UptimeSeconds: hm.UptimeSeconds,
		NetRxBytes:    hm.NetRxBytes,
		NetTxBytes:    hm.NetTxBytes,
		ReportedAt:    time.Now(),
	}
	var existing store.MonitorNodeMetric
	err = db.Where("mesh_server_id = ?", srv.ID).First(&existing).Error
	if err == nil {
		row.ID = existing.ID
		return db.Save(&row).Error
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	return db.Create(&row).Error
}

func readLoad1() (float64, error) {
	b, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return 0, err
	}
	fields := strings.Fields(string(b))
	if len(fields) < 1 {
		return 0, fmt.Errorf("loadavg vazio")
	}
	return strconv.ParseFloat(fields[0], 64)
}

func readRootDisk() (usedPct, availGB float64, err error) {
	var st unix.Statfs_t
	if err = unix.Statfs("/", &st); err != nil {
		return 0, 0, err
	}
	total := float64(st.Blocks) * float64(st.Bsize)
	free := float64(st.Bavail) * float64(st.Bsize)
	if total <= 0 {
		return 0, 0, nil
	}
	usedPct = (1 - free/total) * 100
	availGB = free / (1024 * 1024 * 1024)
	return usedPct, availGB, nil
}

func readMem() (used, total int64, err error) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	var memTotal, memAvail int64
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "MemTotal:"):
			memTotal = parseMemKB(line) * 1024
		case strings.HasPrefix(line, "MemAvailable:"):
			memAvail = parseMemKB(line) * 1024
		}
	}
	if err := sc.Err(); err != nil {
		return 0, 0, err
	}
	if memTotal <= 0 {
		return 0, 0, fmt.Errorf("MemTotal ausente")
	}
	used = memTotal - memAvail
	if used < 0 {
		used = 0
	}
	return used, memTotal, nil
}

func parseMemKB(line string) int64 {
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return 0
	}
	n, _ := strconv.ParseInt(fields[1], 10, 64)
	return n
}

func readUptime() (int64, error) {
	b, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0, err
	}
	fields := strings.Fields(string(b))
	if len(fields) < 1 {
		return 0, fmt.Errorf("uptime vazio")
	}
	secs, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return 0, err
	}
	return int64(secs), nil
}

func readNetTotals() (rx, tx int64, err error) {
	f, err := os.Open("/proc/net/dev")
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.Contains(line, ":") {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		iface := strings.TrimSpace(parts[0])
		if iface == "lo" || iface == "" {
			continue
		}
		fields := strings.Fields(parts[1])
		if len(fields) < 9 {
			continue
		}
		r, _ := strconv.ParseInt(fields[0], 10, 64)
		t, _ := strconv.ParseInt(fields[8], 10, 64)
		rx += r
		tx += t
	}
	return rx, tx, sc.Err()
}

type cpuSample struct {
	idle, total uint64
}

func readCPUSample() (cpuSample, error) {
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return cpuSample{}, err
	}
	line := strings.SplitN(string(b), "\n", 2)[0]
	fields := strings.Fields(line)
	if len(fields) < 5 || fields[0] != "cpu" {
		return cpuSample{}, fmt.Errorf("stat cpu inválido")
	}
	var nums []uint64
	for _, f := range fields[1:] {
		n, _ := strconv.ParseUint(f, 10, 64)
		nums = append(nums, n)
	}
	var total uint64
	for _, n := range nums {
		total += n
	}
	idle := nums[3]
	if len(nums) > 4 {
		idle += nums[4] // iowait
	}
	return cpuSample{idle: idle, total: total}, nil
}

func sampleCPUPct(d time.Duration) float64 {
	a, err := readCPUSample()
	if err != nil {
		return 0
	}
	time.Sleep(d)
	b, err := readCPUSample()
	if err != nil || b.total <= a.total {
		return 0
	}
	totalDelta := float64(b.total - a.total)
	idleDelta := float64(b.idle - a.idle)
	busy := totalDelta - idleDelta
	if busy < 0 {
		busy = 0
	}
	return (busy / totalDelta) * 100
}
