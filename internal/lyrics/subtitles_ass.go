package lyrics

import (
	"errors"
	"fmt"
	"strings"
)

const assHeader = `[Script Info]
ScriptType: v4.00+
PlayResX: 1280
PlayResY: 720
ScaledBorderAndShadow: yes
YCbCr Matrix: None

[V4+ Styles]
Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding
Style: Default,Arial,44,&H00FFFFFF,&H000000FF,&H00000000,&H80000000,0,0,0,0,100,100,0,0,1,2,0,2,28,28,32,1

[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
`

const ssaHeader = `[Script Info]
ScriptType: v4.00
PlayResX: 1280
PlayResY: 720

[V4 Styles]
Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, TertiaryColour, BackColour, Bold, Italic, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, AlphaLevel, Encoding
Style: Default,Arial,44,16777215,255,0,0,0,0,1,2,0,2,28,28,32,0,1

[Events]
Format: Marked, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
`

var assEscapes = strings.NewReplacer(
	`\N`, "\\\u2060N", `\n`, "\\\u2060n", `\h`, "\\\u2060h",
	"{", `\{`, "}", `\}`, "\n", `\N`,
)

func assDrawingMode(tag string, drawing bool) bool {
	for {
		_, rest, ok := strings.Cut(tag, `\p`)
		if !ok {
			return drawing
		}
		tag = strings.TrimLeft(rest, " \t")
		if len(tag) > 0 && tag[0] >= '0' && tag[0] <= '9' {
			drawing = tag[0] != '0'
		}
	}
}

func assText(text string) string {
	var b strings.Builder
	drawing := false
	for len(text) > 0 {
		if text[0] == '{' {
			if tag, rest, ok := strings.Cut(text[1:], "}"); ok {
				drawing = assDrawingMode(tag, drawing)
				text = rest
				continue
			}
			if !drawing {
				b.WriteString(text)
			}
			break
		}
		if !drawing && text[0] == '\\' && len(text) > 1 {
			switch text[1] {
			case 'N', 'n':
				b.WriteByte('\n')
			case 'h':
				b.WriteByte(' ')
			case '{', '}':
				b.WriteByte(text[1])
			default:
				b.WriteByte('\\')
				text = strings.TrimPrefix(text[1:], "\u2060")
				continue
			}
			text = text[2:]
			continue
		}
		if !drawing {
			b.WriteByte(text[0])
		}
		text = text[1:]
	}
	return strings.TrimSpace(b.String())
}

type assFields struct {
	start, end, text int
}

func assFormat(format string) (assFields, error) {
	cols := assFields{-1, -1, -1}
	n := 0
	for field := range strings.SplitSeq(format, ",") {
		switch strings.ToLower(strings.TrimSpace(field)) {
		case "start":
			cols.start = n
		case "end":
			cols.end = n
		case "text":
			cols.text = n
		}
		n++
	}
	if cols.start < 0 || cols.end < 0 || cols.text != n-1 {
		return assFields{}, errors.New("字幕格式需要 Start、End 字段并以 Text 结尾")
	}
	return cols, nil
}

func parseASS(text string) ([]Cue, error) {
	columns := assFields{1, 2, 9}
	var cues []Cue
	section := ""
	line := 0
	for raw := range strings.SplitSeq(text, "\n") {
		line++
		s := strings.TrimSpace(raw)
		if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
			section = strings.ToLower(strings.TrimSpace(s[1 : len(s)-1]))
			continue
		}
		if section != "" && section != "events" {
			continue
		}
		label, data, ok := strings.Cut(s, ":")
		if !ok {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(label)) {
		case "format":
			fields, err := assFormat(data)
			if err != nil {
				return nil, fmt.Errorf("第 %d 行 %w", line, err)
			}
			columns = fields
		case "dialogue":
			values := strings.SplitN(data, ",", columns.text+1)
			if len(values) <= columns.text {
				return nil, fmt.Errorf("第 %d 行字幕缺少对白字段", line)
			}
			cue, err := subtitleInterval(values[columns.start], values[columns.end], line)
			if err != nil {
				return nil, err
			}
			cue.Text = assText(values[columns.text])
			if cue.Text != "" {
				cues = append(cues, cue)
			}
		}
	}
	return cues, nil
}
