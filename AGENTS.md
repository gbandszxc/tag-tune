# TagTune 开发指南

本文件适用于整个仓库。用中文沟通、写项目文档和提交说明。TagTune 是使用 Go 与 MyGo Native UI 开发的中文音乐标签编辑器，目前只交付 macOS Apple Silicon（`darwin/arm64`）版本。开发与性能验证的参考设备为 Mac mini（M4、16 GB）。

## 按需读取项目文档

先看 `git status --short`，保留已有工作。按任务从下表选取相关章节，信息足够就开始定位代码和测试。跨领域修改叠加阅读相应章节，无需每次通读三份文档。

| 任务 | 从哪里开始 | 何时同步维护 |
| --- | --- | --- |
| 复现问题、了解操作、构建或测试 | [README.md](README.md) 中对应功能的小节，或直接跳到[构建与验证](README.md#构建与验证) | 操作入口、快捷键、格式支持、限制、构建或测试命令改变时更新 |
| 判断需求范围、默认行为、联网条件或写盘时机 | [PRODUCT.md](PRODUCT.md) 中的[产品原则](PRODUCT.md#产品原则)，涉及原件再读 [README 的文件保护与限制](README.md#文件保护与限制) | 用户确认的产品定位、核心工作流或数据保护原则改变时更新 PRODUCT.md |
| 修改窗口、布局、控件或交互 | [DESIGN.md](DESIGN.md) 的顶部参数及相关章节，如 [Layout](DESIGN.md#layout)、[Components](DESIGN.md#components) | 通用尺寸、控件状态或交互规范改变时，同步更新顶部参数和对应正文，再按实际渲染结果核对 |

例如，排查字幕转换先读[歌词与字幕](README.md#歌词与字幕)并查看 `internal/lyrics` 的测试。涉及写回音频时再核对文件保护规则，调整转换窗口时再查设计规范。

## 定位代码

仓库根目录存在 `.codegraph/` 时，先用 `codegraph_explore` 或 `codegraph explore "符号或问题"` 定位，再按需检索和读文件。没有该目录时直接查代码，不主动建索引。

- [internal/desktop](internal/desktop) 负责窗口、拖放、选区和确认流程。保存从 [save.go](internal/desktop/save.go) 追踪，退出从 [app.go](internal/desktop/app.go) 追踪。
- [internal/editor](internal/editor) 负责目录扫描、草稿、撤销和批量编辑。[internal/audio](internal/audio) 负责格式识别、标签与封面读写、校验、备份和改名。
- [internal/lyrics](internal/lyrics) 负责离线歌词与字幕转换。[internal/provider](internal/provider) 负责在线匹配。[internal/testaudio](internal/testaudio) 提供测试音频。

## 必须保持的行为

- 导入、标签编辑、封面、歌词和字幕转换全程离线。仅在用户主动发起在线匹配后联网，禁止上传本地音频、封面或目录。
- 按实际文件头、封装和音轨识别音频。大文件按需读取，避免整首载入内存。仅修正扩展名时只改名，保留原始字节和已有备份，不转码、不覆盖同名文件。
- 手动编辑、批量操作、字幕导入和在线匹配都先进入可撤销的草稿。用户手动保存时列出全部差异，包括筛选隐藏的草稿。明确确认后才可写回或改名。导出独立文件不得改变音频或草稿。
- 保留音频和未编辑的标签、封面。沿用现有的原件变更检测、备份、回读校验和原子替换流程。失败时说明原因并保留未完成的草稿。退出需要确认，选择保存后退出时须等全部保存成功。

## Go 与界面开发

- 写惯用 Go，优先用清晰命名、明确类型、小函数和可执行的测试表达意图。按问题需要引入抽象，避免照搬 JavaScript 的回调嵌套和动态数据结构。
- **禁止解释性代码注释。** 仅在调用外部系统或库，且存在从代码无法直接发现的约束或陷阱时，简短记录该约束。不要复述实现、记录修改历史或把产品说明写进代码。保留编译器和工具所需的指令。
- 界面改动先在计划中画 ASCII 草图。保持左侧编辑、右侧曲目表的桌面布局。耗时文件操作、解码和网络请求移出 UI 线程，结果返回时校验选区、草稿或窗口是否仍有效。

## MyGo 查阅顺序

1. 以 [go.mod](go.mod) 锁定的版本为准，严格遵循该版本官方文档。依赖已下载时，在仓库根目录运行以下命令定位随模块发布的文档。需要核对具体 API 时查看同目录下的源码和测试。

   ```sh
   go list -m github.com/egoist/mygo
   mygo_dir="$(go list -m -f '{{.Dir}}' github.com/egoist/mygo)"
   printf '%s\n' "$mygo_dir/docs/README.md" "$mygo_dir/docs/ui/README.md"
   ```

2. 在线查阅 [MyGo 中文文档](https://mygo.run/zh/docs)、[英文文档](https://mygo.run/docs)和[原生 UI 专页](https://mygo.run/zh/docs/ui)。Agent 可先读 [llms.txt](https://mygo.run/llms.txt) 定位主题，再读取对应的 Markdown 页面。在线示例与当前依赖有差异时，按锁定版本核实。
3. 在 [Awesome MyGo](https://awesomemygo.dev/) 查找社区组件、插件和应用示例。采用前核对版本兼容性、许可和离线要求。需要网络检索时，同时使用中文关键词和对应的英文关键词，汇总核实结果。

## 临时文件与测试产物

开发和验证产生的临时文件统一放在仓库根目录的 `tmp/` 下。该目录已由 `.gitignore` 排除，首次使用按需创建。以下路径均相对仓库根目录。

| 位置 | 用途 |
| --- | --- |
| `tmp/previews/<任务或版本>/` | UI 预览、测试截图及视觉对照图 |
| `tmp/logs/` | 测试、性能分析、构建和签名校验日志 |
| `tmp/samples/` | 合成音频、外部测试样本及临时转换结果 |
| `tmp/_work/`、`tmp/_inspect/` | 工具临时工作区、一次性诊断脚本。临时 Go 源码放在下划线开头的子目录，避免被 `go test ./...` 收集 |

从仓库根目录执行 [README 的验证命令](README.md#构建与验证)。用绝对路径将本次命令的 `TMPDIR` 指向 `$PWD/tmp/_work`，让 `t.TempDir()` 等跟随该设置。生成截图时设置 `TAGTUNE_PREVIEWS`，并行任务使用不同子目录。不要修改系统全局临时目录。

`build/` 仅保留可交付的应用和安装包。不要提交或强制添加 `tmp/`、`build/` 下的文件。清理时只处理本次任务创建的内容。这些开发约定不改变已安装应用的运行时路径，也不移动用户原件及其同目录备份。

## 验证、提交与维护

- 修复缺陷时补上可复现的回归测试。优先使用临时目录和合成样本，遵守用户对真实文件的读取范围限制。普通测试保持离线，按需运行 README 中单列的联网测试。
- Go 改动先格式化并运行相关测试，交付前执行 `go test -race ./...` 和 `go vet ./...`。界面改动按 README 生成预览，在默认和最小窗口、浅色和深色下检查。打包用 `go tool mygo build -platform darwin/arm64`，版本和文件关联见 [mygo.json](mygo.json)。
- 提交前用 `git diff --cached` 和 `git diff --cached --check` 检查暂存内容，按独立功能或修复分批提交。不要夹带用户的其他改动或 `build/` 产物。交付时说明验证结果与未验证项。
- 本文件只维护长期协作规则、文档入口和查阅方法。目录、文档标题或 MyGo 资料入口变化时修正链接。版本号和发布记录留在各自的配置与 Git 历史中。纯文档改动核对路径、章节锚点、外链及命令即可。
