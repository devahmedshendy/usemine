package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"pgregory.net/rapid"
)

func TestFastProgressSilent(t *testing.T) {
	var out strings.Builder
	p := startProgress(&out, func() int { return 80 }, nil, func() {})
	p.show("Loading instructions…", 0, 0, "@owner")
	p.finish()
	if out.Len() != 0 {
		t.Fatal(out.String())
	}
}

func TestProgressOutdated(t *testing.T) {
	dir, _ := removalFixture(t)
	var out strings.Builder
	ticks := make(chan time.Time)
	p := startProgress(&out, func() int { return 80 }, ticks, func() {})
	gh := github{&http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		ticks <- time.Now()
		return treeResponse(200, `{"tree":[]}`), nil
	})}, "https://example.test"}
	if err := checkUpdates(t.Context(), dir, gh, &out, p); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Checking repositories  1/2  @a", "Checking repositories  2/2  @b", "\r\x1b[2K@a\n"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q in %q", want, out.String())
		}
	}
}

func TestCancelDuringCheck(t *testing.T) {
	dir, _ := removalFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls := 0
	gh := github{&http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		calls++
		cancel()
		return nil, r.Context().Err()
	})}, "https://example.test"}
	var out strings.Builder
	err := outdated(ctx, dir, gh, &out)
	if !errors.Is(err, context.Canceled) || calls != 1 || out.Len() != 0 {
		t.Fatal(err, calls, out.String())
	}
}

func TestCancelInstallWhilePreparing(t *testing.T) {
	dir := t.TempDir()
	sha := strings.Repeat("a", 40)
	existing := file{Name: "old.md", SHA: sha}
	if _, err := install(dir, testRepo, []file{existing}, func(file) (string, error) { return "keep", nil }); err != nil {
		t.Fatal(err)
	}
	before := readText(t, dir, "usemine.json")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var out strings.Builder
	ticks := make(chan time.Time)
	p := startProgress(&out, func() int { return 80 }, ticks, func() {})
	fresh := file{Name: "roles/new.md", SHA: sha}
	_, err := installWithProgress(ctx, dir, testRepo, []file{existing, fresh, fresh}, func(f file) (string, error) {
		ticks <- time.Now()
		cancel()
		return "new", nil
	}, p)
	p.finish()
	if !errors.Is(err, context.Canceled) || !strings.Contains(out.String(), "Preparing instructions  1/1  roles/new") {
		t.Fatal(err, out.String())
	}
	if before != readText(t, dir, "usemine.json") || readText(t, dir, ".usemine", testRepo, existing.Name) != "keep" {
		t.Fatal("changed existing installation")
	}
	if _, err := os.Stat(dir + "/.usemine/" + testRepo + "/" + fresh.Name); !os.IsNotExist(err) {
		t.Fatal("created file after cancellation")
	}
}

func TestInstallSharesPendingPreview(t *testing.T) {
	var requests atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})
	gh := github{&http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		if requests.Add(1) == 1 {
			close(started)
		}
		<-release
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("raw\ttext"))}, nil
	})}, "https://example.test"}
	f := file{Name: "one.md", SHA: strings.Repeat("a", 40)}
	m := newBrowser(t.Context(), gh, testRepo, []file{f})
	_, cmd := m.Update(focus(f))
	go cmd()
	<-started
	close(release)
	// The UI has exited without receiving the preview result.
	for _, name := range []string{"one.md", "two.md"} {
		text, err := m.installContent(file{Name: name, SHA: f.SHA})
		if err != nil || text != "raw\ttext" || requests.Load() != 1 {
			t.Fatal(err, text, requests.Load())
		}
	}
}

func TestPropertyProgressFitsTerminal(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		width := rapid.IntRange(5, 100).Draw(rt, "width")
		detail := rapid.String().Draw(rt, "detail") + "\n\x1b[2J"
		var out strings.Builder
		ticks := make(chan time.Time)
		p := startProgress(&out, func() int { return width }, ticks, func() {})
		p.show("Checking repositories", 1, 2, detail)
		ticks <- time.Now()
		p.finish()
		plain := strings.ReplaceAll(out.String(), "\r\x1b[2K", "")
		if strings.ContainsAny(plain, "\r\n\x1b") || ansi.StringWidth(plain) >= width {
			rt.Fatalf("overflow in %d: %q", width, plain)
		}
	})
}
