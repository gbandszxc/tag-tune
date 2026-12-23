# Third-Party Notices

TagTune 自身源代码采用 MIT License 发布，见 [LICENSE](LICENSE)。本文件汇总 TagTune 应用与构建流程使用的第三方组件、许可证和源码入口。

## 重要声明：LGPL-2.1 组件

TagTune 使用 [go-taglib](https://github.com/sentriz/go-taglib) v0.15.1（LGPL-2.1）读写音频元数据。go-taglib 包内嵌由 [TagLib](https://github.com/taglib/taglib) v2.1.1 编译的 `taglib.wasm`，并随 TagTune 可执行文件一起分发。因此，TagTune 的 macOS、Windows 和 Linux 安装包中包含 LGPL-2.1 组件。

- go-taglib 的许可证为 **GNU Lesser General Public License v2.1**；TagLib 上游另提供 MPL-1.1 双许可，本项目随 go-taglib 按 LGPL-2.1 分发。
- LGPL-2.1 完整许可证全文见 [licenses/LGPL-2.1.txt](licenses/LGPL-2.1.txt)。
- 对应源码获取方式、修改 TagLib 后重新生成 `taglib.wasm` 并重建 TagTune 的步骤，见 [docs/licensing.md](docs/licensing.md)。
- 应用安装包内随附本文件与 `licenses/` 目录；GitHub Release 也会上传本文件与 `licenses/` 中的许可证文本。
- 修改或升级 go-taglib、TagLib 或任何第三方依赖时，应同步更新本文件、`licenses/` 和 [docs/licensing.md](docs/licensing.md)。

## 随应用分发的第三方组件

以下组件会编译或嵌入 TagTune 的应用二进制与安装包中。

| 组件 | 版本 | 许可证 | 版权/声明 | 源码与许可证文件 |
| --- | --- | --- | --- | --- |
| go.senan.xyz/taglib（go-taglib） | v0.15.1 | LGPL-2.1 | go-taglib contributors | [源码](https://github.com/sentriz/go-taglib/tree/v0.15.1) · [licenses/LGPL-2.1.txt](licenses/LGPL-2.1.txt) |
| TagLib（内嵌于 taglib.wasm） | v2.1.1 | LGPL-2.1（上游可选 MPL-1.1） | TagLib contributors | [源码](https://github.com/taglib/taglib/tree/v2.1.1) · [licenses/LGPL-2.1.txt](licenses/LGPL-2.1.txt) |
| github.com/tetratelabs/wazero | v1.11.1-0.20260428013916-2bbd517b7633 | Apache-2.0 | wazero Copyright 2020-2023 wazero authors（NOTICE） | [源码](https://github.com/tetratelabs/wazero) · [licenses/Apache-2.0.txt](licenses/Apache-2.0.txt) · [licenses/wazero-NOTICE.txt](licenses/wazero-NOTICE.txt) |
| github.com/ebitengine/purego | v0.11.1 | Apache-2.0 | 见许可证文件 | [源码](https://github.com/ebitengine/purego) · [licenses/purego-LICENSE.txt](licenses/purego-LICENSE.txt) |
| github.com/egoist/mygo | v1.0.0-beta.14 | MIT | Copyright (c) 2026 MyGo contributors | [源码](https://github.com/egoist/mygo) · [licenses/mygo-LICENSE.txt](licenses/mygo-LICENSE.txt) |
| github.com/go-text/typesetting | v0.3.5 | Unlicense OR BSD-3-Clause | Copyright 2021 The go-text authors | [源码](https://github.com/go-text/typesetting) · [licenses/go-text-typesetting-LICENSE.txt](licenses/go-text-typesetting-LICENSE.txt) |
| HarfBuzz-derived portions of go-text/typesetting | v0.3.5 | MIT | 见许可证文件内的版权列表 | [licenses/harfbuzz-LICENSE.txt](licenses/harfbuzz-LICENSE.txt) |
| golang.org/x/net | v0.59.0 | BSD-3-Clause | Copyright 2009 The Go Authors | [源码](https://cs.opensource.google/go/x/net) · [licenses/golang-x-LICENSE.txt](licenses/golang-x-LICENSE.txt) |
| golang.org/x/sys | v0.50.0 | BSD-3-Clause | Copyright 2009 The Go Authors | [源码](https://cs.opensource.google/go/x/sys) · [licenses/golang-x-LICENSE.txt](licenses/golang-x-LICENSE.txt) |
| golang.org/x/text | v0.43.0 | BSD-3-Clause | Copyright 2009 The Go Authors | [源码](https://cs.opensource.google/go/x/text) · [licenses/golang-x-LICENSE.txt](licenses/golang-x-LICENSE.txt) |
| golang.org/x/image | v0.46.0 | BSD-3-Clause | Copyright 2009 The Go Authors | [源码](https://cs.opensource.google/go/x/image) · [licenses/golang-x-LICENSE.txt](licenses/golang-x-LICENSE.txt)（Linux 构建使用） |

## 构建工具与仅开发/测试期依赖（不编入应用二进制）

以下模块出现在 `go.mod` / `go.sum` 的模块图中，用于构建工具 `go tool mygo`、测试或上游模块的传递依赖，不随 TagTune 应用安装包分发。它们的源码与完整许可证由各自上游仓库提供。

### `go tool mygo` 构建工具使用

| 模块 | 版本 | 许可证 |
| --- | --- | --- |
| github.com/ProtonMail/go-crypto | v1.4.1 | BSD-3-Clause |
| github.com/cloudflare/circl | v1.6.2 | BSD-3-Clause |
| github.com/klauspost/compress | v1.18.6 | BSD-3-Clause（gzhttp 子包 Apache-2.0） |
| github.com/ulikunitz/xz | v0.5.15 | BSD-3-Clause |
| go.digitalxero.dev/rpm | v0.3.4 | MIT |
| golang.org/x/crypto | v0.57.0 | BSD-3-Clause |

（`github.com/ebitengine/purego`、`golang.org/x/sys`、`golang.org/x/text` 同时被应用运行时和构建工具使用，已列在上表中。）

### 其他模块图 / 测试依赖

以下模块未编入当前应用的发布二进制或 `go tool mygo`：

| 模块 | 版本 | 许可证 |
| --- | --- | --- |
| github.com/bwesterb/go-ristretto | v1.2.3 | MIT |
| github.com/davecgh/go-spew | v1.1.1 | ISC |
| github.com/go-text/typesetting-utils | v0.0.0-20260419141703-4ffe8874dabc | Unlicense OR BSD-3-Clause |
| github.com/icza/bitio | v1.1.0 | Apache-2.0 |
| github.com/jfreymuth/oggvorbis | v1.0.6 | MIT |
| github.com/mewkiz/flac | v1.0.14 | Unlicense |
| github.com/mewkiz/pkg | v0.0.0-20250417130911-3f050ff8c56d | Unlicense（natsort 子包 MIT） |
| github.com/mewpkg/term | v0.0.0-20241026122259-37a80af23985 | Unlicense |
| github.com/pmezard/go-difflib | v1.0.0 | BSD-3-Clause |
| github.com/stretchr/testify | v1.11.1 | MIT |
| github.com/tphakala/go-aac | v0.7.1 | LGPL-2.1-or-later（部分文件 BSD-3-Clause；未编入当前产物，若引入需按 LGPL 重新核对合规） |
| github.com/tphakala/go-mp3 | v0.4.0 | MIT |
| github.com/tphakala/simd | v1.16.0 | MIT |
| golang.org/x/mod | v0.41.0 | BSD-3-Clause |
| golang.org/x/sync | v0.24.0 | BSD-3-Clause |
| golang.org/x/term | v0.46.0 | BSD-3-Clause |
| golang.org/x/tools | v0.51.0 | BSD-3-Clause |
| gopkg.in/yaml.v3 | v3.0.1 | MIT / Apache-2.0（按文件分组；NOTICE 为 Apache-2.0） |

### 其他构建环境

- Go 1.27.5 工具链（BSD-3-Clause）用于编译。
- Windows 安装程序由 MyGo 调用 NSIS 生成；NSIS 主体为 zlib/libpng 许可证，部分压缩模块为 bzip2 或 Common Public License 1.0（见 NSIS 上游 `COPYING`）。

## 检查命令

清单通过以下命令结合各模块源码中的 LICENSE 文件核对：

```sh
go list -m all
go list -deps -f '{{if .Module}}{{.Module.Path}} {{.Module.Version}}{{end}}' . | sort -u
go list -deps -f '{{if .Module}}{{.Module.Path}} {{.Module.Version}}{{end}}' github.com/egoist/mygo/cmd/mygo | sort -u
```
