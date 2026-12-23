package desktop

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"tagtune/internal/editor"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var fieldNames = map[string]string{
	"TITLE": "标题", "ARTIST": "艺术家", "ALBUM": "专辑", "ALBUMARTIST": "专辑艺术家",
	"DATE": "日期", "GENRE": "流派", "TRACKNUMBER": "音轨", "DISCNUMBER": "碟号",
	"COMPOSER": "作曲", "LYRICIST": "作词", "COMMENT": "注释", "LYRICS": "歌词",
	"COVER": "封面", "FILENAME": "文件名", "COPYRIGHT": "版权", "ISRC": "ISRC", "BPM": "BPM",
}

func fieldName(key string) string {
	if label, ok := fieldNames[key]; ok {
		return label
	}
	return key
}

func common(rows []*editor.Draft, key string) (string, bool) {
	if len(rows) == 0 {
		return "", false
	}
	value := rows[0].Values(key)
	for _, d := range rows[1:] {
		if !slices.Equal(value, d.Values(key)) {
			return "", true
		}
	}
	return rows[0].Value(key), false
}

func (a *workspace) bindInput(rows []*editor.Draft, key string, text *ui.Signal[string], mixed bool, input ui.Element) {
	var initial [][]string
	if mixed {
		initial = make([][]string, len(rows))
		for i, d := range rows {
			initial[i] = d.Values(key)
		}
	}
	original := text.Peek()
	var originalValues []string
	if !mixed && len(rows) > 0 {
		originalValues = rows[0].Values(key)
	}
	start := original
	input.OnChange(func() {
		if a.busy() {
			return
		}
		values := editor.Split(key, text.Peek())
		if !mixed && text.Peek() == original {
			values = originalValues
		}
		for i, d := range rows {
			if mixed && len(values) == 0 {
				d.Input(key, initial[i])
			} else {
				d.Input(key, values)
			}
		}
		a.changed(rows, false)
	}).OnFocusLeave(func() {
		for _, d := range rows {
			d.EndInput()
		}
		if text.Peek() != start {
			start = text.Peek()
			if a.query.Peek() != "" || a.filter.Peek() != filterAll {
				a.files.Set(a.files.Peek())
			}
		}
	})
}

func (a *workspace) editPane() {
	ui.Column().Style(fill, panelTone, s.Overflow(s.Clip)).Children(func() {
		ui.Dynamic(func() {
			a.inspector.Get()
			a.artwork(a.selection.Keys())
		})
		ui.Column().Style(s.Padding(0, 14, 12, 14), s.NoShrink(true)).Children(func() {
			ui.Segmented(a.tab, "标签", "歌词", "自定义").FillEqually().Label("编辑内容")
		})
		ui.Dynamic(func() {
			a.inspector.Get()
			rows := a.selection.Keys()
			switch a.tab.Get() {
			case 1:
				a.lyrics(rows)
			case 2:
				a.custom(rows)
			default:
				a.fields(rows)
			}
		})
	})
}

func (a *workspace) fields(rows []*editor.Draft) {
	ui.ScrollView().Style(grow, s.Gap(8), s.Padding(2, 14, 14, 14)).Children(func() {
		for _, key := range []string{"TITLE", "ARTIST", "ALBUM", "ALBUMARTIST", "DATE", "GENRE", "TRACKNUMBER", "DISCNUMBER", "COMPOSER", "COMMENT", "LYRICIST", "COPYRIGHT", "ISRC", "BPM"} {
			a.field(rows, key, false)
		}
		ui.Text("多值标签用分号分隔").Style(small)
	})
}

func (a *workspace) field(rows []*editor.Draft, key string, custom bool) {
	value, mixed := common(rows, key)
	text := ui.NewSignal(value)
	placeholder := ""
	if mixed {
		placeholder = "多个值，留空不变"
	}
	label := fieldName(key)
	if custom {
		label = key
	}
	ui.Row().Style(line, s.NoShrink(true)).Children(func() {
		width := float32(68)
		if custom {
			width = 100
		}
		ui.Text(label).Style(s.Width(width), oneLine, s.FontWeight(s.Medium)).Tooltip(key)
		input := ui.TextInput(text).Placeholder(placeholder)
		a.bindInput(rows, key, text, mixed, input.Element)
		input.Label("编辑"+label).Disabled(a.noSelection).Style(grow, s.Height(29))
		if custom || mixed {
			ui.Button("清空").Style(s.Padding(5, 7), s.FontSize(12)).Disabled(a.noSelection).OnClick(func() {
				text.Set("")
				for _, d := range rows {
					d.Set(key, "")
				}
				a.changed(rows, true)
			})
		}
	})
}

func (a *workspace) lyrics(rows []*editor.Draft) {
	value, mixed := common(rows, "LYRICS")
	placeholder := "粘贴歌词，或拖入歌词和字幕文件"
	if mixed {
		placeholder = "所选曲目的歌词不同，输入后将统一替换"
	}
	text := ui.NewSignal(value)
	over := ui.NewSignal(false)
	ui.Column().Style(grow, s.Padding(0, 14, 14, 14), s.Gap(9)).
		OnFileDrop(func(paths []string) { a.dropLyrics(rows, paths) }).OnFileDragOver(over.Set).Children(func() {
		ui.Row().Style(line).Children(func() {
			ui.Text("拖入 LRC、SRT、ASS、SSA、VTT、TXT").Style(small, oneLine)
			ui.Spacer()
			ui.Text(func() string {
				if text.Get() == "" {
					return ""
				}
				return fmt.Sprintf("%d 行", strings.Count(strings.TrimSuffix(text.Get(), "\n"), "\n")+1)
			}).Style(small)
		})
		input := ui.TextArea(text).Placeholder(placeholder)
		a.bindInput(rows, "LYRICS", text, mixed, input.Element)
		input.Label("歌词内容").Disabled(a.noSelection).Style(grow, s.Width(s.Fill), s.Dynamic(func() s.Attr {
			if over.Get() {
				return s.Of(s.BorderWidth(2), s.BorderColor(s.Palette.Accent))
			}
			return s.Of()
		}))
		ui.Row().Style(line).Children(func() {
			compact := s.Of(s.FontSize(12), s.Padding(6, 9))
			ui.Button("导入歌词…").Style(compact).Disabled(a.noSelection).OnClick(func() { a.importLyrics(rows, "") })
			ui.Button("转换与导出…").Style(compact).Disabled(a.writing).OnClick(a.openConverter)
			ui.Spacer()
			ui.Button("清空歌词").Style(compact).Disabled(func() bool { return a.noSelection() || !mixed && text.Get() == "" }).OnClick(func() {
				for _, d := range rows {
					d.Set("LYRICS", "")
				}
				a.changed(rows, true)
			})
		})
	})
}

func (a *workspace) custom(rows []*editor.Draft) {
	keys := map[string]bool{}
	for _, d := range rows {
		for key := range d.Original.Tags {
			keys[key] = true
		}
		for key := range d.Changes {
			keys[key] = true
		}
	}
	ui.ScrollView().Style(grow, s.Gap(10), s.Padding(2, 14, 14, 14)).Children(func() {
		newKey, newValue := ui.NewSignal(""), ui.NewSignal("")
		errText := ui.NewSignal("")
		ui.Text("新增或修改字段").Style(s.FontWeight(s.Semibold))
		ui.TextInput(newKey).Placeholder("字段名，例如 GROUPING").Label("字段名").Disabled(a.noSelection)
		ui.TextInput(newValue).Placeholder("字段值，多个值用分号分隔").Label("字段值").Disabled(a.noSelection)
		ui.Button("加入草稿").Disabled(a.noSelection).OnClick(func() {
			key := strings.ToUpper(strings.TrimSpace(newKey.Peek()))
			if key == "" || strings.ContainsAny(key, "\x00\r\n\t=\v") || key == "FILENAME" || key == "COVER" || strings.TrimSpace(newValue.Peek()) == "" {
				errText.Set("请填写有效的标签名和字段值")
				return
			}
			for _, d := range rows {
				d.Set(key, newValue.Peek())
			}
			a.changed(rows, true)
		})
		ui.Show(func() bool { return errText.Get() != "" }, func() { ui.Text(errText).Style(s.TextColor(s.Palette.Danger)) })
		rule()
		ui.Text("其他字段").Style(s.FontWeight(s.Semibold))
		count := 0
		for _, key := range slices.Sorted(maps.Keys(keys)) {
			if _, ok := fieldNames[key]; ok {
				continue
			}
			a.field(rows, key, true)
			count++
		}
		if count == 0 {
			ui.Text("没有其他字段").Style(small)
		}
	})
}
