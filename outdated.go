package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

var errIncomplete = errors.New("some repositories could not be checked")

func outdated(ctx context.Context, dir string, gh github, out io.Writer) error {
	return checkUpdates(ctx, dir, gh, out, nil)
}

func checkUpdates(ctx context.Context, dir string, gh github, out io.Writer, p *progress) error {
	return new(updateReport).check(ctx, dir, gh, out, p)
}

type updateReport struct {
	labels   map[string]string
	titles   headings
	recorded map[string]revision
	latest   map[string]string
}

func (report *updateReport) check(ctx context.Context, dir string, gh github, out io.Writer, p *progress) error {
	defer p.finish()
	m, err := readManifest(filepath.Join(dir, "usemine.json"))
	if err != nil {
		return err
	}
	if len(m.Instructions) == 0 {
		_, err = fmt.Fprintln(out, "No instructions installed.")
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()

	labels := map[string]string{}
	pending := map[string][]string{}
	for key := range m.Instructions {
		_, exists, err := localPath(root, key)
		if err != nil {
			return err
		}
		parts := strings.SplitN(key, "/", 3)
		repo := parts[0] + "/" + parts[1]
		if !slug.MatchString(repo) {
			return fmt.Errorf("invalid repository %q", repo)
		}
		if !exists {
			labels[key] = "Missing"
			continue
		}
		pending[repo] = append(pending[repo], parts[2])
	}
	absent := len(labels)
	updates, removed := 0, 0
	notices := map[string]string{}
	titles := repositoryHeadings(slices.Collect(maps.Keys(m.Instructions)))
	*report = updateReport{labels, titles, m.Instructions, map[string]string{}}
	for i, repo := range slices.Sorted(maps.Keys(pending)) {
		if err := ctx.Err(); err != nil {
			return err
		}
		p.show("Checking repositories", i+1, len(pending), titles[repo])
		files, err := gh.tree(ctx, repo)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		remote := map[string]string{}
		for _, f := range files {
			if !blobID.MatchString(f.SHA) || f.Name == "" || remote[f.Name] != "" {
				err = errors.New("invalid GitHub tree")
				break
			}
			remote[f.Name] = f.SHA
		}
		if err != nil {
			reason := "Repository unavailable"
			if errors.Is(err, context.DeadlineExceeded) {
				reason = "Request timed out"
			}
			notices[repo] = "Unable to check · " + reason
			continue
		}
		for _, name := range pending[repo] {
			key := repo + "/" + name
			sha, ok := remote[name]
			if !ok {
				labels[key] = "Removed upstream"
				removed++
			} else if sha != m.Instructions[key].SHA {
				report.latest[key] = sha
				labels[key] = "Update available"
				updates++
			}
		}
	}
	p.finish()
	if len(labels) == 0 && len(notices) == 0 {
		_, err = fmt.Fprintln(out, "All instructions are up to date.")
		return err
	}
	var b strings.Builder
	titles.render(&b, labels, notices)
	var summary []string
	if updates > 0 {
		word := "updates"
		if updates == 1 {
			word = "update"
		}
		summary = append(summary, fmt.Sprintf("%d %s available", updates, word))
	}
	if absent > 0 {
		summary = append(summary, fmt.Sprintf("%d missing", absent))
	}
	if removed > 0 {
		summary = append(summary, fmt.Sprintf("%d removed upstream", removed))
	}
	if len(summary) > 0 {
		fmt.Fprintln(&b, strings.Join(summary, " · "))
	}
	if n := len(notices); n > 0 {
		word := "repositories"
		if n == 1 {
			word = "repository"
		}
		fmt.Fprintf(&b, "%d %s could not be checked\n", n, word)
	}
	if _, err := io.WriteString(out, b.String()); err != nil {
		return err
	}
	if len(notices) > 0 {
		return errIncomplete
	}
	return nil
}
