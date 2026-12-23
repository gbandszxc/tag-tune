package desktop

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/apptest"
)

func TestConverterWithoutTrack(t *testing.T) {
	apptest.Reset()
	a, tt := tester(t)
	tt.Frame()
	click(t, tt, "歌词")
	click(t, tt, "转换与导出…")
	dir := t.TempDir()
	source := filepath.Join(dir, "雨.vtt")
	const original = "WEBVTT\n\n01:10.256 --> 01:12.729\n雨声\n\n01:11.000 --> 01:12.000\nRain\n"
	if err := os.WriteFile(source, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	box, ok := tt.Find("拖入歌词或字幕文件")
	if !ok || !tt.DropFiles(box.Center(), source) {
		t.Fatal(tt.Texts())
	}
	until(t, tt, func() bool { return tt.HasExactText("转换预览") })
	if tt.HasText("应用到草稿") {
		t.Fatal("未选中曲目时不能写入草稿")
	}
	click(t, tt, "SRT")
	until(t, tt, func() bool { return tt.HasText("雨.srt") && tt.HasExactText("转换预览") })
	target := filepath.Join(dir, "雨")
	apptest.AnswerSave(target)
	click(t, tt, "导出文件…")
	until(t, tt, func() bool { return a.modal.Peek() == "" })
	out, err := os.ReadFile(target + ".srt")
	if err != nil || !bytes.Contains(out, []byte("00:01:10,256 --> 00:01:12,729\n雨声")) || !bytes.Contains(out, []byte("00:01:11,000 --> 00:01:12,000\nRain")) {
		t.Fatal(string(out), err)
	}
	if b, err := os.ReadFile(source); err != nil || string(b) != original || len(a.files.Peek()) != 0 {
		t.Fatal("独立转换改动了来源文件或曲目表", err)
	}
}

func TestConverterDraftAndOriginal(t *testing.T) {
	const embedded = "[00:00.00]原文"
	a, tt, path, before := lyricsWorkspace(t, embedded)
	dir := filepath.Dir(path)
	source := filepath.Join(dir, "云.ass")
	data := "[Events]\nFormat: Start, End, Text\nDialogue: 0:00:00.05,0:00:00.49,云\\Ncloud"
	if err := os.WriteFile(source, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	click(t, tt, "转换与导出…")
	apptest.AnswerOpen([]string{source})
	click(t, tt, "打开文件…")
	until(t, tt, func() bool { return tt.HasText("外置文件") && tt.HasExactText("转换预览") })
	click(t, tt, "应用到草稿")
	d := a.files.Peek()[0]
	const draft = "[00:00.05]云\n[00:00.05]cloud\n[00:00.49]"
	if d.Value("LYRICS") != draft || !d.Dirty() {
		t.Fatal(d.Diff())
	}
	click(t, tt, "转换与导出…")
	if !tt.HasText("歌词草稿") {
		t.Fatal(tt.Texts())
	}
	click(t, tt, "使用内嵌歌词")
	until(t, tt, func() bool { return tt.HasText("内嵌歌词") && tt.HasExactText("转换预览") })
	target := filepath.Join(dir, "原文.lrc")
	apptest.AnswerSave(target)
	click(t, tt, "导出文件…")
	until(t, tt, func() bool { return a.modal.Peek() == "" })
	if b, err := os.ReadFile(target); err != nil || string(b) != embedded || d.Value("LYRICS") != draft {
		t.Fatal("原文或草稿发生变化", string(b), d.Diff(), err)
	}
	if b, err := os.ReadFile(path); err != nil || !bytes.Equal(b, before) {
		t.Fatal("转换或导出修改了音乐文件", err)
	}
}

func TestConverterPlainText(t *testing.T) {
	a, tt, _, _ := lyricsWorkspace(t, "没有时间标记")
	click(t, tt, "转换与导出…")
	click(t, tt, "SRT")
	until(t, tt, func() bool { return tt.HasText("缺少时间轴") })
	if tt.HasExactText("转换预览") {
		t.Fatal("错误时显示了旧的预览")
	}
	click(t, tt, "TXT")
	until(t, tt, func() bool { return tt.HasExactText("转换预览") })
	click(t, tt, "取消")
	if a.dirty.PeekLen() != 0 {
		t.Fatal("取消转换意外改变草稿")
	}
	if text := lyricPreview(strings.Repeat("歌", previewBytes)); len(text) > previewBytes || !utf8.ValidString(text) {
		t.Fatal("预览切断了字符")
	}
}
