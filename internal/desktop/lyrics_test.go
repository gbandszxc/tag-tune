package desktop

import (
	"bytes"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tagtune/internal/audio"

	"github.com/egoist/mygo/apptest"
	"github.com/egoist/mygo/ui"
)

func lyricsWorkspace(t *testing.T, lyrics string) (*workspace, *ui.Tester, string, []byte) {
	t.Helper()
	apptest.Reset()
	block := &blockedHTTP{}
	transport := http.DefaultTransport
	http.DefaultTransport = block
	t.Cleanup(func() {
		http.DefaultTransport = transport
		if block.attempts.Load() != 0 {
			t.Error("本地歌词操作尝试联网")
		}
	})
	a, tt := tester(t)
	path, original := sample(t)
	track, err := audio.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if lyrics != "" {
		track, err = audio.Save(track, map[string][]string{"LYRICS": {lyrics}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		original, err = os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
	}
	a.add([]audio.Track{track})
	tt.Frame()
	click(t, tt, "歌词")
	return a, tt, path, original
}

func dropOnLyrics(t *testing.T, tt *ui.Tester, path string) {
	t.Helper()
	box, ok := tt.Find("歌词内容")
	if !ok || !tt.DropFiles(box.Center(), path) {
		t.Fatalf("歌词区未接受拖放 %s，界面 %v", path, tt.Texts())
	}
}

func TestLyricsDropAndEmbed(t *testing.T) {
	for _, tc := range []struct {
		name, content string
		want          []string
	}{
		{
			"新曲.SRT",
			"\ufeff1\r\n00:00:00,120 --> 00:00:00,820\r\n你好\r\nHello\r\n",
			[]string{"[00:00.12]你好", "[00:00.12]Hello"},
		},
		{
			"新曲.ass",
			"[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n" +
				"Dialogue: 0,0:00:00.25,0:00:00.75,Default,,0,0,0,,{\\i1}星空\\NStar, sky",
			[]string{"[00:00.25]星空", "[00:00.25]Star, sky"},
		},
		{
			"新曲.lrc",
			"[ar:Mira]\n[00:00.15][00:00.40]星光；夜色",
			[]string{"[ar:Mira]", "[00:00.15][00:00.40]星光；夜色"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt, path, original := lyricsWorkspace(t, "")
			d := a.files.Peek()[0]
			source := filepath.Join(filepath.Dir(path), tc.name)
			if err := os.WriteFile(source, []byte(tc.content), 0600); err != nil {
				t.Fatal(err)
			}
			dropOnLyrics(t, tt, source)
			until(t, tt, func() bool { return d.Dirty() || strings.HasPrefix(a.status.Peek(), "导入失败") })
			lyrics := d.Value("LYRICS")
			for _, want := range tc.want {
				if !strings.Contains(lyrics, want) {
					t.Fatalf("缺少 %q，得到 %q，%s", want, lyrics, a.status.Peek())
				}
			}
			if len(d.Changes) != 1 || len(a.files.Peek()) != 1 || a.dirty.PeekLen() != 1 {
				t.Fatal(d.Changes, tt.Texts())
			}
			click(t, tt, "保存")
			if !tt.HasText("确认覆盖并保存") || !tt.HasText(tc.want[0]) {
				t.Fatal(tt.Texts())
			}
			click(t, tt, "取消")
			if b, err := os.ReadFile(path); err != nil || !bytes.Equal(b, original) || d.Value("LYRICS") != lyrics {
				t.Fatal("取消后原件或歌词草稿改变", err)
			}
			if _, err := os.Stat(audio.BackupPath(path)); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("未确认前已产生备份", err)
			}
			click(t, tt, "撤销")
			if d.Dirty() || d.Value("LYRICS") != "" || a.dirty.PeekLen() != 0 {
				t.Fatal(d.Changes)
			}
			dropOnLyrics(t, tt, source)
			until(t, tt, func() bool { return d.Dirty() })
			click(t, tt, "保存")
			click(t, tt, "确认覆盖并保存")
			until(t, tt, func() bool { return !a.writing.Peek() })
			saved, err := audio.Read(path)
			if err != nil || d.Dirty() || !slices.Equal(saved.Tags["LYRICS"], []string{lyrics}) {
				t.Fatal(saved.Tags, err, a.issues)
			}
			if b, err := os.ReadFile(source); err != nil || string(b) != tc.content {
				t.Fatal("导入改动了外置歌词或字幕", err)
			}
		})
	}
}

func TestLyricsDropInvalidAndAudio(t *testing.T) {
	const lyrics = "[00:00.00]原歌词"
	a, tt, path, original := lyricsWorkspace(t, lyrics)
	bad := filepath.Join(filepath.Dir(path), "损坏.srt")
	if err := os.WriteFile(bad, []byte("1\n00:00:00,100 --> 无效\n损坏字幕\n"), 0600); err != nil {
		t.Fatal(err)
	}
	dropOnLyrics(t, tt, bad)
	until(t, tt, func() bool { return strings.HasPrefix(a.status.Peek(), "导入失败") })
	second, _ := sample(t)
	dropOnLyrics(t, tt, second)
	until(t, tt, func() bool { return !a.scanning.Peek() && len(a.files.Peek()) == 2 })
	if a.files.Peek()[0].Value("LYRICS") != lyrics || a.dirty.PeekLen() != 0 || !a.paths[second] {
		t.Fatal(tt.Texts())
	}
	if b, err := os.ReadFile(path); err != nil || !bytes.Equal(b, original) {
		t.Fatal("错误导入改动了原件", err)
	}
}

func TestLyricsDialogAndPendingEdit(t *testing.T) {
	a, tt, path, _ := lyricsWorkspace(t, "")
	d := a.files.Peek()[0]
	source := filepath.Join(filepath.Dir(path), "新曲.vtt")
	if err := os.WriteFile(source, []byte("WEBVTT\n\n00:00.125 --> 00:00.700\n星光\n"), 0600); err != nil {
		t.Fatal(err)
	}
	apptest.AnswerOpen([]string{source})
	click(t, tt, "导入歌词…")
	until(t, tt, func() bool { return d.Dirty() })
	if !strings.Contains(d.Value("LYRICS"), "[00:00.125]星光") {
		t.Fatal(d.Changes)
	}
	a.importLyrics(a.files.Peek(), source)
	d.Set("LYRICS", "刚刚输入的歌词")
	a.changed(a.files.Peek(), true)
	until(t, tt, func() bool { return strings.Contains(a.status.Peek(), "请重新导入歌词") })
	if d.Value("LYRICS") != "刚刚输入的歌词" {
		t.Fatal("异步导入覆盖了新编辑", d.Changes)
	}
}

func TestExportEmbeddedLyrics(t *testing.T) {
	const lyrics = "[00:00.12]夜航\n[00:00.70]星光"
	a, tt, path, original := lyricsWorkspace(t, lyrics)
	for _, tc := range []struct{ format, marker string }{
		{"LRC", lyrics},
		{"SRT", "00:00:00,120 --> 00:00:00,700"},
		{"ASS", "Dialogue: 0,0:00:00.12,0:00:00.70"},
		{"SSA", "Dialogue: Marked=0,0:00:00.12,0:00:00.70"},
		{"VTT", "00:00:00.120 --> 00:00:00.700"},
		{"TXT", "夜航\n星光"},
	} {
		click(t, tt, "转换与导出…")
		click(t, tt, tc.format)
		until(t, tt, func() bool { return tt.HasExactText("转换预览") })
		target := filepath.Join(filepath.Dir(path), "外置."+strings.ToLower(tc.format))
		apptest.AnswerSave(target)
		click(t, tt, "导出文件…")
		until(t, tt, func() bool { return a.modal.Peek() == "" && strings.HasPrefix(a.status.Peek(), "已导出") })
		b, err := os.ReadFile(target)
		if err != nil || !strings.Contains(string(b), tc.marker) || !strings.Contains(string(b), "星光") {
			t.Fatalf("导出 %s 得到 %q，%v", tc.format, b, err)
		}
	}
	existing := filepath.Join(filepath.Dir(path), "同名.lrc")
	if err := os.WriteFile(existing, []byte("已有文件"), 0600); err != nil {
		t.Fatal(err)
	}
	click(t, tt, "转换与导出…")
	click(t, tt, "LRC")
	until(t, tt, func() bool { return tt.HasExactText("转换预览") })
	apptest.AnswerSave(existing)
	click(t, tt, "导出文件…")
	until(t, tt, func() bool { return tt.HasText("同名文件已存在") })
	if b, err := os.ReadFile(existing); err != nil || string(b) != "已有文件" {
		t.Fatal("导出覆盖了同名文件", err)
	}
	if b, err := os.ReadFile(path); err != nil || !bytes.Equal(b, original) || a.dirty.PeekLen() != 0 {
		t.Fatal("导出影响了音频或草稿", err)
	}
	if u := tt.Untracked(); len(u) != 0 {
		t.Fatal(u)
	}
}
