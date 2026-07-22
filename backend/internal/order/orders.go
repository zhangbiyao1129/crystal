package order

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zhangxiuzi/crystal/backend/internal/auth"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/httpx"
)

var (
	ErrOrderNotFound = errors.New("order not found")
	ErrInvalidCursor = errors.New("invalid order cursor")
)

type OrderItemResponse struct {
	StoneSnapshot  json.RawMessage `json:"stone_snapshot"`
	Quantity       int             `json:"quantity"`
	UnitPriceCents int64           `json:"unit_price_cents"`
}

type ShipmentResponse struct {
	ID             uuid.UUID `json:"id"`
	OrderID        uuid.UUID `json:"order_id"`
	Carrier        string    `json:"carrier"`
	TrackingNumber string    `json:"tracking_number"`
	ShippedAt      time.Time `json:"shipped_at"`
}

type OrderResponse struct {
	ID                 uuid.UUID           `json:"id"`
	Status             OrderStatus         `json:"status"`
	Items              []OrderItemResponse `json:"items"`
	SubtotalCents      int64               `json:"subtotal_cents"`
	ShippingCents      int64               `json:"shipping_cents"`
	TaxCents           int64               `json:"tax_cents"`
	TotalCents         int64               `json:"total_cents"`
	Currency           string              `json:"currency"`
	Address            json.RawMessage     `json:"address"`
	NativeBuildID      *string             `json:"native_build_id"`
	NativePlatform     *string             `json:"native_platform"`
	NativeDeviceIDHash *string             `json:"native_device_id_sha256"`
	NativeIsPhysical   *bool               `json:"native_is_physical"`
	Shipment           *ShipmentResponse   `json:"shipment"`
	CreatedAt          time.Time           `json:"created_at"`
}

type OrderListResponse struct {
	Items      []OrderResponse `json:"items"`
	NextCursor *string         `json:"next_cursor"`
}

type OrderQueryOperations interface {
	GetOwned(context.Context, int64, uuid.UUID, *NativeAssociation) (OrderResponse, error)
	ListOwned(context.Context, int64, *uuid.UUID, *NativeAssociation) (OrderListResponse, error)
}

type AdminOrderActor struct {
	UserID int64
	Role   string
}

type AdminOrderQueryOperations interface {
	ListAdmin(context.Context, AdminOrderActor, *uuid.UUID, string) (OrderListResponse, error)
	GetAdmin(context.Context, AdminOrderActor, uuid.UUID) (OrderResponse, error)
}

type SQLOrderQueryService struct {
	pool *pgxpool.Pool
}

func NewSQLOrderQueryService(pool *pgxpool.Pool) *SQLOrderQueryService {
	return &SQLOrderQueryService{pool: pool}
}

func (s *SQLOrderQueryService) GetOwned(ctx context.Context, userID int64, orderID uuid.UUID, native *NativeAssociation) (OrderResponse, error) {
	if s == nil || s.pool == nil {
		return OrderResponse{}, ErrOrderNotFound
	}
	row, err := s.pool.Query(ctx, `
		SELECT o.id, o.public_id, o.status::text, o.subtotal_cents, o.shipping_cents,
		       o.tax_cents, o.total_cents, o.currency, o.address_snapshot,
		       o.native_build_id, o.native_platform, o.native_device_id_hash,
		       o.native_is_physical, o.created_at,
		       s.public_id, s.carrier, s.tracking_number, s.shipped_at
		FROM orders o
		LEFT JOIN shipments s ON s.order_id = o.id
		WHERE o.public_id = $1 AND o.user_id = $2
		  AND ($3::text IS NULL OR o.native_build_id = $3)
		  AND ($4::text IS NULL OR o.native_platform = $4)
		  AND ($5::text IS NULL OR o.native_device_id_hash = $5)
		  AND ($6::boolean IS NULL OR o.native_is_physical = $6)
	`, orderID, userID, nativeString(native, func(v NativeAssociation) string { return v.BuildID }),
		nativeString(native, func(v NativeAssociation) string { return v.Platform }),
		nativeString(native, func(v NativeAssociation) string { return v.DeviceIDHash }),
		nativeBool(native))
	if err != nil {
		return OrderResponse{}, err
	}
	defer row.Close()
	if !row.Next() {
		if native != nil {
			return OrderResponse{}, ErrNativeAssociationForbidden
		}
		return OrderResponse{}, ErrOrderNotFound
	}
	order, internalID, err := scanOrder(row)
	if err != nil {
		return OrderResponse{}, err
	}
	if err := row.Err(); err != nil {
		return OrderResponse{}, err
	}
	if err := s.loadItems(ctx, internalID, &order); err != nil {
		return OrderResponse{}, err
	}
	return order, nil
}

func (s *SQLOrderQueryService) ListOwned(ctx context.Context, userID int64, cursor *uuid.UUID, native *NativeAssociation) (OrderListResponse, error) {
	if s == nil || s.pool == nil {
		return OrderListResponse{}, ErrOrderNotFound
	}
	const pageSize = 20
	rows, err := s.pool.Query(ctx, `
		SELECT o.id, o.public_id, o.status::text, o.subtotal_cents, o.shipping_cents,
		       o.tax_cents, o.total_cents, o.currency, o.address_snapshot,
		       o.native_build_id, o.native_platform, o.native_device_id_hash,
		       o.native_is_physical, o.created_at,
		       s.public_id, s.carrier, s.tracking_number, s.shipped_at
		FROM orders o
		LEFT JOIN shipments s ON s.order_id = o.id
		WHERE o.user_id = $1
		  AND ($2::uuid IS NULL OR o.public_id < $2)
		  AND ($3::text IS NULL OR o.native_build_id = $3)
		  AND ($4::text IS NULL OR o.native_platform = $4)
		  AND ($5::text IS NULL OR o.native_device_id_hash = $5)
		  AND ($6::boolean IS NULL OR o.native_is_physical = $6)
		ORDER BY o.public_id DESC
		LIMIT $7
	`, userID, cursor, nativeString(native, func(v NativeAssociation) string { return v.BuildID }),
		nativeString(native, func(v NativeAssociation) string { return v.Platform }),
		nativeString(native, func(v NativeAssociation) string { return v.DeviceIDHash }),
		nativeBool(native), pageSize+1)
	if err != nil {
		return OrderListResponse{}, err
	}
	defer rows.Close()
	orders := make([]OrderResponse, 0, pageSize)
	ids := make([]int64, 0, pageSize)
	for rows.Next() {
		order, internalID, err := scanOrder(rows)
		if err != nil {
			return OrderListResponse{}, err
		}
		orders = append(orders, order)
		ids = append(ids, internalID)
		if len(orders) == pageSize {
			break
		}
	}
	if err := rows.Err(); err != nil {
		return OrderListResponse{}, err
	}
	for index := range orders {
		if err := s.loadItems(ctx, ids[index], &orders[index]); err != nil {
			return OrderListResponse{}, err
		}
	}
	response := OrderListResponse{Items: orders}
	if len(orders) == pageSize {
		cursor := orders[len(orders)-1].ID.String()
		response.NextCursor = &cursor
	}
	return response, nil
}

func (s *SQLOrderQueryService) ListAdmin(
	ctx context.Context,
	actor AdminOrderActor,
	cursor *uuid.UUID,
	status string,
) (OrderListResponse, error) {
	if actor.Role != "admin" {
		return OrderListResponse{}, ErrAdminRoleRequired
	}
	if s == nil || s.pool == nil {
		return OrderListResponse{}, ErrOrderNotFound
	}
	const pageSize = 20
	var statusFilter any
	if status != "" {
		statusFilter = status
	}
	rows, err := s.pool.Query(ctx, `
		SELECT o.id, o.public_id, o.status::text, o.subtotal_cents, o.shipping_cents,
		       o.tax_cents, o.total_cents, o.currency, o.address_snapshot,
		       o.native_build_id, o.native_platform, o.native_device_id_hash,
		       o.native_is_physical, o.created_at,
		       s.public_id, s.carrier, s.tracking_number, s.shipped_at
		FROM orders o
		LEFT JOIN shipments s ON s.order_id = o.id
		WHERE ($1::uuid IS NULL OR o.public_id < $1)
		  AND ($2::order_status IS NULL OR o.status = $2)
		ORDER BY o.public_id DESC
		LIMIT $3
	`, cursor, statusFilter, pageSize+1)
	if err != nil {
		return OrderListResponse{}, err
	}
	defer rows.Close()

	orders := make([]OrderResponse, 0, pageSize)
	ids := make([]int64, 0, pageSize)
	for rows.Next() {
		item, internalID, err := scanOrder(rows)
		if err != nil {
			return OrderListResponse{}, err
		}
		orders = append(orders, item)
		ids = append(ids, internalID)
		if len(orders) == pageSize {
			break
		}
	}
	if err := rows.Err(); err != nil {
		return OrderListResponse{}, err
	}
	for index := range orders {
		if err := s.loadItems(ctx, ids[index], &orders[index]); err != nil {
			return OrderListResponse{}, err
		}
	}
	response := OrderListResponse{Items: orders}
	if len(orders) == pageSize {
		next := orders[len(orders)-1].ID.String()
		response.NextCursor = &next
	}
	return response, nil
}

func (s *SQLOrderQueryService) GetAdmin(
	ctx context.Context,
	actor AdminOrderActor,
	orderID uuid.UUID,
) (OrderResponse, error) {
	if actor.Role != "admin" {
		return OrderResponse{}, ErrAdminRoleRequired
	}
	if s == nil || s.pool == nil {
		return OrderResponse{}, ErrOrderNotFound
	}
	rows, err := s.pool.Query(ctx, `
		SELECT o.id, o.public_id, o.status::text, o.subtotal_cents, o.shipping_cents,
		       o.tax_cents, o.total_cents, o.currency, o.address_snapshot,
		       o.native_build_id, o.native_platform, o.native_device_id_hash,
		       o.native_is_physical, o.created_at,
		       s.public_id, s.carrier, s.tracking_number, s.shipped_at
		FROM orders o
		LEFT JOIN shipments s ON s.order_id = o.id
		WHERE o.public_id = $1
	`, orderID)
	if err != nil {
		return OrderResponse{}, err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return OrderResponse{}, err
		}
		return OrderResponse{}, ErrOrderNotFound
	}
	result, internalID, err := scanOrder(rows)
	if err != nil {
		return OrderResponse{}, err
	}
	if err := rows.Err(); err != nil {
		return OrderResponse{}, err
	}
	if err := s.loadItems(ctx, internalID, &result); err != nil {
		return OrderResponse{}, err
	}
	return result, nil
}

func (s *SQLOrderQueryService) loadItems(ctx context.Context, orderID int64, order *OrderResponse) error {
	rows, err := s.pool.Query(ctx, `
		SELECT stone_snapshot, quantity, unit_price_cents
		FROM order_items
		WHERE order_id = $1
		ORDER BY id
	`, orderID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var item OrderItemResponse
		if err := rows.Scan(&item.StoneSnapshot, &item.Quantity, &item.UnitPriceCents); err != nil {
			return err
		}
		order.Items = append(order.Items, item)
	}
	return rows.Err()
}

func scanOrder(row interface {
	Next() bool
	Scan(...any) error
}) (OrderResponse, int64, error) {
	var internalID int64
	var order OrderResponse
	var status string
	var address []byte
	var shipmentID *uuid.UUID
	var shipmentCarrier, shipmentTracking *string
	var shippedAt *time.Time
	if err := row.Scan(
		&internalID, &order.ID, &status, &order.SubtotalCents, &order.ShippingCents,
		&order.TaxCents, &order.TotalCents, &order.Currency, &address,
		&order.NativeBuildID, &order.NativePlatform, &order.NativeDeviceIDHash,
		&order.NativeIsPhysical, &order.CreatedAt,
		&shipmentID, &shipmentCarrier, &shipmentTracking, &shippedAt,
	); err != nil {
		return OrderResponse{}, 0, err
	}
	order.Status = OrderStatus(status)
	order.Address = append(json.RawMessage(nil), address...)
	if shipmentID != nil {
		order.Shipment = &ShipmentResponse{
			ID: *shipmentID, OrderID: order.ID, Carrier: derefString(shipmentCarrier),
			TrackingNumber: derefString(shipmentTracking), ShippedAt: derefTime(shippedAt),
		}
	}
	return order, internalID, nil
}

func nativeString(native *NativeAssociation, pick func(NativeAssociation) string) any {
	if native == nil {
		return nil
	}
	return pick(*native)
}

func nativeBool(native *NativeAssociation) any {
	if native == nil {
		return nil
	}
	return native.Physical
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func derefTime(value *time.Time) time.Time {
	if value == nil {
		return time.Time{}
	}
	return *value
}

type OrderHandler struct {
	service OrderQueryOperations
}

func OrderRoutes(service OrderQueryOperations) httpx.RouterOption {
	handler := &OrderHandler{service: service}
	return func(router *chi.Mux) {
		router.Get("/orders", handler.List)
		router.Get("/orders/{id}", handler.Get)
	}
}

type AdminOrderHandler struct {
	service AdminOrderQueryOperations
}

func AdminOrderRoutes(service AdminOrderQueryOperations) httpx.RouterOption {
	handler := &AdminOrderHandler{service: service}
	return func(router *chi.Mux) {
		router.Get("/admin/orders", handler.List)
		router.Get("/admin/orders/{id}", handler.Get)
	}
}

func (h *AdminOrderHandler) List(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok || user == nil {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	cursor, err := parseOrderCursor(r.URL.Query().Get("cursor"))
	if err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_CURSOR", "invalid order cursor")
		return
	}
	status := r.URL.Query().Get("status")
	if status != "" && !validOrderStatus(OrderStatus(status)) {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid order status")
		return
	}
	result, err := h.service.ListAdmin(r.Context(), AdminOrderActor{
		UserID: user.ID,
		Role:   user.Role,
	}, cursor, status)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, result)
}

func (h *AdminOrderHandler) Get(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok || user == nil {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	orderID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil || orderID.Version() != 7 {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid order id")
		return
	}
	result, err := h.service.GetAdmin(r.Context(), AdminOrderActor{
		UserID: user.ID,
		Role:   user.Role,
	}, orderID)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, result)
}

func (h *AdminOrderHandler) writeServiceError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrAdminRoleRequired):
		httpx.WriteErrorCode(w, r, http.StatusForbidden, "FORBIDDEN", "admin role required")
	case errors.Is(err, ErrOrderNotFound):
		httpx.WriteErrorCode(w, r, http.StatusNotFound, "NOT_FOUND", "order not found")
	default:
		httpx.WriteErrorCode(w, r, http.StatusInternalServerError, "INTERNAL", "orders unavailable")
	}
}

func (h *OrderHandler) List(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	cursor, err := parseOrderCursor(r.URL.Query().Get("cursor"))
	if err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_CURSOR", "invalid order cursor")
		return
	}
	native, err := nativeReadAssociationFromHeaders(r)
	if err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid native association")
		return
	}
	result, err := h.service.ListOwned(r.Context(), user.ID, cursor, native)
	if err != nil {
		httpx.WriteErrorCode(w, r, http.StatusInternalServerError, "INTERNAL", "orders unavailable")
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, result)
}

func (h *OrderHandler) Get(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	orderID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil || orderID.Version() != 7 {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid order id")
		return
	}
	native, err := nativeReadAssociationFromHeaders(r)
	if err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid native association")
		return
	}
	result, err := h.service.GetOwned(r.Context(), user.ID, orderID, native)
	if errors.Is(err, ErrNativeAssociationForbidden) {
		httpx.WriteErrorCode(w, r, http.StatusForbidden, "FORBIDDEN", "native association rejected")
		return
	}
	if errors.Is(err, ErrOrderNotFound) {
		httpx.WriteErrorCode(w, r, http.StatusNotFound, "NOT_FOUND", "order not found")
		return
	}
	if err != nil {
		httpx.WriteErrorCode(w, r, http.StatusInternalServerError, "INTERNAL", "order unavailable")
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, result)
}

func parseOrderCursor(value string) (*uuid.UUID, error) {
	if value == "" {
		return nil, nil
	}
	id, err := uuid.Parse(value)
	if err != nil || id.Version() != 7 {
		return nil, ErrInvalidCursor
	}
	return &id, nil
}

func validOrderStatus(status OrderStatus) bool {
	switch status {
	case OrderPendingPayment, OrderPaid, OrderInProduction, OrderShipped,
		OrderDelivered, OrderCancelled, OrderRefunded:
		return true
	default:
		return false
	}
}
