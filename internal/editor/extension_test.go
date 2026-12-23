package editor

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"tagtune/internal/audio"
	"tagtune/internal/testaudio"
)

func TestExtensionDraft(t *testing.T) {
	dir := t.TempDir()
	raw := testaudio.WAV(8000)
	var rows []*Draft
	for _, name := range []string{"夜航.上.mp3", "无后缀", "原名.WAVE"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
		track, err := audio.Read(path)
		if err != nil {
			t.Fatal(err)
		}
		rows = append(rows, New(track))
	}
	rows[0].Set("TITLE", "曲名")
	if err := Rename(rows[:1], "{TITLE} - {FILENAME}"); err != nil {
		t.Fatal(err)
	}
	if !rows[0].NeedsExtensionFix() {
		t.Fatal("缺少扩展名提示")
	}
	if err := FixExtensions(rows); err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"曲名 - 夜航.上.wav", "无后缀.wav", "原名.WAVE"} {
		d := rows[i]
		if d.Name() != want || d.NeedsExtensionFix() {
			t.Fatal(d.Diff())
		}
		if b, err := os.ReadFile(d.Original.Path); err != nil || !bytes.Equal(b, raw) {
			t.Fatal("生成草稿时修改了原件", err)
		}
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 3 {
		t.Fatal(entries, err)
	}
	if err := FixExtensions(rows); err != nil {
		t.Fatal(err)
	}
	if err := Replace(rows[:1], "FILENAME", "夜航", "启程"); err != nil {
		t.Fatal(err)
	}
	if rows[0].Name() != "曲名 - 启程.上.wav" || rows[0].NeedsExtensionFix() {
		t.Fatal(rows[0].Diff())
	}
	if !rows[0].Undo() || !rows[0].Undo() || rows[0].Name() != "曲名 - 夜航.上.mp3" || rows[0].Value("TITLE") != "曲名" || !rows[0].NeedsExtensionFix() {
		t.Fatal(rows[0].Diff())
	}
	if !rows[1].Undo() || rows[1].Dirty() || rows[2].Dirty() || rows[2].Undo() {
		t.Fatal("未修改的曲目不应产生草稿")
	}
}

func TestExtensionCollision(t *testing.T) {
	for _, kind := range []string{"同名文件", "同名备份", "目标重名", "已有草稿"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			row := func(name string) *Draft {
				return New(audio.Track{Path: filepath.Join(dir, name), Format: "mp4", Codec: "flac"})
			}
			a, b := row("一.flac"), row("二.bin")
			a.Set("TITLE", "已有草稿")
			path := filepath.Join(dir, "二.m4a")
			switch kind {
			case "目标重名":
				a = row("二.flac")
			case "已有草稿":
				a.Apply(nil, nil, "二.m4a")
			default:
				if kind == "同名备份" {
					path = audio.BackupPath(path)
					if err := os.Mkdir(filepath.Dir(path), 0700); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.WriteFile(path, []byte("keep"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			before := a.Diff()
			if err := FixExtensions([]*Draft{a, b}); err == nil {
				t.Fatal("未报告冲突")
			}
			if !slices.Equal(a.Diff(), before) || b.Dirty() || b.Undo() {
				t.Fatal("冲突后草稿发生了变化")
			}
		})
	}
}
