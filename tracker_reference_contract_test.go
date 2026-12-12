package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/howlcipher/howlframe/internal/construct"
)

// Numbered tracker references such as "improvements.md #96" are stable
// identifiers. Compiler diagnostics emit them (construct.Entry.Tracker), tests
// assert them, and reference documentation cites them. Active planning moved to
// HowlProject, so improvements.md is now the retained historical ledger that
// gives those numbers a destination. See docs/reference/tracker_references.md.

var (
	improvementsRow  = regexp.MustCompile(`(?m)^\| (\d+) \|`)
	improvementsCite = regexp.MustCompile(`improvements\.md\s*\(?(?:\n\s*//\s*)?#(\d+)((?:\s*(?:,|/|and)?\s*#\d+)*)`)
	citedNumber      = regexp.MustCompile(`\d+`)
	rowAnchor        = regexp.MustCompile(`(?m)^\| (\d+) \| \[[^\]]*\]\(#(\d+)-`)
	trackerForm      = regexp.MustCompile(`^improvements\.md #(\d+)$`)
)

func improvementsRows(t *testing.T) map[string]bool {
	t.Helper()
	data, err := os.ReadFile("improvements.md")
	if err != nil {
		t.Fatalf("the historical ledger improvements.md must stay while numbered references resolve to it: %v", err)
	}
	rows := map[string]bool{}
	for _, m := range improvementsRow.FindAllStringSubmatch(string(data), -1) {
		rows[m[1]] = true
	}
	// Later historical tables restart their own numbering, so reuse is only an
	// error inside the live ranked table, the one HowlPlane's selector reads.
	ranked := string(data)
	if i := strings.Index(ranked, "\n## Ranked Backlog"); i >= 0 {
		ranked = ranked[i+1:]
		if j := strings.Index(ranked[3:], "\n## "); j >= 0 {
			ranked = ranked[:j+3]
		}
	}
	seen := map[string]bool{}
	for _, m := range improvementsRow.FindAllStringSubmatch(ranked, -1) {
		if seen[m[1]] {
			t.Errorf("the ranked table has more than one row numbered %s; numbers are never reused", m[1])
		}
		seen[m[1]] = true
	}
	for _, m := range rowAnchor.FindAllStringSubmatch(ranked, -1) {
		if m[1] != m[2] {
			t.Errorf("improvements.md row %s links to anchor #%s; a row keeps its number", m[1], m[2])
		}
	}
	if len(rows) == 0 {
		t.Fatal("improvements.md has no numbered rows")
	}
	return rows
}

// TestConstructTrackersResolveToHistoricalLedger keeps the runtime diagnostic
// reference form and its destination stable.
func TestConstructTrackersResolveToHistoricalLedger(t *testing.T) {
	rows := improvementsRows(t)
	seen := 0
	for _, entry := range construct.Table() {
		if entry.Tracker == "" {
			continue
		}
		seen++
		m := trackerForm.FindStringSubmatch(entry.Tracker)
		if m == nil {
			t.Errorf("construct %q Tracker %q must keep the form %q", entry.Name, entry.Tracker, "improvements.md #N")
			continue
		}
		if !rows[m[1]] {
			t.Errorf("construct %q Tracker %q does not resolve to a numbered improvements.md row", entry.Name, entry.Tracker)
		}
	}
	if seen == 0 {
		t.Error("no construct carries a tracker, so the diagnostic reference form is unprotected")
	}
}

// TestNumberedImprovementCitationsResolve checks every source, test and
// reference-document citation outside the immutable journals.
func TestNumberedImprovementCitationsResolve(t *testing.T) {
	rows := improvementsRows(t)
	cited := 0
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		slash := filepath.ToSlash(path)
		if d.IsDir() {
			switch {
			case d.Name() == "node_modules", slash == "docs/journals", slash == "experiments":
				return filepath.SkipDir
			case strings.HasPrefix(d.Name(), ".") && slash != "." && slash != ".agents":
				// Local scratch such as .task_runs and nested worktree copies.
				return filepath.SkipDir
			}
			return nil
		}
		if slash == "improvements.md" || slash == "change_log.md" || slash == "tracker_reference_contract_test.go" {
			return nil
		}
		switch filepath.Ext(slash) {
		case ".go", ".md", ".howl", ".py", ".sh":
		default:
			return nil
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		for _, m := range improvementsCite.FindAllStringSubmatch(string(data), -1) {
			for _, n := range citedNumber.FindAllString(m[1]+m[2], -1) {
				cited++
				if !rows[n] {
					t.Errorf("%s cites improvements.md #%s, which has no numbered row", slash, n)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if cited < 20 {
		t.Errorf("found only %d citations; the scan no longer covers the repository", cited)
	}
}

func TestTrackerReferenceContractIsDocumented(t *testing.T) {
	if strings.TrimSpace(readFileOrEmpty("docs/reference/tracker_references.md")) == "" {
		t.Error("docs/reference/tracker_references.md must document the stable reference contract")
	}
}

func readFileOrEmpty(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}
