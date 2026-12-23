# TagTune

TagTune 是支持 macOS、Windows 和 Linux 的中文音乐标签编辑器。使用 [MyGo Native UI](https://github.com/egoist/mygo/tree/v1.0.0-beta.14/docs/ui) 和 [go-taglib](https://github.com/sentriz/go-taglib)。普通编辑在本地完成，应用运行时无需安装 Go、TagLib、FFmpeg 或其他后台服务。

快捷键说明以 macOS 为例：Windows 和 Linux 使用 Ctrl 替代 ⌘、Shift 替代 ⇧。

## 开始整理

1. 把文件或目录拖入窗口。也可用 ⌘O 添加文件、⇧⌘O 添加目录。导入时会检查文件头、容器和音轨，扩展名有误或缺失也能识别。扫描目录时会跳过隐藏项、备份目录、符号链接和普通非音频文件。
2. 在右侧表格中选曲。按住 ⌘ 加选，按住 ⇧ 连选。⌘F 搜索标题、艺术家、专辑或文件名。在「管理」里可显示文件名与目录列、全选可见曲目或从列表移除曲目。
3. 在左侧编辑标签、歌词和自定义字段。多值标签用分号分隔，歌词、注释和描述保留分号。多选时，不同的值显示为「多个值，留空不变」，点「清空」才会统一删除该字段。
4. 将 JPEG、PNG 或 GIF 拖到封面区域，或点「选择封面」。点「更多」可以导出原尺寸图片、移除或还原封面。在「歌词」页可以粘贴歌词，或拖入外置歌词和字幕。
5. 点「撤销」可回退所选曲目的上一次修改。⌘S 打开所有草稿的差异预览，**包含筛选后隐藏的曲目**。核对文件路径、新旧值后点击「确认覆盖并保存」。仅修改文件名时，按钮为「确认重命名」。取消或按 Esc 只关闭预览。

关闭窗口、按 ⌘W 或 ⌘Q 都会先要求确认。有草稿时，选择「查看更改并保存…」会打开覆盖预览。确认写入且全部保存成功后才退出。取消或保存失败会保留未保存的草稿。选择「放弃并退出」会丢弃草稿。写入期间无法退出。

草稿和撤销历史只保存在内存中，强制退出或系统结束会话时可能丢失。曲目表只管理本次打开的文件，从列表移除不会删除磁盘文件。

### 歌词与字幕

选中曲目，在左侧「歌词」页拖入一个文件或点「导入歌词…」。SRT、ASS、SSA、WebVTT（.vtt）字幕会自动转为带时间标签的 LRC。外置 LRC 保留原有时间标签和元信息，TXT 可作为普通歌词导入。**多选时，同一份歌词会应用到所有选中的曲目。** 导入只更新草稿，核对后按 ⌘S 并确认，才写入音乐文件的内嵌歌词。整个过程离线完成。

单选曲目，点「转换与导出…」可预览并导出 LRC、SRT、ASS、SSA、VTT 或 TXT。存在未保存的歌词修改时，可以在草稿和原内嵌歌词间切换。导出会另存为新文件，遇到重名会提示改名，音频和草稿保持原样。

也可以通过「文件 → 歌词与字幕转换…」直接拖入外置文件，无需先导入音乐。选中曲目时，转换为 LRC 后还可以点「应用到草稿」。支持 UTF-8 和带 BOM 的 UTF-16 输入，外置文件上限为 2 MiB，输出使用 UTF-8。长内容只截取预览，导出保留全文。

- 生成 LRC 时，同一时刻的双语歌词共用时间标签，停顿和末尾会加空时间标签。字幕样式、排版、特效和重叠对白各自的结束时间无法在普通 LRC 中完整保留。
- 从 LRC 导出字幕会合并同一时刻的多行文字，并使用下一个时间标签作为结束时间。末句缺少结束标记时优先使用曲目时长，时长不可用或早于末句时延长 5 秒。ASS 和 SSA 使用默认样式，精度为 10 毫秒。
- 无时间轴的纯文本可以直接导出 TXT，转成定时字幕前需添加如 `[00:12.50]` 的时间标签。

### 批量工具

用 ⌘B 打开工具。所有操作只生成草稿。

| 操作 | 示例 |
| --- | --- |
| 正则替换 | 在 TITLE 中用 `^[0-9]+\s*-\s*` 匹配并移除曲名前的编号。替换文本支持 `$1` 等捕获组。 |
| 文件名提取标签 | 对 `Mira - 夜航.flac` 使用 `{ARTIST} - {TITLE}`。 |
| 用标签重命名 | 使用 `{TRACKNUMBER} - {TITLE}`。自动保留扩展名，限制在原目录内，遇到重名拒绝覆盖。 |
| 疑似重复 | 在右侧筛选标题和艺术家相同、时长相差不超过 2 秒的曲目。 |

### 修正扩展名

扩展名缺失或与实际封装不符时，曲目表的「格式」列会显示警告。选择「扩展名异常」可逐行查看封装、编码与建议的扩展名。例如，MP4 封装的 FLAC 音频会建议从 `.flac` 改为 `.m4a`，原生 FLAC 文件仍使用 `.flac`。大小写差异及兼容的常用后缀不会触发警告。

点「批量修正扩展名」可将**当前搜索和筛选结果**中的异常项加入草稿。只处理部分曲目时，选中它们，右键选择「修正所选扩展名」。时钟图标表示已加入草稿，仍可撤销。点「保存」核对原名、新名和扩展名，确认后才会改名。

仅改名时不转码，不改写文件内容，也不创建新的音频副本。已有备份会同步改名。发现同名文件或备份时会提示冲突，避免覆盖。

### 在线匹配

选中曲目，打开「在线匹配」。点击「搜索」或「开始匹配」后才联网。检索使用曲名、艺术家等文本，标题缺失时会用文件名推断。不会上传本地音频、封面或目录。

单首匹配时，右侧会加载当前候选的专辑封面。切换候选会取消上一次预览请求。勾选「使用此封面」并点击「应用到草稿」，才会将预览对应的原图加入草稿。标签中已有值的字段默认不勾选。封面加载失败时可以重试，也可继续选择标签。多选时仅为评分达到 85 分的曲目补齐缺失字段。匹配评分用于排序，仍需核对版本和曲目。

| 来源 | 标签 | 封面 | 歌词 |
| --- | --- | --- | --- |
| 网易云音乐、QQ 音乐 | 支持 | 支持 | 有翻译时合并双语歌词 |
| iTunes | 支持 | 不提供 | 向 LRCLIB 查找 |
| LRCLIB | 基础信息 | 不提供 | 优先同步歌词 |

各平台的可用性受地区、限流与上游接口变动影响。单个来源失败时仍会展示其他来源的候选。

## 关于与检查更新

在「TagTune → 关于 TagTune」中查看当前版本和架构。「查看项目源码」会用默认浏览器打开 [TagTune 仓库](https://github.com/gbandszxc/tag-tune)。

点击「检查更新」或直接选择「TagTune → 检查更新…」才会访问 [GitHub 发布页](https://github.com/gbandszxc/tag-tune/releases)，不发送曲库信息。关闭对话框或按 Esc 可取消检查。发现适用的新版本后，点「查看发布页」自行下载，不会自动替换应用。

检查先读取 GitHub 最新正式版，缺少当前平台安装包时再查看发布列表首页。只接受高于当前版本的三段式稳定标签（如 `v1.2.3` 或 `1.2.3`），并核对当前平台的附件名：macOS 为 `tagtune-<版本>-arm64.dmg` 或 `tagtune-<版本>.dmg`，Windows 为 `tagtune-setup-<版本>-<架构>.exe`，Linux 为 `tagtune_<版本>_<架构>.deb`。未发布、没有适用的新版和检查失败会分别提示。

## 文件保护与限制

- 支持 MP3、MP2、ADTS AAC、FLAC、APE、WAV、AIFF、WavPack、WMA、DSF，以及 Ogg 容器中的 Vorbis、Opus 和 FLAC，MP4 音频容器中的 AAC、ALAC 和 [FLAC](https://github.com/xiph/flac/blob/master/doc/isoflac.txt)。表格显示实际识别的格式，指向格式栏可查看容器和编码。
- 写入标签和封面保留原文件名、扩展名和编码。带视频轨的 MP4、ASF 会被跳过。部分 WMA 文件无法保存多值艺术家或自定义字段。分片 MP4 如果使用无法安全移动的绝对偏移，保存时会取消覆盖。
- 确认写入标签或封面后，TagTune 在原目录的隐藏备份目录里创建工作副本，macOS 优先使用 APFS 克隆，Linux 优先使用 reflink。写入后回读标签和内嵌图片，比较音频数据摘要与技术参数，再通过系统原子替换完成写入：macOS 和 Linux 使用原子交换，Windows 使用 ReplaceFile。检测到原件已被其他程序修改、回读不一致或卷不支持所需操作时会拒绝覆盖。
- 每首保存过标签或封面的曲目保留一份最近的完整原件，位于同级 `.tagtune-backups/`。右键曲目选择「恢复上次保存前的备份」并确认可交换当前文件与备份。恢复保留当前文件名。罕见私有帧和格式扩展无法穷尽验证，珍贵曲库仍应独立备份。
- 批量保存按文件处理，已成功的曲目不会因其他文件失败而撤回。单曲同时改标签与文件名时先写标签再改名，若后一步失败，改名会保留为草稿。

## 构建与验证

项目通过 Go 工具依赖固定 [MyGo v1.0.0-beta.14](https://github.com/egoist/mygo/releases/tag/v1.0.0-beta.14)，使用 Go 1.27.5。在 macOS arm64 上从仓库根目录运行以下命令。临时文件、日志、样本和测试截图统一放在已忽略的 `tmp/` 下。

### 开发脚本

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

### 直接运行 Go 命令

```sh
mkdir -p tmp/_work tmp/logs tmp/samples tmp/previews
TMPDIR="$PWD/tmp/_work" go mod download
TMPDIR="$PWD/tmp/_work" go test -race ./...
TMPDIR="$PWD/tmp/_work" go vet ./...
TMPDIR="$PWD/tmp/_work" go run .
TMPDIR="$PWD/tmp/_work" go tool mygo build -platform darwin/arm64
```

构建产物位于 `build/darwin-arm64/`，包含 `TagTune.app` 和 DMG。默认使用本机临时签名，未经过 Developer ID 签名与 Apple 公证。

CI 使用 `.github/workflows/release.yml` 为 macOS 通用与 Apple Silicon、Windows x64 / ARM64、Linux x64 / ARM64 生成安装包。在仓库 Actions 手动运行 Release 并输入版本号，工作流先核对 `mygo.json` 与 `docs/releases/<版本>.md`，再构建并在全部成功后覆盖发布 `v<版本>` Release。Linux 包要求系统提供 GTK 4.14+；Windows 安装包未签名；未配置 Apple Developer ID 时 macOS 包使用 ad hoc 签名。

普通测试无需联网，FFmpeg 可用于额外的音频流对照。下列测试按需开启，联网测试会使用公开曲名访问各音乐源，并检查 GitHub 发布页。测试 APE 和 DSF 前，将 [TagLib v2.1.1 tests/data](https://github.com/taglib/taglib/tree/v2.1.1/tests/data) 中的 `mac-399.ape`、`mac-399-tagged.ape`、`empty10ms.dsf` 放入 `tmp/samples/taglib/`。

```sh
TMPDIR="$PWD/tmp/_work" TAGTUNE_LIVE=1 go test -count=1 -run TestLive ./internal/provider ./internal/desktop ./internal/update
TMPDIR="$PWD/tmp/_work" TAGTUNE_TAGLIB_TESTDATA="$PWD/tmp/samples/taglib" go test -count=1 -run TestTagLibSamples ./internal/audio
TMPDIR="$PWD/tmp/_work" TAGTUNE_PREVIEWS="$PWD/tmp/previews/current" go test -count=1 -run 'TestRender|TestMatchCoverPreview' ./internal/desktop
TMPDIR="$PWD/tmp/_work" go test -bench BenchmarkScan -benchmem -run '^$' ./internal/editor
```
