package audio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"go.senan.xyz/taglib"
)

func wave(t testing.TB) string {
	t.Helper()
	const samples = 1600
	data := make([]byte, 44+samples)
	copy(data, "RIFF")
	binary.LittleEndian.PutUint32(data[4:], 36+samples)
	copy(data[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(data[16:], 16)
	binary.LittleEndian.PutUint16(data[20:], 1)
	binary.LittleEndian.PutUint16(data[22:], 1)
	binary.LittleEndian.PutUint32(data[24:], 8000)
	binary.LittleEndian.PutUint32(data[28:], 16000)
	binary.LittleEndian.PutUint16(data[32:], 2)
	binary.LittleEndian.PutUint16(data[34:], 16)
	copy(data[36:], "data")
	binary.LittleEndian.PutUint32(data[40:], samples)
	path := filepath.Join(t.TempDir(), "音楽.WAV")
	if err := os.WriteFile(path, data, 0640); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPreserveSecondaryArtworkAndTags(t *testing.T) {
	path := wave(t)
	tags := map[string][]string{"ARTIST": {"甲", "乙"}, "TAGTUNE_TEST": {"custom1", "custom2"}, "LYRICS": {"歌詞\n1\n2"}}
	if err := taglib.WriteTags(path, tags, 0); err != nil {
		t.Fatal(err)
	}
	back := artwork(t, 11)
	if err := taglib.WriteImageOptions(path, back, 0, "Back Cover", "封底", ""); err != nil {
		t.Fatal(err)
	}
	track := readTrack(t, path)
	if track.HasCover {
		t.Fatal("back cover detected as front")
	}
	for _, cover := range [][]byte{artwork(t, 12), artwork(t, 13), nil} {
		var err error
		track, err = Save(track, map[string][]string{"TITLE": {"新标题"}}, &cover)
		if err != nil {
			t.Fatal(err)
		}
		if img, err := Cover(path); err != nil || !bytes.Equal(img, cover) {
			t.Fatalf("front cover: %v", err)
		}
		if img, err := taglib.ReadImageOptions(path, 0); err != nil || !bytes.Equal(img, back) {
			t.Fatalf("back cover: %v", err)
		}
		if track.images[0].Type != "Back Cover" || track.images[0].Description != "封底" {
			t.Fatal("back cover metadata lost")
		}
		for key, want := range tags {
			if !slices.Equal(track.Tags[key], want) {
				t.Fatalf("%s changed", key)
			}
		}
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0640 {
		t.Fatalf("permissions changed: %v", err)
	}
}

func TestNoWriteOnErrorOrEmptyPatch(t *testing.T) {
	path := wave(t)
	original := readTrack(t, path)
	if _, err := Save(original, nil, nil); err != nil {
		t.Fatal(err)
	}
	invalid := []byte("not an image")
	if _, err := Save(original, nil, &invalid); err == nil {
		t.Fatal("accepted bad image")
	}
	if _, err := Save(original, map[string][]string{"TITLE": {"bad\x00value"}}, nil); err == nil {
		t.Fatal("accepted bad tag")
	}
	if err := original.check(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(BackupPath(path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected backup: %v", err)
	}
}

func TestConcurrentEdits(t *testing.T) {
	path := wave(t)
	original := readTrack(t, path)
	result := make(chan error, 2)
	for _, title := range []string{"a", "b"} {
		go func() {
			_, err := Save(original, map[string][]string{"TITLE": {title}}, nil)
			result <- err
		}()
	}
	first, second := <-result, <-result
	if first != nil && second == nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, ErrChanged) {
		t.Fatalf("%v / %v", first, second)
	}
}

func TestExternalChanges(t *testing.T) {
	path := wave(t)
	before := readTrack(t, path)
	modified := readFile(t, path)
	modified[50]++
	if err := os.WriteFile(path, modified, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, before.ModTime, before.ModTime); err != nil {
		t.Fatal(err)
	}
	if _, err := Save(before, map[string][]string{"TITLE": {"after"}}, nil); !errors.Is(err, ErrChanged) {
		t.Fatalf("save: %v", err)
	}
	if _, err := Rename(before, "new.wav"); !errors.Is(err, ErrChanged) {
		t.Fatalf("rename: %v", err)
	}
	if !bytes.Equal(readFile(t, path), modified) {
		t.Fatal("overwrote another edit")
	}
}

func TestRestoreRejectsChangedAudio(t *testing.T) {
	path := wave(t)
	track, err := Save(readTrack(t, path), map[string][]string{"TITLE": {"test"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	backup := BackupPath(path)
	damaged := readFile(t, backup)
	damaged[44]++
	if err := os.WriteFile(backup, damaged, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Restore(track); !errors.Is(err, errAudioMismatch) {
		t.Fatalf("restore: %v", err)
	}
	if _, err := Save(track, map[string][]string{"TITLE": {"new"}}, nil); !errors.Is(err, errAudioMismatch) {
		t.Fatalf("save: %v", err)
	}
	if !bytes.Equal(damaged, readFile(t, backup)) {
		t.Fatal("overwrote unrelated backup")
	}
	if err := track.check(); err != nil {
		t.Fatal(err)
	}
}

func TestRenameAndRestore(t *testing.T) {
	path := wave(t)
	raw := readFile(t, path)
	track, err := Save(readTrack(t, path), map[string][]string{"TITLE": {"test"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	collision := filepath.Join(filepath.Dir(path), "taken.wav")
	if err := os.WriteFile(collision, []byte("keep"), 0644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"taken.wav", "../outside.wav", "other.mp3", "/tmp/out.wav"} {
		if _, err := Rename(track, name); err == nil {
			t.Errorf("allowed rename to %q", name)
		}
	}
	if string(readFile(t, collision)) != "keep" {
		t.Fatal("overwrote destination")
	}
	renamed, err := Rename(track, "歌曲.wav")
	if err != nil {
		t.Fatal(err)
	}
	for _, old := range []string{path, BackupPath(path)} {
		if _, err := os.Stat(old); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("old path %v: %v", old, err)
		}
	}
	if _, err := Restore(renamed); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, readFile(t, renamed.Path)) {
		t.Fatal("restore failed")
	}
}

func TestNoSymlinkWrites(t *testing.T) {
	path := wave(t)
	link := filepath.Join(filepath.Dir(path), "linked.wav")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(link); err == nil {
		t.Fatal("symlink accepted")
	}
	track := readTrack(t, path)
	if err := os.Symlink(t.TempDir(), filepath.Dir(BackupPath(path))); err != nil {
		t.Fatal(err)
	}
	if _, err := Save(track, map[string][]string{"TITLE": {"new"}}, nil); err == nil {
		t.Fatal("backup symlink accepted")
	}
	if err := track.check(); err != nil {
		t.Fatal(err)
	}
}

func TestTruncatedStageAbortsSave(t *testing.T) {
	path := wave(t)
	before := readTrack(t, path)
	_, err := before.replace(func(staged string) (Track, error) {
		if err := os.WriteFile(staged, []byte("truncated"), 0644); err != nil {
			t.Fatal(err)
		}
		return Read(staged)
	})
	if err == nil {
		t.Fatal("truncated stage published")
	}
	if err := before.check(); err != nil {
		t.Fatal(err)
	}
}
