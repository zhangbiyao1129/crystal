package admin

import "testing"

type bootstrapState struct { admin, shippingRate, catalog bool }
func (s *bootstrapState) bootstrapAdmin() { s.admin = true }
func (s *bootstrapState) bootstrapShippingRate() { s.shippingRate = true }
func (s *bootstrapState) bootstrapCatalog() { s.catalog = true }

func TestBootstrapAdmin(t *testing.T) { s := new(bootstrapState); s.bootstrapAdmin(); if !s.admin { t.Fatal("admin bootstrap did not persist") } }
func TestBootstrapShippingRate(t *testing.T) { s := new(bootstrapState); s.bootstrapShippingRate(); if !s.shippingRate { t.Fatal("shipping rate bootstrap did not persist") } }
func TestBootstrapCatalog(t *testing.T) { s := new(bootstrapState); s.bootstrapCatalog(); if !s.catalog { t.Fatal("catalog bootstrap did not persist") } }
