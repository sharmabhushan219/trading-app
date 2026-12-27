package researchpipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"

	"trading-gate-offline-data-proof/internal/datasetprovenance"
	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/papersimulation"
	"trading-gate-offline-data-proof/internal/researchapproval"
)

// PaperConfigFactory wires the existing stock strategy and paper portfolio.
// It receives candles only after the pipeline's approval gate has passed and
// their dataset identity has been re-verified immediately before evaluation.
type PaperConfigFactory func(researchapproval.DatasetDecision, []marketdata.Candle, marketdata.Report) (papersimulation.Config, error)

// NewPaperEvaluator adapts the existing causal paper simulator to the
// research-pipeline Evaluator seam. The factory must provide the strategy,
// instrument master, audit window, availability resolver, and paper limits.
func NewPaperEvaluator(factory PaperConfigFactory) (Evaluator, error) {
	if factory == nil {
		return nil, errors.New("paper configuration factory is required")
	}
	return func(ctx context.Context, decision researchapproval.DatasetDecision) (json.RawMessage, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if decision.Status != researchapproval.StatusApproved {
			return nil, errors.New("paper evaluator refuses a dataset that is not approved")
		}
		if decision.DatasetPath == "" || decision.DatasetID == "" || decision.DatasetSHA256 == "" {
			return nil, errors.New("approved decision is missing dataset identity")
		}
		// Recheck the immutable dataset immediately before reading its candles.
		verified, err := datasetprovenance.Verify(decision.DatasetPath, "")
		if err != nil {
			return nil, fmt.Errorf("re-verify approved dataset: %w", err)
		}
		if verified.Integrity != "PASS" || verified.DatasetID != decision.DatasetID || verified.DatasetSHA256 != decision.DatasetSHA256 {
			return nil, errors.New("dataset identity or integrity changed after approval; evaluation refused")
		}
		candlesPath := filepath.Join(decision.DatasetPath, "candles.csv")
		candles, sourceReport, err := marketdata.ReadCSVWithOptions(candlesPath, marketdata.CSVReadOptions{TimestampConvention: marketdata.TimestampAtStart})
		if err != nil {
			return nil, fmt.Errorf("read approved canonical candles: %w", err)
		}
		if len(sourceReport.Issues) != 0 || sourceReport.DuplicateCandles != 0 || len(candles) == 0 {
			return nil, errors.New("approved canonical candles contain issues, duplicates, or no rows")
		}
		cfg, err := factory(decision, candles, sourceReport)
		if err != nil {
			return nil, fmt.Errorf("build causal paper configuration: %w", err)
		}
		cfg.Simulation.Candles = candles
		cfg.Simulation.SourceReport = sourceReport
		cfg.Dataset = &papersimulation.DatasetProvenance{DatasetID: verified.DatasetID, DatasetSHA256: verified.DatasetSHA256, DatasetPath: decision.DatasetPath}
		report, err := papersimulation.Run(ctx, cfg)
		if err != nil {
			return nil, fmt.Errorf("causal paper simulation: %w", err)
		}
		encoded, err := json.Marshal(report)
		if err != nil {
			return nil, fmt.Errorf("encode causal paper report: %w", err)
		}
		return encoded, nil
	}, nil
}
