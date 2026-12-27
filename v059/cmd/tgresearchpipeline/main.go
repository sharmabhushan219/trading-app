// tgresearchpipeline runs the fail-closed approval stage for one selected
// dataset. A causal evaluator is supplied by application integration code.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/papertrading"
	"trading-gate-offline-data-proof/internal/researchapproval"
	"trading-gate-offline-data-proof/internal/researchpipeline"
)

type pairs []string

func (p *pairs) String() string     { return strings.Join(*p, ",") }
func (p *pairs) Set(v string) error { *p = append(*p, v); return nil }
func pair(v string) (string, string, error) {
	a, b, ok := strings.Cut(v, "=")
	a, b = strings.TrimSpace(a), strings.TrimSpace(b)
	if !ok || a == "" || b == "" {
		return "", "", fmt.Errorf("expected name=value, got %q", v)
	}
	return a, b, nil
}
func main() {
	var datasets, sources pairs
	flag.Var(&datasets, "dataset", "candidate name=dataset-directory (repeatable)")
	flag.Var(&sources, "source", "candidate name=original-source-file (repeatable)")
	selected := flag.String("select", "", "candidate name to evaluate")
	reviews := flag.String("reviews", "", "optional append-only conflict review JSONL")
	minimum := flag.Int("minimum-daily-bars", 200, "minimum daily bars per instrument")
	output := flag.String("output", "output/research/pipeline-v046.json", "new pipeline report path")
	masterPath := flag.String("instrument-master", "", "normalized local instrument master CSV; enables the stock paper evaluator")
	dailyPath := flag.String("daily-history", "", "completed daily history CSV")
	weeklyPath := flag.String("weekly-history", "", "completed weekly history CSV")
	monthlyPath := flag.String("monthly-history", "", "completed monthly history CSV")
	symbolsFlag := flag.String("symbols", "", "comma-separated cash-equity symbols to evaluate")
	sessionFlag := flag.String("session-date", "", "single exchange session date YYYY-MM-DD (mutually exclusive with --session-dates)")
	sessionDatesFlag := flag.String("session-dates", "", "comma-separated chronological exchange session dates YYYY-MM-DD; enables persistent multi-session paper evaluation")
	windowStart := flag.String("window-start", "15:09", "audited candle-start window inclusive (HH:MM)")
	windowEnd := flag.String("window-end", "15:11", "audited candle-start window exclusive (HH:MM)")
	startingCash := flag.String("starting-paper-cash", "1000000.00", "synthetic starting paper cash in rupees")
	quantity := flag.Int64("entry-quantity", 1, "synthetic paper entry quantity")
	provider := flag.String("provider", "fixture", "provider key used by the local instrument master")
	maxOrder := flag.String("risk-max-order", "100000.00", "paper max order value in rupees")
	maxPosition := flag.String("risk-max-position", "100000.00", "paper max position value in rupees")
	maxGross := flag.String("risk-max-gross", "200000.00", "paper max gross exposure in rupees")
	maxDailyLoss := flag.String("risk-max-daily-loss", "10000.00", "paper max daily loss in rupees")
	flag.Parse()
	if *selected == "" || len(datasets) == 0 || len(datasets) != len(sources) || *minimum <= 0 {
		log.Fatal("provide --select, matching --dataset/--source pairs, and a positive --minimum-daily-bars")
	}
	sourceMap := map[string]string{}
	for _, v := range sources {
		n, p, e := pair(v)
		if e != nil {
			log.Fatal(e)
		}
		if _, ok := sourceMap[n]; ok {
			log.Fatalf("duplicate source %q", n)
		}
		sourceMap[n] = p
	}
	cfg := researchapproval.Config{ReviewLogPath: *reviews, MinimumDailyBars: *minimum}
	for _, v := range datasets {
		n, p, e := pair(v)
		if e != nil {
			log.Fatal(e)
		}
		s, ok := sourceMap[n]
		if !ok {
			log.Fatalf("missing --source for %s", n)
		}
		cfg.Candidates = append(cfg.Candidates, researchapproval.Candidate{Name: n, DatasetPath: p, SourcePath: s})
	}
	var evaluator researchpipeline.Evaluator
	var err error
	strategyFlags := []string{*masterPath, *dailyPath, *weeklyPath, *monthlyPath, *symbolsFlag}
	configured := 0
	for _, value := range strategyFlags {
		if strings.TrimSpace(value) != "" {
			configured++
		}
	}
	requestedEvaluation := strings.TrimSpace(*sessionFlag) != "" || strings.TrimSpace(*sessionDatesFlag) != ""
	if (configured != 0 || requestedEvaluation) && configured != len(strategyFlags) {
		log.Fatal("when enabling stock evaluation, provide --instrument-master, all three history files, --symbols, and --session-date or --session-dates")
	}
	if configured == len(strategyFlags) {
		if strings.TrimSpace(*sessionFlag) != "" && strings.TrimSpace(*sessionDatesFlag) != "" {
			log.Fatal("use either --session-date or --session-dates, not both")
		}
		loc, locErr := time.LoadLocation("Asia/Kolkata")
		if locErr != nil {
			log.Fatal(locErr)
		}
		var sessionDates []time.Time
		if strings.TrimSpace(*sessionDatesFlag) != "" {
			for _, raw := range strings.Split(*sessionDatesFlag, ",") {
				date, parseErr := time.ParseInLocation("2006-01-02", strings.TrimSpace(raw), loc)
				if parseErr != nil {
					log.Fatalf("invalid --session-dates entry %q: %v", raw, parseErr)
				}
				sessionDates = append(sessionDates, date)
			}
		} else if strings.TrimSpace(*sessionFlag) != "" {
			date, parseErr := time.ParseInLocation("2006-01-02", *sessionFlag, loc)
			if parseErr != nil {
				log.Fatalf("invalid --session-date: %v", parseErr)
			}
			sessionDates = []time.Time{date}
		} else {
			log.Fatal("provide --session-date or --session-dates when enabling stock evaluation")
		}
		parseMoney := func(name, value string) papertrading.Money {
			money, moneyErr := papertrading.ParseMoney(value)
			if moneyErr != nil {
				log.Fatalf("invalid %s: %v", name, moneyErr)
			}
			return money
		}
		cash := parseMoney("--starting-paper-cash", *startingCash)
		risk := papertrading.RiskLimits{MaxOrderValue: parseMoney("--risk-max-order", *maxOrder), MaxPositionValue: parseMoney("--risk-max-position", *maxPosition), MaxGrossExposure: parseMoney("--risk-max-gross", *maxGross), MaxDailyLoss: parseMoney("--risk-max-daily-loss", *maxDailyLoss)}
		stockConfig := researchpipeline.StockPaperConfig{Provider: *provider, InstrumentMasterPath: *masterPath, DailyHistoryPath: *dailyPath, WeeklyHistoryPath: *weeklyPath, MonthlyHistoryPath: *monthlyPath, Symbols: strings.Split(*symbolsFlag, ","), SessionDate: sessionDates[0], WindowStart: *windowStart, WindowEnd: *windowEnd, StartingCash: cash, Risk: risk, EntryQuantity: *quantity}
		if strings.TrimSpace(*sessionDatesFlag) != "" {
			evaluator, err = researchpipeline.NewStockMultiSessionEvaluator(stockConfig, sessionDates)
		} else {
			evaluator, err = researchpipeline.NewStockPaperEvaluator(stockConfig)
		}
		if err != nil {
			log.Fatalf("configure stock paper evaluator: %v", err)
		}
	}
	report, err := researchpipeline.Run(context.Background(), researchpipeline.Config{Approval: cfg, SelectedDataset: *selected, Evaluator: evaluator})
	if err != nil {
		log.Fatal(err)
	}
	if err := researchpipeline.WriteReport(*output, report); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Research pipeline: %s | selected=%s | evaluation=%s\n", report.Status, report.SelectedDataset, report.EvaluationStatus)
	for _, d := range report.Approval.Datasets {
		fmt.Printf("%s | %s | daily_rows=%d | instruments=%d | reasons=%d\n", d.Name, d.Status, d.DailyRows, d.InstrumentCount, len(d.Reasons))
	}
	fmt.Printf("Report: %s\n", *output)
	if report.EvaluationStatus == "COMPLETED" {
		fmt.Println("Causal stock strategy and paper simulation completed. Validation status remains NOT_ESTABLISHED.")
	} else if report.EvaluationStatus == "NOT_CONFIGURED" {
		fmt.Println("No strategy evaluation occurred: supply the explicit stock evaluator flags to enable the offline runner.")
	} else if report.EvaluationStatus == "NOT_STARTED" {
		fmt.Println("Strategy evaluation was not started because the selected dataset did not pass approval.")
	}
	fmt.Println("OFFLINE / SYNTHETIC / PAPER-ONLY — no broker, live feed, credentials, derivatives, or external orders.")
}
