package lyrics

import (
	"errors"
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func parseSubtitles(text, format string) ([]Cue, error) {
	var cues []Cue
	var err error
	switch format {
	case "srt", "vtt":
		cues, err = parseSubtitleBlocks(text, format == "vtt")
	case "ass", "ssa":
		cues, err = parseASS(text)
	default:
		return nil, errors.New("不支持的字幕格式")
	}
	if err != nil {
		return nil, err
	}
	if len(cues) == 0 {
		return nil, errors.New("字幕中没有可用的对白")
	}
	return cues, nil
}

var subtitleClock = regexp.MustCompile(`^(?:(\d{1,6}):)?(\d{1,2}):(\d{2})[.,](\d{1,3})$`)

func subtitleTime(s string) (time.Duration, bool) {
	m := subtitleClock.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0, false
	}
	h, _ := strconv.Atoi(m[1])
	minute, _ := strconv.Atoi(m[2])
	sec, _ := strconv.Atoi(m[3])
	ms, _ := strconv.Atoi((m[4] + "00")[:3])
	if minute >= 60 || sec >= 60 || h*60+minute > 9_999_999 {
		return 0, false
	}
	return time.Duration(h*60+minute)*time.Minute + time.Duration(sec)*time.Second + time.Duration(ms)*time.Millisecond, true
}

func subtitleInterval(from, to string, line int) (Cue, error) {
	start, ok := subtitleTime(from)
	end, valid := subtitleTime(to)
	if !ok || !valid || end <= start {
		return Cue{}, fmt.Errorf("第 %d 行字幕的起止时间无效", line)
	}
	return Cue{Start: start, End: end}, nil
}

var (
	subtitleIndex  = regexp.MustCompile(`^\d+$`)
	subtitleMarkup = regexp.MustCompile(`(?i)</?(?:b|i|u|s|font|ruby|rt|v|c|lang)(?:[. \t][^<>\n]*)?>|<(?:\d+:)?\d{2}:\d{2}\.\d{3}>|\{\\[^{}\n]*\}`)
	subtitleBreak  = regexp.MustCompile(`(?i)<br[ \t]*/?>`)
	subtitleEntity = regexp.MustCompile(`&(?:[a-zA-Z]\w*|#(?:\d+|[xX][\da-fA-F]+));`)
	vttHeader      = regexp.MustCompile(`^WEBVTT(?:[ \t]|$)`)
	vttMetadata    = regexp.MustCompile(`^(?:NOTE(?:[ \t]|$)|STYLE$|REGION$)`)
)

func parseSubtitleBlocks(text string, vtt bool) ([]Cue, error) {
	var cues []Cue
	var block []string
	header := vtt
	line := 0
	for s := range strings.SplitSeq(text+"\n", "\n") {
		line++
		s = strings.TrimSpace(s)
		if s != "" {
			block = append(block, s)
			continue
		}
		if len(block) == 0 {
			continue
		}
		lines := block
		block = block[:0]
		pos := line - len(lines)
		first := lines[0]
		if header {
			if !vttHeader.MatchString(first) {
				return nil, errors.New("缺少 WEBVTT 文件头")
			}
			for _, line := range lines {
				if strings.Contains(line, "-->") {
					return nil, fmt.Errorf("第 %d 行 WEBVTT 文件头后缺少空行", pos)
				}
			}
			header = false
			continue
		}
		if vtt && vttMetadata.MatchString(first) {
			continue
		}
		if (vtt && !strings.Contains(first, "-->")) || (!vtt && subtitleIndex.MatchString(first)) {
			lines = lines[1:]
			pos++
		}
		cue, err := parseSubtitleCue(lines, pos, vtt)
		if err != nil {
			return nil, err
		}
		if cue.Text != "" {
			cues = append(cues, cue)
		}
	}
	return cues, nil
}

func parseSubtitleCue(lines []string, pos int, vtt bool) (Cue, error) {
	if len(lines) < 2 {
		return Cue{}, fmt.Errorf("第 %d 行缺少字幕时间或正文", pos)
	}
	from, to, ok := strings.Cut(lines[0], "-->")
	if !ok || strings.Contains(to, "-->") {
		return Cue{}, fmt.Errorf("第 %d 行字幕时间格式有误", pos)
	}
	to = strings.TrimSpace(to)
	if i := strings.IndexAny(to, " \t"); i >= 0 {
		to = to[:i]
	}
	cue, err := subtitleInterval(from, to, pos)
	if err != nil {
		return Cue{}, err
	}
	for i, line := range lines[1:] {
		if before, _, ok := strings.Cut(line, "-->"); ok && (vtt || subtitleClock.MatchString(strings.TrimSpace(before))) {
			return Cue{}, fmt.Errorf("第 %d 行字幕之间缺少空行", pos+i+1)
		}
	}
	body := strings.Join(lines[1:], "\n")
	if strings.ContainsAny(body, "<{") {
		body = subtitleBreak.ReplaceAllString(body, "\n")
		body = subtitleMarkup.ReplaceAllString(body, "")
	}
	if strings.Contains(body, "&") {
		body = subtitleEntity.ReplaceAllStringFunc(body, html.UnescapeString)
	}
	cue.Text = strings.TrimSpace(body)
	return cue, nil
}

func subtitleStamp(t time.Duration, format string) string {
	h, m, s := t/time.Hour, t/time.Minute%60, t/time.Second%60
	ms := t / time.Millisecond % 1000
	switch format {
	case "srt":
		return fmt.Sprintf("%02d:%02d:%02d,%03d", h, m, s, ms)
	case "vtt":
		return fmt.Sprintf("%02d:%02d:%02d.%03d", h, m, s, ms)
	default:
		return fmt.Sprintf("%d:%02d:%02d.%02d", h, m, s, ms/10)
	}
}

var subtitleEntities = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `{\`, `&#123;\`)

func subtitleLine(line string, vtt bool) string {
	if vtt || strings.ContainsAny(line, "<{") || subtitleEntity.MatchString(line) || strings.Contains(line, "-->") {
		return subtitleEntities.Replace(line)
	}
	return line
}

func renderSubtitles(cues []Cue, format string) (string, error) {
	if len(cues) == 0 {
		return "", errors.New("没有可导出的字幕")
	}
	var b strings.Builder
	precision := time.Millisecond
	switch format {
	case "srt":
	case "vtt":
		b.WriteString("WEBVTT\n\n")
	case "ass", "ssa":
		precision = 10 * time.Millisecond
		if format == "ass" {
			b.WriteString(assHeader)
		} else {
			b.WriteString(ssaHeader)
		}
	default:
		return "", errors.New("不支持的字幕格式")
	}
	for i, cue := range cues {
		if cue.Start < 0 || cue.End <= cue.Start || strings.TrimSpace(cue.Text) == "" || strings.ContainsRune(cue.Text, 0) {
			return "", fmt.Errorf("第 %d 条字幕的时间或正文无效", i+1)
		}
		start, end := cue.Start.Round(precision), cue.End.Round(precision)
		if end <= start {
			end = start + precision
			if end <= start {
				return "", fmt.Errorf("第 %d 条字幕的时间过长", i+1)
			}
		}
		from, to := subtitleStamp(start, format), subtitleStamp(end, format)
		text := strings.ReplaceAll(strings.ReplaceAll(cue.Text, "\r\n", "\n"), "\r", "\n")
		switch format {
		case "srt", "vtt":
			if format == "srt" {
				fmt.Fprintln(&b, i+1)
			}
			fmt.Fprintf(&b, "%s --> %s\n", from, to)
			for line := range strings.SplitSeq(text, "\n") {
				if strings.TrimSpace(line) == "" {
					continue
				}
				b.WriteString(subtitleLine(line, format == "vtt"))
				b.WriteByte('\n')
			}
			b.WriteByte('\n')
		case "ass", "ssa":
			layer := "0"
			if format == "ssa" {
				layer = "Marked=0"
			}
			fmt.Fprintf(&b, "Dialogue: %s,%s,%s,Default,,0,0,0,,%s\n", layer, from, to, assEscapes.Replace(text))
		}
		if b.Len() > MaxOutput {
			return checkOutput(b.String(), nil)
		}
	}
	return b.String(), nil
}
