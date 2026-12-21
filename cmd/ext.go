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

// ListOptions configures RunListFiles.
type ListOptions struct {
	FileType string
	SortBy   string
	Top      int
}

type fileEntry struct {
	Path string
	Size int64
}

// RunListFiles walks the given paths (defaulting to ".") and prints regular files,
// optionally filtered by file extension and sorted by size.
func RunListFiles(ctx context.Context, paths []string, opts ListOptions) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	if len(paths) == 0 {
		paths = []string{"."}
	}

	targetExt := normalizeExt(opts.FileType)
	var files []fileEntry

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
			if targetExt != "" && fileExt(d.Name()) != targetExt {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				fmt.Fprintf(os.Stderr, "dux: %s: %v\n", path, err)
				return nil
			}
			files = append(files, fileEntry{Path: path, Size: info.Size()})
			return nil
		})
		if err != nil {
			return err
		}
	}

	switch strings.ToLower(strings.TrimSpace(opts.SortBy)) {
	case "size":
		sort.Slice(files, func(i, j int) bool {
			if files[i].Size != files[j].Size {
				return files[i].Size > files[j].Size
			}
			return files[i].Path < files[j].Path
		})
	case "alphanum", "name", "":
		sort.Slice(files, func(i, j int) bool {
			return files[i].Path < files[j].Path
		})
	}

	if opts.Top > 0 && len(files) > opts.Top {
		files = files[:opts.Top]
	}

	for _, f := range files {
		fmt.Printf("%s\t%s\n", humanSize(uint64(f.Size)), f.Path)
	}
	return nil
}

func normalizeExt(ext string) string {
	ext = strings.ToLower(strings.TrimSpace(ext))
	if ext == "" {
		return ""
	}
	if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	return ext
}

// fileExt returns the lowercase extension (including leading dot) or "(no ext)".
func fileExt(name string) string {
	dot := strings.LastIndexByte(name, '.')
	if dot < 0 || dot == len(name)-1 {
		return "(no ext)"
	}
	return strings.ToLower(name[dot:])
}
