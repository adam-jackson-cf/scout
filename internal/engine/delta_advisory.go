package engine

import (
	"fmt"
	"math"
	"sort"
	"time"

	"scout/internal/domain"
	"scout/internal/guardrails"
	"scout/internal/history"
	"scout/internal/measures"
)

// Empirical report-only delta rule identifiers (R-112). Like all delta.*
// rules, these carry ClaimDescriptive and can never block or enter would_block.
const (
	DeltaPairedTestGapRule   = "delta.paired-test-gap"
	DeltaMonolithGrowthRule  = "delta.monolith-growth"
	DeltaCoChangeSiblingRule = "delta.cochange-sibling-hint"

	deltaCoChangeMaxHints  = 5
	deltaRecentChurnWindow = 90 * 24 * time.Hour
)

type monolithDeltaInput struct {
	paths          []string
	head           map[string]measures.FileMeasure
	base           map[string]measures.FileMeasure
	churnIntensity map[string]float64
	mergeBase      string
}

// pairedTestGapDeltas flags changed production source files (in languages
// classified by internal/guardrails) that lack a touched paired test file.
// When the repository contains no test files at all, no gap is reported.
func pairedTestGapDeltas(changedProd map[string]bool, changed, headTests []string, mergeBase string) []DeltaIssue {
	if len(headTests) == 0 || len(changedProd) == 0 {
		return nil
	}
	changedTests := filterTestPaths(changed)
	var out []DeltaIssue
	for _, prod := range sortedKeys(changedProd) {
		if !guardrails.SupportsTestClassification(prod) || guardrails.IsTestPath(prod) {
			continue
		}
		if hasPairedTest(prod, changedTests) {
			continue
		}
		existing := findPairedTests(prod, headTests)
		out = append(out, pairedTestGapIssue(prod, existing, mergeBase))
	}
	return out
}

func filterTestPaths(paths []string) []string {
	var tests []string
	for _, p := range paths {
		if guardrails.IsTestPath(p) {
			tests = append(tests, p)
		}
	}
	sort.Strings(tests)
	return tests
}

func hasPairedTest(prod string, tests []string) bool {
	for _, t := range tests {
		if guardrails.IsPairedTest(prod, t) {
			return true
		}
	}
	return false
}

func findPairedTests(prod string, tests []string) []string {
	var matched []string
	for _, t := range tests {
		if guardrails.IsPairedTest(prod, t) {
			matched = append(matched, t)
		}
	}
	sort.Strings(matched)
	return matched
}

func pairedTestGapIssue(prod string, existing []string, mergeBase string) DeltaIssue {
	partner := ""
	title := fmt.Sprintf("no paired test touched or found for %s", prod)
	if len(existing) > 0 {
		partner = existing[0]
		title = fmt.Sprintf("paired test %s not updated for %s", partner, prod)
	}
	return DeltaIssue{
		ID: deltaID(DeltaPairedTestGapRule, prod, "", partner), Rule: deltaRule(DeltaPairedTestGapRule),
		Claim: domain.ClaimDescriptive, Mode: deltaMode, Family: domain.FamilyQuality,
		Path: prod, Line: 1, Partner: partner, Title: title,
		Base: len(existing), Head: 0, BaseRev: mergeBase,
	}
}

// monolithGrowthDeltas flags changed production files that cross or grow at
// >=300 NLOC, are edited at >=600 NLOC, or sit at >=300 NLOC with elevated
// recent churn intensity (R-112).
func monolithGrowthDeltas(in monolithDeltaInput) []DeltaIssue {
	var out []DeltaIssue
	for _, p := range in.paths {
		hm, ok := in.head[p]
		if !ok || hm.NLOC < history.AgentHostileNLOCWarn {
			continue
		}
		baseNLOC := in.base[p].NLOC
		ci := in.churnIntensity[p]
		if !shouldFlagMonolith(baseNLOC, hm.NLOC, ci) {
			continue
		}
		out = append(out, monolithGrowthIssue(p, baseNLOC, hm.NLOC, ci, in.mergeBase))
	}
	return out
}

func shouldFlagMonolith(baseNLOC, headNLOC int, churnIntensity float64) bool {
	if headNLOC >= history.AgentHostileNLOCHigh {
		return true
	}
	if headNLOC > baseNLOC {
		return true
	}
	return churnIntensity >= history.HighChurnIntensity
}

func monolithGrowthIssue(path string, baseNLOC, headNLOC int, churnIntensity float64, mergeBase string) DeltaIssue {
	threshold := history.AgentHostileNLOCWarn
	if headNLOC >= history.AgentHostileNLOCHigh {
		threshold = history.AgentHostileNLOCHigh
	}
	title := monolithGrowthTitle(path, baseNLOC, headNLOC, threshold, churnIntensity)
	return DeltaIssue{
		ID: deltaID(DeltaMonolithGrowthRule, path, "", ""), Rule: deltaRule(DeltaMonolithGrowthRule),
		Claim: domain.ClaimDescriptive, Mode: deltaMode, Family: domain.FamilyQuality,
		Path: path, Line: 1, Title: title,
		Base: baseNLOC, Head: headNLOC, Threshold: threshold, BaseRev: mergeBase,
	}
}

func monolithGrowthTitle(path string, baseNLOC, headNLOC, threshold int, churnIntensity float64) string {
	var title string
	switch {
	case baseNLOC == 0:
		title = fmt.Sprintf("large file added: %s has %d NLOC (threshold %d)", path, headNLOC, threshold)
	case headNLOC > baseNLOC:
		title = fmt.Sprintf("large file grew: %s NLOC %d → %d (threshold %d)", path, baseNLOC, headNLOC, threshold)
	default:
		title = fmt.Sprintf("high-risk monolith edited: %s has %d NLOC (threshold %d)", path, headNLOC, threshold)
	}
	if churnIntensity >= history.HighChurnIntensity {
		title += fmt.Sprintf("; recent churn intensity %.2f", churnIntensity)
	}
	return title
}

// coChangeSiblingDeltas surfaces report-only hints when a PR edits a file
// without its high-confidence same-commit or 24h co-change sibling.
func coChangeSiblingDeltas(commits []history.Commit, changed []string, headExists map[string]bool, mergeBase string) []DeltaIssue {
	if len(commits) == 0 || len(changed) == 0 {
		return nil
	}
	eligible := func(p string) bool {
		return measures.IsProductionSource(p) || history.IsVisualSurface(p)
	}
	var exists func(string) bool
	if headExists != nil {
		exists = func(p string) bool { return headExists[p] }
	}
	hints := history.MissingSiblingHints(commits, history.Options{Eligible: eligible}, changed, history.SiblingHintOptions{
		MaxHints: deltaCoChangeMaxHints,
		Exists:   exists,
	})
	out := make([]DeltaIssue, 0, len(hints))
	for _, hint := range hints {
		out = append(out, coChangeSiblingIssue(hint, mergeBase))
	}
	return out
}

func coChangeSiblingIssue(hint history.SiblingHint, mergeBase string) DeltaIssue {
	pct := int(math.Round(hint.Confidence * 100))
	threshold := int(math.Round(history.CoChangeMinConfidence * 100))
	title := fmt.Sprintf("co-change sibling %s not edited (%d%% of %s edits: %d same-commit, %d within 24h)",
		hint.SiblingPath, pct, hint.EditedPath, hint.SameCommit, hint.Delayed24h)
	return DeltaIssue{
		ID:   deltaID(DeltaCoChangeSiblingRule, hint.EditedPath, "", hint.SiblingPath),
		Rule: deltaRule(DeltaCoChangeSiblingRule), Claim: domain.ClaimDescriptive, Mode: deltaMode,
		Family: domain.FamilyQuality, Path: hint.EditedPath, Line: 1, Partner: hint.SiblingPath,
		Title: title, Base: hint.Support, Head: pct, Threshold: threshold, BaseRev: mergeBase,
	}
}

func deltaCategory(rule string) string {
	switch rule {
	case DeltaDupRule:
		return "clone-delta"
	case DeltaPairedTestGapRule:
		return "paired-test-gap"
	case DeltaMonolithGrowthRule:
		return "monolith-growth"
	case DeltaCoChangeSiblingRule:
		return "cochange-sibling-hint"
	default:
		return "complexity-delta"
	}
}
