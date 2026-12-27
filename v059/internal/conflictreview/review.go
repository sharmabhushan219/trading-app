// Package conflictreview stores append-only, hash-chained review events for
// dataset conflicts. Review events never modify source datasets or candle data.
package conflictreview

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const (
	OutcomeUnresolved           = "UNRESOLVED"
	OutcomeNeedsExternal        = "NEEDS_EXTERNAL_EVIDENCE"
	OutcomeLeftSupported        = "LEFT_SOURCE_SUPPORTED"
	OutcomeRightSupported       = "RIGHT_SOURCE_SUPPORTED"
	OutcomeInsufficientEvidence = "INSUFFICIENT_EVIDENCE"
)

const genesisHash = "GENESIS"

type Review struct {
	ConflictID       string    `json:"conflict_id"`
	LeftDatasetID    string    `json:"left_dataset_id"`
	RightDatasetID   string    `json:"right_dataset_id"`
	Instrument       string    `json:"instrument"`
	Interval         string    `json:"interval"`
	Timestamp        time.Time `json:"timestamp"`
	Outcome          string    `json:"outcome"`
	EvidenceExamined string    `json:"evidence_examined"`
	Reviewer         string    `json:"reviewer,omitempty"`
	ReviewedAt       time.Time `json:"reviewed_at"`
}

type Event struct {
	Sequence     uint64 `json:"sequence"`
	PreviousHash string `json:"previous_hash"`
	Review       Review `json:"review"`
	RecordHash   string `json:"record_hash"`
}

type AppendResult struct {
	Event Event
	Count int
}

func Append(path string, r Review) (AppendResult, error) {
	if err := validate(r); err != nil {
		return AppendResult{}, err
	}
	if strings.TrimSpace(path) == "" {
		return AppendResult{}, errors.New("review log path is required")
	}
	if r.ReviewedAt.IsZero() {
		r.ReviewedAt = time.Now().UTC()
	} else {
		r.ReviewedAt = r.ReviewedAt.UTC()
	}
	r.Timestamp = r.Timestamp.UTC()
	if err := os.MkdirAll(filepath.Dir(path), 0750); err != nil {
		return AppendResult{}, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0600)
	if err != nil {
		return AppendResult{}, err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return AppendResult{}, err
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	events, err := readFrom(f)
	if err != nil {
		return AppendResult{}, fmt.Errorf("existing review log is invalid; refusing append: %w", err)
	}
	prev := genesisHash
	if len(events) > 0 {
		prev = events[len(events)-1].RecordHash
	}
	e := Event{Sequence: uint64(len(events) + 1), PreviousHash: prev, Review: r}
	e.RecordHash, err = hashEvent(e)
	if err != nil {
		return AppendResult{}, err
	}
	b, err := json.Marshal(e)
	if err != nil {
		return AppendResult{}, err
	}
	if _, err = f.Write(append(b, '\n')); err != nil {
		return AppendResult{}, err
	}
	if err = f.Sync(); err != nil {
		return AppendResult{}, err
	}
	return AppendResult{Event: e, Count: len(events) + 1}, nil
}

func Read(path string) ([]Event, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readFrom(f)
}

func readFrom(f *os.File) ([]Event, error) {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	s := bufio.NewScanner(f)
	s.Buffer(make([]byte, 4096), 1024*1024)
	out := []Event{}
	prev := genesisHash
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line == "" {
			return nil, fmt.Errorf("blank line at event %d", len(out)+1)
		}
		var e Event
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			return nil, fmt.Errorf("event %d: %w", len(out)+1, err)
		}
		if e.Sequence != uint64(len(out)+1) {
			return nil, fmt.Errorf("event %d has invalid sequence %d", len(out)+1, e.Sequence)
		}
		if e.PreviousHash != prev {
			return nil, fmt.Errorf("event %d previous hash mismatch", e.Sequence)
		}
		if err := validate(e.Review); err != nil {
			return nil, fmt.Errorf("event %d review: %w", e.Sequence, err)
		}
		want, err := hashEvent(Event{Sequence: e.Sequence, PreviousHash: e.PreviousHash, Review: e.Review})
		if err != nil {
			return nil, err
		}
		if e.RecordHash != want {
			return nil, fmt.Errorf("event %d record hash mismatch", e.Sequence)
		}
		prev = e.RecordHash
		out = append(out, e)
	}
	if err := s.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func validate(r Review) error {
	for name, value := range map[string]string{"conflict_id": r.ConflictID, "left_dataset_id": r.LeftDatasetID, "right_dataset_id": r.RightDatasetID, "instrument": r.Instrument, "interval": r.Interval, "evidence_examined": r.EvidenceExamined} {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("%s is required", name)
		}
	}
	if r.LeftDatasetID == r.RightDatasetID {
		return errors.New("left and right dataset IDs must differ")
	}
	if r.Timestamp.IsZero() {
		return errors.New("conflict timestamp is required")
	}
	switch r.Outcome {
	case OutcomeUnresolved, OutcomeNeedsExternal, OutcomeLeftSupported, OutcomeRightSupported, OutcomeInsufficientEvidence:
	default:
		return fmt.Errorf("unsupported outcome %q", r.Outcome)
	}
	return nil
}

func hashEvent(e Event) (string, error) {
	payload := struct {
		Sequence     uint64 `json:"sequence"`
		PreviousHash string `json:"previous_hash"`
		Review       Review `json:"review"`
	}{e.Sequence, e.PreviousHash, e.Review}
	b, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}
