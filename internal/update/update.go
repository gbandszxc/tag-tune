package update

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

const (
	repository = "/gbandszxc/tag-tune"
	SourceURL  = "https://github.com" + repository
	releases   = repository + "/releases"
	maxPage    = 4 << 20
)

var (
	ErrNoReleases = errors.New("GitHub 暂无正式发布版本")
	errNetwork    = errors.New("无法访问 GitHub，请稍后重试")
	errPage       = errors.New("无法识别 GitHub 发布信息")
)

type Release struct {
	tag     string
	version [3]int
}

func (r Release) Version() string { return strings.TrimPrefix(r.tag, "v") }
func (r Release) URL() string     { return SourceURL + "/releases/tag/" + r.tag }

func parse(tag string) (Release, bool) {
	r := Release{tag: tag}
	parts := strings.Split(r.Version(), ".")
	if len(parts) != len(r.version) {
		return Release{}, false
	}
	for i, part := range parts {
		n, err := strconv.ParseUint(part, 10, 31)
		if err != nil || strconv.Itoa(int(n)) != part {
			return Release{}, false
		}
		r.version[i] = int(n)
	}
	return r, true
}

func Check(ctx context.Context, current string) (Release, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	client := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 4 || req.URL.Scheme != "https" || req.URL.Host != "github.com" ||
			(req.URL.Path != releases && !strings.HasPrefix(req.URL.Path, releases+"/tag/")) {
			return errPage
		}
		return nil
	}}
	return check(ctx, client, current, runtime.GOOS, runtime.GOARCH)
}

func check(ctx context.Context, client *http.Client, current, goos, arch string) (Release, error) {
	local, ok := parse(current)
	if !ok {
		return Release{}, errors.New("无法识别当前版本号")
	}
	page, path, err := fetch(ctx, client, releases+"/latest")
	if err != nil {
		return Release{}, err
	}
	latest, redirected := strings.CutPrefix(path, releases+"/tag/")
	if redirected {
		if r, valid := parse(latest); valid {
			if slices.Compare(r.version[:], local.version[:]) <= 0 {
				return Release{}, nil
			}
			match, err := r.supports(ctx, client, goos, arch)
			if err != nil {
				return Release{}, err
			}
			if match {
				return r, nil
			}
		}
		page, _, err = fetch(ctx, client, releases)
		if err != nil {
			return Release{}, err
		}
	}
	candidates, err := stableReleases(page)
	if err != nil {
		return Release{}, err
	}
	for _, r := range candidates {
		if r.tag == latest || slices.Compare(r.version[:], local.version[:]) <= 0 {
			continue
		}
		match, err := r.supports(ctx, client, goos, arch)
		if err != nil {
			return Release{}, err
		}
		if match {
			return r, nil
		}
	}
	return Release{}, nil
}

func assetNames(version, goos, arch string) []string {
	switch goos {
	case "darwin":
		switch arch {
		case "arm64":
			return []string{"tagtune-" + version + "-arm64.dmg", "tagtune-" + version + ".dmg"}
		case "amd64":
			return []string{"tagtune-" + version + ".dmg"}
		}
	case "windows":
		if arch == "amd64" || arch == "arm64" {
			return []string{"tagtune-setup-" + version + "-" + arch + ".exe"}
		}
	case "linux":
		if arch == "amd64" || arch == "arm64" {
			return []string{"tagtune_" + version + "_" + arch + ".deb"}
		}
	}
	return nil
}

func fetch(ctx context.Context, client *http.Client, path string) (*html.Node, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://github.com"+path, nil)
	if err != nil {
		return nil, "", errPage
	}
	req.Header.Set("Accept", "text/html")
	req.Header.Set("Accept-Language", "en")
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", errNetwork
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", errNetwork
	}
	finalPath := resp.Request.URL.Path
	if path == releases+"/latest" && strings.HasPrefix(finalPath, releases+"/tag/") {
		return nil, finalPath, nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxPage+1))
	if err != nil {
		return nil, "", errNetwork
	}
	if len(body) > maxPage {
		return nil, "", errPage
	}
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, "", errPage
	}
	return doc, finalPath, nil
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func stableReleases(page *html.Node) ([]Release, error) {
	var found []Release
	recognized := false
	for n := range page.Descendants() {
		if n.Type == html.TextNode && n.Parent.Data == "h2" && strings.Contains(n.Data, "any releases here") {
			return nil, ErrNoReleases
		}
		if n.Type != html.ElementNode || n.Data != "section" {
			continue
		}
		tag, ok := strings.CutPrefix(attr(n, "id"), "release-")
		if !ok {
			continue
		}
		recognized = true
		r, valid := parse(tag)
		if !valid {
			continue
		}
		stable := true
		for child := range n.Descendants() {
			if child.Type == html.TextNode && strings.TrimSpace(child.Data) == "Pre-release" {
				stable = false
				break
			}
		}
		if stable {
			found = append(found, r)
		}
	}
	if !recognized {
		return nil, errPage
	}
	slices.SortFunc(found, func(a, b Release) int { return slices.Compare(b.version[:], a.version[:]) })
	return found, nil
}

func (r Release) supports(ctx context.Context, client *http.Client, goos, arch string) (bool, error) {
	names := assetNames(r.Version(), goos, arch)
	if len(names) == 0 {
		return false, nil
	}
	assets, _, err := fetch(ctx, client, releases+"/expanded_assets/"+r.tag)
	if err != nil {
		return false, err
	}
	recognized := false
	for n := range assets.Descendants() {
		if n.Type != html.ElementNode || n.Data != "a" {
			continue
		}
		path := strings.TrimPrefix(attr(n, "href"), "https://github.com")
		for _, name := range names {
			if path == releases+"/download/"+r.tag+"/"+name {
				return true, nil
			}
		}
		if strings.HasPrefix(path, releases+"/download/"+r.tag+"/") || strings.HasPrefix(path, repository+"/archive/") {
			recognized = true
		}
	}
	if !recognized {
		return false, errPage
	}
	return false, nil
}
