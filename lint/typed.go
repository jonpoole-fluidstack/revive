package lint

import (
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	goversion "github.com/hashicorp/go-version"

	"github.com/mgechev/revive/internal/timing"
)

// TypedPackage is a package whose files the caller has already parsed and type-checked,
// such as the package of a golang.org/x/tools/go/analysis pass.
type TypedPackage struct {
	// Fset holds the positions of Files.
	Fset *token.FileSet
	// Files are the syntax trees of the package's files, parsed with comments.
	Files []*ast.File
	// Types is the type-checked package.
	Types *types.Package
	// Info is the type information for Files. Rules read its Types, Defs, Uses, Scopes and Selections.
	Info *types.Info
}

// LintTyped lints a package that the caller has already parsed and type-checked.
//
// Unlike [Linter.Lint], it neither parses nor type-checks: rules see pkg's syntax trees and
// type information, so type-aware rules resolve imports the way the caller's build did rather
// than through [go/importer.Default]. File contents are still read with the Linter's reader,
// by the file names Fset records. The Go version is config.GoVersion if set, otherwise the
// version pkg.Types declares, otherwise the default.
func (l *Linter) LintTyped(pkg TypedPackage, ruleSet []Rule, config Config) (<-chan Failure, error) {
	if pkg.Fset == nil || pkg.Types == nil || pkg.Info == nil {
		return nil, errors.New("typed package needs a file set, a types package and types info")
	}

	gover, err := typedGoVersion(pkg.Types, config)
	if err != nil {
		return nil, err
	}

	p := &Package{
		fset:      pkg.Fset,
		files:     map[string]*File{},
		goVersion: gover,
		typesPkg:  pkg.Types,
		typesInfo: pkg.Info,
		logger:    l.logger,
	}
	for _, f := range pkg.Files {
		name := pkg.Fset.File(f.FileStart).Name()
		content, err := l.readFile(name)
		if err != nil {
			return nil, fmt.Errorf("failed to read %q: %w", name, err)
		}
		if !config.IgnoreGeneratedHeader && isGenerated(content) {
			continue
		}
		p.files[name] = &File{Name: name, Pkg: p, content: content, AST: f, logger: l.logger}
	}

	var ruleTimings *timing.Rules
	if timing.Enabled(l.logger) {
		ruleTimings = timing.NewRules()
		ruleSet = timedRules(ruleSet, ruleTimings)
	}

	failures := make(chan Failure)
	go func() {
		defer close(failures)
		if len(p.files) == 0 {
			return
		}
		if err := p.lint(ruleSet, config, failures); err != nil {
			failures <- NewInternalFailure(fmt.Sprintf("error during linting: %v", err))
		}
		ruleTimings.Log(l.logger)
	}()

	return failures, nil
}

func typedGoVersion(pkg *types.Package, config Config) (*goversion.Version, error) {
	if config.GoVersion != nil {
		return config.GoVersion, nil
	}
	declared := strings.TrimPrefix(pkg.GoVersion(), "go")
	if declared == "" {
		return defaultGoVersion, nil
	}
	v, err := goversion.NewVersion(declared)
	if err != nil {
		return nil, fmt.Errorf("failed to parse Go version %q of package %q: %w", pkg.GoVersion(), pkg.Path(), err)
	}
	return v, nil
}
