// Package researchapproval evaluates whether immutable local datasets meet
// explicit prerequisites for exploratory research. It never edits, merges,
// corrects, or selects candle values.
package researchapproval

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/conflictreview"
	"trading-gate-offline-data-proof/internal/datasetinvestigation"
	"trading-gate-offline-data-proof/internal/datasetprovenance"
	"trading-gate-offline-data-proof/internal/datasetregistry"
	"trading-gate-offline-data-proof/internal/marketdata"
)

const (
	StatusApproved = "APPROVED_FOR_EXPLORATORY_RESEARCH"
	StatusBlocked  = "BLOCKED"
)

type Candidate struct {
	Name        string `json:"name"`
	DatasetPath string `json:"dataset_path"`
	SourcePath  string `json:"source_path"`
}

type Config struct {
	Candidates       []Candidate
	ReviewLogPath    string
	MinimumDailyBars int
}

type DatasetDecision struct {
	Name             string   `json:"name"`
	DatasetPath      string   `json:"dataset_path"`
	DatasetID        string   `json:"dataset_id,omitempty"`
	DatasetSHA256    string   `json:"dataset_sha256,omitempty"`
	ManifestSHA256   string   `json:"manifest_sha256,omitempty"`
	SourceCheck      string   `json:"source_check"`
	Integrity        string   `json:"integrity_status"`
	RegistryStatus   string   `json:"registry_status"`
	VerifiedRows     int      `json:"verified_rows"`
	DailyRows        int      `json:"daily_rows"`
	InstrumentCount  int      `json:"instrument_count"`
	MinimumDailyBars int      `json:"minimum_daily_bars_required"`
	MinimumBarsMet   bool     `json:"minimum_daily_bars_met"`
	Status           string   `json:"status"`
	Reasons          []string `json:"reasons"`
}

type ConflictDecision struct {
	ConflictID       string    `json:"conflict_id"`
	LeftDataset      string    `json:"left_dataset"`
	RightDataset     string    `json:"right_dataset"`
	LeftDatasetID    string    `json:"left_dataset_id"`
	RightDatasetID   string    `json:"right_dataset_id"`
	Instrument       string    `json:"instrument"`
	Interval         string    `json:"interval"`
	Timestamp        time.Time `json:"timestamp"`
	ReviewSequence   uint64    `json:"review_sequence,omitempty"`
	ReviewOutcome    string    `json:"review_outcome"`
	SupportedDataset string    `json:"supported_dataset,omitempty"`
	Disposition      string    `json:"disposition"`
	Reason           string    `json:"reason"`
}

type Report struct {
	SchemaVersion            int                `json:"schema_version"`
	GeneratedAt              time.Time          `json:"generated_at"`
	ApprovalPolicy           string             `json:"approval_policy"`
	AutomaticDataSelection   string             `json:"automatic_data_selection"`
	CandleMutation           string             `json:"candle_mutation"`
	StrictStrategyValidation string             `json:"strict_strategy_validation"`
	Datasets                 []DatasetDecision  `json:"datasets"`
	Conflicts                []ConflictDecision `json:"conflicts"`
	ReviewEventsVerified     int                `json:"review_events_verified"`
	ApprovedDatasets         int                `json:"approved_datasets"`
	BlockedDatasets          int                `json:"blocked_datasets"`
	Limitations              []string           `json:"limitations"`
}

type reviewKey struct {
	conflictID, leftID, rightID, instrument, interval string
	timestamp                                         int64
}

func Build(cfg Config) (Report, error) {
	if len(cfg.Candidates) == 0 {
		return Report{}, errors.New("at least one dataset candidate is required")
	}
	if cfg.MinimumDailyBars <= 0 {
		cfg.MinimumDailyBars = 200
	}
	report := Report{
		SchemaVersion:            1,
		GeneratedAt:              time.Now().UTC(),
		ApprovalPolicy:           "Approve a dataset for exploratory research only when provenance and registry checks pass, source bytes match, per-instrument daily depth meets the configured minimum, and every overlapping candle conflict is explicitly reviewed in favour of that exact dataset.",
		AutomaticDataSelection:   "PROHIBITED",
		CandleMutation:           "PROHIBITED",
		StrictStrategyValidation: "NOT_ESTABLISHED",
		Datasets:                 []DatasetDecision{},
		Conflicts:                []ConflictDecision{},
		Limitations: []string{
			"a passing SHA-256 and source byte match do not authenticate the publisher or prove that prices are authoritative",
			"the daily-bar minimum is a configurable screening threshold, not proof of listing-to-date history or lifetime all-time-high coverage",
			"this gate does not assess exchange-calendar completeness; supply separately validated calendar evidence in the research-readiness workflow",
			"absence of conflicts between the supplied candidates does not prove that no other source disagrees",
			"review outcomes are human audit annotations; this gate does not independently validate the evidence described by a reviewer",
			"approval means exploratory-research prerequisites only; it is not strategy validation, a profitability claim, or permission for real-world orders",
			"offline local-file workflow only; no broker connection, credentials, live data, derivatives, or orders",
		},
	}

	seenNames := map[string]bool{}
	seenDatasetIDs := map[string]string{}
	invCandidates := make([]datasetinvestigation.Candidate, 0, len(cfg.Candidates))
	decisions := make(map[string]*DatasetDecision, len(cfg.Candidates))
	for _, c := range cfg.Candidates {
		c.Name = strings.TrimSpace(c.Name)
		c.DatasetPath = strings.TrimSpace(c.DatasetPath)
		c.SourcePath = strings.TrimSpace(c.SourcePath)
		if c.Name == "" || c.DatasetPath == "" {
			return Report{}, errors.New("each candidate requires a name and dataset path")
		}
		if seenNames[c.Name] {
			return Report{}, fmt.Errorf("duplicate candidate name %q", c.Name)
		}
		seenNames[c.Name] = true
		invCandidates = append(invCandidates, datasetinvestigation.Candidate{Name: c.Name, DatasetPath: c.DatasetPath, SourcePath: c.SourcePath})

		prov, err := datasetprovenance.Verify(c.DatasetPath, c.SourcePath)
		if err != nil {
			return Report{}, fmt.Errorf("verify candidate %s: %w", c.Name, err)
		}
		reg := datasetregistry.Inspect(c.DatasetPath)
		if prov.DatasetID != "" {
			if previous, exists := seenDatasetIDs[prov.DatasetID]; exists {
				return Report{}, fmt.Errorf("candidates %q and %q refer to the same dataset ID %s", previous, c.Name, prov.DatasetID)
			}
			seenDatasetIDs[prov.DatasetID] = c.Name
		}
		d := DatasetDecision{
			Name: c.Name, DatasetPath: c.DatasetPath,
			DatasetID: prov.DatasetID, DatasetSHA256: prov.DatasetSHA256,
			ManifestSHA256: prov.ManifestSHA256, SourceCheck: prov.SourceCheck,
			Integrity: prov.Integrity, RegistryStatus: string(reg.Status),
			VerifiedRows: prov.VerifiedRows, MinimumDailyBars: cfg.MinimumDailyBars,
			Status: StatusBlocked, Reasons: []string{},
		}
		if prov.Integrity != "PASS" {
			d.Reasons = append(d.Reasons, "dataset provenance/integrity verification did not pass")
		}
		if reg.Status != datasetregistry.StatusValid {
			d.Reasons = append(d.Reasons, "dataset registry status is not valid (warnings and rejected datasets fail closed)")
		}
		if prov.SourceCheck != "MATCH" {
			d.Reasons = append(d.Reasons, "the supplied original source file did not produce a matching source hash")
		}
		if prov.Integrity == "PASS" && reg.Status != datasetregistry.StatusRejected {
			rows, rr, readErr := marketdata.ReadCSVWithOptions(filepath.Join(c.DatasetPath, "candles.csv"), marketdata.CSVReadOptions{TimestampConvention: marketdata.TimestampAtStart})
			if readErr != nil {
				return Report{}, fmt.Errorf("read verified candles for %s: %w", c.Name, readErr)
			}
			if len(rr.Issues) > 0 || rr.DuplicateCandles > 0 {
				d.Reasons = append(d.Reasons, "normalized candle file contains issues or duplicate rows")
			} else {
				counts := map[string]int{}
				for _, row := range rows {
					if strings.EqualFold(row.Interval, "1d") || strings.EqualFold(row.Interval, "day") {
						counts[strings.ToUpper(row.Instrument)]++
						d.DailyRows++
					}
				}
				d.InstrumentCount = len(counts)
				d.MinimumBarsMet = len(counts) > 0
				for symbol, count := range counts {
					if count < cfg.MinimumDailyBars {
						d.MinimumBarsMet = false
						d.Reasons = append(d.Reasons, fmt.Sprintf("%s has %d daily bars; %d required", symbol, count, cfg.MinimumDailyBars))
					}
				}
				if len(counts) == 0 {
					d.Reasons = append(d.Reasons, "no daily candles are available for the minimum-history check")
				}
			}
		}
		decisions[c.Name] = &d
		report.Datasets = append(report.Datasets, d)
	}

	// Reviews are loaded only after validating their entire hash chain.
	reviews := map[reviewKey]conflictreview.Event{}
	if strings.TrimSpace(cfg.ReviewLogPath) != "" {
		events, err := conflictreview.Read(cfg.ReviewLogPath)
		if err != nil {
			return Report{}, fmt.Errorf("verify review log: %w", err)
		}
		report.ReviewEventsVerified = len(events)
		for _, event := range events {
			r := event.Review
			key := makeReviewKey(r.ConflictID, r.LeftDatasetID, r.RightDatasetID, r.Instrument, r.Interval, r.Timestamp)
			// Append-only history: the latest matching review is the current disposition.
			reviews[key] = event
		}
	}

	if len(cfg.Candidates) >= 2 {
		investigation, err := datasetinvestigation.Build(datasetinvestigation.Config{Candidates: invCandidates})
		if err != nil {
			return Report{}, fmt.Errorf("investigate candidate conflicts: %w", err)
		}
		idByName := map[string]string{}
		for _, item := range investigation.Datasets {
			idByName[item.Name] = item.DatasetID
		}
		for _, conflict := range investigation.Conflicts {
			leftID, rightID := idByName[conflict.LeftDataset], idByName[conflict.RightDataset]
			id := ConflictID(conflict.LeftDataset, conflict.RightDataset, conflict.Instrument, conflict.Interval, conflict.Timestamp)
			key := makeReviewKey(id, leftID, rightID, conflict.Instrument, conflict.Interval, conflict.Timestamp)
			decision := ConflictDecision{
				ConflictID: id, LeftDataset: conflict.LeftDataset, RightDataset: conflict.RightDataset,
				LeftDatasetID: leftID, RightDatasetID: rightID,
				Instrument: conflict.Instrument, Interval: conflict.Interval, Timestamp: conflict.Timestamp,
				ReviewOutcome: "UNREVIEWED", Disposition: "BLOCK_BOTH",
				Reason: "no review matching the exact conflict ID, dataset IDs, instrument, interval, and timestamp was found",
			}
			if event, ok := reviews[key]; ok {
				decision.ReviewSequence = event.Sequence
				decision.ReviewOutcome = event.Review.Outcome
				switch event.Review.Outcome {
				case conflictreview.OutcomeLeftSupported:
					decision.Disposition = "LEFT_DATASET_SUPPORTED"
					decision.SupportedDataset = conflict.LeftDataset
					decision.Reason = "latest exact-key human review supports the left dataset; evidence itself is not independently authenticated"
					if d := decisions[conflict.RightDataset]; d != nil {
						d.Reasons = append(d.Reasons, "conflict "+id+" was reviewed in favour of the other dataset")
					}
				case conflictreview.OutcomeRightSupported:
					decision.Disposition = "RIGHT_DATASET_SUPPORTED"
					decision.SupportedDataset = conflict.RightDataset
					decision.Reason = "latest exact-key human review supports the right dataset; evidence itself is not independently authenticated"
					if d := decisions[conflict.LeftDataset]; d != nil {
						d.Reasons = append(d.Reasons, "conflict "+id+" was reviewed in favour of the other dataset")
					}
				default:
					decision.Reason = "latest exact-key review does not support either dataset; both remain blocked for this conflict"
					if d := decisions[conflict.LeftDataset]; d != nil {
						d.Reasons = append(d.Reasons, "conflict "+id+" is not resolved in favour of this dataset")
					}
					if d := decisions[conflict.RightDataset]; d != nil {
						d.Reasons = append(d.Reasons, "conflict "+id+" is not resolved in favour of this dataset")
					}
				}
			} else {
				if d := decisions[conflict.LeftDataset]; d != nil {
					d.Reasons = append(d.Reasons, "conflict "+id+" has no exact-key review")
				}
				if d := decisions[conflict.RightDataset]; d != nil {
					d.Reasons = append(d.Reasons, "conflict "+id+" has no exact-key review")
				}
			}
			report.Conflicts = append(report.Conflicts, decision)
		}
	}

	for i := range report.Datasets {
		d := &report.Datasets[i]
		// Conflict processing updates the per-candidate working decisions. Copy
		// those reasons into the report before assigning the final status.
		if working := decisions[d.Name]; working != nil {
			d.Reasons = append([]string{}, working.Reasons...)
		}
		if len(d.Reasons) == 0 {
			d.Status = StatusApproved
			report.ApprovedDatasets++
		} else {
			d.Status = StatusBlocked
			report.BlockedDatasets++
			sort.Strings(d.Reasons)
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
		return a.Timestamp.Before(b.Timestamp)
	})
	return report, nil
}

// ConflictID is stable for a dataset-name pair and exact candle key. Dataset
// IDs are separately bound into the review key, so replacing either dataset
// invalidates an earlier review even if its human-readable ID is unchanged.
func ConflictID(leftName, rightName, instrument, interval string, ts time.Time) string {
	clean := func(s string) string {
		s = strings.TrimSpace(s)
		s = strings.NewReplacer("/", "-", "\\", "-", " ", "_").Replace(s)
		return s
	}
	keyTime := ts.Format("2006-01-02")
	if strings.ToLower(clean(interval)) != "1d" && strings.ToLower(clean(interval)) != "day" {
		keyTime = ts.Format("2006-01-02T150405Z0700")
	}
	return fmt.Sprintf("%s-%s-%s-%s-%s", strings.ToUpper(clean(instrument)), strings.ToLower(clean(interval)), keyTime, clean(leftName), clean(rightName))
}

func makeReviewKey(id, leftID, rightID, instrument, interval string, ts time.Time) reviewKey {
	return reviewKey{id, leftID, rightID, strings.ToUpper(instrument), strings.ToLower(interval), ts.UTC().UnixNano()}
}

func WriteReport(path string, report Report) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("output path is required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0750); err != nil {
		return err
	}
	b, err := json.MarshalIndent(report, "", "  ")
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
