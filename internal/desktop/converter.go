package desktop

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"tagtune/internal/editor"
	"tagtune/internal/lyrics"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type lyricConverter struct {
	app           *workspace
	rows          []*editor.Draft
	source        *ui.Signal[*lyricSource]
	original      *lyricSource
	draft         *lyricSource
	working, over *ui.Signal[bool]
	message       *ui.Signal[string]
}

func (a *workspace) openConverter() {
	if !a.busy() {
		a.modal.Set("converter")
	}
}

func (a *workspace) converterPanel(panel ui.Element) {
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	c := &lyricConverter{
		app: a, rows: a.selection.PeekKeys(),
		working: ui.NewSignal(false), over: ui.NewSignal(false),
	}
	var message string
	format := ui.NewSignal(0)
	if len(c.rows) == 1 {
		d := c.rows[0]
		fromTrack := func(text string) *lyricSource {
			if strings.TrimSpace(text) == "" {
				return nil
			}
			doc, err := lyrics.Embedded(text, d.Original.Duration)
			if err != nil {
				message = err.Error()
				return nil
			}
			return &lyricSource{name: d.Name(), doc: doc}
		}
		c.original = fromTrack(strings.Join(d.Original.Tags["LYRICS"], "; "))
		if _, edited := d.Changes["LYRICS"]; edited {
			c.draft = fromTrack(d.Value("LYRICS"))
		}
	}
	c.source = ui.NewSignal(cmp.Or(c.draft, c.original))
	c.message = ui.NewSignal(message)
	panel.Label("歌词与字幕转换").Style(s.Width(660), s.MaxWidth(660), s.Height(492)).
		OnFileDragOver(c.over.Set).OnFileDrop(func(paths []string) {
		if len(paths) == 1 {
			c.open(ctx, paths[0])
		} else {
			c.message.Set("请一次拖入一个歌词或字幕文件")
		}
	})
	ui.Row().Style(line).Children(func() {
		ui.Text("歌词与字幕转换").Style(heading)
		ui.Spacer()
		ui.Dynamic(func() {
			selected := c.source.Get()
			for _, option := range []struct {
				label string
				file  *lyricSource
			}{{"使用内嵌歌词", c.original}, {"使用歌词草稿", c.draft}} {
				if option.file != nil && selected != option.file {
					ui.Button(option.label).Disabled(c.working).OnClick(func() {
						c.message.Set("")
						c.source.Set(option.file)
					})
				}
			}
		})
		ui.Button("打开文件…").Disabled(c.working).OnClick(func() { c.open(ctx, "") })
	})
	ui.Text(func() string {
		file := c.source.Get()
		switch {
		case file == nil:
			return "打开或拖入一个歌词或字幕文件，可单独转换并导出。"
		case file.external:
			return "外置文件  ·  " + file.name
		case file == c.draft:
			return "歌词草稿  ·  " + file.name
		default:
			return "内嵌歌词  ·  " + file.name
		}
	}).Style(oneLine, muted).TooltipTruncated()
	ui.Segmented(format, lyricFormats...).FillEqually().Label("导出格式").Disabled(c.working)
	ui.Watch(format.Get, func(_, _ int) { c.message.Set("") })
	ui.Dynamic(func() {
		c.output(ctx, c.source.Get(), strings.ToLower(lyricFormats[format.Get()]))
	})
}

func (c *lyricConverter) open(ctx context.Context, path string) {
	if c.working.Peek() {
		return
	}
	c.message.Set("")
	c.working.Set(true)
	go func() {
		file, err := c.app.readLyrics(path)
		c.app.ctx.Post(func() {
			if ctx.Err() != nil {
				return
			}
			c.working.Set(false)
			if err != nil {
				c.message.Set("打开失败 · " + err.Error())
			} else if file != nil {
				c.source.Set(file)
			}
		})
	}()
}

func (c *lyricConverter) output(parent context.Context, file *lyricSource, ext string) {
	ctx, cancel := context.WithCancel(parent)
	ui.OnCleanup(cancel)
	result := ui.NewSignal("")
	failure := ui.NewSignal("")
	name := ""
	if file != nil {
		name = strings.TrimSuffix(file.name, filepath.Ext(file.name)) + "." + ext
		go func() {
			content, err := file.doc.Render(ext)
			c.app.ctx.Post(func() {
				if ctx.Err() != nil {
					return
				}
				if err != nil {
					failure.Set(err.Error())
				} else {
					result.Set(content)
				}
			})
		}()
	}
	ui.Column().Style(grow, s.Width(s.Fill), s.Dynamic(func() s.Attr {
		if c.over.Get() {
			return s.Of(s.BorderWidth(2), s.BorderColor(s.Palette.Accent), s.Radius(6))
		}
		return s.Of()
	})).Children(func() {
		ui.Dynamic(func() {
			if text := result.Get(); text != "" {
				preview := ui.NewSignal(lyricPreview(text))
				ui.TextArea(preview).ReadOnly(true).Label("转换预览").Style(grow, s.Width(s.Fill))
				return
			}
			problem := failure.Get()
			ui.Column().Style(grow, s.Align(s.Center), s.Justify(s.Center), s.Gap(10), panelTone, s.Radius(6)).Children(func() {
				switch {
				case file == nil:
					ui.Icon(iconFile).Style(s.Width(32), s.Height(32), muted)
					ui.Text("拖入歌词或字幕文件").Style(s.FontWeight(s.Medium))
					ui.Text("或在曲目表中单选一首有歌词的曲目后打开此工具").Style(small)
				case problem != "":
					ui.Text(problem).Style(s.TextColor(s.Palette.Danger))
				default:
					ui.Text("正在转换…").Style(muted)
				}
			})
		})
	})
	ui.Dynamic(func() {
		if err := c.message.Get(); err != "" {
			ui.Text(err).Style(oneLine, s.TextColor(s.Palette.Danger)).TooltipTruncated()
		} else if file != nil {
			ui.Row().Style(line).Children(func() {
				ui.Text(name).Style(grow, small, oneLine).TooltipTruncated()
				ui.Text(func() string {
					if len(result.Get()) > previewBytes {
						return "预览已截取，导出完整内容"
					}
					return "UTF-8"
				}).Style(small)
			})
		}
	})
	disabled := func() bool { return c.working.Get() || result.Get() == "" }
	ui.Row().Style(line).Children(func() {
		if file != nil && file.external && ext == "lrc" && len(c.rows) > 0 {
			ui.Button("应用到草稿").Disabled(disabled).OnClick(func() {
				if !c.app.sameSelection(c.rows) {
					c.message.Set("所选曲目已变化，请重新打开转换工具")
					return
				}
				c.app.dismiss()
				c.app.tab.Set(1)
				c.app.applyLyrics(c.rows, result.Peek())
			})
			ui.Text(fmt.Sprintf("已选 %d 首", len(c.rows))).Style(small)
		}
		ui.Spacer()
		ui.Button("取消").Disabled(c.working).OnClick(c.app.dismiss)
		ui.PrimaryButton("导出文件…").Disabled(disabled).OnClick(func() {
			c.export(ctx, name, ext, result.Peek())
		})
	})
}

func (c *lyricConverter) export(ctx context.Context, name, ext, content string) {
	c.message.Set("")
	c.working.Set(true)
	go func() {
		path, err := c.app.exportLyrics(ctx, name, ext, content)
		c.app.ctx.Post(func() {
			if ctx.Err() != nil {
				return
			}
			c.working.Set(false)
			if err != nil {
				c.message.Set("导出失败 · " + err.Error())
			} else if path != "" {
				c.app.dismiss()
				c.app.status.Set("已导出 " + filepath.Base(path))
			}
		})
	}()
}

const previewBytes = 64 << 10

func lyricPreview(text string) string {
	if len(text) <= previewBytes {
		return text
	}
	n := previewBytes
	for !utf8.RuneStart(text[n]) {
		n--
	}
	return text[:n]
}

func (a *workspace) exportLyrics(ctx context.Context, name, ext, content string) (string, error) {
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent: a.window, Title: "导出歌词或字幕", DefaultPath: name,
		Filters: []mygo.FileFilter{{Name: strings.ToUpper(ext), Extensions: []string{ext}}},
	})
	if err != nil || path == "" || ctx.Err() != nil {
		return "", err
	}
	if filepath.Ext(path) == "" {
		path += "." + ext
	} else if !strings.EqualFold(filepath.Ext(path), "."+ext) {
		return "", errors.New("请选择扩展名为 ." + ext + " 的文件名")
	}
	return path, saveLyricsFile(path, content)
}
