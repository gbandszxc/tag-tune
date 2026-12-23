package update

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

type pages map[string]string

func (p pages) RoundTrip(req *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	path := strings.TrimPrefix(req.URL.Path, releases)
	body, ok := p[path]
	switch {
	case req.URL.Host != "github.com" || !ok:
		w.WriteHeader(http.StatusNotFound)
	case strings.HasPrefix(body, "->"):
		http.Redirect(w, req, releases+body[2:], http.StatusFound)
	default:
		io.WriteString(w, body)
	}
	resp := w.Result()
	resp.Request = req
	return resp, nil
}

func TestCompatibleRelease(t *testing.T) {
	client := &http.Client{Transport: pages{
		"/latest":      "->/tag/v1.12.0",
		"/tag/v1.12.0": "<h1>最新版本</h1>",
		"/expanded_assets/v1.12.0": `
		<a href="/gbandszxc/tag-tune/releases/download/v1.12.0/tagtune-1.12.0-arm64.dmg"></a>
		<a href="/gbandszxc/tag-tune/releases/download/v1.12.0/tagtune-1.12.0-arm64.dmg.sha256"></a>
		<a href="/gbandszxc/tag-tune/releases/download/v1.12.0/tagtune-1.12.0.dmg"></a>
		<a href="/gbandszxc/tag-tune/releases/download/v1.12.0/tagtune-setup-1.12.0-amd64.exe"></a>
		<a href="/gbandszxc/tag-tune/releases/download/v1.12.0/tagtune_1.12.0_amd64.deb"></a>
		<a href="/gbandszxc/tag-tune/releases/download/v1.12.0/tagtune-1.10.0-arm64.dmg"></a>`,
		"": `<section id="release-v1.12.0"></section>
		<section id="release-v1.11.0"><span>Pre-release</span></section>
		<section id="release-v2.0.0-beta.1"></section>
		<section id="release-1.9.1"></section>
		<section id="release-v1.10.0"></section>`,
		"/expanded_assets/v1.10.0": `
		<a href="/gbandszxc/tag-tune/releases/download/v1.10.0/tagtune-1.10.0-arm64.dmg"></a>
		<a href="/gbandszxc/tag-tune/releases/download/v1.10.0/tagtune-setup-1.10.0-arm64.exe"></a>
		<a href="/gbandszxc/tag-tune/releases/download/v1.10.0/tagtune_1.10.0_arm64.deb"></a>`,
	}}
	for _, tc := range []struct{ current, goos, arch, want string }{
		{"1.9.0", "darwin", "arm64", "1.12.0"},
		{"1.9.0", "darwin", "amd64", "1.12.0"},
		{"1.9.0", "windows", "amd64", "1.12.0"},
		{"1.9.0", "linux", "amd64", "1.12.0"},
		{"1.9.0", "windows", "arm64", "1.10.0"},
		{"1.9.0", "linux", "arm64", "1.10.0"},
		{"1.10.0", "windows", "arm64", ""},
		{"1.12.0", "darwin", "arm64", ""},
		{"v1.12.0", "darwin", "arm64", ""},
		{"2.0.0", "darwin", "arm64", ""},
		{"1.9.0", "freebsd", "arm64", ""},
	} {
		got, err := check(t.Context(), client, tc.current, tc.goos, tc.arch)
		if err != nil || got.Version() != tc.want {
			t.Errorf("%+v: %q, %v", tc, got.Version(), err)
		}
	}
}

func TestLiveReleases(t *testing.T) {
	if os.Getenv("TAGTUNE_LIVE") != "1" {
		t.Skip("设置 TAGTUNE_LIVE=1 后检查 GitHub 发布页")
	}
	r, err := Check(t.Context(), "0.0.0")
	if err == ErrNoReleases {
		t.Log(err)
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Log("适用版本", r.Version())
}
