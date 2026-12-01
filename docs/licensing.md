# GoTo 来源与发布检查表

GoTo 是 GoRequest 的独立修改版本，不是原版官方发布。

- 当前维护项目 / 源码：https://github.com/Ericwyn/goto
- 原版来源：https://github.com/Flyinsky2004/GoRequest
- 原作者：Flyinsky2004 及 GoRequest 贡献者；保留已有版权声明和 Git 历史。
- 许可：GNU Affero General Public License v3.0；根目录 LICENSE 保留原文，NOTICE 标注来源和修改。
- 本次修改日期：2026-12-01；名称、更新源、设备/项目新名称、界面、发布自动化等修改详见 Git 历史。

## 发布前必须完成

1. 保留 LICENSE、NOTICE 以及已有版权/署名；不把原版工作声明为 GoTo 独立原创。
2. 对外发布的修改作品继续遵守 AGPL-3.0，附醒目的修改说明及日期。
3. 提供**该二进制精确版本**的完整 Corresponding Source，包含构建/安装所需脚本和配置。
   本仓库 release workflow 按 tag 构建；发布前确认同一 tag 的完整源码公开可下载。
   GitHub 自动源码归档仅在确实包含全部对应源码时才够用；不要把原版地址或当前 main 当成所有版本的源码交付。
4. 安装包携带 LICENSE/NOTICE；关于页保留当前项目、原版来源、许可与无担保说明，并能离线查看完整许可证。
5. 如果将修改后的程序用于与用户进行远程网络交互，应按第13条显著提供该运行版本的完整对应源码获取方式。
6. 核对分发依赖及资源的各自许可证；不得因更名覆盖/删除第三方声明。

这些是基于许可证文本的工程检查项，不是法律意见或对所有发布场景的合规保证。
许可证依据：AGPL-3.0 第0、4、5、6、13、15、16条。

## 本次工程验证

- 保留 LICENSE 原文字节和原版图标像素，不以更名重画/抹除来源；新增 NOTICE 并随平台包分发，安装后关于页可离线阅读。
- `internal/legal` 测试比对嵌入文本与根目录文件，防止打包声明与应用内文本漂移。
- 更新源测试固定为 Ericwyn/goto；新旧项目目录、便携包（含混合别名冲突拒绝）、原版文档引用/生成块、旧环境变量优先级均有独立回归。
- 正常干净源码构建在关于页链接到精确 commit；脏开发构建仅链接项目页，不能宣称与旧 commit 对应。发布方仍须核对对应源码完整公开。
- macOS/Windows 在 Linux 上只进行交叉编译；最终安装器/DMG 需在 GitHub Actions 对应 OS runner 构建与实际验收，不将交叉编译当作实机安装通过。

验证证据（2026-12-01）：
- 最终全量：`/tmp/goto-all-tests-final.log`，全部包通过；`go vet ./...` 通过（`/tmp/goto-vet-final.log`）。首轮个人工作区失败与修复已在 LESSONS.md 记录。
- 双语浅深色关于页及离线许可证点击：`/tmp/goto-rebrand-20261201/goto-about-*.png`、`/tmp/goto-about-final.log`。
- Linux 双架构产物：`/tmp/goto-rebrand-20261201/release-{amd64,arm64}/`；检查 DEB 包名/架构/Homepage、二进制、LICENSE/NOTICE，便携包文件集合。
- DEB 真实冒烟：`/tmp/goto-deb-smoke-final.log`，包含原位版本注入、桌面入口、无安装启动帮助、root归属、非法参数和失败不替换成功包。
- macOS/Windows 双架构交叉编译：`/tmp/goto-rebrand-20261201/cross-build/`；没有在这些系统实际安装或启动，也未向 GitHub 发布。
