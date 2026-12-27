package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"unicode"
)

type github struct {
	client *http.Client
	base   string
}

type file struct {
	Name            string `json:"path"`
	Type, Mode, SHA string
	Size            int64
}

var slug = regexp.MustCompile(`^[a-zA-Z0-9-]+/[a-zA-Z0-9_.-]+$`)
var missing = errors.New("not found or not public")

func (g github) get(ctx context.Context, path, accept string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", g.base+"/repos/"+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	res, err := g.client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode == http.StatusOK {
		return res.Body, nil
	}
	res.Body.Close()
	switch res.StatusCode {
	case 404:
		return nil, missing
	case 403, 429:
		return nil, errors.New("GitHub denied access or rate-limited this request; try again later")
	}
	return nil, fmt.Errorf("GitHub returned HTTP %d", res.StatusCode)
}

func (g github) list(ctx context.Context, name string) (string, []file, error) {
	if !slug.MatchString(name) || strings.HasSuffix(name, "/.") || strings.HasSuffix(name, "/..") {
		return "", nil, errors.New("expected OWNER/REPOSITORY, e.g. devahmedshendy/instructions")
	}
	repo := name
	if !strings.HasSuffix(strings.ToLower(name), ".usemine") {
		repo += ".usemine"
	}
	files, err := g.tree(ctx, repo)
	if errors.Is(err, missing) && repo != name {
		repo = name
		files, err = g.tree(ctx, repo)
	}
	if err != nil {
		return "", nil, fmt.Errorf("cannot open %s: %w", repo, err)
	}
	return repo, files, nil
}

// A tracked repository must be checked by its exact name, without search aliases.
func (g github) tree(ctx context.Context, repo string) ([]file, error) {
	body, err := g.get(ctx, repo+"/git/trees/HEAD?recursive=1", "application/vnd.github+json")
	if err != nil {
		return nil, err
	}
	defer body.Close()
	return decodeTree(body)
}

func decodeTree(body io.Reader) ([]file, error) {
	var entries struct {
		Tree      []file
		Truncated bool
	}
	var files []file
	decoder := json.NewDecoder(body)
	if err := decoder.Decode(&entries); err != nil {
		return nil, err
	}
	if decoder.Decode(new(any)) != io.EOF || entries.Truncated || entries.Tree == nil {
		return nil, errors.New("GitHub returned an incomplete repository tree")
	}
	for _, f := range entries.Tree {
		if f.Name == "" || f.Type == "" || (f.Type == "blob" && f.Mode == "") {
			return nil, errors.New("invalid GitHub tree entry")
		}
		if f.Type == "blob" && (f.Mode == "100644" || f.Mode == "100755") && strings.HasSuffix(strings.ToLower(f.Name), ".md") {
			files = append(files, f)
		}
	}
	return files, nil
}

// Repository text must not send control sequences to the terminal.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.ReplaceAll(s, "\t", "    "))
}

func (g github) blob(ctx context.Context, repo string, f file) (string, error) {
	const limit = 1 << 20
	if f.Size > limit {
		return "", errors.New("instruction exceeds 1 MiB")
	}
	// Read the listed revision even if the default branch has moved.
	body, err := g.get(ctx, repo+"/git/blobs/"+f.SHA, "application/vnd.github.raw+json")
	if err != nil {
		return "", err
	}
	defer body.Close()
	b, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil {
		return "", err
	}
	if len(b) > limit {
		return "", errors.New("instruction exceeds 1 MiB")
	}
	return string(b), nil
}
