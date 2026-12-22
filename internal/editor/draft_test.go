package editor

import (
	"slices"
	"testing"

	"tagtune/internal/audio"
)

func TestDraftDiffAndUndo(t *testing.T) {
	original := audio.Track{
		Path: "夜の曲.flac", HasCover: true,
		Tags: map[string][]string{
			"ARTIST":   {"あや", "葉"},
			"TITLE":    {"夜の曲"},
			"X-CUSTOM": {"保留", "p;q"},
		},
	}
	d := New(original)
	d.Set("artist", "あや; 葉")
	d.Set("X-CUSTOM", d.Value("X-CUSTOM"))
	if d.Dirty() || d.Undo() {
		t.Fatal("未修改的标签进入了历史")
	}

	d.Set(" artist ", "甲； 乙; 丙 ")
	if !slices.Equal(d.Values("ARTIST"), []string{"甲", "乙", "丙"}) || d.Value("artist") != "甲; 乙; 丙" {
		t.Fatal(d.Values("ARTIST"))
	}
	album := []string{"今夜"}
	d.Apply(map[string][]string{"album": album, "TITLE": nil}, &[]byte{}, "夜.flac")
	album[0] = "变动"
	want := []Change{
		{"ALBUM", "", "今夜"},
		{"ARTIST", "あや; 葉", "甲; 乙; 丙"},
		{"TITLE", "夜の曲", ""},
		{"COVER", "原封面", ""},
		{"FILENAME", "夜の曲.flac", "夜.flac"},
	}
	if got := d.Diff(); !slices.Equal(got, want) {
		t.Fatalf("差异预览为 %+v，期望 %+v", got, want)
	}
	if d.HasCover() || d.Name() != "夜.flac" || !d.Dirty() || d.Value("TITLE") != "" {
		t.Fatal(d.Diff())
	}
	if !d.Undo() || d.Value("TITLE") != "夜の曲" || !d.HasCover() || d.Name() != "夜の曲.flac" || len(d.Diff()) != 1 {
		t.Fatal(d.Diff())
	}
	if !d.Undo() || d.Dirty() || d.Undo() || len(d.Diff()) != 0 {
		t.Fatal("撤销后仍有更改")
	}
	if !slices.Equal(original.Tags["ARTIST"], []string{"あや", "葉"}) || len(original.Tags) != 3 {
		t.Fatal("修改了原始标签")
	}
}

func TestDraftRevertAndReset(t *testing.T) {
	d := New(audio.Track{Path: "a.mp3"})
	d.Apply(nil, &[]byte{}, "")
	if d.Dirty() || d.Undo() {
		t.Fatal("未嵌入封面的文件被标记删除封面")
	}
	d.Apply(map[string][]string{"ARTIST": {"甲"}}, &[]byte{1, 2}, "b.mp3")
	d.Apply(map[string][]string{"ARTIST": {"甲"}}, &[]byte{1, 2}, "b.mp3")
	d.Apply(map[string][]string{"ARTIST": nil}, &[]byte{}, "a.mp3")
	if d.Dirty() || len(d.Changes) != 0 {
		t.Fatal(d.Diff())
	}
	if !d.Undo() || !d.HasCover() || d.Name() != "b.mp3" || d.Value("ARTIST") != "甲" {
		t.Fatal(d.Diff())
	}
	if !d.Undo() || d.Dirty() || d.Undo() {
		t.Fatal("重复应用同一修改不应产生历史")
	}
	d.Set("TRACKNUMBER", "02")
	d.Reset()
	if d.Dirty() || d.Undo() {
		t.Fatal("草稿未重置")
	}
}

func TestFreeTextSplit(t *testing.T) {
	const raw = "  一；二;三\n[00:01.00] 曲名  "
	for _, key := range []string{"lyrics", "comment", "description", "UNSYNCEDLYRICS"} {
		if !slices.Equal(Split(key, raw), []string{raw}) || Split(key, "") != nil {
			t.Fatal(key, Split(key, raw))
		}
	}
}

func TestInputHistory(t *testing.T) {
	d := New(audio.Track{Tags: map[string][]string{"TITLE": {"original"}}})
	d.Set("ALBUM", "new album")
	for _, s := range []string{"n", "ne", "new"} {
		d.Input("TITLE", []string{s})
	}
	d.EndInput()
	if !d.Undo() || d.Value("TITLE") != "original" || d.Value("ALBUM") != "new album" {
		t.Fatal(d.Diff())
	}
	d.Input("TITLE", []string{"temp"})
	d.Input("TITLE", []string{"original"})
	d.EndInput()
	if !d.Undo() || d.Dirty() {
		t.Fatal(d.Diff())
	}
	d.Apply(nil, &[]byte{1, 2, 3}, "")
	d.RevertCover()
	if d.HasCover() || !d.Undo() || !d.HasCover() {
		t.Fatal("封面历史有误")
	}
}
