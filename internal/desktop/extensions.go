package desktop

import (
	"cmp"
	"fmt"
	"path/filepath"
	"strings"

	"tagtune/internal/audio"
	"tagtune/internal/editor"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	iconWarning = glyph("M10.3 4a2 2 0 0 1 3.4 0l8 14a2 2 0 0 1-1.7 3H4a2 2 0 0 1-1.7-3Z M12 9v5 M12 17v.2")
	iconPending = glyph("M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0 M12 7v5l3 2")
)

func extensionIcon(needsFix bool) ui.Element {
	size := s.Of(s.Width(15), s.Height(15), s.NoShrink(true))
	if needsFix {
		return ui.Icon(iconWarning).Style(size, s.TextColor(s.Palette.Warning)).Label("扩展名不符")
	}
	return ui.Icon(iconPending).Style(size).Label("扩展名修正待保存")
}

func extensionChange(t audio.Track) string {
	return cmp.Or(filepath.Ext(t.Path), "无扩展名") + " → " + t.SuggestedExtension()
}

func containerLabel(t audio.Track) string {
	if t.Codec == "" || strings.EqualFold(t.Format, t.Codec) {
		return formatLabel(t)
	}
	if t.Format == "ogg" {
		return "Ogg · " + formatLabel(t)
	}
	return strings.ToUpper(t.Format) + " · " + strings.ToUpper(t.Codec)
}

func formatDetails(d *editor.Draft) string {
	t := d.Original
	desc := containerLabel(t)
	if !t.ExtensionMismatch() {
		return desc
	}
	if d.NeedsExtensionFix() {
		return desc + "\n建议修正扩展名  " + extensionChange(t)
	}
	return desc + "\n扩展名待保存  " + extensionChange(t)
}

func (a *workspace) extensionBar(visible *ui.Memo[[]*editor.Draft]) {
	ui.Dynamic(func() {
		if a.scanning.Get() {
			return
		}
		a.inspector.Get()
		var total, remaining int
		var track audio.Track
		for _, d := range visible.Get() {
			if d.Original.ExtensionMismatch() {
				total++
				track = d.Original
				if d.NeedsExtensionFix() {
					remaining++
				}
			}
		}
		if total == 0 {
			return
		}
		showDetails := total == 1 && a.filter.Get() != filterExtensions
		ui.Row().Style(line, s.Padding(7, 14), panelTone, s.NoShrink(true)).Children(func() {
			extensionIcon(remaining > 0)
			label := fmt.Sprintf("当前列表有 %d 首扩展名异常", remaining)
			if remaining == 0 {
				label = fmt.Sprintf("%d 首扩展名修正待保存", total)
			} else if remaining < total {
				label = fmt.Sprintf("扩展名异常  ·  %d 首待修正，%d 首待保存", remaining, total-remaining)
			}
			ui.Text(label).Style(oneLine, s.FontWeight(s.Medium))
			if showDetails {
				ui.Text(containerLabel(track)+"    "+extensionChange(track)).Style(small, oneLine).TooltipTruncated()
			}
			ui.Spacer()
			if remaining > 0 {
				ui.Button("批量修正扩展名").Disabled(a.writing).Tooltip("仅将当前列表中扩展名异常的曲目加入改名草稿，不转码").
					OnClick(func() { a.fixExtensions(visible.Peek()) }).Style(s.FontSize(12), s.Padding(5, 10))
			} else {
				ui.Button("查看更改").Disabled(a.writing).OnClick(a.review).Style(s.FontSize(12), s.Padding(5, 10))
			}
		})
		rule()
	})
}

func (a *workspace) fixExtensions(rows []*editor.Draft) {
	if a.busy() || a.scanning.Peek() {
		return
	}
	var changed []*editor.Draft
	for _, d := range rows {
		if d.NeedsExtensionFix() {
			changed = append(changed, d)
		}
	}
	if len(changed) == 0 {
		return
	}
	if err := editor.FixExtensions(rows); err != nil {
		a.issues = []string{"未添加扩展名修正草稿\n" + err.Error()}
		a.modal.Set("errors")
		return
	}
	a.selection.Replace(changed...)
	a.changed(changed, true)
	a.status.Set(fmt.Sprintf("已将 %d 首曲目的扩展名修正加入草稿，请核对后保存", len(changed)))
}
