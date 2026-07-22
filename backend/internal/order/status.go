package order

import "errors"

var ErrInvalidAdminTransition = errors.New("invalid admin order transition")

// ValidateAdminTransition limits manual fulfillment changes to the explicit
// workflow edges that do not perform payment or refund side effects.
func ValidateAdminTransition(from, to OrderStatus) error {
	switch {
	case from == OrderPaid && to == OrderInProduction:
		return nil
	case from == OrderShipped && to == OrderDelivered:
		return nil
	default:
		return ErrInvalidAdminTransition
	}
}
