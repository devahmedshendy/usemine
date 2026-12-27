// Command cireport reads go test -json from stdin. The CI pipeline uses
// pipefail so failures in the full suite still fail the job.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type property struct{ capability, description, coverage, result, scenarios string }
type event struct{ Package, Test, Action, Key, Value, Output string }

func collect(in io.Reader, logs io.Writer) ([]property, error) {
	d := json.NewDecoder(in)
	tests := map[string]*property{}
	var keys []string
	for {
		var e event
		if err := d.Decode(&e); err == io.EOF {
			break
		} else if err != nil {
			return nil, err
		}
		if e.Output != "" {
			fmt.Fprint(logs, e.Output)
		}
		if e.Test == "" {
			continue
		}
		key := e.Package + "/" + e.Test
		if e.Action == "attr" {
			p := tests[key]
			if p == nil {
				p = &property{}
				tests[key] = p
				keys = append(keys, key)
			}
			switch e.Key {
			case "capability":
				p.capability = e.Value
			case "property":
				p.description = e.Value
			case "scenarios":
				p.scenarios = e.Value
			case "coverage":
				p.coverage = e.Value
			}
		}
		if p := tests[key]; p != nil && (e.Action == "pass" || e.Action == "fail" || e.Action == "skip") {
			p.result = e.Action
		}
	}
	var props []property
	for _, k := range keys {
		if p := tests[k]; p.description != "" {
			props = append(props, *p)
		}
	}
	return props, nil
}

type span struct{ start, end int }
type changes map[string][]span

var hunk = regexp.MustCompile(`^@@ -[0-9,]+ \+([0-9]+)(?:,([0-9]+))? @@`)
var block = regexp.MustCompile(`^(.+):([0-9]+)\.[0-9]+,([0-9]+)\.[0-9]+ [0-9]+ [1-9][0-9]*$`)

func changedLines(diff string) changes {
	lines := changes{}
	var path string
	for _, line := range strings.Split(diff, "\n") {
		if strings.HasPrefix(line, "+++ b/") {
			path = strings.TrimPrefix(line, "+++ b/")
		}
		if m := hunk.FindStringSubmatch(line); m != nil {
			start, _ := strconv.Atoi(m[1])
			n := 1
			if m[2] != "" {
				n, _ = strconv.Atoi(m[2])
			}
			if n > 0 {
				lines[path] = append(lines[path], span{start, start + n - 1})
			}
		}
	}
	return lines
}

func overlaps(diff changes, profile, module string) []string {
	var files []string
	for _, line := range strings.Split(profile, "\n") {
		m := block.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		path := strings.TrimPrefix(m[1], module+"/")
		start, _ := strconv.Atoi(m[2])
		end, _ := strconv.Atoi(m[3])
		for _, s := range diff[path] {
			if s.start <= end && s.end >= start {
				files = append(files, path)
				break
			}
		}
	}
	slices.Sort(files)
	return slices.Compact(files)
}

func pushDiff() changes {
	base := os.Getenv("PUSH_BEFORE")
	if base == "" || strings.Trim(base, "0") == "" {
		return nil
	}
	diff, err := exec.Command("git", "diff", "--no-ext-diff", "--no-color", "--no-renames", "--src-prefix=a/", "--dst-prefix=b/", "-U0", base, "HEAD", "--", "*.go").Output()
	if err != nil {
		log.Printf("Push comparison unavailable: %v", err)
		return nil
	}
	return changedLines(string(diff))
}

func related(p property, diff changes, module string) ([]string, error) {
	if p.coverage == "" {
		return nil, nil
	}
	file := filepath.Join(p.coverage, "profile.txt")
	if out, err := exec.Command("go", "tool", "covdata", "textfmt", "-i="+p.coverage, "-o="+file).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("%v: %s", err, out)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	if !strings.Contains(string(data), module+"/") {
		return nil, fmt.Errorf("no CLI coverage recorded")
	}
	return overlaps(diff, string(data), module), nil
}

func report(out io.Writer, props []property, diff changes, module string) {
	fmt.Fprintf(out, "## Product verification · %s\n\n", os.Getenv("RUNNER_OS"))
	if len(props) == 0 {
		fmt.Fprintln(out, "No property results received.")
		return
	}
	if diff == nil {
		fmt.Fprintln(out, "Push comparison unavailable. Showing all reported properties.")
	}
	var changed, rest []string
	for _, p := range props {
		status := map[string]string{"pass": "✅ Passed", "fail": "❌ Failed", "skip": "⏭️ Skipped"}[p.result]
		if status == "" {
			status = "⚪ Incomplete"
		}
		row := fmt.Sprintf("- %s · **%s** — %s", status, p.capability, p.description)
		if p.result == "pass" && p.scenarios != "" {
			row += fmt.Sprintf(" (%s generated scenarios)", p.scenarios)
		}
		if diff != nil && (p.result == "pass" || p.result == "fail") {
			files, err := related(p, diff, module)
			if err != nil || p.coverage == "" {
				row += " _(coverage unavailable)_"
				if err != nil {
					log.Print(err)
				}
			} else if len(files) > 0 {
				changed = append(changed, row+"  \n  `"+strings.Join(files, "`, `")+"`")
				continue
			}
		}
		rest = append(rest, row)
	}
	if diff != nil {
		fmt.Fprintln(out, "\n### Properties exercising changed code")
		if len(changed) == 0 {
			fmt.Fprintln(out, "No overlap detected.")
		}
		for _, r := range changed {
			fmt.Fprintln(out, r)
		}
	}
	if len(rest) > 0 {
		if diff != nil {
			fmt.Fprintln(out, "\n### Other reported properties")
		} else {
			fmt.Fprintln(out, "\n### Reported properties")
		}
		for _, r := range rest {
			fmt.Fprintln(out, r)
		}
	}
	fmt.Fprintln(out, "\nOnly annotated tests are listed. Overlap uses executed Go blocks and added or modified lines. Deletions and indirect effects may be missed.")
}

func main() {
	props, err := collect(os.Stdin, os.Stdout)
	if err != nil {
		log.Fatal(err)
	}
	out, err := os.OpenFile(os.Getenv("GITHUB_STEP_SUMMARY"), os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0600)
	if err != nil {
		log.Fatal(err)
	}
	module, err := exec.Command("go", "list", "-m").Output()
	if err != nil {
		log.Fatal(err)
	}
	report(out, props, pushDiff(), strings.TrimSpace(string(module)))
	if err := out.Close(); err != nil {
		log.Fatal(err)
	}
}
