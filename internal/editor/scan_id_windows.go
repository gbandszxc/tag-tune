//go:build windows

package editor

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

type fileID struct {
	volume uint32
	high   uint32
	low    uint32
}

func fileIdentity(path string, _ os.FileInfo) any {
	ptr, err := windows.UTF16PtrFromString(path)
	if err == nil {
		handle, openErr := windows.CreateFile(ptr, windows.FILE_READ_ATTRIBUTES,
			windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
			nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
		if openErr == nil {
			var data windows.ByHandleFileInformation
			err = windows.GetFileInformationByHandle(handle, &data)
			windows.CloseHandle(handle)
			if err == nil {
				return fileID{volume: data.VolumeSerialNumber, high: data.FileIndexHigh, low: data.FileIndexLow}
			}
		}
	}
	return "path:" + strings.ToLower(filepath.Clean(path))
}
