package desktop

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"tagtune/internal/audio"
	"tagtune/internal/testaudio"
)

func TestBatchExtensionConfirmation(t *testing.T) {
	a, tt := tester(t)
	dir := t.TempDir()
	data := testaudio.WAV(8000)
	var tracks []audio.Track
	var originals []os.FileInfo
	for _, name := range []string{"夜航.mp3", "星光", "正确.WAV"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		track, err := audio.Read(path)
		if err != nil {
			t.Fatal(err)
		}
		tracks = append(tracks, track)
		originals = append(originals, info)
	}
	a.add(tracks)
	tt.Frame()
	rows := a.files.Peek()
	if !tt.HasText("扩展名不符") || !tt.HasText("当前列表有 2 首扩展名异常") || a.dirty.PeekLen() != 0 {
		t.Fatal(tt.Texts())
	}
	click(t, tt, "扩展名异常")
	if a.filter.Peek() != filterExtensions || tt.HasText("正确") || !tt.HasText("封装与编码") || !tt.HasText("无扩展名 → .wav") {
		t.Fatal(tt.Texts())
	}
	a.query.Set(".mp3")
	tt.Frame()
	if !tt.HasText(".mp3 → .wav") {
		t.Fatal(tt.Texts())
	}
	click(t, tt, "批量修正扩展名")
	if rows[0].Filename != "夜航.wav" || rows[1].Dirty() || rows[2].Dirty() || a.selection.PeekLen() != 1 {
		t.Fatal("修改了搜索结果以外的曲目", tt.Texts())
	}
	click(t, tt, "撤销")
	a.query.Set("")
	tt.Frame()
	if a.dirty.PeekLen() != 0 {
		t.Fatal("修正未撤销")
	}
	click(t, tt, "批量修正扩展名")
	if a.dirty.PeekLen() != 2 || a.selection.PeekLen() != 2 || rows[2].Dirty() || tt.HasText("批量修正扩展名") {
		t.Fatal(tt.Texts())
	}
	click(t, tt, "保存")
	for _, text := range []string{"确认重命名", "不转码", "夜航.mp3", "夜航.wav", "无扩展名 → .wav", "星光.wav"} {
		if !tt.HasText(text) {
			t.Fatal(text, tt.Texts())
		}
	}
	click(t, tt, "取消")
	if a.dirty.PeekLen() != 2 {
		t.Fatal("取消不应丢失草稿")
	}
	for _, track := range tracks {
		if b, err := os.ReadFile(track.Path); err != nil || !bytes.Equal(data, b) {
			t.Fatal("未确认就修改了原文件", track.Path, err)
		}
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != len(tracks) {
		t.Fatal("写入了临时文件或备份", entries, err)
	}
	click(t, tt, "查看更改")
	click(t, tt, "确认重命名")
	until(t, tt, func() bool { return !a.writing.Peek() })
	if a.dirty.PeekLen() != 0 || !tt.HasText("没有符合条件的曲目") || tt.HasText("扩展名修正待保存") {
		t.Fatal(a.issues, tt.Texts())
	}
	for i, name := range []string{"夜航.wav", "星光.wav", "正确.WAV"} {
		next := filepath.Join(dir, name)
		info, err := os.Stat(next)
		if err != nil || !os.SameFile(originals[i], info) || rows[i].Original.Path != next || !a.paths[next] {
			t.Fatal("改名后文件或列表路径异常", next, err)
		}
		if b, err := os.ReadFile(next); err != nil || !bytes.Equal(data, b) {
			t.Fatal("改名时修改了音频", err)
		}
		if tracks[i].Path != next && a.paths[tracks[i].Path] {
			t.Fatal("旧路径仍在导入列表")
		}
	}
	if _, err := os.Stat(filepath.Join(dir, ".tagtune-backups")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("纯改名不应产生备份", err)
	}
	click(t, tt, "显示全部")
	if tt.HasText("扩展名不符") || tt.HasText("批量修正扩展名") {
		t.Fatal(tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatal(u)
	}
}

func TestExtensionConflictWithTagEdits(t *testing.T) {
	a, tt := tester(t)
	target, initial := sample(t)
	path := filepath.Join(filepath.Dir(target), "新曲.flac")
	if err := os.Rename(target, path); err != nil {
		t.Fatal(err)
	}
	track, err := audio.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	a.add([]audio.Track{track})
	tt.Frame()
	click(t, tt, "编辑标题")
	tt.Type("夜航")
	click(t, tt, "批量修正扩展名")
	click(t, tt, "保存")
	if !tt.HasText(".flac → .wav") || !tt.HasText("夜航") || !tt.HasText("确认覆盖并保存") {
		t.Fatal(tt.Texts())
	}
	if err := os.WriteFile(target, []byte("已有文件"), 0600); err != nil {
		t.Fatal(err)
	}
	click(t, tt, "确认覆盖并保存")
	until(t, tt, func() bool { return !a.writing.Peek() })
	d := a.files.Peek()[0]
	if !tt.HasText("同名文件已存在") || d.Filename == "" || d.Value("TITLE") != "夜航" || a.dirty.PeekLen() != 1 {
		t.Fatal(tt.Texts())
	}
	if b, err := os.ReadFile(path); err != nil || !bytes.Equal(b, initial) {
		t.Fatal("发现冲突后仍写入了标签", err)
	}
	if b, err := os.ReadFile(target); err != nil || string(b) != "已有文件" {
		t.Fatal("覆盖了同名文件", err)
	}
	click(t, tt, "关闭")
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	click(t, tt, "保存")
	click(t, tt, "确认覆盖并保存")
	until(t, tt, func() bool { return !a.writing.Peek() })
	if d.Dirty() || d.Original.Path != target || d.Value("TITLE") != "夜航" || tt.HasText("扩展名不符") {
		t.Fatal(tt.Texts())
	}
	if b, err := os.ReadFile(audio.BackupPath(target)); err != nil || !bytes.Equal(b, initial) {
		t.Fatal("未按新名称保留原始备份", err)
	}
}
