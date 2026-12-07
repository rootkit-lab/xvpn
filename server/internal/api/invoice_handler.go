package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

type invoiceJSON struct {
	ID             uint                `json:"id"`
	PublicID       string              `json:"public_id"`
	ClientID       uint                `json:"client_id"`
	SubscriptionID *uint               `json:"subscription_id,omitempty"`
	Number         string              `json:"number"`
	AmountCents    int64               `json:"amount_cents"`
	Currency       string              `json:"currency"`
	Status         string              `json:"status"`
	ExternalRef    string              `json:"external_ref"`
	PeriodStart    time.Time           `json:"period_start"`
	PeriodEnd      time.Time           `json:"period_end"`
	IssuedAt       *time.Time          `json:"issued_at,omitempty"`
	DueAt          *time.Time          `json:"due_at,omitempty"`
	PaidAt         *time.Time          `json:"paid_at,omitempty"`
	Notes          string              `json:"notes,omitempty"`
	Lines          []store.InvoiceLine `json:"lines"`
	CreatedAt      time.Time           `json:"created_at"`
}

func invoiceToJSON(inv store.Invoice) invoiceJSON {
	lines := inv.Lines
	if lines == nil {
		lines = []store.InvoiceLine{}
	}
	return invoiceJSON{
		ID: inv.ID, PublicID: inv.PublicID, ClientID: inv.ClientID,
		SubscriptionID: inv.SubscriptionID, Number: inv.Number,
		AmountCents: inv.AmountCents, Currency: inv.Currency, Status: inv.Status,
		ExternalRef: inv.ExternalRef, PeriodStart: inv.PeriodStart, PeriodEnd: inv.PeriodEnd,
		IssuedAt: inv.IssuedAt, DueAt: inv.DueAt, PaidAt: inv.PaidAt,
		Notes: inv.Notes, Lines: lines, CreatedAt: inv.CreatedAt,
	}
}

type createInvoiceRequest struct {
	ClientID    uint      `json:"client_id" binding:"required"`
	PeriodStart time.Time `json:"period_start" binding:"required"`
	PeriodEnd   time.Time `json:"period_end" binding:"required"`
	Notes       string    `json:"notes"`
}

// POST /api/admin/invoices — draft from usage
func (a *App) handleCreateInvoice(c *gin.Context) {
	var req createInvoiceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	inv, err := store.CreateInvoiceFromUsage(a.Store.DB, req.ClientID, req.PeriodStart, req.PeriodEnd, req.Notes)
	if err != nil {
		if errors.Is(err, store.ErrInvoiceEmptyUsage) || errors.Is(err, store.ErrInvalidInvoice) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro criando invoice"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "invoice.create", inv.Number)
	c.JSON(http.StatusCreated, invoiceToJSON(*inv))
}

// GET /api/admin/invoices?client_id=&status=
func (a *App) handleListAdminInvoices(c *gin.Context) {
	var clientID uint
	if raw := strings.TrimSpace(c.Query("client_id")); raw != "" {
		n, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || n == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "client_id inválido"})
			return
		}
		clientID = uint(n)
	}
	rows, err := store.ListInvoices(a.Store.DB, clientID, c.Query("status"), 200)
	if err != nil {
		if errors.Is(err, store.ErrInvalidInvoice) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro listando invoices"})
		return
	}
	out := make([]invoiceJSON, 0, len(rows))
	for _, r := range rows {
		out = append(out, invoiceToJSON(r))
	}
	c.JSON(http.StatusOK, gin.H{"items": out})
}

// GET /api/admin/invoices/:id
func (a *App) handleGetAdminInvoice(c *gin.Context) {
	inv, ok := a.loadInvoiceParam(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, invoiceToJSON(*inv))
}

// POST /api/admin/invoices/:id/issue
func (a *App) handleIssueInvoice(c *gin.Context) {
	id, ok := parseInvoiceID(c)
	if !ok {
		return
	}
	inv, err := store.IssueInvoice(a.Store.DB, id, 14)
	if err != nil {
		writeInvoiceErr(c, err)
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "invoice.issue", inv.Number)
	c.JSON(http.StatusOK, invoiceToJSON(*inv))
}

// POST /api/admin/invoices/:id/mark-paid
func (a *App) handleMarkInvoicePaid(c *gin.Context) {
	id, ok := parseInvoiceID(c)
	if !ok {
		return
	}
	inv, err := store.MarkInvoicePaid(a.Store.DB, id)
	if err != nil {
		writeInvoiceErr(c, err)
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "invoice.mark_paid", inv.Number)
	c.JSON(http.StatusOK, invoiceToJSON(*inv))
}

// POST /api/admin/invoices/:id/void
func (a *App) handleVoidInvoice(c *gin.Context) {
	id, ok := parseInvoiceID(c)
	if !ok {
		return
	}
	inv, err := store.VoidInvoice(a.Store.DB, id)
	if err != nil {
		writeInvoiceErr(c, err)
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "invoice.void", inv.Number)
	c.JSON(http.StatusOK, invoiceToJSON(*inv))
}

// GET /api/me/invoices
func (a *App) handleListMyInvoices(c *gin.Context) {
	client, _, err := store.ClientForUser(a.Store.DB, callerUserID(c))
	if err != nil {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem cliente associado"})
		return
	}
	rows, err := store.ListInvoices(a.Store.DB, client.ID, c.Query("status"), 200)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro listando invoices"})
		return
	}
	out := make([]invoiceJSON, 0, len(rows))
	for _, r := range rows {
		out = append(out, invoiceToJSON(r))
	}
	c.JSON(http.StatusOK, gin.H{"items": out, "client_id": client.ID})
}

func parseInvoiceID(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id inválido"})
		return 0, false
	}
	return uint(id), true
}

func (a *App) loadInvoiceParam(c *gin.Context) (*store.Invoice, bool) {
	id, ok := parseInvoiceID(c)
	if !ok {
		return nil, false
	}
	inv, err := store.GetInvoice(a.Store.DB, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "invoice não encontrada"})
			return nil, false
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return nil, false
	}
	return inv, true
}

func writeInvoiceErr(c *gin.Context, err error) {
	if errors.Is(err, store.ErrInvalidInvoice) || errors.Is(err, gorm.ErrRecordNotFound) {
		status := http.StatusBadRequest
		if errors.Is(err, gorm.ErrRecordNotFound) {
			status = http.StatusNotFound
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusInternalServerError, gin.H{"error": "erro na invoice"})
}
