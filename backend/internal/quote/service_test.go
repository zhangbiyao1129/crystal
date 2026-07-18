package quote

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

const (
	quoteOwnerID = int64(7)
	designID     = "0198f2a0-3b2c-7d4e-8f90-123456789abc"
	stoneID      = "0198f2a0-3b2c-7d4e-8f90-123456789abd"
)

type fakeRepository struct {
	currentPrice int64
	stored       Quote
}

func (f *fakeRepository) LoadDesignForQuote(context.Context, int64, uuid.UUID) (DesignPricing, error) {
	return DesignPricing{
		DesignID:       11,
		DesignPublicID: uuid.MustParse(designID),
		Items: []QuoteLine{{
			StoneID:        uuid.MustParse(stoneID),
			Position:       1,
			BeadCount:      3,
			UnitPriceCents: f.currentPrice,
		}},
	}, nil
}

func (f *fakeRepository) SaveQuote(_ context.Context, _ int64, quote Quote) (Quote, error) {
	f.stored = quote
	return quote, nil
}

func (f *fakeRepository) GetQuote(_ context.Context, _ int64, _ uuid.UUID) (Quote, error) {
	if f.stored.PublicID == uuid.Nil {
		return Quote{}, ErrQuoteNotFound
	}
	return f.stored, nil
}

func TestQuoteIsPriceSnapshot(t *testing.T) {
	repository := &fakeRepository{currentPrice: 100}
	service := NewService(repository)

	created, err := service.CreateDesignQuote(context.Background(), quoteOwnerID, uuid.MustParse(designID))
	if err != nil {
		t.Fatalf("create quote: %v", err)
	}
	if created.SubtotalCents != 300 || created.TotalCents != 300 {
		t.Fatalf("created totals = %d/%d, want 300/300", created.SubtotalCents, created.TotalCents)
	}
	if created.ShippingCents != 0 || created.TaxCents != 0 {
		t.Fatalf("design quote extras = %d/%d, want 0/0", created.ShippingCents, created.TaxCents)
	}

	repository.currentPrice = 999
	stored, err := service.Get(context.Background(), quoteOwnerID, created.PublicID)
	if err != nil {
		t.Fatalf("get quote: %v", err)
	}
	if stored.SubtotalCents != 300 || stored.TotalCents != 300 {
		t.Fatalf("stored totals = %d/%d, want immutable 300/300", stored.SubtotalCents, stored.TotalCents)
	}
	if len(stored.Items) != 1 || stored.Items[0].UnitPriceCents != 100 {
		t.Fatalf("stored price snapshot = %+v, want unit price 100", stored.Items)
	}
	if errors.Is(err, ErrQuoteExpired) {
		t.Fatal("fresh quote unexpectedly expired")
	}
}
