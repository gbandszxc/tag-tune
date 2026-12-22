package provider

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var errNoLyrics = errors.New("未找到歌词")

func Lyrics(ctx context.Context, c Candidate) (string, error) {
	var text, translation string
	switch c.Source {
	case netease:
		var result struct {
			Code        int
			NoLyric     bool
			LRC, TLyric struct{ Lyric string }
		}
		params := url.Values{"os": {"pc"}, "id": {c.ID}, "lv": {"-1"}, "tv": {"-1"}}
		if err := getJSON(ctx, "https://music.163.com/api/song/lyric", params, &result); err != nil {
			return "", err
		}
		if result.Code != 200 {
			return "", fmt.Errorf("歌词获取失败（%d）", result.Code)
		}
		if result.NoLyric {
			return "", errNoLyrics
		}
		text, translation = result.LRC.Lyric, result.TLyric.Lyric
	case qq:
		var result struct {
			Code, RetCode int
			Lyric, Trans  string
		}
		params := url.Values{"songmid": {c.ID}, "format": {"json"}, "nobase64": {"1"}}
		if err := getJSON(ctx, "https://c.y.qq.com/lyric/fcgi-bin/fcg_query_lyric_new.fcg", params, &result); err != nil {
			return "", err
		}
		if result.Code != 0 || result.RetCode != 0 {
			return "", errNoLyrics
		}
		text, translation = html.UnescapeString(result.Lyric), html.UnescapeString(result.Trans)
	case lrclib, itunes:
		endpoint := "https://lrclib.net/api/get"
		var params url.Values
		if c.Source == lrclib {
			if _, err := strconv.ParseUint(c.ID, 10, 64); err != nil {
				return "", errNoLyrics
			}
			endpoint += "/" + c.ID
		} else {
			params = url.Values{"track_name": {c.Title}, "artist_name": {c.Artist}}
			if c.Duration > 0 {
				params.Set("duration", strconv.Itoa(int(c.Duration.Round(time.Second)/time.Second)))
			}
		}
		var result struct{ SyncedLyrics, PlainLyrics string }
		if err := getJSON(ctx, endpoint, params, &result); err != nil {
			return "", err
		}
		text = result.SyncedLyrics
		if strings.TrimSpace(text) == "" {
			text = result.PlainLyrics
		}
	default:
		return "", errNoLyrics
	}
	if text = strings.TrimSpace(text); text == "" {
		return "", errNoLyrics
	}
	return bilingual(text, translation), nil
}

var timestamp = regexp.MustCompile(`^\[(\d{1,3}):(\d\d)(?:[.:](\d{1,3}))?\]`)

func splitLine(line string) (key, content string) {
	parts := timestamp.FindStringSubmatch(line)
	if parts == nil {
		return "", ""
	}
	key = strings.TrimLeft(parts[1], "0") + ":" + parts[2] + "." + (parts[3] + "000")[:3]
	return key, strings.TrimSpace(line[len(parts[0]):])
}

func bilingual(text, translation string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if translation == "" {
		return text
	}
	translated := make(map[string]string)
	for line := range strings.SplitSeq(translation, "\n") {
		if key, content := splitLine(line); key != "" && content != "" {
			translated[key] = content
		}
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		key, content := splitLine(line)
		if tr := translated[key]; tr != "" && tr != content {
			lines[i] += " / " + tr
		}
	}
	return strings.Join(lines, "\n")
}
