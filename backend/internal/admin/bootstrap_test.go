package admin

import "testing"

func TestBootstrapAdmin(t *testing.T) { s := new(BootstrapStore); s.BootstrapAdmin(); if !s.admin { t.Fatal("admin bootstrap did not persist") } }
func TestBootstrapShippingRate(t *testing.T) { s := new(BootstrapStore); s.BootstrapShippingRate(); if !s.shippingRate { t.Fatal("shipping rate bootstrap did not persist") } }
func TestBootstrapCatalog(t *testing.T) { s := new(BootstrapStore); s.BootstrapCatalog(); if !s.catalog { t.Fatal("catalog bootstrap did not persist") } }
