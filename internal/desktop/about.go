package desktop

import (
	"context"
	"fmt"
	"runtime"

	"tagtune/internal/update"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func platformName() string {
	switch runtime.GOOS {
	case "darwin":
		return "macOS"
	case "windows":
		return "Windows"
	case "linux":
		return "Linux"
	default:
		return runtime.GOOS
	}
}

func (a *workspace) aboutPanel(panel ui.Element, checkNow bool) {
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	version := mygo.App.Version()
	working := ui.NewSignal(false)
	message := ui.NewSignal("手动检查时才会访问 GitHub 发布页。")
	release := ui.NewSignal(update.Release{})
	open := func(url string) {
		if err := mygo.Shell.OpenExternal(url); err != nil {
			message.Set("无法打开浏览器，请检查默认浏览器设置。")
		}
	}
	check := func() {
		if ctx.Err() != nil || working.Peek() {
			return
		}
		working.Set(true)
		release.Set(update.Release{})
		message.Set("正在检查更新…")
		go func() {
			next, err := update.Check(ctx, version)
			a.ctx.Post(func() {
				if ctx.Err() != nil || a.closing {
					return
				}
				working.Set(false)
				switch {
				case err != nil:
					message.Set(err.Error())
				case next.Version() == "":
					message.Set("未发现适用于当前设备的更高版本。")
				default:
					release.Set(next)
					message.Set("发现新版本 " + next.Version())
				}
			})
		}()
	}
	panel.Label("关于 TagTune").Style(s.Width(420))
	ui.Row().Style(line, s.Gap(12)).Children(func() {
		ui.Image(mark).Style(s.Width(64), s.Height(64))
		ui.Column().Style(s.Gap(5)).Children(func() {
			ui.Text("TagTune").Style(heading)
			ui.Text(fmt.Sprintf("版本 %s  ·  %s %s", version, platformName(), runtime.GOARCH)).Style(muted)
		})
	})
	rule()
	ui.Row().Style(line, s.Height(30)).Children(func() {
		ui.Text(message).Style(grow, oneLine).TooltipTruncated()
		ui.Show(func() bool { return release.Get().Version() != "" }, func() {
			ui.Button("查看发布页").OnClick(func() { open(release.Peek().URL()) })
		})
	})
	ui.Row().Style(line).Children(func() {
		ui.Button("查看项目源码").OnClick(func() { open(update.SourceURL) })
		ui.Spacer()
		ui.Button("检查更新").Disabled(working).OnClick(check)
		ui.PrimaryButton("关闭").OnClick(a.dismiss)
	})
	if checkNow {
		a.ctx.Post(check)
	}
}
