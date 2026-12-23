package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

var userAgent = "TagTune/0.1.2 (macOS desktop metadata editor)"

var client = &http.Client{
	Timeout:       8 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

type quota struct {
	mu        sync.Mutex
	perMinute int
	sent      []time.Time
	retryAt   time.Time
}

func (q *quota) allow(now time.Time) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if now.Before(q.retryAt) {
		return false
	}
	if q.perMinute == 0 {
		return true
	}
	for len(q.sent) > 0 && now.Sub(q.sent[0]) >= time.Minute {
		q.sent = q.sent[1:]
	}
	if len(q.sent) >= q.perMinute {
		return false
	}
	q.sent = append(q.sent, now)
	return true
}

func (q *quota) pause(retryAfter string) {
	until, err := http.ParseTime(retryAfter)
	if err != nil {
		seconds, err := strconv.ParseUint(retryAfter, 10, 32)
		if err != nil {
			seconds = 60
		}
		until = time.Now().Add(time.Duration(seconds) * time.Second)
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if until.After(q.retryAt) {
		q.retryAt = until
	}
}

var limits = map[string]*quota{
	"music.163.com":    {},
	"c.y.qq.com":       {},
	"itunes.apple.com": {perMinute: 20},
	"lrclib.net":       {perMinute: 85},
}

func get(ctx context.Context, endpoint string, limit int64) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	host := req.URL.Hostname()
	q := limits[host]
	if q != nil && !q.allow(time.Now()) {
		return nil, errors.New("请求过于频繁，请稍后重试")
	}
	req.Header.Set("User-Agent", userAgent)
	switch host {
	case "c.y.qq.com":
		req.Header.Set("Referer", "https://y.qq.com/")
	case "music.163.com":
		req.Header.Set("Referer", "https://music.163.com/")
	}
	res, err := client.Do(req)
	if err != nil {
		var u *url.Error
		if errors.As(err, &u) {
			err = u.Err
		}
		return nil, fmt.Errorf("连接失败 %w", err)
	}
	defer res.Body.Close()
	if q != nil && (res.StatusCode == http.StatusTooManyRequests || res.StatusCode == http.StatusServiceUnavailable && res.Header.Get("Retry-After") != "") {
		q.pause(res.Header.Get("Retry-After"))
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("返回数据过大")
	}
	return data, nil
}

func getJSON(ctx context.Context, endpoint string, params url.Values, out any) error {
	if len(params) > 0 {
		endpoint += "?" + params.Encode()
	}
	data, err := get(ctx, endpoint, 2<<20)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("音乐源响应格式异常 %w", err)
	}
	return nil
}

func validCover(source, raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	switch source {
	case netease:
		return strings.HasSuffix(u.Host, ".music.126.net")
	case qq:
		return u.Host == "y.qq.com" && strings.HasPrefix(u.Path, "/music/photo_new/")
	default:
		return false
	}
}

func Cover(ctx context.Context, c Candidate) ([]byte, error) {
	if !validCover(c.Source, c.CoverURL) {
		return nil, errors.New("此来源没有可用封面")
	}
	data, err := get(ctx, c.CoverURL, 16<<20)
	if err != nil {
		return nil, err
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") {
		return nil, errors.New("封面不是有效的 JPEG 或 PNG")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 8192 || cfg.Height > 8192 || cfg.Width*cfg.Height > 25_000_000 {
		return nil, errors.New("封面尺寸异常")
	}
	if _, _, err := image.Decode(bytes.NewReader(data)); err != nil {
		return nil, errors.New("封面文件损坏")
	}
	return data, nil
}
