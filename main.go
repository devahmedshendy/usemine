package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"
)

// GoReleaser injects the release or snapshot version at link time.
var version = "dev"

func publicGitHub() github {
	return github{&http.Client{Timeout: 15 * time.Second}, "https://api.github.com"}
}

func main() {
	root := &cobra.Command{Use: "usemine", Version: version, Short: "Browse agent instructions", SilenceUsage: true, SilenceErrors: true}
	root.SetVersionTemplate("{{.Name}} {{.Version}}\n")
	root.AddCommand(&cobra.Command{
		Use: "outdated", Short: "Check for changes and optionally inspect individual instructions", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runOutdated(cmd.Context(), ".", publicGitHub(), cmd.OutOrStdout())
		},
	})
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
			gh := publicGitHub()
			p := terminalProgress()
			owner, _, _ := strings.Cut(args[0], "/")
			p.show("Loading instructions…", 0, 0, "@"+owner)
			repo, files, err := gh.list(ctx, args[0])
			p.finish()
			if ctx.Err() != nil {
				return ctx.Err()
			}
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
			p = terminalProgress()
			added, err := installWithProgress(ctx, ".", repo, chosen, m.installContent, p)
			p.finish()
			if err != nil {
				return err
			}
			return reportInstall(cmd.OutOrStdout(), repo, chosen, added)
		},
	})
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := root.ExecuteContext(ctx); err != nil {
		if errors.Is(err, context.Canceled) {
			fmt.Fprintln(os.Stderr, "Canceled.")
			os.Exit(130)
		}
		if !errors.Is(err, errIncomplete) {
			fmt.Fprintln(os.Stderr, "Error:", err)
		}
		os.Exit(1)
	}
}
