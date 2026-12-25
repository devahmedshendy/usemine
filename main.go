package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"
)

func main() {
	root := &cobra.Command{Use: "usemine", Short: "Browse agent instructions", SilenceUsage: true}
	root.AddCommand(&cobra.Command{
		Use: "search OWNER/REPOSITORY", Short: "Search and preview Markdown files in a public GitHub repository",
		Example: "  usemine search devahmedshendy/instructions", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, cancel := context.WithCancel(cmd.Context())
			defer cancel()
			gh := github{&http.Client{Timeout: 15 * time.Second}, "https://api.github.com"}
			repo, files, err := gh.list(ctx, args[0])
			if err != nil {
				return err
			}
			if len(files) == 0 {
				return fmt.Errorf("no Markdown files in the root of %s", repo)
			}
			if !term.IsTerminal(os.Stdout.Fd()) {
				for _, f := range files {
					fmt.Println(clean(f.Name))
				}
				return nil
			}
			if !term.IsTerminal(os.Stdin.Fd()) {
				return errors.New("interactive search requires a terminal on stdin")
			}
			_, err = tea.NewProgram(newBrowser(ctx, gh, repo, files)).Run()
			return err
		},
	})
	if err := root.Execute(); err != nil {
		os.Exit(1)
	}
}
