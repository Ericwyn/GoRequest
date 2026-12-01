package desktop

// batchMessages is the batch send panel's wording (batch_ui.go).
type batchMessages struct {
	Title, EntryTip, MenuItem, SendOptions                         string
	ModeRepeat, ModeTable, Count, TableLabel, TableHint            string
	Concurrency, Interval, StopOnFail, Run, StartFmt, Stop, Close  string
	RunningFmt, SummaryFmt, LatencyFmt, Empty, NoHistory           string
	ColIndex, ColVars, ColStatus, ColTime, ColSize                 string
	DetailFmt, BodyCut, BinaryFmt, Headers, Body, ErrorLabel       string
	ExportCSV, CopyCSV, ExportedFmt, ExportUnavailable, ExportFail string
	ErrCount, ErrConcurrency, ErrInterval                          string
	ErrTableEmpty, ErrTableHeader, ErrTableReserved, ErrTableRow   string
	ErrTableRows, ErrTableNoRows, ErrBuildFmt, ErrDeniedFmt        string
	ConfirmTitle, ConfirmRunFmt, UndefinedFmt, Unsupported         string
	Canceled                                                       string
}

var batchMessagesZh = batchMessages{
	Title:             "批量发送",
	EntryTip:          "批量发送… ⌘⇧↩",
	MenuItem:          "批量发送…",
	SendOptions:       "更多发送方式",
	ModeRepeat:        "重复 N 次",
	ModeTable:         "按变量表",
	Count:             "次数",
	TableLabel:        "变量表",
	TableHint:         "第一行写变量名，之后每行跑一次；逗号或 Tab 分隔，可直接从表格粘贴。每行的值覆盖请求里同名的 {{变量}}，只在本次批量中生效。",
	Concurrency:       "并发",
	Interval:          "间隔（毫秒）",
	StopOnFail:        "遇到失败后停止",
	Run:               "执行",
	StartFmt:          "发送 %d 个",
	Stop:              "停止",
	Close:             "关闭",
	RunningFmt:        "运行中 %d/%d",
	SummaryFmt:        "完成 %d/%d · 成功 %d · 失败 %d",
	LatencyFmt:        "P50 %s · P95 %s",
	Empty:             "设置好后点「发送」，每一次的结果会显示在这里。",
	NoHistory:         "批量结果不写入请求历史；变量表只在本窗口临时保留。",
	ColIndex:          "#",
	ColVars:           "变量",
	ColStatus:         "状态",
	ColTime:           "耗时",
	ColSize:           "大小",
	DetailFmt:         "第 %d 次",
	BodyCut:           "响应较大，仅显示前 256 KB",
	BinaryFmt:         "二进制响应（%s）",
	Headers:           "响应头",
	Body:              "响应体",
	ErrorLabel:        "错误",
	ExportCSV:         "导出 CSV…",
	CopyCSV:           "复制 CSV",
	ExportedFmt:       "已导出到 %s",
	ExportUnavailable: "无法打开保存对话框，可以改用「复制 CSV」。",
	ExportFail:        "导出失败：%s",
	ErrCount:          "次数需为 1–%d 的整数",
	ErrConcurrency:    "并发需为 1–%d 的整数",
	ErrInterval:       "间隔需为 0–%d 毫秒的整数",
	ErrTableEmpty:     "变量表是空的",
	ErrTableHeader:    "第一行的变量名 %q 为空或重复",
	ErrTableReserved:  "变量名 %q 使用了保留前缀（secret. / data. / steps.）",
	ErrTableRow:       "第 %d 行有 %d 列，表头有 %d 列",
	ErrTableRows:      "变量表最多 %d 行",
	ErrTableNoRows:    "变量表只有表头，没有数据行",
	ErrBuildFmt:       "第 %d 次无法构建请求：%s",
	ErrDeniedFmt:      "网络策略拒绝了目标 %s：%s",
	ConfirmTitle:      "以下目标需要确认后才能发送（仅对首跳生效，重定向仍会单独检查）：",
	ConfirmRunFmt:     "确认并发送全部 %d 个",
	UndefinedFmt:      "未定义变量 %s：请在变量表或环境里提供，否则无法执行",
	Unsupported:       "WebSocket 请求不支持批量发送",
	Canceled:          "已停止",
}

var batchMessagesEn = batchMessages{
	Title:             "Batch Send",
	EntryTip:          "Batch send… ⌘⇧↩",
	MenuItem:          "Batch Send…",
	SendOptions:       "More ways to send",
	ModeRepeat:        "Repeat N times",
	ModeTable:         "Variable table",
	Count:             "Runs",
	TableLabel:        "Variables",
	TableHint:         "The first line names the variables; each following line is one run. Separate values with commas or tabs, or paste from a spreadsheet. A row's values override the request's {{variables}} of the same name for this batch only.",
	Concurrency:       "Concurrency",
	Interval:          "Interval (ms)",
	StopOnFail:        "Stop after a failure",
	Run:               "Run",
	StartFmt:          "Send %d",
	Stop:              "Stop",
	Close:             "Close",
	RunningFmt:        "Running %d/%d",
	SummaryFmt:        "Done %d/%d · %d ok · %d failed",
	LatencyFmt:        "P50 %s · P95 %s",
	Empty:             "Set it up and press Send; each run's result shows here.",
	NoHistory:         "Batch results are not added to request history; the variable table is kept only in this window.",
	ColIndex:          "#",
	ColVars:           "Variables",
	ColStatus:         "Status",
	ColTime:           "Time",
	ColSize:           "Size",
	DetailFmt:         "Run %d",
	BodyCut:           "Large response: showing the first 256 KB",
	BinaryFmt:         "Binary response (%s)",
	Headers:           "Headers",
	Body:              "Body",
	ErrorLabel:        "Error",
	ExportCSV:         "Export CSV…",
	CopyCSV:           "Copy CSV",
	ExportedFmt:       "Exported to %s",
	ExportUnavailable: "The save dialog is unavailable; use Copy CSV instead.",
	ExportFail:        "Export failed: %s",
	ErrCount:          "Runs must be a whole number from 1 to %d",
	ErrConcurrency:    "Concurrency must be a whole number from 1 to %d",
	ErrInterval:       "Interval must be a whole number of 0 to %d ms",
	ErrTableEmpty:     "The variable table is empty",
	ErrTableHeader:    "Variable name %q in the first line is empty or repeated",
	ErrTableReserved:  "Variable name %q uses a reserved prefix (secret. / data. / steps.)",
	ErrTableRow:       "Line %d has %d values, the header has %d",
	ErrTableRows:      "The variable table holds at most %d rows",
	ErrTableNoRows:    "The variable table has a header but no rows",
	ErrBuildFmt:       "Run %d cannot be built: %s",
	ErrDeniedFmt:      "Network policy denies target %s: %s",
	ConfirmTitle:      "These targets need confirmation before sending (first hop only; redirects are still checked on their own):",
	ConfirmRunFmt:     "Confirm and send all %d",
	UndefinedFmt:      "Undefined variables %s: provide them in the table or the environment, or the batch cannot run",
	Unsupported:       "WebSocket requests cannot be batch sent",
	Canceled:          "Stopped",
}

func (a *App) batchMsg() *batchMessages {
	if a != nil && a.mgr != nil && a.mgr.cfg != nil && parseLanguage(string(a.mgr.cfg.language())) == langEnglish {
		return &batchMessagesEn
	}
	return &batchMessagesZh
}
