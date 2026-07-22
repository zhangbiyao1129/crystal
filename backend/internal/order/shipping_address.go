package order

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/httpx"
)

var (
	ErrInvalidAddress = errors.New("invalid shipping address")
	zipCodePattern    = regexp.MustCompile(`^\d{5}(-\d{4})?$`)
)

type ShippingAddressInput struct {
	RecipientName string `json:"recipient_name"`
	Line1         string `json:"line1"`
	Line2         string `json:"line2"`
	City          string `json:"city"`
	State         string `json:"state"`
	PostalCode    string `json:"postal_code"`
	Country       string `json:"country"`
	Phone         string `json:"phone"`
}

type ShippingAddress struct {
	PublicID      uuid.UUID `json:"id"`
	UserID        int64     `json:"-"`
	RecipientName string    `json:"recipient_name"`
	Line1         string    `json:"line1"`
	Line2         string    `json:"line2,omitempty"`
	City          string    `json:"city"`
	State         string    `json:"state"`
	PostalCode    string    `json:"postal_code"`
	Country       string    `json:"country"`
	Phone         string    `json:"phone"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type ShippingAddressRepository interface {
	Save(context.Context, int64, ShippingAddressInput) (ShippingAddress, error)
}

type ShippingAddressService struct {
	repository ShippingAddressRepository
}

func NewShippingAddressService(repository ShippingAddressRepository) *ShippingAddressService {
	return &ShippingAddressService{repository: repository}
}

func (s *ShippingAddressService) Save(ctx context.Context, userID int64, input ShippingAddressInput) (ShippingAddress, error) {
	normalized, err := normalizeShippingAddress(input)
	if err != nil {
		return ShippingAddress{}, err
	}
	if s == nil || s.repository == nil {
		return ShippingAddress{}, fmt.Errorf("%w: repository is required", ErrInvalidAddress)
	}
	if userID <= 0 {
		return ShippingAddress{}, fmt.Errorf("%w: user ID must be positive", ErrInvalidAddress)
	}
	return s.repository.Save(ctx, userID, normalized)
}

func normalizeShippingAddress(input ShippingAddressInput) (ShippingAddressInput, error) {
	input.RecipientName = strings.TrimSpace(input.RecipientName)
	input.Line1 = strings.TrimSpace(input.Line1)
	input.Line2 = strings.TrimSpace(input.Line2)
	input.City = strings.TrimSpace(input.City)
	input.State = strings.ToUpper(strings.TrimSpace(input.State))
	input.PostalCode = strings.TrimSpace(input.PostalCode)
	input.Country = strings.ToUpper(strings.TrimSpace(input.Country))
	input.Phone = strings.TrimSpace(input.Phone)

	switch {
	case input.RecipientName == "":
		return ShippingAddressInput{}, fmt.Errorf("%w: recipient name is required", ErrInvalidAddress)
	case input.Line1 == "":
		return ShippingAddressInput{}, fmt.Errorf("%w: line1 is required", ErrInvalidAddress)
	case input.City == "":
		return ShippingAddressInput{}, fmt.Errorf("%w: city is required", ErrInvalidAddress)
	case len(input.State) != 2:
		return ShippingAddressInput{}, fmt.Errorf("%w: state must be a two-letter code", ErrInvalidAddress)
	case !zipCodePattern.MatchString(input.PostalCode):
		return ShippingAddressInput{}, fmt.Errorf("%w: invalid US postal code", ErrInvalidAddress)
	case input.Country != "US":
		return ShippingAddressInput{}, fmt.Errorf("%w: country must be US", ErrInvalidAddress)
	case countDigits(input.Phone) < 10:
		return ShippingAddressInput{}, fmt.Errorf("%w: phone is required", ErrInvalidAddress)
	default:
		return input, nil
	}
}

func countDigits(value string) int {
	count := 0
	for _, character := range value {
		if character >= '0' && character <= '9' {
			count++
		}
	}
	return count
}

type SQLShippingAddressRepository struct {
	pool *pgxpool.Pool
}

func NewSQLShippingAddressRepository(pool *pgxpool.Pool) *SQLShippingAddressRepository {
	return &SQLShippingAddressRepository{pool: pool}
}

func (r *SQLShippingAddressRepository) Save(ctx context.Context, userID int64, input ShippingAddressInput) (ShippingAddress, error) {
	if r == nil || r.pool == nil {
		return ShippingAddress{}, fmt.Errorf("%w: database pool is required", ErrInvalidAddress)
	}
	if request, ok := httpx.IdempotencyRequestFromContext(ctx); ok {
		tx, err := r.pool.Begin(ctx)
		if err != nil {
			return ShippingAddress{}, err
		}
		defer tx.Rollback(ctx)

		if err := httpx.LockIdempotencyKey(ctx, tx, request.UserID, request.Route, request.Key); err != nil {
			return ShippingAddress{}, err
		}
		record, found, err := httpx.LookupIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key)
		if err != nil {
			return ShippingAddress{}, err
		}
		if found {
			if err := httpx.ReplayOrConflict(record, request.RequestHash); err != nil {
				return ShippingAddress{}, err
			}
			var address ShippingAddress
			if err := httpx.DecodeEnvelopeData(record.ResponseBody, &address); err != nil {
				return ShippingAddress{}, err
			}
			return address, nil
		}

		address, err := saveShippingAddress(ctx, tx, userID, input)
		if err != nil {
			return ShippingAddress{}, err
		}
		responseBody, err := httpx.MarshalEnvelope(address, httpx.RequestID(ctx))
		if err != nil {
			return ShippingAddress{}, err
		}
		if err := httpx.SaveIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key, httpx.IdempotencyRecord{
			RequestHash:  request.RequestHash,
			ResponseCode: http.StatusOK,
			ResponseBody: responseBody,
		}); err != nil {
			return ShippingAddress{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return ShippingAddress{}, err
		}
		return address, nil
	}

	return saveShippingAddress(ctx, r.pool, userID, input)
}

func saveShippingAddress(ctx context.Context, db interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, userID int64, input ShippingAddressInput) (ShippingAddress, error) {
	publicID, err := uuid.NewV7()
	if err != nil {
		return ShippingAddress{}, err
	}

	var address ShippingAddress
	err = db.QueryRow(ctx, `
		INSERT INTO shipping_addresses (
			public_id, user_id, recipient_name, line1, line2, city,
			state, postal_code, country, phone
		)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, $7, $8, $9, $10)
		RETURNING public_id, user_id, recipient_name, line1, COALESCE(line2, ''),
		          city, state, postal_code, country, phone, created_at, updated_at
	`, publicID, userID, input.RecipientName, input.Line1, input.Line2, input.City,
		input.State, input.PostalCode, input.Country, input.Phone,
	).Scan(
		&address.PublicID,
		&address.UserID,
		&address.RecipientName,
		&address.Line1,
		&address.Line2,
		&address.City,
		&address.State,
		&address.PostalCode,
		&address.Country,
		&address.Phone,
		&address.CreatedAt,
		&address.UpdatedAt,
	)
	return address, err
}
