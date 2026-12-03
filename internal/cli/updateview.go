package cli

import (
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/term"

	"github.com/doneill612/vmono/internal/selfupdate"
)

// The measures and pace of `vmono update`'s output, matching the install
// scripts.
const (
	ruleWidth = 30
	barWidth  = 24
	frameTime = 100 * time.Millisecond
)

// barShades are the 256-color values the progress bar passes through, blue to
// cyan.
var barShades = [...]lipgloss.Color{"27", "33", "39", "38", "44", "45"}

// glyphs are the symbols the output is drawn with.
type glyphs struct {
	ok, fail, warn string
	sep, arrow     string
	full, empty    string
	rule           string
	spinner        []string
}

var (
	asciiGlyphs = glyphs{
		ok: "+", fail: "x", warn: "!", sep: "-", arrow: "->",
		full: "#", empty: "-", rule: "-",
		spinner: []string{"-", `\`, "|", "/"},
	}
	unicodeGlyphs = glyphs{
		ok: "✓", fail: "✗", warn: "!", sep: "·", arrow: "→",
		full: "█", empty: "░", rule: "─",
		spinner: []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"},
	}
)

// glyphsFor picks the symbols for a system: Unicode when the locale is UTF-8
// and, on Windows where no locale is usually set, when the terminal names
// itself, as Windows Terminal and editors' terminals do. Older Windows consoles
// have fonts without these characters.
func glyphsFor(goos string, getenv func(string) string) glyphs {
	for _, name := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if locale := strings.ToLower(getenv(name)); locale != "" {
			if strings.Contains(locale, "utf-8") || strings.Contains(locale, "utf8") {
				return unicodeGlyphs
			}
			return asciiGlyphs
		}
	}
	if goos == "windows" && (getenv("WT_SESSION") != "" || getenv("TERM_PROGRAM") != "") {
		return unicodeGlyphs
	}
	return asciiGlyphs
}

// liveTerminal reports whether lines written to w can be redrawn in color: it
// is a terminal, NO_COLOR is unset and TERM is not dumb. When it can, the
// terminal is prepared for escape codes and restore undoes that.
func liveTerminal(w io.Writer) (restore func(), ok bool) {
	f, isFile := w.(*os.File)
	if !isFile || !term.IsTerminal(f.Fd()) || os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return func() {}, false
	}
	restore, err := enableEscapes(f)
	if err != nil {
		return func() {}, false
	}
	return restore, true
}

// updateView draws the progress of `vmono update` in the style of the install
// scripts: a header, then a line for each stage of the installation. On a live
// terminal the running stage has a spinner and the download a progress bar,
// redrawn in place; elsewhere each line is printed once, when its stage ends.
//
// Call header, pass report to selfupdate.Updater.Install, then close whatever
// the outcome.
type updateView struct {
	w       io.Writer
	exe     string
	live    bool
	restore func()
	glyphs  glyphs
	style   *lipgloss.Renderer
	// hint, when set, is printed faintly under the header of a live terminal.
	hint string

	// mu guards what follows, and writing to w while the ticker runs.
	mu      sync.Mutex
	current selfupdate.Progress // the running stage; its Stage is "" between stages
	frame   int

	quit    chan struct{}
	stopped sync.WaitGroup
}

// newUpdateView returns a view writing to w the replacement of the binary at
// exe.
func newUpdateView(w io.Writer, exe string) *updateView {
	restore, live := liveTerminal(w)
	return &updateView{
		w:       w,
		exe:     exe,
		live:    live,
		restore: restore,
		glyphs:  glyphsFor(runtime.GOOS, os.Getenv),
		style:   lipgloss.NewRenderer(w),
		quit:    make(chan struct{}),
	}
}

// paint renders s in a color for the view's terminal.
func (v *updateView) paint(color lipgloss.Color, s string) string {
	return v.style.NewStyle().Foreground(color).Render(s)
}

// dim renders s faintly.
func (v *updateView) dim(s string) string {
	return v.style.NewStyle().Faint(true).Render(s)
}

// header prints the title block of an update between two versions and, on a
// live terminal, hides the cursor and starts the spinner.
func (v *updateView) header(from, to string) {
	badge := v.style.NewStyle().Bold(true).Foreground(lipgloss.Color("16")).Background(colAccent).Render(" vmono ")
	fprintf(v.w, "\n  %s %s\n", badge, v.dim("update "+v.glyphs.sep+" "+from+" "+v.glyphs.arrow+" "+to))
	fprintf(v.w, "  %s\n\n", v.dim(strings.Repeat(v.glyphs.rule, ruleWidth)))
	if !v.live {
		return
	}
	if v.hint != "" {
		fprintf(v.w, "  %s\n\n", v.dim(v.hint))
	}
	fprintf(v.w, "\x1b[?25l")
	v.stopped.Go(func() {
		ticker := time.NewTicker(frameTime)
		defer ticker.Stop()
		for {
			select {
			case <-v.quit:
				return
			case <-ticker.C:
				v.mu.Lock()
				v.frame++
				v.draw()
				v.mu.Unlock()
			}
		}
	})
}

// waiting shows a passing line saying what is being waited for, on a live
// terminal only. clear removes it.
func (v *updateView) waiting(text string) {
	if v.live {
		fprintf(v.w, "\r  %s", v.dim(text+"..."))
	}
}

// clear removes the line waiting showed and gives the terminal back, ending the
// view's use.
func (v *updateView) clear() {
	if v.live {
		fprintf(v.w, "\r\x1b[K")
	}
	v.restore()
}

// report records how far the installation has got. A stage is drawn as soon as
// it starts, its progress at the spinner's pace, and its result when it is
// done.
func (v *updateView) report(p selfupdate.Progress) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if p.Done {
		v.current = p
		v.end(v.paint("2", v.glyphs.ok), v.result(p))
		return
	}
	started := p.Stage != v.current.Stage
	v.current = p
	if started {
		v.draw()
	}
}

// close stops the spinner, marks a stage still running as failed and gives the
// terminal back its cursor.
func (v *updateView) close() {
	close(v.quit)
	v.stopped.Wait()
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.current.Stage != "" {
		v.end(v.paint("1", v.glyphs.fail), "")
	}
	if v.live {
		fprintf(v.w, "\x1b[?7h\x1b[?25h")
	}
	v.restore()
}

// summary prints the closing line, such as "installed vmono v0.4.0".
func (v *updateView) summary(verb, version string) {
	styled := v.style.NewStyle().Bold(true).Foreground(colAccent).Render(version)
	fprintf(v.w, "\n  %s vmono %s\n\n", verb, styled)
}

// draw redraws the running stage's line, if there is one and the terminal is
// live. Line wrapping is off while it prints, so a narrow terminal cuts the line
// short instead of leaving a copy of it behind on every redraw. The caller holds
// mu.
func (v *updateView) draw() {
	if !v.live || v.current.Stage == "" {
		return
	}
	spin := v.paint(colAccent, v.glyphs.spinner[v.frame%len(v.glyphs.spinner)])
	detail := ""
	if p := v.current; p.Stage == selfupdate.StageDownload {
		switch {
		case p.Total > 0:
			percent := int(min(p.Received*100/p.Total, 100))
			sizes := fmt.Sprintf("%.1f/%.1f MB", mebibytes(p.Received), mebibytes(p.Total))
			detail = fmt.Sprintf("%s  %3d%%  %s", v.bar(percent), percent, v.dim(sizes))
		case p.Received > 0:
			detail = v.dim(humanSize(p.Received))
		}
	}
	fprintf(v.w, "\r\x1b[?7l  %s %-10s %s\x1b[K\x1b[?7h", spin, v.current.Stage, detail)
}

// end replaces the running stage's line with its mark and detail. The caller
// holds mu.
func (v *updateView) end(mark, detail string) {
	if v.live {
		fprintf(v.w, "\r\x1b[K")
	}
	fprintf(v.w, "  %s %-10s %s\n", mark, v.current.Stage, detail)
	v.current = selfupdate.Progress{}
}

// result is what a finished stage's line says.
func (v *updateView) result(p selfupdate.Progress) string {
	switch p.Stage {
	case selfupdate.StageDownload:
		return p.Archive + "  " + v.dim(humanSize(p.Received))
	case selfupdate.StageVerify:
		return fmt.Sprintf("sha256 %.12s", p.Checksum)
	default:
		home, _ := os.UserHomeDir()
		return displayPath(runtime.GOOS, home, v.exe)
	}
}

// bar is a progress bar filled to percent, shading from blue to cyan.
func (v *updateView) bar(percent int) string {
	filled := percent * barWidth / 100
	var b strings.Builder
	for shade, color := range barShades {
		perShade := barWidth / len(barShades)
		if n := min(filled-shade*perShade, perShade); n > 0 {
			b.WriteString(v.paint(color, strings.Repeat(v.glyphs.full, n)))
		}
	}
	if filled < barWidth {
		b.WriteString(v.dim(strings.Repeat(v.glyphs.empty, barWidth-filled)))
	}
	return b.String()
}

// mebibytes converts a byte count to the MB the output shows.
func mebibytes(n int64) float64 { return float64(n) / (1 << 20) }

// humanSize formats a byte count in KB or MB.
func humanSize(n int64) string {
	if n < 1<<20 {
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%.1f MB", mebibytes(n))
}

// displayPath writes a leading home folder as ~, except on Windows.
func displayPath(goos, home, path string) string {
	if goos != "windows" && home != "" {
		if rest, ok := strings.CutPrefix(path, home+"/"); ok {
			return "~/" + rest
		}
	}
	return path
}

// printStatus prints how the running build compares with a release. On a
// terminal the line is marked like a step: done when there is nothing to do,
// and otherwise drawing attention to what it says.
func printStatus(w io.Writer, s selfupdate.Status, want string) {
	line := describeStatus(w, s, want)
	restore, live := liveTerminal(w)
	defer restore()
	if live {
		g := glyphsFor(runtime.GOOS, os.Getenv)
		r := lipgloss.NewRenderer(w).NewStyle()
		mark := r.Foreground(lipgloss.Color("3")).Render(g.warn)
		if selfupdate.Same(s.Target, s.Current) || (want == "" && !s.UpdateAvailable && selfupdate.Comparable(s.Current)) {
			mark = r.Foreground(lipgloss.Color("2")).Render(g.ok)
		}
		line = "  " + mark + " " + line
	}
	fprintf(w, "%s\n", line)
}
