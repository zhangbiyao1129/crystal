package fulfillment

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/httpx"
)

var (
	ErrForbidden    = errors.New("forbidden")
	ErrInvalidState = errors.New("invalid fulfillment state")
)

type Role string

const (
	RoleCustomer Role = "customer"
	RoleOperator Role = "operator"
	RoleAdmin    Role = "admin"
)

type OrderStatus string

const (
	StatusPaid         OrderStatus = "paid"
	StatusInProduction OrderStatus = "in_production"
	StatusShipped      OrderStatus = "shipped"
	StatusDelivered    OrderStatus = "delivered"
)

type Actor struct {
	UserID int64
	Role   Role
}

type Shipment struct {
	ID             string    `json:"id"`
	OrderID        string    `json:"order_id"`
	Carrier        string    `json:"carrier"`
	TrackingNumber string    `json:"tracking_number"`
	ShippedAt      time.Time `json:"shipped_at"`
}

type ownedOrder struct {
	userID   int64
	status   OrderStatus
	shipment *Shipment
}

type Service struct {
	mu     sync.Mutex
	orders map[string]*ownedOrder
	nextID int
}

type Operations interface {
	CreateShipment(context.Context, Actor, string, string, string) (Shipment, error)
	GetShipment(context.Context, int64, string) (Shipment, error)
}

func NewService() *Service {
	return &Service{orders: make(map[string]*ownedOrder)}
}

func (s *Service) RegisterOrder(orderID string, userID int64, status OrderStatus) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.orders[orderID] = &ownedOrder{userID: userID, status: status}
}

func (s *Service) CreateShipment(_ context.Context, actor Actor, orderID, carrier, trackingNumber string) (Shipment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	order := s.orders[orderID]
	if order == nil {
		return Shipment{}, ErrForbidden
	}
	if actor.Role != RoleOperator && actor.Role != RoleAdmin {
		return Shipment{}, ErrForbidden
	}
	if order.status != StatusInProduction || order.shipment != nil || carrier == "" || trackingNumber == "" {
		return Shipment{}, ErrInvalidState
	}
	s.nextID++
	shipment := &Shipment{
		ID:             fmt.Sprintf("shipment-%d", s.nextID),
		OrderID:        orderID,
		Carrier:        carrier,
		TrackingNumber: trackingNumber,
		ShippedAt:      time.Now(),
	}
	order.shipment = shipment
	order.status = StatusShipped
	return *shipment, nil
}

func (s *Service) GetShipment(_ context.Context, userID int64, orderID string) (Shipment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	order := s.orders[orderID]
	if order == nil || order.userID != userID || order.shipment == nil {
		return Shipment{}, ErrForbidden
	}
	return *order.shipment, nil
}

type SQLService struct {
	pool *pgxpool.Pool
}

func NewSQLService(pool *pgxpool.Pool) *SQLService {
	return &SQLService{pool: pool}
}

func (s *SQLService) CreateShipment(ctx context.Context, actor Actor, orderID, carrier, trackingNumber string) (Shipment, error) {
	if actor.Role != RoleOperator && actor.Role != RoleAdmin {
		return Shipment{}, ErrForbidden
	}
	publicID, err := uuid.NewV7()
	if err != nil {
		return Shipment{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Shipment{}, err
	}
	defer tx.Rollback(ctx)

	request, hasIdempotency := httpx.IdempotencyRequestFromContext(ctx)
	if hasIdempotency {
		if err := httpx.LockIdempotencyKey(ctx, tx, request.UserID, request.Route, request.Key); err != nil {
			return Shipment{}, err
		}
		record, found, err := httpx.LookupIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key)
		if err != nil {
			return Shipment{}, err
		}
		if found {
			if err := httpx.ReplayOrConflict(record, request.RequestHash); err != nil {
				return Shipment{}, err
			}
			var shipment Shipment
			if err := httpx.DecodeEnvelopeData(record.ResponseBody, &shipment); err != nil {
				return Shipment{}, err
			}
			return shipment, nil
		}
	}

	var internalOrderID int64
	var status string
	err = tx.QueryRow(ctx, `
		SELECT id, status::text
		FROM orders
		WHERE public_id = $1
		FOR UPDATE
	`, orderID).Scan(&internalOrderID, &status)
	if err != nil {
		return Shipment{}, err
	}
	if status != string(StatusInProduction) || carrier == "" || trackingNumber == "" {
		return Shipment{}, ErrInvalidState
	}
	var shipment Shipment
	err = tx.QueryRow(ctx, `
		INSERT INTO shipments (public_id, order_id, carrier, tracking_number, shipped_at)
		VALUES ($1, $2, $3, $4, now())
		RETURNING public_id, carrier, tracking_number, shipped_at
	`, publicID, internalOrderID, carrier, trackingNumber).Scan(
		&shipment.ID, &shipment.Carrier, &shipment.TrackingNumber, &shipment.ShippedAt,
	)
	if err != nil {
		return Shipment{}, err
	}
	shipment.OrderID = orderID
	if _, err := tx.Exec(ctx, `
		UPDATE orders
		SET status = 'shipped', updated_at = now()
		WHERE id = $1 AND status = 'in_production'
	`, internalOrderID); err != nil {
		return Shipment{}, err
	}
	if hasIdempotency {
		responseBody, err := httpx.MarshalEnvelope(shipment, httpx.RequestID(ctx))
		if err != nil {
			return Shipment{}, err
		}
		if err := httpx.SaveIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key, httpx.IdempotencyRecord{
			RequestHash:  request.RequestHash,
			ResponseCode: http.StatusCreated,
			ResponseBody: responseBody,
		}); err != nil {
			return Shipment{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Shipment{}, err
	}
	return shipment, nil
}

func (s *SQLService) GetShipment(ctx context.Context, userID int64, orderID string) (Shipment, error) {
	var shipment Shipment
	err := s.pool.QueryRow(ctx, `
		SELECT s.public_id, o.public_id, s.carrier, s.tracking_number, s.shipped_at
		FROM shipments s
		JOIN orders o ON o.id = s.order_id
		WHERE o.public_id = $1 AND o.user_id = $2
	`, orderID, userID).Scan(
		&shipment.ID, &shipment.OrderID, &shipment.Carrier, &shipment.TrackingNumber, &shipment.ShippedAt,
	)
	if err != nil {
		return Shipment{}, ErrForbidden
	}
	return shipment, nil
}
