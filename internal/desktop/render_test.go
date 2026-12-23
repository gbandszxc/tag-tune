package desktop

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"tagtune/internal/audio"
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
	names := []string{"Blue Horizon", "光の向こう", "风经过的路", "Sea of Glass", "海辺のカフェ", "Spring, Again", "天色将晚 (Instrumental)", "雨上がり", "Reflections", "晴れのち晴れ", "New Moon"}
	for i, title := range names {
		path := fmt.Sprintf("/Music/%02d %s.flac", i+1, title)
		a.add([]audio.Track{{Path: path, Format: "flac", Duration: time.Duration(170+i*11) * time.Second, SampleRate: 44100, Tags: map[string][]string{
			"TITLE": {title}, "ARTIST": {"Mira"}, "ALBUM": {"Distant Light"}, "GENRE": {"Alternative"}, "DATE": {"2026"}, "TRACKNUMBER": {fmt.Sprint(i + 1)},
		}}})
	}
	snap("table")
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
