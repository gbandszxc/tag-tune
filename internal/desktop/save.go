package desktop

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"tagtune/internal/audio"
	"tagtune/internal/editor"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *workspace) review() {
	if a.busy() || a.scanning.Peek() || a.dirty.PeekLen() == 0 {
		return
	}
	a.modal.Set("save")
}

func (a *workspace) pendingChanges() []*editor.Draft {
	rows := make([]*editor.Draft, 0, a.dirty.PeekLen())
	for _, row := range a.files.Peek() {
		if row.Dirty() {
			rows = append(rows, row)
		}
	}
	return rows
}

func shown(s string) string {
	if s == "" {
		return "（空）"
	}
	return s
}

func (a *workspace) reviewPanel(panel ui.Element, mode string) {
	rows := a.pendingChanges()
	renames := 0
	hasEdits := false
	for _, d := range rows {
		if d.Filename != "" {
			renames++
		}
		if len(d.Changes) != 0 || d.Cover != nil {
			hasEdits = true
		}
	}
	title := fmt.Sprintf("保存并覆盖 %d 首曲目的现有信息", len(rows))
	detail := "以下更改将写入原文件，包括当前筛选之外的草稿。每次写入保留上一次标签和封面的完整备份。"
	note := "备份存放在同目录的 .tagtune-backups"
	button := "确认覆盖并保存"
	switch {
	case !hasEdits:
		title = fmt.Sprintf("更改 %d 个文件名", renames)
		detail = "仅重命名，不转码，不改写音频或标签。清单包括筛选之外的草稿，已有备份会同步改名。"
		note = "遇到同名文件或备份将跳过该项，保留草稿"
		button = "确认重命名"
	case renames > 0:
		title = fmt.Sprintf("保存 %d 首曲目的更改并重命名 %d 个文件", len(rows), renames)
		detail = "包括筛选之外的草稿。标签和封面会覆盖原文件中的相应内容并保留备份。重命名不会转码。"
	}
	if mode == "saveAndQuit" {
		title += "后退出"
	}
	panel.Label(title).Style(s.Width(740), s.MaxWidth(740), s.Height(518))
	ui.Text(title + "？").Style(heading)
	ui.Text(detail).Style(muted)
	rule()
	ui.List(rows, func(d *editor.Draft) *editor.Draft { return d }, func(d *editor.Draft, _ ui.ListRow) {
		ui.Column().Style(s.Width(s.Fill), s.Padding(0, 0, 12, 0), s.Gap(6)).Children(func() {
			ui.Text(d.Original.Path).Style(oneLine, s.FontWeight(s.Semibold)).Tooltip(d.Original.Path)
			for _, change := range d.Diff() {
				if change.Field == "FILENAME" && filepath.Ext(change.Before) != filepath.Ext(change.After) {
					ui.Text("扩展名  "+extensionChange(d.Original)).Style(s.FontWeight(s.Medium), oneLine).Tooltip(formatDetails(d))
				}
				ui.Row().Style(line).Children(func() {
					ui.Text(fieldName(change.Field)).Style(s.Width(96), oneLine, muted).Tooltip(change.Field)
					ui.Text(shown(change.Before)).Style(grow, oneLine).Tooltip(shown(change.Before))
					ui.Text("改为").Style(small)
					ui.Text(shown(change.After)).Style(grow, oneLine, s.FontWeight(s.Medium)).Tooltip(shown(change.After))
				})
			}
			rule()
		})
	}).RowHeight(0).Style(grow, s.Width(s.Fill)).Label("全部待保存更改")
	ui.Row().Style(line).Children(func() {
		ui.Text(note).Style(small)
		ui.Spacer()
		ui.Button("取消").OnClick(a.dismiss)
		ui.PrimaryButton(button).Disabled(a.scanning).OnClick(func() {
			if a.modal.Peek() != mode || a.writing.Peek() || a.scanning.Peek() {
				return
			}
			a.write(rows, false)
		})
	})
}

func (a *workspace) discard() {
	rows := a.selection.PeekKeys()
	if a.busy() || !slices.ContainsFunc(rows, (*editor.Draft).Dirty) {
		return
	}
	a.confirm("放弃所选曲目的草稿？", "所有尚未保存的修改都将撤销，原始文件保持不变。", "放弃更改", func() {
		if a.busy() {
			return
		}
		for _, d := range rows {
			d.Reset()
		}
		a.changed(rows, true)
	})
}

func (a *workspace) askRestore() {
	rows := a.selection.PeekKeys()
	if len(rows) != 1 || a.busy() || a.scanning.Peek() {
		return
	}
	d := rows[0]
	if d.Dirty() {
		a.status.Set("请先保存或放弃这首曲目的草稿")
		return
	}
	a.confirm("确认用备份覆盖当前文件？", d.Original.Path+"\n当前文件将与上次保存前的完整备份互换，文件名不变。", "确认恢复", func() {
		if a.busy() || d.Dirty() || !a.sameSelection(rows) {
			return
		}
		a.write(rows, true)
	})
}

type result struct {
	draft *editor.Draft
	saved audio.Track
	err   error
}

func commit(d *editor.Draft, restore bool) (audio.Track, error) {
	if restore {
		return audio.Restore(d.Original)
	}
	if d.Filename != "" {
		if len(d.Changes) == 0 && d.Cover == nil {
			return audio.Rename(d.Original, d.Filename)
		}
		if err := d.Original.ValidateRename(d.Filename); err != nil {
			return audio.Track{}, err
		}
	}
	t, err := audio.Save(d.Original, d.Changes, d.Cover)
	if err != nil {
		return audio.Track{}, err
	}
	if d.Filename == "" {
		return t, nil
	}
	renamed, err := audio.Rename(t, d.Filename)
	if err != nil {
		return t, fmt.Errorf("文件内容已保存，改名失败：%w", err)
	}
	return renamed, nil
}

func (a *workspace) write(rows []*editor.Draft, restore bool) {
	quitAfterSave := a.modal.Peek() == "saveAndQuit" && !restore
	a.writing.Set(true)
	a.dismiss()
	a.status.Set("正在保存更改…")
	go func() {
		results := make([]result, 0, len(rows))
		for i, d := range rows {
			saved, err := commit(d, restore)
			results = append(results, result{d, saved, err})
			if i%10 == 9 {
				a.ctx.Post(func() { a.status.Set(fmt.Sprintf("正在保存 %d / %d", i+1, len(rows))) })
			}
		}
		a.ctx.Post(func() { a.finish(results, restore, quitAfterSave) })
	}()
}

func (a *workspace) finish(results []result, restore, quitAfterSave bool) {
	var failures []string
	var updated []*editor.Draft
	for _, r := range results {
		d := r.draft
		if r.err != nil {
			failures = append(failures, strings.Join([]string{d.Original.Path, r.err.Error()}, "\n"))
			if r.saved.Path == "" {
				continue
			}
		}
		filename := d.Filename
		delete(a.paths, d.Original.Path)
		a.paths[r.saved.Path] = true
		*d = *editor.New(r.saved)
		if r.err != nil {
			d.Apply(nil, nil, filename)
		}
		updated = append(updated, d)
	}
	a.writing.Set(false)
	a.changed(updated, true)
	a.files.Set(a.files.Peek())
	if len(failures) > 0 {
		a.issues = failures
		a.status.Set(fmt.Sprintf("%d 项操作未完成，草稿已保留", len(failures)))
		a.modal.Set("errors")
	} else if restore {
		a.status.Set("已恢复上次保存前的备份")
	} else if quitAfterSave && a.dirty.PeekLen() == 0 {
		a.exit()
		return
	} else {
		a.status.Set(fmt.Sprintf("已保存 %d 首曲目", len(results)))
	}
	a.enqueue(nil)
}
