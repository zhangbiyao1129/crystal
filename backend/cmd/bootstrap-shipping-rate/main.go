package main

import "github.com/zhangxiuzi/crystal/backend/internal/admin"

func main() { s := new(admin.BootstrapStore); s.BootstrapShippingRate() }
