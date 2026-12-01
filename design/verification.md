# UI 验收

1. 页面逐项对应 `audit-2026-12.md`；同场景前后截图，同主题/窗口/缩放/字体。
2. 新的几何 token 用测试断言普通/紧凑按钮、输入的高度和基线；11/14/20 界面字号。
3. 工具弹窗需检查常规和窄高视口的 shell 边界、固定关闭/主要行动、实际滚动可达。
4. 核心页回归参数输入、焦点/重命名、多选菜单、请求发送、保存和取消；只改样式也不能跳过。
5. 浅深色各看 contact sheet，并对代表页面原尺寸目视；PNG 数量/颜色数量/解码通过不能代替视觉判断。
6. 记录未执行的平台/实机验收，不将 headless 结果声称为 macOS/Windows 原生窗口或真实 IME。

临时图片不提交到源代码；可重复的场景与测试应保留在仓库。报告记录渲染目录、测试命令、失败与重试原因。

## 可重复入口

```sh
ATLAS_OUT=/tmp/gorequest-ui-audit-new \
  go test ./internal/desktop -run '^TestUIAudit' -count=1 -v
PREVIEW_OUT=/tmp/gorequest-ui-audit-new/04-interaction-states \
  go test ./internal/desktop -run '^(TestTreeBatchPreviewSnapshots|TestFontSettingsPreviews|TestRequestUIRefinementPreviews)$' -count=1

go test ./internal/desktop/uikit -count=1
go test ./... -count=1
go vet ./internal/desktop/...
```

`TestUIAuditAtlas` 只在 ATLAS_OUT 非空时导出，夹具配置/项目/输出均独立；不启动真实 App，不发送请求、不启动压测或 Mock。
`TestUIAuditToolDialogsKeepCloseReachable` 覆盖九类工具、3档视口、1×/2×与UI20，不只是 Find：实际关闭并断言消失（有脏草稿时走丢弃确认）。
`TestUIAuditLongToolBodyCanScrollWithoutMovingClose` 覆盖SDK/片段/导入/Mock/断言/Runner/性能/Suite，用滚轮、滚前后像素与关闭几何验证实际滚动和固定标题。
`TestUIAuditEnvironmentFooterAndFieldAlignment` 验环境保存/取消和脏草稿确认。
`uikit/layout_test.go` 实测主次按钮/输入/分段同高、紧凑控件保留28、Modal不越界与Escape、标准方法名不被省略。

全量测试涉及本地 httptest listener，受限沙箱需允许本机临时端口。不要把权限错误说成产品缺陷。

## 本轮证据索引

- 基线图：`/tmp/gorequest-ui-atlas-20261201-8wn0sq`
- 最终图：`/tmp/gorequest-ui-audit-final-20261201-99o9Bm`（193PNG/12总览/176组对照）
- 全量通过日志：`/tmp/gorequest-ui-audit-final-tests.log`；此前单轮通过 `/tmp/gorequest-ui-audit-all-tests4.log` 不是最后改动的替代品。
- 每轮失败/修复见 `LESSONS.md`（混合字行框、MinHeight参差、Suite滚动遮挡、OpenAPI主要动作越出视口）。
- 本次没有macOS/Windows实机、原生输入法或屏幕阅读器完整验收；DialogBase行为沿用框架并回归鼠标/键盘基础路径。

## 2026-12-01 弹窗跟进

- 环境滚动条与控件间保留独立通道；`TestEnvironmentScrollbarsDoNotCoverActions` 用12条变量/8条密钥名称，验证内外层滚动、两处16 DIP净空、真实变量/密钥名称删除、固定保存按钮。仅使用合成名称，不读取真实密钥值。
- 设置内容由640×380扩大为上限720×500 DIP；`TestSettingsRoomierSheetAtActualZoom` 覆盖浅深色、1200×820/1×、1024×720/1.3×和560×360/2×UI20。小窗口分类随表单滚动，实际滚动展开缩放菜单并点击完成；既有类别稳定性和独立滚动回归保留。
- 离线渲染：`PREVIEW_OUT=/tmp/gorequest-dialog-spacing-20261201 GOCACHE=/tmp/gorequest-gocache go test ./internal/desktop -run '^(TestEnvironmentScrollbarsDoNotCoverActions|TestSettingsRoomierSheetAtActualZoom)$' -count=1`（18张浅深色/缩放原生PNG，已目视常规/窄屏代表图，不启动真实App）。
- 全量测试初次受沙箱临时端口权限拦截（`/tmp/gorequest-dialog-spacing-all-tests.log`），获准后重跑全部通过（`/tmp/gorequest-dialog-spacing-all-tests-approved.log`，desktop 41.804s）；`go vet ./internal/desktop/...`、`git diff --check` 通过。
