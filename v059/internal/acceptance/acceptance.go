// Package acceptance runs an offline end-to-end acceptance profile over the
// project's synthetic fixtures. It exercises ingestion, provenance, approval,
// coverage, causal availability, and consolidated reporting. It never places
// orders, connects to brokers, or relaxes research approval requirements.
package acceptance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/coverageaudit"
	"trading-gate-offline-data-proof/internal/datasetaudit"
	"trading-gate-offline-data-proof/internal/datasetprovenance"
	"trading-gate-offline-data-proof/internal/datasetregistry"
	"trading-gate-offline-data-proof/internal/ingestion"
	"trading-gate-offline-data-proof/internal/instruments"
	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/replay"
	"trading-gate-offline-data-proof/internal/reproducibility"
	"trading-gate-offline-data-proof/internal/researchapproval"
	"trading-gate-offline-data-proof/internal/researchpipeline"
	"trading-gate-offline-data-proof/internal/researchreport"
	"trading-gate-offline-data-proof/internal/sessioncalendar"
	"trading-gate-offline-data-proof/internal/simulation"
)

const SchemaVersion = 1

// Config identifies local fixtures and a fresh output directory. DatasetPath
// and artifact paths are derived from OutputDir so one acceptance run is kept
// together as an auditable bundle.
type Config struct {
	SourcePath       string
	CoveragePath     string
	CalendarPath     string
	OutputDir        string
	MinimumDailyBars int
}

type Check struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

type Report struct {
	SchemaVersion      int       `json:"schema_version"`
	Status             string    `json:"status"`
	GeneratedAtUTC     time.Time `json:"generated_at_utc"`
	SourceSHA256       string    `json:"source_sha256"`
	DatasetID          string    `json:"dataset_id"`
	PipelineStatus     string    `json:"pipeline_status"`
	ApprovalStatus     string    `json:"approval_status"`
	EvaluationStatus   string    `json:"evaluation_status"`
	CoverageStatus     string    `json:"coverage_status"`
	ConsolidatedStatus string    `json:"consolidated_status"`
	ConsolidatedSHA256 string    `json:"consolidated_sha256"`
	CausalEventCount   int       `json:"causal_event_count"`
	CausalBatchCount   int       `json:"causal_batch_count"`
	Checks             []Check   `json:"checks"`
	Limitations        []string  `json:"limitations"`
	ReportSHA256       string    `json:"report_sha256"`
}

// Run executes a deliberately conservative acceptance profile. The supplied
// historical fixture must be below MinimumDailyBars so the acceptance run can
// prove that the approval gate blocks evaluation. The fixture is not used to
// claim strategy validation or historical performance.
func Run(ctx context.Context, cfg Config) (Report, error) {
	if ctx == nil {
		return Report{}, errors.New("acceptance context must not be nil")
	}
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	cfg.SourcePath = strings.TrimSpace(cfg.SourcePath)
	cfg.CoveragePath = strings.TrimSpace(cfg.CoveragePath)
	cfg.CalendarPath = strings.TrimSpace(cfg.CalendarPath)
	cfg.OutputDir = strings.TrimSpace(cfg.OutputDir)
	if cfg.SourcePath == "" || cfg.CoveragePath == "" || cfg.CalendarPath == "" || cfg.OutputDir == "" {
		return Report{}, errors.New("source, coverage input, calendar, and output directory are required")
	}
	if cfg.MinimumDailyBars <= 0 {
		cfg.MinimumDailyBars = 200
	}
	if err := os.MkdirAll(cfg.OutputDir, 0750); err != nil {
		return Report{}, fmt.Errorf("create acceptance output directory: %w", err)
	}

	datasetPath := filepath.Join(cfg.OutputDir, "datasets", "acceptance-fixture")
	pipelinePath := filepath.Join(cfg.OutputDir, "reports", "pipeline.json")
	coverageReportPath := filepath.Join(cfg.OutputDir, "reports", "coverage.json")
	consolidatedPath := filepath.Join(cfg.OutputDir, "reports", "consolidated.json")

	r := Report{SchemaVersion: SchemaVersion, Status: "PASS", GeneratedAtUTC: time.Now().UTC(), Checks: []Check{}, Limitations: []string{
		"this acceptance profile uses synthetic fixtures and deliberately expects a short-history dataset to be blocked",
		"the acceptance result validates software integration and fail-closed behavior, not strategy performance or predictive value",
		"coverage is measured only against the supplied synthetic calendar and does not establish authoritative exchange coverage",
		"hashes establish local byte identity, not source-provider authenticity or exchange authority",
		"offline local-file acceptance only; no broker connections, credentials, live feeds, derivatives, or external orders",
	}}
	add := func(name, detail string) {
		r.Checks = append(r.Checks, Check{Name: name, Status: "PASS", Detail: detail})
	}

	// 1. Ingestion: create a new immutable normalized dataset.
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	ingested, err := ingestion.IngestCSV(ingestion.Config{SourcePath: cfg.SourcePath, DatasetPath: datasetPath, TimestampConvention: marketdata.TimestampAtStart})
	if err != nil {
		return Report{}, fmt.Errorf("acceptance ingestion: %w", err)
	}
	r.DatasetID = ingested.Manifest.DatasetID
	r.SourceSHA256 = ingested.Manifest.SourceSHA256
	if ingested.Manifest.ValidRows <= 0 || ingested.Manifest.IssueCount != 0 || ingested.Manifest.DuplicateCandles != 0 {
		return Report{}, fmt.Errorf("acceptance fixture ingestion did not produce clean non-empty data: rows=%d issues=%d duplicates=%d", ingested.Manifest.ValidRows, ingested.Manifest.IssueCount, ingested.Manifest.DuplicateCandles)
	}
	add("dataset_ingestion", fmt.Sprintf("published %d normalized rows as %s", ingested.Manifest.ValidRows, ingested.Manifest.DatasetID))

	// 2. Provenance and registry must agree before approval can proceed.
	provenance, err := datasetprovenance.Verify(datasetPath, cfg.SourcePath)
	if err != nil {
		return Report{}, fmt.Errorf("acceptance provenance verification: %w", err)
	}
	registry := datasetregistry.Inspect(datasetPath)
	if provenance.Integrity != "PASS" || provenance.SourceCheck != "MATCH" || registry.Status != datasetregistry.StatusValid {
		return Report{}, fmt.Errorf("acceptance provenance/registry check failed: integrity=%s source=%s registry=%s", provenance.Integrity, provenance.SourceCheck, registry.Status)
	}
	add("provenance_and_registry", "manifest, normalized candles, source-byte fingerprint, and registry status agree")

	// 3. Approval must block this deliberately short-history fixture before the
	// evaluator callback is invoked. A passing result here means fail-closed
	// behavior was observed, not that the dataset is approved.
	evaluatorCalled := false
	pipeline, err := researchpipeline.Run(ctx, researchpipeline.Config{
		Approval:        researchapproval.Config{Candidates: []researchapproval.Candidate{{Name: "acceptance-fixture", DatasetPath: datasetPath, SourcePath: cfg.SourcePath}}, MinimumDailyBars: cfg.MinimumDailyBars},
		SelectedDataset: "acceptance-fixture",
		Evaluator: func(context.Context, researchapproval.DatasetDecision) (json.RawMessage, error) {
			evaluatorCalled = true
			return json.RawMessage(`{"unexpected":"evaluation callback invoked"}`), nil
		},
	})
	if err != nil {
		return Report{}, fmt.Errorf("acceptance approval pipeline: %w", err)
	}
	if pipeline.Status != researchpipeline.StatusBlocked || pipeline.EvaluationStatus != "NOT_STARTED" || evaluatorCalled {
		return Report{}, fmt.Errorf("fail-closed acceptance failed: status=%s evaluation=%s evaluator_called=%t", pipeline.Status, pipeline.EvaluationStatus, evaluatorCalled)
	}
	r.PipelineStatus, r.EvaluationStatus = pipeline.Status, pipeline.EvaluationStatus
	r.ApprovalStatus = researchapproval.StatusBlocked
	if err := researchpipeline.WriteReport(pipelinePath, pipeline); err != nil {
		return Report{}, fmt.Errorf("write acceptance pipeline report: %w", err)
	}
	add("approval_fail_closed", fmt.Sprintf("dataset blocked at %d daily rows per instrument; evaluator callback was not invoked", minimumObservedDailyBars(ingested)))

	// 4. Coverage is separately audited against an explicit calendar.
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		return Report{}, fmt.Errorf("load exchange timezone: %w", err)
	}
	coverageCandles, sourceReport, err := marketdata.ReadCSVWithOptions(cfg.CoveragePath, marketdata.CSVReadOptions{Location: loc, TimestampConvention: marketdata.TimestampAtStart})
	if err != nil {
		return Report{}, fmt.Errorf("read coverage fixture: %w", err)
	}
	if len(coverageCandles) == 0 || len(sourceReport.Issues) != 0 {
		return Report{}, fmt.Errorf("coverage fixture must contain valid candles without parse issues; rows=%d issues=%d", len(coverageCandles), len(sourceReport.Issues))
	}
	calendar, err := loadCalendar(cfg.CalendarPath)
	if err != nil {
		return Report{}, fmt.Errorf("load coverage calendar: %w", err)
	}
	coverage, err := coverageaudit.Audit(coverageCandles, coverageaudit.Config{Calendar: calendar})
	if err != nil {
		return Report{}, fmt.Errorf("run coverage audit: %w", err)
	}
	if coverage.SeriesCount == 0 || coverage.IssueCount != 0 || !hasIncompleteSeries(coverage) {
		return Report{}, fmt.Errorf("coverage acceptance expected clean-but-incomplete fixture evidence; series=%d issues=%d", coverage.SeriesCount, coverage.IssueCount)
	}
	r.CoverageStatus = "INCOMPLETE"
	if err := writeJSONNew(coverageReportPath, coverage); err != nil {
		return Report{}, fmt.Errorf("write acceptance coverage report: %w", err)
	}
	add("calendar_coverage_gap_detection", fmt.Sprintf("audited %d series; detected missing expected candles without malformed-data issues", coverage.SeriesCount))

	// 5. Exercise causal availability with two synthetic cash-equity 1-minute
	// candles. Each completed candle must be delivered only at its end time.
	events, batches, err := causalAvailabilityCheck(ctx)
	if err != nil {
		return Report{}, fmt.Errorf("causal availability acceptance: %w", err)
	}
	r.CausalEventCount, r.CausalBatchCount = events, batches
	add("causal_availability_ordering", fmt.Sprintf("%d events delivered in %d chronological batches, each after its candle completed", events, batches))

	// 6. Verify run identities are stable across creation timestamps and change
	// when the declared configuration fingerprint changes.
	if err := deterministicIdentityCheck(); err != nil {
		return Report{}, fmt.Errorf("reproducibility acceptance: %w", err)
	}
	add("deterministic_run_identity", "identical declared inputs produced the same run ID across creation times; changed configuration produced a different ID")

	// 7. Consolidate the actual pipeline and coverage artifacts and read them
	// back through their verifier.
	consolidated, err := researchreport.Build(researchreport.Config{PipelinePath: pipelinePath, CoveragePath: coverageReportPath})
	if err != nil {
		return Report{}, fmt.Errorf("build acceptance consolidated report: %w", err)
	}
	if consolidated.Status != "BLOCKED_BY_RESEARCH_APPROVAL" || consolidated.Validation != "NOT_ESTABLISHED" || consolidated.Coverage == nil || consolidated.Coverage.IncompleteSeries == 0 {
		return Report{}, errors.New("consolidated report did not preserve blocked approval, incomplete coverage, and NOT_ESTABLISHED validation")
	}
	if err := researchreport.WriteReport(consolidatedPath, consolidated); err != nil {
		return Report{}, fmt.Errorf("write consolidated acceptance report: %w", err)
	}
	loaded, err := researchreport.ReadReport(consolidatedPath)
	if err != nil {
		return Report{}, fmt.Errorf("verify consolidated acceptance report: %w", err)
	}
	r.ConsolidatedStatus, r.ConsolidatedSHA256 = loaded.Status, loaded.ReportSHA256
	add("consolidated_report_integrity", "consolidated artifact passed SHA-256 verification and retained blocked/incomplete/not-established statuses")

	// 8. A modified copy of the normalized candles must fail integrity checks.
	tamperedPath := filepath.Join(cfg.OutputDir, "checks", "tampered-dataset")
	if err := copyDataset(datasetPath, tamperedPath); err != nil {
		return Report{}, fmt.Errorf("prepare tamper probe: %w", err)
	}
	candlesFile := filepath.Join(tamperedPath, "candles.csv")
	f, err := os.OpenFile(candlesFile, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return Report{}, fmt.Errorf("open tamper probe candles: %w", err)
	}
	_, writeErr := f.WriteString("\n")
	closeErr := f.Close()
	if writeErr != nil {
		return Report{}, fmt.Errorf("tamper probe write: %w", writeErr)
	}
	if closeErr != nil {
		return Report{}, fmt.Errorf("tamper probe close: %w", closeErr)
	}
	tampered, err := datasetprovenance.Verify(tamperedPath, cfg.SourcePath)
	if err != nil {
		return Report{}, fmt.Errorf("verify tamper probe: %w", err)
	}
	if tampered.Integrity == "PASS" {
		return Report{}, errors.New("tampered dataset unexpectedly passed provenance verification")
	}
	add("dataset_tamper_detection", "modified normalized candle bytes were rejected by provenance verification")

	// 9. Immutable evidence writers must refuse to replace an existing report.
	if err := researchpipeline.WriteReport(pipelinePath, pipeline); err == nil {
		return Report{}, errors.New("pipeline report writer unexpectedly overwrote an existing artifact")
	}
	if err := researchreport.WriteReport(consolidatedPath, consolidated); err == nil {
		return Report{}, errors.New("consolidated report writer unexpectedly overwrote an existing artifact")
	}
	add("evidence_no_overwrite", "pipeline and consolidated evidence writers refused to overwrite existing artifacts")

	r.Status = "PASS"
	if err := seal(&r); err != nil {
		return Report{}, err
	}
	return r, nil
}

func minimumObservedDailyBars(result ingestion.Result) int {
	counts := make(map[string]int)
	rows, _, err := marketdata.ReadCSVWithOptions(filepath.Join(result.DatasetPath, "candles.csv"), marketdata.CSVReadOptions{TimestampConvention: marketdata.TimestampAtStart})
	if err != nil {
		return 0
	}
	for _, row := range rows {
		if strings.EqualFold(row.Interval, "1d") || strings.EqualFold(row.Interval, "day") {
			counts[strings.ToUpper(row.Instrument)]++
		}
	}
	minimum := 0
	for _, count := range counts {
		if minimum == 0 || count < minimum {
			minimum = count
		}
	}
	return minimum
}

func loadCalendar(path string) (*sessioncalendar.Calendar, error) {
	return sessioncalendar.LoadJSON(path)
}

func hasIncompleteSeries(report coverageaudit.Report) bool {
	for _, series := range report.Series {
		if series.Status == "INCOMPLETE" || series.Status == "INCOMPLETE_PERIOD_COVERAGE" {
			return true
		}
	}
	return false
}

func causalAvailabilityCheck(ctx context.Context) (int, int, error) {
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		return 0, 0, err
	}
	date := time.Date(2026, 12, 18, 0, 0, 0, 0, loc)
	master, err := instruments.NewMaster([]instruments.Instrument{{
		Provider: "fixture", Exchange: "NSE", Segment: "NSE-EQ", TradingSymbol: "INFY",
		Token: "ACCEPTANCE-INFY", Type: instruments.TypeEquity, LotSize: 1, TickSize: 0.05,
	}}, loc)
	if err != nil {
		return 0, 0, err
	}
	candles := []marketdata.Candle{
		{Instrument: "INFY", Interval: "1m", Timestamp: date.Add(9*time.Hour + 15*time.Minute), Open: 100, High: 101, Low: 99, Close: 100.5, Volume: 10},
		{Instrument: "INFY", Interval: "1m", Timestamp: date.Add(9*time.Hour + 16*time.Minute), Open: 100.5, High: 102, Low: 100, Close: 101.5, Volume: 12},
	}
	cfg := simulation.Config{Provider: "fixture", Master: master, Candles: candles,
		SourceReport: marketdata.Report{RowsRead: 2, ValidRows: 2},
		Audit: datasetaudit.Config{Provider: "fixture", SessionDate: date, WindowStart: "09:15", WindowEnd: "09:17", Location: loc,
			ExpectedSeries: []datasetaudit.SeriesKey{{Instrument: "INFY", Interval: "1m"}}}}
	lastAvailable := time.Time{}
	events, batches := 0, 0
	result, err := simulation.RunCausal(ctx, cfg, replay.FixedIntradayAvailabilityResolver{}, func(_ context.Context, batch replay.EventBatch) error {
		if batch.Sequence != batches+1 || !lastAvailable.IsZero() && !batch.AvailableAt.After(lastAvailable) {
			return fmt.Errorf("causal batches are not strictly chronological at sequence %d", batch.Sequence)
		}
		if len(batch.Events) == 0 {
			return errors.New("causal batch must contain at least one event")
		}
		for _, event := range batch.Events {
			if !event.AvailableAt.Equal(batch.AvailableAt) || !event.AvailableAt.After(event.Timestamp) {
				return fmt.Errorf("event %d was exposed before candle completion", event.Sequence)
			}
			want := event.Timestamp.Add(time.Minute)
			if !event.AvailableAt.Equal(want) {
				return fmt.Errorf("1-minute candle availability %s does not match expected completion %s", event.AvailableAt, want)
			}
			events++
		}
		batches++
		lastAvailable = batch.AvailableAt
		return nil
	})
	if err != nil {
		return events, batches, err
	}
	if result.Status != "PASS" || result.CausalReplay == nil || result.CausalReplay.EventCount != 2 || result.CausalReplay.BatchCount != 2 {
		return events, batches, fmt.Errorf("unexpected causal replay summary: status=%s summary=%+v", result.Status, result.CausalReplay)
	}
	return events, batches, nil
}

func deterministicIdentityCheck() error {
	spec := reproducibility.RunSpec{
		DatasetID: "sha256:acceptance-fixture", DatasetSHA256: strings.Repeat("a", 64),
		ApprovalSHA256: strings.Repeat("b", 64), StrategyName: "acceptance-fixture-strategy",
		StrategyConfigSHA256: strings.Repeat("c", 64), Mode: "OFFLINE_SYNTHETIC_PAPER_SIMULATION",
		CodeVersion: "v0.53", SessionDates: []string{"2026-12-18"},
		Inputs: []reproducibility.InputFingerprint{{Role: "instrument_master", SHA256: strings.Repeat("d", 64)}},
	}
	first, err := reproducibility.BuildManifest(spec, time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC))
	if err != nil {
		return err
	}
	second, err := reproducibility.BuildManifest(spec, time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC))
	if err != nil {
		return err
	}
	if first.RunID != second.RunID {
		return errors.New("identical declared inputs produced different run IDs across creation times")
	}
	changed := spec
	changed.StrategyConfigSHA256 = strings.Repeat("e", 64)
	third, err := reproducibility.BuildManifest(changed, first.CreatedAt)
	if err != nil {
		return err
	}
	if first.RunID == third.RunID {
		return errors.New("changed strategy configuration did not change run identity")
	}
	return nil
}

func copyDataset(source, destination string) error {
	if _, err := os.Lstat(destination); err == nil {
		return fmt.Errorf("tamper-probe destination already exists: %s", destination)
	} else if !os.IsNotExist(err) {
		return err
	}
	return filepath.Walk(source, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		target := filepath.Join(destination, rel)
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing to copy symlink in dataset: %s", path)
		}
		if info.IsDir() {
			return os.MkdirAll(target, 0750)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("unsupported dataset file type: %s", path)
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(out, in)
		closeErr := out.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	})
}

func writeJSONNew(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0750); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if _, err := file.Write(append(data, '\n')); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

func seal(report *Report) error {
	report.ReportSHA256 = ""
	data, err := json.Marshal(report)
	if err != nil {
		return err
	}
	digest := sha256.Sum256(data)
	report.ReportSHA256 = hex.EncodeToString(digest[:])
	return nil
}

// Verify checks the acceptance summary's digest and required status fields.
func Verify(report Report) error {
	if report.SchemaVersion != SchemaVersion || report.Status != "PASS" {
		return errors.New("acceptance report has unsupported schema or non-PASS status")
	}
	if report.PipelineStatus != researchpipeline.StatusBlocked || report.EvaluationStatus != "NOT_STARTED" || report.ApprovalStatus != researchapproval.StatusBlocked {
		return errors.New("acceptance report does not preserve the fail-closed approval outcome")
	}
	if report.CoverageStatus != "INCOMPLETE" || report.ConsolidatedStatus != "BLOCKED_BY_RESEARCH_APPROVAL" || report.ConsolidatedSHA256 == "" {
		return errors.New("acceptance report is missing expected quality or consolidated-report evidence")
	}
	if len(report.Checks) < 8 {
		return errors.New("acceptance report is missing required checks")
	}
	for _, check := range report.Checks {
		if check.Name == "" || check.Status != "PASS" {
			return errors.New("acceptance report contains an incomplete or failed check")
		}
	}
	stored := report.ReportSHA256
	copy := report
	if err := seal(&copy); err != nil {
		return err
	}
	if len(stored) != 64 || !strings.EqualFold(stored, copy.ReportSHA256) {
		return errors.New("acceptance report SHA-256 does not match its contents")
	}
	return nil
}

// WriteReport creates a new acceptance artifact without overwriting evidence.
func WriteReport(path string, report Report) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("acceptance report output path is required")
	}
	if err := Verify(report); err != nil {
		return err
	}
	return writeJSONNew(path, report)
}

// ReadReport decodes and verifies an acceptance artifact.
func ReadReport(path string) (Report, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Report{}, err
	}
	var report Report
	if err := json.Unmarshal(data, &report); err != nil {
		return Report{}, err
	}
	if err := Verify(report); err != nil {
		return Report{}, err
	}
	return report, nil
}
