package lyrics

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestSubtitleBlocks(t *testing.T) {
	for _, tc := range []struct {
		format string
		body   string
		want   []Cue
	}{
		{"srt", `1
02:29:13,005 --> 02:29:15,200 X1:20 X2:60
{\an8}<i>灯火</i> &amp; 海
<font color="#abc">星の光</font>

2
02:30:03.450 --> 02:30:04.567
1 < 2<br>Stay<3`, []Cue{
			{2*time.Hour + 29*time.Minute + 13005*time.Millisecond, 2*time.Hour + 29*time.Minute + 15200*time.Millisecond, "灯火 & 海\n星の光"},
			{150*time.Minute + 3450*time.Millisecond, 150*time.Minute + 4567*time.Millisecond, "1 < 2\nStay<3"},
		}},
		{"vtt", `WEBVTT - 多语
Kind: captions
Language: zh

NOTE Keep this out
00:01.000 --> 00:02.000
This is a comment

STYLE
::cue { color: lime }

REGION
id:top

verse 1
00:03.100 --> 00:06.200 align:start position:40%
<v 海><c.red>月亮</c></v>
<00:03.200>Moon &lt;3

00:01:08.300 --> 00:01:10.999
<c>音</c>，<lang ja>そら</lang>`, []Cue{
			{3100 * time.Millisecond, 6200 * time.Millisecond, "月亮\nMoon <3"},
			{68300 * time.Millisecond, 70999 * time.Millisecond, "音，そら"},
		}},
		{"ass", `[Script Info]
Title: Demo

[V4+ Styles]
Format: Name, Fontname, Fontsize

[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
Comment: 0,0:01:02.39,0:01:03.02,Default,,0,0,0,,注释
Dialogue: 0,0:01:02.39,0:01:03.02,Default,,0,0,0,,{\k10}雨{\an5\c&hff&}，雪\N{\i1}Rain, snow{\i0}
Dialogue: 0,0:01:03.50,0:01:05.99,Default,,0,0,0,,{\p1}m 0 0 l 20 20{\p0}
Dialogue: 0,0:01:05.00,0:01:06.00,Default,,0,0,0,,{\p1}m 0 0 l 20 20{\p0}空\h白\n\{夜\}

[Fonts]
Dialogue: skip`, []Cue{
			{62390 * time.Millisecond, 63020 * time.Millisecond, "雨，雪\nRain, snow"},
			{65 * time.Second, 66 * time.Second, "空 白\n{夜}"},
		}},
		{"ssa", `[Events]
Format: Marked, End, Start, Text
Dialogue: Marked=0,1:00:03.45,1:00:01.23,Hello, world`, []Cue{
			{time.Hour + 1230*time.Millisecond, time.Hour + 3450*time.Millisecond, "Hello, world"},
		}},
	} {
		t.Run(tc.format, func(t *testing.T) {
			got, err := parseSubtitles(tc.body, tc.format)
			if err != nil || !slices.Equal(got, tc.want) {
				t.Fatalf("得到 %+v，期望 %+v，错误 %v", got, tc.want, err)
			}
		})
	}
}

func TestSubtitleRoundTrip(t *testing.T) {
	want := []Cue{
		{1230 * time.Millisecond, 2480 * time.Millisecond, "下午 4:00\nGood morning, World!"},
		{128*time.Hour + 1090*time.Millisecond, 128*time.Hour + 2010*time.Millisecond, "1 < 2 & 3 > 2\n{音符} \\N \\h"},
	}
	for _, format := range []string{"srt", "ass", "ssa", "vtt"} {
		t.Run(format, func(t *testing.T) {
			out, err := renderSubtitles(want, format)
			if err != nil {
				t.Fatal(err)
			}
			got, err := parseSubtitles(out, format)
			if err != nil || !slices.Equal(got, want) {
				t.Fatalf("回读结果 %+v，错误 %v\n%s", got, err, out)
			}
		})
	}
}

func TestSubtitleMalformed(t *testing.T) {
	for _, tc := range []struct{ format, data string }{
		{"srt", "1\n00:00:07,002 --> 00:00:07,002\nZero length"},
		{"srt", "1\n00:60:59,300 --> 01:02:03,123\nMinutes"},
		{"srt", "1\n00:00:00,000 --> 01:02:60,000\nSeconds"},
		{"srt", "1\n00:00:00,000 --> 00:00:02,500\n"},
		{"srt", "1\n00:00:00,000 --> 00:00:02,500\nHi\n\n2\nBAD --> 00:00:04,000\nBye"},
		{"srt", "1\n00:00:00,000 --> 00:00:02,500\nHi\n2\n00:00:03,000 --> 00:00:04,000\nBye"},
		{"srt", "1\n9999998:00:00,000 --> 9999999:00:00,000\nHi"},
		{"vtt", "WEBVTT\n\nNOTE no cues"},
		{"vtt", "WEBVTT\n\n00:01.1234 --> 00:02.999\nToo precise"},
		{"ass", "[Events]\nFormat: Text,End\nDialogue: Hi,0:00:03.00"},
		{"ass", "[Events]\nDialogue: 0,0:00:00.00,0:00:01.00"},
		{"ssa", "[Events]\nDialogue: 0,0:00:03.00,0:00:01.00,Default,,0,0,0,,Hi"},
		{"ass", "[Events]\nDialogue: 0,0:00:00.00,0:00:01.00,Default,,0,0,0,,{\\p1}m 0 0 l 1 1"},
		{"unknown", "Hi"},
	} {
		cues, err := parseSubtitles(tc.data, tc.format)
		if err == nil || len(cues) != 0 {
			t.Errorf("接受了无效 %s 字幕 %q，得到 %+v", tc.format, tc.data, cues)
		}
	}
}

func TestSubtitleAssPrecisionAndEscaping(t *testing.T) {
	text := "字{\\p1}词\r\nDialogue: 假字幕"
	cues := []Cue{{59996 * time.Millisecond, 59997 * time.Millisecond, text}}
	for _, format := range []string{"ass", "ssa"} {
		s, err := renderSubtitles(cues, format)
		if err != nil || !strings.Contains(s, "0:01:00.00,0:01:00.01,") || strings.Count(s, "\nDialogue: ") != 1 || strings.Contains(s, "{\\p1}") {
			t.Fatal(s, err)
		}
	}
}

func TestSubtitlesFFmpeg(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg 未安装")
	}
	for _, format := range []string{"srt", "ass", "ssa", "vtt"} {
		t.Run(format, func(t *testing.T) {
			cues := []Cue{{time.Hour + 500*time.Millisecond, time.Hour + 2280*time.Millisecond, "夜航\nNight, sky"}}
			out, err := renderSubtitles(cues, format)
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("ffmpeg", "-hide_banner", "-v", "error", "-i", "pipe:0", "-f", "srt", "pipe:1")
			cmd.Stdin = strings.NewReader(out)
			b, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("%s %v", b, err)
			}
			got, err := parseSubtitles(strings.ReplaceAll(string(b), "\r\n", "\n"), "srt")
			if err != nil || !slices.Equal(got, cues) {
				t.Fatalf("FFmpeg 回读不一致 %v %v\n%s", got, err, b)
			}
		})
	}
}
