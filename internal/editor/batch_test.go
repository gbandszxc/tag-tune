package editor

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"tagtune/internal/audio"
)

func TestBatchTools(t *testing.T) {
	dir := t.TempDir()
	a := New(audio.Track{Path: filepath.Join(dir, "01. A; B - 夜の曲.FlAc")})
	b := New(audio.Track{Path: filepath.Join(dir, "02. C - 日の曲.mp3")})
	drafts := []*Draft{a, b}
	if err := Extract(drafts, "{TRACKNUMBER}. {artist} - {TITLE}"); err != nil {
		t.Fatal(err)
	}
	if a.Value("TITLE") != "夜の曲" || !slices.Equal(a.Values("ARTIST"), []string{"A", "B"}) || b.Value("TRACKNUMBER") != "02" {
		t.Fatal(a.Diff(), b.Diff())
	}
	if err := Replace(drafts, "ARTIST", "^([AC])$", "歌手 $1"); err != nil {
		t.Fatal(err)
	}
	if a.Value("ARTIST") != "歌手 A; B" || b.Value("ARTIST") != "歌手 C" {
		t.Fatal(a.Diff(), b.Diff())
	}
	if err := Replace(drafts, "ARTIST", "^B$", ""); err != nil {
		t.Fatal(err)
	}
	if err := Rename(drafts, "{TITLE} - {ARTIST}"); err != nil {
		t.Fatal(err)
	}
	if a.Name() != "夜の曲 - 歌手 A.FlAc" || b.Name() != "日の曲 - 歌手 C.mp3" {
		t.Fatal(a.Name(), b.Name())
	}
	if err := Rename(drafts, "{TRACKNUMBER} {FILENAME}"); err != nil {
		t.Fatal(err)
	}
	if err := Replace(drafts, "FILENAME", "^[[:digit:]]+ ", ""); err != nil {
		t.Fatal(err)
	}
	if a.Name() != "夜の曲 - 歌手 A.FlAc" || b.Name() != "日の曲 - 歌手 C.mp3" {
		t.Fatal(a.Name(), b.Name())
	}
}

func TestBatchValidationLeavesDraftsUntouched(t *testing.T) {
	dir := t.TempDir()
	drafts := []*Draft{
		New(audio.Track{Path: filepath.Join(dir, "A - X.mp3"), Tags: map[string][]string{"TITLE": {"X"}, "ARTIST": {"A"}}}),
		New(audio.Track{Path: filepath.Join(dir, "B.mp3"), Tags: map[string][]string{"TITLE": {"x"}}}),
	}
	if err := os.WriteFile(filepath.Join(dir, "B2.mp3"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, template := range []string{"{TITLE}", "{ARTIST}", "{FILENAME}2", "{}", "../{TITLE}", ".{TITLE}", "NAME", "{TITLE}}", "{{TITLE}"} {
		if err := Rename(drafts, template); err == nil {
			t.Fatal(template)
		}
	}
	for _, template := range []string{"{ARTIST} - {TITLE}", "{TITLE}{ARTIST}", "{TITLE} - {title}", "{FILENAME}", "{TITLE", "{ }"} {
		if err := Extract(drafts, template); err == nil {
			t.Fatal(template)
		}
	}
	if err := Replace(drafts, "TITLE", "[", ""); err == nil {
		t.Fatal("应拒绝无效正则")
	}
	if err := Replace(drafts, "FILENAME", "B", "/"); err == nil {
		t.Fatal("应拒绝包含路径的新文件名")
	}
	for _, d := range drafts {
		if d.Dirty() || d.Undo() {
			t.Fatal("批量校验失败后留下了部分草稿")
		}
	}
}

func TestDuplicates(t *testing.T) {
	song := func(title, artist string, duration time.Duration) *Draft {
		return New(audio.Track{Duration: duration, Tags: map[string][]string{"TITLE": {title}, "ARTIST": {artist}}})
	}
	a := song("夜の曲", "One  Two", 200*time.Second)
	b := song(" 夜の曲 ", "one two", 202*time.Second)
	c := song("夜の曲", "ONE TWO", 205*time.Second)
	d := song("夜の曲 (Live)", "One Two", 200*time.Second)
	e := song("夜の曲", "", 200*time.Second)
	f := song("別の曲", "One Two", 200*time.Second)
	drafts := []*Draft{c, a, b, d, e, f}
	matches := Duplicates(drafts)
	if len(matches) != 2 || !matches[a] || !matches[b] {
		t.Fatal(matches)
	}
	f.Set("TITLE", "夜の曲")
	a.Set("ARTIST", "")
	matches = Duplicates(drafts)
	if len(matches) != 2 || !matches[b] || !matches[f] {
		t.Fatal(matches)
	}
}
