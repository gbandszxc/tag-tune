package lyrics

import (
	"encoding/binary"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

func TestSubtitleLyricsRoundTrip(t *testing.T) {
	const srt = "1\r\n02:29:12,010 --> 02:29:13,125\r\n晚安\r\n\r\n2\r\n00:00:03,120 --> 00:00:05,153\r\n<i>早上好</i>\r\nHello, world!\r\n"
	doc, err := Decode([]byte("\ufeff"+srt), "srt")
	if err != nil {
		t.Fatal(err)
	}
	text, err := doc.Render("lrc")
	if err != nil || text != "[00:03.12]早上好\n[00:03.12]Hello, world!\n[00:05.153]\n[149:12.01]晚安\n[149:13.125]" {
		t.Fatal(text, err)
	}
	embedded, err := Embedded(text, 3*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"srt", "vtt", "ass", "ssa"} {
		data, err := embedded.Render(format)
		if err != nil {
			t.Fatal(format, err)
		}
		reopened, err := Decode([]byte(data), format)
		if err != nil {
			t.Fatal(format, err)
		}
		want := slices.Clone(doc.cues)
		if format == "ass" || format == "ssa" {
			for i := range want {
				want[i].End = want[i].End.Round(10 * time.Millisecond)
			}
		}
		if !slices.Equal(want, reopened.cues) {
			t.Errorf("%s 回读结果 %+v，期望 %+v", format, reopened.cues, want)
		}
	}
}

func TestLyricsEncoding(t *testing.T) {
	const text = "[ar:Mira]\n[offset:+20]\n[00:01.23][00:03.45]繁星🌠"
	for _, order := range []binary.AppendByteOrder{binary.LittleEndian, binary.BigEndian} {
		var data []byte
		for _, r := range utf16.Encode([]rune("\ufeff" + strings.ReplaceAll(text, "\n", "\r\n"))) {
			data = order.AppendUint16(data, r)
		}
		doc, err := Decode(data, "lrc")
		if err != nil {
			t.Fatal(err)
		}
		if got, err := doc.Render("lrc"); err != nil || got != text {
			t.Fatal(got, err)
		}
	}
	for _, data := range [][]byte{
		nil, []byte("\x00"), []byte(" \n"), {0xff}, {0xfe, 0xff, 1}, {0xff, 0xfe, 0, 0xd8},
		{0xfe, 0xff, 0xd8, 0, 0, 0x32}, make([]byte, MaxBytes+1),
	} {
		if _, err := Decode(data, "lrc"); err == nil {
			t.Fatal("未拒绝损坏或超长文件", len(data))
		}
	}
}

func TestPlainLyricsNoSyntheticTimestamps(t *testing.T) {
	const text = "星夜\nStarry night"
	doc, err := Embedded(text, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"lrc", "txt"} {
		if got, err := doc.Render(format); err != nil || got != text {
			t.Fatal(format, got, err)
		}
	}
	for _, format := range []string{"srt", "ass", "ssa", "vtt"} {
		if got, err := doc.Render(format); err == nil || got != "" {
			t.Fatal("无时间轴时不应自动分配时间", format, got)
		}
	}
}
