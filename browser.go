package main

import (
	"context"
	"fmt"
	"strings"
	"sync"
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
	pending               map[string]func() (string, error)
	selected              map[string]bool
	confirmed             bool
	local                 *localSelection
	inspect               *inspection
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
		cache: make(map[string]string), pending: make(map[string]func() (string, error)), selected: make(map[string]bool),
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
	if m.inspect != nil {
		if m.inspect.selectLocal(m, f) {
			return nil
		}
	} else if m.local != nil {
		m.show(m.local.preview(f.Name))
		return nil
	}
	if text, ok := m.cache[f.SHA]; ok {
		m.showContent(f, text)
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
		if len(m.results) == 0 || v.SHA != m.results[m.cursor].SHA || m.pending[v.SHA] != nil {
			return m, nil
		}
		if _, ok := m.cache[v.SHA]; ok {
			return m, nil
		}
		repo := m.repo
		if m.inspect != nil {
			if !m.inspect.needsBlob(m.results[m.cursor].Name) {
				return m, nil
			}
			repo, _ = splitKey(v.Name)
		}
		fetch := sync.OnceValues(func() (string, error) { return m.gh.blob(m.ctx, repo, file(v)) })
		m.pending[v.SHA] = fetch
		return m, func() tea.Msg {
			s, err := fetch()
			return loaded{v.SHA, s, err}
		}
	case loaded:
		delete(m.pending, v.sha)
		if v.err == nil {
			m.cache[v.sha] = v.text
		}
		if len(m.results) > 0 && m.results[m.cursor].SHA == v.sha && !m.reviewing {
			if m.inspect != nil && !m.inspect.needsBlob(m.results[m.cursor].Name) {
				return m, nil
			}
			if v.err != nil {
				if m.inspect != nil {
					m.inspect.action = "Retry"
				}
				m.show("Preview unavailable: " + clean(v.err.Error()))
			} else {
				m.showContent(m.results[m.cursor], v.text)
			}
		}
	case tea.KeyPressMsg:
		if m.inspect != nil {
			if m.inspect.confirming {
				return m, m.confirmRemoval(v)
			}
			if v.Code == tea.KeyEnter {
				return m, m.inspectEnter()
			}
			if v.Code == tea.KeySpace {
				return m, nil
			}
		}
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
				labels := map[string]string{}
				for _, f := range m.chosen() {
					labels[f.Name] = "Remove"
					if m.local.missing[f.Name] {
						labels[f.Name] = "Untrack missing"
					}
				}
				var review strings.Builder
				m.local.titles.render(&review, labels, nil)
				m.show(strings.TrimSuffix(review.String(), "\n\n"))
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

func (m *browser) left() int {
	if m.inspect != nil {
		return min(58, max(29, m.width/2))
	}
	return min(48, m.width*9/20)
}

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
	title := "Search"
	owner, _, _ := strings.Cut(m.repo, "/")
	header := "@" + owner
	if m.local != nil {
		title = "Uninstall"
		header = fmt.Sprintf("Instructions  %d/%d", len(m.results), len(m.files))
	}
	if m.inspect != nil {
		title = "Outdated"
	}
	rows := []string{accent.Render(ansi.Truncate(header, w, "…"))}
	rows = append(rows, m.instructionRows(w, h)...)
	left := lipgloss.NewStyle().Width(w).Render(strings.Join(rows, "\n"))
	heading := "Preview"
	if m.inspect != nil && len(m.results) > 0 && m.inspect.labels[m.results[m.cursor].Name] == "Update available" {
		heading = "Changes"
	}
	if len(m.results) > 0 {
		_, name := m.displayPath(m.cursor)
		heading += "  " + instructionName(name)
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
	if m.inspect != nil {
		help = "↑↓ Move  Esc quit"
		if m.inspect.action != "" {
			help = "Enter " + m.inspect.action + "  " + help
		}
		if m.width >= 60 {
			help += "  PgUp/PgDn scroll"
		}
		if m.inspect.confirming {
			help = "Uninstall this instruction? [y/N]  Esc cancel"
		}
	}
	v.Content = accent.Render("UseMine") + "   " + title + "\n" +
		m.input.View() + "\n\n" + lipgloss.JoinHorizontal(lipgloss.Top, left, divider, right) + "\n\n" + subtle.Render(help)
	return v
}

// Keep the full key for selection and filtering. Only the list splits it for display.
func (m *browser) displayPath(i int) (repo, name string) {
	key := m.results[i].Name
	if m.local == nil {
		return "", key
	}
	return splitKey(key)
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
			rows = append(rows, accent.Render(ansi.Truncate(m.local.titles[repo], w, "…")))
			last = repo
		}
		key := m.results[i].Name
		name = instructionName(name)
		mark := "[ ] "
		if m.selected[key] {
			mark = "[✓] "
		}
		if m.local != nil && m.local.missing[key] {
			mark += "Missing  "
		}
		if m.inspect != nil {
			mark = m.inspect.labels[key] + "  "
		}
		available := w - 2 - ansi.StringWidth(mark)
		if width := ansi.StringWidth(name); width > available {
			name = ansi.TruncateLeft(name, width-available+1, "…")
		}
		label := mark + ansi.Truncate(name, available, "…")
		if i == m.cursor {
			rows = append(rows, accent.Render("› "+label))
		} else {
			rows = append(rows, "  "+label)
		}
	}
	return rows
}

// Called after the browser exits. A preview command may still be in flight.
func (m *browser) installContent(f file) (string, error) {
	if text, ok := m.cache[f.SHA]; ok {
		return text, nil
	}
	fetch := m.pending[f.SHA]
	if fetch == nil {
		fetch = func() (string, error) { return m.gh.blob(m.ctx, m.repo, f) }
	}
	text, err := fetch()
	if err == nil {
		m.cache[f.SHA] = text
	}
	return text, err
}
