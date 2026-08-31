package store

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Invoice lifecycle (Fase 75.1).
const (
	InvoiceDraft   = "draft"
	InvoiceIssued  = "issued"
	InvoicePaid    = "paid"
	InvoiceVoid    = "void"
	InvoiceOverdue = "overdue"
)

// InvoiceLine is one billed metric row on an Invoice.
type InvoiceLine struct {
	Product     EntitlementProduct `json:"product"`
	Metric      string             `json:"metric"`
	Quantity    float64            `json:"quantity"`
	UnitCents   int64              `json:"unit_cents"`
	AmountCents int64              `json:"amount_cents"`
	Description string             `json:"description,omitempty"`
	UsageIDs    []string           `json:"usage_ids,omitempty"` // UsageRecord.PublicID contributing to this line (Fase 78)
}

// Invoice is a manual bill for a Client (PLAN §6.0 / Fase 75.1).
type Invoice struct {
	ID             uint      `gorm:"primaryKey"`
	PublicID       string    `gorm:"uniqueIndex;size:64;not null"`
	ClientID       uint      `gorm:"index;not null"`
	SubscriptionID *uint     `gorm:"index"`
	Number         string    `gorm:"uniqueIndex;size:32;not null"` // INV-YYYY-NNNN
	AmountCents    int64     `gorm:"not null"`
	Currency       string    `gorm:"size:8;not null;default:BRL"`
	Status         string    `gorm:"size:16;index;not null;default:draft"`
	ExternalRef    string    `gorm:"size:128"` // gateway prep; empty until then
	PeriodStart    time.Time `gorm:"not null"`
	PeriodEnd      time.Time `gorm:"not null"`
	IssuedAt       *time.Time
	DueAt          *time.Time
	PaidAt         *time.Time
	Notes          string        `gorm:"size:512"`
	Lines          []InvoiceLine `gorm:"serializer:json"`
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

func (Invoice) TableName() string { return "invoices" }

// InvoiceSequence tracks INV-YYYY-NNNN allocation per calendar year (UTC).
type InvoiceSequence struct {
	Year int `gorm:"primaryKey"`
	Last int `gorm:"not null;default:0"`
}

func (InvoiceSequence) TableName() string { return "invoice_sequences" }

// ErrInvalidInvoice is returned for bad invoice transitions or input.
var ErrInvalidInvoice = errors.New("invoice inválida")

// ErrInvoiceEmptyUsage means no UsageRecord overlapped the period.
var ErrInvoiceEmptyUsage = errors.New("sem usage no período — não emitir fatura inventada")

func validInvoiceStatus(s string) bool {
	switch s {
	case InvoiceDraft, InvoiceIssued, InvoicePaid, InvoiceVoid, InvoiceOverdue:
		return true
	default:
		return false
	}
}

// nextInvoiceNumber allocates INV-YYYY-NNNN inside tx (row lock).
func nextInvoiceNumber(tx *gorm.DB, at time.Time) (string, error) {
	year := at.UTC().Year()
	var seq InvoiceSequence
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("year = ?", year).First(&seq).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		seq = InvoiceSequence{Year: year, Last: 0}
		if err := tx.Create(&seq).Error; err != nil {
			return "", err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("year = ?", year).First(&seq).Error; err != nil {
			return "", err
		}
	} else if err != nil {
		return "", err
	}
	seq.Last++
	if err := tx.Model(&InvoiceSequence{}).Where("year = ?", year).Update("last", seq.Last).Error; err != nil {
		return "", err
	}
	return fmt.Sprintf("INV-%d-%04d", year, seq.Last), nil
}

// CreateInvoiceFromUsage builds a draft invoice from AggregateUsage + Plan.RateCard.
func CreateInvoiceFromUsage(db *gorm.DB, clientID uint, from, to time.Time, notes string) (*Invoice, error) {
	if db == nil {
		return nil, gorm.ErrInvalidDB
	}
	if clientID == 0 || !to.After(from) {
		return nil, ErrInvalidInvoice
	}
	var client Client
	if err := db.First(&client, clientID).Error; err != nil {
		return nil, err
	}
	agg, err := AggregateUsage(db, clientID, from, to)
	if err != nil {
		return nil, err
	}
	if len(agg) == 0 {
		return nil, ErrInvoiceEmptyUsage
	}

	var plan *Plan
	var subID *uint
	if sub, err := ActiveSubscription(db, clientID); err == nil && sub != nil {
		subID = &sub.ID
		var p Plan
		if err := db.First(&p, sub.PlanID).Error; err == nil {
			plan = &p
		}
	}

	lines := make([]InvoiceLine, 0, len(agg))
	var total int64
	for _, a := range agg {
		unit, _ := RateCentsFor(plan, a.Product, a.Metric)
		amt := int64(math.Round(a.Quantity * float64(unit)))
		usageIDs, err := ListUsagePublicIDs(db, clientID, a.Product, a.Metric, from, to)
		if err != nil {
			return nil, err
		}
		lines = append(lines, InvoiceLine{
			Product: a.Product, Metric: a.Metric, Quantity: a.Quantity,
			UnitCents: unit, AmountCents: amt,
			Description: fmt.Sprintf("%s · %s", a.Product, a.Metric),
			UsageIDs:    usageIDs,
		})
		total += amt
	}

	var inv *Invoice
	err = db.Transaction(func(tx *gorm.DB) error {
		num, err := nextInvoiceNumber(tx, time.Now().UTC())
		if err != nil {
			return err
		}
		pid, err := NewPublicID(PrefixInvoice)
		if err != nil {
			return err
		}
		row := &Invoice{
			PublicID:       pid,
			ClientID:       clientID,
			SubscriptionID: subID,
			Number:         num,
			AmountCents:    total,
			Currency:       "BRL",
			Status:         InvoiceDraft,
			PeriodStart:    from.UTC(),
			PeriodEnd:      to.UTC(),
			Notes:          strings.TrimSpace(notes),
			Lines:          lines,
		}
		if err := tx.Create(row).Error; err != nil {
			return err
		}
		inv = row
		return nil
	})
	return inv, err
}

// GetInvoice loads by numeric ID.
func GetInvoice(db *gorm.DB, id uint) (*Invoice, error) {
	if db == nil {
		return nil, gorm.ErrInvalidDB
	}
	var inv Invoice
	if err := db.First(&inv, id).Error; err != nil {
		return nil, err
	}
	return &inv, nil
}

// ListInvoices returns invoices newest first; clientID 0 = all.
func ListInvoices(db *gorm.DB, clientID uint, status string, limit int) ([]Invoice, error) {
	if db == nil {
		return nil, gorm.ErrInvalidDB
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	q := db.Model(&Invoice{})
	if clientID != 0 {
		q = q.Where("client_id = ?", clientID)
	}
	if s := strings.TrimSpace(status); s != "" {
		if !validInvoiceStatus(s) {
			return nil, ErrInvalidInvoice
		}
		q = q.Where("status = ?", s)
	}
	var rows []Invoice
	err := q.Order("id desc").Limit(limit).Find(&rows).Error
	return rows, err
}

// IssueInvoice moves draft → issued and sets IssuedAt/DueAt.
func IssueInvoice(db *gorm.DB, id uint, dueInDays int) (*Invoice, error) {
	if dueInDays <= 0 {
		dueInDays = 14
	}
	return transitionInvoice(db, id, InvoiceDraft, InvoiceIssued, func(inv *Invoice) {
		now := time.Now().UTC()
		inv.IssuedAt = &now
		due := now.AddDate(0, 0, dueInDays)
		inv.DueAt = &due
	})
}

// MarkInvoicePaid moves issued|overdue → paid.
func MarkInvoicePaid(db *gorm.DB, id uint) (*Invoice, error) {
	inv, err := GetInvoice(db, id)
	if err != nil {
		return nil, err
	}
	if inv.Status != InvoiceIssued && inv.Status != InvoiceOverdue {
		return nil, fmt.Errorf("%w: só issued/overdue → paid (agora %s)", ErrInvalidInvoice, inv.Status)
	}
	now := time.Now().UTC()
	inv.Status = InvoicePaid
	inv.PaidAt = &now
	if err := db.Save(inv).Error; err != nil {
		return nil, err
	}
	return inv, nil
}

// VoidInvoice voids draft or issued (not paid).
func VoidInvoice(db *gorm.DB, id uint) (*Invoice, error) {
	inv, err := GetInvoice(db, id)
	if err != nil {
		return nil, err
	}
	if inv.Status != InvoiceDraft && inv.Status != InvoiceIssued && inv.Status != InvoiceOverdue {
		return nil, fmt.Errorf("%w: não void a partir de %s", ErrInvalidInvoice, inv.Status)
	}
	inv.Status = InvoiceVoid
	if err := db.Save(inv).Error; err != nil {
		return nil, err
	}
	return inv, nil
}

func transitionInvoice(db *gorm.DB, id uint, from, to string, mutate func(*Invoice)) (*Invoice, error) {
	if db == nil {
		return nil, gorm.ErrInvalidDB
	}
	inv, err := GetInvoice(db, id)
	if err != nil {
		return nil, err
	}
	if inv.Status != from {
		return nil, fmt.Errorf("%w: esperado %s, tem %s", ErrInvalidInvoice, from, inv.Status)
	}
	inv.Status = to
	if mutate != nil {
		mutate(inv)
	}
	if err := db.Save(inv).Error; err != nil {
		return nil, err
	}
	return inv, nil
}
