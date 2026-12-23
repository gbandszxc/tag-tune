package lyrics

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const maxLRCTimestamps = 128 << 10

var (
	lrcTimestamp  = regexp.MustCompile(`^\[(\d{1,7}):([0-5]\d)(?:[.:](\d{1,3}))?\]`)
	lrcWordTime   = regexp.MustCompile(`<\d{1,7}:[0-5]\d(?:[.:]\d{1,3})?>`)
	lrcMetadata   = regexp.MustCompile(`^\[([A-Za-z][\w-]*):([^\]]*)\]`)
	lrcTimePrefix = regexp.MustCompile(`^\[[-+]?\d+:`)
	errNoTiming   = errors.New("歌词缺少时间轴，请添加如 [00:01.20] 的时间标签，或导出纯文本")
)

func lrcTime(parts []string) time.Duration {
	minutes, _ := strconv.Atoi(parts[1])
	seconds, _ := strconv.Atoi(parts[2])
	ms, _ := strconv.Atoi((parts[3] + "000")[:3])
	return time.Duration(minutes)*time.Minute + time.Duration(seconds)*time.Second + time.Duration(ms)*time.Millisecond
}

func appendLyric(lines *strings.Builder, line string) {
	if line == "" {
		return
	}
	if lines.Len() > 0 {
		lines.WriteByte('\n')
	}
	lines.WriteString(line)
}

func parseLRC(text string, duration time.Duration) ([]Cue, error) {
	var cues []Cue
	var offset time.Duration
	var body strings.Builder
	var first, expanded, lineNumber int
	finish := func() error {
		value := body.String()
		if len(value) > 0 && len(cues)-first > (MaxOutput-expanded)/len(value) {
			return errors.New("重复时间标签展开后的歌词过长")
		}
		for i := first; i < len(cues); i++ {
			cues[i].Text = value
			expanded += len(value)
		}
		body.Reset()
		first = len(cues)
		return nil
	}

	for raw := range strings.SplitSeq(text, "\n") {
		lineNumber++
		line := strings.TrimSpace(raw)
		for {
			meta := lrcMetadata.FindStringSubmatch(line)
			if meta == nil {
				break
			}
			if strings.EqualFold(meta[1], "offset") {
				ms, err := strconv.ParseInt(strings.TrimSpace(meta[2]), 10, 32)
				if err != nil {
					return nil, fmt.Errorf("第 %d 行的 LRC 偏移量应为整数毫秒", lineNumber)
				}
				offset = time.Duration(ms) * time.Millisecond
			}
			line = strings.TrimSpace(line[len(meta[0]):])
		}
		if line == "" {
			continue
		}
		if lrcTimePrefix.MatchString(line) {
			if err := finish(); err != nil {
				return nil, err
			}
			for lrcTimePrefix.MatchString(line) {
				parts := lrcTimestamp.FindStringSubmatch(line)
				if parts == nil {
					return nil, fmt.Errorf("第 %d 行的 LRC 时间标签无效", lineNumber)
				}
				if len(cues) >= maxLRCTimestamps {
					return nil, errors.New("歌词时间标签过多")
				}
				cues = append(cues, Cue{Start: lrcTime(parts)})
				line = strings.TrimSpace(line[len(parts[0]):])
			}
		}
		if len(cues) == 0 {
			return nil, fmt.Errorf("第 %d 行未标明时间，%w", lineNumber, errNoTiming)
		}
		if strings.Contains(line, "<") {
			line = strings.TrimSpace(lrcWordTime.ReplaceAllString(line, ""))
		}
		appendLyric(&body, line)
	}
	if err := finish(); err != nil {
		return nil, err
	}
	slices.SortStableFunc(cues, byStart)
	for i := range cues {
		cues[i].Start = max(0, cues[i].Start-offset)
	}
	result := lrcIntervals(cues, duration)
	if len(result) == 0 {
		return nil, errNoTiming
	}
	return result, nil
}

func lrcIntervals(cues []Cue, duration time.Duration) []Cue {
	result := cues[:0]
	for i := 0; i < len(cues); {
		start := cues[i].Start
		var lines strings.Builder
		for i < len(cues) && cues[i].Start == start {
			appendLyric(&lines, cues[i].Text)
			i++
		}
		if lines.Len() == 0 {
			continue
		}
		end := duration
		if i < len(cues) {
			end = cues[i].Start
		} else if end <= start {
			end = start + 5*time.Second
		}
		result = append(result, Cue{Start: start, End: end, Text: lines.String()})
	}
	return result
}

func byStart(a, b Cue) int {
	return cmp.Compare(a.Start, b.Start)
}

func lrcStamp(t time.Duration) string {
	ms := t.Milliseconds()
	if ms%10 != 0 {
		return fmt.Sprintf("[%02d:%02d.%03d]", ms/60000, ms/1000%60, ms%1000)
	}
	return fmt.Sprintf("[%02d:%02d.%02d]", ms/60000, ms/1000%60, ms/10%100)
}

func renderLRC(cues []Cue) string {
	if !slices.IsSortedFunc(cues, byStart) {
		cues = slices.Clone(cues)
		slices.SortStableFunc(cues, byStart)
	}
	var out strings.Builder
	var end time.Duration
	for i, cue := range cues {
		stamp := lrcStamp(cue.Start)
		for line := range strings.SplitSeq(cue.Text, "\n") {
			if strings.TrimSpace(line) != "" {
				out.WriteString(stamp)
				out.WriteString(line)
				out.WriteByte('\n')
			}
		}
		end = max(end, cue.End)
		if i+1 == len(cues) || cues[i+1].Start > end {
			out.WriteString(lrcStamp(end))
			out.WriteByte('\n')
		}
	}
	return strings.TrimSuffix(out.String(), "\n")
}
