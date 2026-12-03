# 构建与发布

`.github/workflows/release.yml` 仅负责环境、六目标矩阵及 artifact 传递，
实际构建、打包、完整性检查和发布均调用 `go run ./cmd/goto-release`。
发布工具只依赖 Go 标准库；TAR、ZIP 和 SHA-256 均由 Go 完成。

## 版本号管理

`mygo.json` 的 `version` 字段是唯一版本源。不要同时修改 README 中的示例文件名、
macOS `Info.plist` 或发布脚本里的版本字符串。

```bash
# 查看当前版本
go run ./cmd/goto-release version

# 校验 SemVer 并只更新 mygo.json
go run ./cmd/goto-release version 0.6.2
go run ./cmd/goto-release version v0.6.2-beta.1   # 可选 v 前缀，写回时移除

# 更新后检查所有发布入口仍然一致
go test ./internal/release ./cmd/goto-release
```

发布工具会从 `mygo.json` 读取版本：`build-deb.sh` 生成 DEB 文件名和包内版本，
`goto-release` 生成六平台产物名，`make-macos-app.sh` 写入开发版
`CFBundleShortVersionString`。正式 Release 的 tag 应与 `v<mygo.json version>` 一致；
Actions 会校验 tag 与 `mygo.json` 一致并在不一致时拒绝构建。构建命令的
`--version` 仅作为本地临时覆盖，发布上传仍要求显式 tag。

升级示例：

```bash
go run ./cmd/goto-release version 0.6.2
git add mygo.json
git commit -m "chore: bump version to 0.6.2"
git tag v0.6.2
```

## 发布产物

每个平台同时支持 amd64（Intel/AMD x64）和 arm64（Apple Silicon / Windows ARM / Linux ARM）。
每次完整发布为 **12 个文件 + SHA256SUMS**：

| 平台 | 每种架构的产物 | 构建环境 |
| --- | --- | --- |
| macOS 12+ | `goto-VERSION-ARCH.dmg`、`goto-VERSION-darwin-ARCH.tar.gz`（含 `.app`） | macos-15-intel / macos-15 |
| Windows | `goto-setup-VERSION-ARCH.exe`、`goto-VERSION-windows-ARCH.zip`（程序 + LICENSE + NOTICE） | windows-2025 / windows-11-arm |
| Linux | `goto-VERSION-linux-ARCH.tar.gz`（程序 + LICENSE + NOTICE + 运行说明）、`goto-desktop_DEBVERSION_ARCH.deb` | ubuntu-24.04 / ubuntu-24.04-arm |

DEB 的预发布版本使用 `~` 排序，如 `1.2.3~beta.1`；程序中保留 `1.2.3-beta.1`。
支持严格 SemVer 和可选 `v` 前缀，拒绝无效版本、重复参数和未知架构。
Linux 使用无 CGO 的 Go 二进制，但 MyGo 会动态加载 GTK3/Pango/Cairo 等系统库，
不等于无运行依赖；DEB 声明运行库，压缩包需用户自行安装（参见 `scripts/build-deb.sh` 的 Depends）。

## 本机构建

发布工具只需要 go.mod 指定的 Go 版本；Linux DEB 打包另需 `python3` 和
`dpkg-dev`。在仓库根目录运行：

```bash
go run ./cmd/goto-release build --platform linux/amd64 --version v1.2.3
go run ./cmd/goto-release build --platform linux/arm64 --version v1.2.3
# 在 macOS 主机上：
go run ./cmd/goto-release build --platform darwin/arm64 --version v1.2.3
# 在 Windows PowerShell 或 Git Bash 上：
go run ./cmd/goto-release build --platform windows/amd64 --version v1.2.3
```

输出默认 `bin/release-assets/`，可用 `--output DIR` 指定；无版本参数时使用 `mygo.json` 的单一版本源。
必须在目标 OS 构建，支持同 OS 的两种 CPU 架构；Action 使用六个对应架构的 runner。
Linux 需要 `python3` 和 `dpkg-dev`；macOS 使用系统 codesign/hdiutil；
Windows 的 MyGo 在缺少 NSIS 时自动下载其固定版本。归档由 Go 直接生成，
不依赖系统 `tar`、`gzip` 或 PowerShell。
macOS/Windows 的 MyGo CLI 根据 go.mod 中的精确版本自动安装到临时目录，不污染全局工具。
构建期间临时替换 mygo.json 版本，正常或构建失败都会恢复原文件；不要在同一 checkout 并行构建。
进程被强制终止或机器掉电时请检查 `git diff -- mygo.json` 后再继续。
`scripts/make-macos-app.sh` 仍只用于开发，不是发布入口；它同样从 `mygo.json` 读取版本。

macOS 目前只有 ad-hoc 签名，**没有 Developer ID 公证**；Windows 尚未配置 Authenticode 签名。
因此不能把这些附件称为已通过平台信任认证，首次启动可能被系统拦截。

## GitHub Actions 操作

1. 合并发布脚本和工作流后，创建包含它们的 SemVer tag，例如 `v1.2.3`，并推送 tag。
2. 在该 tag 上创建并 **Publish GitHub Release**（可为 prerelease）。`release.published` 自动构建六目标。
3. 所有构建成功后聚合产物，严格检查文件集合，生成 SHA-256 清单；之后才上传到该已存在的 Release。
   若任何构建失败，不执行上传，不会自动删除旧附件。GitHub 的多文件上传不是原子事务；上传中断时可重新运行。
4. 也可在 Actions → Release → Run workflow 输入已有 tag：默认 **仅构建**，从 workflow artifacts 下载（六组安装包和单独的 checksums 清单）。
   勾选 `publish` 才上传，此时必须先有对应的 GitHub Release。重建会以 `--clobber` 替换同名附件。

工作流始终 checkout **tag 的源码**，而不是拿 main 冒充该 tag；旧 tag 没有这些脚本时不能用于新流程。
PR 对相关源码、资源或脚本的变动会验证脚本并构建完整六目标，但不会发布。
需要仓库允许 Actions 运行；发布 job 使用内建 GITHUB_TOKEN 的 `contents: write`，其他 job 只读，无需个人令牌。
ARM runner 的可用性和计费受仓库可见性、GitHub 账户计划及官方支持范围约束，私有仓库启用前请核对。

校验本地合并后的完整产物：

```bash
go run ./cmd/goto-release verify --version v1.2.3 --output bin/release-assets
(cd bin/release-assets && sha256sum -c SHA256SUMS)
go test ./internal/release ./cmd/goto-release
sh scripts/test-build-deb.sh
```

清单保证下载完整性，不是开发者数字签名，也不保证不同构建机器逐字节可复现。

## Fork 与应用内更新

本项目默认更新源为 `Ericwyn/goto`，位于 `internal/update/release.go`，README 下载入口和关于页也指向该项目。
原版 `Flyinsky2004/GoRequest` 仅作来源署名，不用于检查或下载 GoTo 更新。
Release 上传位置仍来自 `github.repository`；其他 fork 若独立发布，应显式调整更新源并通过测试，避免跨仓库更新。
Linux 产物可手动下载；当前应用内更新选择器仅支持 macOS/Windows，不因 Linux 包改名而自动获得更新能力。

发布前必须完成 [许可证和对应源码检查表](licensing.md)，保持同一 tag 源码完整公开且与产物一致。
所有包包含 LICENSE 和 NOTICE，二进制内亦嵌入离线可读的完整文本。
