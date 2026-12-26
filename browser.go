package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

type browser struct {
	ctx                   context.Context
	gh                    github
	repo                  string
	files, results        []file
	cursor, width, height int
	input                 textinput.Model
	pane                  viewport.Model
	cache                 map[string]string
	pending               map[string]bool
	selected              map[string]bool
	confirmed             bool
	local                 *localSelection
	reviewing             bool
	previewText           string
}
type focus file
type loaded struct {
	sha, text string
	err       error
}

func newBrowser(ctx context.Context, gh github, repo string, files []file) *browser {
	m := &browser{
		ctx: ctx, gh: gh, repo: repo, files: files, results: files,
		input: textinput.New(), pane: viewport.New(),
		cache: make(map[string]string), pending: make(map[string]bool), selected: make(map[string]bool),
	}
	m.input.Placeholder = "Filter by name"
	m.input.Prompt = "Search  "

	return m
}

func (m *browser) chosen() []file {
	var chosen []file
	for _, f := range m.files {
		if m.selected[f.Name] {
			chosen = append(chosen, f)
		}
	}
	return chosen
}

func (m *browser) Init() tea.Cmd { return tea.Batch(m.input.Focus(), m.selectFile()) }

func (m *browser) show(text string) {
	m.previewText = text
	if m.pane.Width() > 0 {
		m.pane.SetContent(ansi.Wrap(text, m.pane.Width(), ""))
	}
}

func (m *browser) selectFile() tea.Cmd {
	m.pane.GotoTop()
	if len(m.results) == 0 {
		m.show("No matching instructions.")
		return nil
	}
	f := m.results[m.cursor]
	if m.local != nil {
		m.show(m.local.preview(f.Name))
		return nil
	}
	if text, ok := m.cache[f.SHA]; ok {
		m.show(clean(text))
		return nil
	}
	m.show("Loading…")
	// Skip intermediate rows while the user holds an arrow key.
	return tea.Tick(130*time.Millisecond, func(time.Time) tea.Msg { return focus(f) })
}

func (m *browser) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch v := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = v.Width, v.Height
		m.input.SetWidth(max(1, v.Width-12))
		if m.reviewing {
			m.pane.SetWidth(max(1, v.Width))
		} else {
			m.pane.SetWidth(max(1, v.Width-m.left()-5))
		}
		m.pane.SetHeight(max(1, v.Height-6))
		m.show(m.previewText)
	case focus:
		if len(m.results) == 0 || v.SHA != m.results[m.cursor].SHA || m.pending[v.SHA] {
			return m, nil
		}
		if _, ok := m.cache[v.SHA]; ok {
			return m, nil
		}
		m.pending[v.SHA] = true
		return m, func() tea.Msg {
			s, err := m.gh.blob(m.ctx, m.repo, file(v))
			return loaded{v.SHA, s, err}
		}
	case loaded:
		delete(m.pending, v.sha)
		if v.err == nil {
			m.cache[v.sha] = v.text
		}
		if len(m.results) > 0 && m.results[m.cursor].SHA == v.sha {
			if v.err != nil {
				m.show("Preview unavailable: " + v.err.Error())
			} else {
				m.show(clean(v.text))
			}
		}
	case tea.KeyPressMsg:
		if m.reviewing {
			return m, m.reviewKey(v)
		}
		switch v.Code {
		case tea.KeySpace:
			if len(m.results) > 0 {
				name := m.results[m.cursor].Name
				if m.selected[name] {
					delete(m.selected, name)
				} else {
					m.selected[name] = true
				}
			}
			return m, nil
		case tea.KeyEnter:
			if len(m.selected) == 0 {
				return m, nil
			}
			if m.local != nil {
				m.reviewing = true
				m.pane.SetWidth(max(1, m.width))
				m.pane.GotoTop()
				var lines []string
				for _, f := range m.chosen() {
					lines = append(lines, m.local.label(f.Name))
				}
				m.show(strings.Join(lines, "\n"))
				return m, nil
			}
			m.confirmed = true
			return m, tea.Quit
		case tea.KeyEsc:
			return m, tea.Quit
		case tea.KeyUp, tea.KeyDown:
			old := m.cursor
			if v.Code == tea.KeyUp {
				m.cursor = max(0, m.cursor-1)
			} else if m.cursor+1 < len(m.results) {
				m.cursor++
			}
			if old != m.cursor {
				return m, m.selectFile()
			}
			return m, nil
		case tea.KeyPgUp:
			m.pane.ScrollUp(m.pane.Height())
			return m, nil
		case tea.KeyPgDown:
			m.pane.ScrollDown(m.pane.Height())
			return m, nil
		}
		if v.String() == "ctrl+c" {
			return m, tea.Quit
		}

	}
	old := m.input.Value()
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	if m.input.Value() != old {
		q := strings.ToLower(m.input.Value())
		m.results = nil
		for _, f := range m.files {
			if strings.Contains(strings.ToLower(f.Name), q) {
				m.results = append(m.results, f)
			}
		}
		m.cursor = 0
		cmd = tea.Batch(cmd, m.selectFile())
	}
	return m, cmd
}

func (m *browser) left() int { return min(48, m.width*9/20) }

var accent = lipgloss.NewStyle().Foreground(lipgloss.Color("#55DCC8")).Bold(true)
var subtle = lipgloss.NewStyle().Foreground(lipgloss.Color("#9099AC"))

func (m *browser) View() tea.View {
	v := tea.NewView("Resize to 48 × 10 or larger. Esc to quit.")
	v.AltScreen = true
	if m.width < 48 || m.height < 10 {
		return v
	}
	if m.reviewing {
		v.Content = accent.Render("UseMine   Uninstall") + "\n\n" + m.pane.View() + "\n\n" +
			accent.Render(fmt.Sprintf("Remove selected instructions (%d)? [y/N]", len(m.selected))) + "\n" +
			subtle.Render("↑↓ scroll  Esc cancel")
		return v
	}
	w, h := m.left(), m.pane.Height()
	rows := []string{accent.Render(ansi.Truncate(fmt.Sprintf("Instructions  %d/%d", len(m.results), len(m.files)), w, "…"))}
	rows = append(rows, m.instructionRows(w, h)...)
	left := lipgloss.NewStyle().Width(w).Render(strings.Join(rows, "\n"))
	heading := "Preview"
	if len(m.results) > 0 {
		heading += "  " + strings.ReplaceAll(clean(m.results[m.cursor].Name), "\n", " ")
	}
	right := accent.Render(ansi.Truncate(heading, m.pane.Width(), "…")) + "\n" + m.pane.View()
	divider := subtle.Render(strings.TrimSuffix(strings.Repeat(" │  \n", h+1), "\n"))
	action := "install"
	if m.local != nil {
		action = "review"
	}
	help := fmt.Sprintf("%d selected  Space select  Enter %s  Esc quit", len(m.selected), action)
	if m.width < 54 {
		help = fmt.Sprintf("%d ✓  Space select  Enter %s  Esc quit", len(m.selected), action)
	}
	if m.width >= 78 {
		help += "  ↑↓ move  PgUp/PgDn scroll"
	}
	v.Content = accent.Render("UseMine") + "   " + ansi.Truncate(m.repo, m.width-11, "…") + "\n" +
		m.input.View() + "\n\n" + lipgloss.JoinHorizontal(lipgloss.Top, left, divider, right) + "\n\n" + subtle.Render(help)
	return v
}

// Keep the full key for selection and filtering. Only the list splits it for display.
func (m *browser) displayPath(i int) (repo, name string) {
	key := m.results[i].Name
	if m.local == nil {
		return "", strings.ReplaceAll(clean(key), "\n", " ")
	}
	parts := strings.SplitN(key, "/", 3)
	return parts[0] + "/" + parts[1], parts[2]
}

func (m *browser) instructionRows(w, h int) []string {
	if len(m.results) == 0 {
		return nil
	}
	// Count headers separately so the first visible group always has a title.
	start := m.cursor
	repo, _ := m.displayPath(start)
	used := 1
	if repo != "" {
		used++
	}
	for start > 0 && used < h {
		prev, _ := m.displayPath(start - 1)
		used++
		if prev != repo {
			used++
		}
		if used > h {
			break
		}
		start--
		repo = prev
	}

	var rows []string
	last := ""
	for i := start; i < len(m.results) && len(rows) < h; i++ {
		repo, name := m.displayPath(i)
		if repo != last {
			if len(rows)+2 > h {
				break
			}
			rows = append(rows, subtle.Render(ansi.Truncate("▼ "+repo, w, "…")))
			last = repo
		}
		key := m.results[i].Name
		name = strings.TrimSuffix(name, ".md")
		mark := "○ "
		if m.selected[key] {
			mark = "✓ "
		}
		if m.local != nil {
			if m.local.missing[key] {
				name += " (missing)"
			}
			if n := ansi.StringWidth(name) - (w - 6); n > 0 {
				name = ansi.TruncateLeft(name, n, "…")
			}
		}
		label := mark + ansi.Truncate(name, w-5, "…")
		if i == m.cursor {
			rows = append(rows, accent.Render("› "+label))
		} else {
			rows = append(rows, "  "+label)
		}
	}
	return rows
}
