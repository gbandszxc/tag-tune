package desktop

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"tagtune/internal/audio"

	"github.com/egoist/mygo"
)

func TestRender(t *testing.T) {
	dir := os.Getenv("TAGTUNE_PREVIEWS")
	if dir == "" {
		t.Skip("指定 TAGTUNE_PREVIEWS 目录后生成桌面预览")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	write := func(path string, img image.Image) {
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(dir, "icon.png"), mark.Image(1024, 1024, color.Black))
	a, tt := tester(t)
	snap := func(name string) {
		tt.Advance(350 * time.Millisecond)
		write(filepath.Join(dir, name+".png"), tt.Image())
	}
	snap("empty")
	config, err := os.ReadFile("../../mygo.json")
	if err != nil {
		t.Fatal(err)
	}
	var app struct{ Version string }
	if err := json.Unmarshal(config, &app); err != nil {
		t.Fatal(err)
	}
	old := mygo.App.Version()
	mygo.App.SetVersion(app.Version)
	t.Cleanup(func() { mygo.App.SetVersion(old) })
	a.modal.Set("about")
	snap("about")
	tt.SetDark(true)
	snap("about-dark")
	tt.Resize(920, 620)
	snap("about-small-dark")
	tt.SetDark(false)
	snap("about-small")
	a.dismiss()
	tt.Resize(1160, 760)
	tt.Frame()
	names := []string{"Blue Horizon", "光の向こう", "风经过的路", "Sea of Glass", "海辺のカフェ", "Spring, Again", "天色将晚 (Instrumental)", "雨上がり", "Reflections", "晴れのち晴れ", "New Moon"}
	for i, title := range names {
		path := fmt.Sprintf("/Music/%02d %s.flac", i+1, title)
		a.add([]audio.Track{{Path: path, Format: "flac", Duration: time.Duration(170+i*11) * time.Second, SampleRate: 44100, Tags: map[string][]string{
			"TITLE": {title}, "ARTIST": {"Mira"}, "ALBUM": {"Distant Light"}, "GENRE": {"Alternative"}, "DATE": {"2026"}, "TRACKNUMBER": {fmt.Sprint(i + 1)},
		}}})
	}
	snap("table")
	a.files.Peek()[0].Original.Tags["LYRICS"] = []string{"[00:12.05]海岸线上有一盏灯\n[00:12.05]A light along the shore\n[00:16.20]潮水漫过石阶\n[00:16.20]The stairs are under water\n[00:19.36]\n[00:25.75]我们等风停\n[00:25.75]We wait for the wind to fade\n[00:30.00]"}
	click(t, tt, "歌词")
	snap("lyrics")
	click(t, tt, "转换与导出…")
	click(t, tt, "SRT")
	until(t, tt, func() bool { return tt.HasExactText("转换预览") })
	snap("converter")
	tt.SetDark(true)
	tt.Resize(920, 620)
	snap("converter-small")
	a.dismiss()
	snap("lyrics-small")
	tt.SetDark(false)
	tt.Resize(1160, 760)
	click(t, tt, "标签")
	if err := tt.Click("在线匹配"); err != nil {
		t.Error(err)
	}
	snap("match")
	a.dismiss()
	tt.Frame()
	a.selection.Replace(a.files.Peek()[:4]...)
	snap("multi")
	a.openSelected("batch")
	snap("batch")
	a.dismiss()
	tt.Frame()
	for _, d := range a.selection.PeekKeys() {
		d.Set("ALBUM", "Evening Light")
		d.Set("GENRE", "Rock")
	}
	a.changed(a.selection.PeekKeys(), true)
	a.review()
	snap("review")
	a.dismiss()
	tt.SetDark(true)
	tt.Resize(920, 620)
	snap("small")
	for _, d := range a.selection.PeekKeys() {
		d.Reset()
	}
	a.changed(a.selection.PeekKeys(), true)
	a.add([]audio.Track{
		{Path: "/Music/00 夜航.flac", Format: "mp4", Codec: "flac", Duration: 8953 * time.Second, SampleRate: 48000,
			Tags: map[string][]string{"TITLE": {"夜航"}, "ARTIST": {"Mira"}, "ALBUM": {"Evening Light"}}},
		{Path: "/Music/03 Afterglow.mp3", Format: "ogg", Codec: "opus", Duration: 305 * time.Second, SampleRate: 48000,
			Tags: map[string][]string{"TITLE": {"Afterglow"}, "ARTIST": {"Mira"}, "ALBUM": {"Evening Light"}}},
	})
	a.selection.Replace(a.files.Peek()[len(names)])
	snap("extensions-small")
	tt.SetDark(false)
	tt.Resize(1160, 760)
	snap("extensions")
	a.filter.Set(filterExtensions)
	snap("extension-filter")
	click(t, tt, "批量修正扩展名")
	snap("extension-drafts")
	a.review()
	snap("extension-review")
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked: %v", u)
	}
}
