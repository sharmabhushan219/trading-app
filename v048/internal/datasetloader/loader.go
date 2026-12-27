// Package datasetloader loads only integrity-verified local cash-equity datasets.
// It performs no network access and is deliberately separate from providers.
package datasetloader

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/datasetregistry"
	"trading-gate-offline-data-proof/internal/instruments"
	"trading-gate-offline-data-proof/internal/marketdata"
)

var ErrDatasetNotUsable = errors.New("dataset is not eligible for simulation")

type Config struct {
	DatasetPath string
	Provider    string
	Symbol      string
	Interval    string
	Master      *instruments.Master
	Location    *time.Location
}

type Loaded struct {
	Inspection datasetregistry.Inspection `json:"inspection"`
	Provider   string                     `json:"provider"`
	Symbol     string                     `json:"symbol"`
	Interval   string                     `json:"interval"`
	Candles    []marketdata.Candle        `json:"candles"`
	Source     marketdata.Report          `json:"source_report"`
}

// Load verifies the dataset before opening candles.csv, then selects exactly one
// provider-resolved cash equity and interval. Warning/rejected datasets, unknown
// symbols, indexes, derivatives, and empty selections cannot reach simulation.
func Load(cfg Config) (Loaded, error) {
	if strings.TrimSpace(cfg.DatasetPath) == "" || strings.TrimSpace(cfg.Provider) == "" || strings.TrimSpace(cfg.Symbol) == "" || strings.TrimSpace(cfg.Interval) == "" {
		return Loaded{}, errors.New("dataset path, provider, symbol, and interval are required")
	}
	if cfg.Master == nil {
		return Loaded{}, errors.New("instrument master must not be nil")
	}
	inspection := datasetregistry.Inspect(cfg.DatasetPath)
	if inspection.Status != datasetregistry.StatusValid {
		return Loaded{Inspection: inspection}, fmt.Errorf("%w: status=%s errors=%v warnings=%v", ErrDatasetNotUsable, inspection.Status, inspection.Errors, inspection.Warnings)
	}
	instrument, err := cfg.Master.FindByProviderSymbol(cfg.Provider, cfg.Symbol)
	if err != nil {
		return Loaded{Inspection: inspection}, fmt.Errorf("resolve selected instrument: %w", err)
	}
	if instrument.Type != instruments.TypeEquity {
		return Loaded{Inspection: inspection}, fmt.Errorf("selected instrument %q has type %q; only cash equities are supported", instrument.TradingSymbol, instrument.Type)
	}
	location := cfg.Location
	if location == nil {
		location, err = time.LoadLocation("Asia/Kolkata")
		if err != nil {
			return Loaded{Inspection: inspection}, err
		}
	}
	dataPath := filepath.Join(cfg.DatasetPath, "candles.csv")
	all, report, err := marketdata.ReadCSVWithOptions(dataPath, marketdata.CSVReadOptions{Location: location, TimestampConvention: marketdata.TimestampAtStart})
	if err != nil {
		return Loaded{Inspection: inspection}, fmt.Errorf("read verified dataset candles: %w", err)
	}
	selected := make([]marketdata.Candle, 0)
	for _, candle := range all {
		if !strings.EqualFold(candle.Instrument, instrument.TradingSymbol) || !strings.EqualFold(candle.Interval, cfg.Interval) {
			continue
		}
		selected = append(selected, candle)
	}
	if len(selected) == 0 {
		return Loaded{Inspection: inspection}, fmt.Errorf("no candles found for cash equity %s at interval %s", instrument.TradingSymbol, cfg.Interval)
	}
	return Loaded{Inspection: inspection, Provider: strings.ToLower(strings.TrimSpace(cfg.Provider)), Symbol: instrument.TradingSymbol, Interval: strings.ToLower(strings.TrimSpace(cfg.Interval)), Candles: selected, Source: report}, nil
}
