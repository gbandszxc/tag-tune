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
4. 等待构建与发布任务完成；Release 会以 `v<版本>` 标签创建，或在同版本的现有 Release 上安全替换本次生成的附件。

工作流包含三个阶段：

- **validate**：校验版本号格式、`mygo.json` 版本与发布说明是否存在且一致。
- **test**：在 Linux 和 Windows 上运行离线核心测试（`internal/audio`、`internal/editor`、`internal/update`）。
- **build / release**：默认并行构建六个目标，跳过 macOS 时构建四个目标；所选构建全部成功后无损发布。

| 目标 | Runner | 产物 |
| --- | --- | --- |
| `windows/amd64`、`windows/arm64` | `windows-latest` | `tagtune-setup-<版本>-<架构>.exe`（NSIS，当前用户安装） |
| `darwin/universal`、`darwin/arm64` | `macos-15` | 通用和 ARM64 DMG |
| `linux/amd64`、`linux/arm64` | `ubuntu-22.04`、`ubuntu-22.04-arm` | `.deb`、`.rpm` |

Linux 包要求 GTK 4.14+；Windows 安装包未签名；未配置 Apple Developer ID 时 macOS 使用 ad hoc 签名。重复运行同一版本不会删除 Release。发布任务先将内容发生变化的附件上传到独立暂存名称并校验 SHA-256，再将原附件改名备份、新附件改回正式名称；缺失附件直接补齐，内容一致的附件不重复上传。所有本次选定的附件校验通过后，使用 Git 的 force-with-lease 更新 Tag 指向本次构建提交（如已一致则不移动）；发布说明更新成功后清理备份和暂存附件。首次发布先创建草稿，验证完成后转为正式 Release。若中途失败，保留备份和暂存附件，重试可恢复缺失的正式附件并继续。GitHub 不支持多附件与 Tag 的原子交换，改名切换阶段原下载地址可能短暂不可用，且新旧附件可能暂时并存。

先勾选 `skip_macos` 发布 Windows/Linux 后，可取消勾选再运行以补齐或替换 macOS 安装包；跳过 macOS 时原 DMG 不被替换，可能来自较早提交，发布说明会提示。若需要复用已成功的构建任务，可在 Actions 选择 Re-run failed jobs（构建产物保留 7 天）；产物过期后重新运行全部任务。

应用构建通过 `mygo.json` 的 `resources` 配置把 `THIRD_PARTY_NOTICES.md` 与 `licenses/` 复制到每个平台的应用资源中；发布任务还会把第三方声明与许可证文本作为 Release 附件上传。第三方依赖核对、源码获取和 LGPL-2.1 重建步骤见 [第三方许可与 LGPL 合规](licensing.md)。
