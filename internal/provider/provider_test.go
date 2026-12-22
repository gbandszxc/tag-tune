package provider

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func useTransport(t *testing.T, transport testTransport) {
	t.Helper()
	old := client.Transport
	originalLimits := limits
	limits = make(map[string]*quota)
	for host, q := range originalLimits {
		limits[host] = &quota{perMinute: q.perMinute}
	}
	client.Transport = transport
	t.Cleanup(func() {
		client.Transport = old
		limits = originalLimits
	})
}

func response(status int, body string) (*http.Response, error) {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestSearch(t *testing.T) {
	q := Query{Title: "流星 + 雨", Artist: "甲 / 乙", Album: "星空", Duration: 213 * time.Second}
	var count atomic.Int32
	useTransport(t, func(req *http.Request) (*http.Response, error) {
		count.Add(1)
		if req.URL.Scheme != "https" || !strings.Contains(req.UserAgent(), "TagTune") {
			t.Errorf("错误请求 %v", req)
		}
		params := req.URL.Query()
		var key, body string
		switch req.URL.Host {
		case "music.163.com":
			key = "s"
			body = `{"code":200,"result":{"songs":[{"name":"流星 + 雨","id":1,"ar":[{"name":"甲"},{"name":"乙"}],"al":{"name":"星空","picUrl":"http://p2.music.126.net/a.jpg"},"dt":213100,"cd":"01","no":3,"publishTime":1681228800000},{"name":"重复","id":1},{"name":"缺失 ID"}]}}`
		case "c.y.qq.com":
			key = "w"
			body = `{"code":0,"data":{"song":{"list":[{"songmid":"123a","songname":"流星 + 雨 (Live)","albummid":"002a","albumname":"星空","singer":[{"name":"甲"},{"name":"乙"}],"interval":213}]}}}`
		case "itunes.apple.com":
			if params.Get("country") != "CN" {
				t.Error("选区不匹配")
			}
			key = "term"
			body = `{"results":[{"trackId":3,"trackName":"流星 + 雨","artistName":"甲 / 乙","collectionName":"星空","releaseDate":"2023-04-12T12:00:00Z","primaryGenreName":"Pop","trackTimeMillis":213100,"trackNumber":1,"discNumber":2}]}`
		case "lrclib.net":
			key = "q"
			body = `[{"id":4,"trackName":"流星 + 雨","artistName":"其他人","duration":213.5,"hasPlainLyrics":true},{"id":5,"trackName":"纯音乐","instrumental":true}]`
		default:
			t.Errorf("未知主机 %s", req.URL.Host)
		}
		if params.Get(key) != q.Title+" "+q.Artist {
			t.Errorf("关键词未正确编码 %q", params.Get(key))
		}
		return response(200, body)
	})
	songs, err := Search(t.Context(), q)
	if err != nil || len(songs) != 4 || count.Load() != 4 {
		t.Fatalf("候选数 %d，请求数 %d，错误 %v", len(songs), count.Load(), err)
	}
	for i, source := range []string{netease, itunes, lrclib, qq} {
		if songs[i].Source != source {
			t.Fatalf("候选顺序有误 %+v", songs)
		}
	}
	if songs[0].CoverURL != "https://p2.music.126.net/a.jpg" || songs[0].Score != 100 || songs[1].Score != 100 || songs[2].Score >= 85 || songs[3].Score >= 50 {
		t.Errorf("候选数据有误 %+v", songs)
	}
	want := map[string][]string{"TITLE": {"流星 + 雨"}, "ALBUM": {"星空"}, "ARTIST": {"甲", "乙"}, "TRACKNUMBER": {"3"}, "DISCNUMBER": {"1"}, "DATE": {"2023-04-12"}}
	if !reflect.DeepEqual(songs[0].Tags, want) {
		t.Errorf("标签有误 %+v", songs[0].Tags)
	}
	if songs[1].Tags["GENRE"][0] != "Pop" || songs[1].Tags["DISCNUMBER"][0] != "2" || songs[1].Tags["DATE"][0] != "2023-04-12" {
		t.Errorf("iTunes 标签有误 %+v", songs[1].Tags)
	}
}

func TestScore(t *testing.T) {
	q := Query{Title: "ＡＢＣ！", Artist: "乐队", Duration: 210 * time.Second}
	c := Candidate{Title: "abc", Artist: "乐队", Duration: 211 * time.Second}
	if score(q, c) != 100 {
		t.Error("全角字母或标点影响匹配")
	}
	for _, suffix := range []string{" (Live)", " (Instrumental)", " (TV Size)", " [off vocal]", " - REMIX", " (翻唱)", " (Remastered)"} {
		other := c
		other.Title += suffix
		if score(q, other) >= 50 {
			t.Errorf("未区分版本 %s", suffix)
		}
	}
	if score(Query{Title: "ABC"}, c) >= 85 {
		t.Error("仅凭标题不应自动补全")
	}
	c.Duration = 151 * time.Second
	if score(q, c) >= 85 {
		t.Error("未识别时长差异")
	}
}

func TestSearchFallback(t *testing.T) {
	var calls atomic.Int32
	useTransport(t, func(req *http.Request) (*http.Response, error) {
		calls.Add(1)
		if req.URL.Host == "music.163.com" {
			return response(200, `{"code":200,"result":{"songs":[{"name":"流星","id":1}]}}`)
		}
		return response(503, "不可用")
	})
	q := Query{Title: "流星"}
	songs, err := SearchSources(t.Context(), q, qq, qq, netease)
	if err != nil || len(songs) != 1 || calls.Load() != 2 {
		t.Fatalf("单源故障 %v %v %d", err, songs, calls.Load())
	}
	if _, err = SearchSources(t.Context(), q, qq); err == nil || !strings.Contains(err.Error(), "503") {
		t.Errorf("未报告错误 %v", err)
	}
}

func TestSearchCancellation(t *testing.T) {
	var calls atomic.Int32
	entered := make(chan struct{}, 2)
	useTransport(t, func(req *http.Request) (*http.Response, error) {
		calls.Add(1)
		entered <- struct{}{}
		<-req.Context().Done()
		return nil, req.Context().Err()
	})
	if _, err := Search(t.Context(), Query{}); err == nil {
		t.Fatal("应拒绝空查询")
	}
	if _, err := SearchSources(t.Context(), Query{Title: "x"}, qq, "other"); err == nil || calls.Load() != 0 {
		t.Fatal("无效音乐源不应触发网络请求")
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	go func() {
		for range 2 {
			select {
			case <-entered:
			case <-ctx.Done():
				return
			}
		}
		cancel()
	}()
	_, err := SearchSources(ctx, Query{Title: "x"}, qq, netease)
	if !errors.Is(err, context.Canceled) || calls.Load() != 2 {
		t.Errorf("并行取消失败 %v", err)
	}
}

func TestLyrics(t *testing.T) {
	useTransport(t, func(req *http.Request) (*http.Response, error) {
		switch req.URL.Host {
		case "music.163.com":
			return response(200, `{"code":200,"lrc":{"lyric":"[00:01.500]A\r\n[00:02.11]B"},"tlyric":{"lyric":"[0:01.5]甲\n[00:02.110]B\n[00:05.0]丙"}}`)
		case "c.y.qq.com":
			return response(200, `{"code":0,"lyric":"A &amp; B"}`)
		case "lrclib.net":
			if req.URL.Path == "/api/get/1" {
				return response(200, `{"syncedLyrics":"[00:01]A","plainLyrics":"A"}`)
			}
			if req.URL.Query().Get("track_name") == "测试" {
				return response(200, `{"plainLyrics":"B"}`)
			}
		}
		return response(404, "")
	})
	for source, want := range map[string]string{netease: "[00:01.500]A / 甲\n[00:02.11]B", qq: "A & B", lrclib: "[00:01]A", itunes: "B"} {
		got, err := Lyrics(t.Context(), Candidate{Source: source, ID: "1", Title: "测试"})
		if err != nil || got != want {
			t.Errorf("%s 歌词 %q %v", source, got, err)
		}
	}
}

func TestCover(t *testing.T) {
	var calls atomic.Int32
	var img bytes.Buffer
	if err := png.Encode(&img, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	useTransport(t, func(req *http.Request) (*http.Response, error) {
		calls.Add(1)
		switch req.URL.Path {
		case "/valid.png":
			return response(200, img.String())
		case "/redirect":
			r, _ := response(302, "")
			r.Header = http.Header{"Location": {"https://localhost/"}}
			return r, nil
		}
		return response(200, "<html>not an image</html>")
	})
	for _, raw := range []string{"http://p1.music.126.net/a", "https://127.0.0.1", "https://p1.music.126.net@example.org/", "https://p1.music.126.net:8443/", "https://p1.music.126.net.attacker.example/"} {
		if _, err := Cover(t.Context(), Candidate{Source: netease, CoverURL: raw}); err == nil || calls.Load() != 0 {
			t.Errorf("未拒绝地址 %s", raw)
		}
	}
	c := Candidate{Source: netease, CoverURL: "https://p1.music.126.net/valid.png"}
	data, err := Cover(t.Context(), c)
	if err != nil || !bytes.Equal(data, img.Bytes()) {
		t.Errorf("合法封面 %v", err)
	}
	for _, path := range []string{"redirect", "invalid.png"} {
		c.CoverURL = "https://p1.music.126.net/" + path
		if _, err := Cover(t.Context(), c); err == nil {
			t.Error("未拒绝错误数据")
		}
	}
	if calls.Load() != 3 {
		t.Errorf("请求数 %d", calls.Load())
	}
	if _, err := get(t.Context(), c.CoverURL, 4); err == nil {
		t.Error("未限制响应大小")
	}
}

func TestQuota(t *testing.T) {
	q := quota{perMinute: 2}
	now := time.Now()
	if !q.allow(now) || !q.allow(now) || q.allow(now) || !q.allow(now.Add(time.Minute)) {
		t.Error("限流失效")
	}
}

func TestRetryAfter(t *testing.T) {
	var calls atomic.Int32
	useTransport(t, func(req *http.Request) (*http.Response, error) {
		calls.Add(1)
		r, _ := response(http.StatusTooManyRequests, "")
		r.Header = http.Header{"Retry-After": {"60"}}
		return r, nil
	})
	for range 2 {
		if _, err := SearchSources(t.Context(), Query{Title: "流星"}, lrclib); err == nil {
			t.Fatal("应返回音乐源限流错误")
		}
	}
	if calls.Load() != 1 {
		t.Error("未遵守服务器指定的重试时间")
	}
}
