package desktop

import (
	"bytes"
	"errors"
	"image/color"
	"image/png"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"tagtune/internal/audio"
	"tagtune/internal/editor"
	"tagtune/internal/testaudio"

	"github.com/egoist/mygo/apptest"
	"github.com/egoist/mygo/ui"
)

func tester(t *testing.T) (*workspace, *ui.Tester) {
	t.Helper()
	a := newWorkspace()
	tt := ui.NewTester(a.view, 1160, 760)
	t.Cleanup(tt.Close)
	tt.SetTitleBar(ui.TitleBar{Left: 80, Height: 54})
	tt.SetLocale("zh-Hans")
	return a, tt
}

func click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("%s: %v\n%v", label, err, tt.Texts())
	}
}

func until(t *testing.T, tt *ui.Tester, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); !done(); {
		if time.Now().After(deadline) {
			t.Fatalf("timeout: %q", tt.Texts())
		}
		time.Sleep(time.Millisecond)
		tt.Frame()
	}
	tt.Frame()
}

func sample(t *testing.T) (string, []byte) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "A", "B")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "新曲.wav")
	data := testaudio.WAV(8000)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return path, data
}

type blockedHTTP struct{ attempts atomic.Int32 }

func (b *blockedHTTP) RoundTrip(*http.Request) (*http.Response, error) {
	b.attempts.Add(1)
	return nil, errors.New("offline")
}

func TestOfflineDropAndConfirmedSave(t *testing.T) {
	path, initial := sample(t)
	checkOfflineEdit(t, path, initial)
}

func TestImportWithoutAudioExtension(t *testing.T) {
	apptest.Reset()
	a, tt := tester(t)
	dir := t.TempDir()
	first, second := filepath.Join(dir, "无后缀"), filepath.Join(dir, "曲目.jpg")
	for _, path := range []string{first, second} {
		if err := os.WriteFile(path, testaudio.WAV(8000), 0600); err != nil {
			t.Fatal(err)
		}
	}
	apptest.AnswerOpen([]string{first})
	a.pick(false)
	until(t, tt, func() bool { return len(a.files.Peek()) == 1 && !a.scanning.Peek() })
	if len(apptest.Dialogs()[0].Open.Filters) != 0 || !tt.HasText("WAV") {
		t.Fatal(tt.Texts())
	}
	if !tt.DropFiles(ui.Point{X: 62, Y: 112}, second) {
		t.Fatal("封面区域拒绝了音频拖入")
	}
	until(t, tt, func() bool { return len(a.files.Peek()) == 2 && !a.scanning.Peek() })
	for _, d := range a.files.Peek() {
		if d.Dirty() || d.HasCover() || cellValue(d, "FORMAT") != "WAV" {
			t.Fatal(d.Original)
		}
	}
}

func TestDropFragmentedFLAC(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg 未安装")
	}
	wav, _ := sample(t)
	path := filepath.Join(filepath.Dir(wav), "长音频～.flac")
	cmd := exec.Command("ffmpeg", "-v", "error", "-i", wav, "-ar", "48000", "-ac", "2",
		"-c:a", "flac", "-strict", "experimental", "-movflags", "+dash+global_sidx+skip_trailer",
		"-frag_duration", "300000", "-f", "mp4", path)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if err := os.Remove(wav); err != nil {
		t.Fatal(err)
	}
	initial, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	checkOfflineEdit(t, path, initial)
}

func checkOfflineEdit(t *testing.T, path string, initial []byte) {
	t.Helper()
	block := &blockedHTTP{}
	original := http.DefaultTransport
	http.DefaultTransport = block
	t.Cleanup(func() { http.DefaultTransport = original })
	a, tt := tester(t)
	dir := filepath.Dir(filepath.Dir(path))
	p := ui.Point{X: 600, Y: 320}
	if !tt.DragFiles(p) || !tt.DropFiles(p, dir, path) {
		t.Fatal("drop rejected")
	}
	until(t, tt, func() bool { return !a.scanning.Peek() })
	if len(a.files.Peek()) != 1 || a.dirty.PeekLen() != 0 {
		t.Fatal(tt.Texts())
	}
	d := a.files.Peek()[0]
	click(t, tt, "编辑标题")
	tt.Type("夜航")
	if d.Value("TITLE") != "夜航" {
		t.Fatal(d.Changes, tt.Texts())
	}
	click(t, tt, "编辑艺术家")
	tt.Type("甲; 乙")
	if !slices.Equal(d.Values("ARTIST"), []string{"甲", "乙"}) {
		t.Fatal(d.Changes)
	}
	click(t, tt, "歌词")
	click(t, tt, "歌词内容")
	tt.Type("[00:01.00]星光")
	click(t, tt, "标签")
	var image bytes.Buffer
	if err := png.Encode(&image, mark.Image(96, 96, color.Black)); err != nil {
		t.Fatal(err)
	}
	cover := filepath.Join(dir, "cover.png")
	if err := os.WriteFile(cover, image.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if !tt.DropFiles(ui.Point{X: 62, Y: 112}, cover) {
		t.Fatal("image drop rejected")
	}
	until(t, tt, func() bool { return d.HasCover() })
	click(t, tt, "保存")
	if !tt.HasText("确认覆盖并保存") || !tt.HasText("原文件") {
		t.Fatal(tt.Texts())
	}
	click(t, tt, "取消")
	b, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(b, initial) || !d.Dirty() {
		t.Fatal("unconfirmed changes modified original", err)
	}
	if _, err := os.Stat(audio.BackupPath(path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	click(t, tt, "保存")
	click(t, tt, "确认覆盖并保存")
	until(t, tt, func() bool { return !a.writing.Peek() })
	if d.Dirty() || a.dirty.PeekLen() != 0 {
		t.Fatal(a.issues, tt.Texts())
	}
	saved, err := audio.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(saved.Tags["TITLE"], []string{"夜航"}) || !slices.Equal(saved.Tags["LYRICS"], []string{"[00:01.00]星光"}) {
		t.Fatalf("%v", saved.Tags)
	}
	picture, err := saved.Cover()
	if err != nil || !bytes.Equal(picture, image.Bytes()) {
		t.Fatal("cover", err)
	}
	backup, err := os.ReadFile(audio.BackupPath(path))
	if err != nil || !bytes.Equal(backup, initial) {
		t.Fatal("backup", err)
	}
	if block.attempts.Load() != 0 {
		t.Fatal("local edit attempted HTTP")
	}
	if u := tt.Untracked(); len(u) != 0 {
		t.Errorf("untracked: %v", u)
	}
}

func TestMultipleEditsAndFilter(t *testing.T) {
	a, tt := tester(t)
	a.add([]audio.Track{
		{Path: "/Music/01.flac", Tags: map[string][]string{"TITLE": {"First"}, "ARTIST": {"Mira"}}},
		{Path: "/Music/02.flac", Tags: map[string][]string{"TITLE": {"Second"}, "ARTIST": {"Noah"}}},
	})
	tt.Frame()
	click(t, tt, "Second")
	if len(a.selection.PeekKeys()) != 1 || a.selection.PeekKeys()[0].Value("TITLE") != "Second" {
		t.Fatal(tt.Texts())
	}
	a.selectVisible()
	tt.Frame()
	click(t, tt, "编辑专辑")
	tt.Type("Daylight")
	for _, d := range a.files.Peek() {
		if len(d.Changes) != 1 || d.Value("ALBUM") != "Daylight" {
			t.Fatal(d.Changes)
		}
	}
	click(t, tt, "撤销")
	if a.dirty.PeekLen() != 0 {
		t.Fatal("undo failed")
	}
	click(t, tt, "批量工具")
	click(t, tt, "正则表达式")
	tt.Type("^")
	click(t, tt, "替换为")
	tt.Type("New ")
	click(t, tt, "应用到草稿")
	if a.dirty.PeekLen() != 2 {
		t.Fatal(tt.Texts())
	}
	click(t, tt, "搜索曲目")
	tt.Type("Mira")
	if a.selection.PeekLen() != 1 {
		t.Fatal(tt.Texts())
	}
	click(t, tt, "保存")
	if !tt.HasText("New Second") || !tt.HasText("New First") {
		t.Fatal(tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	if a.modal.Peek() != "" || a.dirty.PeekLen() != 2 {
		t.Fatal("dismissed incorrectly")
	}
}

func TestLiveMatchDraft(t *testing.T) {
	if os.Getenv("TAGTUNE_LIVE") != "1" {
		t.Skip("设置 TAGTUNE_LIVE=1 后测试在线匹配")
	}
	a, tt := tester(t)
	path, initial := sample(t)
	track, err := audio.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	a.add([]audio.Track{track})
	d := a.files.Peek()[0]
	d.Set("TITLE", "アイドル")
	d.Set("ARTIST", "YOASOBI")
	a.changed([]*editor.Draft{d}, true)
	tt.Frame()
	click(t, tt, "在线匹配")
	click(t, tt, "搜索")
	until(t, tt, func() bool { return tt.HasText("匹配结果") })
	if tt.HasText("加载封面…") {
		tt.Advance(200 * time.Millisecond)
		until(t, tt, func() bool { return !tt.HasText("加载封面…") })
		if !tt.HasText("专辑封面预览") || tt.Checked("使用此封面") {
			t.Fatal("封面预览异常", tt.Texts())
		}
	}
	if dir := os.Getenv("TAGTUNE_PREVIEWS"); dir != "" {
		f, err := os.Create(filepath.Join(dir, "candidates.png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	click(t, tt, "获取歌词（含可用的翻译）")
	click(t, tt, "应用到草稿")
	until(t, tt, func() bool { return a.modal.Peek() == "" })
	if d.Value("LYRICS") == "" || d.Cover != nil {
		t.Fatal("未获取歌词或带入了未勾选的封面")
	}
	click(t, tt, "保存")
	click(t, tt, "取消")
	b, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(b, initial) {
		t.Fatal("取消后原件已改变", err)
	}
}

func TestMixedValuesAndFilteredTyping(t *testing.T) {
	a, tt := tester(t)
	a.add([]audio.Track{
		{Path: "/Music/one.wav", Tags: map[string][]string{"TITLE": {"原题一"}, "ARTIST": {"A; B"}}},
		{Path: "/Music/two.wav", Tags: map[string][]string{"TITLE": {"原题二"}, "ARTIST": {"A", "B"}}},
	})
	a.selectVisible()
	tt.Frame()
	click(t, tt, "编辑艺术家")
	tt.Type("共同")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	if a.dirty.PeekLen() != 0 {
		t.Fatal("输入清空后应保留每首曲目的原值")
	}
	click(t, tt, "搜索曲目")
	tt.Type("原题一")
	click(t, tt, "编辑标题")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("另")
	tt.Type("一首")
	if a.files.Peek()[0].Value("TITLE") != "另一首" {
		t.Fatal("筛选打断了连续输入", tt.Texts())
	}
	click(t, tt, "保存")
	if !tt.HasText("另一首") {
		t.Fatal(tt.Texts())
	}
}

func TestConflictingSaveKeepsDraft(t *testing.T) {
	a, tt := tester(t)
	path, original := sample(t)
	track, err := audio.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	a.add([]audio.Track{track})
	tt.Frame()
	click(t, tt, "编辑标题")
	tt.Type("仅保留草稿")
	click(t, tt, "保存")
	original[len(original)-1] = 1
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	click(t, tt, "确认覆盖并保存")
	until(t, tt, func() bool { return !a.writing.Peek() })
	if a.dirty.PeekLen() != 1 || !tt.HasText("已被其他程序修改") {
		t.Fatal(tt.Texts())
	}
	if b, err := os.ReadFile(path); err != nil || !bytes.Equal(b, original) {
		t.Fatal("误覆盖外部更新", err)
	}
}
