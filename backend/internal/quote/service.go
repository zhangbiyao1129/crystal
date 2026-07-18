package quote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/httpx"
)

var (
	ErrInvalidQuote      = errors.New("invalid quote")
	ErrDesignUnavailable = errors.New("design unavailable")
	ErrQuoteNotFound     = errors.New("quote not found")
	ErrQuoteExpired      = errors.New("quote expired")
)

type QuoteLine struct {
	StoneID        uuid.UUID `json:"stone_id"`
	Position       int16     `json:"position"`
	BeadCount      int       `json:"bead_count"`
	UnitPriceCents int64     `json:"unit_price_cents"`
}

type DesignPricing struct {
	DesignID       int64
	DesignPublicID uuid.UUID
	Items          []QuoteLine
}

type Quote struct {
	PublicID       uuid.UUID   `json:"id"`
	DesignPublicID uuid.UUID   `json:"-"`
	Kind           string      `json:"kind"`
	Items          []QuoteLine `json:"-"`
	ExpiresAt      time.Time   `json:"expires_at"`
	SubtotalCents  int64       `json:"subtotal_cents"`
	ShippingCents  int64       `json:"shipping_cents"`
	TaxCents       int64       `json:"tax_cents"`
	TotalCents     int64       `json:"total_cents"`
	Currency       string      `json:"currency"`
}

type Repository interface {
	LoadDesignForQuote(context.Context, int64, uuid.UUID) (DesignPricing, error)
	SaveQuote(context.Context, int64, Quote) (Quote, error)
	GetQuote(context.Context, int64, uuid.UUID) (Quote, error)
}

type Service struct {
	repository Repository
	now        func() time.Time
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository, now: time.Now}
}

func (s *Service) CreateDesignQuote(ctx context.Context, ownerID int64, designID uuid.UUID) (Quote, error) {
	pricing, err := s.repository.LoadDesignForQuote(ctx, ownerID, designID)
	if err != nil {
		return Quote{}, err
	}
	subtotal, err := subtotal(pricing.Items)
	if err != nil {
		return Quote{}, err
	}

	publicID, err := uuid.NewV7()
	if err != nil {
		return Quote{}, err
	}
	quote := Quote{
		PublicID:       publicID,
		DesignPublicID: pricing.DesignPublicID,
		Kind:           "design",
		Items:          append([]QuoteLine(nil), pricing.Items...),
		ExpiresAt:      s.now().UTC().Add(15 * time.Minute),
		SubtotalCents:  subtotal,
		ShippingCents:  0,
		TaxCents:       0,
		TotalCents:     subtotal,
		Currency:       "USD",
	}
	return s.repository.SaveQuote(ctx, ownerID, quote)
}

func (s *Service) Get(ctx context.Context, ownerID int64, publicID uuid.UUID) (Quote, error) {
	quote, err := s.repository.GetQuote(ctx, ownerID, publicID)
	if err != nil {
		return Quote{}, err
	}
	if !quote.ExpiresAt.IsZero() && !s.now().Before(quote.ExpiresAt) {
		return Quote{}, ErrQuoteExpired
	}
	return quote, nil
}

func subtotal(items []QuoteLine) (int64, error) {
	if len(items) < 1 || len(items) > 3 {
		return 0, fmt.Errorf("%w: design quote must contain 1 to 3 items", ErrInvalidQuote)
	}

	var total int64
	positions := make(map[int16]struct{}, len(items))
	stones := make(map[uuid.UUID]struct{}, len(items))
	for _, item := range items {
		if item.StoneID.Version() != 7 || item.Position < 1 || item.Position > 3 ||
			item.BeadCount < 1 || item.BeadCount > 60 || item.UnitPriceCents < 0 {
			return 0, fmt.Errorf("%w: invalid design quote item", ErrInvalidQuote)
		}
		if _, exists := positions[item.Position]; exists {
			return 0, fmt.Errorf("%w: duplicate position", ErrInvalidQuote)
		}
		if _, exists := stones[item.StoneID]; exists {
			return 0, fmt.Errorf("%w: duplicate stone", ErrInvalidQuote)
		}
		positions[item.Position] = struct{}{}
		stones[item.StoneID] = struct{}{}
		total += int64(item.BeadCount) * item.UnitPriceCents
	}
	return total, nil
}

type SQLRepository struct {
	pool *pgxpool.Pool
}

func NewSQLRepository(pool *pgxpool.Pool) *SQLRepository {
	return &SQLRepository{pool: pool}
}

func (r *SQLRepository) LoadDesignForQuote(ctx context.Context, ownerID int64, publicID uuid.UUID) (DesignPricing, error) {
	var pricing DesignPricing
	var snapshot []byte
	err := r.pool.QueryRow(ctx, `
		SELECT d.id, d.public_id,
		       jsonb_agg(jsonb_build_object(
		           'stone_id', s.public_id,
		           'position', di.position,
		           'bead_count', di.bead_count,
		           'unit_price_cents', sp.unit_price_cents
		       ) ORDER BY di.position)
		FROM designs d
		JOIN design_items di ON di.design_id = d.id
		JOIN stones s ON s.id = di.stone_id
		LEFT JOIN stone_prices sp
		  ON sp.stone_id = s.id
		 AND sp.currency = 'USD'
		 AND sp.active_to IS NULL
		WHERE d.user_id = $1 AND d.public_id = $2
		GROUP BY d.id, d.public_id
		HAVING bool_and(s.active) AND count(sp.id) = count(di.design_id)
	`, ownerID, publicID).Scan(&pricing.DesignID, &pricing.DesignPublicID, &snapshot)
	if errors.Is(err, pgx.ErrNoRows) {
		return DesignPricing{}, ErrDesignUnavailable
	}
	if err != nil {
		return DesignPricing{}, err
	}
	if err := json.Unmarshal(snapshot, &pricing.Items); err != nil {
		return DesignPricing{}, err
	}
	return pricing, nil
}

func (r *SQLRepository) SaveQuote(ctx context.Context, _ int64, quote Quote) (Quote, error) {
	snapshot, err := json.Marshal(quote.Items)
	if err != nil {
		return Quote{}, err
	}
	if request, ok := httpx.IdempotencyRequestFromContext(ctx); ok {
		return r.saveQuoteWithIdempotency(ctx, quote, snapshot, request)
	}
	return r.saveQuote(ctx, r.pool, quote, snapshot)
}

func (r *SQLRepository) saveQuoteWithIdempotency(ctx context.Context, quote Quote, snapshot []byte, request httpx.IdempotencyRequest) (Quote, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Quote{}, err
	}
	defer tx.Rollback(ctx)

	if err := httpx.LockIdempotencyKey(ctx, tx, request.UserID, request.Route, request.Key); err != nil {
		return Quote{}, err
	}
	record, found, err := httpx.LookupIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key)
	if err != nil {
		return Quote{}, err
	}
	if found {
		if err := httpx.ReplayOrConflict(record, request.RequestHash); err != nil {
			return Quote{}, err
		}
		var stored Quote
		if err := httpx.DecodeEnvelopeData(record.ResponseBody, &stored); err != nil {
			return Quote{}, err
		}
		return stored, nil
	}

	stored, err := r.saveQuoteInTx(ctx, tx, quote, snapshot)
	if err != nil {
		return Quote{}, err
	}
	responseBody, err := httpx.MarshalEnvelope(stored, httpx.RequestID(ctx))
	if err != nil {
		return Quote{}, err
	}
	if err := httpx.SaveIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key, httpx.IdempotencyRecord{
		RequestHash:  request.RequestHash,
		ResponseCode: http.StatusCreated,
		ResponseBody: responseBody,
	}); err != nil {
		return Quote{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Quote{}, err
	}
	return stored, nil
}

func (r *SQLRepository) saveQuote(ctx context.Context, db interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, quote Quote, snapshot []byte) (Quote, error) {
	var stored Quote
	err := db.QueryRow(ctx, `
		INSERT INTO quotes (
			public_id, kind, design_id, currency, item_snapshot,
			subtotal_cents, shipping_cents, tax_cents, total_cents, expires_at
		)
		SELECT $1, 'design', d.id, $2, $3, $4, $5, $6, $7, $8
		FROM designs d
		WHERE d.public_id = $9
		RETURNING public_id, kind::text, item_snapshot, currency,
		          subtotal_cents, shipping_cents, tax_cents, total_cents, expires_at
	`, quote.PublicID, quote.Currency, snapshot, quote.SubtotalCents,
		quote.ShippingCents, quote.TaxCents, quote.TotalCents, quote.ExpiresAt,
		quote.DesignPublicID).Scan(
		&stored.PublicID,
		&stored.Kind,
		&snapshot,
		&stored.Currency,
		&stored.SubtotalCents,
		&stored.ShippingCents,
		&stored.TaxCents,
		&stored.TotalCents,
		&stored.ExpiresAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Quote{}, ErrDesignUnavailable
	}
	if err != nil {
		return Quote{}, err
	}
	if err := json.Unmarshal(snapshot, &stored.Items); err != nil {
		return Quote{}, err
	}
	stored.DesignPublicID = quote.DesignPublicID
	return stored, nil
}

func (r *SQLRepository) saveQuoteInTx(ctx context.Context, tx pgx.Tx, quote Quote, snapshot []byte) (Quote, error) {
	return r.saveQuote(ctx, tx, quote, snapshot)
}

func (r *SQLRepository) GetQuote(ctx context.Context, ownerID int64, publicID uuid.UUID) (Quote, error) {
	var quote Quote
	var snapshot []byte
	err := r.pool.QueryRow(ctx, `
		SELECT q.public_id, q.kind::text, d.public_id, q.item_snapshot, q.currency,
		       q.subtotal_cents, q.shipping_cents, q.tax_cents, q.total_cents, q.expires_at
		FROM quotes q
		JOIN designs d ON d.id = q.design_id
		WHERE q.kind = 'design' AND q.public_id = $1 AND d.user_id = $2
	`, publicID, ownerID).Scan(
		&quote.PublicID,
		&quote.Kind,
		&quote.DesignPublicID,
		&snapshot,
		&quote.Currency,
		&quote.SubtotalCents,
		&quote.ShippingCents,
		&quote.TaxCents,
		&quote.TotalCents,
		&quote.ExpiresAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Quote{}, ErrQuoteNotFound
	}
	if err != nil {
		return Quote{}, err
	}
	if err := json.Unmarshal(snapshot, &quote.Items); err != nil {
		return Quote{}, err
	}
	return quote, nil
}
