// tgconflictreview appends an auditable review event; it never changes candle data.
package main

import (
	"flag"
	"fmt"
	"log"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/conflictreview"
)

func main() {
	logPath := flag.String("log", "output/research/conflict-reviews.jsonl", "append-only review log")
	verify := flag.Bool("verify", false, "verify the existing review log without appending")
	conflictID := flag.String("conflict-id", "", "stable conflict identifier")
	leftID := flag.String("left-dataset-id", "", "left dataset ID from investigation report")
	rightID := flag.String("right-dataset-id", "", "right dataset ID from investigation report")
	instrument := flag.String("instrument", "", "instrument symbol")
	interval := flag.String("interval", "", "candle interval")
	timestamp := flag.String("timestamp", "", "RFC3339 candle timestamp")
	outcome := flag.String("outcome", conflictreview.OutcomeUnresolved, "UNRESOLVED | NEEDS_EXTERNAL_EVIDENCE | LEFT_SOURCE_SUPPORTED | RIGHT_SOURCE_SUPPORTED | INSUFFICIENT_EVIDENCE")
	evidence := flag.String("evidence", "", "what evidence was examined and what it establishes")
	reviewer := flag.String("reviewer", "", "optional local reviewer label")
	flag.Parse()
	if *verify {
		events, err := conflictreview.Read(*logPath)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("Review log: VALID | events=%d\n", len(events))
		return
	}
	if strings.TrimSpace(*timestamp) == "" {
		log.Fatal("--timestamp is required (RFC3339)")
	}
	ts, err := time.Parse(time.RFC3339, *timestamp)
	if err != nil {
		log.Fatalf("invalid --timestamp: %v", err)
	}
	r := conflictreview.Review{ConflictID: *conflictID, LeftDatasetID: *leftID, RightDatasetID: *rightID, Instrument: *instrument, Interval: *interval, Timestamp: ts, Outcome: *outcome, EvidenceExamined: *evidence, Reviewer: *reviewer}
	result, err := conflictreview.Append(*logPath, r)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Conflict review: APPENDED | sequence=%d | outcome=%s | events=%d\n", result.Event.Sequence, result.Event.Review.Outcome, result.Count)
	fmt.Printf("Record SHA-256: %s\n", result.Event.RecordHash)
	fmt.Printf("Review log: %s\n", *logPath)
	fmt.Println("AUDIT ONLY — source datasets and candle values were not changed, selected, or merged.")
}
