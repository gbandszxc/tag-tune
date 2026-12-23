package desktop

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"tagtune/internal/editor"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *workspace) artwork(rows []*editor.Draft) {
	preview := ui.NewSignal[*ui.Bitmap](nil)
	data := ui.NewSignalFunc([]byte(nil), nil)
	var details string
	switch len(rows) {
	case 0:
		details = "选择曲目后可编辑"
	case 1:
		d := rows[0]
		t := d.Original
		details = fmt.Sprintf("%s  ·  %g kHz  ·  %s", cellValue(d, "FORMAT"), float64(t.SampleRate)/1000, duration(t.Duration))
		if d.HasCover() {
			alive := true
			ui.OnCleanup(func() { alive = false })
			a.ctx.After(40*time.Millisecond, func() {
				if !alive {
					return
				}
				go func(cover *[]byte) {
					var b []byte
					var err error
					if cover != nil {
						b = *cover
					} else {
						b, err = t.Cover()
					}
					var img *ui.Bitmap
					if err == nil {
						img, err = thumbnail(b)
					}
					a.ctx.Post(func() {
						if !alive {
							return
						}
						if err != nil {
							a.status.Set("无法预览封面 · " + err.Error())
							return
						}
						data.Set(b)
						preview.Set(img)
					})
				}(d.Cover)
			})
		}
	default:
		details = "更改会应用到所有所选曲目"
	}
	ui.Row().Style(line, s.Padding(16, 14), s.Gap(13), s.NoShrink(true)).Children(func() {
		ui.Box().Style(s.Width(96), s.Height(96), s.Radius(9), s.Overflow(s.Clip), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Text.Alpha(0.07))).
			Tooltip("可将本地图片拖到这里").OnFileDrop(func(paths []string) {
			a.dropCover(rows, paths)
		}).Children(func() {
			ui.Show(func() bool { return preview.Get() != nil }, func() {
				ui.Image(preview.Peek()).Fit(ui.Cover).Style(fill)
			}, func() { ui.Icon(iconNote).Style(s.Width(37), s.Height(37), muted) })
		})
		ui.Column().Style(grow, s.Gap(6)).Children(func() {
			ui.Text(func() string {
				a.revision.Get()
				switch len(rows) {
				case 0:
					return "未选择曲目"
				case 1:
					return trackTitle(rows[0])
				default:
					return fmt.Sprintf("已选择 %d 首", len(rows))
				}
			}).Style(heading, oneLine).TooltipTruncated()
			ui.Text(details).Style(small, oneLine).TooltipTruncated()
			ui.Row().Style(line, s.Gap(6)).Children(func() {
				ui.Button("选择封面").Disabled(a.noSelection).OnClick(func() { a.chooseCover(rows) }).Style(s.FontSize(12), s.Padding(5, 8))
				ui.MenuButton("更多", func(m *ui.Menu) {
					m.Item("导出原尺寸图片…").Disabled(len(data.Peek()) == 0).OnClick(func() { a.export(data.Peek()) })
					m.Item("移除封面").Disabled(!hasArtwork(rows)).OnClick(func() { a.setCover(rows, nil) })
					m.Item("还原封面").Disabled(!coverChanged(rows)).OnClick(func() {
						for _, d := range rows {
							d.RevertCover()
						}
						a.changed(rows, true)
					})
				}).Disabled(a.noSelection).Style(s.FontSize(12), s.Padding(5, 8))
			})
		})
	})
}

func (a *workspace) dropCover(rows []*editor.Draft, paths []string) {
	if len(paths) != 1 || len(rows) == 0 {
		a.enqueue(paths)
		return
	}
	go func() {
		if !imageFile(paths[0]) {
			a.ctx.Post(func() { a.enqueue(paths) })
			return
		}
		b, err := readLocal(paths[0], 32<<20)
		if err == nil {
			_, err = thumbnail(b)
		}
		a.ctx.Post(func() {
			if err != nil {
				a.status.Set(err.Error())
				return
			}
			if a.sameSelection(rows) {
				a.setCover(rows, b)
			}
		})
	}()
}

func imageFile(path string) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var header [8]byte
	if _, err := io.ReadFull(f, header[:]); err != nil {
		return false
	}
	return string(header[:]) == "\x89PNG\r\n\x1a\n" || string(header[:3]) == "\xff\xd8\xff" ||
		string(header[:6]) == "GIF87a" || string(header[:6]) == "GIF89a"
}

func hasArtwork(rows []*editor.Draft) bool {
	for _, d := range rows {
		if d.HasCover() {
			return true
		}
	}
	return false
}

func coverChanged(rows []*editor.Draft) bool {
	for _, d := range rows {
		if d.Cover != nil {
			return true
		}
	}
	return false
}

func thumbnail(b []byte) (*ui.Bitmap, error) {
	c, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, errors.New("图片格式无法识别")
	}
	if c.Width <= 0 || c.Height <= 0 || c.Width > 16384 || c.Height > 16384 || c.Width*c.Height > 48_000_000 {
		return nil, errors.New("图片分辨率过大")
	}
	return ui.DecodeBitmapScaled(b, 384)
}

func (a *workspace) setCover(rows []*editor.Draft, b []byte) {
	if a.busy() {
		return
	}
	for _, d := range rows {
		d.Apply(nil, &b, "")
	}
	a.changed(rows, true)
}

func (a *workspace) chooseCover(rows []*editor.Draft) {
	a.localFile(rows, "选择封面", []string{"png", "jpg", "jpeg", "gif"}, 32<<20, func(b []byte) error {
		_, err := thumbnail(b)
		return err
	}, func(b []byte) { a.setCover(rows, b) })
}

func (a *workspace) loadLyrics(rows []*editor.Draft) {
	a.localFile(rows, "导入歌词", []string{"lrc", "txt"}, 2<<20, func(b []byte) error {
		if !utf8.Valid(b) {
			return errors.New("请选择 UTF-8 编码的歌词")
		}
		return nil
	}, func(b []byte) {
		lyrics := strings.TrimPrefix(string(b), "\ufeff")
		for _, d := range rows {
			d.Set("LYRICS", lyrics)
		}
		a.changed(rows, true)
	})
}

func (a *workspace) localFile(rows []*editor.Draft, title string, ext []string, maxBytes int64, validate func([]byte) error, apply func([]byte)) {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.window, Title: title, Filters: []mygo.FileFilter{{Name: title, Extensions: ext}}})
		if err == nil && len(paths) == 0 {
			return
		}
		var b []byte
		if err == nil {
			b, err = readLocal(paths[0], maxBytes)
		}
		if err == nil {
			err = validate(b)
		}
		a.ctx.Post(func() {
			if err != nil {
				a.status.Set(err.Error())
				return
			}
			if a.busy() || !a.sameSelection(rows) {
				a.status.Set("选择已变化，请重试")
				return
			}
			apply(b)
		})
	}()
}

func (a *workspace) sameSelection(rows []*editor.Draft) bool {
	if len(rows) != a.selection.PeekLen() {
		return false
	}
	for _, d := range rows {
		if !a.selection.PeekHas(d) {
			return false
		}
	}
	return true
}

func readLocal(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("文件不能大于 %d MB", limit>>20)
	}
	if len(b) == 0 {
		return nil, errors.New("文件为空")
	}
	return b, nil
}

func (a *workspace) export(data []byte) {
	go func() {
		_, ext, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return
		}
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: a.window, Title: "导出封面", DefaultPath: "cover." + ext})
		if err == nil && path == "" {
			return
		}
		if err == nil {
			var f *os.File
			f, err = os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
			if err == nil {
				_, err = f.Write(data)
				err = errors.Join(err, f.Close())
			}
		}
		a.ctx.Post(func() {
			if err != nil {
				a.status.Set("导出失败，请选择新文件名")
				return
			}
			a.status.Set("已导出封面")
		})
	}()
}
