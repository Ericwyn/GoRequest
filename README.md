<p align="center">
  <img src="assets/brand/goto-512.png" width="120" height="120" alt="GoTo" />
</p>

<h1 align="center">GoTo</h1>

> 基于 [Flyinsky2004/GoRequest](https://github.com/Flyinsky2004/GoRequest) 的独立修改版本；当前项目与更新源为 [Ericwyn/goto](https://github.com/Ericwyn/goto)。保留原作者署名及 GNU AGPL-3.0 许可，详见 [NOTICE](NOTICE)。

<p align="center">
  <strong>本地优先、Git 原生的 API 开发与文档工作台</strong>
</p>

<p align="center">
  在原生桌面应用里调试 HTTP、管理环境与密钥、编写接口文档、运行自动化测试和本地 Mock。<br />
  请求、环境与文档都以纯文本保存在你的 Git 仓库中。
</p>

<p align="center">
  <a href="#下载">下载</a> ·
  <a href="#核心功能">功能</a> ·
  <a href="#反馈与贡献">反馈</a>
</p>

<p align="center">
  <a href="https://github.com/Ericwyn/goto"><img src="https://img.shields.io/github/stars/Ericwyn/goto?style=flat-square&logo=github" alt="GitHub stars" /></a>
  <img src="https://img.shields.io/badge/Go-1.27.3-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.27.3" />
  <img src="https://img.shields.io/badge/Platform-macOS%20%7C%20Windows%20%7C%20Linux-lightgrey?style=flat-square" alt="macOS, Windows and Linux" />
  <img src="https://img.shields.io/badge/UI-MyGo%20Native-6C5CE7?style=flat-square" alt="MyGo Native UI" />
  <img src="https://img.shields.io/badge/License-AGPL--3.0-blue?style=flat-square" alt="AGPL-3.0" />
</p>

<p align="center">
  <img src="assets/screenshots/workspace-light.png" alt="GoTo 主界面：左侧请求树，中间请求编辑，下方 JSON 响应" width="900" />
</p>

---

## 为什么选择 GoTo

- **本地优先**：无需登录账号，编辑、调试、文档和 Mock 都在本机完成。
- **Git 原生**：每个请求是独立 YAML 文件，项目资料放在 `.goto/`，可以随业务代码一起审阅、提交和合并。
- **原生桌面**：Go + MyGo Native UI 直接绘制界面，不使用 WebView。
- **密钥更安全**：支持 `{{secret.name}}` 引用，真实密钥保留在本机系统凭据、用户主动选择的本地文件或环境变量中，避免随项目提交。
- **多项目并行**：每个项目独立窗口，标签、未保存编辑、环境和响应互不干扰。
- **用完就走**：关闭窗口不必先保存，下次打开项目时标签页和未保存的修改原样恢复。

## 界面一览

| 浅色 | 深色 |
| --- | --- |
| ![浅色主题的请求工作台](assets/screenshots/workspace-light.png) | ![深色主题的请求工作台](assets/screenshots/workspace-dark.png) |

**批量发送**：同一个请求重复 N 次，或按变量表每行跑一次，结果逐条列出并附 P50 / P95 耗时。

![批量发送面板：左侧变量表与并发设置，右侧结果表和单次响应详情](assets/screenshots/batch-send.png)

| 发送按钮的更多发送方式 | 接口文档 |
| --- | --- |
| ![发送拆分按钮展开的菜单](assets/screenshots/send-menu.png) | ![Markdown 接口文档编辑](assets/screenshots/docs.png) |

| 设置 → 网络与证书 | 设置 → 启动与关闭 |
| --- | --- |
| ![网络、代理、TLS 与超时设置](assets/screenshots/settings-network.png) | ![启动与关闭设置](assets/screenshots/settings-startup.png) |

## 核心功能

### 请求调试

- 常用与自定义 HTTP 方法，有序 Query / Headers，结构化编辑与自动补全
- JSON、Text、XML、form-urlencoded、multipart、Binary 与项目内文件
- 变量解析、URL 预览、发送与取消、请求级超时，以及 WebSocket 手工会话
- 批量发送：发送按钮右侧下拉或 Ctrl/⌘+Shift+Enter 打开；重复 N 次或按变量表（CSV / TSV，可从表格直接粘贴）逐行覆盖 `{{变量}}`，并发 1–8、发送间隔、失败即停，结果可查看单次响应并导出 CSV；不写入请求历史

### 环境、鉴权与密钥

- 项目 → 环境 → 集合 → 请求的分层变量
- None / Bearer / Basic / API Key，以及 OAuth 2.0 与 OIDC
- 支持 `{{secret.name}}` 引用，真实密钥保留在本机系统凭据、用户主动选择的本地文件或环境变量中，避免随项目提交；默认使用系统 Keychain，可显式切换到 `~/.goto/secrets` 下按项目/克隆隔离的本地文件（明文，UI 会如实标识），切换会先列出计划、复制并逐项读回校验；生产环境变更需显式确认

### 网络与响应

- HTTP / SOCKS5 代理、重定向策略、阶段超时，统一在 **设置 → 网络与证书** 中修改，改完立即生效
- 自定义 CA、mTLS、隔离的 Cookie Jar
- Pretty / Raw / JSON 树，Headers、Cookie、网络阶段信息与二进制保存

### 接口文档

- Markdown 源码、原生预览与分栏
- 原生画布编辑、GFM 表格、`@` 接口引用
- 大纲、项目内全文搜索、本地图片与附件，离线 Markdown / HTML 导出

### 测试、Mock 与性能

- 集合 / Suite Runner，断言与提取，JSON / JUnit 报告导出
- 本地 Mock 规则、场景与访问记录
- 性能诊断：阶段耗时、分位数与 JSON / CSV 导出

### 互操作与 Git

- OpenAPI 3.1 / 3.2 导入导出与 JSON Schema 校验
- cURL、Postman Collection / Environment 导入导出，原生便携包与五种语言 Snippet
- Git 状态、Diff、选择性提交、Pull / Push；外部修改刷新与冲突保护
- 脱敏的本地请求历史：默认保存请求/响应正文，支持详情查看、重发与恢复，每个项目可保留 100 / 500 / 1000 条

原生桌面体验：多项目窗口、标签页、简体中文 / English、浅色 / 深色主题、自动保存与快捷键。

在 **设置 → 启动与关闭** 中可以选择：

- **恢复标签页和未保存的修改**（默认开启）：关闭窗口或退出时不再询问保存，未保存的请求和文档保存在本机配置目录（不进项目和 Git），下次打开项目时原样恢复，可以继续修改或保存。手动关闭单个有改动的标签时仍会询问。
- **关闭项目后直接退出**：关闭最后一个项目窗口时直接退出应用，不返回项目列表。

侧栏请求支持 Shift 按可见顺序连续多选、Ctrl（macOS 为 Cmd）切换多选；修饰键选择不批量打开标签。F2 行内重命名后，Enter、Esc 或点击其他区域都会保存并退出编辑；校验或磁盘冲突失败时保留草稿并提示。

在 **设置 → 外观** 中还可以调整：

- **界面缩放**：1×、1.1×、1.2×、1.3×、1.4×、1.5×、2×，立即应用到所有窗口并记住选择；1× 恢复默认大小。
- **独立标题栏**：可选 GNOME 风格独立顶栏，带统一灰色圆形最小化、最大化 / 还原和关闭按钮，随浅色 / 深色主题切换，支持拖动及双击最大化。开关对新窗口或重启后生效，默认关闭，既有窗口和未保存内容不受影响。标题栏固定 40 DIP 高，按钮 24 DIP、间距 6 DIP，不随界面缩放变化（系统 HiDPI 正常生效）。


> **开发状态**：GoTo 仍在持续开发中。以上是当前代码中已具备的能力；完整范围与未完成项见 [实现状态](docs/implementation-status.md) 与 [开发路线图](docs/roadmap.md)。

## 下载

安装包通过 GitHub [Releases](https://github.com/Ericwyn/goto/releases) 分发。发布工作流为以下目标构建产物：

| 平台 | 架构 | 产物 |
| --- | --- | --- |
| macOS 12+ | Apple Silicon / Intel | 含 `GoTo.app` 的 `.dmg` 与 `.tar.gz` |
| Windows | x64 / ARM64 | `.exe` 安装器、`.zip` 便携版 |
| Linux | amd64 / arm64 | 独立二进制 `.tar.gz`、Debian/Ubuntu `.deb` |

macOS 使用 ad-hoc 签名，Windows 未配置代码签名，首次打开时系统可能提示来源验证。实际可用版本与附件以 Releases 页面为准；如果尚无可用附件，可以按下面的方式从源码运行。Linux 压缩包仍需系统运行库，并非完全静态应用；Debian/Ubuntu 推荐通过 `apt install ./包名.deb` 安装并解析依赖。每次完整发布附带 `SHA256SUMS`。维护者发布方法见 [发布指南](docs/releasing.md)。

<details>
<summary>从源码体验</summary>

需要 **Go 1.27.3 或更高版本**。

```bash
git clone https://github.com/Ericwyn/goto.git
cd goto

# 直接运行桌面应用并打开示例项目
go run ./cmd/goto-desktop -project examples/sample-project
```

可选：启动本地演示服务，配合桌面应用手动联调。

```bash
go run ./examples/demo-server -addr 127.0.0.1:4010
```

构建独立二进制：

```bash
go build -o bin/goto-desktop ./cmd/goto-desktop
./bin/goto-desktop -project examples/sample-project
```

### Linux 构建 .deb

在 Linux 上安装 Go，以及打包工具 `dpkg-dev`、`python3`，然后运行：

```bash
sh scripts/build-deb.sh
# 默认输出 bin/goto-desktop_<mygo.json 版本>_<构建主机架构>.deb
# 构建末尾会打印可直接复制的 Install 命令。

# 可选：指定版本、架构和输出目录
sh scripts/build-deb.sh --version v1.2.3-beta.1 --arch arm64 --output ./bin/deb
```

脚本无需 root，只生成安装包，不自动安装或上传。支持 `amd64` 和 `arm64`；
交叉构建得到的包需在对应架构的 Linux 桌面验证。包内含程序、桌面启动项、图标和许可证，
安装时由 apt 解析 GTK 3、Pango、Cairo 等运行依赖；原生界面不依赖 WebKit。
预发布版本会转换为 Debian 排序格式（如 `1.2.3~beta.1`），应用内仍显示原始版本。
输出目录默认位于已被 Git 忽略的 `bin/`。环境变量与完整参数见 `sh scripts/build-deb.sh --help`。
版本号只在 `mygo.json` 中维护，使用 Go 命令更新；方法见[版本号管理](docs/releasing.md#版本号管理)。

</details>

## 反馈与贡献

- 问题与建议：提交 [GitHub Issue](https://github.com/Ericwyn/goto/issues)
- 代码与文档改进：欢迎 Pull Request
- 请勿在 Issue、PR 或示例项目中粘贴真实密钥或凭据

## 许可证

GoTo 以 [GNU Affero General Public License v3.0](LICENSE)（AGPL-3.0）发布。

## 开发资料

[实现状态](docs/implementation-status.md) · [产品需求](docs/product-requirements.md) · [技术架构](docs/architecture.md) · [存储格式](docs/storage-format.md) · [开发路线图](docs/roadmap.md) · [设计决策](docs/decisions.md)


### 来源、修改与分发

原版 GoRequest 由 Flyinsky2004 及贡献者开发，本项目保留原版版权和 Git 历史。
GoTo 修改由 Ericwyn 及贡献者维护；2026-12-01 更名并调整 UI、打包与更新源。
本软件按 GNU AGPL-3.0 提供，不附带任何担保。完整条款见 [LICENSE](LICENSE)，来源和修改声明见 [NOTICE](NOTICE)。
分发二进制时须同时提供该版本的完整对应源码及构建/安装脚本；发布前阅读 [分发检查表](docs/licensing.md)。

### 改名兼容说明

新项目使用 `.goto/`，原有 `.gorequest/` 项目可直接打开，不自动重命名或复制。
新安装使用 `GoTo` 设备配置目录；检测到原有 `GoRequest` 设备目录时原地沿用，保留历史与本机配置。
新环境变量使用 `GOTO_SECRET_<NAME>` / `GOTO_GLOBAL_DIR`，旧 `GOREQUEST_*` 名称作为回退仍可使用。
原有 OS 凭据命名空间、SDK 所有权清单属于持久格式，保留以免丢失绑定或覆盖手写文件；文档新引用使用 `goto://` / `goto:`，同时识别原版标记。
源码入口改为 `go run ./cmd/goto-desktop`；仓库所在外部文件夹无需同步改名。
