package desktop

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"

	"tagtune/internal/audio"
	"tagtune/internal/editor"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/apptest"
	"github.com/egoist/mygo/ui"
)

func TestMain(m *testing.M) {
	os.Exit(apptest.Run(m))
}

func TestQuitWindowAndApplication(t *testing.T) {
	apptest.Reset()
	a, tt := tester(t)
	a.window = mygo.NewWindow(mygo.WindowOptions{Title: "TagTune"})
	t.Cleanup(a.window.Destroy)
	a.window.OnClose(a.close)
	a.quit = a.window.Close
	a.window.Close()
	until(t, tt, func() bool { return !a.askingQuit && len(apptest.Dialogs()) == 1 })
	if a.window.IsDestroyed() || apptest.Dialogs()[0].Message.Parent != a.window {
		t.Fatal("取消关闭窗口后应保留当前工作区")
	}
	a.add([]audio.Track{{Path: "test.wav"}})
	a.files.Peek()[0].Set("ARTIST", "草稿")
	a.changed(a.files.Peek(), true)
	tt.Frame()
	apptest.AnswerMessage(mygo.MessageResult{Button: 2})
	mygo.App.Quit()
	until(t, tt, func() bool { return a.modal.Peek() == "saveAndQuit" })
	if a.window.IsDestroyed() || len(apptest.Dialogs()) != 2 || !tt.HasText("草稿") {
		t.Fatal("退出应用时没有显示草稿预览", tt.Texts())
	}
	click(t, tt, "取消")
	apptest.AnswerMessage(mygo.MessageResult{Button: 1})
	a.window.Close()
	until(t, tt, a.window.IsDestroyed)
	if len(apptest.Dialogs()) != 3 {
		t.Fatal("确认放弃后重复提示")
	}
}

func TestQuitPrompt(t *testing.T) {
	a, tt := tester(t)
	exits := 0
	a.quit = func() { exits++ }
	opts := a.quitPrompt()
	if !slices.Equal(opts.Buttons, []string{"取消", "退出"}) || opts.DefaultButton != 0 || opts.CancelButton != 0 {
		t.Fatal(opts)
	}
	a.answerQuit(opts.CancelButton, a.revision.Peek())
	if exits != 0 {
		t.Fatal("取消后退出")
	}
	a.askingQuit = true
	e := &mygo.CloseEvent{Quitting: true}
	a.close(e)
	if !e.DefaultPrevented() {
		t.Fatal("重复的退出请求绕过确认")
	}
	a.askingQuit = false
	old := a.revision.Peek()
	a.add([]audio.Track{{Path: "1.wav"}, {Path: "2.wav"}})
	for _, d := range a.files.Peek() {
		d.Set("TITLE", "草稿")
	}
	a.changed(a.files.Peek(), true)
	tt.Frame()
	a.answerQuit(1, old)
	if exits != 0 {
		t.Fatal("确认过程中产生的新草稿被丢弃")
	}
	opts = a.quitPrompt()
	if !strings.Contains(opts.Message, "2 首") || !slices.Equal(opts.Buttons, []string{"取消", "放弃并退出", "查看更改并保存…"}) ||
		!slices.Equal(opts.DestructiveButtons, []int{1}) || opts.DefaultButton != 0 || opts.CancelButton != 0 {
		t.Fatal(opts)
	}
	a.answerQuit(1, a.revision.Peek())
	e = &mygo.CloseEvent{Quitting: true}
	a.close(e)
	if exits != 1 || e.DefaultPrevented() {
		t.Fatal("确认退出后再次拦截")
	}
}

func TestQuitDuringActivity(t *testing.T) {
	a, tt := tester(t)
	a.quit = func() { t.Fatal("意外退出") }
	a.writing.Set(true)
	e := &mygo.CloseEvent{}
	a.close(e)
	if !e.DefaultPrevented() || a.askingQuit {
		t.Fatal("写入时应延后退出")
	}
	a.writing.Set(false)
	a.add([]audio.Track{{Path: "1.wav"}})
	a.files.Peek()[0].Set("TITLE", "草稿")
	a.changed(a.files.Peek(), true)
	a.scanning.Set(true)
	stopped := false
	a.cancelScan = func() { stopped = true }
	a.answerQuit(0, a.revision.Peek())
	if stopped {
		t.Fatal("取消退出中断了导入")
	}
	a.answerQuit(2, a.revision.Peek())
	tt.Frame()
	if !stopped || !tt.HasText("后退出？") {
		t.Fatal(tt.Texts())
	}
	click(t, tt, "确认覆盖并保存")
	if a.writing.Peek() || a.modal.Peek() != "saveAndQuit" {
		t.Fatal("导入尚未停止就开始写入")
	}
}

func TestQuitReview(t *testing.T) {
	for _, scenario := range []string{"确认保存", "取消", "按 Esc", "外部修改", "新增草稿"} {
		t.Run(scenario, func(t *testing.T) {
			a, tt := tester(t)
			exited := false
			a.quit = func() { exited = true }
			path, raw := sample(t)
			track, err := audio.Read(path)
			if err != nil {
				t.Fatal(err)
			}
			a.add([]audio.Track{track})
			tt.Frame()
			click(t, tt, "编辑标题")
			tt.Type("夜航")
			a.answerQuit(2, a.revision.Peek())
			tt.Frame()
			if exited || !tt.HasText("后退出？") || !tt.HasText("夜航") {
				t.Fatal(tt.Texts())
			}
			switch scenario {
			case "取消", "按 Esc":
				if scenario == "取消" {
					click(t, tt, "取消")
				} else {
					tt.Key(0, ui.KeyEscape)
				}
				b, err := os.ReadFile(path)
				if err != nil || !bytes.Equal(b, raw) || exited || a.dirty.PeekLen() != 1 || a.modal.Peek() != "" {
					t.Fatal("取消退出预览改变了草稿或原文件", err, tt.Texts())
				}
				click(t, tt, "保存")
			case "外部修改":
				raw[len(raw)-1]++
				if err := os.WriteFile(path, raw, 0600); err != nil {
					t.Fatal(err)
				}
			case "新增草稿":
				a.add([]audio.Track{{Path: "new.wav"}})
				d := a.files.Peek()[1]
				d.Set("TITLE", "另一首")
				a.changed([]*editor.Draft{d}, true)
			}
			click(t, tt, "确认覆盖并保存")
			until(t, tt, func() bool { return !a.writing.Peek() })
			if exited != (scenario == "确认保存") {
				t.Fatal("退出状态错误", tt.Texts())
			}
			if scenario == "外部修改" {
				if a.dirty.PeekLen() != 1 || !tt.HasText("已被其他程序修改") {
					t.Fatal(tt.Texts())
				}
				return
			}
			saved, err := audio.Read(path)
			if err != nil || !slices.Equal(saved.Tags["TITLE"], []string{"夜航"}) {
				t.Fatal(saved.Tags, err)
			}
			if scenario == "新增草稿" && a.dirty.PeekLen() != 1 {
				t.Fatal("未保留新增草稿")
			}
		})
	}
}
