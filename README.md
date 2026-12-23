# TagTune

![GitHub release](https://img.shields.io/github/v/release/gbandszxc/tag-tune?label=release)
![Platform](https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-lightgrey)
![License](https://img.shields.io/github/license/gbandszxc/tag-tune)
![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)
![MyGo](https://img.shields.io/badge/MyGo-Native%20UI-EE7C3C)

TagTune 是一款本地优先的中文音乐标签编辑器，支持 macOS、Windows 和 Linux。它使用 Go 与 [MyGo Native UI](https://github.com/egoist/mygo) 构建，用于批量整理本地音乐文件的标签、封面与内嵌歌词，并支持离线歌词和字幕转换。

![TagTune 界面截图](docs/images/screenshot.png)

## 功能

- **标签编辑**：批量修改标题、艺术家、专辑、专辑艺术家、年份、流派、音轨、碟号、作曲、作词、版权、ISRC、BPM、注释和自定义字段。多值标签使用分号分隔；多选时可保留或统一清空某个字段。
- **封面管理**：拖入或选择 JPEG、PNG、GIF 封面，查看预览，导出原尺寸图片，移除或还原封面。
- **歌词与字幕**：粘贴或导入 LRC、TXT 歌词；自动识别 SRT、ASS、SSA、WebVTT 字幕并转为 LRC；可预览并导出 LRC、SRT、ASS、SSA、VTT 或 TXT。
- **批量整理**：正则替换、从文件名提取标签、按标签重命名、疑似重复检测，以及识别并修正扩展名异常。
- **在线匹配**：按需从网易云音乐、QQ 音乐、iTunes 和 LRCLIB 搜索候选的标签、封面和歌词，选择后应用到草稿。
- **安全写入**：所有修改先进入可撤销草稿；保存前展示全部差异（包括被筛选隐藏的曲目），写入前保留原件备份，回读校验后通过系统原子替换写回。
- **本地优先**：导入、标签编辑、封面和歌词/字幕转换全程离线；仅在线匹配和检查更新由用户主动发起。

## 安装

从 [Releases](https://github.com/gbandszxc/tag-tune/releases) 下载对应平台的安装包。

| 平台 | 安装包 | 说明 |
| --- | --- | --- |
| macOS | 通用 DMG / Apple Silicon DMG | 同时提供 Intel 与 Apple Silicon 版本；未配置 Developer ID 时使用 ad hoc 签名，首次打开可能需要在系统设置中确认 |
| Windows | x64 / ARM64 安装程序 | 当前用户安装，未签名，可能出现 SmartScreen 提示 |
| Linux | x64 / ARM64 的 deb / rpm | 运行需要 GTK 4.14+ |

## 快速开始

1. 将音乐文件或目录拖入窗口，或使用 `⌘O` / `Ctrl+O` 导入。支持 MP3、FLAC、WAV、MP4 等格式，扫描目录时会忽略隐藏项、备份目录和符号链接。
2. 在右侧曲目表选择歌曲，在左侧修改标签、封面或歌词。多选可批量编辑，搜索与筛选方便定位曲目。
3. 修改会先进入草稿。按 `⌘S` / `Ctrl+S` 打开差异预览，确认后才会覆盖原文件，并保留最近一次的完整备份。

完整的操作说明、快捷键、歌词与字幕转换规则、批量工具和在线匹配说明见 [使用指南](docs/usage.md)。

## 构建与开发

需要 Go 1.27 及以上版本；MyGo 版本由 `go.mod` 固定，不需要 cgo、Node.js 或前端构建环境。

```sh
go mod download
go run .
```

也可以使用仓库内的开发脚本：

```sh
./dev.sh dev      # 后台启动开发版与界面预览
./dev.sh test     # 运行离线测试及竞态检查
./dev.sh check    # MyGo doctor、MyGo vet 与 go vet
./dev.sh build    # 打包 macOS 应用与 DMG
```

`./dev.sh -h` 可查看全部命令。其他平台的安装包由 GitHub Actions 在发布时构建，构建矩阵、测试方式与发版流程见 [开发文档](docs/development.md)。

## 文档

- [使用指南](docs/usage.md)：导入与编辑、歌词与字幕、批量工具、扩展名修正、在线匹配与检查更新
- [文件保护与限制](docs/file-protection.md)：支持的格式、备份与原子替换、恢复方式与已知限制
- [开发与构建](docs/development.md)：开发脚本、测试、跨平台构建与 Release 流程
- [第三方许可与 LGPL 合规](docs/licensing.md)：依赖清单、源码获取、TagLib Wasm 重建与 LGPL-2.1 说明
- [发布记录](docs/releases/)：各版本更新说明
- [设计规范](DESIGN.md) · [产品原则](PRODUCT.md)：界面与产品约定

## 参与贡献

欢迎通过 Issue 反馈问题，或提交 Pull Request 改进代码与文档。提交前请先阅读 [开发文档](docs/development.md)；与 AI 协作开发时可参考 [AGENTS.md](AGENTS.md)。

## 致谢

TagTune 使用 [MyGo](https://github.com/egoist/mygo) 构建原生界面，音频元数据读写由 [go-taglib](https://github.com/sentriz/go-taglib)（内置 [TagLib](https://github.com/taglib/taglib)）提供。

## 许可证

TagTune 自身源代码采用 [MIT License](LICENSE) 发布。第三方组件及许可证见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)；go-taglib / TagLib 的 LGPL-2.1 许可证全文见 [licenses/LGPL-2.1.txt](licenses/LGPL-2.1.txt)，对应源码获取与重建方式见 [docs/licensing.md](docs/licensing.md)。
