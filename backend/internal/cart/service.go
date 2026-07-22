package cart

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
	"github.com/zhangxiuzi/crystal/backend/internal/quote"
)

var (
	ErrInvalidCart   = errors.New("invalid cart")
	ErrCartNotFound  = errors.New("cart not found")
	ErrQuoteNotOwned = errors.New("quote is not owned")
	ErrQuoteExpired  = errors.New("quote expired")
)

type CartItem struct {
	PublicID uuid.UUID   `json:"id"`
	QuoteID  uuid.UUID   `json:"-"`
	Quote    quote.Quote `json:"quote"`
	Quantity int         `json:"quantity"`
}

type Cart struct {
	PublicID uuid.UUID  `json:"id"`
	Items    []CartItem `json:"items"`
}

type Repository interface {
	Get(context.Context, int64) (Cart, error)
	Replace(context.Context, int64, []uuid.UUID) (Cart, error)
}

type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) Get(ctx context.Context, ownerID int64) (Cart, error) {
	return s.repository.Get(ctx, ownerID)
}

func (s *Service) Replace(ctx context.Context, ownerID int64, quoteIDs []uuid.UUID) (Cart, error) {
	if err := validateQuoteIDs(quoteIDs); err != nil {
		return Cart{}, err
	}
	return s.repository.Replace(ctx, ownerID, quoteIDs)
}

func validateQuoteIDs(quoteIDs []uuid.UUID) error {
	if len(quoteIDs) < 1 || len(quoteIDs) > 10 {
		return fmt.Errorf("%w: quote_ids must contain 1 to 10 quotes", ErrInvalidCart)
	}
	seen := make(map[uuid.UUID]struct{}, len(quoteIDs))
	for _, quoteID := range quoteIDs {
		if quoteID.Version() != 7 {
			return fmt.Errorf("%w: quote IDs must be UUIDv7", ErrInvalidCart)
		}
		if _, exists := seen[quoteID]; exists {
			return fmt.Errorf("%w: quote IDs must be unique", ErrInvalidCart)
		}
		seen[quoteID] = struct{}{}
	}
	return nil
}

type SQLRepository struct {
	pool *pgxpool.Pool
}

func NewSQLRepository(pool *pgxpool.Pool) *SQLRepository {
	return &SQLRepository{pool: pool}
}

type rowQuerier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

type rowsQuerier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func ensureCart(ctx context.Context, db rowQuerier, ownerID int64) (int64, uuid.UUID, error) {
	publicID, err := uuid.NewV7()
	if err != nil {
		return 0, uuid.Nil, err
	}
	var internalID int64
	var storedPublicID uuid.UUID
	err = db.QueryRow(ctx, `
		INSERT INTO carts (public_id, user_id)
		VALUES ($1, $2)
		ON CONFLICT (user_id)
		DO UPDATE SET updated_at = now()
		RETURNING id, public_id
	`, publicID, ownerID).Scan(&internalID, &storedPublicID)
	return internalID, storedPublicID, err
}

func (r *SQLRepository) Get(ctx context.Context, ownerID int64) (Cart, error) {
	internalID, publicID, err := ensureCart(ctx, r.pool, ownerID)
	if err != nil {
		return Cart{}, err
	}
	items, err := readItems(ctx, r.pool, internalID)
	if err != nil {
		return Cart{}, err
	}
	return Cart{PublicID: publicID, Items: items}, nil
}

func (r *SQLRepository) Replace(ctx context.Context, ownerID int64, quoteIDs []uuid.UUID) (Cart, error) {
	if err := validateQuoteIDs(quoteIDs); err != nil {
		return Cart{}, err
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Cart{}, err
	}
	defer tx.Rollback(ctx)

	request, hasIdempotency := httpx.IdempotencyRequestFromContext(ctx)
	if hasIdempotency {
		if err := httpx.LockIdempotencyKey(ctx, tx, request.UserID, request.Route, request.Key); err != nil {
			return Cart{}, err
		}
		record, found, err := httpx.LookupIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key)
		if err != nil {
			return Cart{}, err
		}
		if found {
			if err := httpx.ReplayOrConflict(record, request.RequestHash); err != nil {
				return Cart{}, err
			}
			var cart Cart
			if err := httpx.DecodeEnvelopeData(record.ResponseBody, &cart); err != nil {
				return Cart{}, err
			}
			return cart, nil
		}
	}

	internalID, publicID, err := ensureCart(ctx, tx, ownerID)
	if err != nil {
		return Cart{}, err
	}

	type ownedQuote struct {
		publicID uuid.UUID
		value    quote.Quote
	}
	owned := make(map[uuid.UUID]ownedQuote, len(quoteIDs))
	rows, err := tx.Query(ctx, `
		SELECT q.public_id, q.kind::text, d.public_id, q.item_snapshot, q.currency,
		       q.subtotal_cents, q.shipping_cents, q.tax_cents, q.total_cents, q.expires_at
		FROM quotes q
		JOIN designs d ON d.id = q.design_id
		WHERE q.kind = 'design' AND d.user_id = $1 AND q.public_id = ANY($2::uuid[])
	`, ownerID, quoteIDs)
	if err != nil {
		return Cart{}, err
	}
	for rows.Next() {
		var value quote.Quote
		var snapshot []byte
		if err := rows.Scan(
			&value.PublicID,
			&value.Kind,
			&value.DesignPublicID,
			&snapshot,
			&value.Currency,
			&value.SubtotalCents,
			&value.ShippingCents,
			&value.TaxCents,
			&value.TotalCents,
			&value.ExpiresAt,
		); err != nil {
			rows.Close()
			return Cart{}, err
		}
		if err := json.Unmarshal(snapshot, &value.Items); err != nil {
			rows.Close()
			return Cart{}, err
		}
		owned[value.PublicID] = ownedQuote{publicID: value.PublicID, value: value}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return Cart{}, err
	}
	rows.Close()
	if len(owned) != len(quoteIDs) {
		return Cart{}, ErrQuoteNotOwned
	}
	now := time.Now()
	for _, quoteID := range quoteIDs {
		if !now.Before(owned[quoteID].value.ExpiresAt) {
			return Cart{}, ErrQuoteExpired
		}
	}

	if _, err := tx.Exec(ctx, `DELETE FROM cart_items WHERE cart_id = $1`, internalID); err != nil {
		return Cart{}, err
	}
	items := make([]CartItem, 0, len(quoteIDs))
	for _, quoteID := range quoteIDs {
		itemPublicID, err := uuid.NewV7()
		if err != nil {
			return Cart{}, err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO cart_items (public_id, cart_id, quote_id, quantity)
			SELECT $1, $2, q.id, 1
			FROM quotes q
			WHERE q.public_id = $3 AND q.kind = 'design'
		`, itemPublicID, internalID, quoteID); err != nil {
			return Cart{}, err
		}
		items = append(items, CartItem{
			PublicID: itemPublicID,
			QuoteID:  quoteID,
			Quote:    owned[quoteID].value,
			Quantity: 1,
		})
	}
	if hasIdempotency {
		response := Cart{PublicID: publicID, Items: items}
		responseBody, err := httpx.MarshalEnvelope(response, httpx.RequestID(ctx))
		if err != nil {
			return Cart{}, err
		}
		if err := httpx.SaveIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key, httpx.IdempotencyRecord{
			RequestHash:  request.RequestHash,
			ResponseCode: http.StatusOK,
			ResponseBody: responseBody,
		}); err != nil {
			return Cart{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Cart{}, err
	}
	return Cart{PublicID: publicID, Items: items}, nil
}

func readItems(ctx context.Context, db rowsQuerier, cartID int64) ([]CartItem, error) {
	rows, err := db.Query(ctx, `
		SELECT ci.public_id, q.public_id, q.kind::text, d.public_id, q.item_snapshot,
		       q.currency, q.subtotal_cents, q.shipping_cents, q.tax_cents,
		       q.total_cents, q.expires_at
		FROM cart_items ci
		JOIN quotes q ON q.id = ci.quote_id
		JOIN designs d ON d.id = q.design_id
		WHERE ci.cart_id = $1
		ORDER BY ci.id
	`, cartID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]CartItem, 0, 10)
	for rows.Next() {
		var item CartItem
		var snapshot []byte
		if err := rows.Scan(
			&item.PublicID,
			&item.Quote.PublicID,
			&item.Quote.Kind,
			&item.Quote.DesignPublicID,
			&snapshot,
			&item.Quote.Currency,
			&item.Quote.SubtotalCents,
			&item.Quote.ShippingCents,
			&item.Quote.TaxCents,
			&item.Quote.TotalCents,
			&item.Quote.ExpiresAt,
		); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(snapshot, &item.Quote.Items); err != nil {
			return nil, err
		}
		item.QuoteID = item.Quote.PublicID
		item.Quantity = 1
		items = append(items, item)
	}
	return items, rows.Err()
}
