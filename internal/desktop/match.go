package desktop

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"tagtune/internal/editor"
	"tagtune/internal/provider"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const allSources = "全部来源"

func matchQuery(d *editor.Draft) provider.Query {
	q := provider.Query{Title: trackTitle(d), Artist: d.Value("ARTIST"), Album: d.Value("ALBUM"), Duration: d.Original.Duration}
	if d.Value("TITLE") == "" && q.Artist == "" {
		if artist, title, ok := strings.Cut(q.Title, " - "); ok {
			q.Artist = artist
			q.Title = title
		}
	}
	return q
}

func search(ctx context.Context, q provider.Query, source string) ([]provider.Candidate, error) {
	if source == allSources {
		return provider.Search(ctx, q)
	}
	return provider.SearchSources(ctx, q, source)
}

func (a *workspace) matchPanel(panel ui.Element) {
	rows := a.selection.PeekKeys()
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	panel.Label("在线匹配").Style(s.MaxWidth(820), s.Width(820))
	source := ui.NewSignal(allSources)
	working := ui.NewSignal(false)
	msg := ui.NewSignal("仅在开始搜索后联网，音乐文件不会上传。")
	ui.Row().Style(line).Children(func() {
		ui.Text("在线匹配").Style(heading)
		ui.Spacer()
		ui.Select(source, append([]string{allSources}, provider.Sources()...)).Label("音乐来源").Disabled(working)
	})
	if len(rows) > 1 {
		a.batchMatch(ctx, rows, source, working, msg)
		return
	}
	panel.Style(s.Height(524))
	d := rows[0]
	q := matchQuery(d)
	title, artist := ui.NewSignal(q.Title), ui.NewSignal(q.Artist)
	candidates := ui.NewSignalFunc([]*provider.Candidate(nil), nil)
	current := ui.NewSignal[*provider.Candidate](nil)
	find := func() {
		if working.Peek() {
			return
		}
		working.Set(true)
		current.Set(nil)
		candidates.Set(nil)
		msg.Set("正在搜索…")
		q.Title, q.Artist = title.Peek(), artist.Peek()
		go func(query provider.Query, src string) {
			songs, err := search(ctx, query, src)
			a.ctx.Post(func() {
				if ctx.Err() != nil {
					return
				}
				working.Set(false)
				if err != nil {
					msg.Set(err.Error())
					return
				}
				if len(songs) == 0 {
					msg.Set("没有匹配结果，请调整标题或艺术家")
					return
				}
				items := make([]*provider.Candidate, len(songs))
				for i := range songs {
					items[i] = &songs[i]
				}
				candidates.Set(items)
				current.Set(items[0])
				msg.Set(fmt.Sprintf("找到 %d 项，已按匹配度排序。勾选字段后加入草稿。", len(items)))
			})
		}(q, source.Peek())
	}
	ui.Row().Style(line).Children(func() {
		ui.TextInput(title).Placeholder("标题").OnSubmit(find).Label("搜索标题").Disabled(working).Style(grow)
		ui.TextInput(artist).Placeholder("艺术家").OnSubmit(find).Label("搜索艺术家").Disabled(working).Style(grow)
		ui.PrimaryButton("搜索").Disabled(working).OnClick(find)
	})
	ui.Text(msg).Style(oneLine, small).Tooltip(msg)
	rule()
	ui.Row().Style(grow, s.Gap(16)).Children(func() {
		cols := []ui.TableColumn{{Title: "标题", MinWidth: 116}, {Title: "艺术家", MinWidth: 90}, {Title: "来源", Width: 98}, {Title: "匹配", Width: 66, Align: s.End}}
		ui.Show(func() bool { return len(candidates.Get()) == 0 }, func() {
			ui.Column().Style(grow, s.Height(s.Fill), s.Gap(10), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(iconMatch).Style(s.Width(32), s.Height(32), muted)
				ui.Text(func() string {
					if working.Get() {
						return "正在搜索…"
					}
					if title.Get() == "" && artist.Get() == "" {
						return "请输入标题或艺术家"
					}
					return "点击搜索查找匹配曲目"
				}).Style(muted)
			})
		}, func() {
			ui.Table(candidates, func(c *provider.Candidate) *provider.Candidate { return c }, cols, func(c *provider.Candidate, i int) {
				ui.Text([]string{c.Title, c.Artist, c.Source, fmt.Sprintf("%d%%", c.Score)}[i]).Style(oneLine).TooltipTruncated()
			}).RowHeight(32).Select(current).Label("匹配结果").Style(grow, s.Height(s.Fill))
		})
		ui.Column().Style(s.Width(304), s.Height(s.Fill), s.Gap(8)).Children(func() {
			ui.Dynamic(func() {
				c := current.Get()
				if c == nil {
					ui.Text("当前曲目").Style(muted)
					ui.Text(trackTitle(d)).Style(heading)
					ui.Text(d.Value("ARTIST")).Style(muted)
					ui.Spacer()
				} else {
					a.compare(ctx, d, c, working, msg)
				}
			})
			ui.Row().Style(s.Justify(s.End)).Children(func() { ui.Button("取消").OnClick(a.dismiss) })
		})
	})
}

func (a *workspace) compare(ctx context.Context, d *editor.Draft, c *provider.Candidate, working *ui.Signal[bool], msg *ui.Signal[string]) {
	selected, cancel := context.WithCancel(ctx)
	ui.OnCleanup(cancel)
	keys := slices.Sorted(maps.Keys(c.Tags))
	fields := make(map[string]*ui.Signal[bool], len(keys))
	lyrics, cover := ui.NewSignal(false), ui.NewSignal(false)
	art := a.matchArtwork(selected, c, cover, working)
	rule()
	ui.ScrollView().Style(grow, s.Gap(8)).Children(func() {
		ui.Checkbox(lyrics, "获取歌词（含可用的翻译）").Disabled(working)
		for _, key := range keys {
			before, after := d.Value(key), strings.Join(c.Tags[key], "; ")
			if before == after || after == "" {
				continue
			}
			fields[key] = ui.NewSignal(before == "")
			ui.Checkbox(fields[key], fieldName(key)+"  ·  "+after).Disabled(working).Tooltip("当前值：" + shown(before))
		}
	})
	ui.PrimaryButton("应用到草稿").Disabled(func() bool {
		if working.Get() {
			return true
		}
		if lyrics.Get() || cover.Get() {
			return false
		}
		for _, v := range fields {
			if v.Get() {
				return false
			}
		}
		return true
	}).OnClick(func() {
		changes := map[string][]string{}
		for k, v := range fields {
			if v.Peek() {
				changes[k] = c.Tags[k]
			}
		}
		var picture *[]byte
		if cover.Peek() {
			picture = art.Peek()
		}
		apply := func() {
			d.Apply(changes, picture, "")
			a.changed([]*editor.Draft{d}, true)
			a.dismiss()
			a.status.Set("匹配结果已加入草稿，请核对后保存")
		}
		if !lyrics.Peek() {
			apply()
			return
		}
		working.Set(true)
		msg.Set("正在获取歌词…")
		go func() {
			text, err := provider.Lyrics(selected, *c)
			a.ctx.Post(func() {
				if ctx.Err() != nil {
					return
				}
				working.Set(false)
				if selected.Err() != nil {
					msg.Set("已切换匹配结果，请重新选择字段。")
					return
				}
				if err != nil {
					msg.Set(err.Error() + "，可取消勾选后重试")
					return
				}
				if text != "" {
					changes["LYRICS"] = []string{text}
				}
				apply()
			})
		}()
	})
}

func (a *workspace) matchArtwork(ctx context.Context, c *provider.Candidate, use, working *ui.Signal[bool]) *ui.Signal[*[]byte] {
	data := ui.NewSignal[*[]byte](nil)
	preview := ui.NewSignal[*ui.Bitmap](nil)
	failure := ui.NewSignal("")
	load := func() {
		failure.Set("")
		go func() {
			content, err := provider.Cover(ctx, *c)
			var img *ui.Bitmap
			if err == nil && ctx.Err() == nil {
				img, err = thumbnail(content)
			}
			a.ctx.Post(func() {
				if ctx.Err() != nil {
					return
				}
				if err != nil {
					failure.Set(err.Error())
					return
				}
				data.Set(&content)
				preview.Set(img)
			})
		}()
	}
	if c.CoverURL != "" {
		ui.OnCleanup(a.ctx.After(120*time.Millisecond, load))
	}
	ui.Row().Style(line, s.Gap(12), s.NoShrink(true)).Children(func() {
		ui.Box().Style(s.Width(92), s.Height(92), s.Radius(7), s.Overflow(s.Clip), s.Align(s.Center), s.Justify(s.Center), s.Gap(6), s.Background(s.Palette.Text.Alpha(0.07))).Children(func() {
			ui.Dynamic(func() {
				switch {
				case preview.Get() != nil:
					ui.Image(preview.Peek()).Fit(ui.Contain).Style(fill).Label("专辑封面预览")
				case failure.Get() != "":
					ui.Text("封面加载失败").Style(small).Tooltip(failure)
					ui.Button("重试").OnClick(load).Style(s.FontSize(12), s.Padding(4, 8))
				case c.CoverURL == "":
					ui.Icon(iconNote).Style(s.Width(28), s.Height(28), muted)
					ui.Text("暂无封面").Style(small)
				default:
					ui.Text("加载封面…").Style(small)
				}
			})
		})
		ui.Column().Style(grow, s.Gap(5)).Children(func() {
			ui.Text(c.Title).Style(oneLine, s.FontWeight(s.Semibold)).TooltipTruncated()
			ui.Text(cmp.Or(c.Artist, "未知艺术家")).Style(oneLine).TooltipTruncated()
			ui.Text(cmp.Or(c.Album, "未知专辑")+"  ·  "+duration(c.Duration)).Style(small, oneLine).TooltipTruncated()
			ui.Checkbox(use, "使用此封面").Disabled(func() bool { return working.Get() || data.Get() == nil })
		})
	})
	return data
}

type suggestion struct {
	row                     *editor.Draft
	query                   provider.Query
	needsLyrics, needsCover bool
	tags                    map[string][]string
	art                     *[]byte
}

func (a *workspace) batchMatch(ctx context.Context, rows []*editor.Draft, source *ui.Signal[string], working *ui.Signal[bool], msg *ui.Signal[string]) {
	ui.Text(fmt.Sprintf("为 %d 首曲目补全空白字段", len(rows))).Style(s.FontWeight(s.Semibold))
	ui.Text("按标题、艺术家、专辑和时长评分。只使用匹配度达到 85% 的候选，跳过已有值。结果进入草稿，保存前可逐项检查。")
	lyrics, cover := ui.NewSignal(false), ui.NewSignal(false)
	ui.Checkbox(lyrics, "同时获取缺少的歌词").Disabled(working)
	ui.Checkbox(cover, "同时获取缺少的封面").Disabled(working)
	ui.Text(msg).Style(small)
	ui.Row().Style(line).Children(func() {
		ui.Spacer()
		ui.Button("取消").OnClick(a.dismiss)
		ui.PrimaryButton("开始匹配").Disabled(working).OnClick(func() {
			work := make([]suggestion, len(rows))
			for i, d := range rows {
				work[i] = suggestion{row: d, query: matchQuery(d), needsLyrics: lyrics.Peek() && d.Value("LYRICS") == "", needsCover: cover.Peek() && !d.HasCover()}
			}
			working.Set(true)
			go a.fill(ctx, work, source.Peek(), msg)
		})
	})
}

func (a *workspace) fill(ctx context.Context, items []suggestion, source string, msg *ui.Signal[string]) {
	failed := 0
	for i := range items {
		if ctx.Err() != nil {
			return
		}
		a.ctx.Post(func() {
			if ctx.Err() == nil {
				msg.Set(fmt.Sprintf("正在匹配 %d / %d", i+1, len(items)))
			}
		})
		item := &items[i]
		songs, err := search(ctx, item.query, source)
		if err != nil {
			failed++
			continue
		}
		if len(songs) == 0 || songs[0].Score < 85 {
			continue
		}
		c := songs[0]
		item.tags = maps.Clone(c.Tags)
		if item.needsLyrics {
			text, err := provider.Lyrics(ctx, c)
			if err == nil && text != "" {
				item.tags["LYRICS"] = []string{text}
			} else {
				failed++
			}
		}
		if item.needsCover && c.CoverURL != "" {
			b, err := provider.Cover(ctx, c)
			if err == nil {
				_, err = thumbnail(b)
			}
			if err == nil {
				item.art = &b
			} else {
				failed++
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(250 * time.Millisecond):
		}
	}
	a.ctx.Post(func() {
		if ctx.Err() != nil {
			return
		}
		var changed []*editor.Draft
		for _, item := range items {
			maps.DeleteFunc(item.tags, func(key string, _ []string) bool { return item.row.Value(key) != "" })
			if len(item.tags) == 0 && item.art == nil {
				continue
			}
			item.row.Apply(item.tags, item.art, "")
			changed = append(changed, item.row)
		}
		a.changed(changed, true)
		a.dismiss()
		a.status.Set(fmt.Sprintf("已补全 %d / %d 首 · %d 个请求失败", len(changed), len(items), failed))
	})
}
