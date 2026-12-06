package main

import (
	"context"
	"log"
	"net/http"
	"os"

	"ledger/internal/app"
)

func main() {
	a, err := app.New()
	if err != nil {
		log.Fatal(err)
	}
	defer a.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.StartSync(ctx)
	addr := "127.0.0.1:8787" // Deliberately never expose local financial data to a network interface.
	if os.Getenv("LEDGER_ADDR") != "" {
		log.Printf("ignoring LEDGER_ADDR: Ledger always binds to localhost")
	}
	log.Printf("Ledger is running at http://%s", addr)
	log.Fatal(http.ListenAndServe(addr, a.Handler()))
}
