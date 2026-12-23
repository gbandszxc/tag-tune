//go:build darwin || linux

package editor

import (
	"os"
	"syscall"
)

type fileID struct {
	device uint64
	inode  uint64
}

func fileIdentity(_ string, info os.FileInfo) any {
	stat := info.Sys().(*syscall.Stat_t)
	return fileID{device: uint64(stat.Dev), inode: stat.Ino}
}
