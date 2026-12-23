package desktop

import (
	"fmt"

	"tagtune/internal/editor"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *workspace) dialog(name string, panel ui.Element) {
	panel.Style(s.Gap(14), s.Padding(20), s.FontSize(13))
	switch name {
	case "about", "checkUpdate":
		a.aboutPanel(panel, name == "checkUpdate")
	case "save", "saveAndQuit":
		a.reviewPanel(panel, name)
	case "batch":
		a.batchPanel(panel)
	case "match":
		a.matchPanel(panel)
	case "converter":
		a.converterPanel(panel)
	case "errors":
		panel.Label("未完成的操作").Style(s.Width(560), s.Height(360))
		ui.Text(fmt.Sprintf("%d 项操作未完成", len(a.issues))).Style(heading)
		ui.ScrollView().Style(grow, s.Gap(12)).Children(func() {
			for _, issue := range a.issues {
				ui.Text(issue)
			}
		})
		ui.Row().Style(s.Justify(s.End)).Children(func() { ui.Button("关闭").OnClick(a.dismiss) })
	}
}

func (a *workspace) batchPanel(panel ui.Element) {
	rows := a.selection.PeekKeys()
	panel.Label("批量工具").Style(s.Width(520))
	ui.Text(fmt.Sprintf("批量编辑 %d 首曲目", len(rows))).Style(heading)
	action := ui.NewSignal(0)
	ui.Segmented(action, "正则替换", "文件名提取标签", "用标签重命名").FillEqually().Label("操作类型")
	key, pattern, replacement := ui.NewSignal("TITLE"), ui.NewSignal(""), ui.NewSignal("")
	template := ui.NewSignal("{ARTIST} - {TITLE}")
	msg := ui.NewSignal("")
	ui.Show(func() bool { return action.Get() == 0 }, func() {
		ui.Text("要替换的字段").Style(muted)
		ui.Select(key, []string{"TITLE", "ARTIST", "ALBUM", "ALBUMARTIST", "GENRE", "DATE", "TRACKNUMBER", "DISCNUMBER", "COMMENT", "LYRICS", "COMPOSER", "FILENAME"}).Label("字段")
		ui.TextInput(pattern).Placeholder("正则表达式").Label("正则表达式")
		ui.TextInput(replacement).Placeholder("替换为，留空即删除匹配内容").Label("替换为")
		ui.Text("使用 $1、$2 引用分组。FILENAME 仅处理文件名，不含扩展名。").Style(small)
	}, func() {
		ui.Text("文件名模板（不含扩展名）").Style(muted)
		ui.TextInput(template).Label("模板")
		ui.Text("可用字段包括 {TITLE}、{ARTIST}、{ALBUM}、{TRACKNUMBER}、{DATE}。").Style(small)
		ui.Text("例如  {TRACKNUMBER} - {TITLE}").Style(small)
	})
	ui.Show(func() bool { return msg.Get() != "" }, func() { ui.Text(msg).Style(s.TextColor(s.Palette.Danger)) })
	ui.Row().Style(line).Children(func() {
		ui.Spacer()
		ui.Button("取消").OnClick(a.dismiss)
		ui.PrimaryButton("应用到草稿").OnClick(func() {
			var err error
			switch action.Peek() {
			case 0:
				err = editor.Replace(rows, key.Peek(), pattern.Peek(), replacement.Peek())
			case 1:
				err = editor.Extract(rows, template.Peek())
			case 2:
				err = editor.Rename(rows, template.Peek())
			}
			if err != nil {
				msg.Set(err.Error())
				return
			}
			a.changed(rows, true)
			a.dismiss()
			a.status.Set("批量编辑已应用到草稿")
		})
	})
}
