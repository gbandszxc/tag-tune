package desktop

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"tagtune/internal/audio"
	"tagtune/internal/editor"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	filterAll = iota
	filterDirty
	filterMissingCover
	filterDuplicates
	filterExtensions
)

type tableLayout struct {
	extensions, paths bool
}

func (l tableLayout) columns() []ui.TableColumn {
	cols := []ui.TableColumn{
		{Title: "标题", ID: "TITLE", MinWidth: 112, Sortable: true},
		{Title: "艺术家", ID: "ARTIST", MinWidth: 100, Sortable: true},
	}
	if l.extensions {
		cols = append(cols,
			ui.TableColumn{Title: "封装与编码", ID: "CONTAINER", Width: 136, Sortable: true},
			ui.TableColumn{Title: "扩展名", ID: "EXTENSION", Width: 136, Sortable: true})
	} else {
		cols = append(cols,
			ui.TableColumn{Title: "专辑", ID: "ALBUM", MinWidth: 112, Sortable: true},
			ui.TableColumn{Title: "音轨", ID: "TRACKNUMBER", Width: 62, Align: s.End, Sortable: true},
			ui.TableColumn{Title: "时长", ID: "DURATION", Width: 68, Align: s.End, Sortable: true},
			ui.TableColumn{Title: "格式", ID: "FORMAT", Width: 96, Sortable: true})
	}
	if l.paths {
		cols = append(cols,
			ui.TableColumn{Title: "文件名", ID: "FILENAME", Width: 240, Sortable: true},
			ui.TableColumn{Title: "目录", ID: "DIR", Width: 260, Sortable: true})
	}
	return cols
}

func duration(t time.Duration) string {
	n := int(t.Round(time.Second).Seconds())
	if n >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", n/3600, n/60%60, n%60)
	}
	return fmt.Sprintf("%d:%02d", n/60, n%60)
}

func formatLabel(t audio.Track) string {
	switch t.Format {
	case "asf":
		return "WMA"
	case "wavpack":
		return "WavPack"
	case "mp4", "ogg", "mpeg":
		switch t.Codec {
		case "opus":
			return "Opus"
		case "vorbis":
			return "Vorbis"
		case "":
			return strings.ToUpper(t.Format)
		default:
			return strings.ToUpper(t.Codec)
		}
	case "":
		return "未知"
	default:
		return strings.ToUpper(t.Format)
	}
}

func cellValue(d *editor.Draft, key string) string {
	switch key {
	case "TITLE":
		return trackTitle(d)
	case "FORMAT":
		return formatLabel(d.Original)
	case "CONTAINER":
		return containerLabel(d.Original)
	case "EXTENSION":
		return extensionChange(d.Original)
	case "DURATION":
		return duration(d.Original.Duration)
	case "FILENAME":
		return d.Name()
	case "DIR":
		return filepath.Dir(d.Original.Path)
	}
	return d.Value(key)
}

func (a *workspace) filtered() []*editor.Draft {
	rows := a.files.Get()
	mode := a.filter.Get()
	q := strings.ToLower(strings.TrimSpace(a.query.Get()))
	if mode == filterAll && q == "" {
		return rows
	}
	a.inspector.Get()
	var dup map[*editor.Draft]bool
	if mode == filterDuplicates {
		dup = editor.Duplicates(rows)
	}
	var visible []*editor.Draft
	for _, d := range rows {
		if mode == filterDirty && !d.Dirty() ||
			mode == filterMissingCover && d.HasCover() ||
			mode == filterDuplicates && !dup[d] ||
			mode == filterExtensions && !d.Original.ExtensionMismatch() {
			continue
		}
		if q != "" {
			fields := []string{filepath.Base(d.Original.Path), d.Filename, d.Value("TITLE"), d.Value("ARTIST"), d.Value("ALBUM")}
			if !strings.Contains(strings.ToLower(strings.Join(fields, " ")), q) {
				continue
			}
		}
		visible = append(visible, d)
	}
	return visible
}

func (a *workspace) selectVisible() {
	a.selection.Replace(ui.Untrack(a.filtered)...)
}

func (a *workspace) library() {
	order := ui.NewSignal(ui.SortOrder{Column: "FILENAME"})
	paths := ui.NewSignal(false)
	visible := ui.NewMemoFunc(a.filtered, nil)
	table := ui.NewMemoFunc(func() []*editor.Draft {
		o := order.Get()
		rows := slices.Clone(visible.Get())
		a.inspector.Get()
		if a.scanning.Get() && o.Column == "FILENAME" && !o.Descending {
			return rows
		}
		slices.SortStableFunc(rows, func(x, y *editor.Draft) int {
			if o.Descending {
				x, y = y, x
			}
			switch o.Column {
			case "DURATION":
				return cmp.Compare(x.Original.Duration, y.Original.Duration)
			case "TRACKNUMBER":
				return cmp.Compare(trackIndex(x), trackIndex(y))
			}
			return strings.Compare(cellValue(x, o.Column), cellValue(y, o.Column))
		})
		return rows
	}, nil)
	ui.WatchFunc(visible.Get, func(rows, _ []*editor.Draft) {
		if a.selection.PeekLen() == 0 || a.query.Peek() == "" && a.filter.Peek() == filterAll {
			return
		}
		keep := make([]*editor.Draft, 0, a.selection.PeekLen())
		for _, d := range rows {
			if a.selection.PeekHas(d) {
				keep = append(keep, d)
			}
		}
		a.selection.Replace(keep...)
	}, nil)
	panel := ui.Column().Style(fill, s.Overflow(s.Clip))
	size := panel.Size()
	panel.Children(func() {
		ui.Row().Style(line, s.Padding(11, 14), s.Gap(12)).Children(func() {
			a.search = ui.SearchField(a.query)
			a.search.Placeholder(func() string {
				if size.Get().Width < 728 {
					return "搜索曲目"
				}
				return "搜索标题、艺术家、专辑或文件名"
			}).Label("搜索曲目").Style(grow, s.Height(30))
			filters := []string{"全部", "待保存", "缺封面", "疑似重复", "扩展名异常"}
			ui.Show(func() bool { return size.Get().Width >= 610 }, func() {
				ui.Segmented(a.filter, filters...).Label("筛选曲目")
			}, func() {
				ui.DynamicOn(a.filter.Get, func(mode int) {
					ui.MenuButton(filters[mode], func(m *ui.Menu) {
						for i, label := range filters {
							m.Item(label).Checked(i == mode).OnClick(func() { a.filter.Set(i) })
						}
					}).Label("筛选曲目")
				})
			})
			ui.MenuButton("管理", func(m *ui.Menu) {
				m.Item("全选可见曲目").OnClick(a.selectVisible)
				m.Item("取消选择").OnClick(func() { a.selection.Clear() })
				m.Item("显示文件名与目录列").Checked(paths.Peek()).OnClick(func() { paths.Set(!paths.Peek()) })
				m.Separator()
				a.rowMenu(m)
			}).Disabled(a.writing)
		})
		rule()
		a.extensionBar(visible)
		ui.Show(func() bool { return len(table.Get()) > 0 }, func() {
			ui.DynamicOn(func() tableLayout {
				return tableLayout{extensions: a.filter.Get() == filterExtensions, paths: paths.Get()}
			}, func(layout tableLayout) {
				cols := layout.columns()
				ui.Table(table, func(d *editor.Draft) *editor.Draft { return d }, cols, func(d *editor.Draft, i int) {
					a.cell(d, cols[i].ID)
				}).
					RowHeight(34).Sort(order).SelectMany(a.selection).DragSelect().
					CellMenu(func(m *ui.Menu, _ *editor.Draft, _ int) { a.rowMenu(m) }).
					RowLabel(trackTitle).Style(grow, s.Width(s.Fill)).Label("音乐列表")
			})
		}, a.empty)
	})
}

func trackIndex(d *editor.Draft) int {
	value, _, _ := strings.Cut(d.Value("TRACKNUMBER"), "/")
	n, _ := strconv.Atoi(value)
	return n
}

func (a *workspace) cell(d *editor.Draft, key string) {
	if key == "TITLE" {
		ui.Show(func() bool { return a.dirty.Has(d) }, func() {
			ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(s.Palette.Warning)).Tooltip("待保存")
		})
	}
	if key == "FORMAT" || key == "CONTAINER" {
		ui.Dynamic(func() {
			a.inspector.Get()
			if d.Original.ExtensionMismatch() {
				extensionIcon(d.NeedsExtensionFix()).Tooltip(formatDetails(d))
			}
		})
	}
	cell := ui.Text(func() string {
		a.revision.Get()
		return cellValue(d, key)
	}).Style(oneLine)
	if key == "TITLE" {
		cell.Tooltip(func() string { a.revision.Get(); return trackTitle(d) + "\n" + d.Original.Path })
	} else if key == "FORMAT" || key == "CONTAINER" {
		cell.Tooltip(func() string {
			a.revision.Get()
			return formatDetails(d)
		})
	} else {
		cell.TooltipTruncated()
	}
}

func (a *workspace) rowMenu(m *ui.Menu) {
	n := a.selection.PeekLen()
	m.Item("在访达中显示").Disabled(n != 1).OnClick(func() {
		if rows := a.selection.PeekKeys(); len(rows) == 1 {
			mygo.Shell.ShowItemInFolder(rows[0].Original.Path)
		}
	})
	m.Item("修正所选扩展名").Disabled(a.scanning.Peek() || !slices.ContainsFunc(a.selection.PeekKeys(), (*editor.Draft).NeedsExtensionFix)).
		OnClick(func() { a.fixExtensions(a.selection.PeekKeys()) })
	m.Item("恢复上次保存前的备份…").Disabled(n != 1 || a.scanning.Peek()).OnClick(a.askRestore)
	m.Item("放弃所选草稿…").Disabled(n == 0).OnClick(a.discard)
	m.Separator()
	m.Item("从列表移除").Disabled(n == 0 || a.scanning.Peek()).OnClick(a.remove)
}

func (a *workspace) empty() {
	ui.Column().Style(grow, s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.PaddingBottom(48)).Children(func() {
		ui.Show(func() bool { return len(a.files.Get()) == 0 }, func() {
			ui.Image(mark).Style(s.Width(92), s.Height(92))
			ui.Text("将音乐文件或目录拖到这里").Style(s.FontSize(19), s.FontWeight(s.Semibold))
			ui.Text("自动查找子目录中的音乐，确认保存后才写入原文件").Style(muted)
			ui.Row().Style(line, s.PaddingTop(10)).Children(func() {
				ui.PrimaryButton("添加文件…").OnClick(func() { a.pick(false) })
				ui.Button("添加目录…").OnClick(func() { a.pick(true) })
			})
		}, func() {
			ui.Icon(iconMatch).Style(s.Width(34), s.Height(34), muted)
			ui.Text("没有符合条件的曲目").Style(heading)
			ui.Button("显示全部").OnClick(func() { a.query.Set(""); a.filter.Set(filterAll) })
		})
	})
}
