# TagTune

TagTune 是面向 Apple Silicon Mac 的中文音乐标签编辑器。使用 [MyGo Native UI](https://github.com/egoist/mygo/tree/v1.0.0-beta.14/docs/ui) 和 [go-taglib](https://github.com/sentriz/go-taglib)。普通编辑在本地完成，应用运行时无需安装 Go、TagLib、FFmpeg 或其他后台服务。

## 开始整理

1. 把文件或目录拖入窗口。也可用 ⌘O 添加文件、⇧⌘O 添加目录。导入时会检查文件头、容器和音轨，扩展名有误或缺失也能识别。扫描目录时会跳过隐藏项、备份目录、符号链接和普通非音频文件。
2. 在右侧表格中选曲。按住 ⌘ 加选，按住 ⇧ 连选。⌘F 搜索标题、艺术家、专辑或文件名。在「管理」里可显示文件名与目录列、全选可见曲目或从列表移除曲目。
3. 在左侧编辑标签、歌词和自定义字段。多值标签用分号分隔，歌词、注释和描述保留分号。多选时，不同的值显示为「多个值，留空不变」，点「清空」才会统一删除该字段。
4. 将 JPEG、PNG 或 GIF 拖到封面区域，或点「选择封面」。点「更多」可以导出原尺寸图片、移除或还原封面。歌词支持粘贴和导入 UTF-8 编码的 LRC、TXT。
5. 点「撤销」可回退所选曲目的上一次修改。⌘S 打开所有草稿的差异预览，**包含筛选后隐藏的曲目**。核对文件路径、新旧值后点击「确认覆盖并保存」。取消或按 Esc 只关闭预览。

关闭窗口、按 ⌘W 或 ⌘Q 都会先要求确认。有草稿时，选择「查看更改并保存…」会打开覆盖预览。确认写入且全部保存成功后才退出。取消或保存失败会保留未保存的草稿。选择「放弃并退出」会丢弃草稿。写入期间无法退出。

草稿和撤销历史只保存在内存中，强制退出或系统结束会话时可能丢失。曲目表只管理本次打开的文件，从列表移除不会删除磁盘文件。

### 批量工具

用 ⌘B 打开工具。所有操作只生成草稿。

| 操作 | 示例 |
| --- | --- |
| 正则替换 | 在 TITLE 中用 `^[0-9]+\s*-\s*` 匹配并移除曲名前的编号。替换文本支持 `$1` 等捕获组。 |
| 文件名提取标签 | 对 `Mira - 夜航.flac` 使用 `{ARTIST} - {TITLE}`。 |
| 用标签重命名 | 使用 `{TRACKNUMBER} - {TITLE}`。自动保留扩展名，限制在原目录内，遇到重名拒绝覆盖。 |
| 疑似重复 | 在右侧筛选标题和艺术家相同、时长相差不超过 2 秒的曲目。 |

### 在线匹配

选中曲目，打开「在线匹配」。只有点击「搜索」「开始匹配」或请求所选在线内容时才联网。检索使用曲名、艺术家等文本，标题缺失时会用文件名推断。不会上传本地音频、封面或目录。单首可选择候选和字段，已有值默认不勾选。多选时仅为评分达到 85 分的曲目补齐缺失字段。匹配评分用于排序，仍需核对版本和曲目。

| 来源 | 标签 | 封面 | 歌词 |
| --- | --- | --- | --- |
| 网易云音乐、QQ 音乐 | 支持 | 支持 | 有翻译时合并双语歌词 |
| iTunes | 支持 | 不提供 | 向 LRCLIB 查找 |
| LRCLIB | 基础信息 | 不提供 | 优先同步歌词 |

各平台的可用性受地区、限流与上游接口变动影响。单个来源失败时仍会展示其他来源的候选。

## 文件保护与限制

- 支持 MP3、MP2、ADTS AAC、FLAC、APE、WAV、AIFF、WavPack、WMA、DSF，以及 Ogg 容器中的 Vorbis、Opus 和 FLAC，MP4 音频容器中的 AAC、ALAC 和 [FLAC](https://github.com/xiph/flac/blob/master/doc/isoflac.txt)。表格显示实际识别的格式，指向格式栏可查看容器和编码。
- 写入标签和封面保留原文件名、扩展名和编码。带视频轨的 MP4、ASF 会被跳过。部分 WMA 文件无法保存多值艺术家或自定义字段。分片 MP4 如果使用无法安全移动的绝对偏移，保存时会取消覆盖。
- 确认后，TagTune 在原目录的隐藏备份目录里创建工作副本，优先使用 APFS 克隆。写入后回读标签和内嵌图片，比较音频数据摘要与技术参数，再通过 macOS 的原子交换替换文件。检测到原件已被其他程序修改、回读不一致或卷不支持所需操作时会拒绝覆盖。
- 每首保存过标签或封面的曲目保留一份最近的完整原件，位于同级 `.tagtune-backups/`。右键曲目选择「恢复上次保存前的备份」并确认可交换当前文件与备份。恢复保留当前文件名。罕见私有帧和格式扩展无法穷尽验证，珍贵曲库仍应独立备份。
- 批量保存按文件处理，已成功的曲目不会因其他文件失败而撤回。单曲同时改标签与文件名时先写标签再改名，若后一步失败，改名会保留为草稿。

## 构建与验证

项目通过 Go 工具依赖固定 [MyGo v1.0.0-beta.14](https://github.com/egoist/mygo/releases/tag/v1.0.0-beta.14)，使用 Go 1.27.5。在 macOS arm64 下运行以下命令。

```sh
go mod download
go test -race ./...
go vet ./...
go run .
go tool mygo build -platform darwin/arm64
```

构建产物位于 `build/darwin-arm64/`，包含 `TagTune.app` 和 DMG。默认使用本机临时签名，未经过 Developer ID 签名与 Apple 公证。

普通测试无需联网，FFmpeg 可用于额外的音频流对照。下列测试按需开启，联网测试会使用公开曲名访问各音乐源。APE 和 DSF 样本取自 [TagLib v2.1.1 tests/data](https://github.com/taglib/taglib/tree/v2.1.1/tests/data)。

```sh
TAGTUNE_LIVE=1 go test -count=1 -run TestLive ./internal/provider ./internal/desktop
TAGTUNE_TAGLIB_TESTDATA=/path/to/taglib/tests/data go test -count=1 -run TestTagLibSamples ./internal/audio
TAGTUNE_PREVIEWS="$PWD/build/previews" go test -count=1 -run TestRender ./internal/desktop
go test -bench BenchmarkScan -benchmem -run '^$' ./internal/editor
```
