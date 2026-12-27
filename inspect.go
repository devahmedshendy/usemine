package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/aymanbagabas/go-udiff"
	"github.com/charmbracelet/x/term"
)

func runOutdated(ctx context.Context, dir string, gh github, out io.Writer) error {
	for {
		var report updateReport
		err := report.check(ctx, dir, gh, out, terminalProgress())
		incomplete := errors.Is(err, errIncomplete)
		if err != nil && !incomplete {
			return err
		}
		if !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(os.Stdout.Fd()) {
			return err
		}
		prompt := "Inspect changes? [y/N]"
		if len(report.labels) == 0 {
			if !incomplete {
				return nil
			}
			prompt = "Retry check? [y/N]"
		} else if incomplete {
			prompt += "  (r to retry check)"
		}
		fmt.Fprint(out, prompt+" ")
		reply := make(chan string, 1)
		go func() {
			line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
			reply <- strings.ToLower(strings.TrimSpace(line))
		}()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case answer := <-reply:
			if answer == "r" && incomplete {
				continue
			}
			if answer != "y" && answer != "yes" {
				return err
			}
			if len(report.labels) == 0 {
				continue
			}
		}
		if inspectErr := report.browse(ctx, dir, gh, out); inspectErr != nil {
			return inspectErr
		}
		return err
	}
}

type inspection struct {
	*updateReport
	dir        string
	action     string
	confirming bool
	original   string
	completed  map[string]string
}

func (r *updateReport) browser(ctx context.Context, dir string, root *os.Root, gh github) *browser {
	var files []file
	local := &localSelection{root: root, titles: r.titles, missing: map[string]bool{}}
	for _, key := range slices.Sorted(maps.Keys(r.labels)) {
		sha := r.recorded[key].SHA
		if newer, ok := r.latest[key]; ok {
			sha = newer
		}
		files = append(files, file{Name: key, SHA: sha})
		local.missing[key] = r.labels[key] == "Missing"
	}
	b := newBrowser(ctx, gh, "Outdated", files)
	b.local = local
	b.inspect = &inspection{updateReport: r, dir: dir, completed: map[string]string{}}
	return b
}

func (r *updateReport) browse(ctx context.Context, dir string, gh github, out io.Writer) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	b := r.browser(ctx, dir, root, gh)
	if _, err = tea.NewProgram(b, tea.WithContext(ctx)).Run(); err != nil {
		return err
	}
	if len(b.inspect.completed) > 0 {
		var summary strings.Builder
		r.titles.render(&summary, b.inspect.completed, nil)
		_, err = io.WriteString(out, summary.String())
	}
	return err
}

func (s *inspection) needsBlob(key string) bool {
	return s.labels[key] == "Update available" || s.labels[key] == "Missing"
}

func (s *inspection) selectLocal(b *browser, f file) bool {
	s.action = ""
	s.original = ""
	if done := s.completed[f.Name]; done != "" {
		b.show(done)
		return true
	}
	if s.labels[f.Name] == "Removed upstream" {
		s.action = "Uninstall"
		b.show(b.local.preview(f.Name))
		return true
	}
	return false
}

func (b *browser) showContent(f file, text string) {
	s := b.inspect
	if s == nil {
		b.show(clean(text))
		return
	}
	if s.labels[f.Name] == "Missing" {
		s.action = "Restore"
		b.show("Recorded revision\n\n" + clean(text))
		return
	}
	_, old, err := previewCurrent(b.local.root, f.Name)
	if err != nil {
		s.action = "Retry"
		b.show(clean(err.Error()))
		return
	}
	s.original = old
	s.action = "Update"
	diff := udiff.Unified("Installed", "Upstream", old, text)
	if diff == "" {
		diff = "Content already matches. Update the recorded revision."
	}
	b.show(clean(diff))
}

func (b *browser) inspectEnter() tea.Cmd {
	s := b.inspect
	if len(b.results) == 0 || b.width < 48 || b.height < 10 {
		return nil
	}
	f := b.results[b.cursor]
	switch s.action {
	case "Retry":
		return b.selectFile()
	case "Uninstall":
		s.confirming = true
	case "Restore", "Update":
		b.applyInspection(f)
	}
	return nil
}

func (b *browser) confirmRemoval(k tea.KeyPressMsg) tea.Cmd {
	switch k.String() {
	case "ctrl+c":
		return tea.Quit
	case "y", "Y":
		if b.width >= 48 && b.height >= 10 {
			b.applyInspection(b.results[b.cursor])
		}
	case "n", "N", "esc", "enter":
	default:
		return nil
	}
	b.inspect.confirming = false
	return nil
}

func (b *browser) applyInspection(f file) {
	s := b.inspect
	done := map[string]string{"Update": "Updated", "Restore": "Restored", "Uninstall": "Uninstalled"}[s.action]
	if err := b.applyChange(f); err != nil {
		s.action = ""
		b.show("Action failed: " + clean(err.Error()) + "\nRun outdated again to refresh.")
		return
	}
	s.labels[f.Name] = done
	s.completed[f.Name] = done
	s.action = ""
	b.show(done)
}

func (b *browser) applyChange(f file) error {
	s := b.inspect
	if s.action == "Uninstall" {
		return uninstall(s.dir, b.local, []file{f})
	}
	if s.action != "Restore" && s.action != "Update" {
		return errors.New("no action available")
	}
	text, ok := b.cache[f.SHA]
	if !ok {
		return errors.New("preview not loaded")
	}
	return withProjectChange(s.dir, func(state *projectState) error {
		recorded := s.recorded[f.Name]
		if s.action == "Restore" {
			return state.restore(f, recorded, text)
		}
		return state.update(f, recorded, s.original, text)
	})
}
