package conflictreview

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func sample() Review {
	return Review{ConflictID: "INFY-1d-2026-12-15-base-alternate", LeftDatasetID: "sha256:left", RightDatasetID: "sha256:right", Instrument: "INFY", Interval: "1d", Timestamp: time.Date(2026, 12, 15, 3, 45, 0, 0, time.UTC), Outcome: OutcomeUnresolved, EvidenceExamined: "Compared local fixture rows; no independent authoritative source supplied."}
}

func TestAppendAndReadHashChain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reviews.jsonl")
	first, err := Append(path, sample())
	if err != nil {
		t.Fatal(err)
	}
	if first.Count != 1 || first.Event.Sequence != 1 || first.Event.PreviousHash != genesisHash {
		t.Fatalf("unexpected first event: %+v", first)
	}
	r := sample()
	r.Outcome = OutcomeNeedsExternal
	r.EvidenceExamined = "Independent source evidence is still required."
	second, err := Append(path, r)
	if err != nil {
		t.Fatal(err)
	}
	if second.Count != 2 || second.Event.PreviousHash != first.Event.RecordHash {
		t.Fatalf("chain did not continue: %+v", second)
	}
	events, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Fatalf("got %d events", len(events))
	}
}

func TestTamperingBlocksFurtherAppend(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reviews.jsonl")
	if _, err := Append(path, sample()); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	b = bytes.Replace(b, []byte("UNRESOLVED"), []byte("LEFT_SOURCE_SUPPORTED"), 1)
	if err = os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = Read(path); err == nil {
		t.Fatal("expected tampering to be detected")
	}
	if _, err = Append(path, sample()); err == nil {
		t.Fatal("expected append to refuse invalid history")
	}
}

func TestRejectInvalidReview(t *testing.T) {
	r := sample()
	r.Outcome = "AUTO_SELECT"
	if _, err := Append(filepath.Join(t.TempDir(), "reviews.jsonl"), r); err == nil {
		t.Fatal("expected unsupported outcome rejection")
	}
}
