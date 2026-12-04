package revivelib_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/mgechev/revive/config"
	"github.com/mgechev/revive/lint"
	"github.com/mgechev/revive/revivelib"
)

func TestNewAnalyzer(t *testing.T) {
	t.Run("reports typed rule failures with the driver's types", func(t *testing.T) {
		a, err := revivelib.NewAnalyzer(&lint.Config{
			Confidence: config.DefaultConfidence,
			Rules: lint.RulesConfig{
				"unhandled-error": {Exclude: []string{"~/excluded/"}},
			},
		})
		if err != nil {
			t.Fatal(err)
		}

		analysistest.Run(t, analysistest.TestData(), a, "calls", "excluded")
	})

	t.Run("rejects an unknown rule", func(t *testing.T) {
		_, err := revivelib.NewAnalyzer(&lint.Config{Rules: lint.RulesConfig{"no-such-rule": {}}})
		if err == nil {
			t.Error("expected an error, got nil")
		}
	})

	t.Run("rejects all and default rules together", func(t *testing.T) {
		_, err := revivelib.NewAnalyzer(&lint.Config{EnableAllRules: true, EnableDefaultRules: true})
		if err == nil {
			t.Error("expected an error, got nil")
		}
	})
}
