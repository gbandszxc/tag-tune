package audio

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"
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

func copyFile(source, destination string, mode os.FileMode) error {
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
	t.stamp = newStamp(path, info)
	return t, nil
}

func (t Track) ValidateRename(filename string) error {
	if filename == "" || filepath.Base(filename) != filename || strings.HasPrefix(filename, ".") ||
		strings.ContainsAny(filename, "/\\:") || strings.IndexFunc(filename, unicode.IsControl) >= 0 {
		return fmt.Errorf("文件名 %q 无效", filename)
	}
	if len(filename) > 255 {
		return fmt.Errorf("文件名 %q 过长", filename)
	}
	ext := filepath.Ext(filename)
	if !strings.EqualFold(ext, filepath.Ext(t.Path)) && !(t.ExtensionMismatch() && strings.EqualFold(ext, t.SuggestedExtension())) {
		return fmt.Errorf("不能将 %s 改为与音频格式不符的扩展名", filepath.Base(t.Path))
	}
	if filename == filepath.Base(t.Path) {
		return nil
	}
	next := filepath.Join(filepath.Dir(t.Path), filename)
	if _, err := os.Lstat(next); err == nil {
		return fmt.Errorf("同名文件已存在：%s", next)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	collision, err := backupFile(BackupPath(next))
	if err != nil {
		return err
	}
	if collision {
		return fmt.Errorf("同名备份已存在：%s", BackupPath(next))
	}
	return nil
}
