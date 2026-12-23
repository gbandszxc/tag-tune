package audio

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestContainerExtensions(t *testing.T) {
	for _, tc := range []struct {
		format, codec, recommended, wrong string
		aliases                           []string
	}{
		{"mp4", "flac", ".m4a", ".flac", []string{".M4A", ".mp4", ".m4b", ".m4r"}},
		{"mp4", "aac", ".m4a", ".aac", nil},
		{"mp4", "alac", ".m4a", ".alac", nil},
		{"flac", "flac", ".flac", ".m4a", []string{".FlAc"}},
		{"ogg", "vorbis", ".ogg", ".opus", []string{".oga"}},
		{"ogg", "opus", ".opus", ".mp3", []string{".ogg", ".oga"}},
		{"ogg", "flac", ".oga", ".flac", []string{".ogg"}},
		{"wav", "pcm", ".wav", ".pcm", []string{".WAVE"}},
		{"aiff", "pcm", ".aiff", ".wav", []string{".aif", ".aifc"}},
		{"asf", "wma2", ".wma", ".wav", []string{".asf"}},
		{"dsf", "dsd", ".dsf", ".dsd", nil},
		{"wavpack", "wavpack", ".wv", ".wav", nil},
		{"ape", "ape", ".ape", ".mp3", nil},
		{"mpeg", "mp2", ".mp2", ".mp3", nil},
		{"mpeg", "mp3", ".mp3", ".mp2", nil},
		{"aac", "aac", ".aac", ".m4a", []string{".adts"}},
	} {
		track := Track{Format: tc.format, Codec: tc.codec}
		if got := track.SuggestedExtension(); got != tc.recommended {
			t.Errorf("%s/%s 建议 %q，期望 %q", tc.format, tc.codec, got, tc.recommended)
		}
		for _, ext := range append(tc.aliases, tc.recommended) {
			track.Path = "歌曲" + ext
			if track.ExtensionMismatch() {
				t.Errorf("%s/%s 误报 %q", tc.format, tc.codec, track.Path)
			}
		}
		for _, ext := range []string{"", ".bin", tc.wrong} {
			track.Path = "歌曲" + ext
			if !track.ExtensionMismatch() {
				t.Errorf("%s/%s 漏报 %q", tc.format, tc.codec, track.Path)
			}
		}
	}
	unknown := Track{Path: "未知.mp3", Format: "unknown"}
	if unknown.ExtensionMismatch() || unknown.SuggestedExtension() != "" {
		t.Fatal("不应猜测未知格式的扩展名")
	}
}

func TestCorrectExtensionMovesOnlyFilename(t *testing.T) {
	for _, withBackup := range []bool{false, true} {
		path := filepath.Join(t.TempDir(), "演出.上.flac")
		raw := flacMovie(48000, 0x20022)
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
		original := readTrack(t, path)
		if !original.ExtensionMismatch() || original.SuggestedExtension() != ".m4a" {
			t.Fatal(original)
		}
		if withBackup {
			var err error
			original, err = Save(original, map[string][]string{"TITLE": {"演出"}}, nil)
			if err != nil {
				t.Fatal(err)
			}
		}
		before := readFile(t, path)
		for _, bad := range []string{"../演出.m4a", ".演出.m4a", "演出.mp3", "演出", "E:\\演出.m4a", "a/b.m4a"} {
			if _, err := Rename(original, bad); err == nil {
				t.Errorf("允许改成 %q", bad)
			}
		}
		renamed, err := Rename(original, "演出.上.m4a")
		if err != nil {
			t.Fatal(err)
		}
		if renamed.ExtensionMismatch() || !os.SameFile(original.info, renamed.info) || !bytes.Equal(before, readFile(t, renamed.Path)) {
			t.Fatal("修正扩展名时更改了音频文件")
		}
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		if _, err := os.Stat(BackupPath(path)); !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		if !withBackup {
			if _, err := os.Stat(filepath.Dir(BackupPath(path))); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("纯改名不应创建备份")
			}
			continue
		}
		if !bytes.Equal(readFile(t, BackupPath(renamed.Path)), raw) {
			t.Fatal("原备份未随文件移动")
		}
		restored, err := Restore(renamed)
		if err != nil || restored.Path != renamed.Path || !bytes.Equal(readFile(t, restored.Path), raw) {
			t.Fatalf("修正后备份恢复异常 %v", err)
		}
	}
}
