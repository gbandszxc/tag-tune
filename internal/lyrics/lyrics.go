package lyrics

import (
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

const (
	MaxBytes  = 2 << 20
	MaxOutput = 16 << 20
)

type Cue struct {
	Start, End time.Duration
	Text       string
}

type Document struct {
	format   string
	text     string
	cues     []Cue
	duration time.Duration
}

func Decode(data []byte, format string) (Document, error) {
	if len(data) > MaxBytes {
		return Document{}, errors.New("歌词或字幕不能大于 2 MB")
	}
	text, err := decodeText(data)
	if err != nil {
		return Document{}, err
	}
	return parse(text, format, 0)
}

func Embedded(text string, duration time.Duration) (Document, error) {
	return parse(text, "lrc", duration)
}

func parse(text, format string, duration time.Duration) (Document, error) {
	text = strings.TrimPrefix(text, "\ufeff")
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	if strings.TrimSpace(text) == "" {
		return Document{}, errors.New("没有可用的歌词或字幕")
	}
	if strings.IndexFunc(text, func(r rune) bool {
		return r < ' ' && r != '\t' && r != '\n'
	}) >= 0 {
		return Document{}, errors.New("含有无效控制字符，请检查文件编码")
	}
	doc := Document{format: format, text: text, duration: duration}
	switch format {
	case "lrc", "txt":
		return doc, nil
	case "srt", "vtt", "ass", "ssa":
		cues, err := parseSubtitles(text, format)
		if err != nil {
			return Document{}, err
		}
		slices.SortStableFunc(cues, byStart)
		doc.cues = cues
		return doc, nil
	default:
		return Document{}, errors.New("不支持此文件格式")
	}
}

func (d Document) Render(format string) (string, error) {
	if d.text == "" {
		return "", errors.New("请先选择歌词或字幕文件")
	}
	if d.format == format {
		return d.text, nil
	}
	if format == "lrc" {
		if d.format == "txt" {
			return d.text, nil
		}
		return checkOutput(renderLRC(d.cues), nil)
	}
	cues := d.cues
	if len(cues) == 0 {
		var err error
		cues, err = parseLRC(d.text, d.duration)
		if err != nil {
			if format == "txt" {
				return d.text, nil
			}
			return "", err
		}
	}
	switch format {
	case "txt":
		var b strings.Builder
		for _, cue := range cues {
			b.WriteString(cue.Text)
			b.WriteByte('\n')
		}
		return checkOutput(b.String(), nil)
	case "srt", "vtt", "ass", "ssa":
		return checkOutput(renderSubtitles(cues, format))
	default:
		return "", fmt.Errorf("不支持导出 %s 格式", format)
	}
}

func checkOutput(text string, err error) (string, error) {
	if err != nil {
		return "", err
	}
	if len(text) > MaxOutput {
		return "", errors.New("转换后的文件超过 16 MB")
	}
	if strings.TrimSpace(text) == "" {
		return "", errors.New("没有可转换的内容")
	}
	return text, nil
}

func decodeText(data []byte) (string, error) {
	var order binary.ByteOrder
	switch {
	case len(data) >= 2 && data[0] == 0xff && data[1] == 0xfe:
		order = binary.LittleEndian
	case len(data) >= 2 && data[0] == 0xfe && data[1] == 0xff:
		order = binary.BigEndian
	case utf8.Valid(data):
		return string(data), nil
	default:
		return "", errors.New("请使用 UTF-8 或带 BOM 的 UTF-16 编码")
	}
	if len(data)%2 != 0 {
		return "", errors.New("UTF-16 文件不完整")
	}
	var b strings.Builder
	for i := 2; i < len(data); i += 2 {
		r := rune(order.Uint16(data[i:]))
		if utf16.IsSurrogate(r) {
			i += 2
			if i == len(data) {
				return "", errors.New("UTF-16 字符不完整")
			}
			r = utf16.DecodeRune(r, rune(order.Uint16(data[i:])))
			if r == utf8.RuneError {
				return "", errors.New("UTF-16 字符无效")
			}
		}
		b.WriteRune(r)
	}
	return b.String(), nil
}
