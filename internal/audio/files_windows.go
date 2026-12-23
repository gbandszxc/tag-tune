package audio

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

type fileStamp struct {
	change int64
	write  int64
	size   int64
}

func newStamp(path string, info os.FileInfo) fileStamp {
	stamp := fileStamp{write: info.ModTime().UnixNano(), size: info.Size()}
	ptr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return stamp
	}
	handle, err := windows.CreateFile(ptr, windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return stamp
	}
	defer windows.CloseHandle(handle)
	var basic struct {
		creation, access, write, change int64
		attributes                      uint32
	}
	if windows.GetFileInformationByHandleEx(handle, uint32(windows.FileBasicInfo), (*byte)(unsafe.Pointer(&basic)), uint32(unsafe.Sizeof(basic))) == nil {
		stamp.change = basic.change
	}
	return stamp
}

func clone(source, destination string, mode os.FileMode) error {
	return copyFile(source, destination, mode)
}

var procReplaceFileW = windows.NewLazySystemDLL("kernel32.dll").NewProc("ReplaceFileW")

func replaceFile(replaced, replacement, backup string) error {
	replacedPtr, err := windows.UTF16PtrFromString(replaced)
	if err != nil {
		return err
	}
	replacementPtr, err := windows.UTF16PtrFromString(replacement)
	if err != nil {
		return err
	}
	var backupPtr *uint16
	if backup != "" {
		backupPtr, err = windows.UTF16PtrFromString(backup)
		if err != nil {
			return err
		}
	}
	r1, _, callErr := procReplaceFileW.Call(
		uintptr(unsafe.Pointer(replacedPtr)),
		uintptr(unsafe.Pointer(replacementPtr)),
		uintptr(unsafe.Pointer(backupPtr)),
		uintptr(1), 0, 0,
	)
	if r1 == 0 {
		if callErr != nil {
			return callErr
		}
		return errors.New("ReplaceFileW 失败")
	}
	return nil
}

func moveFile(from, to string, flags uint32) error {
	fromPtr, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	toPtr, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(fromPtr, toPtr, flags)
}

func (t Track) replace(edit func(string) (Track, error)) (Track, error) {
	backup := BackupPath(t.Path)
	if err := os.Mkdir(filepath.Dir(backup), 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return Track{}, err
	}
	exists, err := backupFile(backup)
	if err != nil {
		return Track{}, err
	}
	var previous Track
	if exists {
		previous, err = Read(backup)
		if err != nil {
			return Track{}, fmt.Errorf("同名备份无法验证，已取消保存：%w", err)
		}
	}
	dir, err := os.MkdirTemp(filepath.Dir(backup), "stage-")
	if err != nil {
		return Track{}, err
	}
	defer os.Remove(dir)
	stage := filepath.Join(dir, "track"+t.SuggestedExtension())
	removeStage := true
	defer func() {
		if removeStage {
			os.Remove(stage)
		}
	}()
	if err := clone(t.Path, stage, t.info.Mode()); err != nil {
		return Track{}, err
	}
	edited, err := edit(stage)
	if err != nil {
		return Track{}, err
	}
	checks := []Track{edited}
	if exists {
		checks = append(checks, previous)
	}
	if err = verifyAudio(t, checks...); err != nil {
		return Track{}, err
	}
	file, err := os.OpenFile(stage, os.O_RDWR, 0)
	if err != nil {
		return Track{}, err
	}
	if err := errors.Join(file.Sync(), file.Close()); err != nil {
		return Track{}, err
	}
	if err = t.check(); err != nil {
		return Track{}, err
	}
	for _, candidate := range checks {
		if err = candidate.check(); err != nil {
			return Track{}, err
		}
	}
	if err = replaceFile(t.Path, stage, backup); err != nil {
		return Track{}, fmt.Errorf("无法原子替换文件：%w", err)
	}
	removeStage = false
	return Read(t.Path)
}

func Restore(original Track) (Track, error) {
	writeLock.Lock()
	defer writeLock.Unlock()
	backup := BackupPath(original.Path)
	exists, err := backupFile(backup)
	if err != nil {
		return Track{}, err
	}
	if !exists {
		return Track{}, errors.New("没有可恢复的备份")
	}
	previous, err := Read(backup)
	if err != nil {
		return Track{}, err
	}
	if err = verifyAudio(original, previous); err != nil {
		return Track{}, err
	}
	if err = original.check(); err != nil {
		return Track{}, err
	}
	if err = previous.check(); err != nil {
		return Track{}, err
	}
	temp, err := os.CreateTemp(filepath.Dir(backup), ".restore-*")
	if err != nil {
		return Track{}, err
	}
	tempName := temp.Name()
	if err := temp.Close(); err != nil {
		os.Remove(tempName)
		return Track{}, err
	}
	if err := os.Remove(tempName); err != nil {
		return Track{}, err
	}
	defer os.Remove(tempName)
	if err = replaceFile(original.Path, backup, tempName); err != nil {
		return Track{}, err
	}
	if err = moveFile(tempName, backup, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH); err != nil {
		if rollback := replaceFile(original.Path, tempName, backup); rollback != nil {
			return Track{}, errors.Join(err, rollback)
		}
		return Track{}, err
	}
	return Read(original.Path)
}

func Rename(original Track, filename string) (Track, error) {
	writeLock.Lock()
	defer writeLock.Unlock()
	if err := original.ValidateRename(filename); err != nil {
		return Track{}, err
	}
	if err := original.check(); err != nil {
		return Track{}, err
	}
	next := filepath.Join(filepath.Dir(original.Path), filename)
	if next == original.Path {
		return original, nil
	}
	oldBackup, newBackup := BackupPath(original.Path), BackupPath(next)
	exists, err := backupFile(oldBackup)
	if err != nil {
		return Track{}, err
	}
	if err = moveFile(original.Path, next, 0); err != nil {
		return Track{}, err
	}
	if exists {
		if err = moveFile(oldBackup, newBackup, 0); err != nil {
			return Track{}, errors.Join(err, moveFile(next, original.Path, 0))
		}
	}
	return original.moved(next)
}
