package order

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

type fakeShippingAddressRepository struct {
	address ShippingAddress
}

func (f *fakeShippingAddressRepository) Save(_ context.Context, _ int64, input ShippingAddressInput) (ShippingAddress, error) {
	f.address.RecipientName = input.RecipientName
	f.address.Line1 = input.Line1
	f.address.Line2 = input.Line2
	f.address.City = input.City
	f.address.State = input.State
	f.address.PostalCode = input.PostalCode
	f.address.Country = input.Country
	f.address.Phone = input.Phone
	return f.address, nil
}

func TestSaveShippingAddress(t *testing.T) {
	repository := &fakeShippingAddressRepository{
		address: ShippingAddress{PublicID: uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abc")},
	}
	service := NewShippingAddressService(repository)

	saved, err := service.Save(context.Background(), 7, ShippingAddressInput{
		RecipientName: "AURA User",
		Line1:         "1 Main Street",
		City:          "Austin",
		State:         "TX",
		PostalCode:    "78701",
		Country:       "US",
		Phone:         "+1 512 555 0100",
	})
	if err != nil {
		t.Fatalf("save shipping address: %v", err)
	}
	if saved.PublicID.String() != "0198f2a0-3b2c-7d4e-8f90-123456789abc" {
		t.Fatalf("public ID = %s, want fixture address", saved.PublicID)
	}
	if saved.State != "TX" || saved.Country != "US" || saved.PostalCode != "78701" {
		t.Fatalf("saved address = %+v, want normalized US address", saved)
	}
}

func TestSaveShippingAddressRejectsNonUSAddress(t *testing.T) {
	service := NewShippingAddressService(&fakeShippingAddressRepository{})

	_, err := service.Save(context.Background(), 7, ShippingAddressInput{
		RecipientName: "AURA User",
		Line1:         "1 Main Street",
		City:          "Toronto",
		State:         "ON",
		PostalCode:    "M5V 2T6",
		Country:       "CA",
		Phone:         "+1 416 555 0100",
	})
	if !errors.Is(err, ErrInvalidAddress) {
		t.Fatalf("error = %v, want ErrInvalidAddress", err)
	}
}
