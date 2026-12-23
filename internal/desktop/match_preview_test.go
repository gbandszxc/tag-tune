package desktop

import (
	"bytes"
	"context"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"tagtune/internal/audio"

	"github.com/egoist/mygo/ui"
)

type previewTransport struct {
	cover         []byte
	first, second atomic.Int32
	canceled      atomic.Bool
	failOnce      bool
}

func (p *previewTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	var body []byte
	switch req.URL.Host + req.URL.Path {
	case "music.163.com/api/cloudsearch/pc":
		body = []byte(`{"code":200,"result":{"songs":[
			{"id":1,"name":"新曲","ar":[{"name":"Mira"}],"al":{"name":"晨光","picUrl":"https://p1.music.126.net/first.png"},"dt":1000},
			{"id":2,"name":"新曲 (Live)","ar":[{"name":"Mira"}],"al":{"name":"海边现场","picUrl":"https://p1.music.126.net/live.png"},"dt":215000},
			{"id":3,"name":"未发行版本","ar":[{"name":"Mira"}],"dt":195000}
		]}}`)
	case "p1.music.126.net/first.png":
		attempt := p.first.Add(1)
		if !p.failOnce {
			<-req.Context().Done()
			p.canceled.Store(req.Context().Err() == context.Canceled)
			return nil, req.Context().Err()
		}
		body = p.cover
		if attempt == 1 {
			body = []byte("invalid png")
		}
	case "p1.music.126.net/live.png":
		p.second.Add(1)
		body = p.cover
	case "lrclib.net/api/v2/search":
		body = []byte("[]")
	default:
		body = []byte("{}")
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(body))}, nil
}

func openMatchPreview(t *testing.T, transport *previewTransport) (*workspace, *ui.Tester) {
	t.Helper()
	var data bytes.Buffer
	if err := png.Encode(&data, mark.Image(512, 512, color.Black)); err != nil {
		t.Fatal(err)
	}
	transport.cover = data.Bytes()
	original := http.DefaultTransport
	http.DefaultTransport = transport
	t.Cleanup(func() { http.DefaultTransport = original })

	a, tt := tester(t)
	path, initial := sample(t)
	t.Cleanup(func() {
		if b, err := os.ReadFile(path); err != nil || !bytes.Equal(b, initial) {
			t.Error("应用草稿改动了原件", err)
		}
	})
	track, err := audio.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	a.add([]audio.Track{track})
	tt.Frame()
	click(t, tt, "在线匹配")
	click(t, tt, "搜索")
	until(t, tt, func() bool { return tt.HasText("匹配结果") })
	tt.Advance(200 * time.Millisecond)
	return a, tt
}

func TestMatchCoverPreview(t *testing.T) {
	transport := &previewTransport{}
	a, tt := openMatchPreview(t, transport)
	d := a.files.Peek()[0]
	until(t, tt, func() bool { return transport.first.Load() > 0 })
	if transport.second.Load() != 0 {
		t.Fatal("预先下载了未选择的封面")
	}

	click(t, tt, "未发行版本")
	until(t, tt, func() bool { return transport.canceled.Load() && tt.HasText("暂无封面") })
	if tt.HasText("专辑封面预览") {
		t.Fatal("无封面候选仍在显示旧图")
	}
	click(t, tt, "新曲 (Live)")
	tt.Advance(200 * time.Millisecond)
	until(t, tt, func() bool { return tt.HasText("专辑封面预览") })
	if box, ok := tt.Find("专辑封面预览"); !ok || box.W <= 0 || box.H <= 0 {
		t.Fatalf("预览图没有显示区域 %+v", box)
	}
	if d.Dirty() || a.dirty.PeekLen() != 0 || tt.Checked("使用此封面") {
		t.Fatal("预览封面不应选中或修改草稿")
	}
	if _, err := d.Original.Cover(); err != nil {
		t.Fatal("预览改动了原件", err)
	}
	if dir := os.Getenv("TAGTUNE_PREVIEWS"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		snap := func(name string) {
			tt.Advance(350 * time.Millisecond)
			f, err := os.Create(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
		}
		snap("match-cover.png")
		tt.SetDark(true)
		tt.Resize(920, 620)
		snap("match-cover-small.png")
	}

	click(t, tt, "使用此封面")
	click(t, tt, "应用到草稿")
	until(t, tt, func() bool { return a.modal.Peek() == "" })
	if d.Cover == nil || !bytes.Equal(*d.Cover, transport.cover) || d.Value("ALBUM") != "海边现场" {
		t.Fatal("未应用当前候选的封面原图和标签")
	}
	if transport.first.Load() != 1 || transport.second.Load() != 1 {
		t.Fatalf("重复下载封面 %d / %d", transport.first.Load(), transport.second.Load())
	}
	if u := tt.Untracked(); len(u) != 0 {
		t.Errorf("未跟踪的信号读取 %v", u)
	}
}

func TestMatchCoverPreviewRetry(t *testing.T) {
	transport := &previewTransport{failOnce: true}
	a, tt := openMatchPreview(t, transport)
	d := a.files.Peek()[0]
	until(t, tt, func() bool { return tt.HasText("封面加载失败") })
	if d.Dirty() || tt.HasText("专辑封面预览") {
		t.Fatal("封面加载失败时显示了预览或修改了草稿")
	}
	click(t, tt, "重试")
	until(t, tt, func() bool { return tt.HasText("专辑封面预览") })
	if tt.HasText("封面加载失败") || tt.Checked("使用此封面") {
		t.Fatal("重试后仍显示错误或自动勾选了封面")
	}
	click(t, tt, "应用到草稿")
	until(t, tt, func() bool { return a.modal.Peek() == "" })
	if d.Value("ALBUM") != "晨光" || d.Cover != nil || d.HasCover() {
		t.Fatal("未勾选封面时应仅应用标签", d.Diff())
	}
	if transport.first.Load() != 2 || transport.second.Load() != 0 {
		t.Fatal("封面重试发出了额外请求")
	}
}
