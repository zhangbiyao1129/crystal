package email

import (
	"context"
	"errors"
)

var ErrUnavailable = errors.New("email provider unavailable")

type Message struct {
	To      string
	Subject string
	Text    string
}

type Transport interface {
	Send(context.Context, string, Message) error
}

type ResendProvider struct {
	apiKey    string
	transport Transport
}

func NewResendProvider(apiKey string, transport Transport) *ResendProvider {
	return &ResendProvider{apiKey: apiKey, transport: transport}
}

func (p *ResendProvider) Send(ctx context.Context, message Message) error {
	if p == nil || p.transport == nil || p.apiKey == "" || message.To == "" || message.Subject == "" {
		return ErrUnavailable
	}
	return p.transport.Send(ctx, p.apiKey, message)
}
