package catalog

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

type fakeRepository struct {
	stone Stone
}

func (f fakeRepository) FindStoneWithActivePrice(context.Context, uuid.UUID) (Stone, error) {
	return f.stone, nil
}

func TestInactiveStoneCannotBeQuoted(t *testing.T) {
	service := NewService(fakeRepository{
		stone: Stone{
			PublicID:       uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abc"),
			SKU:            "inactive-stone",
			Name:           "Inactive Stone",
			Active:         false,
			Currency:       "USD",
			UnitPriceCents: 2500,
		},
	})

	_, err := service.StoneForQuote(context.Background(), uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abc"))
	if !errors.Is(err, ErrInactiveStone) {
		t.Fatalf("error = %v, want ErrInactiveStone", err)
	}
}
