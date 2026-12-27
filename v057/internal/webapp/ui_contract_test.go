package webapp

import (
	"strings"
	"testing"
)

func TestDashboardUIContractHasSixWorkspaceScreensAndHelp(t *testing.T) {
	app, err := webFiles.ReadFile("web/app.js")
	if err != nil {
		t.Fatal(err)
	}
	source := string(app)
	for _, screen := range []string{"Overview", "Paper simulation", "Stock decision", "Stock screener", "Stock backtest", "Data import", "Help & guide"} {
		if !strings.Contains(source, screen) {
			t.Errorf("dashboard screen %q is missing from embedded application", screen)
		}
	}
	for _, contract := range []string{
		"Main navigation", "aria-current", "Skip to main content", "main-content",
		"aria-live", "success-banner", "error-banner", "Local Go engine unavailable", "Retry",
	} {
		if !strings.Contains(source, contract) {
			t.Errorf("dashboard accessibility/feedback contract %q is missing", contract)
		}
	}
}

func TestDashboardAssetsUseSharedDefensiveAPIReaderAndMobileNavigation(t *testing.T) {
	app, err := webFiles.ReadFile("web/app.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(app)
	if !strings.Contains(js, "readAPIResponse") || strings.Contains(js, "response.json()") {
		t.Fatal("dashboard API requests must use the shared defensive response reader")
	}

	styles, err := webFiles.ReadFile("web/styles.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(styles)
	for _, contract := range []string{".sidebar .nav-menu", "overflow-x:auto", ".sidebar .nav-item{display:flex", ".field textarea", ".skip-link:focus"} {
		if !strings.Contains(css, contract) {
			t.Errorf("dashboard stylesheet is missing UI contract %q", contract)
		}
	}
}
