package catalog

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrInactiveStone = errors.New("stone is inactive")
	ErrStoneNotFound = errors.New("stone not found")
	ErrInvalidStone  = errors.New("stone is invalid")
)

type Stone struct {
	PublicID       uuid.UUID `json:"id"`
	SKU            string    `json:"sku"`
	Name           string    `json:"name"`
	Active         bool      `json:"active"`
	InventoryMode  string    `json:"inventory_mode"`
	Currency       string    `json:"currency"`
	UnitPriceCents int64     `json:"unit_price_cents"`
	ImageURL       string    `json:"image_url"`
}

type QuoteRepository interface {
	FindStoneWithActivePrice(context.Context, uuid.UUID) (Stone, error)
}

type ListRepository interface {
	ListActiveStones(context.Context, *uuid.UUID, int) ([]Stone, error)
}

type Service struct {
	repository QuoteRepository
}

func NewService(repository QuoteRepository) *Service {
	return &Service{repository: repository}
}

func (s *Service) StoneForQuote(ctx context.Context, publicID uuid.UUID) (Stone, error) {
	stone, err := s.repository.FindStoneWithActivePrice(ctx, publicID)
	if err != nil {
		return Stone{}, err
	}
	if !stone.Active {
		return Stone{}, ErrInactiveStone
	}
	if stone.Currency != "USD" || stone.UnitPriceCents < 0 {
		return Stone{}, ErrInvalidStone
	}
	return stone, nil
}

func (s *Service) ActiveStones(ctx context.Context, cursor *uuid.UUID, limit int) ([]Stone, error) {
	repository, ok := s.repository.(ListRepository)
	if !ok {
		return nil, errors.New("catalog repository does not support listing")
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	return repository.ListActiveStones(ctx, cursor, limit)
}

type SQLRepository struct {
	pool *pgxpool.Pool
}

func NewSQLRepository(pool *pgxpool.Pool) *SQLRepository {
	return &SQLRepository{pool: pool}
}

func (r *SQLRepository) FindStoneWithActivePrice(ctx context.Context, publicID uuid.UUID) (Stone, error) {
	var stone Stone
	err := r.pool.QueryRow(ctx, `
		SELECT s.public_id, s.sku, s.name, s.active, s.inventory_mode::text,
		       p.currency, p.unit_price_cents
		FROM stones s
		JOIN stone_prices p ON p.stone_id = s.id
		WHERE s.public_id = $1 AND p.active_to IS NULL
	`, publicID).Scan(
		&stone.PublicID,
		&stone.SKU,
		&stone.Name,
		&stone.Active,
		&stone.InventoryMode,
		&stone.Currency,
		&stone.UnitPriceCents,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Stone{}, ErrStoneNotFound
	}
	if err != nil {
		return Stone{}, err
	}
	return stone, nil
}

func (r *SQLRepository) ListActiveStones(ctx context.Context, cursor *uuid.UUID, limit int) ([]Stone, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT s.public_id, s.sku, s.name, s.active, s.inventory_mode::text,
		       p.currency, p.unit_price_cents
		FROM stones s
		JOIN stone_prices p ON p.stone_id = s.id
		WHERE s.active AND p.active_to IS NULL
		  AND ($1::uuid IS NULL OR s.public_id > $1)
		ORDER BY s.public_id
		LIMIT $2
	`, cursor, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	stones := make([]Stone, 0, limit)
	for rows.Next() {
		var stone Stone
		if err := rows.Scan(
			&stone.PublicID,
			&stone.SKU,
			&stone.Name,
			&stone.Active,
			&stone.InventoryMode,
			&stone.Currency,
			&stone.UnitPriceCents,
		); err != nil {
			return nil, err
		}
		stones = append(stones, stone)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return stones, nil
}
