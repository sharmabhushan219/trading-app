// Package datasetinvestigation produces field-level evidence for conflicting
// candles in verified local datasets. It never resolves or changes data.
package datasetinvestigation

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

type Candidate struct{ Name, DatasetPath, SourcePath string }
type Config struct{ Candidates []Candidate }
type Report struct {
	SchemaVersion       int               `json:"schema_version"`
	GeneratedAt         time.Time         `json:"generated_at"`
	InvestigationPolicy Policy            `json:"investigation_policy"`
	Datasets            []DatasetEvidence `json:"datasets"`
	Conflicts           []Conflict        `json:"conflicts"`
	Summary             Summary           `json:"summary"`
	Limitations         []string          `json:"limitations"`
}
type Policy struct {
	AutomaticResolution string `json:"automatic_resolution"`
	SourceRanking       string `json:"source_ranking"`
	DataMutation        string `json:"data_mutation"`
	Rule                string `json:"rule"`
}
type DatasetEvidence struct {
	Name           string                 `json:"name"`
	DatasetID      string                 `json:"dataset_id,omitempty"`
	DatasetSHA256  string                 `json:"dataset_sha256,omitempty"`
	ManifestSHA256 string                 `json:"manifest_sha256,omitempty"`
	SourceSHA256   string                 `json:"source_sha256,omitempty"`
	SourceFile     string                 `json:"source_file,omitempty"`
	SourceCheck    string                 `json:"source_check"`
	Integrity      string                 `json:"integrity_status"`
	RegistryStatus datasetregistry.Status `json:"registry_status"`
	VerifiedRows   int                    `json:"verified_rows"`
}
type Conflict struct {
	Instrument     string       `json:"instrument"`
	Interval       string       `json:"interval"`
	Timestamp      time.Time    `json:"timestamp"`
	LeftDataset    string       `json:"left_dataset"`
	RightDataset   string       `json:"right_dataset"`
	Differences    []Difference `json:"differences"`
	Classification string       `json:"classification"`
	Conclusion     string       `json:"conclusion"`
}
type Difference struct {
	Field          string   `json:"field"`
	LeftValue      *float64 `json:"left_value,omitempty"`
	RightValue     *float64 `json:"right_value,omitempty"`
	RightMinusLeft *float64 `json:"right_minus_left,omitempty"`
}
type Summary struct {
	Datasets            int `json:"datasets"`
	PairwiseComparisons int `json:"pairwise_comparisons"`
	Conflicts           int `json:"conflicts"`
	FieldsDiffering     int `json:"fields_differing"`
	BlockedDatasets     int `json:"blocked_datasets"`
}
type loaded struct {
	candidate Candidate
	evidence  DatasetEvidence
	rows      map[string]map[int64]marketdata.Candle
}

func Build(cfg Config) (Report, error) {
	if len(cfg.Candidates) < 2 {
		return Report{}, errors.New("at least two datasets are required")
	}
	names := map[string]bool{}
	items := make([]loaded, 0, len(cfg.Candidates))
	report := Report{SchemaVersion: 1, GeneratedAt: time.Now().UTC(), InvestigationPolicy: Policy{AutomaticResolution: "NONE", SourceRanking: "NONE", DataMutation: "PROHIBITED", Rule: "Report exact field-level differences from verified local datasets; do not infer which value is correct."}, Datasets: []DatasetEvidence{}, Conflicts: []Conflict{}, Limitations: []string{"hashes verify local byte integrity, not publisher identity or source authenticity", "matching source files do not establish authoritative prices or completeness", "differences are exact float-value comparisons after canonical CSV normalization; no tolerance is applied", "investigation does not correct, merge, rank, or select datasets", "missing sessions require a separately trusted exchange calendar", "offline local-file investigation only; no broker connection, credentials, or orders"}}
	for _, c := range cfg.Candidates {
		c.Name = strings.TrimSpace(c.Name)
		if c.Name == "" || strings.TrimSpace(c.DatasetPath) == "" {
			return Report{}, errors.New("each dataset requires a name and path")
		}
		if names[c.Name] {
			return Report{}, fmt.Errorf("duplicate dataset name %q", c.Name)
		}
		names[c.Name] = true
		p, err := datasetprovenance.Verify(c.DatasetPath, c.SourcePath)
		if err != nil {
			return Report{}, fmt.Errorf("verify %s: %w", c.Name, err)
		}
		reg := datasetregistry.Inspect(c.DatasetPath)
		e := DatasetEvidence{Name: c.Name, DatasetID: p.DatasetID, DatasetSHA256: p.DatasetSHA256, ManifestSHA256: p.ManifestSHA256, SourceSHA256: p.SourceSHA256, SourceFile: p.SourceFile, SourceCheck: p.SourceCheck, Integrity: p.Integrity, RegistryStatus: reg.Status, VerifiedRows: p.VerifiedRows}
		it := loaded{candidate: c, evidence: e, rows: map[string]map[int64]marketdata.Candle{}}
		if p.Integrity == "PASS" && reg.Status != datasetregistry.StatusRejected {
			rows, rr, readErr := marketdata.ReadCSVWithOptions(filepath.Join(c.DatasetPath, "candles.csv"), marketdata.CSVReadOptions{TimestampConvention: marketdata.TimestampAtStart})
			if readErr != nil {
				return Report{}, fmt.Errorf("read %s: %w", c.Name, readErr)
			}
			if len(rr.Issues) > 0 || rr.DuplicateCandles > 0 {
				return Report{}, fmt.Errorf("%s normalized candles contain issues or duplicates", c.Name)
			}
			for _, row := range rows {
				key := strings.ToUpper(row.Instrument) + "|" + strings.ToLower(row.Interval)
				if it.rows[key] == nil {
					it.rows[key] = map[int64]marketdata.Candle{}
				}
				it.rows[key][row.Timestamp.UTC().UnixNano()] = row
			}
		}
		if e.Integrity != "PASS" || reg.Status == datasetregistry.StatusRejected {
			report.Summary.BlockedDatasets++
		}
		report.Datasets = append(report.Datasets, e)
		items = append(items, it)
	}
	report.Summary.Datasets = len(items)
	report.Summary.PairwiseComparisons = len(items) * (len(items) - 1) / 2
	for i := 0; i < len(items); i++ {
		for j := i + 1; j < len(items); j++ {
			a, b := items[i], items[j]
			if a.evidence.Integrity != "PASS" || b.evidence.Integrity != "PASS" || a.evidence.RegistryStatus == datasetregistry.StatusRejected || b.evidence.RegistryStatus == datasetregistry.StatusRejected {
				continue
			}
			keys := map[string]bool{}
			for k := range a.rows {
				keys[k] = true
			}
			for k := range b.rows {
				keys[k] = true
			}
			ordered := make([]string, 0, len(keys))
			for k := range keys {
				ordered = append(ordered, k)
			}
			sort.Strings(ordered)
			for _, k := range ordered {
				left, right := a.rows[k], b.rows[k]
				for ts, lc := range left {
					rc, ok := right[ts]
					if !ok {
						continue
					}
					diffs := differences(lc, rc)
					if len(diffs) == 0 {
						continue
					}
					parts := strings.SplitN(k, "|", 2)
					report.Conflicts = append(report.Conflicts, Conflict{Instrument: parts[0], Interval: parts[1], Timestamp: lc.Timestamp, LeftDataset: a.candidate.Name, RightDataset: b.candidate.Name, Differences: diffs, Classification: classify(diffs), Conclusion: "UNRESOLVED — both values are preserved; available local evidence does not establish which value is correct."})
					report.Summary.Conflicts++
					report.Summary.FieldsDiffering += len(diffs)
				}
			}
		}
	}
	sort.Slice(report.Conflicts, func(i, j int) bool {
		a, b := report.Conflicts[i], report.Conflicts[j]
		if a.Instrument != b.Instrument {
			return a.Instrument < b.Instrument
		}
		if a.Interval != b.Interval {
			return a.Interval < b.Interval
		}
		if !a.Timestamp.Equal(b.Timestamp) {
			return a.Timestamp.Before(b.Timestamp)
		}
		if a.LeftDataset != b.LeftDataset {
			return a.LeftDataset < b.LeftDataset
		}
		return a.RightDataset < b.RightDataset
	})
	return report, nil
}
func differences(a, b marketdata.Candle) []Difference {
	fields := []struct {
		name string
		x, y float64
	}{{"open", a.Open, b.Open}, {"high", a.High, b.High}, {"low", a.Low, b.Low}, {"close", a.Close, b.Close}, {"volume", a.Volume, b.Volume}}
	out := []Difference{}
	for _, f := range fields {
		if f.x != f.y {
			delta := f.y - f.x
			out = append(out, Difference{Field: f.name, LeftValue: ptr(f.x), RightValue: ptr(f.y), RightMinusLeft: ptr(delta)})
		}
	}
	if !same(a.Bid, b.Bid) {
		out = append(out, optionalDifference("bid", a.Bid, b.Bid))
	}
	if !same(a.Ask, b.Ask) {
		out = append(out, optionalDifference("ask", a.Ask, b.Ask))
	}
	return out
}
func same(a, b *float64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
func ptr(v float64) *float64 { return &v }
func optionalDifference(name string, a, b *float64) Difference {
	d := Difference{Field: name, LeftValue: a, RightValue: b}
	if a != nil && b != nil {
		d.RightMinusLeft = ptr(*b - *a)
	}
	return d
}
func classify(d []Difference) string {
	price := false
	volume := false
	for _, x := range d {
		switch x.Field {
		case "open", "high", "low", "close", "bid", "ask":
			price = true
		case "volume":
			volume = true
		}
	}
	if price && volume {
		return "PRICE_AND_VOLUME_DIFFERENCE"
	}
	if price {
		return "PRICE_FIELD_DIFFERENCE"
	}
	return "VOLUME_DIFFERENCE"
}
func WriteReport(path string, r Report) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("output path is required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0750); err != nil {
		return err
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if _, err = f.Write(append(b, '\n')); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
