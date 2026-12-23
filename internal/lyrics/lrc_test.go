package lyrics

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestLRCRepeatedLinesAndOffsets(t *testing.T) {
	text := `[ar:歌手]
[ti:曲目][by:编辑者]
[02:00:120][00:01.1]<00:01.100>你好 <00:01.52>世界
Hello, world!
[00:01.100]こんにちは
[00:05.25]
[00:08]再见
[02:00.12]尾声
[OFFSET: +100]`
	got, err := parseLRC(text, 130*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	want := []Cue{
		{Start: time.Second, End: 5150 * time.Millisecond, Text: "你好 世界\nHello, world!\nこんにちは"},
		{Start: 7900 * time.Millisecond, End: 120020 * time.Millisecond, Text: "再见"},
		{Start: 120020 * time.Millisecond, End: 130 * time.Second, Text: "你好 世界\nHello, world!\n尾声"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("解析结果 %+v，期望 %+v", got, want)
	}
}

func TestLRCExplicitAndInferredEnds(t *testing.T) {
	for _, tc := range []struct {
		text               string
		length, start, end time.Duration
	}{
		{"[0:00]歌词", 0, 0, 5 * time.Second},
		{"[offset:1000]\n[00:00.50]歌词\n[00:02]", 0, 0, time.Second},
		{"[offset:-250]\n[00:01.002]歌词", time.Second, 1252 * time.Millisecond, 6252 * time.Millisecond},
		{"[100:59.010]歌词", 102 * time.Minute, 101*time.Minute - 990*time.Millisecond, 102 * time.Minute},
		{"[00:01]\n[00:03]歌词\n[00:06.5]", time.Minute, 3 * time.Second, 6500 * time.Millisecond},
		{"[00:02.00]\n歌词", time.Minute, 2 * time.Second, time.Minute},
	} {
		got, err := parseLRC(tc.text, tc.length)
		want := Cue{Start: tc.start, End: tc.end, Text: "歌词"}
		if err != nil || !slices.Equal(got, []Cue{want}) {
			t.Errorf("歌词 %q 得到 %+v，错误 %v", tc.text, got, err)
		}
	}
}

func TestLRCRejectInvalidTimestamps(t *testing.T) {
	for _, text := range []string{
		"", "没有时间轴", "[ar:歌手]", "[00:00]", "未标注时间\n[00:01]正文",
		"[00:60]秒数越界", "[00:01]有效\n[00:02.9999]过多小数",
		"[000000000000000000:00]分钟越界", "[00:01]时间标签\n[-00:01]负值",
		"[offset:invalid]\n[0:00]偏移错误", "[offset:999999999999999999999999]\n[0:00]过大",
		strings.Repeat("[00:00]", 1024) + strings.Repeat("x", MaxOutput/1024+1),
	} {
		if cues, err := parseLRC(text, 0); err == nil || len(cues) != 0 {
			t.Fatalf("未拒绝无效输入 %.60q", text)
		}
	}
}

func TestLRCRoundTrip(t *testing.T) {
	cues := []Cue{
		{Start: 149*time.Minute + 113*time.Millisecond, End: 150 * time.Minute, Text: "晚安; Good night"},
		{Start: time.Second, End: 4 * time.Second, Text: "原文\n译文"},
		{Start: 4 * time.Second, End: 5500 * time.Millisecond, Text: "第二句"},
	}
	got := renderLRC(cues)
	want := `[00:01.00]原文
[00:01.00]译文
[00:04.00]第二句
[00:05.50]
[149:00.113]晚安; Good night
[150:00.00]`
	if got != want {
		t.Fatalf("得到 %q，期望 %q", got, want)
	}
	parsed, err := parseLRC(got, 200*time.Minute)
	if err != nil || !slices.Equal(parsed, []Cue{cues[1], cues[2], cues[0]}) {
		t.Fatalf("LRC 回读 %+v，错误 %v", parsed, err)
	}
}

func TestLRCSimultaneousCues(t *testing.T) {
	cues := []Cue{
		{Start: time.Second, End: 3 * time.Second, Text: "句子"},
		{Start: time.Second, End: 2 * time.Second, Text: "Sentence"},
	}
	if got := renderLRC(cues); got != "[00:01.00]句子\n[00:01.00]Sentence\n[00:03.00]" {
		t.Fatal(got)
	}
}
