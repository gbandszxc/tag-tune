package audio

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/sys/unix"
)

var writeLock sync.Mutex

func BackupPath(path string) string {
	return filepath.Join(filepath.Dir(path), ".tagtune-backups", filepath.Base(path))
}

func backupFile(path string) (bool, error) {
	dir := filepath.Dir(path)
	info, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.IsDir() {
		return false, errors.New("备份目录无效")
	}
	info, err = os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, errors.New("备份文件无效")
	}
	return true, nil
}

func clone(source, destination string, mode os.FileMode) error {
	err := unix.Clonefile(source, destination, 0)
	if !errors.Is(err, unix.ENOTSUP) && !errors.Is(err, unix.EXDEV) {
		return err
	}
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode.Perm())
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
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
	stage := filepath.Join(dir, filepath.Base(t.Path))
	if t.mp4 != nil {
		stage = filepath.Join(dir, "track.m4a")
	}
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
	if err = unix.RenamexNp(t.Path, stage, unix.RENAME_SWAP); err != nil {
		return Track{}, fmt.Errorf("无法原子替换文件：%w", err)
	}
	removeStage = false
	if _, err = t.moved(stage); err == nil {
		if exists {
			err = os.Rename(stage, backup)
		} else {
			err = unix.RenamexNp(stage, backup, unix.RENAME_EXCL)
		}
	}
	if err != nil {
		if rollback := unix.RenamexNp(t.Path, stage, unix.RENAME_SWAP); rollback != nil {
			return Track{}, fmt.Errorf("备份移动失败，原件已保留于 %s：%w", stage, errors.Join(err, rollback))
		}
		removeStage = true
		return Track{}, err
	}
	return edited.moved(t.Path)
}

func (t Track) moved(path string) (Track, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return Track{}, err
	}
	if t.info == nil || !os.SameFile(t.info, info) || info.Size() != t.Size || !info.ModTime().Equal(t.ModTime) {
		return Track{}, ErrChanged
	}
	t.info = info
	t.Path = path
	return t, nil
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
	if err = unix.RenamexNp(backup, original.Path, unix.RENAME_SWAP); err != nil {
		return Track{}, err
	}
	return previous.moved(original.Path)
}

func Rename(original Track, filename string) (Track, error) {
	writeLock.Lock()
	defer writeLock.Unlock()
	if filename == "" || filepath.Base(filename) != filename || strings.HasPrefix(filename, ".") || strings.ContainsAny(filename, "/\\:\x00\n\r") ||
		!strings.EqualFold(filepath.Ext(filename), filepath.Ext(original.Path)) {
		return Track{}, errors.New("请输入有效的文件名并保留原扩展名")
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
	collision, err := backupFile(newBackup)
	if err != nil {
		return Track{}, err
	}
	if collision {
		return Track{}, errors.New("新文件名已有同名备份")
	}
	if err = unix.RenamexNp(original.Path, next, unix.RENAME_EXCL); err != nil {
		return Track{}, err
	}
	if exists {
		if err = unix.RenamexNp(oldBackup, newBackup, unix.RENAME_EXCL); err != nil {
			return Track{}, errors.Join(err, unix.RenamexNp(next, original.Path, unix.RENAME_EXCL))
		}
	}
	return original.moved(next)
}
