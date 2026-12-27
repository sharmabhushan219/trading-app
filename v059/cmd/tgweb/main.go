// tgweb starts the local Trading Gate dashboard through Gin.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"gorm.io/gorm"
	"trading-gate-offline-data-proof/internal/persistence"
	"trading-gate-offline-data-proof/internal/platform/ginapp"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8090", "local dashboard listen address")
	root := flag.String("root", ".", "Trading Gate project root (directory containing go.mod)")
	requireDB := flag.Bool("require-database", false, "fail startup when PostgreSQL is not configured")
	flag.Parse()
	host, _, err := net.SplitHostPort(*addr)
	if err != nil {
		log.Fatalf("invalid listen address: %v", err)
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		log.Fatal("dashboard must bind to a loopback address (127.0.0.1 or ::1)")
	}

	var dbHandle interface{ Close() error }
	var db = (*gorm.DB)(nil)
	cfg, cfgErr := persistence.ConfigFromEnvironment()
	if cfgErr != nil {
		if *requireDB || !errors.Is(cfgErr, persistence.ErrDatabaseURLMissing) {
			log.Fatal(cfgErr)
		}
		log.Printf("PostgreSQL not configured; legacy offline features remain available")
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		opened, openErr := persistence.Open(ctx, cfg)
		cancel()
		if openErr != nil {
			log.Fatal(openErr)
		}
		db = opened
		sqlDB, err := opened.DB()
		if err != nil {
			log.Fatal(err)
		}
		dbHandle = sqlDB
		defer dbHandle.Close()
		log.Printf("PostgreSQL persistence: connected")
	}

	_, handler, err := ginapp.New(*root, db)
	if err != nil {
		log.Fatal(err)
	}
	server := &http.Server{Addr: *addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 1 << 20}
	log.Printf("Trading Gate dashboard: http://%s", *addr)
	log.Printf("Mode: OFFLINE / SYNTHETIC / PAPER-ONLY; no broker connection or order execution")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	serverErr := make(chan error, 1)
	go func() { serverErr <- server.ListenAndServe() }()
	select {
	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("server shutdown: %v", err)
		}
	}
}
