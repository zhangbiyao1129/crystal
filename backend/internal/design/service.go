package design

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/httpx"
)

var (
	ErrInvalidDesign    = errors.New("invalid design")
	ErrDesignNotFound   = errors.New("design not found")
	ErrStoneUnavailable = errors.New("stone unavailable")
)

type DesignItem struct {
	StoneID   uuid.UUID `json:"stone_id"`
	Position  int16     `json:"position"`
	BeadCount int       `json:"bead_count"`
}

type DesignInput struct {
	BeadSizeMM float64      `json:"bead_size_mm"`
	WristCM    float64      `json:"wrist_cm"`
	Items      []DesignItem `json:"items"`
}

type WebDesignItem struct {
	StoneID   string `json:"stone_id"`
	Position  int16  `json:"position"`
	BeadCount int    `json:"bead_count"`
}

type WebDesignInput struct {
	BeadSizeMM float64         `json:"bead_size_mm"`
	WristCM    float64         `json:"wrist_cm"`
	Items      []WebDesignItem `json:"items"`
}

type Design struct {
	PublicID   uuid.UUID    `json:"id"`
	OwnerID    int64        `json:"-"`
	Status     string       `json:"status"`
	BeadSizeMM float64      `json:"bead_size_mm"`
	WristCM    float64      `json:"wrist_cm"`
	Items      []DesignItem `json:"items"`
}

type Repository interface {
	Create(context.Context, int64, DesignInput) (Design, error)
	List(context.Context, int64, *uuid.UUID, int) ([]Design, error)
	Get(context.Context, int64, uuid.UUID) (Design, error)
	Update(context.Context, int64, uuid.UUID, DesignInput) (Design, error)
}

type stoneReferenceResolver interface {
	ResolveStoneReference(context.Context, string) (uuid.UUID, error)
}

type Service struct {
	repository Repository
}

func designListNextCursor(designs []Design) *string {
	if len(designs) < 50 {
		return nil
	}
	cursor := designs[len(designs)-1].PublicID.String()
	return &cursor
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) Create(ctx context.Context, ownerID int64, input DesignInput) (Design, error) {
	if err := Validate(input); err != nil {
		return Design{}, err
	}
	return s.repository.Create(ctx, ownerID, input)
}

func (s *Service) NormalizeWebInput(ctx context.Context, input WebDesignInput) (DesignInput, error) {
	result := DesignInput{BeadSizeMM: input.BeadSizeMM, WristCM: input.WristCM, Items: make([]DesignItem, len(input.Items))}
	zeroBasedPositions := false
	missingBeadCounts := false
	for _, item := range input.Items {
		zeroBasedPositions = zeroBasedPositions || item.Position == 0
		missingBeadCounts = missingBeadCounts || item.BeadCount == 0
	}
	for _, item := range input.Items {
		if zeroBasedPositions && item.Position > 2 {
			return DesignInput{}, fmt.Errorf("%w: mixed position bases", ErrInvalidDesign)
		}
	}
	if missingBeadCounts {
		for _, item := range input.Items {
			if item.BeadCount != 0 {
				return DesignInput{}, fmt.Errorf("%w: bead_count must be provided for every item or omitted for every item", ErrInvalidDesign)
			}
		}
	}

	resolver, canResolve := s.repository.(stoneReferenceResolver)
	for index, item := range input.Items {
		reference := strings.TrimSpace(item.StoneID)
		stoneID, err := uuid.Parse(reference)
		if err != nil || stoneID.Version() != 7 {
			if !canResolve {
				return DesignInput{}, fmt.Errorf("%w: unknown stone reference", ErrStoneUnavailable)
			}
			stoneID, err = resolver.ResolveStoneReference(ctx, reference)
			if err != nil {
				return DesignInput{}, err
			}
		}
		position := item.Position
		if zeroBasedPositions {
			position++
		}
		result.Items[index] = DesignItem{StoneID: stoneID, Position: position, BeadCount: item.BeadCount}
	}

	if missingBeadCounts && len(result.Items) > 0 && input.BeadSizeMM > 0 {
		total := int(math.Round(input.WristCM * 10 / input.BeadSizeMM))
		if total < len(result.Items) {
			total = len(result.Items)
		}
		for index := range result.Items {
			result.Items[index].BeadCount = total / len(result.Items)
			if index < total%len(result.Items) {
				result.Items[index].BeadCount++
			}
		}
	}
	if err := Validate(result); err != nil {
		return DesignInput{}, err
	}
	return result, nil
}

func (s *Service) List(ctx context.Context, ownerID int64, cursor *uuid.UUID) ([]Design, error) {
	return s.repository.List(ctx, ownerID, cursor, 50)
}

func (s *Service) Get(ctx context.Context, ownerID int64, publicID uuid.UUID) (Design, error) {
	return s.repository.Get(ctx, ownerID, publicID)
}

func (s *Service) Update(ctx context.Context, ownerID int64, publicID uuid.UUID, input DesignInput) (Design, error) {
	if err := Validate(input); err != nil {
		return Design{}, err
	}
	return s.repository.Update(ctx, ownerID, publicID, input)
}

func Validate(input DesignInput) error {
	if input.BeadSizeMM < 4 || input.BeadSizeMM > 16 {
		return fmt.Errorf("%w: bead_size_mm must be between 4 and 16", ErrInvalidDesign)
	}
	if input.WristCM < 12 || input.WristCM > 30 {
		return fmt.Errorf("%w: wrist_cm must be between 12 and 30", ErrInvalidDesign)
	}
	if len(input.Items) < 1 || len(input.Items) > 3 {
		return fmt.Errorf("%w: items must contain 1 to 3 stones", ErrInvalidDesign)
	}

	positions := make(map[int16]struct{}, len(input.Items))
	stones := make(map[uuid.UUID]struct{}, len(input.Items))
	for _, item := range input.Items {
		if item.StoneID.Version() != 7 {
			return fmt.Errorf("%w: stone_id must be UUIDv7", ErrInvalidDesign)
		}
		if item.Position < 1 || item.Position > 3 {
			return fmt.Errorf("%w: position must be between 1 and 3", ErrInvalidDesign)
		}
		if item.BeadCount < 1 || item.BeadCount > 60 {
			return fmt.Errorf("%w: bead_count must be between 1 and 60", ErrInvalidDesign)
		}
		if _, exists := positions[item.Position]; exists {
			return fmt.Errorf("%w: positions must be unique", ErrInvalidDesign)
		}
		if _, exists := stones[item.StoneID]; exists {
			return fmt.Errorf("%w: stones must be unique", ErrInvalidDesign)
		}
		positions[item.Position] = struct{}{}
		stones[item.StoneID] = struct{}{}
	}
	return nil
}

type SQLRepository struct {
	pool *pgxpool.Pool
}

func NewSQLRepository(pool *pgxpool.Pool) *SQLRepository {
	return &SQLRepository{pool: pool}
}

func (r *SQLRepository) ResolveStoneReference(ctx context.Context, reference string) (uuid.UUID, error) {
	var stoneID uuid.UUID
	err := r.pool.QueryRow(ctx, `SELECT public_id FROM stones WHERE sku=$1 AND active`, reference).Scan(&stoneID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrStoneUnavailable
	}
	return stoneID, err
}

func (r *SQLRepository) Create(ctx context.Context, ownerID int64, input DesignInput) (Design, error) {
	if request, ok := httpx.IdempotencyRequestFromContext(ctx); ok {
		return r.createWithIdempotency(ctx, ownerID, input, request)
	}
	return r.create(ctx, ownerID, input)
}

func (r *SQLRepository) create(ctx context.Context, ownerID int64, input DesignInput) (Design, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Design{}, err
	}
	defer tx.Rollback(ctx)

	publicID, err := uuid.NewV7()
	if err != nil {
		return Design{}, err
	}
	var design Design
	var internalID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO designs (public_id, user_id, status, bead_size_mm, wrist_cm)
		VALUES ($1, $2, 'draft', $3, $4)
		RETURNING id, public_id, user_id, status::text, bead_size_mm::float8, wrist_cm::float8
	`, publicID, ownerID, input.BeadSizeMM, input.WristCM).Scan(
		&internalID,
		&design.PublicID,
		&design.OwnerID,
		&design.Status,
		&design.BeadSizeMM,
		&design.WristCM,
	)
	if err != nil {
		return Design{}, err
	}
	if err := insertItems(ctx, tx, internalID, input.Items); err != nil {
		return Design{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Design{}, err
	}
	design.Items = append([]DesignItem(nil), input.Items...)
	return design, nil
}

func (r *SQLRepository) createWithIdempotency(ctx context.Context, ownerID int64, input DesignInput, request httpx.IdempotencyRequest) (Design, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Design{}, err
	}
	defer tx.Rollback(ctx)

	if err := httpx.LockIdempotencyKey(ctx, tx, request.UserID, request.Route, request.Key); err != nil {
		return Design{}, err
	}
	record, found, err := httpx.LookupIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key)
	if err != nil {
		return Design{}, err
	}
	if found {
		if err := httpx.ReplayOrConflict(record, request.RequestHash); err != nil {
			return Design{}, err
		}
		var design Design
		if err := httpx.DecodeEnvelopeData(record.ResponseBody, &design); err != nil {
			return Design{}, err
		}
		return design, nil
	}

	design, err := r.createInTx(ctx, tx, ownerID, input)
	if err != nil {
		return Design{}, err
	}
	responseBody, err := httpx.MarshalEnvelope(design, httpx.RequestID(ctx))
	if err != nil {
		return Design{}, err
	}
	if err := httpx.SaveIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key, httpx.IdempotencyRecord{
		RequestHash:  request.RequestHash,
		ResponseCode: http.StatusCreated,
		ResponseBody: responseBody,
	}); err != nil {
		return Design{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Design{}, err
	}
	return design, nil
}

func (r *SQLRepository) createInTx(ctx context.Context, tx pgx.Tx, ownerID int64, input DesignInput) (Design, error) {
	publicID, err := uuid.NewV7()
	if err != nil {
		return Design{}, err
	}
	var design Design
	var internalID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO designs (public_id, user_id, status, bead_size_mm, wrist_cm)
		VALUES ($1, $2, 'draft', $3, $4)
		RETURNING id, public_id, user_id, status::text, bead_size_mm::float8, wrist_cm::float8
	`, publicID, ownerID, input.BeadSizeMM, input.WristCM).Scan(
		&internalID,
		&design.PublicID,
		&design.OwnerID,
		&design.Status,
		&design.BeadSizeMM,
		&design.WristCM,
	)
	if err != nil {
		return Design{}, err
	}
	if err := insertItems(ctx, tx, internalID, input.Items); err != nil {
		return Design{}, err
	}
	design.Items = append([]DesignItem(nil), input.Items...)
	return design, nil
}

func (r *SQLRepository) List(ctx context.Context, ownerID int64, cursor *uuid.UUID, limit int) ([]Design, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, public_id, user_id, status::text, bead_size_mm::float8, wrist_cm::float8
		FROM designs
		WHERE user_id = $1 AND ($2::uuid IS NULL OR public_id > $2)
		ORDER BY public_id
		LIMIT $3
	`, ownerID, cursor, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	designs := make([]Design, 0, limit)
	for rows.Next() {
		var internalID int64
		var design Design
		if err := rows.Scan(
			&internalID,
			&design.PublicID,
			&design.OwnerID,
			&design.Status,
			&design.BeadSizeMM,
			&design.WristCM,
		); err != nil {
			return nil, err
		}
		items, err := r.items(ctx, internalID)
		if err != nil {
			return nil, err
		}
		design.Items = items
		designs = append(designs, design)
	}
	return designs, rows.Err()
}

func (r *SQLRepository) Get(ctx context.Context, ownerID int64, publicID uuid.UUID) (Design, error) {
	return r.get(ctx, ownerID, publicID)
}

func (r *SQLRepository) Update(ctx context.Context, ownerID int64, publicID uuid.UUID, input DesignInput) (Design, error) {
	if request, ok := httpx.IdempotencyRequestFromContext(ctx); ok {
		return r.updateWithIdempotency(ctx, ownerID, publicID, input, request)
	}
	return r.update(ctx, ownerID, publicID, input)
}

func (r *SQLRepository) update(ctx context.Context, ownerID int64, publicID uuid.UUID, input DesignInput) (Design, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Design{}, err
	}
	defer tx.Rollback(ctx)

	var internalID int64
	var design Design
	err = tx.QueryRow(ctx, `
		UPDATE designs
		SET status = 'saved', bead_size_mm = $1, wrist_cm = $2
		WHERE public_id = $3 AND user_id = $4
		RETURNING id, public_id, user_id, status::text, bead_size_mm::float8, wrist_cm::float8
	`, input.BeadSizeMM, input.WristCM, publicID, ownerID).Scan(
		&internalID,
		&design.PublicID,
		&design.OwnerID,
		&design.Status,
		&design.BeadSizeMM,
		&design.WristCM,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Design{}, ErrDesignNotFound
	}
	if err != nil {
		return Design{}, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM design_items WHERE design_id = $1`, internalID); err != nil {
		return Design{}, err
	}
	if err := insertItems(ctx, tx, internalID, input.Items); err != nil {
		return Design{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Design{}, err
	}
	design.Items = append([]DesignItem(nil), input.Items...)
	return design, nil
}

func (r *SQLRepository) updateWithIdempotency(ctx context.Context, ownerID int64, publicID uuid.UUID, input DesignInput, request httpx.IdempotencyRequest) (Design, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Design{}, err
	}
	defer tx.Rollback(ctx)

	if err := httpx.LockIdempotencyKey(ctx, tx, request.UserID, request.Route, request.Key); err != nil {
		return Design{}, err
	}
	record, found, err := httpx.LookupIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key)
	if err != nil {
		return Design{}, err
	}
	if found {
		if err := httpx.ReplayOrConflict(record, request.RequestHash); err != nil {
			return Design{}, err
		}
		var design Design
		if err := httpx.DecodeEnvelopeData(record.ResponseBody, &design); err != nil {
			return Design{}, err
		}
		return design, nil
	}

	design, err := r.updateInTx(ctx, tx, ownerID, publicID, input)
	if err != nil {
		return Design{}, err
	}
	responseBody, err := httpx.MarshalEnvelope(design, httpx.RequestID(ctx))
	if err != nil {
		return Design{}, err
	}
	if err := httpx.SaveIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key, httpx.IdempotencyRecord{
		RequestHash:  request.RequestHash,
		ResponseCode: http.StatusOK,
		ResponseBody: responseBody,
	}); err != nil {
		return Design{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Design{}, err
	}
	return design, nil
}

func (r *SQLRepository) updateInTx(ctx context.Context, tx pgx.Tx, ownerID int64, publicID uuid.UUID, input DesignInput) (Design, error) {
	var internalID int64
	var design Design
	err := tx.QueryRow(ctx, `
		UPDATE designs
		SET status = 'saved', bead_size_mm = $1, wrist_cm = $2
		WHERE public_id = $3 AND user_id = $4
		RETURNING id, public_id, user_id, status::text, bead_size_mm::float8, wrist_cm::float8
	`, input.BeadSizeMM, input.WristCM, publicID, ownerID).Scan(
		&internalID,
		&design.PublicID,
		&design.OwnerID,
		&design.Status,
		&design.BeadSizeMM,
		&design.WristCM,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Design{}, ErrDesignNotFound
	}
	if err != nil {
		return Design{}, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM design_items WHERE design_id = $1`, internalID); err != nil {
		return Design{}, err
	}
	if err := insertItems(ctx, tx, internalID, input.Items); err != nil {
		return Design{}, err
	}
	design.Items = append([]DesignItem(nil), input.Items...)
	return design, nil
}

func (r *SQLRepository) get(ctx context.Context, ownerID int64, publicID uuid.UUID) (Design, error) {
	var internalID int64
	var design Design
	err := r.pool.QueryRow(ctx, `
		SELECT id, public_id, user_id, status::text, bead_size_mm::float8, wrist_cm::float8
		FROM designs
		WHERE user_id = $1 AND public_id = $2
	`, ownerID, publicID).Scan(
		&internalID,
		&design.PublicID,
		&design.OwnerID,
		&design.Status,
		&design.BeadSizeMM,
		&design.WristCM,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Design{}, ErrDesignNotFound
	}
	if err != nil {
		return Design{}, err
	}
	items, err := r.items(ctx, internalID)
	if err != nil {
		return Design{}, err
	}
	design.Items = items
	return design, nil
}

func (r *SQLRepository) items(ctx context.Context, internalID int64) ([]DesignItem, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT s.public_id, di.position, di.bead_count
		FROM design_items di
		JOIN stones s ON s.id = di.stone_id
		WHERE di.design_id = $1
		ORDER BY di.position
	`, internalID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]DesignItem, 0, 3)
	for rows.Next() {
		var item DesignItem
		if err := rows.Scan(&item.StoneID, &item.Position, &item.BeadCount); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func insertItems(ctx context.Context, tx pgx.Tx, designID int64, items []DesignItem) error {
	for _, item := range items {
		tag, err := tx.Exec(ctx, `
			INSERT INTO design_items (design_id, stone_id, position, bead_count)
			SELECT $1, s.id, $3, $4
			FROM stones s
			WHERE s.public_id = $2 AND s.active
		`, designID, item.StoneID, item.Position, item.BeadCount)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrStoneUnavailable
		}
	}
	return nil
}
