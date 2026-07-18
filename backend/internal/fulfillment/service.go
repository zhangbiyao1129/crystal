package fulfillment

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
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
