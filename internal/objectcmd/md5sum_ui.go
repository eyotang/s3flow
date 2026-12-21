package objectcmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/aws/smithy-go"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
	"github.com/eyotang/s3flow/internal/pkg"
)

var (
	md5Heading = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#7D56F4"))
	md5Rule    = lipgloss.NewStyle().Foreground(lipgloss.Color("#8A8A8A"))
	md5Success = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#36C692"))
	md5Failure = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FF5F87"))
)

type md5Display struct {
	out, stderr io.Writer
	terminal    *os.File
	table       bool
	width       int
	ok, failed  int
}

func newMD5Display(out, stderr io.Writer, plain, table bool) *md5Display {
	d := &md5Display{out: out, stderr: stderr, table: table}
	if f, ok := out.(*os.File); ok && !plain && term.IsTerminal(f.Fd()) {
		d.terminal, d.table = f, true
	}
	d.width = d.columns()
	return d
}

func (d *md5Display) columns() int {
	if d.terminal != nil {
		if w, _, err := term.GetSize(d.terminal.Fd()); err == nil && w > 0 {
			return min(w, 120)
		}
	}
	return 80
}

// Escape user-controlled text before measuring it or sending it to a terminal.
func displayText(s string) string {
	return escapeControls(s, false)
}

func escapeControls(s string, keepTabs bool) string {
	var b strings.Builder
	for _, r := range s {
		if strconv.IsPrint(r) || (keepTabs && r == '\t') {
			b.WriteRune(r)
		} else {
			quoted := strconv.QuoteRune(r)
			b.WriteString(quoted[1 : len(quoted)-1])
		}
	}
	return b.String()
}

func md5Error(err error) string {
	var pathErr *os.PathError
	var apiErr smithy.APIError
	switch {
	case errors.As(err, &pathErr):
		return displayText(pathErr.Err.Error())
	case errors.As(err, &apiErr):
		return displayText(strings.TrimSpace(apiErr.ErrorCode() + " " + apiErr.ErrorMessage()))
	default:
		return displayText(err.Error())
	}
}

func (d *md5Display) plainResult(path, sum string, err error) error {
	if err != nil {
		_, writeErr := fmt.Fprintf(d.stderr, "s3md5sum: %s: %s\n", displayText(path), md5Error(err))
		return writeErr
	}
	// GNU md5sum prefixes escaped records with a backslash.
	if strings.ContainsAny(path, "\\\r\n") {
		sum = "\\" + sum
		path = strings.ReplaceAll(path, "\\", "\\\\")
	}
	_, err = fmt.Fprintf(d.out, "%s  %s\n", sum, escapeControls(path, true))
	return err
}

func (d *md5Display) write(s string) error {
	if d.terminal != nil {
		// Reuse the stdout color profile instead of probing tmux for every row.
		s = lipgloss.Sprint(s)
	} else {
		s = ansi.Strip(s)
	}
	_, err := io.WriteString(d.out, s)
	return err
}

func padCell(s string, width int) string {
	return s + strings.Repeat(" ", max(0, width-ansi.StringWidth(s)))
}

// Reserve 32 cells for the digest, four for status and two separators.
// On smaller displays stack the digest below the path so it stays copyable.
const md5FixedWidth = 32 + 4 + 2*3

func (d *md5Display) header() error {
	if !d.table {
		return nil
	}
	title := "状态  路径 / MD5"
	rule := strings.Repeat("─", d.width)
	if w := d.width - md5FixedWidth; w >= 16 {
		title = padCell("路径", w) + " │ " + padCell("MD5", 32) + " │ 状态"
		rule = strings.Repeat("─", w+1) + "┼" + strings.Repeat("─", 34) + "┼─────"
	}
	return d.write(md5Heading.Render(ansi.Hardwrap(title, d.width, true)) + "\n" + md5Rule.Render(rule) + "\n")
}

func (d *md5Display) result(path, sum string, err error) error {
	if !d.table {
		return d.plainResult(path, sum, err)
	}
	if width := d.columns(); d.terminal != nil && width != d.width {
		d.width = width
		if err := d.header(); err != nil {
			return err
		}
	}
	var status string
	switch {
	case err == nil:
		status = md5Success.Render("成功")
		d.ok++
	case errors.Is(err, context.Canceled):
		status, sum = md5Failure.Render("取消"), "—"
	default:
		status, sum = md5Failure.Render("失败"), "—"
		d.failed++
	}
	var b strings.Builder
	path = displayText(path)
	if w := d.width - md5FixedWidth; w >= 16 {
		for i, line := range strings.Split(ansi.Hardwrap(path, w, true), "\n") {
			if i > 0 {
				sum, status = "", ""
			}
			fmt.Fprintf(&b, "%s │ %s │ %s\n", padCell(line, w), padCell(sum, 32), status)
		}
	} else {
		if d.width >= 12 {
			lines := ansi.Hardwrap(path, d.width-6, true)
			b.WriteString(status + "  " + strings.ReplaceAll(lines, "\n", "\n      ") + "\n")
		} else {
			b.WriteString(ansi.Hardwrap(status+"  "+path, d.width, true) + "\n")
		}
		if err == nil {
			indent := ""
			if d.width >= 38 {
				indent = "      "
			}
			b.WriteString(indent + ansi.Hardwrap(sum, d.width, true) + "\n")
		}
	}
	if err != nil && !errors.Is(err, context.Canceled) {
		reason := md5Error(err)
		if d.width >= 12 {
			reason = "  └ " + strings.ReplaceAll(ansi.Hardwrap(reason, d.width-4, true), "\n", "\n    ")
		} else {
			reason = ansi.Hardwrap(reason, d.width, true)
		}
		b.WriteString(reason + "\n")
	}
	return d.write(b.String())
}

func (d *md5Display) footer(canceled bool) error {
	if !d.table {
		return nil
	}
	summary := fmt.Sprintf("成功 %d  ·  失败 %d", d.ok, d.failed)
	if canceled {
		summary += "  ·  已取消"
	}
	return d.write(md5Rule.Render(strings.Repeat("─", d.width)) + "\n" + ansi.Hardwrap(summary, d.width, true) + "\n")
}

// Only the active line is transient. Keep completed rows in scrollback and
// leave the terminal in cooked mode so Ctrl+C still works without reading stdin.
func (d *md5Display) progress(index, total int, path string) (*atomic.Int64, func()) {
	if d.terminal == nil {
		return nil, func() {}
	}
	var read atomic.Int64
	done, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		tick := time.NewTicker(120 * time.Millisecond)
		defer tick.Stop()
		frames := []rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")
		label := displayText(path)
		for i := 0; ; i++ {
			select {
			case <-done:
				if i > 0 {
					fmt.Fprint(d.out, "\r", strings.Repeat(" ", d.columns()-1), "\r")
				}
				return
			case <-tick.C:
				width := max(1, d.columns()-3) // leave room for the terminal's ^C echo
				line := fmt.Sprintf("%c %d/%d  %s  %s", frames[i%len(frames)], index, total, pkg.FormatBytes(read.Load()), label)
				fmt.Fprint(d.out, "\r", padCell(ansi.Truncate(line, width, "…"), width))
			}
		}
	}()
	return &read, func() {
		close(done)
		<-stopped
	}
}
