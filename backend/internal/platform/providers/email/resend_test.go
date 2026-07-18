package email

import (
	"context"
	"errors"
	"testing"
)

func TestResendProviderWithoutTransportIsUnavailable(t *testing.T) {
	provider := NewResendProvider("", nil)
	err := provider.Send(context.Background(), Message{
		To:      "customer@example.com",
		Subject: "Order update",
		Text:    "Your order was updated.",
	})
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Send() error = %v, want ErrUnavailable", err)
	}
}
