package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/doneill612/vmono/internal/core"
	"github.com/doneill612/vmono/internal/launcher"
	"github.com/doneill612/vmono/internal/testutil"
)

// testRows builds n rows named r0..r(n-1) with a numeric second column.
func testRows(names ...string) []row {
	var rows []row
	for i, n := range names {
		rows = append(rows, row{id: n, search: n, cells: []cell{plain(n), keyed(strings.Repeat("x", i+1), numKey(i), lipgloss.NewStyle())}})
	}
	return rows
}

func TestTableSortTogglesAndKeepsSelection(t *testing.T) {
	tb := newTable([]column{{title: "name", flex: true}, {title: "size"}})
	tb.setRows(testRows("bravo", "alpha", "charlie"))
	tb.move(1) // alpha is second in input order, so cursor is on it
	if id := tb.selectedID(); id != "alpha" {
		t.Fatalf("selected = %q", id)
	}
	tb.sortBy(0)
	if tb.rows[0].id != "alpha" || tb.rows[2].id != "charlie" {
		t.Fatalf("ascending order wrong: %v", ids(tb.rows))
	}
	if tb.selectedID() != "alpha" {
		t.Errorf("sort should keep the cursor on alpha, got %q", tb.selectedID())
	}
	tb.sortBy(0)
	if tb.rows[0].id != "charlie" {
		t.Fatalf("second press should reverse: %v", ids(tb.rows))
	}
	if v := tb.view(40, 6); !strings.Contains(v, "name↓") {
		t.Errorf("header should show the sort arrow:\n%s", v)
	}
	tb.sortBy(1) // numeric key: input order
	if tb.rows[0].id != "bravo" {
		t.Fatalf("numeric key order wrong: %v", ids(tb.rows))
	}
}

func TestTableFilterAndScroll(t *testing.T) {
	var names []string
	for _, n := range []string{"one", "two", "three", "four", "five", "six", "seven", "eight"} {
		names = append(names, n)
	}
	tb := newTable([]column{{title: "name", flex: true}})
	tb.setRows(testRows(names...))
	tb.bottom()
	v := tb.view(30, 4) // header + 3 rows
	if !strings.Contains(v, "eight") || strings.Contains(v, "one") {
		t.Errorf("cursor at the bottom should scroll it into view:\n%s", v)
	}
	tb.setFilter("sev")
	if len(tb.rows) != 1 || tb.rows[0].id != "seven" {
		t.Fatalf("filter result: %v", ids(tb.rows))
	}
	tb.setFilter("")
	if len(tb.rows) != len(names) {
		t.Errorf("clearing the filter should restore rows")
	}
}

func TestTableViewFitsWidth(t *testing.T) {
	tb := newTable([]column{{title: "name"}, {title: "branch", flex: true}, {title: "n", right: true}})
	tb.setRows([]row{{id: "a", cells: []cell{plain("alpha"), plain(strings.Repeat("b", 80)), plain("3")}}})
	for _, w := range []int{30, 60, 100} {
		for i, line := range strings.Split(tb.view(w, 5), "\n") {
			if lipgloss.Width(line) > w {
				t.Errorf("w=%d line %d is %d wide: %q", w, i, lipgloss.Width(line), line)
			}
		}
	}
}

func TestTableEmptyMessage(t *testing.T) {
	tb := newTable([]column{{title: "name"}})
	tb.empty = "Nothing here."
	if v := tb.view(30, 5); !strings.Contains(v, "Nothing here.") {
		t.Errorf("empty message missing:\n%s", v)
	}
}

// ids lists row ids for failure messages.
func ids(rows []row) []string {
	var out []string
	for _, r := range rows {
		out = append(out, r.id)
	}
	return out
}

func TestStaticTableFollowsLastRowWithoutSelectionBar(t *testing.T) {
	tb := newTable([]column{{title: "step"}})
	tb.static = true
	tb.setRows(testRows("one", "two", "three", "four", "five"))
	tb.bottom()
	v := tb.view(20, 3) // header + 2 rows
	if !strings.Contains(v, "five") || strings.Contains(v, "one") {
		t.Errorf("static table should scroll to the last row:\n%s", v)
	}
}

// TestNarrowListsKeepWhenTheyWereOpened checks that a packages or sessions list
// too narrow for all its columns, as beside the preview in a popup, leaves out
// the less useful ones instead of cutting off those at the end.
func TestNarrowListsKeepWhenTheyWereOpened(t *testing.T) {
	app := newDriver(t, testutil.NewEnv(t), "").app
	app.watchAgents(func() (launcher.Live, error) { return launcher.Live{}, nil })
	e := app.env
	opened := time.Now().Add(-3 * time.Hour).Format(time.RFC3339)

	packages := newPackages(e).tb
	packages.setRows([]row{packageRow(core.Summary{Name: "vmono-stack", Active: 2, Reference: 1, Members: 3, LastOpened: opened})})
	sessions := newSessions(e, "vmono-stack").tb
	sessions.setRows([]row{sessionRow(core.SessionSummary{Name: "benchmarking", Branch: "feat/benchmarking", LastOpened: opened})})

	for _, c := range []struct {
		name         string
		tb           *table
		width        int
		shows, hides []string
	}{
		{"packages, wide", packages, 120, []string{"vmono-stack", "members", "sessions", "harness", "state", "3h ago", "agents"}, nil},
		{"packages, narrow", packages, 80, []string{"vmono-stack", "members", "sessions", "state", "3h ago", "agents"}, []string{"harness"}},
		{"packages, beside a preview", packages, 58, []string{"vmono-stack", "sessions", "state", "3h ago", "agents"}, []string{"harness", "members"}},
		{"sessions, wide", sessions, 90, []string{"benchmarking", "feat/benchmarking", "3h ago", "agent"}, nil},
		{"sessions, beside a preview", sessions, 50, []string{"benchmarking", "state", "3h ago", "agent"}, []string{"branch"}},
	} {
		v := c.tb.view(c.width, 5)
		for _, s := range c.shows {
			if !strings.Contains(v, s) {
				t.Errorf("%s: missing %q:\n%s", c.name, s, v)
			}
		}
		for _, s := range c.hides {
			if strings.Contains(v, s) {
				t.Errorf("%s: should leave out %q:\n%s", c.name, s, v)
			}
		}
		for _, line := range strings.Split(v, "\n") {
			if w := lipgloss.Width(line); w > c.width {
				t.Errorf("%s: line is %d wide, not within %d:\n%s", c.name, w, c.width, v)
			}
		}
	}
}
