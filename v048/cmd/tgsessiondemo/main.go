package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/sessioncalendar"
)

func main() {
	calendarPath := flag.String("calendar", "testdata/session_calendar_fixture.json", "offline session calendar JSON")
	instrument := flag.String("instrument", "NIFTY50", "instrument label for diagnostic output")
	interval := flag.String("interval", "15m", "candle interval: 1m, 5m, 15m, 30m, 1h, 1d, 1w, 1mo")
	timestamp := flag.String("timestamp", "2026-12-18T09:15:00+05:30", "canonical candle-start timestamp (RFC3339)")
	flag.Parse()

	if err := run(*calendarPath, *instrument, *interval, *timestamp); err != nil {
		fmt.Fprintf(os.Stderr, "session availability demo failed: %v\n", err)
		os.Exit(1)
	}
}

func run(calendarPath, instrument, interval, timestamp string) error {
	calendar, err := sessioncalendar.LoadJSON(calendarPath)
	if err != nil {
		return err
	}
	start, err := time.Parse(time.RFC3339, timestamp)
	if err != nil {
		return fmt.Errorf("parse timestamp: %w", err)
	}
	candle := marketdata.Candle{Instrument: instrument, Interval: interval, Timestamp: start, Open: 100, High: 101, Low: 99, Close: 100.5, Volume: 1}
	resolver := sessioncalendar.SessionAwareAvailabilityResolver{Calendar: calendar}
	availableAt, err := resolver.Resolve(candle, calendar.Location)
	if err != nil {
		return err
	}
	fmt.Printf("Session calendar: %s (%s)\n", calendar.Exchange, calendar.Timezone)
	fmt.Printf("Coverage: %s through %s\n", calendar.CoverageStart.Format("2006-01-02"), calendar.CoverageEnd.Format("2006-01-02"))
	fmt.Printf("Instrument: %s | Interval: %s\n", instrument, interval)
	fmt.Printf("Candle start: %s\n", start.In(calendar.Location).Format(time.RFC3339))
	fmt.Printf("Available at: %s\n", availableAt.Format(time.RFC3339))
	fmt.Println("Offline calendar fixture only; not an official exchange calendar and no broker connection is used.")
	return nil
}
