// Package datasetcompare compares verified local historical datasets without
// merging them or selecting a preferred source. It is offline-only.
package datasetcompare

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/datasetprovenance"
	"trading-gate-offline-data-proof/internal/datasetregistry"
	"trading-gate-offline-data-proof/internal/marketdata"
)

const maxConflictSamples = 10

type Candidate struct {
	Name        string
	DatasetPath string
	SourcePath  string
}

type Config struct {
	Candidates []Candidate
}

type Report struct {
	SchemaVersion int              `json:"schema_version"`
	GeneratedAt   time.Time        `json:"generated_at"`
	Selection     SelectionPolicy  `json:"selection_policy"`
	Datasets      []DatasetSummary `json:"datasets"`
	Comparisons   []PairComparison `json:"pairwise_comparisons"`
	Limitations   []string         `json:"limitations"`
}

type SelectionPolicy struct {
	AutomaticSelection string `json:"automatic_selection"`
	DatasetMerging     string `json:"dataset_merging"`
	Rule               string `json:"rule"`
}

type DatasetSummary struct {
	Name             string                 `json:"name"`
	DatasetPath      string                 `json:"dataset_path"`
	DatasetID        string                 `json:"dataset_id,omitempty"`
	DatasetSHA256    string                 `json:"dataset_sha256,omitempty"`
	SourceSHA256     string                 `json:"source_sha256,omitempty"`
	SourceFile       string                 `json:"source_file,omitempty"`
	SourceCheck      string                 `json:"source_check"`
	IntegrityStatus  string                 `json:"integrity_status"`
	RegistryStatus   datasetregistry.Status `json:"registry_status"`
	ComparisonStatus string                 `json:"comparison_status"`
	VerifiedRows     int                    `json:"verified_rows"`
	SeriesCount      int                    `json:"series_count"`
	Series           []SeriesCoverage       `json:"series"`
	Warnings         []string               `json:"warnings"`
	Errors           []string               `json:"errors"`
}

type SeriesCoverage struct {
	Instrument  string    `json:"instrument"`
	Interval    string    `json:"interval"`
	CandleCount int       `json:"candle_count"`
	First       time.Time `json:"first_timestamp"`
	Last        time.Time `json:"last_timestamp"`
}

type PairComparison struct {
	ComparisonStatus           string             `json:"comparison_status"`
	Left                       string             `json:"left_dataset"`
	Right                      string             `json:"right_dataset"`
	SameDataset                bool               `json:"same_dataset"`
	SameManifestedSourceSHA256 bool               `json:"same_manifested_source_sha256"`
	Series                     []SeriesComparison `json:"series_comparisons"`
	Summary                    PairSummary        `json:"summary"`
}

type PairSummary struct {
	ComparableSeries    int `json:"comparable_series"`
	SharedTimestamps    int `json:"shared_timestamps"`
	LeftOnlyTimestamps  int `json:"left_only_timestamps"`
	RightOnlyTimestamps int `json:"right_only_timestamps"`
	IdenticalOverlaps   int `json:"identical_overlaps"`
	ConflictingOverlaps int `json:"conflicting_overlaps"`
	LeftOnlySeries      int `json:"left_only_series"`
	RightOnlySeries     int `json:"right_only_series"`
}

type SeriesComparison struct {
	Instrument          string           `json:"instrument"`
	Interval            string           `json:"interval"`
	LeftCount           int              `json:"left_candle_count"`
	RightCount          int              `json:"right_candle_count"`
	LeftFirst           *time.Time       `json:"left_first_timestamp,omitempty"`
	LeftLast            *time.Time       `json:"left_last_timestamp,omitempty"`
	RightFirst          *time.Time       `json:"right_first_timestamp,omitempty"`
	RightLast           *time.Time       `json:"right_last_timestamp,omitempty"`
	RangeRelation       string           `json:"range_relation"`
	SharedTimestamps    int              `json:"shared_timestamps"`
	LeftOnlyTimestamps  int              `json:"left_only_timestamps"`
	RightOnlyTimestamps int              `json:"right_only_timestamps"`
	IdenticalOverlaps   int              `json:"identical_overlaps"`
	ConflictingOverlaps int              `json:"conflicting_overlaps"`
	ConflictSamples     []ConflictSample `json:"conflict_samples"`
}

type ConflictSample struct {
	Timestamp       time.Time `json:"timestamp"`
	DifferingFields []string  `json:"differing_fields"`
}

type loadedDataset struct {
	candidate Candidate
	summary   DatasetSummary
	series    map[string][]marketdata.Candle
}

// Build verifies each candidate before reading its candles, then compares
// timestamp coverage and exact normalized candle values across each pair.
func Build(cfg Config) (Report, error) {
	if len(cfg.Candidates) < 2 {
		return Report{}, errors.New("at least two dataset candidates are required")
	}
	seenNames := make(map[string]bool, len(cfg.Candidates))
	loaded := make([]loadedDataset, 0, len(cfg.Candidates))
	for _, candidate := range cfg.Candidates {
		name := strings.TrimSpace(candidate.Name)
		if name == "" || strings.TrimSpace(candidate.DatasetPath) == "" {
			return Report{}, errors.New("each candidate requires a non-empty name and dataset path")
		}
		if seenNames[name] {
			return Report{}, fmt.Errorf("duplicate dataset candidate name %q", name)
		}
		seenNames[name] = true
		item, err := loadCandidate(candidate)
		if err != nil {
			return Report{}, fmt.Errorf("candidate %q: %w", name, err)
		}
		loaded = append(loaded, item)
	}

	report := Report{
		SchemaVersion: 1,
		GeneratedAt:   time.Now().UTC(),
		Selection: SelectionPolicy{
			AutomaticSelection: "NONE",
			DatasetMerging:     "DISABLED",
			Rule:               "This report compares local evidence only; it does not rank source authenticity, choose a dataset, or combine candles.",
		},
		Datasets:    make([]DatasetSummary, 0, len(loaded)),
		Comparisons: make([]PairComparison, 0, len(loaded)*(len(loaded)-1)/2),
		Limitations: []string{
			"SHA-256 verifies local byte integrity, not publisher identity or source authenticity",
			"matching source hashes show byte equality only; they do not establish that a source is authoritative or complete",
			"first/last timestamps describe coverage bounds, not continuous or exchange-calendar-complete history",
			"candle conflicts are exact-value differences after canonical CSV normalization; no tolerance or correction is applied",
			"conflict examples are capped at ten timestamps per instrument/interval; total conflict counts include all overlaps",
			"missing candles cannot be classified as missing exchange sessions without a trusted, separately supplied calendar",
			"the comparison does not merge datasets, resolve conflicts, choose a preferred source, or validate a strategy",
			"offline local-file comparison only; no broker connection, credentials, or orders",
		},
	}
	for _, item := range loaded {
		report.Datasets = append(report.Datasets, item.summary)
	}
	for i := 0; i < len(loaded); i++ {
		for j := i + 1; j < len(loaded); j++ {
			report.Comparisons = append(report.Comparisons, comparePair(loaded[i], loaded[j]))
		}
	}
	return report, nil
}

func loadCandidate(candidate Candidate) (loadedDataset, error) {
	prov, err := datasetprovenance.Verify(candidate.DatasetPath, candidate.SourcePath)
	if err != nil {
		return loadedDataset{}, fmt.Errorf("verify integrity: %w", err)
	}
	registry := datasetregistry.Inspect(candidate.DatasetPath)
	summary := DatasetSummary{
		Name: candidate.Name, DatasetPath: candidate.DatasetPath,
		DatasetID: prov.DatasetID, DatasetSHA256: prov.DatasetSHA256,
		SourceSHA256: prov.SourceSHA256, SourceFile: prov.SourceFile,
		SourceCheck: prov.SourceCheck, IntegrityStatus: prov.Integrity,
		RegistryStatus: registry.Status, ComparisonStatus: "BLOCKED_INTEGRITY", VerifiedRows: prov.VerifiedRows,
		Warnings: append([]string{}, prov.Warnings...), Errors: append([]string{}, prov.Errors...),
		Series: []SeriesCoverage{},
	}
	if prov.Integrity != "PASS" || registry.Status == datasetregistry.StatusRejected {
		if len(summary.Errors) == 0 {
			summary.Errors = append(summary.Errors, "dataset integrity or registry inspection did not pass")
		}
		return loadedDataset{candidate: candidate, summary: summary, series: map[string][]marketdata.Candle{}}, nil
	}
	path := filepath.Join(candidate.DatasetPath, "candles.csv")
	rows, csvReport, err := marketdata.ReadCSVWithOptions(path, marketdata.CSVReadOptions{TimestampConvention: marketdata.TimestampAtStart})
	if err != nil {
		return loadedDataset{}, fmt.Errorf("read verified candles: %w", err)
	}
	if len(csvReport.Issues) != 0 || csvReport.DuplicateCandles != 0 {
		return loadedDataset{}, errors.New("verified normalized candles unexpectedly contain invalid or duplicate rows")
	}
	series := make(map[string][]marketdata.Candle)
	for _, row := range rows {
		key := seriesKey(row.Instrument, row.Interval)
		series[key] = append(series[key], row)
	}
	keys := make([]string, 0, len(series))
	for key := range series {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		parts := strings.SplitN(key, "|", 2)
		data := series[key]
		summary.Series = append(summary.Series, SeriesCoverage{
			Instrument: parts[0], Interval: parts[1], CandleCount: len(data),
			First: data[0].Timestamp, Last: data[len(data)-1].Timestamp,
		})
	}
	summary.SeriesCount = len(summary.Series)
	summary.ComparisonStatus = "VERIFIED_FOR_COMPARISON"
	return loadedDataset{candidate: candidate, summary: summary, series: series}, nil
}

func comparePair(left, right loadedDataset) PairComparison {
	pair := PairComparison{
		ComparisonStatus: "COMPARABLE",
		Left:             left.candidate.Name, Right: right.candidate.Name,
		SameDataset:                left.summary.DatasetID != "" && left.summary.DatasetID == right.summary.DatasetID,
		SameManifestedSourceSHA256: left.summary.SourceSHA256 != "" && left.summary.SourceSHA256 == right.summary.SourceSHA256,
		Series:                     []SeriesComparison{},
	}
	if left.summary.IntegrityStatus != "PASS" || right.summary.IntegrityStatus != "PASS" {
		pair.ComparisonStatus = "BLOCKED_INTEGRITY"
		return pair
	}
	union := make(map[string]bool, len(left.series)+len(right.series))
	for key := range left.series {
		union[key] = true
	}
	for key := range right.series {
		union[key] = true
	}
	keys := make([]string, 0, len(union))
	for key := range union {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		leftRows, leftOK := left.series[key]
		rightRows, rightOK := right.series[key]
		parts := strings.SplitN(key, "|", 2)
		comparison := SeriesComparison{Instrument: parts[0], Interval: parts[1], LeftCount: len(leftRows), RightCount: len(rightRows), ConflictSamples: []ConflictSample{}}
		switch {
		case !leftOK:
			comparison.RangeRelation = "RIGHT_ONLY"
			pair.Summary.RightOnlySeries++
		case !rightOK:
			comparison.RangeRelation = "LEFT_ONLY"
			pair.Summary.LeftOnlySeries++
		default:
			pair.Summary.ComparableSeries++
			lf, ll := leftRows[0].Timestamp, leftRows[len(leftRows)-1].Timestamp
			rf, rl := rightRows[0].Timestamp, rightRows[len(rightRows)-1].Timestamp
			comparison.LeftFirst, comparison.LeftLast = &lf, &ll
			comparison.RightFirst, comparison.RightLast = &rf, &rl
			comparison.RangeRelation = rangeRelation(lf, ll, rf, rl)
			compareCandles(&comparison, leftRows, rightRows)
			pair.Summary.SharedTimestamps += comparison.SharedTimestamps
			pair.Summary.LeftOnlyTimestamps += comparison.LeftOnlyTimestamps
			pair.Summary.RightOnlyTimestamps += comparison.RightOnlyTimestamps
			pair.Summary.IdenticalOverlaps += comparison.IdenticalOverlaps
			pair.Summary.ConflictingOverlaps += comparison.ConflictingOverlaps
		}
		pair.Series = append(pair.Series, comparison)
	}
	return pair
}

func compareCandles(out *SeriesComparison, left, right []marketdata.Candle) {
	i, j := 0, 0
	for i < len(left) && j < len(right) {
		lt, rt := left[i].Timestamp.UTC(), right[j].Timestamp.UTC()
		if lt.Before(rt) {
			out.LeftOnlyTimestamps++
			i++
			continue
		}
		if rt.Before(lt) {
			out.RightOnlyTimestamps++
			j++
			continue
		}
		out.SharedTimestamps++
		diff := differingFields(left[i], right[j])
		if len(diff) == 0 {
			out.IdenticalOverlaps++
		} else {
			out.ConflictingOverlaps++
			if len(out.ConflictSamples) < maxConflictSamples {
				out.ConflictSamples = append(out.ConflictSamples, ConflictSample{Timestamp: left[i].Timestamp, DifferingFields: diff})
			}
		}
		i++
		j++
	}
	out.LeftOnlyTimestamps += len(left) - i
	out.RightOnlyTimestamps += len(right) - j
}

func differingFields(a, b marketdata.Candle) []string {
	fields := make([]string, 0, 7)
	if a.Open != b.Open {
		fields = append(fields, "open")
	}
	if a.High != b.High {
		fields = append(fields, "high")
	}
	if a.Low != b.Low {
		fields = append(fields, "low")
	}
	if a.Close != b.Close {
		fields = append(fields, "close")
	}
	if a.Volume != b.Volume {
		fields = append(fields, "volume")
	}
	if !sameOptionalFloat(a.Bid, b.Bid) {
		fields = append(fields, "bid")
	}
	if !sameOptionalFloat(a.Ask, b.Ask) {
		fields = append(fields, "ask")
	}
	return fields
}

func sameOptionalFloat(a, b *float64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func rangeRelation(lf, ll, rf, rl time.Time) string {
	if lf.Equal(rf) && ll.Equal(rl) {
		return "SAME_RANGE"
	}
	if !lf.After(rf) && !ll.Before(rl) {
		return "LEFT_RANGE_WIDER"
	}
	if !rf.After(lf) && !rl.Before(ll) {
		return "RIGHT_RANGE_WIDER"
	}
	if ll.Before(rf) || rl.Before(lf) {
		return "DISJOINT"
	}
	return "PARTIAL_OVERLAP"
}

func seriesKey(instrument, interval string) string {
	return strings.ToUpper(strings.TrimSpace(instrument)) + "|" + strings.ToLower(strings.TrimSpace(interval))
}

// WriteReport writes a new evidence report and refuses to overwrite an existing file.
func WriteReport(path string, report Report) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("report path is required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0750); err != nil {
		return err
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if _, err := file.Write(append(data, '\n')); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}
