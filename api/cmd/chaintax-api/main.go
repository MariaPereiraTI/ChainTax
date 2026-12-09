// Command chaintax-api serves the ChainTax engine over HTTP.
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"chaintax/api/internal/server"
)

func main() {
	addr := os.Getenv("CHAINTAX_API_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	srv := &http.Server{
		Addr:         addr,
		Handler:      server.New(),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
	log.Printf("chaintax-api listening on %s", addr)
	log.Fatal(srv.ListenAndServe())
}
