package desktop

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"tagtune/internal/audio"
	"tagtune/internal/editor"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	"github.com/egoist/mygo/ui"
)

type workspace struct {
	window                           *mygo.Window
	ctx                              *ui.Context
	files                            *ui.Signal[[]*editor.Draft]
	paths                            map[string]bool
	selection                        *ui.Set[*editor.Draft]
	dirty                            *ui.Set[*editor.Draft]
	revision, inspector, tab, filter *ui.Signal[int]
	query, status, modal             *ui.Signal[string]
	writing                          *ui.Signal[bool]
	scanning                         *ui.Signal[bool]
	cancelScan                       context.CancelFunc
	pending                          []string
	issues                           []string
	search                           *ui.TextInputElement
	lyricRequest                     uint64
	askingQuit, closing              bool
	quit                             func()
}

func newWorkspace() *workspace {
	return &workspace{
		files:     ui.NewSignalFunc([]*editor.Draft(nil), nil),
		paths:     make(map[string]bool),
		selection: ui.NewSet[*editor.Draft](),
		dirty:     ui.NewSet[*editor.Draft](),
		revision:  ui.NewSignal(0),
		inspector: ui.NewSignal(0),
		tab:       ui.NewSignal(0),
		filter:    ui.NewSignal(filterAll),
		query:     ui.NewSignal(""),
		status:    ui.NewSignal(""),
		modal:     ui.NewSignal(""),
		writing:   ui.NewSignal(false),
		scanning:  ui.NewSignal(false),
		quit:      mygo.App.Quit,
	}
}

func Run(args []string) error {
	a := newWorkspace()
	for _, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			a.pending = append(a.pending, arg)
		}
	}
	mygo.App.SetName("TagTune")
	mygo.App.SetLanguages("zh-Hans")
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		if e.SessionEnding {
			a.closing = true
		}
	})
	mygo.App.OnOpenFile(func(path string) {
		a.enqueue([]string{path})
	})
	mygo.App.WhenReady(func() {
		a.window = mygo.NewWindow(mygo.WindowOptions{
			Title: "TagTune", Width: 1160, Height: 760, MinWidth: 920, MinHeight: 620,
			StateKey: "library", TitleBarStyle: mygo.TitleBarHiddenInset, TitleBarHeight: 54,
			Content: ui.View(a.view),
		})
		a.window.OnFileDrop(func(e *mygo.FileDropEvent) { a.enqueue(e.Paths) })
		a.window.OnClose(a.close)
		a.window.OnClosed(func() {
			if a.cancelScan != nil {
				a.cancelScan()
			}
		})
		mygo.App.SetMenu(a.menu())
	})
	return mygo.App.Run()
}

func (a *workspace) menu() *mygo.Menu {
	item := func(label, shortcut string, action func()) *mygo.MenuItem {
		return &mygo.MenuItem{Label: label, Accelerator: shortcut, Click: func(*mygo.MenuItem, *mygo.Window) {
			if a.ctx != nil && !a.busy() {
				a.ctx.Post(func() {
					if !a.busy() {
						action()
					}
				})
			}
		}}
	}
	return mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu, Submenu: []*mygo.MenuItem{
			item("关于 TagTune", "", func() { a.modal.Set("about") }),
			item("检查更新…", "", func() { a.modal.Set("checkUpdate") }),
			mygo.Separator(), {Role: mygo.RoleServices}, mygo.Separator(),
			{Role: mygo.RoleHide}, {Role: mygo.RoleHideOthers}, {Role: mygo.RoleUnhide},
			mygo.Separator(), {Role: mygo.RoleQuit},
		}},
		{Label: "文件", Submenu: []*mygo.MenuItem{
			item("添加文件…", "CmdOrCtrl+O", func() { a.pick(false) }),
			item("添加目录…", "CmdOrCtrl+Shift+O", func() { a.pick(true) }),
			item("歌词与字幕转换…", "", a.openConverter),
			mygo.Separator(),
			item("保存全部更改…", "CmdOrCtrl+S", a.review),
			item("从备份恢复…", "", a.askRestore),
			mygo.Separator(), {Role: mygo.RoleClose},
		}},
		{Role: mygo.RoleEditMenu},
		{Label: "曲目", Submenu: []*mygo.MenuItem{
			item("搜索曲目", "CmdOrCtrl+F", func() { a.search.Focus() }),
			item("选择所有可见曲目", "CmdOrCtrl+Shift+A", a.selectVisible),
			item("撤销所选曲目的上次修改", "CmdOrCtrl+Alt+Z", a.undo),
			item("批量工具…", "CmdOrCtrl+B", func() { a.openSelected("batch") }),
			item("在线匹配…", "CmdOrCtrl+Shift+M", func() { a.openSelected("match") }),
			item("从列表移除", "CmdOrCtrl+Backspace", a.remove),
		}},
		{Role: mygo.RoleWindowMenu},
	})
}

func (a *workspace) close(e *mygo.CloseEvent) {
	if a.closing {
		return
	}
	e.PreventDefault()
	if a.writing.Peek() {
		a.status.Set("正在写入文件，请等待写入完成后再退出")
		return
	}
	if a.askingQuit || a.ctx == nil {
		return
	}
	a.askingQuit = true
	revision := a.revision.Peek()
	opts := a.quitPrompt()
	go func() {
		r, err := mygo.Dialog.Message(opts)
		a.ctx.Post(func() {
			a.askingQuit = false
			if err != nil {
				a.status.Set(err.Error())
				return
			}
			a.answerQuit(r.Button, revision)
		})
	}()
}

func (a *workspace) quitPrompt() mygo.MessageOptions {
	opts := mygo.MessageOptions{
		Parent: a.window, Type: mygo.MessageQuestion, Message: "退出 TagTune？",
		Detail: "没有待保存的更改。", Buttons: []string{"取消", "退出"},
		DefaultButton: 0, CancelButton: 0,
	}
	if n := a.dirty.PeekLen(); n > 0 {
		opts.Type = mygo.MessageWarning
		opts.Message = fmt.Sprintf("还有 %d 首曲目未保存", n)
		opts.Detail = "放弃并退出会丢失这些草稿。你可以先查看更改，确认保存后再退出。"
		opts.Buttons = []string{"取消", "放弃并退出", "查看更改并保存…"}
		opts.DestructiveButtons = []int{1}
		if a.scanning.Peek() {
			opts.Detail += "退出或查看更改都会停止当前导入。"
		}
	} else if a.scanning.Peek() {
		opts.Detail += "退出会停止当前导入。"
	}
	return opts
}

func (a *workspace) answerQuit(button, revision int) {
	if button == 0 || a.closing || a.writing.Peek() {
		return
	}
	if revision != a.revision.Peek() {
		a.status.Set("草稿已变化，请重新确认退出")
		return
	}
	switch button {
	case 1:
		a.exit()
	case 2:
		if a.dirty.PeekLen() == 0 {
			return
		}
		if a.cancelScan != nil {
			a.cancelScan()
		}
		a.modal.Set("saveAndQuit")
	}
}

func (a *workspace) exit() {
	a.closing = true
	a.quit()
}

func (a *workspace) confirm(message, detail, action string, ok func()) {
	go func() {
		r, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent: a.window, Type: mygo.MessageWarning, Message: message, Detail: detail,
			Buttons: []string{"取消", action}, DefaultButton: 0, CancelButton: 0, DestructiveButtons: []int{1},
		})
		if err == nil && r.Button == 1 {
			a.ctx.Post(ok)
		}
	}()
}

func (a *workspace) pick(directory bool) {
	opts := mygo.OpenDialogOptions{Parent: a.window, Title: "添加音乐", Multiple: true, Directory: directory}
	go func() {
		paths, err := mygo.Dialog.Open(opts)
		a.ctx.Post(func() {
			if err != nil {
				a.status.Set(err.Error())
				return
			}
			a.enqueue(paths)
		})
	}()
}

func (a *workspace) enqueue(paths []string) {
	a.pending = append(a.pending, paths...)
	if len(a.pending) == 0 || a.ctx == nil || a.scanning.Peek() || a.busy() {
		return
	}
	paths, a.pending = a.pending, nil
	ctx, cancel := context.WithCancel(context.Background())
	a.scanning.Set(true)
	a.cancelScan = cancel
	a.status.Set("正在读取本地音乐…")
	start := len(a.paths)
	go func() {
		var batch []audio.Track
		var failures []string
		last := time.Now()
		flush := func() {
			if len(batch) == 0 {
				return
			}
			tracks := batch
			batch = nil
			last = time.Now()
			a.ctx.Post(func() { a.add(tracks) })
		}
		err := editor.Scan(ctx, paths, func(t audio.Track, err error) {
			if err != nil {
				failures = append(failures, err.Error())
				return
			}
			batch = append(batch, t)
			if len(batch) >= 1024 || time.Since(last) >= 80*time.Millisecond {
				flush()
			}
		})
		flush()
		if err != nil && ctx.Err() == nil {
			failures = append(failures, err.Error())
		}
		cancelled := ctx.Err() != nil
		cancel()
		a.ctx.Post(func() {
			a.scanning.Set(false)
			a.cancelScan = nil
			msg := fmt.Sprintf("已导入 %d 首", len(a.paths)-start)
			if cancelled {
				msg = "已停止，" + msg
			}
			if len(failures) > 0 {
				msg += fmt.Sprintf("，%d 个文件未能读取", len(failures))
				a.issues = failures
				if a.modal.Peek() == "" {
					a.modal.Set("errors")
				}
			}
			a.status.Set(msg)
			a.enqueue(nil)
		})
	}()
}

func (a *workspace) add(tracks []audio.Track) {
	rows := a.files.Peek()
	start := len(rows)
	for _, t := range tracks {
		if a.paths[t.Path] {
			continue
		}
		a.paths[t.Path] = true
		rows = append(rows, editor.New(t))
	}
	if len(rows) == start {
		return
	}
	a.files.Set(rows)
	if start == 0 && a.query.Peek() == "" && a.filter.Peek() == filterAll {
		a.selection.Replace(rows[0])
	}
}

func (a *workspace) busy() bool { return a.writing.Peek() || a.modal.Peek() != "" }

func (a *workspace) openSelected(name string) {
	if a.selection.PeekLen() != 0 && !a.busy() {
		a.modal.Set(name)
	}
}

func (a *workspace) dismiss() { a.modal.Set("") }

func (a *workspace) changed(tracks []*editor.Draft, refresh bool) {
	for _, d := range tracks {
		a.dirty.Set(d, d.Dirty())
	}
	a.revision.Set(a.revision.Peek() + 1)
	if refresh {
		a.inspector.Set(a.inspector.Peek() + 1)
	}
}

func (a *workspace) undo() {
	if a.busy() {
		return
	}
	rows := a.selection.PeekKeys()
	count := 0
	for _, d := range rows {
		if d.Undo() {
			count++
		}
	}
	if count > 0 {
		a.status.Set(fmt.Sprintf("已撤销 %d 首曲目的上一次修改", count))
	}
	a.changed(rows, true)
}

func (a *workspace) remove() {
	if a.busy() || a.scanning.Peek() || a.selection.PeekLen() == 0 {
		return
	}
	rows := a.selection.PeekKeys()
	drop := func() {
		if a.busy() {
			return
		}
		remove := make(map[*editor.Draft]bool, len(rows))
		for _, d := range rows {
			remove[d] = true
			delete(a.paths, d.Original.Path)
			a.dirty.Delete(d)
			a.selection.Delete(d)
		}
		a.files.Set(slices.DeleteFunc(slices.Clone(a.files.Peek()), func(d *editor.Draft) bool { return remove[d] }))
		a.status.Set(fmt.Sprintf("已从列表移除 %d 首，磁盘文件保持不变", len(rows)))
	}
	if slices.ContainsFunc(rows, (*editor.Draft).Dirty) {
		a.confirm("移除所选曲目并放弃草稿？", "原始音乐文件会保留在磁盘上。", "放弃并移除", drop)
		return
	}
	drop()
}

func trackTitle(d *editor.Draft) string {
	if title := d.Value("TITLE"); title != "" {
		return title
	}
	return strings.TrimSuffix(d.Name(), filepath.Ext(d.Name()))
}
