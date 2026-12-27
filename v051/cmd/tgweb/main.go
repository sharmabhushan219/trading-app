// tgweb starts the local Trading Gate offline research dashboard.
package main

import (
	"flag"
	"log"
	"net"
	"net/http"
	"time"

	"trading-gate-offline-data-proof/internal/webapp"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8090", "local dashboard listen address")
	root := flag.String("root", ".", "Trading Gate project root (directory containing go.mod)")
	flag.Parse()
	host, _, err := net.SplitHostPort(*addr)
	if err != nil {
		log.Fatalf("invalid listen address: %v", err)
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		log.Fatal("dashboard must bind to a loopback address (127.0.0.1 or ::1)")
	}
	app, err := webapp.New(*root)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("Trading Gate dashboard: http://%s", *addr)
	log.Printf("Mode: OFFLINE HISTORICAL PAPER RESEARCH; no live data or broker connections")
	server := &http.Server{
		Addr: *addr, Handler: app.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	if err := server.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
