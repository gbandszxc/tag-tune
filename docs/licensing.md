# 第三方许可与 LGPL 合规

TagTune 自身源代码以 [MIT License](../LICENSE) 发布；应用和安装包随附 [THIRD_PARTY_NOTICES.md](../THIRD_PARTY_NOTICES.md) 与 `licenses/` 目录中的许可证文本。本文说明源码获取和 LGPL-2.1 组件的重建方式。

> 本文是工程合规说明，不构成法律意见；正式商用发布前建议由法务确认。

## 随应用分发的组件

运行 `go list -deps` 核对后，TagTune 应用二进制中包含以下第三方组件：

- go-taglib v0.15.1（LGPL-2.1）：通过 `//go:embed taglib.wasm` 内嵌 TagLib v2.1.1 编译的 WebAssembly 二进制，由 wazero 在进程内加载。
- wazero v1.11.1-0.20260428013916-2bbd517b7633、purego v0.11.1（Apache-2.0）。
- MyGo v1.0.0-beta.14（MIT）。
- go-text/typesetting v0.3.5（Unlicense OR BSD-3-Clause，含 HarfBuzz 的 MIT 代码）。
- golang.org/x/net、x/sys、x/text（以及 Linux 目标使用的 x/image）（BSD-3-Clause）。

完整清单、版本、版权声明与许可证文件索引见 [THIRD_PARTY_NOTICES.md](../THIRD_PARTY_NOTICES.md)。`licenses/` 中的对应文件：

| 文件 | 覆盖组件 |
| --- | --- |
| [licenses/LGPL-2.1.txt](../licenses/LGPL-2.1.txt) | go-taglib、TagLib（LGPL-2.1 全文） |
| [licenses/Apache-2.0.txt](../licenses/Apache-2.0.txt) | wazero（Apache-2.0 全文） |
| [licenses/wazero-NOTICE.txt](../licenses/wazero-NOTICE.txt) | wazero NOTICE 版权声明 |
| [licenses/purego-LICENSE.txt](../licenses/purego-LICENSE.txt) | purego |
| [licenses/mygo-LICENSE.txt](../licenses/mygo-LICENSE.txt) | MyGo |
| [licenses/go-text-typesetting-LICENSE.txt](../licenses/go-text-typesetting-LICENSE.txt)、[licenses/harfbuzz-LICENSE.txt](../licenses/harfbuzz-LICENSE.txt) | go-text/typesetting、HarfBuzz 移植代码 |
| [licenses/golang-x-LICENSE.txt](../licenses/golang-x-LICENSE.txt) | golang.org/x/net、x/sys、x/text、x/image |

## 分发中的 LGPL 处理

TagTune 使用 go-taglib 的方式符合 LGPL-2.1 第 6 节对「使用库的作品」的主要要求：

1. **醒目声明**：README、Release 说明、[THIRD_PARTY_NOTICES.md](../THIRD_PARTY_NOTICES.md) 和应用内随附声明均注明使用了 go-taglib / TagLib，且它们受 LGPL-2.1 约束。
2. **附带许可证全文**：`licenses/LGPL-2.1.txt` 包含完整 LGPL-2.1 文本，随应用安装包（通过 `mygo.json` 的 `resources` 配置）和 GitHub Release 附件分发。
3. **提供对应源码与重链接手段**：TagTune 源码、`go.mod` / `go.sum`、go-taglib 与 TagLib 源码均在公开仓库可获取；可按下方步骤修改 TagLib、重新生成 `taglib.wasm` 并重建 TagTune。用户也可以修改 go-taglib 的 Go 包装代码后用 Go 模块 `replace` 重新编译。
4. **不限制调试性修改**：TagTune 自身 MIT 许可证不限制为调试修改而进行的逆向工程；重新构建后的产物由构建者自行签名（如 macOS ad hoc 签名）。

## 源码获取

| 内容 | 位置 |
| --- | --- |
| TagTune 源码（MIT） | https://github.com/gbandszxc/tag-tune ，对应 Release 标签（例如 `v0.1.5`） |
| go-taglib 源码（LGPL-2.1） | https://github.com/sentriz/go-taglib/tree/v0.15.1 |
| TagLib 源码（TagLib v2.1.1） | https://github.com/taglib/taglib/tree/v2.1.1 |
| go-taglib 的 Wasm 构建脚本与预编译校验记录 | go-taglib 仓库的 `build/`、`taglib.wasm` 与 https://github.com/sentriz/go-taglib/attestations/ |
| 其他第三方 Go 模块 | 由 TagTune 的 `go.mod` / `go.sum` 固定版本；上游仓库见 [THIRD_PARTY_NOTICES.md](../THIRD_PARTY_NOTICES.md) |

TagTune 的发布标签包含构建所需全部源码、`mygo.json`、`dev.sh` 与 `.github/workflows/release.yml`；可使用 `go version -m <可执行文件>` 查看发布二进制内记录的模块版本。

## 重建和替换 TagLib Wasm

以下步骤适用于需要修改 TagLib 或使用自定义 `taglib.wasm` 的情况。

### 1. 重新生成 taglib.wasm

```sh
git clone --recurse-submodules https://github.com/sentriz/go-taglib.git
cd go-taglib
git checkout v0.15.1
git submodule update --init --recursive
# 在 taglib/ 中修改 TagLib 源码（当前对应 TagLib v2.1.1）
./build/build-docker.sh
# 或使用本地 WASI SDK / Binaryen：
# ./build/build.sh /path/to/wasi-sdk
```

完成后，go-taglib 根目录的 `taglib.wasm` 即被重新生成（具体依赖及构建参数见 go-taglib 仓库的 `build/` 与 README）。

### 2. 用修改后的 go-taglib 重建 TagTune

```sh
git clone https://github.com/gbandszxc/tag-tune.git
cd tag-tune
git checkout v0.1.5   # 或目标发布标签
go mod edit -replace go.senan.xyz/taglib=../go-taglib
TMPDIR="$PWD/tmp/_work" go tool mygo build -platform darwin/arm64 -version 0.1.5
```

- `-platform` 可换成其他目标，例如 `windows/amd64`、`linux/amd64` 或 `darwin/universal,darwin/arm64`；构建参数见 [开发文档](development.md)。
- MyGo 会把更新后的 `taglib.wasm` 通过 `//go:embed` 编入应用，并重新生成对应安装包；修改后的 macOS 应用由构建工具按配置重新签名。
- 只做本地调试时，也可以按 go-taglib README 使用 `-ldflags` 指向外部 `taglib.wasm`：

```sh
go build -ldflags "-X 'go.senan.xyz/taglib.binaryPath=/绝对路径/taglib.wasm'" .
```

正式安装包构建建议使用前面的 `go mod edit -replace` 方式，让新 Wasm 被正常打入应用。

### 3. 验证

```sh
TMPDIR="$PWD/tmp/_work" go test -race ./...
TMPDIR="$PWD/tmp/_work" go tool mygo vet
```

## 应用与发布包中的声明文件

`mygo.json` 的 `resources` 字段会把 `THIRD_PARTY_NOTICES.md` 和 `licenses/` 复制到每个平台的应用资源中（macOS 位于 `TagTune.app/Contents/Resources/`，Windows / Linux 位于可执行文件旁的对应资源位置）。Release 工作流还会将 `THIRD_PARTY_NOTICES.md` 与 `licenses/*.txt` 作为 GitHub Release 附件上传。

修改或新增依赖后，请重新运行 [THIRD_PARTY_NOTICES.md](../THIRD_PARTY_NOTICES.md) 中的检查命令，并同步更新本文件与 `licenses/`。

## 其他许可证提示

- `github.com/tphakala/go-aac` v0.7.1 出现在上游模块图中，许可证为 LGPL-2.1-or-later，但目前未被 TagTune 应用或 `go tool mygo` 编译（`go mod why -m github.com/tphakala/go-aac` 显示主模块不需要它），因此未随安装包分发。若未来引入，需要同样补充 LGPL 源码/重建说明。
- 仅用于 `go tool mygo` 构建工具或测试的模块（BSD/MIT/Apache/ISC/Unlicense 等）不随应用分发，清单和许可证名称见 [THIRD_PARTY_NOTICES.md](../THIRD_PARTY_NOTICES.md)。
