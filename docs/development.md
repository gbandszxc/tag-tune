# 开发与构建

TagTune 使用 Go 和 [MyGo Native UI](https://github.com/egoist/mygo)。MyGo 不使用 cgo，项目也没有前端构建步骤；Go 工具依赖在 `go.mod` 中固定为 [MyGo v1.0.0-beta.14](https://github.com/egoist/mygo/releases/tag/v1.0.0-beta.14)，Go 版本为 1.27.5。

## 环境要求

- Go 1.27.5 或兼容版本。
- macOS、Windows 或 Linux 桌面环境；Linux 运行需要 GTK 4.14+。
- 可选：FFmpeg（额外的音频流对照测试）、Python 3（运行界面预览服务）。
- 不需要提前安装 MyGo CLI：通过 `go tool mygo` 使用 `go.mod` 固定的版本。

开发验证产生的临时文件统一放在仓库根目录的 `tmp/` 下，该目录已在 `.gitignore` 中忽略。

## 开发脚本

`./dev.sh` 无参数或加 `-h` 显示帮助。脚本会切换到仓库根目录，无效参数返回 2。

| 命令 | 行为 |
| --- | --- |
| `./dev.sh install` | 下载并校验 Go 依赖 |
| `./dev.sh dev [start\|stop\|restart]` | 后台运行 MyGo 桌面开发版和预览服务，默认启动。停止时只连带关闭它自己启动的预览 |
| `./dev.sh frontend [start\|stop\|restart]` | 单独管理原生界面截图预览，默认启动。在 [本机预览页](http://127.0.0.1:9961/) 查看，修改代码后刷新页面 |
| `./dev.sh check` | 执行 MyGo doctor、MyGo vet 和 Go vet |
| `./dev.sh test` | 运行离线测试及竞态检查 |
| `./dev.sh test-live` | 串行联网测试音乐源与 GitHub 发布页 |
| `./dev.sh test-ui` | 运行桌面测试，截图保存在 `tmp/previews/current/` |
| `./dev.sh build [release\|debug]` | 默认打包 release，产物分别位于 `build/release/darwin-arm64/` 和 `build/debug/darwin-arm64/` |
| `./dev.sh logs [app\|子命令] [-f\|--follow]` | 查看末尾 100 行，加 `-f` 持续跟踪。默认 `app` 与 `dev` 共用日志 |

TagTune 使用原生 UI。预览服务用 Python 3 在本机提供 `tmp/previews/frontend/` 中的截图，交互请在桌面开发版中验证。命令日志保存在 `tmp/logs/`，再次运行同一命令时覆盖。

## 直接运行 Go 命令

以下示例在 macOS arm64 上从仓库根目录运行：

```sh
mkdir -p tmp/_work tmp/logs tmp/samples tmp/previews
TMPDIR="$PWD/tmp/_work" go mod download
TMPDIR="$PWD/tmp/_work" go test -race ./...
TMPDIR="$PWD/tmp/_work" go vet ./...
TMPDIR="$PWD/tmp/_work" go run .
TMPDIR="$PWD/tmp/_work" go tool mygo build -platform darwin/arm64
```

构建产物位于 `build/darwin-arm64/`，包含 `TagTune.app` 和 DMG。默认使用本机临时签名，未经过 Developer ID 签名与 Apple 公证。其他平台可以用 `go tool mygo build -platform <系统/架构>` 交叉编译打包。

## 测试

普通测试无需联网，FFmpeg 可用于额外的音频流对照。联网测试会使用公开曲名访问各音乐源，并检查 GitHub 发布页。测试 APE 和 DSF 前，将 [TagLib v2.1.1 tests/data](https://github.com/taglib/taglib/tree/v2.1.1/tests/data) 中的 `mac-399.ape`、`mac-399-tagged.ape`、`empty10ms.dsf` 放入 `tmp/samples/taglib/`。

```sh
TMPDIR="$PWD/tmp/_work" TAGTUNE_LIVE=1 go test -count=1 -run TestLive ./internal/provider ./internal/desktop ./internal/update
TMPDIR="$PWD/tmp/_work" TAGTUNE_TAGLIB_TESTDATA="$PWD/tmp/samples/taglib" go test -count=1 -run TestTagLibSamples ./internal/audio
TMPDIR="$PWD/tmp/_work" TAGTUNE_PREVIEWS="$PWD/tmp/previews/current" go test -count=1 -run 'TestRender|TestMatchCoverPreview' ./internal/desktop
TMPDIR="$PWD/tmp/_work" go test -bench BenchmarkScan -benchmem -run '^$' ./internal/editor
```

## 持续集成与发版

发布由 `.github/workflows/release.yml` 完成，触发方式为仓库 **Actions → Release → Run workflow**，输入 semver 版本号（如 `0.1.5`）。可选勾选 `skip_macos`（默认关闭）以跳过 macOS 打包，不分配 macOS Runner。

### 发版步骤

1. 更新 `mygo.json` 中的 `version`。
2. 新建 `docs/releases/<版本>.md` 作为 Release 说明。
3. 提交并推送到 `main`，然后在 Actions 手动运行 Release 工作流并输入相同版本号。
4. 等待构建与发布任务完成；Release 会以 `v<版本>` 标签创建，或在同一提交的现有 Release 上续传缺失附件。

工作流包含三个阶段：

- **validate**：校验版本号格式、`mygo.json` 版本与发布说明是否存在且一致。
- **test**：在 Linux 和 Windows 上运行离线核心测试（`internal/audio`、`internal/editor`、`internal/update`）。
- **build / release**：默认并行构建六个目标，跳过 macOS 时构建四个目标；所选构建全部成功后无损发布。

| 目标 | Runner | 产物 |
| --- | --- | --- |
| `windows/amd64`、`windows/arm64` | `windows-latest` | `tagtune-setup-<版本>-<架构>.exe`（NSIS，当前用户安装） |
| `darwin/universal`、`darwin/arm64` | `macos-15` | 通用和 ARM64 DMG |
| `linux/amd64`、`linux/arm64` | `ubuntu-22.04`、`ubuntu-22.04-arm` | `.deb`、`.rpm` |

Linux 包要求 GTK 4.14+；Windows 安装包未签名；未配置 Apple Developer ID 时 macOS 使用 ad hoc 签名。重复运行同一版本不会删除 Release、移动 Tag 或覆盖已上传成功的附件。首次发布先创建草稿，全部所需附件上传验证通过后才转为正式 Release；上传失败时保留草稿和成功附件，再运行即可续传。已发布的 Release 在续传过程中保持可用，下载表根据实际附件刷新，并保留生成区块以外的原有说明。仅清理同名且零字节的失败上传占位附件。

同一版本必须对应同一 Git 提交；Tag 指向不同提交时拒绝发布，若要发布修复后的不同代码请升级版本号。先勾选 `skip_macos` 发布 Windows/Linux 后，可在**相同提交**取消勾选再次运行，补齐 macOS 安装包；已发布的 macOS 附件也不会因跳过构建而丢失。若需要复用已成功的构建任务，可在 Actions 选择 Re-run failed jobs（构建产物保留 7 天）；产物过期后重新运行全部任务。

应用构建通过 `mygo.json` 的 `resources` 配置把 `THIRD_PARTY_NOTICES.md` 与 `licenses/` 复制到每个平台的应用资源中；发布任务还会把第三方声明与许可证文本作为 Release 附件上传。第三方依赖核对、源码获取和 LGPL-2.1 重建步骤见 [第三方许可与 LGPL 合规](licensing.md)。
