package cmd

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"

	"github.com/bizshuk/dux/du"
)

// extStat aggregates total size and file count for a file extension.
type extStat struct {
	Ext   string
	Size  int64
	Count int64
}

// RunSummarize runs a du -sh equivalent on the given paths.
func RunSummarize(ctx context.Context, paths []string) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	if len(paths) == 0 {
		paths = []string{"."}
	}

	opts := du.Options{
		Paths:    paths,
		MaxDepth: 0,
		Symlinks: du.SymlinkPhysical,
	}
	result, err := du.Usage(ctx, opts)
	if err != nil {
		return fmt.Errorf("du: %w", err)
	}
	for _, e := range result.Entries {
		fmt.Printf("%s\t%s\n", humanSize(e.Info.Size), e.Path)
	}
	return nil
}

// RunGroupByExt walks the given paths (defaulting to ".") and prints total size
// and file count grouped by lowercase file extension, sorted descending by size.
func RunGroupByExt(ctx context.Context, paths []string) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	if len(paths) == 0 {
		paths = []string{"."}
	}

	stats := make(map[string]*extStat)
	for _, root := range paths {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				fmt.Fprintf(os.Stderr, "dux: %s: %v\n", path, err)
				return nil
			}
			if d.IsDir() || !d.Type().IsRegular() {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				fmt.Fprintf(os.Stderr, "dux: %s: %v\n", path, err)
				return nil
			}
			ext := fileExt(d.Name())
			s := stats[ext]
			if s == nil {
				s = &extStat{Ext: ext}
				stats[ext] = s
			}
			s.Size += info.Size()
			s.Count++
			return nil
		})
		if err != nil {
			return err
		}
	}

	list := make([]extStat, 0, len(stats))
	for _, s := range stats {
		list = append(list, *s)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Size != list[j].Size {
			return list[i].Size > list[j].Size
		}
		return list[i].Ext < list[j].Ext
	})

	for _, s := range list {
		fmt.Printf("%12.2f MB  %6d files  %s\n", float64(s.Size)/1048576.0, s.Count, s.Ext)
	}
	return nil
}

// fileExt returns the lowercase extension (including leading dot) or "(no ext)".
func fileExt(name string) string {
	dot := strings.LastIndexByte(name, '.')
	if dot < 0 || dot == len(name)-1 {
		return "(no ext)"
	}
	return strings.ToLower(name[dot:])
}
