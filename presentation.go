package main

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
)

func splitKey(key string) (string, string) {
	parts := strings.SplitN(key, "/", 3)
	return parts[0] + "/" + parts[1], parts[2]
}

func withoutSuffix(s, suffix string) string {
	if len(s) > len(suffix) && strings.EqualFold(s[len(s)-len(suffix):], suffix) {
		return s[:len(s)-len(suffix)]
	}
	return s
}

func instructionName(path string) string {
	return withoutSuffix(strings.ReplaceAll(clean(path), "\n", " "), ".md")
}

type headings map[string]string

// Derive names from the whole inventory so filtering never changes a heading.
func repositoryHeadings(keys []string) headings {
	titles := headings{}
	counts := map[string]int{}
	for _, key := range keys {
		repo, _ := splitKey(key)
		if _, ok := titles[repo]; ok {
			continue
		}
		owner, _, _ := strings.Cut(repo, "/")
		titles[repo] = "@" + owner
		counts[owner]++
	}
	for repo := range titles {
		owner, name, _ := strings.Cut(repo, "/")
		if counts[owner] > 1 {
			short := withoutSuffix(name, ".usemine")
			// Preserve a distinguishing suffix if both libraries exist.
			if _, exists := titles[owner+"/"+short]; exists {
				short = name
			}
			titles[repo] += " / " + short
		}
	}
	return titles
}

func (titles headings) render(b *strings.Builder, labels, notices map[string]string) {
	groups := map[string][]string{}
	width := 0
	for key, status := range labels {
		repo, _ := splitKey(key)
		groups[repo] = append(groups[repo], key)
		width = max(width, len(status))
	}
	for _, repo := range slices.Sorted(maps.Keys(titles)) {
		keys := groups[repo]
		if len(keys) == 0 && notices[repo] == "" {
			continue
		}
		fmt.Fprintf(b, "%s\n\n", titles[repo])
		if msg := notices[repo]; msg != "" {
			fmt.Fprintln(b, "  "+msg)
		}
		slices.Sort(keys)
		for _, key := range keys {
			_, name := splitKey(key)
			fmt.Fprintf(b, "  %-*s  %s\n", width, labels[key], instructionName(name))
		}
		b.WriteByte('\n')
	}
}

func reportInstall(out io.Writer, repo string, chosen []file, added []string) error {
	labels := map[string]string{}
	for _, f := range chosen {
		labels[repo+"/"+f.Name] = "Already installed"
	}
	for _, key := range added {
		labels[key] = "Installed"
	}
	var b strings.Builder
	repositoryHeadings(slices.Collect(maps.Keys(labels))).render(&b, labels, nil)
	fmt.Fprintf(&b, "%d installed · %d already installed\n", len(added), len(chosen)-len(added))
	_, err := io.WriteString(out, b.String())
	return err
}
