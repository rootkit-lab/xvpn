package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

type usageRecordJSON struct {
	ID          string    `json:"id"`
	ClientID    uint      `json:"client_id"`
	Product     string    `json:"product"`
	Metric      string    `json:"metric"`
	Quantity    float64   `json:"quantity"`
	WindowStart time.Time `json:"window_start"`
	WindowEnd   time.Time `json:"window_end"`
	ResourceID  string    `json:"resource_id,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

type createUsageRequest struct {
	ClientID    uint      `json:"client_id" binding:"required"`
	Product     string    `json:"product" binding:"required"`
	Metric      string    `json:"metric" binding:"required"`
	Quantity    float64   `json:"quantity"`
	WindowStart time.Time `json:"window_start" binding:"required"`
	WindowEnd   time.Time `json:"window_end" binding:"required"`
	ResourceID  string    `json:"resource_id"`
}

func usageToJSON(r store.UsageRecord) usageRecordJSON {
	return usageRecordJSON{
		ID: r.PublicID, ClientID: r.ClientID, Product: string(r.Product),
		Metric: r.Metric, Quantity: r.Quantity,
		WindowStart: r.WindowStart, WindowEnd: r.WindowEnd,
		ResourceID: r.ResourceID, CreatedAt: r.CreatedAt,
	}
}

// POST /api/admin/usage — business write
func (a *App) handleCreateUsage(c *gin.Context) {
	var req createUsageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	product := store.EntitlementProduct(strings.TrimSpace(req.Product))
	rec, err := store.RecordUsage(a.Store.DB, req.ClientID, product, req.Metric, req.Quantity,
		req.WindowStart, req.WindowEnd, req.ResourceID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "usage.create",
		"id="+rec.PublicID+" client="+strconv.FormatUint(uint64(rec.ClientID), 10))
	c.JSON(http.StatusCreated, usageToJSON(*rec))
}

// GET /api/admin/usage?client_id=&product=&metric=
func (a *App) handleListAdminUsage(c *gin.Context) {
	cidStr := strings.TrimSpace(c.Query("client_id"))
	if cidStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "client_id obrigatório"})
		return
	}
	cid, err := strconv.ParseUint(cidStr, 10, 64)
	if err != nil || cid == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "client_id inválido"})
		return
	}
	product := store.EntitlementProduct(strings.TrimSpace(c.Query("product")))
	rows, err := store.ListUsageForClient(a.Store.DB, uint(cid), product, c.Query("metric"), 200)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro listando usage"})
		return
	}
	out := make([]usageRecordJSON, 0, len(rows))
	for _, r := range rows {
		out = append(out, usageToJSON(r))
	}
	c.JSON(http.StatusOK, gin.H{"items": out})
}

// GET /api/admin/usage/aggregate?client_id=&from=&to=
func (a *App) handleAggregateAdminUsage(c *gin.Context) {
	cid, from, to, ok := parseUsageWindow(c)
	if !ok {
		return
	}
	agg, err := store.AggregateUsage(a.Store.DB, cid, from, to)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"client_id": cid, "from": from, "to": to, "items": agg})
}

// GET /api/me/usage — tenant isolation
func (a *App) handleListMyUsage(c *gin.Context) {
	client, _, err := store.ClientForUser(a.Store.DB, callerUserID(c))
	if err != nil {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem cliente associado"})
		return
	}
	product := store.EntitlementProduct(strings.TrimSpace(c.Query("product")))
	rows, err := store.ListUsageForClient(a.Store.DB, client.ID, product, c.Query("metric"), 200)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro listando usage"})
		return
	}
	out := make([]usageRecordJSON, 0, len(rows))
	for _, r := range rows {
		out = append(out, usageToJSON(r))
	}
	c.JSON(http.StatusOK, gin.H{"items": out, "client_id": client.ID})
}

// GET /api/me/usage/aggregate?from=&to= — tenant isolation (Fase 78)
func (a *App) handleAggregateMyUsage(c *gin.Context) {
	client, _, err := store.ClientForUser(a.Store.DB, callerUserID(c))
	if err != nil {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem cliente associado"})
		return
	}
	from, to, ok := parseMeUsageWindow(c)
	if !ok {
		return
	}
	agg, err := store.AggregateUsage(a.Store.DB, client.ID, from, to)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"client_id": client.ID, "from": from, "to": to, "items": agg})
}

func parseMeUsageWindow(c *gin.Context) (from, to time.Time, ok bool) {
	fromRaw := strings.TrimSpace(c.Query("from"))
	toRaw := strings.TrimSpace(c.Query("to"))
	if fromRaw == "" || toRaw == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "from e to obrigatórios (RFC3339)"})
		return time.Time{}, time.Time{}, false
	}
	from, err := time.Parse(time.RFC3339, fromRaw)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "from inválido"})
		return time.Time{}, time.Time{}, false
	}
	to, err = time.Parse(time.RFC3339, toRaw)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "to inválido"})
		return time.Time{}, time.Time{}, false
	}
	return from, to, true
}

func parseUsageWindow(c *gin.Context) (clientID uint, from, to time.Time, ok bool) {
	cidStr := strings.TrimSpace(c.Query("client_id"))
	cid, err := strconv.ParseUint(cidStr, 10, 64)
	if err != nil || cid == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "client_id inválido"})
		return 0, time.Time{}, time.Time{}, false
	}
	fromRaw := strings.TrimSpace(c.Query("from"))
	toRaw := strings.TrimSpace(c.Query("to"))
	if fromRaw == "" || toRaw == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "from e to obrigatórios (RFC3339)"})
		return 0, time.Time{}, time.Time{}, false
	}
	from, err = time.Parse(time.RFC3339, fromRaw)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "from inválido"})
		return 0, time.Time{}, time.Time{}, false
	}
	to, err = time.Parse(time.RFC3339, toRaw)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "to inválido"})
		return 0, time.Time{}, time.Time{}, false
	}
	return uint(cid), from, to, true
}
