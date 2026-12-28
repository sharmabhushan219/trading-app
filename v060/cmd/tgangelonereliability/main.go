// tgangelonereliability replays a local Angel One-style reliability fixture,
// filters duplicates/stale/out-of-order quotes, and sends accepted quotes
// through the common PostgreSQL market pipeline. No network, authentication,
// broker session, credentials or order capability is present.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/marketpipe"
	marketpostgres "trading-gate-offline-data-proof/internal/marketpipe/postgres"
	"trading-gate-offline-data-proof/internal/marketstream/angelonefixture"
	"trading-gate-offline-data-proof/internal/marketstream/reliability"
	"trading-gate-offline-data-proof/internal/persistence"
)

// Keep this provider identity stable across v0.67 so recovery can use the
// accepted quote history written by the v0.66 fixture runner.
const reliabilityProviderName = "angelone-simulated-stream-v066"

func main() {
	input := flag.String("input", "testdata/angelone_reliability_fixture.jsonl", "local simulated reliability JSONL fixture")
	tokenMapPath := flag.String("token-map", "testdata/angelone_stream_token_map.json", "local JSON token-to-canonical-instrument mapping")
	symbols := flag.String("symbols", "RELIANCE", "comma-separated canonical instruments to replay")
	maxReconnects := flag.Int("max-reconnects", 2, "maximum reconnect transitions accepted by the fixture simulator")
	maxQuoteAge := flag.Duration("max-quote-age", 5*time.Second, "maximum permitted quote exchange-time age")
	maxFutureSkew := flag.Duration("max-future-skew", time.Second, "maximum permitted future-dated quote skew")
	asOfText := flag.String("as-of", "2026-12-28T09:15:06+05:30", "RFC3339 timestamp used for deterministic quote freshness checks")
	checkpointPath := flag.String("checkpoint", "output/checkpoints/angelone-v066-reliability.json", "local replay checkpoint path")
	startFresh := flag.Bool("start-fresh", false, "ignore the local checkpoint file; durable database cursors are still restored")
	flag.Parse()

	if flag.NArg() != 0 {
		log.Fatal("unexpected positional arguments; use --help for available flags")
	}
	if strings.TrimSpace(*asOfText) == "" {
		log.Fatal("--as-of is required")
	}
	asOf, err := time.Parse(time.RFC3339Nano, *asOfText)
	if err != nil {
		log.Fatalf("parse --as-of: %v", err)
	}
	if *maxQuoteAge <= 0 || *maxFutureSkew < 0 {
		log.Fatal("--max-quote-age must be positive and --max-future-skew must not be negative")
	}

	framesFile, err := os.Open(*input)
	if err != nil {
		log.Fatalf("open local fixture: %v", err)
	}
	frames, loadErr := angelonefixture.LoadJSONL(framesFile)
	closeErr := framesFile.Close()
	if loadErr != nil {
		log.Fatal(loadErr)
	}
	if closeErr != nil {
		log.Fatalf("close local fixture: %v", closeErr)
	}

	mapFile, err := os.Open(*tokenMapPath)
	if err != nil {
		log.Fatalf("open local token map: %v", err)
	}
	tokenMap, loadErr := angelonefixture.LoadTokenMap(mapFile)
	closeErr = mapFile.Close()
	if loadErr != nil {
		log.Fatal(loadErr)
	}
	if closeErr != nil {
		log.Fatalf("close local token map: %v", closeErr)
	}

	source, err := angelonefixture.New(angelonefixture.Config{
		Frames: frames, TokenToInstrument: tokenMap, MaxReconnects: *maxReconnects,
	})
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()
	db, err := persistence.OpenFromEnvironment(ctx)
	if err != nil {
		log.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		log.Fatal(err)
	}
	defer sqlDB.Close()
	repository, err := persistence.NewRepository(db)
	if err != nil {
		log.Fatal(err)
	}

	var localCheckpoint *reliability.Checkpoint
	if !*startFresh {
		checkpoint, loadErr := reliability.LoadCheckpoint(*checkpointPath)
		if loadErr == nil {
			localCheckpoint = &checkpoint
		} else if !errors.Is(loadErr, os.ErrNotExist) {
			log.Fatalf("load local replay checkpoint: %v", loadErr)
		}
	}

	// PostgreSQL is the durable recovery source for accepted quote sequences.
	// This also repairs the crash window where the event row committed but the
	// separate local checkpoint file did not get replaced.
	persistedCursors, err := repository.LoadQuoteStreamCursors(ctx, reliabilityProviderName)
	if err != nil {
		log.Fatalf("load durable quote stream cursors: %v", err)
	}
	databaseCursors := make(map[string]reliability.Cursor, len(persistedCursors))
	for instrument, cursor := range persistedCursors {
		databaseCursors[instrument] = reliability.Cursor{
			LastSequence: cursor.LastSequence, LastExchangeTime: cursor.LastExchangeTime,
		}
	}
	databaseCheckpoint, err := reliability.DatabaseCheckpoint(reliabilityProviderName, time.Now().UTC(), databaseCursors)
	if err != nil {
		log.Fatalf("build database replay checkpoint: %v", err)
	}
	reconciledCheckpoint, reconciliation, err := reliability.ReconcileCheckpoint(localCheckpoint, databaseCheckpoint)
	if err != nil {
		log.Fatalf("reconcile replay checkpoints: %v", err)
	}

	monitor, err := reliability.New(reliability.Config{
		Provider: reliabilityProviderName, MaxQuoteAge: *maxQuoteAge,
		MaxFutureSkew: *maxFutureSkew, Clock: func() time.Time { return asOf },
	})
	if err != nil {
		log.Fatal(err)
	}
	if err := monitor.RestoreCheckpoint(reconciledCheckpoint); err != nil {
		log.Fatalf("restore reconciled replay checkpoint: %v", err)
	}
	resumed := localCheckpoint != nil || len(persistedCursors) > 0

	guarded, err := reliability.NewGuardedProviderWithName(source, monitor, reliabilityProviderName)
	if err != nil {
		log.Fatal(err)
	}
	sink, err := marketpostgres.New(repository)
	if err != nil {
		log.Fatal(err)
	}
	pipeline, err := marketpipe.New(sink, marketpipe.Config{})
	if err != nil {
		log.Fatal(err)
	}

	result, err := pipeline.CaptureQuoteStream(ctx, guarded, splitSymbols(*symbols))
	if err != nil {
		log.Fatal(err)
	}
	checkpoint := monitor.Checkpoint()
	if err := reliability.SaveCheckpoint(*checkpointPath, checkpoint); err != nil {
		log.Fatalf("save replay checkpoint: %v", err)
	}

	output := struct {
		Pipeline                 marketpipe.Result                `json:"pipeline"`
		Replay                   angelonefixture.Stats            `json:"replay"`
		Reliability              reliability.Report               `json:"reliability"`
		ResumedFromCheckpoint    bool                             `json:"resumed_from_checkpoint"`
		CheckpointReconciliation reliability.ReconciliationReport `json:"checkpoint_reconciliation"`
		CheckpointPath           string                           `json:"checkpoint_path"`
	}{
		Pipeline: result, Replay: source.Stats(), Reliability: monitor.Snapshot(),
		ResumedFromCheckpoint: resumed, CheckpointReconciliation: reconciliation,
		CheckpointPath: *checkpointPath,
	}
	encoded, err := json.MarshalIndent(output, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(string(encoded))
	fmt.Println("OFFLINE STREAM RELIABILITY TEST ONLY — local fixture replay, sequence checks, freshness checks and local checkpoint reconciled with PostgreSQL quote history; no network, authentication, brokerage session, credentials, or order API was used.")
}

func splitSymbols(value string) []string {
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.ToUpper(strings.TrimSpace(part))
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}
