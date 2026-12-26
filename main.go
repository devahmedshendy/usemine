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
		Use: "uninstall", Short: "Select and remove tracked instructions from the current project", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runUninstall(cmd.Context(), ".")
		},
	})
	root.AddCommand(&cobra.Command{
		Use: "list", Short: "List tracked instructions in the current project", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return listInstructions(".", cmd.OutOrStdout())
		},
	})
	root.AddCommand(&cobra.Command{
		Use: "search OWNER/REPOSITORY", Short: "Search, preview and install Markdown files in a public GitHub repository",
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
				return fmt.Errorf("no Markdown files in %s", repo)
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
			m := newBrowser(ctx, gh, repo, files)
			if _, err = tea.NewProgram(m).Run(); err != nil || !m.confirmed {
				return err
			}
			chosen := m.chosen()
			fmt.Printf("Installing %d in .usemine/%s/…\n", len(chosen), repo)
			added, err := install(".", repo, chosen, func(f file) (string, error) {
				if text, ok := m.cache[f.SHA]; ok {
					return text, nil
				}
				return gh.blob(ctx, repo, f)
			})
			if err != nil {
				return err
			}
			fmt.Printf("Installed %d · Already installed %d\n", len(added), len(chosen)-len(added))
			for _, name := range added {
				fmt.Println("  ✓", name)
			}
			return nil
		},
	})
	if err := root.Execute(); err != nil {
		os.Exit(1)
	}
}
