package order

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrInvalidReservation   = errors.New("invalid inventory reservation")
	ErrInventoryUnavailable = errors.New("inventory unavailable")
)

type InventoryMode string

const (
	InventoryFinite    InventoryMode = "finite"
	InventoryUnlimited InventoryMode = "unlimited"
)

type ReservationStatus string

const ReservationActive ReservationStatus = "active"

type ReservationLine struct {
	StoneID  int64
	Quantity int
	Mode     InventoryMode
}

type Reservation struct {
	OrderID   int64
	StoneID   int64
	Quantity  int
	Status    ReservationStatus
	ExpiresAt time.Time
}

type InventoryRepository interface {
	Reserve(context.Context, int64, []ReservationLine, time.Time) ([]Reservation, error)
}

type ReservationService struct {
	repository InventoryRepository
}

func NewReservationService(repository InventoryRepository) *ReservationService {
	return &ReservationService{repository: repository}
}

func (s *ReservationService) Reserve(ctx context.Context, orderID int64, lines []ReservationLine, expiresAt time.Time) ([]Reservation, error) {
	if s == nil || s.repository == nil {
		return nil, fmt.Errorf("%w: repository is required", ErrInvalidReservation)
	}
	if orderID <= 0 {
		return nil, fmt.Errorf("%w: order ID must be positive", ErrInvalidReservation)
	}
	if len(lines) == 0 {
		return nil, fmt.Errorf("%w: at least one line is required", ErrInvalidReservation)
	}
	if !expiresAt.After(time.Now()) {
		return nil, fmt.Errorf("%w: expiration must be in the future", ErrInvalidReservation)
	}

	finiteQuantities := make(map[int64]int, len(lines))
	for _, line := range lines {
		if line.StoneID <= 0 || line.Quantity <= 0 {
			return nil, fmt.Errorf("%w: stone ID and quantity must be positive", ErrInvalidReservation)
		}
		switch line.Mode {
		case InventoryUnlimited:
			continue
		case InventoryFinite:
			finiteQuantities[line.StoneID] += line.Quantity
		default:
			return nil, fmt.Errorf("%w: unknown inventory mode %q", ErrInvalidReservation, line.Mode)
		}
	}

	if len(finiteQuantities) == 0 {
		return nil, nil
	}

	stoneIDs := make([]int64, 0, len(finiteQuantities))
	for stoneID := range finiteQuantities {
		stoneIDs = append(stoneIDs, stoneID)
	}
	sort.Slice(stoneIDs, func(i, j int) bool {
		return stoneIDs[i] < stoneIDs[j]
	})

	normalized := make([]ReservationLine, 0, len(stoneIDs))
	for _, stoneID := range stoneIDs {
		normalized = append(normalized, ReservationLine{
			StoneID:  stoneID,
			Quantity: finiteQuantities[stoneID],
			Mode:     InventoryFinite,
		})
	}
	return s.repository.Reserve(ctx, orderID, normalized, expiresAt)
}

type SQLInventoryRepository struct {
	pool *pgxpool.Pool
}

func NewSQLInventoryRepository(pool *pgxpool.Pool) *SQLInventoryRepository {
	return &SQLInventoryRepository{pool: pool}
}

func (r *SQLInventoryRepository) Reserve(ctx context.Context, orderID int64, lines []ReservationLine, expiresAt time.Time) ([]Reservation, error) {
	if r == nil || r.pool == nil {
		return nil, fmt.Errorf("%w: database pool is required", ErrInvalidReservation)
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	reservations := make([]Reservation, 0, len(lines))
	for _, line := range lines {
		var available int
		err := tx.QueryRow(ctx, `
			SELECT on_hand - reserved
			FROM inventory
			WHERE stone_id = $1
			FOR UPDATE
		`, line.StoneID).Scan(&available)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && available < line.Quantity) {
			return nil, ErrInventoryUnavailable
		}
		if err != nil {
			return nil, err
		}

		if _, err := tx.Exec(ctx, `
			UPDATE inventory
			SET reserved = reserved + $2, version = version + 1
			WHERE stone_id = $1
		`, line.StoneID, line.Quantity); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO inventory_reservations (order_id, stone_id, quantity, expires_at)
			VALUES ($1, $2, $3, $4)
		`, orderID, line.StoneID, line.Quantity, expiresAt); err != nil {
			return nil, err
		}
		reservations = append(reservations, Reservation{
			OrderID:   orderID,
			StoneID:   line.StoneID,
			Quantity:  line.Quantity,
			Status:    ReservationActive,
			ExpiresAt: expiresAt,
		})
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return reservations, nil
}
