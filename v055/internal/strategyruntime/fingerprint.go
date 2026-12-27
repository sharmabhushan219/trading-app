package strategyruntime

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"math"
	"time"
	"trading-gate-offline-data-proof/internal/instruments"
	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/replay"
)

const (
	replayFingerprintDomain = "trading-gate/replay-fingerprint/v1"
	batchFingerprintDomain  = "trading-gate/batch-fingerprint/v1"
)

// ReplayIdentity describes every non-market-data input that can affect
// the meaning or reproducibility of a strategy replay.
type ReplayIdentity struct {
	Provider           string          `json:"provider"`
	ProviderConfig     json.RawMessage `json:"provider_config"`
	ReplayConfig       json.RawMessage `json:"replay_config"`
	ResolverName       string          `json:"resolver_name"`
	ResolverVersion    string          `json:"resolver_version"`
	ResolverConfig     json.RawMessage `json:"resolver_config"`
	StrategyName       string          `json:"strategy_name"`
	StateSchemaVersion int             `json:"state_schema_version"`
	ProcessorVersion   string          `json:"processor_version"`
	ProcessorConfig    json.RawMessage `json:"processor_config"`
}

type fingerprintWriter struct {
	hash hash.Hash
	err  error
}

func newFingerprintWriter(domain string) *fingerprintWriter {
	w := &fingerprintWriter{hash: sha256.New()}
	w.writeString(domain)
	return w
}

func (w *fingerprintWriter) writeBytes(value []byte) {
	if w.err != nil {
		return
	}

	var length [8]byte
	binary.BigEndian.PutUint64(length[:], uint64(len(value)))

	_, w.err = w.hash.Write(length[:])
	if w.err == nil {
		_, w.err = w.hash.Write(value)
	}
}

func (w *fingerprintWriter) writeString(value string) {
	w.writeBytes([]byte(value))
}

func (w *fingerprintWriter) writeInt(value int64) {
	var data [8]byte
	binary.BigEndian.PutUint64(data[:], uint64(value))
	w.writeBytes(data[:])
}

func (w *fingerprintWriter) writeUint(value uint64) {
	var data [8]byte
	binary.BigEndian.PutUint64(data[:], value)
	w.writeBytes(data[:])
}

func (w *fingerprintWriter) writeFloat(value float64) {
	w.writeUint(math.Float64bits(value))
}

func (w *fingerprintWriter) writeBool(value bool) {
	if value {
		w.writeBytes([]byte{1})
	} else {
		w.writeBytes([]byte{0})
	}
}

func (w *fingerprintWriter) writeTime(value time.Time) {
	value = value.UTC()
	w.writeInt(value.Unix())
	w.writeInt(int64(value.Nanosecond()))
}

func (w *fingerprintWriter) sum() (string, error) {
	if w.err != nil {
		return "", w.err
	}
	return hex.EncodeToString(w.hash.Sum(nil)), nil
}

func canonicalJSON(raw json.RawMessage) ([]byte, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, fmt.Errorf("JSON configuration is empty")
	}

	var value any

	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()

	if err := decoder.Decode(&value); err != nil {
		return nil, fmt.Errorf("decode configuration JSON: %w", err)
	}

	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, fmt.Errorf("configuration contains multiple JSON values")
		}
		return nil, fmt.Errorf("configuration has trailing content: %w", err)
	}

	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("canonicalize configuration JSON: %w", err)
	}

	return encoded, nil
}

func (w *fingerprintWriter) writeJSON(raw json.RawMessage) error {
	encoded, err := canonicalJSON(raw)
	if err != nil {
		return err
	}
	w.writeBytes(encoded)
	return w.err
}

func writeReplayIdentity(w *fingerprintWriter, identity ReplayIdentity) error {
	required := map[string]string{
		"provider":          identity.Provider,
		"resolver name":     identity.ResolverName,
		"resolver version":  identity.ResolverVersion,
		"strategy name":     identity.StrategyName,
		"processor version": identity.ProcessorVersion,
	}

	for field, value := range required {
		if value == "" {
			return fmt.Errorf("%s is required", field)
		}
	}

	if identity.StateSchemaVersion <= 0 {
		return fmt.Errorf("state schema version must be positive")
	}

	w.writeString(identity.Provider)

	if err := w.writeJSON(identity.ProviderConfig); err != nil {
		return fmt.Errorf("provider config: %w", err)
	}
	if err := w.writeJSON(identity.ReplayConfig); err != nil {
		return fmt.Errorf("replay config: %w", err)
	}

	w.writeString(identity.ResolverName)
	w.writeString(identity.ResolverVersion)

	if err := w.writeJSON(identity.ResolverConfig); err != nil {
		return fmt.Errorf("resolver config: %w", err)
	}

	w.writeString(identity.StrategyName)
	w.writeInt(int64(identity.StateSchemaVersion))
	w.writeString(identity.ProcessorVersion)

	if err := w.writeJSON(identity.ProcessorConfig); err != nil {
		return fmt.Errorf("processor config: %w", err)
	}

	return w.err
}

func writeInstrument(w *fingerprintWriter, instrument *instruments.Instrument) error {
	if instrument == nil {
		return fmt.Errorf("resolved instrument metadata is required")
	}

	w.writeString(instrument.Provider)
	w.writeString(instrument.Exchange)
	w.writeString(instrument.Segment)
	w.writeString(instrument.TradingSymbol)
	w.writeString(instrument.Token)
	w.writeString(instrument.Name)
	w.writeString(string(instrument.Type))
	w.writeString(instrument.Underlying)

	// Expiry is optional, so encode its presence separately.
	w.writeBool(!instrument.Expiry.IsZero())
	if !instrument.Expiry.IsZero() {
		w.writeTime(instrument.Expiry)
	}

	w.writeFloat(instrument.Strike)
	w.writeString(string(instrument.OptionType))
	w.writeInt(int64(instrument.LotSize))
	w.writeFloat(instrument.TickSize)

	return w.err
}

func writeCandle(w *fingerprintWriter, candle marketdata.Candle) error {
	if err := marketdata.ValidateCandle(candle); err != nil {
		return fmt.Errorf("invalid candle: %w", err)
	}

	w.writeString(candle.Instrument)
	w.writeString(candle.Interval)
	w.writeTime(candle.Timestamp)
	w.writeFloat(candle.Open)
	w.writeFloat(candle.High)
	w.writeFloat(candle.Low)
	w.writeFloat(candle.Close)
	w.writeFloat(candle.Volume)

	// A missing bid is different from a bid whose value is zero.
	w.writeBool(candle.Bid != nil)
	if candle.Bid != nil {
		w.writeFloat(*candle.Bid)
	}

	w.writeBool(candle.Ask != nil)
	if candle.Ask != nil {
		w.writeFloat(*candle.Ask)
	}

	return w.err
}

func writeBatch(w *fingerprintWriter, batch replay.EventBatch) error {
	if batch.Sequence <= 0 {
		return fmt.Errorf("batch sequence must be positive")
	}
	if batch.AvailableAt.IsZero() {
		return fmt.Errorf("batch available-at time is required")
	}

	w.writeInt(int64(batch.Sequence))
	w.writeTime(batch.AvailableAt)
	w.writeUint(uint64(len(batch.Events)))

	for i, event := range batch.Events {
		if event.Sequence <= 0 {
			return fmt.Errorf("event %d: sequence must be positive", i)
		}
		if event.Timestamp.IsZero() {
			return fmt.Errorf("event %d: timestamp is required", i)
		}
		if event.AvailableAt.IsZero() {
			return fmt.Errorf("event %d: available-at time is required", i)
		}

		w.writeInt(int64(event.Sequence))
		w.writeTime(event.Timestamp)
		w.writeTime(event.AvailableAt)

		if err := writeInstrument(w, event.Instrument); err != nil {
			return fmt.Errorf("event %d instrument: %w", i, err)
		}

		if err := writeCandle(w, event.Candle); err != nil {
			return fmt.Errorf("event %d candle: %w", i, err)
		}
	}

	return w.err
}

// BatchFingerprint returns the deterministic SHA-256 identity of one
// exact delivered batch.
func BatchFingerprint(batch replay.EventBatch) (string, error) {
	w := newFingerprintWriter(batchFingerprintDomain)

	if err := writeBatch(w, batch); err != nil {
		return "", err
	}

	return w.sum()
}

// ReplayFingerprint identifies the replay configuration and every
// resolved causal batch, in the order in which batches are delivered.
func ReplayFingerprint(
	identity ReplayIdentity,
	batches []replay.EventBatch,
) (string, error) {
	w := newFingerprintWriter(replayFingerprintDomain)

	if err := writeReplayIdentity(w, identity); err != nil {
		return "", err
	}

	w.writeUint(uint64(len(batches)))

	for i, batch := range batches {
		if err := writeBatch(w, batch); err != nil {
			return "", fmt.Errorf("batch %d: %w", i, err)
		}
	}

	return w.sum()
}
