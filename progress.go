package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
)

// The command owns the progress line and clears it before handing off to
// Bubble Tea or printing a report. Non-interactive output stays plain.
type progress struct {
	updates chan string
	done    chan struct{}
}

func terminalProgress() *progress {
	fd := os.Stderr.Fd()
	if !term.IsTerminal(fd) || !term.IsTerminal(os.Stdout.Fd()) || os.Getenv("TERM") == "dumb" {
		return nil
	}
	ticker := time.NewTicker(100 * time.Millisecond)
	return startProgress(os.Stderr, func() int {
		width, _, _ := term.GetSize(fd)
		return width
	}, ticker.C, ticker.Stop)
}

func startProgress(out io.Writer, width func() int, ticks <-chan time.Time, stop func()) *progress {
	p := &progress{updates: make(chan string), done: make(chan struct{})}
	go func() {
		defer close(p.done)
		defer stop()
		frames := []rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")
		frame := 0
		var line string
		for {
			select {
			case next, ok := <-p.updates:
				if !ok {
					if frame > 0 {
						fmt.Fprint(out, "\r\x1b[2K")
					}
					return
				}
				line = next
			case <-ticks:
				w := width()
				if line == "" || w < 5 {
					continue
				}
				text := string(frames[frame%len(frames)]) + " " + line
				fmt.Fprint(out, "\r\x1b[2K", ansi.Truncate(text, w-1, "…"))
				frame++
			}
		}
	}()
	return p
}

func (p *progress) show(action string, index, total int, detail string) {
	if p == nil {
		return
	}
	if total > 0 {
		action += fmt.Sprintf("  %d/%d", index, total)
	}
	if detail != "" {
		action += "  " + strings.ReplaceAll(clean(detail), "\n", " ")
	}
	p.updates <- action
}

func (p *progress) finish() {
	if p != nil && p.updates != nil {
		close(p.updates)
		<-p.done
		p.updates = nil
	}
}
