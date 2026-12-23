package editor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"

	"tagtune/internal/audio"
)

type fileID struct {
	device int32
	inode  uint64
}

type scanResult struct {
	track audio.Track
	err   error
}

type scanFile struct {
	path     string
	explicit bool
}

func Scan(ctx context.Context, paths []string, emit func(audio.Track, error)) error {
	const workers = 4
	files := make(chan scanFile, 2*workers)
	results := make(chan scanResult, workers)

	var group sync.WaitGroup
	group.Go(func() {
		defer close(files)
		discover(ctx, paths, files, func(err error) {
			results <- scanResult{err: err}
		})
	})
	for range workers {
		group.Go(func() {
			for file := range files {
				if ctx.Err() != nil {
					return
				}
				track, err := audio.Read(file.path)
				if !file.explicit && errors.Is(err, audio.ErrUnsupported) && !audio.AudioExtension(file.path) {
					continue
				}
				if err != nil {
					err = fmt.Errorf("%s：%w", filepath.Base(file.path), err)
				}
				results <- scanResult{track, err}
			}
		})
	}
	go func() {
		group.Wait()
		close(results)
	}()
	for item := range results {
		if ctx.Err() == nil {
			emit(item.track, item.err)
		}
	}
	return ctx.Err()
}

func discover(ctx context.Context, paths []string, files chan<- scanFile, report func(error)) {
	seen := make(map[fileID]struct{})
	var dirs []string
	visit := func(path string, info os.FileInfo, err error, explicit bool) {
		if err != nil {
			report(err)
			return
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			return
		}
		stat := info.Sys().(*syscall.Stat_t)
		id := fileID{stat.Dev, stat.Ino}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		if info.IsDir() {
			dirs = append(dirs, path)
			return
		}
		select {
		case files <- scanFile{path, explicit}:
		case <-ctx.Done():
		}
	}

	for _, path := range paths {
		if ctx.Err() != nil {
			return
		}
		if path == "" {
			continue
		}
		root, err := filepath.Abs(path)
		if err != nil {
			report(err)
			continue
		}
		if strings.HasPrefix(filepath.Base(root), ".") || strings.Contains(root, "/.tagtune-backups/") {
			continue
		}
		info, err := os.Lstat(root)
		visit(root, info, err, true)
		for len(dirs) > 0 && ctx.Err() == nil {
			dir := dirs[len(dirs)-1]
			dirs = dirs[:len(dirs)-1]
			if err := readDir(ctx, dir, visit); err != nil {
				report(err)
			}
		}
	}
}

func readDir(ctx context.Context, path string, visit func(string, os.FileInfo, error, bool)) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	for {
		entries, err := dir.ReadDir(128)
		for _, entry := range entries {
			if ctx.Err() != nil {
				return nil
			}
			if strings.HasPrefix(entry.Name(), ".") || entry.Type()&os.ModeSymlink != 0 {
				continue
			}
			info, infoErr := entry.Info()
			visit(filepath.Join(path, entry.Name()), info, infoErr, false)
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}
