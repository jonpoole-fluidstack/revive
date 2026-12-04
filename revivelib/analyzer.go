package revivelib

import (
	"errors"
	"fmt"
	"go/token"
	"os"

	"golang.org/x/tools/go/analysis"

	"github.com/mgechev/revive/config"
	"github.com/mgechev/revive/lint"
)

// AnalyzerName is the name of the analyzers NewAnalyzer returns.
const AnalyzerName = "revive"

// NewAnalyzer returns a [golang.org/x/tools/go/analysis] analyzer, so that any analysis driver
// (go vet, gopls, nogo, a multichecker) can run revive with the type information it already has.
// Rules see the driver's syntax trees and type information rather than parsing and
// type-checking the package again.
//
// The analyzer applies the rules conf enables, with conf's arguments, file excludes and
// confidence. A zero Confidence reports every failure, so set it (usually to
// [config.DefaultConfidence]). Each diagnostic's category is the name of the rule that reported it.
//
// conf is normalized as [config.GetConfig] normalizes a configuration file, so it may enable
// rules with EnableAllRules or EnableDefaultRules and list only the rules it configures or
// disables. Rules are shared across analyzers, so a program should create one analyzer.
func NewAnalyzer(conf *lint.Config) (*analysis.Analyzer, error) {
	if conf.EnableAllRules && conf.EnableDefaultRules {
		return nil, errors.New("revive config cannot set both EnableAllRules and EnableDefaultRules")
	}
	config.Normalize(conf)
	for name, rc := range conf.Rules {
		if err := rc.Initialize(); err != nil {
			return nil, fmt.Errorf("invalid excludes for revive rule %q: %w", name, err)
		}
		conf.Rules[name] = rc
	}

	rules, err := config.GetLintingRules(conf, nil)
	if err != nil {
		return nil, fmt.Errorf("invalid revive config: %w", err)
	}

	r := analyzerRunner{rules: rules, conf: *conf}
	return &analysis.Analyzer{
		Name: AnalyzerName,
		Doc:  "revive lints Go code for style, naming and correctness conventions",
		URL:  "https://revive.run",
		Run:  r.run,
	}, nil
}

type analyzerRunner struct {
	rules []lint.Rule
	conf  lint.Config
}

func (r analyzerRunner) run(pass *analysis.Pass) (any, error) {
	read := pass.ReadFile
	if read == nil {
		// Drivers that predate Pass.ReadFile (nogo among them) leave it unset.
		read = os.ReadFile
	}

	linter := lint.New(read, 0)
	failures, err := linter.LintTyped(lint.TypedPackage{
		Fset:  pass.Fset,
		Files: pass.Files,
		Types: pass.Pkg,
		Info:  pass.TypesInfo,
	}, r.rules, r.conf)
	if err != nil {
		return nil, fmt.Errorf("failed to lint package %q: %w", pass.Pkg.Path(), err)
	}

	var internal []string
	for f := range failures {
		if f.IsInternal() {
			internal = append(internal, f.Failure)
			continue
		}
		pass.Report(analysis.Diagnostic{
			Pos:      failurePos(pass, f),
			Category: f.RuleName,
			Message:  fmt.Sprintf("%s: %s", f.RuleName, f.Failure),
		})
	}
	if len(internal) > 0 {
		return nil, fmt.Errorf("failed to lint package %q: %v", pass.Pkg.Path(), internal)
	}
	return nil, nil //nolint:nilnil // the analyzer has no result, only diagnostics
}

// failurePos returns the position of f: its node's position if it has one, otherwise the
// position its file name, line and column name among the pass's files.
func failurePos(pass *analysis.Pass, f lint.Failure) token.Pos {
	if f.Node != nil {
		return f.Node.Pos()
	}

	start := f.Position.Start
	for _, af := range pass.Files {
		file := pass.Fset.File(af.FileStart)
		if file == nil || file.Name() != start.Filename || start.Line < 1 || start.Line > file.LineCount() {
			continue
		}
		return file.LineStart(start.Line) + token.Pos(max(start.Column-1, 0))
	}
	return token.NoPos
}
