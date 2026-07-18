package storage

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
)

var (
	ErrUnavailable = errors.New("storage provider unavailable")
	ErrNotFound    = errors.New("storage object not found")
)

type ObjectMetadata struct {
	ContentType   string
	ContentLength int64
	SHA256        string
}

type Provider interface {
	PresignPut(context.Context, string, ObjectMetadata) (string, error)
	Head(context.Context, string) (ObjectMetadata, error)
}

// R2Provider is the production boundary. The actual signed-request client is
// intentionally injected later so domain code stays independent of R2 SDKs.
type R2Provider struct {
	PublicBaseURL string
}

func (R2Provider) PresignPut(_ context.Context, _ string, _ ObjectMetadata) (string, error) {
	return "", ErrUnavailable
}

func (R2Provider) Head(_ context.Context, _ string) (ObjectMetadata, error) {
	return ObjectMetadata{}, ErrUnavailable
}

// MemoryProvider is used by unit tests and local verification without external
// storage credentials.
type MemoryProvider struct {
	mu      sync.RWMutex
	baseURL string
	objects map[string]ObjectMetadata
}

func NewMemoryProvider() *MemoryProvider {
	return &MemoryProvider{
		baseURL: "memory://uploads",
		objects: make(map[string]ObjectMetadata),
	}
}

func (p *MemoryProvider) PresignPut(_ context.Context, objectKey string, _ ObjectMetadata) (string, error) {
	if p == nil {
		return "", ErrUnavailable
	}
	if strings.TrimSpace(objectKey) == "" {
		return "", fmt.Errorf("%w: empty object key", ErrUnavailable)
	}
	return p.baseURL + "/" + url.PathEscape(objectKey), nil
}

func (p *MemoryProvider) Head(_ context.Context, objectKey string) (ObjectMetadata, error) {
	if p == nil {
		return ObjectMetadata{}, ErrUnavailable
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	metadata, ok := p.objects[objectKey]
	if !ok {
		return ObjectMetadata{}, ErrNotFound
	}
	return metadata, nil
}

func (p *MemoryProvider) Put(objectKey string, metadata ObjectMetadata) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.objects[objectKey] = metadata
}
