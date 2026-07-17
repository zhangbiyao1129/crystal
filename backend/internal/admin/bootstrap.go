package admin

import "sync"

type BootstrapStore struct {
	mu sync.Mutex
	admin, shippingRate, catalog bool
}

func (s *BootstrapStore) BootstrapAdmin() { s.mu.Lock(); defer s.mu.Unlock(); s.admin = true }
func (s *BootstrapStore) BootstrapShippingRate() { s.mu.Lock(); defer s.mu.Unlock(); s.shippingRate = true }
func (s *BootstrapStore) BootstrapCatalog() { s.mu.Lock(); defer s.mu.Unlock(); s.catalog = true }
func (s *BootstrapStore) Ready() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.admin && s.shippingRate && s.catalog }
