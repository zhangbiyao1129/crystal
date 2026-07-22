package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zhangxiuzi/crystal/backend/internal/notification"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/httpx"
)

var (
	ErrCatalogAdminRoleRequired = errors.New("catalog admin role required")
	ErrInvalidStoneInput        = errors.New("invalid stone input")
	ErrImageFileNotReady        = errors.New("image file is not ready or not owned")
	ErrInvalidInventory         = errors.New("invalid inventory adjustment")
	ErrInventoryNotFound        = errors.New("inventory not found")
)

type AdminActor struct {
	UserID int64
	Role   string
}

type StoneInput struct {
	SKU            string    `json:"sku"`
	Name           string    `json:"name"`
	InventoryMode  string    `json:"inventory_mode"`
	UnitPriceCents int64     `json:"unit_price_cents"`
	Active         bool      `json:"active"`
	ImageFileID    uuid.UUID `json:"image_file_id"`
}

type StoneListResponse struct {
	Items      []Stone `json:"items"`
	NextCursor *string `json:"next_cursor"`
}

type Inventory struct {
	StoneID   uuid.UUID `json:"stone_id"`
	OnHand    int       `json:"on_hand"`
	Reserved  int       `json:"reserved"`
	Available int       `json:"available"`
}

type SQLAdminService struct {
	pool *pgxpool.Pool
}

func NewSQLAdminService(pool *pgxpool.Pool) *SQLAdminService {
	return &SQLAdminService{pool: pool}
}

func (s *SQLAdminService) CreateStone(ctx context.Context, actor AdminActor, input StoneInput) (Stone, error) {
	if err := validateCatalogAdmin(actor, input); err != nil {
		return Stone{}, err
	}
	if s == nil || s.pool == nil {
		return Stone{}, ErrStoneNotFound
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Stone{}, err
	}
	defer tx.Rollback(ctx)

	request, hasIdempotency := httpx.IdempotencyRequestFromContext(ctx)
	if result, found, err := lookupStoneIdempotency(ctx, tx, request, hasIdempotency); err != nil {
		return Stone{}, err
	} else if found {
		return result, nil
	}

	if err := verifyOwnedUpload(ctx, tx, actor.UserID, input.ImageFileID); err != nil {
		return Stone{}, err
	}
	stoneID, publicID, err := insertStone(ctx, tx, input)
	if err != nil {
		return Stone{}, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO stone_prices (stone_id, currency, unit_price_cents, active_from)
		VALUES ($1, 'USD', $2, now())
	`, stoneID, input.UnitPriceCents); err != nil {
		return Stone{}, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO inventory (stone_id, on_hand)
		VALUES ($1, 0)
	`, stoneID); err != nil {
		return Stone{}, err
	}
	if err := writeStoneAuditAndOutbox(ctx, tx, actor.UserID, "stone.created", publicID, nil, input); err != nil {
		return Stone{}, err
	}
	result := Stone{
		PublicID: publicID, SKU: input.SKU, Name: input.Name, Active: input.Active,
		InventoryMode: input.InventoryMode, Currency: "USD", UnitPriceCents: input.UnitPriceCents,
	}
	if err := saveStoneIdempotency(ctx, tx, request, hasIdempotency, result, http.StatusCreated); err != nil {
		return Stone{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Stone{}, err
	}
	return result, nil
}

func (s *SQLAdminService) UpdateStone(ctx context.Context, actor AdminActor, publicID uuid.UUID, input StoneInput) (Stone, error) {
	if err := validateCatalogAdmin(actor, input); err != nil {
		return Stone{}, err
	}
	if s == nil || s.pool == nil {
		return Stone{}, ErrStoneNotFound
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Stone{}, err
	}
	defer tx.Rollback(ctx)

	request, hasIdempotency := httpx.IdempotencyRequestFromContext(ctx)
	if result, found, err := lookupStoneIdempotency(ctx, tx, request, hasIdempotency); err != nil {
		return Stone{}, err
	} else if found {
		return result, nil
	}

	var stoneID int64
	if err := tx.QueryRow(ctx, `
		SELECT id FROM stones WHERE public_id = $1 FOR UPDATE
	`, publicID).Scan(&stoneID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Stone{}, ErrStoneNotFound
		}
		return Stone{}, err
	}
	if err := verifyOwnedUpload(ctx, tx, actor.UserID, input.ImageFileID); err != nil {
		return Stone{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE stones
		SET sku = $2, name = $3, inventory_mode = $4, active = $5, image_file_id = (
			SELECT id FROM uploaded_files WHERE public_id = $6
		), updated_at = now()
		WHERE id = $1
	`, stoneID, input.SKU, input.Name, input.InventoryMode, input.Active, input.ImageFileID); err != nil {
		return Stone{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE stone_prices
		SET active_to = now()
		WHERE stone_id = $1 AND currency = 'USD' AND active_to IS NULL
	`, stoneID); err != nil {
		return Stone{}, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO stone_prices (stone_id, currency, unit_price_cents, active_from)
		VALUES ($1, 'USD', $2, now())
	`, stoneID, input.UnitPriceCents); err != nil {
		return Stone{}, err
	}
	if err := writeStoneAuditAndOutbox(ctx, tx, actor.UserID, "stone.updated", publicID, map[string]string{"stone_public_id": publicID.String()}, input); err != nil {
		return Stone{}, err
	}
	result := Stone{
		PublicID: publicID, SKU: input.SKU, Name: input.Name, Active: input.Active,
		InventoryMode: input.InventoryMode, Currency: "USD", UnitPriceCents: input.UnitPriceCents,
	}
	if err := saveStoneIdempotency(ctx, tx, request, hasIdempotency, result, http.StatusOK); err != nil {
		return Stone{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Stone{}, err
	}
	return result, nil
}

func (s *SQLAdminService) ListAdminStones(
	ctx context.Context,
	actor AdminActor,
	cursor *uuid.UUID,
	limit int,
) (StoneListResponse, error) {
	if actor.Role != "admin" {
		return StoneListResponse{}, ErrCatalogAdminRoleRequired
	}
	if s == nil || s.pool == nil {
		return StoneListResponse{}, ErrStoneNotFound
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `
		SELECT s.public_id, s.sku, s.name, s.active, s.inventory_mode::text,
		       p.currency, p.unit_price_cents
		FROM stones s
		JOIN stone_prices p ON p.stone_id = s.id AND p.active_to IS NULL
		WHERE ($1::uuid IS NULL OR s.public_id > $1)
		ORDER BY s.public_id
		LIMIT $2
	`, cursor, limit+1)
	if err != nil {
		return StoneListResponse{}, err
	}
	defer rows.Close()
	items := make([]Stone, 0, limit)
	for rows.Next() {
		var item Stone
		if err := rows.Scan(
			&item.PublicID, &item.SKU, &item.Name, &item.Active,
			&item.InventoryMode, &item.Currency, &item.UnitPriceCents,
		); err != nil {
			return StoneListResponse{}, err
		}
		items = append(items, item)
		if len(items) == limit {
			break
		}
	}
	if err := rows.Err(); err != nil {
		return StoneListResponse{}, err
	}
	result := StoneListResponse{Items: items}
	if len(items) == limit {
		next := items[len(items)-1].PublicID.String()
		result.NextCursor = &next
	}
	return result, nil
}

func (s *SQLAdminService) AdjustInventory(
	ctx context.Context,
	actor AdminActor,
	stoneID uuid.UUID,
	onHand int,
	reason string,
) (Inventory, error) {
	if actor.Role != "admin" {
		return Inventory{}, ErrCatalogAdminRoleRequired
	}
	reason = strings.TrimSpace(reason)
	if actor.UserID <= 0 || onHand < 0 || reason == "" {
		return Inventory{}, ErrInvalidInventory
	}
	if s == nil || s.pool == nil {
		return Inventory{}, ErrInventoryNotFound
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Inventory{}, err
	}
	defer tx.Rollback(ctx)

	request, hasIdempotency := httpx.IdempotencyRequestFromContext(ctx)
	if result, found, err := lookupInventoryIdempotency(ctx, tx, request, hasIdempotency); err != nil {
		return Inventory{}, err
	} else if found {
		return result, nil
	}

	var internalStoneID int64
	var previousOnHand, reserved int
	if err := tx.QueryRow(ctx, `
		SELECT s.id, i.on_hand, i.reserved
		FROM stones s
		JOIN inventory i ON i.stone_id = s.id
		WHERE s.public_id = $1
		FOR UPDATE
	`, stoneID).Scan(&internalStoneID, &previousOnHand, &reserved); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Inventory{}, ErrInventoryNotFound
		}
		return Inventory{}, err
	}
	if onHand < reserved {
		return Inventory{}, ErrInvalidInventory
	}
	if _, err := tx.Exec(ctx, `
		UPDATE inventory
		SET on_hand = $2, version = version + 1
		WHERE stone_id = $1
	`, internalStoneID, onHand); err != nil {
		return Inventory{}, err
	}

	before, err := json.Marshal(map[string]int{
		"on_hand": previousOnHand, "reserved": reserved, "available": previousOnHand - reserved,
	})
	if err != nil {
		return Inventory{}, err
	}
	after, err := json.Marshal(map[string]any{
		"on_hand": onHand, "reserved": reserved, "available": onHand - reserved, "reason": reason,
	})
	if err != nil {
		return Inventory{}, err
	}
	auditID, err := uuid.NewV7()
	if err != nil {
		return Inventory{}, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_logs (public_id, actor_user_id, action, target_type, target_public_id, before, after)
		VALUES ($1, $2, 'inventory.adjusted', 'stone', $3, $4, $5)
	`, auditID, actor.UserID, stoneID, before, after); err != nil {
		return Inventory{}, err
	}
	if err := notification.EnqueueTx(ctx, tx, "catalog.inventory_adjusted", map[string]string{
		"stone_id": stoneID.String(),
	}); err != nil {
		return Inventory{}, err
	}

	result := Inventory{
		StoneID: stoneID, OnHand: onHand, Reserved: reserved, Available: onHand - reserved,
	}
	if err := saveInventoryIdempotency(ctx, tx, request, hasIdempotency, result); err != nil {
		return Inventory{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Inventory{}, err
	}
	return result, nil
}

func validateCatalogAdmin(actor AdminActor, input StoneInput) error {
	if actor.Role != "admin" {
		return ErrCatalogAdminRoleRequired
	}
	if actor.UserID <= 0 || strings.TrimSpace(input.SKU) == "" || strings.TrimSpace(input.Name) == "" ||
		(input.InventoryMode != "finite" && input.InventoryMode != "unlimited") ||
		input.UnitPriceCents < 0 || input.ImageFileID == uuid.Nil {
		return ErrInvalidStoneInput
	}
	return nil
}

func verifyOwnedUpload(ctx context.Context, tx pgx.Tx, userID int64, publicID uuid.UUID) error {
	var exists bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM uploaded_files
			WHERE public_id = $1 AND user_id = $2 AND status = 'uploaded' AND uploaded_at IS NOT NULL
		)
	`, publicID, userID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrImageFileNotReady
	}
	return nil
}

func insertStone(ctx context.Context, tx pgx.Tx, input StoneInput) (int64, uuid.UUID, error) {
	publicID, err := uuid.NewV7()
	if err != nil {
		return 0, uuid.Nil, err
	}
	var stoneID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO stones (public_id, sku, name, active, inventory_mode, image_file_id)
		VALUES ($1, $2, $3, $4, $5, (SELECT id FROM uploaded_files WHERE public_id = $6))
		RETURNING id
	`, publicID, input.SKU, input.Name, input.Active, input.InventoryMode, input.ImageFileID).Scan(&stoneID); err != nil {
		return 0, uuid.Nil, err
	}
	return stoneID, publicID, nil
}

func writeStoneAuditAndOutbox(ctx context.Context, tx pgx.Tx, actorID int64, action string, publicID uuid.UUID, before map[string]string, input StoneInput) error {
	after, err := json.Marshal(map[string]any{
		"active":           input.Active,
		"inventory_mode":   input.InventoryMode,
		"name":             input.Name,
		"sku":              input.SKU,
		"stone_public_id":  publicID.String(),
		"unit_price_cents": input.UnitPriceCents,
	})
	if err != nil {
		return err
	}
	var beforeJSON []byte
	if before != nil {
		beforeJSON, err = json.Marshal(before)
		if err != nil {
			return err
		}
	}
	auditID, err := uuid.NewV7()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_logs (public_id, actor_user_id, action, target_type, target_public_id, before, after)
		VALUES ($1, $2, $3, 'stone', $4, $5, $6)
	`, auditID, actorID, action, publicID, beforeJSON, after); err != nil {
		return err
	}
	return notification.EnqueueTx(ctx, tx, "catalog.stone_changed", map[string]string{
		"stone_id": publicID.String(),
		"action":   action,
	})
}

func lookupStoneIdempotency(ctx context.Context, tx pgx.Tx, request httpx.IdempotencyRequest, enabled bool) (Stone, bool, error) {
	if !enabled {
		return Stone{}, false, nil
	}
	if err := httpx.LockIdempotencyKey(ctx, tx, request.UserID, request.Route, request.Key); err != nil {
		return Stone{}, false, err
	}
	record, found, err := httpx.LookupIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key)
	if err != nil || !found {
		return Stone{}, found, err
	}
	if err := httpx.ReplayOrConflict(record, request.RequestHash); err != nil {
		return Stone{}, false, err
	}
	var result Stone
	if err := httpx.DecodeEnvelopeData(record.ResponseBody, &result); err != nil {
		return Stone{}, false, err
	}
	return result, true, nil
}

func saveStoneIdempotency(ctx context.Context, tx pgx.Tx, request httpx.IdempotencyRequest, enabled bool, result Stone, status int) error {
	if !enabled {
		return nil
	}
	responseBody, err := httpx.MarshalEnvelope(result, httpx.RequestID(ctx))
	if err != nil {
		return err
	}
	return httpx.SaveIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key, httpx.IdempotencyRecord{
		RequestHash: request.RequestHash, ResponseCode: status, ResponseBody: responseBody,
	})
}

func lookupInventoryIdempotency(ctx context.Context, tx pgx.Tx, request httpx.IdempotencyRequest, enabled bool) (Inventory, bool, error) {
	if !enabled {
		return Inventory{}, false, nil
	}
	if err := httpx.LockIdempotencyKey(ctx, tx, request.UserID, request.Route, request.Key); err != nil {
		return Inventory{}, false, err
	}
	record, found, err := httpx.LookupIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key)
	if err != nil || !found {
		return Inventory{}, found, err
	}
	if err := httpx.ReplayOrConflict(record, request.RequestHash); err != nil {
		return Inventory{}, false, err
	}
	var result Inventory
	if err := httpx.DecodeEnvelopeData(record.ResponseBody, &result); err != nil {
		return Inventory{}, false, err
	}
	return result, true, nil
}

func saveInventoryIdempotency(ctx context.Context, tx pgx.Tx, request httpx.IdempotencyRequest, enabled bool, result Inventory) error {
	if !enabled {
		return nil
	}
	responseBody, err := httpx.MarshalEnvelope(result, httpx.RequestID(ctx))
	if err != nil {
		return err
	}
	return httpx.SaveIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key, httpx.IdempotencyRecord{
		RequestHash: request.RequestHash, ResponseCode: http.StatusOK, ResponseBody: responseBody,
	})
}
