package cart

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

const cartOwnerID = int64(7)

type fakeRepository struct {
	ownerID int64
	cart    Cart
}

func (f *fakeRepository) Get(_ context.Context, ownerID int64) (Cart, error) {
	if ownerID != f.ownerID {
		return Cart{}, ErrCartNotFound
	}
	return f.cart, nil
}

func (f *fakeRepository) Replace(_ context.Context, ownerID int64, quoteIDs []uuid.UUID) (Cart, error) {
	if ownerID != f.ownerID {
		return Cart{}, ErrCartNotFound
	}
	f.cart.Items = make([]CartItem, 0, len(quoteIDs))
	for _, quoteID := range quoteIDs {
		f.cart.Items = append(f.cart.Items, CartItem{QuoteID: quoteID, Quantity: 1})
	}
	return f.cart, nil
}

func TestCartOwnership(t *testing.T) {
	service := NewService(&fakeRepository{
		ownerID: cartOwnerID,
		cart:    Cart{PublicID: uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abc")},
	})
	quoteID := uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abd")

	if _, err := service.Get(context.Background(), cartOwnerID+1); !errors.Is(err, ErrCartNotFound) {
		t.Fatalf("cross-user read error = %v, want ErrCartNotFound", err)
	}
	if _, err := service.Replace(context.Background(), cartOwnerID+1, []uuid.UUID{quoteID}); !errors.Is(err, ErrCartNotFound) {
		t.Fatalf("cross-user replace error = %v, want ErrCartNotFound", err)
	}
}

func TestReplaceCartWithMultipleQuotes(t *testing.T) {
	service := NewService(&fakeRepository{
		ownerID: cartOwnerID,
		cart:    Cart{PublicID: uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abc")},
	})
	quoteIDs := []uuid.UUID{
		uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abd"),
		uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abe"),
	}

	replaced, err := service.Replace(context.Background(), cartOwnerID, quoteIDs)
	if err != nil {
		t.Fatalf("replace cart: %v", err)
	}
	if len(replaced.Items) != 2 || replaced.Items[0].QuoteID != quoteIDs[0] || replaced.Items[1].QuoteID != quoteIDs[1] {
		t.Fatalf("cart items = %+v, want both quote IDs in order", replaced.Items)
	}

	duplicate := append([]uuid.UUID(nil), quoteIDs...)
	duplicate[1] = duplicate[0]
	if _, err := service.Replace(context.Background(), cartOwnerID, duplicate); !errors.Is(err, ErrInvalidCart) {
		t.Fatalf("duplicate quote error = %v, want ErrInvalidCart", err)
	}

	tooMany := make([]uuid.UUID, 11)
	for index := range tooMany {
		tooMany[index] = uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abc")
	}
	if _, err := service.Replace(context.Background(), cartOwnerID, tooMany); !errors.Is(err, ErrInvalidCart) {
		t.Fatalf("too many quotes error = %v, want ErrInvalidCart", err)
	}
}
