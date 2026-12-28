// tgangelonefixture replays a local, simulated Angel One-style quote fixture
// through the common market pipeline into PostgreSQL. It performs no network
// requests, does not read brokerage credentials, and cannot place orders.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"trading-gate-offline-data-proof/internal/marketpipe"
	marketpostgres "trading-gate-offline-data-proof/internal/marketpipe/postgres"
	"trading-gate-offline-data-proof/internal/marketstream/angelonefixture"
	"trading-gate-offline-data-proof/internal/persistence"
)

func main() {
	input := flag.String("input", "testdata/angelone_stream_fixture.jsonl", "local simulated Angel One-style JSONL fixture")
	tokenMapPath := flag.String("token-map", "testdata/angelone_stream_token_map.json", "local JSON token-to-canonical-instrument mapping")
	symbols := flag.String("symbols", "RELIANCE", "comma-separated canonical instruments to replay")
	maxReconnects := flag.Int("max-reconnects", 2, "maximum reconnect transitions accepted by the fixture simulator")
	flag.Parse()

	if flag.NArg() != 0 {
		log.Fatal("unexpected positional arguments; use --help for available flags")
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

	provider, err := angelonefixture.New(angelonefixture.Config{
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
	sink, err := marketpostgres.New(repository)
	if err != nil {
		log.Fatal(err)
	}
	pipeline, err := marketpipe.New(sink, marketpipe.Config{})
	if err != nil {
		log.Fatal(err)
	}

	result, err := pipeline.CaptureQuoteStream(ctx, provider, splitSymbols(*symbols))
	if err != nil {
		log.Fatal(err)
	}

	output := struct {
		Pipeline marketpipe.Result     `json:"pipeline"`
		Replay   angelonefixture.Stats `json:"replay"`
	}{Pipeline: result, Replay: provider.Stats()}
	encoded, err := json.MarshalIndent(output, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(string(encoded))
	fmt.Println("OFFLINE ANGEL ONE-STYLE FIXTURE ONLY — local simulated frames were replayed; no network, authentication, broker session, credentials, or order API was used.")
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
