// dux — high-performance disk usage analyzer.
package main

import (
	"fmt"
	"os"

	appcmd "github.com/bizshuk/dux/cmd"
	cmddelete "github.com/bizshuk/dux/cmd/delete"
	appconfig "github.com/bizshuk/dux/config"
	"github.com/spf13/cobra"
)

// RootCmd is the executable's cobra composition root. Reusable commands live
// in cmd/, while the host application decides which commands to expose.
var (
	rootGroupByExt bool
	rootListFiles  bool
	rootFileType   string
	rootSortBy     string
	rootTop        int
)

var RootCmd = &cobra.Command{
	Use:   "dux [path...]",
	Short: "High-performance disk usage analyzer with TUI + observability",
	Long: `dux — single-shot disk analysis with concurrent scanning and CSV export.

When given a path without a subcommand, summarizes disk usage like 'du -sh'.
Pass -g/--group-by-ext to group regular files by extension and rank by size.
Pass -l/--list to list regular files (with -f/--file-type and -s/--sort).

Use 'scan' for a full scan, 'analyze' to rank what can be deleted,
'show' to view a past scan, 'diff' to compare
two dates, 'monitor' (alias 'm') to launch the interactive tree browser, and 'config' to
inspect or update application configuration.`,
	Args: cobra.ArbitraryArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if rootGroupByExt {
			return appcmd.RunGroupByExt(cmd.Context(), args)
		}
		if rootListFiles || rootFileType != "" {
			return appcmd.RunListFiles(cmd.Context(), args, appcmd.ListOptions{
				FileType: rootFileType,
				SortBy:   rootSortBy,
				Top:      rootTop,
			})
		}
		return appcmd.RunSummarize(cmd.Context(), args)
	},
}

func init() {
	RootCmd.Flags().BoolVarP(&rootGroupByExt, "group-by-ext", "g", false,
		"group regular files by extension and sort by total size")
	RootCmd.Flags().BoolVarP(&rootListFiles, "list", "l", false,
		"list regular files")
	RootCmd.Flags().StringVarP(&rootFileType, "file-type", "f", "",
		"filter listed files by extension (e.g. jpg)")
	RootCmd.Flags().StringVarP(&rootSortBy, "sort", "s", "alphanum",
		"sort listed files by field (alphanum, size, name)")
	RootCmd.Flags().IntVar(&rootTop, "top", 20,
		"limit listed files to top N (0 = unlimited)")
	RootCmd.AddCommand(
		appcmd.AnalyzeCmd,
		cmddelete.Cmd,
		appcmd.DiffCmd,
		appcmd.DuCmd,
		appcmd.ScanCmd,
		appcmd.ShowCmd,
		appcmd.MonitorCmd,
	)
}

func main() {
	if err := appconfig.Default(); err != nil {
		// Continue so cobra can still print help and expose the config command.
		fmt.Fprintf(os.Stderr, "config: %v\n", err)
	}
	if err := RootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
