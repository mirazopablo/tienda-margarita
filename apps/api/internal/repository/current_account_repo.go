package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tiendas-multiples/api/internal/domain"
)

var (
	ErrPaymentExceedsBalance = errors.New("payment exceeds remaining balance")
	ErrInvalidPaymentAmount  = errors.New("payment amount must be positive")
	ErrInstallmentNotFound   = errors.New("installment not found or already paid")
	ErrEntryNotOpen          = errors.New("current account entry is not open")
	ErrEntryHasPayments      = errors.New("cannot cancel entry with recorded payments")
	ErrAccountInactive          = errors.New("current account is inactive")
	ErrInvalidInstallments      = errors.New("invalid installment schedule")
	ErrInvalidDownPayment       = errors.New("down_payment_cents must be non-negative")
	ErrDownPaymentExceedsTotal  = errors.New("down payment must be less than total; use express POS sale for full payment")
	ErrInvalidDownPaymentMethod = errors.New("down_payment_method must be cash, transfer, mp, or card")
)

type CurrentAccountFilter struct {
	Query           string
	Filter          string // all | with_debt | overdue | due_today
	IncludeInactive bool
	Limit           int
	Offset          int
}

type CreateCurrentAccountInput struct {
	FullName string `json:"full_name"`
	Phone    string `json:"phone"`
	DNI      string `json:"dni"`
	Notes    string `json:"notes"`
}

type UpdateCurrentAccountInput struct {
	FullName *string `json:"full_name"`
	Phone    *string `json:"phone"`
	DNI      *string `json:"dni"`
	Notes    *string `json:"notes"`
	IsActive *bool   `json:"is_active"`
}

type CurrentAccountSaleItemInput struct {
	VariantID      string `json:"variant_id"`
	Quantity       int    `json:"quantity"`
	UnitPriceCents *int64 `json:"unit_price_cents"`
	DiscountReason string `json:"discount_reason"`
}

type CreateCurrentAccountSaleInput struct {
	IdempotencyKey        string                        `json:"idempotency_key"`
	Channel               string                        `json:"channel"`
	PricingTier           string                        `json:"pricing_tier"` // list (default) | cash | custom
	InstallmentsCount     int                           `json:"installments_count"`
	DueInDays             int                           `json:"due_in_days"`
	FirstDueDate          string                        `json:"first_due_date"` // YYYY-MM-DD optional
	IntervalDays          int                           `json:"interval_days"`  // default 30 when installments_count > 1
	CustomDueDates        []string                      `json:"custom_due_dates"`
	DownPaymentCents      int64                         `json:"down_payment_cents"`
	DownPaymentMethod     string                        `json:"down_payment_method"`
	DownPaymentReceiptURL string                        `json:"down_payment_receipt_url"`
	DownPaymentNotes      string                        `json:"down_payment_notes"`
	Notes                 string                        `json:"notes"`
	Items                 []CurrentAccountSaleItemInput `json:"items"`
}

type RecordCurrentAccountPaymentInput struct {
	EntryID       string     `json:"entry_id"`
	InstallmentID *string    `json:"installment_id"`
	AmountCents   int64      `json:"amount_cents"`
	PaymentMethod string     `json:"payment_method"` // cash | transfer | mp | card
	ReceiptURL    string     `json:"receipt_url"`
	Notes         string     `json:"notes"`
	PaidAt        *time.Time `json:"paid_at"`
}

type InstallmentSpec struct {
	Number      int
	AmountCents int64
	DueDate     time.Time
}

type InstallmentAllocationState struct {
	ID                string
	InstallmentNumber int
	AmountCents       int64
	PaidCents         int64
	DueDate           time.Time
}

type InstallmentAllocation struct {
	ID           string
	NewPaidCents int64
	NewStatus    string
	BecamePaid   bool
}

// ValidateDownPayment verifies the optional down payment against totalCents and returns the
// remaining financed amount to split into installments.
func ValidateDownPayment(totalCents, downPaymentCents int64, method string) (int64, error) {
	if downPaymentCents < 0 {
		return 0, ErrInvalidDownPayment
	}
	if downPaymentCents == 0 {
		return totalCents, nil
	}
	if downPaymentCents >= totalCents {
		return 0, ErrDownPaymentExceedsTotal
	}
	switch strings.TrimSpace(method) {
	case domain.PaymentCash, domain.PaymentTransfer, domain.PaymentMP, domain.PaymentCard:
	default:
		return 0, ErrInvalidDownPaymentMethod
	}
	return totalCents - downPaymentCents, nil
}

// BuildInstallmentSchedule splits totalCents into count installments with deterministic rounding
// (any cent remainder is placed on the last installment so SUM == totalCents).
func BuildInstallmentSchedule(
	totalCents int64,
	installmentsCount int,
	firstDueDate time.Time,
	intervalDays int,
	customDueDates []time.Time,
) ([]InstallmentSpec, error) {
	if totalCents < 0 || installmentsCount < 1 || installmentsCount > 36 {
		return nil, ErrInvalidInstallments
	}
	if len(customDueDates) > 0 && len(customDueDates) != installmentsCount {
		return nil, ErrInvalidInstallments
	}
	if intervalDays <= 0 {
		intervalDays = 30
	}

	baseAmount := totalCents / int64(installmentsCount)
	remainder := totalCents % int64(installmentsCount)

	specs := make([]InstallmentSpec, 0, installmentsCount)
	for i := 0; i < installmentsCount; i++ {
		amt := baseAmount
		if i == installmentsCount-1 {
			amt += remainder
		}
		var due time.Time
		if len(customDueDates) > 0 {
			due = customDueDates[i]
		} else {
			due = firstDueDate.AddDate(0, 0, i*intervalDays)
		}
		specs = append(specs, InstallmentSpec{
			Number:      i + 1,
			AmountCents: amt,
			DueDate:     due,
		})
	}
	return specs, nil
}

// AllocatePaymentFIFO distributes paymentCents across open installments without ever allowing
// overpayment (zero credit balance invariant). If targetInstallmentID is provided, it is applied
// first and any remainder spills over FIFO.
func AllocatePaymentFIFO(
	installments []InstallmentAllocationState,
	paymentCents int64,
	targetInstallmentID *string,
) ([]InstallmentAllocation, error) {
	if paymentCents <= 0 {
		return nil, ErrInvalidPaymentAmount
	}

	var totalRemaining int64
	targetIdx := -1
	for i, inst := range installments {
		rem := inst.AmountCents - inst.PaidCents
		if rem > 0 {
			totalRemaining += rem
		}
		if targetInstallmentID != nil && inst.ID == *targetInstallmentID {
			targetIdx = i
		}
	}

	if targetInstallmentID != nil {
		if targetIdx == -1 || installments[targetIdx].AmountCents-installments[targetIdx].PaidCents <= 0 {
			return nil, ErrInstallmentNotFound
		}
	}

	if paymentCents > totalRemaining {
		return nil, ErrPaymentExceedsBalance
	}

	order := make([]int, 0, len(installments))
	if targetIdx != -1 {
		order = append(order, targetIdx)
	}
	for i := range installments {
		if i == targetIdx {
			continue
		}
		order = append(order, i)
	}

	remainingPayment := paymentCents
	allocations := make([]InstallmentAllocation, 0)
	for _, idx := range order {
		if remainingPayment <= 0 {
			break
		}
		inst := installments[idx]
		owed := inst.AmountCents - inst.PaidCents
		if owed <= 0 {
			continue
		}
		applied := remainingPayment
		if applied > owed {
			applied = owed
		}
		newPaid := inst.PaidCents + applied
		newStatus := domain.InstallmentStatusPartial
		becamePaid := false
		if newPaid >= inst.AmountCents {
			newPaid = inst.AmountCents
			newStatus = domain.InstallmentStatusPaid
			becamePaid = true
		}
		allocations = append(allocations, InstallmentAllocation{
			ID:           inst.ID,
			NewPaidCents: newPaid,
			NewStatus:    newStatus,
			BecamePaid:   becamePaid,
		})
		remainingPayment -= applied
	}

	return allocations, nil
}

// CurrentAccountRepository handles transactional current account management, installments, payments, and reminders.
type CurrentAccountRepository struct {
	pool *pgxpool.Pool
}

func NewCurrentAccountRepository(pool *pgxpool.Pool) *CurrentAccountRepository {
	return &CurrentAccountRepository{pool: pool}
}

func (r *CurrentAccountRepository) getStoreTimezone(ctx context.Context) (string, *time.Location, error) {
	var tz string
	err := r.pool.QueryRow(ctx, `SELECT timezone FROM store_settings WHERE id = 1`).Scan(&tz)
	if err != nil || strings.TrimSpace(tz) == "" {
		tz = "America/Argentina/Buenos_Aires"
	}
	loc, loadErr := time.LoadLocation(tz)
	if loadErr != nil {
		loc = time.UTC
		tz = "UTC"
	}
	return tz, loc, nil
}

func (r *CurrentAccountRepository) ListAccounts(
	ctx context.Context,
	filter CurrentAccountFilter,
) ([]domain.CurrentAccount, int, error) {
	_, loc, _ := r.getStoreTimezone(ctx)
	localToday := time.Now().In(loc).Format("2006-01-02")

	conditions := []string{"1=1"}
	args := []any{localToday} // $1 is always local_today

	if !filter.IncludeInactive {
		conditions = append(conditions, "ca.is_active = TRUE")
	}
	if q := strings.TrimSpace(filter.Query); q != "" {
		args = append(args, "%"+q+"%")
		idx := len(args)
		conditions = append(conditions, fmt.Sprintf(`(
			unaccent(ca.full_name) ILIKE unaccent($%d)
			OR ca.phone ILIKE $%d
			OR ca.dni ILIKE $%d
		)`, idx, idx, idx))
	}

	switch strings.TrimSpace(filter.Filter) {
	case "with_debt":
		conditions = append(conditions, "COALESCE(stats.balance_cents, 0) > 0")
	case "overdue":
		conditions = append(conditions, "COALESCE(stats.overdue_count, 0) > 0")
	case "due_today":
		conditions = append(conditions, "COALESCE(stats.due_today_count, 0) > 0")
	}

	whereClause := strings.Join(conditions, " AND ")

	cte := `
		WITH stats AS (
			SELECT
				e.account_id,
				COALESCE(SUM(CASE WHEN e.status = 'open' THEN e.total_cents - e.paid_cents ELSE 0 END), 0) AS balance_cents,
				COUNT(*) FILTER (WHERE e.status = 'open') AS open_entries_count,
				COALESCE((
					SELECT COUNT(*)
					FROM current_account_installments i
					JOIN current_account_entries e2 ON e2.id = i.entry_id
					WHERE e2.account_id = e.account_id
					  AND e2.status = 'open'
					  AND i.status IN ('pending', 'partial')
					  AND i.due_date < $1::date
				), 0) AS overdue_count,
				COALESCE((
					SELECT COUNT(*)
					FROM current_account_installments i
					JOIN current_account_entries e2 ON e2.id = i.entry_id
					WHERE e2.account_id = e.account_id
					  AND e2.status = 'open'
					  AND i.status IN ('pending', 'partial')
					  AND i.due_date = $1::date
				), 0) AS due_today_count,
				(
					SELECT MIN(i.due_date)::text
					FROM current_account_installments i
					JOIN current_account_entries e2 ON e2.id = i.entry_id
					WHERE e2.account_id = e.account_id
					  AND e2.status = 'open'
					  AND i.status IN ('pending', 'partial')
				) AS next_due_date
			FROM current_account_entries e
			GROUP BY e.account_id
		)
	`

	var total int
	countQuery := fmt.Sprintf(`
		%s
		SELECT COUNT(*)
		FROM current_accounts ca
		LEFT JOIN stats ON stats.account_id = ca.id
		WHERE %s
	`, cte, whereClause)
	if err := r.pool.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []domain.CurrentAccount{}, 0, nil
	}

	limit := filter.Limit
	if limit <= 0 {
		limit = 20
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	pageArgs := append(append([]any{}, args...), limit, offset)
	listQuery := fmt.Sprintf(`
		%s
		SELECT
			ca.id, ca.customer_id, ca.full_name, ca.phone, ca.dni, ca.notes, ca.is_active,
			COALESCE(stats.balance_cents, 0),
			COALESCE(stats.open_entries_count, 0),
			COALESCE(stats.overdue_count, 0),
			stats.next_due_date,
			ca.created_at, ca.updated_at
		FROM current_accounts ca
		LEFT JOIN stats ON stats.account_id = ca.id
		WHERE %s
		ORDER BY
			COALESCE(stats.overdue_count, 0) DESC,
			(COALESCE(stats.balance_cents, 0) > 0) DESC,
			stats.next_due_date ASC NULLS LAST,
			ca.full_name ASC
		LIMIT $%d OFFSET $%d
	`, cte, whereClause, len(args)+1, len(args)+2)

	rows, err := r.pool.Query(ctx, listQuery, pageArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	accounts := make([]domain.CurrentAccount, 0)
	for rows.Next() {
		var a domain.CurrentAccount
		if err := rows.Scan(
			&a.ID, &a.CustomerID, &a.FullName, &a.Phone, &a.DNI, &a.Notes, &a.IsActive,
			&a.BalanceCents, &a.OpenEntriesCount, &a.OverdueInstallmentsCount, &a.NextDueDate,
			&a.CreatedAt, &a.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}
		accounts = append(accounts, a)
	}
	return accounts, total, rows.Err()
}

func (r *CurrentAccountRepository) CreateAccount(
	ctx context.Context,
	input CreateCurrentAccountInput,
) (domain.CurrentAccount, error) {
	var a domain.CurrentAccount
	err := r.pool.QueryRow(ctx, `
		INSERT INTO current_accounts (full_name, phone, dni, notes, is_active)
		VALUES ($1, $2, $3, $4, TRUE)
		RETURNING id, customer_id, full_name, phone, dni, notes, is_active, created_at, updated_at
	`,
		strings.TrimSpace(input.FullName),
		strings.TrimSpace(input.Phone),
		strings.TrimSpace(input.DNI),
		strings.TrimSpace(input.Notes),
	).Scan(
		&a.ID, &a.CustomerID, &a.FullName, &a.Phone, &a.DNI, &a.Notes, &a.IsActive,
		&a.CreatedAt, &a.UpdatedAt,
	)
	return a, err
}

func (r *CurrentAccountRepository) UpdateAccount(
	ctx context.Context,
	accountID string,
	input UpdateCurrentAccountInput,
) (domain.CurrentAccount, error) {
	var fullName, phone, dni, notes *string
	if input.FullName != nil {
		v := strings.TrimSpace(*input.FullName)
		fullName = &v
	}
	if input.Phone != nil {
		v := strings.TrimSpace(*input.Phone)
		phone = &v
	}
	if input.DNI != nil {
		v := strings.TrimSpace(*input.DNI)
		dni = &v
	}
	if input.Notes != nil {
		v := strings.TrimSpace(*input.Notes)
		notes = &v
	}

	var a domain.CurrentAccount
	err := r.pool.QueryRow(ctx, `
		UPDATE current_accounts
		SET full_name = COALESCE($1, full_name),
		    phone = COALESCE($2, phone),
		    dni = COALESCE($3, dni),
		    notes = COALESCE($4, notes),
		    is_active = COALESCE($5, is_active),
		    updated_at = NOW()
		WHERE id = $6
		RETURNING id, customer_id, full_name, phone, dni, notes, is_active, created_at, updated_at
	`, fullName, phone, dni, notes, input.IsActive, accountID).Scan(
		&a.ID, &a.CustomerID, &a.FullName, &a.Phone, &a.DNI, &a.Notes, &a.IsActive,
		&a.CreatedAt, &a.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.CurrentAccount{}, ErrNotFound
	}
	return a, err
}

func (r *CurrentAccountRepository) GetAccountDetail(
	ctx context.Context,
	accountID string,
) (domain.CurrentAccountDetail, error) {
	_, loc, _ := r.getStoreTimezone(ctx)
	localToday := time.Now().In(loc).Format("2006-01-02")

	var account domain.CurrentAccount
	err := r.pool.QueryRow(ctx, `
		SELECT id, customer_id, full_name, phone, dni, notes, is_active, created_at, updated_at
		FROM current_accounts
		WHERE id = $1
	`, accountID).Scan(
		&account.ID, &account.CustomerID, &account.FullName, &account.Phone,
		&account.DNI, &account.Notes, &account.IsActive, &account.CreatedAt, &account.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.CurrentAccountDetail{}, ErrNotFound
	}
	if err != nil {
		return domain.CurrentAccountDetail{}, err
	}

	entryRows, err := r.pool.Query(ctx, `
		SELECT
			e.id, e.account_id, e.order_id, o.order_number, e.pricing_tier,
			e.total_cents, e.paid_cents, e.installments_count, e.status,
			e.notes, e.created_by, e.created_at, e.updated_at
		FROM current_account_entries e
		JOIN orders o ON o.id = e.order_id
		WHERE e.account_id = $1
		ORDER BY
			CASE e.status WHEN 'open' THEN 0 WHEN 'paid' THEN 1 ELSE 2 END,
			e.created_at DESC
	`, accountID)
	if err != nil {
		return domain.CurrentAccountDetail{}, err
	}
	defer entryRows.Close()

	entries := make([]domain.CurrentAccountEntry, 0)
	entryIDs := make([]string, 0)
	orderIDs := make([]string, 0)
	entryIdxByID := make(map[string]int)
	entryIdxByOrderID := make(map[string]int)

	for entryRows.Next() {
		var e domain.CurrentAccountEntry
		if err := entryRows.Scan(
			&e.ID, &e.AccountID, &e.OrderID, &e.OrderNumber, &e.PricingTier,
			&e.TotalCents, &e.PaidCents, &e.InstallmentsCount, &e.Status,
			&e.Notes, &e.CreatedBy, &e.CreatedAt, &e.UpdatedAt,
		); err != nil {
			return domain.CurrentAccountDetail{}, err
		}
		e.RemainingCents = e.TotalCents - e.PaidCents
		if e.Status == domain.CurrentAccountEntryCancelled {
			e.RemainingCents = 0
		}
		e.Items = []domain.OrderItem{}
		e.Installments = []domain.CurrentAccountInstallment{}
		e.Payments = []domain.CurrentAccountPayment{}

		if e.Status == domain.CurrentAccountEntryOpen {
			account.BalanceCents += e.RemainingCents
			account.OpenEntriesCount++
		}

		idx := len(entries)
		entryIdxByID[e.ID] = idx
		entryIdxByOrderID[e.OrderID] = idx
		entryIDs = append(entryIDs, e.ID)
		orderIDs = append(orderIDs, e.OrderID)
		entries = append(entries, e)
	}
	if err := entryRows.Err(); err != nil {
		return domain.CurrentAccountDetail{}, err
	}

	if len(orderIDs) > 0 {
		itemRows, err := r.pool.Query(ctx, `
			SELECT id, order_id, variant_id, product_name_snapshot, variant_attributes_snapshot,
			       original_unit_price_cents_snapshot, unit_price_cents_snapshot, unit_cost_cents_snapshot,
			       discount_reason, quantity, subtotal_cents
			FROM order_items
			WHERE order_id = ANY($1)
		`, orderIDs)
		if err != nil {
			return domain.CurrentAccountDetail{}, err
		}
		for itemRows.Next() {
			var it domain.OrderItem
			if err := itemRows.Scan(
				&it.ID, &it.OrderID, &it.VariantID, &it.ProductNameSnapshot, &it.VariantAttributesSnapshot,
				&it.OriginalUnitPriceCentsSnapshot, &it.UnitPriceCentsSnapshot, &it.UnitCostCentsSnapshot,
				&it.DiscountReason, &it.Quantity, &it.SubtotalCents,
			); err != nil {
				itemRows.Close()
				return domain.CurrentAccountDetail{}, err
			}
			if idx, ok := entryIdxByOrderID[it.OrderID]; ok {
				entries[idx].Items = append(entries[idx].Items, it)
			}
		}
		itemRows.Close()
	}

	if len(entryIDs) > 0 {
		instRows, err := r.pool.Query(ctx, `
			SELECT id, entry_id, installment_number, amount_cents, paid_cents, due_date::text, status, paid_at, created_at, updated_at
			FROM current_account_installments
			WHERE entry_id = ANY($1)
			ORDER BY due_date ASC, installment_number ASC
		`, entryIDs)
		if err != nil {
			return domain.CurrentAccountDetail{}, err
		}
		for instRows.Next() {
			var inst domain.CurrentAccountInstallment
			if err := instRows.Scan(
				&inst.ID, &inst.EntryID, &inst.InstallmentNumber, &inst.AmountCents,
				&inst.PaidCents, &inst.DueDate, &inst.Status, &inst.PaidAt, &inst.CreatedAt, &inst.UpdatedAt,
			); err != nil {
				instRows.Close()
				return domain.CurrentAccountDetail{}, err
			}
			inst.RemainingCents = inst.AmountCents - inst.PaidCents
			if inst.Status == domain.InstallmentStatusCancelled {
				inst.RemainingCents = 0
			}
			if (inst.Status == domain.InstallmentStatusPending || inst.Status == domain.InstallmentStatusPartial) && inst.DueDate < localToday {
				inst.IsOverdue = true
				account.OverdueInstallmentsCount++
			}
			if inst.Status == domain.InstallmentStatusPending || inst.Status == domain.InstallmentStatusPartial {
				if account.NextDueDate == nil || inst.DueDate < *account.NextDueDate {
					d := inst.DueDate
					account.NextDueDate = &d
				}
			}
			if idx, ok := entryIdxByID[inst.EntryID]; ok {
				entries[idx].Installments = append(entries[idx].Installments, inst)
			}
		}
		instRows.Close()
	}

	payRows, err := r.pool.Query(ctx, `
		SELECT id, account_id, entry_id, installment_id, amount_cents, payment_method, receipt_url, notes, recorded_by, paid_at, created_at
		FROM current_account_payments
		WHERE account_id = $1
		ORDER BY paid_at DESC, created_at DESC
	`, accountID)
	if err != nil {
		return domain.CurrentAccountDetail{}, err
	}
	defer payRows.Close()

	payments := make([]domain.CurrentAccountPayment, 0)
	for payRows.Next() {
		var p domain.CurrentAccountPayment
		if err := payRows.Scan(
			&p.ID, &p.AccountID, &p.EntryID, &p.InstallmentID, &p.AmountCents,
			&p.PaymentMethod, &p.ReceiptURL, &p.Notes, &p.RecordedBy, &p.PaidAt, &p.CreatedAt,
		); err != nil {
			return domain.CurrentAccountDetail{}, err
		}
		payments = append(payments, p)
		if idx, ok := entryIdxByID[p.EntryID]; ok {
			entries[idx].Payments = append(entries[idx].Payments, p)
		}
	}
	if err := payRows.Err(); err != nil {
		return domain.CurrentAccountDetail{}, err
	}

	return domain.CurrentAccountDetail{
		Account:  account,
		Entries:  entries,
		Payments: payments,
	}, nil
}

func (r *CurrentAccountRepository) CreateAccountSale(
	ctx context.Context,
	accountID string,
	createdByUserID string,
	input CreateCurrentAccountSaleInput,
) (domain.CurrentAccountEntry, bool, error) {
	// Idempotency check when key is provided
	if key := strings.TrimSpace(input.IdempotencyKey); key != "" {
		var existingEntryID string
		err := r.pool.QueryRow(ctx, `
			SELECT e.id
			FROM current_account_entries e
			JOIN orders o ON o.id = e.order_id
			WHERE o.idempotency_key = $1
		`, key).Scan(&existingEntryID)
		if err == nil {
			entry, fetchErr := r.getEntryByID(ctx, existingEntryID)
			return entry, false, fetchErr
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return domain.CurrentAccountEntry{}, false, err
		}
	}

	_, loc, _ := r.getStoreTimezone(ctx)
	nowLocal := time.Now().In(loc)
	todayLocal := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), 0, 0, 0, 0, loc)

	installmentsCount := input.InstallmentsCount
	if installmentsCount <= 0 {
		installmentsCount = 1
	}

	var firstDue time.Time
	var customDates []time.Time
	if len(input.CustomDueDates) > 0 {
		for _, raw := range input.CustomDueDates {
			parsed, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(raw), loc)
			if err != nil {
				return domain.CurrentAccountEntry{}, false, ErrInvalidInstallments
			}
			customDates = append(customDates, parsed)
		}
		firstDue = customDates[0]
	} else if strings.TrimSpace(input.FirstDueDate) != "" {
		parsed, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(input.FirstDueDate), loc)
		if err != nil {
			return domain.CurrentAccountEntry{}, false, ErrInvalidInstallments
		}
		firstDue = parsed
	} else {
		dueInDays := input.DueInDays
		if dueInDays <= 0 {
			dueInDays = 30
		}
		firstDue = todayLocal.AddDate(0, 0, dueInDays)
	}

	tier := strings.TrimSpace(input.PricingTier)
	if tier == "" {
		tier = domain.PricingTierList
	}

	channel := strings.TrimSpace(input.Channel)
	if channel == "" {
		channel = domain.OrderChannelPOS
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.CurrentAccountEntry{}, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var accName, accPhone, accDNI string
	var accActive bool
	err = tx.QueryRow(ctx, `
		SELECT full_name, phone, dni, is_active
		FROM current_accounts
		WHERE id = $1
		FOR UPDATE
	`, accountID).Scan(&accName, &accPhone, &accDNI, &accActive)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.CurrentAccountEntry{}, false, ErrNotFound
	}
	if err != nil {
		return domain.CurrentAccountEntry{}, false, err
	}
	if !accActive {
		return domain.CurrentAccountEntry{}, false, ErrAccountInactive
	}

	var subtotalOriginalCents int64
	var totalCents int64
	preparedItems := make([]domain.OrderItem, 0, len(input.Items))
	hasCustomPrice := false

	for _, itemInput := range input.Items {
		if itemInput.Quantity <= 0 {
			return domain.CurrentAccountEntry{}, false, ErrInvalidVariant
		}

		var variantID string
		var productName string
		var cashPriceCents int64
		var listPriceCents *int64
		var costCents *int64
		var stock int
		var attrs json.RawMessage
		var variantActive, productActive bool

		err := tx.QueryRow(ctx, `
			SELECT pv.id, p.name, pv.price_cents, pv.list_price_cents, pv.cost_cents, pv.stock, pv.attributes, pv.is_active, p.is_active
			FROM product_variants pv
			JOIN products p ON p.id = pv.product_id
			WHERE pv.id = $1 AND pv.deleted_at IS NULL AND p.deleted_at IS NULL
			FOR UPDATE OF pv
		`, itemInput.VariantID).Scan(
			&variantID, &productName, &cashPriceCents, &listPriceCents, &costCents,
			&stock, &attrs, &variantActive, &productActive,
		)
		if errors.Is(err, pgx.ErrNoRows) || !variantActive || !productActive {
			return domain.CurrentAccountEntry{}, false, ErrInvalidVariant
		}
		if err != nil {
			return domain.CurrentAccountEntry{}, false, err
		}

		if stock < itemInput.Quantity {
			return domain.CurrentAccountEntry{}, false, fmt.Errorf("%w: %s", ErrInsufficientStock, productName)
		}

		if _, err := tx.Exec(ctx, `
			UPDATE product_variants
			SET stock = stock - $1, updated_at = NOW()
			WHERE id = $2
		`, itemInput.Quantity, variantID); err != nil {
			return domain.CurrentAccountEntry{}, false, err
		}

		baseUnitPrice := cashPriceCents
		if tier == domain.PricingTierList && listPriceCents != nil && *listPriceCents > 0 {
			baseUnitPrice = *listPriceCents
		}

		effectiveUnitPrice := baseUnitPrice
		if itemInput.UnitPriceCents != nil {
			if *itemInput.UnitPriceCents < 0 {
				return domain.CurrentAccountEntry{}, false, ErrInvalidVariant
			}
			effectiveUnitPrice = *itemInput.UnitPriceCents
			if effectiveUnitPrice != baseUnitPrice {
				hasCustomPrice = true
			}
		}

		origLine := baseUnitPrice * int64(itemInput.Quantity)
		lineSubtotal := effectiveUnitPrice * int64(itemInput.Quantity)
		if origLine > lineSubtotal {
			subtotalOriginalCents += origLine
		} else {
			subtotalOriginalCents += lineSubtotal
		}
		totalCents += lineSubtotal

		vID := variantID
		origPrice := baseUnitPrice
		preparedItems = append(preparedItems, domain.OrderItem{
			VariantID:                      &vID,
			ProductNameSnapshot:            productName,
			VariantAttributesSnapshot:      attrs,
			OriginalUnitPriceCentsSnapshot: &origPrice,
			UnitPriceCentsSnapshot:         effectiveUnitPrice,
			UnitCostCentsSnapshot:          costCents,
			DiscountReason:                 strings.TrimSpace(itemInput.DiscountReason),
			Quantity:                       itemInput.Quantity,
			SubtotalCents:                  lineSubtotal,
		})
	}

	if hasCustomPrice && tier != domain.PricingTierCustom {
		tier = domain.PricingTierCustom
	}

	discountCents := subtotalOriginalCents - totalCents
	if discountCents < 0 {
		discountCents = 0
	}

	downPaymentMethod := strings.TrimSpace(input.DownPaymentMethod)
	financedCents, err := ValidateDownPayment(totalCents, input.DownPaymentCents, downPaymentMethod)
	if err != nil {
		return domain.CurrentAccountEntry{}, false, err
	}

	schedule, err := BuildInstallmentSchedule(financedCents, installmentsCount, firstDue, input.IntervalDays, customDates)
	if err != nil {
		return domain.CurrentAccountEntry{}, false, err
	}

	var seqNum int64
	if err := tx.QueryRow(ctx, `SELECT nextval('order_number_seq')`).Scan(&seqNum); err != nil {
		return domain.CurrentAccountEntry{}, false, err
	}
	orderNumber := fmt.Sprintf("ORD-%d-%04d", nowLocal.Year(), seqNum)

	var idempPtr *string
	if key := strings.TrimSpace(input.IdempotencyKey); key != "" {
		idempPtr = &key
	}

	var orderID string
	err = tx.QueryRow(ctx, `
		INSERT INTO orders (
			order_number, idempotency_key, channel, customer_name, customer_dni, customer_email, customer_phone,
			delivery_type, payment_method, status, subtotal_cents, discount_cents, total_cents,
			stock_conflict, stock_deducted, occurred_at, admin_notes
		)
		VALUES ($1, $2, $3, $4, $5, '', $6, 'pickup', 'current_account', 'on_account', $7, $8, $9, FALSE, TRUE, NOW(), $10)
		RETURNING id
	`,
		orderNumber,
		idempPtr,
		channel,
		accName,
		accDNI,
		accPhone,
		subtotalOriginalCents,
		discountCents,
		totalCents,
		strings.TrimSpace(input.Notes),
	).Scan(&orderID)
	if err != nil {
		return domain.CurrentAccountEntry{}, false, err
	}

	for i := range preparedItems {
		item := &preparedItems[i]
		err := tx.QueryRow(ctx, `
			INSERT INTO order_items (
				order_id, variant_id, product_name_snapshot, variant_attributes_snapshot,
				original_unit_price_cents_snapshot, unit_price_cents_snapshot, unit_cost_cents_snapshot,
				discount_reason, quantity, subtotal_cents
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			RETURNING id
		`,
			orderID, item.VariantID, item.ProductNameSnapshot, item.VariantAttributesSnapshot,
			item.OriginalUnitPriceCentsSnapshot, item.UnitPriceCentsSnapshot, item.UnitCostCentsSnapshot,
			item.DiscountReason, item.Quantity, item.SubtotalCents,
		).Scan(&item.ID)
		if err != nil {
			return domain.CurrentAccountEntry{}, false, err
		}
		item.OrderID = orderID
	}

	var createdByPtr *string
	if strings.TrimSpace(createdByUserID) != "" {
		createdByPtr = &createdByUserID
	}

	entryStatus := domain.CurrentAccountEntryOpen
	if totalCents == 0 {
		entryStatus = domain.CurrentAccountEntryPaid
	}

	var entry domain.CurrentAccountEntry
	err = tx.QueryRow(ctx, `
		INSERT INTO current_account_entries (
			account_id, order_id, pricing_tier, total_cents, paid_cents, installments_count, status, notes, created_by
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, account_id, order_id, pricing_tier, total_cents, paid_cents, installments_count, status, notes, created_by, created_at, updated_at
	`,
		accountID, orderID, tier, totalCents, input.DownPaymentCents, installmentsCount, entryStatus, strings.TrimSpace(input.Notes), createdByPtr,
	).Scan(
		&entry.ID, &entry.AccountID, &entry.OrderID, &entry.PricingTier,
		&entry.TotalCents, &entry.PaidCents, &entry.InstallmentsCount,
		&entry.Status, &entry.Notes, &entry.CreatedBy, &entry.CreatedAt, &entry.UpdatedAt,
	)
	if err != nil {
		return domain.CurrentAccountEntry{}, false, err
	}
	entry.OrderNumber = orderNumber
	entry.RemainingCents = entry.TotalCents - entry.PaidCents
	entry.Items = preparedItems
	entry.Payments = []domain.CurrentAccountPayment{}

	if input.DownPaymentCents > 0 {
		downNotes := strings.TrimSpace(input.DownPaymentNotes)
		if downNotes == "" {
			downNotes = "Anticipo inicial"
		}
		var downPayment domain.CurrentAccountPayment
		err = tx.QueryRow(ctx, `
			INSERT INTO current_account_payments (
				account_id, entry_id, installment_id, amount_cents, payment_method, receipt_url, notes, recorded_by, paid_at
			)
			VALUES ($1, $2, NULL, $3, $4, $5, $6, $7, NOW())
			RETURNING id, account_id, entry_id, installment_id, amount_cents, payment_method, receipt_url, notes, recorded_by, paid_at, created_at
		`,
			accountID,
			entry.ID,
			input.DownPaymentCents,
			downPaymentMethod,
			strings.TrimSpace(input.DownPaymentReceiptURL),
			downNotes,
			createdByPtr,
		).Scan(
			&downPayment.ID, &downPayment.AccountID, &downPayment.EntryID, &downPayment.InstallmentID,
			&downPayment.AmountCents, &downPayment.PaymentMethod, &downPayment.ReceiptURL,
			&downPayment.Notes, &downPayment.RecordedBy, &downPayment.PaidAt, &downPayment.CreatedAt,
		)
		if err != nil {
			return domain.CurrentAccountEntry{}, false, err
		}
		entry.Payments = []domain.CurrentAccountPayment{downPayment}
	}

	if totalCents == 0 {
		if _, err := tx.Exec(ctx, `UPDATE orders SET status = 'paid', paid_at = NOW(), updated_at = NOW() WHERE id = $1`, orderID); err != nil {
			return domain.CurrentAccountEntry{}, false, err
		}
	}

	installments := make([]domain.CurrentAccountInstallment, 0, len(schedule))
	for _, spec := range schedule {
		instStatus := domain.InstallmentStatusPending
		if spec.AmountCents == 0 {
			instStatus = domain.InstallmentStatusPaid
		}
		var inst domain.CurrentAccountInstallment
		err := tx.QueryRow(ctx, `
			INSERT INTO current_account_installments (entry_id, installment_number, amount_cents, paid_cents, due_date, status)
			VALUES ($1, $2, $3, 0, $4::date, $5)
			RETURNING id, entry_id, installment_number, amount_cents, paid_cents, due_date::text, status, paid_at, created_at, updated_at
		`, entry.ID, spec.Number, spec.AmountCents, spec.DueDate.Format("2006-01-02"), instStatus).Scan(
			&inst.ID, &inst.EntryID, &inst.InstallmentNumber, &inst.AmountCents,
			&inst.PaidCents, &inst.DueDate, &inst.Status, &inst.PaidAt, &inst.CreatedAt, &inst.UpdatedAt,
		)
		if err != nil {
			return domain.CurrentAccountEntry{}, false, err
		}
		inst.RemainingCents = inst.AmountCents - inst.PaidCents
		installments = append(installments, inst)
	}
	entry.Installments = installments

	if err := tx.Commit(ctx); err != nil {
		return domain.CurrentAccountEntry{}, false, err
	}
	return entry, true, nil
}

func (r *CurrentAccountRepository) RecordPayment(
	ctx context.Context,
	accountID string,
	recordedByUserID string,
	input RecordCurrentAccountPaymentInput,
) (domain.CurrentAccountPayment, domain.CurrentAccountEntry, error) {
	if input.AmountCents <= 0 {
		return domain.CurrentAccountPayment{}, domain.CurrentAccountEntry{}, ErrInvalidPaymentAmount
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.CurrentAccountPayment{}, domain.CurrentAccountEntry{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var entryOrderID string
	var entryTotal, entryPaid int64
	var entryStatus string
	err = tx.QueryRow(ctx, `
		SELECT order_id, total_cents, paid_cents, status
		FROM current_account_entries
		WHERE id = $1 AND account_id = $2
		FOR UPDATE
	`, input.EntryID, accountID).Scan(&entryOrderID, &entryTotal, &entryPaid, &entryStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.CurrentAccountPayment{}, domain.CurrentAccountEntry{}, ErrNotFound
	}
	if err != nil {
		return domain.CurrentAccountPayment{}, domain.CurrentAccountEntry{}, err
	}
	if entryStatus != domain.CurrentAccountEntryOpen {
		return domain.CurrentAccountPayment{}, domain.CurrentAccountEntry{}, ErrEntryNotOpen
	}

	instRows, err := tx.Query(ctx, `
		SELECT id, installment_number, amount_cents, paid_cents, due_date
		FROM current_account_installments
		WHERE entry_id = $1 AND status IN ('pending', 'partial')
		ORDER BY due_date ASC, installment_number ASC
		FOR UPDATE
	`, input.EntryID)
	if err != nil {
		return domain.CurrentAccountPayment{}, domain.CurrentAccountEntry{}, err
	}
	var states []InstallmentAllocationState
	for instRows.Next() {
		var s InstallmentAllocationState
		if err := instRows.Scan(&s.ID, &s.InstallmentNumber, &s.AmountCents, &s.PaidCents, &s.DueDate); err != nil {
			instRows.Close()
			return domain.CurrentAccountPayment{}, domain.CurrentAccountEntry{}, err
		}
		states = append(states, s)
	}
	instRows.Close()

	allocations, err := AllocatePaymentFIFO(states, input.AmountCents, input.InstallmentID)
	if err != nil {
		return domain.CurrentAccountPayment{}, domain.CurrentAccountEntry{}, err
	}

	paidAt := time.Now()
	if input.PaidAt != nil && !input.PaidAt.IsZero() {
		paidAt = *input.PaidAt
	}

	var recordedByPtr *string
	if strings.TrimSpace(recordedByUserID) != "" {
		recordedByPtr = &recordedByUserID
	}

	var payment domain.CurrentAccountPayment
	err = tx.QueryRow(ctx, `
		INSERT INTO current_account_payments (
			account_id, entry_id, installment_id, amount_cents, payment_method, receipt_url, notes, recorded_by, paid_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, account_id, entry_id, installment_id, amount_cents, payment_method, receipt_url, notes, recorded_by, paid_at, created_at
	`,
		accountID,
		input.EntryID,
		input.InstallmentID,
		input.AmountCents,
		input.PaymentMethod,
		strings.TrimSpace(input.ReceiptURL),
		strings.TrimSpace(input.Notes),
		recordedByPtr,
		paidAt,
	).Scan(
		&payment.ID, &payment.AccountID, &payment.EntryID, &payment.InstallmentID,
		&payment.AmountCents, &payment.PaymentMethod, &payment.ReceiptURL,
		&payment.Notes, &payment.RecordedBy, &payment.PaidAt, &payment.CreatedAt,
	)
	if err != nil {
		return domain.CurrentAccountPayment{}, domain.CurrentAccountEntry{}, err
	}

	for _, alloc := range allocations {
		if alloc.BecamePaid {
			if _, err := tx.Exec(ctx, `
				UPDATE current_account_installments
				SET paid_cents = $1, status = $2, paid_at = $3, updated_at = NOW()
				WHERE id = $4
			`, alloc.NewPaidCents, alloc.NewStatus, paidAt, alloc.ID); err != nil {
				return domain.CurrentAccountPayment{}, domain.CurrentAccountEntry{}, err
			}
		} else {
			if _, err := tx.Exec(ctx, `
				UPDATE current_account_installments
				SET paid_cents = $1, status = $2, updated_at = NOW()
				WHERE id = $3
			`, alloc.NewPaidCents, alloc.NewStatus, alloc.ID); err != nil {
				return domain.CurrentAccountPayment{}, domain.CurrentAccountEntry{}, err
			}
		}
	}

	newEntryPaid := entryPaid + input.AmountCents
	newEntryStatus := domain.CurrentAccountEntryOpen
	if newEntryPaid >= entryTotal {
		newEntryPaid = entryTotal
		newEntryStatus = domain.CurrentAccountEntryPaid
	}

	if _, err := tx.Exec(ctx, `
		UPDATE current_account_entries
		SET paid_cents = $1, status = $2, updated_at = NOW()
		WHERE id = $3
	`, newEntryPaid, newEntryStatus, input.EntryID); err != nil {
		return domain.CurrentAccountPayment{}, domain.CurrentAccountEntry{}, err
	}

	if newEntryStatus == domain.CurrentAccountEntryPaid {
		if _, err := tx.Exec(ctx, `
			UPDATE orders
			SET status = 'paid', paid_at = COALESCE(paid_at, $1), updated_at = NOW()
			WHERE id = $2
		`, paidAt, entryOrderID); err != nil {
			return domain.CurrentAccountPayment{}, domain.CurrentAccountEntry{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.CurrentAccountPayment{}, domain.CurrentAccountEntry{}, err
	}

	updatedEntry, err := r.getEntryByID(ctx, input.EntryID)
	if err != nil {
		return payment, domain.CurrentAccountEntry{}, err
	}
	return payment, updatedEntry, nil
}

func (r *CurrentAccountRepository) CancelEntry(ctx context.Context, entryID string) (domain.CurrentAccountEntry, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.CurrentAccountEntry{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var orderID string
	var paidCents int64
	var status string
	err = tx.QueryRow(ctx, `
		SELECT order_id, paid_cents, status
		FROM current_account_entries
		WHERE id = $1
		FOR UPDATE
	`, entryID).Scan(&orderID, &paidCents, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.CurrentAccountEntry{}, ErrNotFound
	}
	if err != nil {
		return domain.CurrentAccountEntry{}, err
	}
	if status != domain.CurrentAccountEntryOpen {
		return domain.CurrentAccountEntry{}, ErrEntryNotOpen
	}
	if paidCents > 0 {
		return domain.CurrentAccountEntry{}, ErrEntryHasPayments
	}

	var stockDeducted bool
	if err := tx.QueryRow(ctx, `SELECT stock_deducted FROM orders WHERE id = $1 FOR UPDATE`, orderID).Scan(&stockDeducted); err != nil {
		return domain.CurrentAccountEntry{}, err
	}

	if stockDeducted {
		rows, err := tx.Query(ctx, `
			SELECT variant_id, quantity
			FROM order_items
			WHERE order_id = $1 AND variant_id IS NOT NULL
		`, orderID)
		if err != nil {
			return domain.CurrentAccountEntry{}, err
		}
		type restockItem struct {
			variantID string
			qty       int
		}
		var toRestore []restockItem
		for rows.Next() {
			var it restockItem
			if err := rows.Scan(&it.variantID, &it.qty); err != nil {
				rows.Close()
				return domain.CurrentAccountEntry{}, err
			}
			toRestore = append(toRestore, it)
		}
		rows.Close()

		for _, it := range toRestore {
			if _, err := tx.Exec(ctx, `
				UPDATE product_variants
				SET stock = stock + $1, updated_at = NOW()
				WHERE id = $2
			`, it.qty, it.variantID); err != nil {
				return domain.CurrentAccountEntry{}, err
			}
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE current_account_installments
		SET status = 'cancelled', updated_at = NOW()
		WHERE entry_id = $1 AND status IN ('pending', 'partial')
	`, entryID); err != nil {
		return domain.CurrentAccountEntry{}, err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE current_account_entries
		SET status = 'cancelled', updated_at = NOW()
		WHERE id = $1
	`, entryID); err != nil {
		return domain.CurrentAccountEntry{}, err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE orders
		SET status = 'cancelled', updated_at = NOW()
		WHERE id = $1
	`, orderID); err != nil {
		return domain.CurrentAccountEntry{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.CurrentAccountEntry{}, err
	}

	return r.getEntryByID(ctx, entryID)
}

func (r *CurrentAccountRepository) GetUpcomingReminders(
	ctx context.Context,
	daysAhead int,
) (domain.CurrentAccountReminderSummary, error) {
	if daysAhead < 0 {
		daysAhead = 7
	}
	tz, loc, _ := r.getStoreTimezone(ctx)
	nowLocal := time.Now().In(loc)
	today := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), 0, 0, 0, 0, loc)
	todayStr := today.Format("2006-01-02")
	cutoffStr := today.AddDate(0, 0, daysAhead).Format("2006-01-02")

	rows, err := r.pool.Query(ctx, `
		SELECT
			ca.id, ca.full_name, ca.phone,
			e.id, o.order_number, e.installments_count,
			i.id, i.installment_number, i.amount_cents, i.paid_cents, i.due_date::text
		FROM current_account_installments i
		JOIN current_account_entries e ON e.id = i.entry_id
		JOIN current_accounts ca ON ca.id = e.account_id
		JOIN orders o ON o.id = e.order_id
		WHERE e.status = 'open'
		  AND i.status IN ('pending', 'partial')
		  AND i.due_date <= $1::date
		ORDER BY i.due_date ASC, ca.full_name ASC, i.installment_number ASC
	`, cutoffStr)
	if err != nil {
		return domain.CurrentAccountReminderSummary{}, err
	}
	defer rows.Close()

	summary := domain.CurrentAccountReminderSummary{
		ReferenceDate: todayStr,
		Timezone:      tz,
		Items:         make([]domain.CurrentAccountReminderItem, 0),
	}

	for rows.Next() {
		var item domain.CurrentAccountReminderItem
		if err := rows.Scan(
			&item.AccountID, &item.AccountName, &item.AccountPhone,
			&item.EntryID, &item.OrderNumber, &item.InstallmentsCount,
			&item.InstallmentID, &item.InstallmentNumber, &item.AmountCents, &item.PaidCents, &item.DueDate,
		); err != nil {
			return domain.CurrentAccountReminderSummary{}, err
		}
		item.RemainingCents = item.AmountCents - item.PaidCents

		dueTime, parseErr := time.ParseInLocation("2006-01-02", item.DueDate, loc)
		if parseErr == nil {
			item.DaysDelta = int(dueTime.Sub(today).Hours() / 24)
		}

		switch {
		case item.DaysDelta < 0:
			item.Bucket = "overdue"
			summary.OverdueCount++
			summary.OverdueCents += item.RemainingCents
		case item.DaysDelta == 0:
			item.Bucket = "due_today"
			summary.DueTodayCount++
			summary.DueTodayCents += item.RemainingCents
		default:
			item.Bucket = "upcoming"
			summary.UpcomingCount++
			summary.UpcomingCents += item.RemainingCents
			if item.DaysDelta == 1 {
				summary.DueTomorrowCount++
				summary.DueTomorrowCents += item.RemainingCents
			}
		}

		summary.Items = append(summary.Items, item)
	}
	return summary, rows.Err()
}

// TryClaimDailyReminderRun checks if current_accounts is enabled, if the local store hour has reached
// minLocalHour, and atomically claims today's reminder slot so duplicate notifications are never sent.
func (r *CurrentAccountRepository) TryClaimDailyReminderRun(
	ctx context.Context,
	minLocalHour int,
) (*domain.CurrentAccountReminderSummary, bool, error) {
	var modulesRaw []byte
	var tz string
	err := r.pool.QueryRow(ctx, `SELECT modules, timezone FROM store_settings WHERE id = 1`).Scan(&modulesRaw, &tz)
	if err != nil {
		return nil, false, err
	}

	var modules domain.StoreModules
	if len(modulesRaw) > 0 {
		_ = json.Unmarshal(modulesRaw, &modules)
	}
	if !modules.CurrentAccounts {
		return nil, false, nil
	}

	if strings.TrimSpace(tz) == "" {
		tz = "America/Argentina/Buenos_Aires"
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc = time.UTC
	}

	nowLocal := time.Now().In(loc)
	if nowLocal.Hour() < minLocalHour {
		return nil, false, nil
	}

	summary, err := r.GetUpcomingReminders(ctx, 1)
	if err != nil {
		return nil, false, err
	}
	if summary.OverdueCount == 0 && summary.DueTodayCount == 0 && summary.DueTomorrowCount == 0 {
		return nil, false, nil
	}

	tag, err := r.pool.Exec(ctx, `
		INSERT INTO current_account_reminder_runs (run_date, overdue_count, due_today_count, due_tomorrow_count)
		VALUES ($1::date, $2, $3, $4)
		ON CONFLICT (run_date) DO NOTHING
	`, summary.ReferenceDate, summary.OverdueCount, summary.DueTodayCount, summary.DueTomorrowCount)
	if err != nil {
		return nil, false, err
	}
	if tag.RowsAffected() == 0 {
		return nil, false, nil
	}

	return &summary, true, nil
}

func (r *CurrentAccountRepository) getEntryByID(ctx context.Context, entryID string) (domain.CurrentAccountEntry, error) {
	_, loc, _ := r.getStoreTimezone(ctx)
	localToday := time.Now().In(loc).Format("2006-01-02")

	var e domain.CurrentAccountEntry
	err := r.pool.QueryRow(ctx, `
		SELECT
			e.id, e.account_id, e.order_id, o.order_number, e.pricing_tier,
			e.total_cents, e.paid_cents, e.installments_count, e.status,
			e.notes, e.created_by, e.created_at, e.updated_at
		FROM current_account_entries e
		JOIN orders o ON o.id = e.order_id
		WHERE e.id = $1
	`, entryID).Scan(
		&e.ID, &e.AccountID, &e.OrderID, &e.OrderNumber, &e.PricingTier,
		&e.TotalCents, &e.PaidCents, &e.InstallmentsCount, &e.Status,
		&e.Notes, &e.CreatedBy, &e.CreatedAt, &e.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.CurrentAccountEntry{}, ErrNotFound
	}
	if err != nil {
		return domain.CurrentAccountEntry{}, err
	}
	e.RemainingCents = e.TotalCents - e.PaidCents
	if e.Status == domain.CurrentAccountEntryCancelled {
		e.RemainingCents = 0
	}

	itemRows, err := r.pool.Query(ctx, `
		SELECT id, order_id, variant_id, product_name_snapshot, variant_attributes_snapshot,
		       original_unit_price_cents_snapshot, unit_price_cents_snapshot, unit_cost_cents_snapshot,
		       discount_reason, quantity, subtotal_cents
		FROM order_items
		WHERE order_id = $1
	`, e.OrderID)
	if err != nil {
		return domain.CurrentAccountEntry{}, err
	}
	e.Items = []domain.OrderItem{}
	for itemRows.Next() {
		var it domain.OrderItem
		if err := itemRows.Scan(
			&it.ID, &it.OrderID, &it.VariantID, &it.ProductNameSnapshot, &it.VariantAttributesSnapshot,
			&it.OriginalUnitPriceCentsSnapshot, &it.UnitPriceCentsSnapshot, &it.UnitCostCentsSnapshot,
			&it.DiscountReason, &it.Quantity, &it.SubtotalCents,
		); err != nil {
			itemRows.Close()
			return domain.CurrentAccountEntry{}, err
		}
		e.Items = append(e.Items, it)
	}
	itemRows.Close()

	instRows, err := r.pool.Query(ctx, `
		SELECT id, entry_id, installment_number, amount_cents, paid_cents, due_date::text, status, paid_at, created_at, updated_at
		FROM current_account_installments
		WHERE entry_id = $1
		ORDER BY installment_number ASC
	`, e.ID)
	if err != nil {
		return domain.CurrentAccountEntry{}, err
	}
	e.Installments = []domain.CurrentAccountInstallment{}
	for instRows.Next() {
		var inst domain.CurrentAccountInstallment
		if err := instRows.Scan(
			&inst.ID, &inst.EntryID, &inst.InstallmentNumber, &inst.AmountCents,
			&inst.PaidCents, &inst.DueDate, &inst.Status, &inst.PaidAt, &inst.CreatedAt, &inst.UpdatedAt,
		); err != nil {
			instRows.Close()
			return domain.CurrentAccountEntry{}, err
		}
		inst.RemainingCents = inst.AmountCents - inst.PaidCents
		if inst.Status == domain.InstallmentStatusCancelled {
			inst.RemainingCents = 0
		}
		if (inst.Status == domain.InstallmentStatusPending || inst.Status == domain.InstallmentStatusPartial) && inst.DueDate < localToday {
			inst.IsOverdue = true
		}
		e.Installments = append(e.Installments, inst)
	}
	instRows.Close()

	payRows, err := r.pool.Query(ctx, `
		SELECT id, account_id, entry_id, installment_id, amount_cents, payment_method, receipt_url, notes, recorded_by, paid_at, created_at
		FROM current_account_payments
		WHERE entry_id = $1
		ORDER BY paid_at DESC, created_at DESC
	`, e.ID)
	if err != nil {
		return domain.CurrentAccountEntry{}, err
	}
	e.Payments = []domain.CurrentAccountPayment{}
	for payRows.Next() {
		var p domain.CurrentAccountPayment
		if err := payRows.Scan(
			&p.ID, &p.AccountID, &p.EntryID, &p.InstallmentID, &p.AmountCents,
			&p.PaymentMethod, &p.ReceiptURL, &p.Notes, &p.RecordedBy, &p.PaidAt, &p.CreatedAt,
		); err != nil {
			payRows.Close()
			return domain.CurrentAccountEntry{}, err
		}
		e.Payments = append(e.Payments, p)
	}
	payRows.Close()

	return e, nil
}

