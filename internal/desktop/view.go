package desktop

import (
	"fmt"
	"runtime"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	fill       = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	grow       = s.Of(s.Grow(1), s.Basis(0), s.MinWidth(0), s.MinHeight(0))
	line       = s.Of(s.Align(s.Center), s.Gap(8))
	muted      = s.TextColor(s.Palette.TextMuted)
	small      = s.Of(muted, s.FontSize(12))
	heading    = s.Of(s.FontSize(16), s.FontWeight(s.Semibold))
	oneLine    = s.Of(s.SingleLine(true), s.MinWidth(0))
	panelTone  = s.Background(s.Palette.Text.Alpha(0.035))
	iconFile   = glyph("M6 3h8l5 5v13H5V3h1 M14 3v6h5 M12 11v7 M8.5 14.5h7")
	iconFolder = glyph("M2 7V5a1 1 0 0 1 1-1h6l2 3h10a1 1 0 0 1 1 1v10a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V7Z M2 10h20")
	iconTools  = glyph("M3 6h3m4 0h11M3 12h11m4 0h3M3 18h6m4 0h8 M10 6a2 2 0 1 1-4 0 2 2 0 1 1 4 0 M18 12a2 2 0 1 1-4 0 2 2 0 1 1 4 0 M13 18a2 2 0 1 1-4 0 2 2 0 1 1 4 0")
	iconMatch  = glyph("M17 10a7 7 0 1 1-14 0 7 7 0 1 1 14 0 M15 15l6 6 M11 7v5a1.4 1.4 0 1 1-1.4-1.4H11 M11 7l2 0.5")
	iconUndo   = glyph("M9 4l-6 6 6 6 M4 10h11a6 6 0 0 1 6 6v3")
	iconSave   = glyph("M4 3h12l5 5v12a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1Z M7 3v6h9V3 M8 21v-7h8v7")
	iconNote   = glyph("M8 17V6l12-3v11 M8 17a3.2 2.8 0 1 1-6.4 0 3.2 2.8 0 1 1 6.4 0 M20 14a3.2 2.8 0 1 1-6.4 0 3.2 2.8 0 1 1 6.4 0 M8 10l12-3")
)

func glyph(path string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" width="24" height="24"><path fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" d="` + path + `"/></svg>`))
}

func rule() {
	ui.Box().Style(s.Height(1), s.Width(s.Fill), s.NoShrink(true), s.Background(s.Palette.Border))
}

func tool(label string, icon *ui.SVG, action func()) ui.Element {
	button := ui.Button("")
	button.Label(label).OnClick(action).Style(s.Gap(6), s.Height(32)).Children(func() {
		ui.Icon(icon).Style(s.Width(17), s.Height(17))
		ui.Text(label).Style(oneLine)
	})
	return button
}

func (a *workspace) view() {
	a.ctx = ui.Current()
	over := ui.NewSignal(false)
	ui.Column().Style(fill, s.FontSize(13), s.Background(s.Palette.Background), s.Dynamic(func() s.Attr {
		if over.Get() {
			return s.Of(s.BorderWidth(2), s.BorderColor(s.Palette.Accent))
		}
		return s.BorderWidth(0)
	})).OnFileDrop(a.enqueue).OnFileDragOver(over.Set).Children(func() {
		a.toolbar()
		rule()
		ui.Split(ui.NewSignal[float32](338), a.editPane, a.library).
			Limits(ui.SplitLimits{FirstMin: 310, FirstMax: 500, SecondMin: 500}).
			Reset(338).Style(grow, s.Width(s.Fill))
		rule()
		a.footer()
	})
	ui.DialogFor(a.modal, a.dialog)
	ui.Watch(a.modal.Get, func(name, _ string) {
		if name == "" {
			a.ctx.Post(func() { a.enqueue(nil) })
		}
	})
}

func (a *workspace) toolbar() {
	openKey, dirKey, saveKey := shortcutKeys()
	bar := a.ctx.TitleBar()
	ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
		b := bar.Get()
		return s.Of(s.Height(max(54, b.Height)), s.Padding(0, b.Right+14, 0, b.Left+16))
	}), line, s.NoShrink(true), panelTone).Children(func() {
		ui.Text("TagTune").Style(s.FontSize(15), s.FontWeight(s.Bold), s.PaddingRight(12))
		ui.Toolbar(func() {
			tool("添加文件", iconFile, func() { a.pick(false) }).Tooltip("添加音乐文件 (" + openKey + ")").Disabled(a.writing)
			tool("添加目录", iconFolder, func() { a.pick(true) }).Tooltip("递归导入目录 (" + dirKey + ")").Disabled(a.writing)
			ui.Box().Style(s.Width(1), s.Height(17), s.Background(s.Palette.Border))
			tool("批量工具", iconTools, func() { a.openSelected("batch") }).Disabled(a.noSelection)
			tool("在线匹配", iconMatch, func() { a.openSelected("match") }).Disabled(a.noSelection)
			ui.Spacer()
			tool("撤销", iconUndo, a.undo).Disabled(func() bool {
				a.revision.Get()
				return a.writing.Get() || !a.selectionDirty()
			}).Tooltip("撤销所选曲目上一次修改")
		}).Style(grow, s.Height(40)).Label("曲目工具")
		ui.PrimaryButton("").Label("保存").Tooltip("查看全部变更并确认覆盖 ("+saveKey+")").OnClick(a.review).
			Disabled(func() bool { return a.dirty.Len() == 0 || a.writing.Get() || a.scanning.Get() }).
			Style(s.Height(32), s.Gap(6), s.PaddingX(14)).Children(func() {
			ui.Icon(iconSave).Style(s.Width(16), s.Height(16))
			ui.Text(func() string {
				if n := a.dirty.Len(); n > 0 {
					return fmt.Sprintf("保存 (%d)", n)
				}
				return "保存"
			})
		})
	})
}

func shortcutKeys() (open, openDir, save string) {
	if runtime.GOOS == "darwin" {
		return "⌘O", "⇧⌘O", "⌘S"
	}
	return "Ctrl+O", "Ctrl+Shift+O", "Ctrl+S"
}

func (a *workspace) selectionDirty() bool {
	for _, d := range a.selection.Keys() {
		if d.Dirty() {
			return true
		}
	}
	return false
}

func (a *workspace) noSelection() bool { return a.writing.Get() || a.selection.Len() == 0 }

func (a *workspace) footer() {
	ui.Row().Style(line, panelTone, s.Height(34), s.PaddingX(16), s.NoShrink(true), s.Gap(16)).Children(func() {
		ui.Text(func() string { return fmt.Sprintf("%d 首曲目", len(a.files.Get())) }).Style(s.FontSize(12))
		ui.Text(func() string { return fmt.Sprintf("已选 %d 首", a.selection.Len()) }).Style(small)
		ui.Text(func() string { return fmt.Sprintf("%d 首待保存", a.dirty.Len()) }).Style(small)
		ui.Spacer()
		ui.Text(a.status).Style(small, oneLine)
		ui.Show(a.scanning, func() {
			ui.Button("停止导入").Style(s.FontSize(12), s.Padding(3, 8)).OnClick(func() {
				if a.cancelScan != nil {
					a.cancelScan()
				}
			})
		})
	})
}
