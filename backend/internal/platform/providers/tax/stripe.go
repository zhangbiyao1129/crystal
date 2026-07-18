package tax

import (
	"context"
	"errors"
	"fmt"
)

var ErrUnavailable = errors.New("tax provider unavailable")

type LineItem struct {
	StoneID        int64
	Quantity       int
	UnitPriceCents int64
}

type Request struct {
	Currency       string
	SubtotalCents  int64
	ShippingCents  int64
	AddressCountry string
	AddressState   string
	Items          []LineItem
}

type Result struct {
	CalculationID string
	TaxCents      int64
	Breakdown     map[string]int64
}

type Provider interface {
	Calculate(context.Context, Request) (Result, error)
}

type FakeProvider struct {
	TaxCents      int64
	CalculationID string
	Fail          bool
}

func NewFakeProvider(taxCents int64, calculationID string) *FakeProvider {
	return &FakeProvider{TaxCents: taxCents, CalculationID: calculationID}
}

func (p *FakeProvider) Calculate(_ context.Context, request Request) (Result, error) {
	if p == nil || p.Fail {
		return Result{}, ErrUnavailable
	}
	if request.Currency != "USD" || request.AddressCountry != "US" {
		return Result{}, fmt.Errorf("%w: unsupported tax request", ErrUnavailable)
	}
	return Result{
		CalculationID: p.CalculationID,
		TaxCents:      p.TaxCents,
		Breakdown:     map[string]int64{"state": p.TaxCents},
	}, nil
}

type StripeAdapter struct {
	APIKey string
}

func (StripeAdapter) Calculate(_ context.Context, _ Request) (Result, error) {
	return Result{}, ErrUnavailable
}
