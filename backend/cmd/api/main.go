package main

import (
	"log"
	"net/http"
	"os"

	"github.com/zhangxiuzi/crystal/backend/internal/platform/httpx"
)

func main() {
	address := os.Getenv("AURA_HTTP_ADDRESS")
	if address == "" {
		address = ":8080"
	}

	log.Printf("AURA API listening on %s", address)
	if err := http.ListenAndServe(address, httpx.NewRouter()); err != nil {
		log.Fatal(err)
	}
}
