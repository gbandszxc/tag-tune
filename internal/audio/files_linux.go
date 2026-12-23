package audio

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/unix"
)

type fileStamp struct{ ctime syscall.Timespec }

func newStamp(_ string, info os.FileInfo) fileStamp {
	return fileStamp{info.Sys().(*syscall.Stat_t).Ctim}
}

func clone(source, destination string, mode os.FileMode) error {
	if err := cloneFile(source, destination, mode); err == nil {
		return nil
	}
	os.Remove(destination)
	return copyFile(source, destination, mode)
}

func cloneFile(source, destination string, mode os.FileMode) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode.Perm())
	if err != nil {
		return err
	}
	cloneErr := unix.IoctlFileClone(int(out.Fd()), int(in.Fd()))
	closeErr := out.Close()
	if cloneErr != nil {
		return cloneErr
	}
	return closeErr
}

func exchange(old, new string) error {
	return unix.Renameat2(unix.AT_FDCWD, old, unix.AT_FDCWD, new, unix.RENAME_EXCHANGE)
}

func renameNoReplace(old, new string) error {
	return unix.Renameat2(unix.AT_FDCWD, old, unix.AT_FDCWD, new, unix.RENAME_NOREPLACE)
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
	if err = exchange(t.Path, stage); err != nil {
		return Track{}, fmt.Errorf("无法原子替换文件：%w", err)
	}
	removeStage = false
	if _, err = t.moved(stage); err == nil {
		if exists {
			err = os.Rename(stage, backup)
		} else {
			err = renameNoReplace(stage, backup)
		}
	}
	if err != nil {
		if rollback := exchange(t.Path, stage); rollback != nil {
			return Track{}, fmt.Errorf("备份移动失败，原件已保留于 %s：%w", stage, errors.Join(err, rollback))
		}
		removeStage = true
		return Track{}, err
	}
	return edited.moved(t.Path)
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
	if err = exchange(backup, original.Path); err != nil {
		return Track{}, err
	}
	return previous.moved(original.Path)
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
	if err = renameNoReplace(original.Path, next); err != nil {
		return Track{}, err
	}
	if exists {
		if err = renameNoReplace(oldBackup, newBackup); err != nil {
			return Track{}, errors.Join(err, renameNoReplace(next, original.Path))
		}
	}
	return original.moved(next)
}
