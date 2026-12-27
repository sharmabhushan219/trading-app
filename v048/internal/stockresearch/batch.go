package stockresearch

import (
	"sort"
	"strings"

	"trading-gate-offline-data-proof/internal/stockdecision"
)

// BatchItem preserves failures per instrument so one incomplete history does
// not hide otherwise valid research results for other instruments.
type BatchItem struct {
	Instrument string  `json:"instrument"`
	Status     string  `json:"status"`
	Report     *Report `json:"report,omitempty"`
	Error      string  `json:"error,omitempty"`
}

type BatchReport struct {
	SchemaVersion int         `json:"schema_version"`
	ItemCount     int         `json:"item_count"`
	BuiltCount    int         `json:"built_count"`
	ErrorCount    int         `json:"error_count"`
	Ordering      string      `json:"ordering"`
	Items         []BatchItem `json:"items"`
	Limitations   []string    `json:"limitations"`
}

// EvaluateMany evaluates every snapshot independently. Results are grouped by
// explicit decision action, then alphabetically by instrument; no numeric
// score or inferred ranking is created.
func EvaluateMany(inputs []Input) BatchReport {
	result := BatchReport{
		SchemaVersion: 1,
		Ordering:      "EXIT_CANDIDATE, ENTRY_CANDIDATE, HOLD, NO_ACTION, ERROR; then instrument ascending",
		Items:         make([]BatchItem, 0, len(inputs)),
		Limitations: []string{
			"candidate ordering is categorical and is not a performance ranking or investment recommendation",
			"each report describes only the supplied history; lifetime all-time-high status is not verified",
			"exchange-session completeness and source provenance remain unassessed unless independently supplied and validated",
			"offline historical research only; no broker connection, credentials, or orders",
		},
	}
	for _, input := range inputs {
		instrument := strings.TrimSpace(input.Snapshot.Instrument)
		report, err := Evaluate(input)
		if err != nil {
			result.ErrorCount++
			result.Items = append(result.Items, BatchItem{Instrument: instrument, Status: "ERROR", Error: err.Error()})
			continue
		}
		result.BuiltCount++
		result.Items = append(result.Items, BatchItem{Instrument: report.Instrument, Status: string(report.DecisionAction), Report: &report})
	}
	result.ItemCount = len(result.Items)
	sort.SliceStable(result.Items, func(i, j int) bool {
		pi, pj := actionPriority(result.Items[i].Status), actionPriority(result.Items[j].Status)
		if pi != pj {
			return pi < pj
		}
		return strings.ToUpper(result.Items[i].Instrument) < strings.ToUpper(result.Items[j].Instrument)
	})
	return result
}

func actionPriority(status string) int {
	switch stockdecision.Action(status) {
	case stockdecision.ActionExitCandidate:
		return 0
	case stockdecision.ActionEntryCandidate:
		return 1
	case stockdecision.ActionHold:
		return 2
	case stockdecision.ActionNoAction:
		return 3
	default:
		return 4
	}
}
