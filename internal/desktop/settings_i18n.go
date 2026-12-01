package desktop

// This file holds the wording introduced by the settings interface's
// left-category / right-content layout (FIX05). The shared translation catalog
// lives in i18n.go; the category names are kept here so this card does not edit
// that shared file. Group titles shown inside the content pane still come from
// the main catalog (Appearance/Language/Startup/…) or from their own owners
// (workspace preferences, Markdown preview), so no existing text moves.

// settingsCategory identifies one entry in the settings window's left rail.
// The order below is the display order.
type settingsCategory int

const (
	settingsCategoryAppearance settingsCategory = iota
	settingsCategoryLanguage
	settingsCategoryStartup
	settingsCategoryWorkspace
	settingsCategoryNetwork
	settingsCategoryMarkdown
	settingsCategoryHistory
	settingsCategoryAbout
	settingsCategoryCount
)

// settingsCategoryTitles returns the rail's category labels in display order.
// Every category maps to real, working settings; there are no placeholders.
func settingsCategoryTitles(l language) []string {
	if l == langEnglish {
		return []string{
			"Appearance",
			"Language",
			"Startup & Close",
			"Workspace",
			"Network & TLS",
			"Markdown preview",
			"History",
			"About",
		}
	}
	return []string{
		"外观",
		"语言",
		"启动与关闭",
		"工作区偏好",
		"网络与证书",
		"Markdown 预览",
		"历史",
		"关于",
	}
}

// aboutTexts holds the About pane's own labels and the fixed project facts.
type aboutTexts struct {
	Developer, Contact, Project, Updates             string
	Upstream, License, Source, Attribution, Warranty string
}

const (
	aboutDeveloperName = "Ericwyn / GoTo contributors"
	aboutContactEmail  = "w2084151024@gmail.com" // Original author contact, not the GoTo maintainer.
	aboutProjectURL    = "https://github.com/Ericwyn/goto"
	aboutUpstreamURL   = "https://github.com/Flyinsky2004/GoRequest"
)

func aboutTextsFor(l language) aboutTexts {
	if l == langEnglish {
		return aboutTexts{Developer: "Maintainer", Contact: "Original contact", Project: "Project / source", Updates: "Updates",
			Upstream: "Original project", License: "License & notices", Source: "Corresponding source",
			Attribution: "GoTo is an independently maintained modified version of GoRequest by Flyinsky2004 and contributors. Modifications © 2026 Ericwyn and GoTo contributors. Renamed on December 1, 2026; original copyright and AGPL-3.0 notices are retained. No upstream endorsement is implied.",
			Warranty:    "GNU AGPL-3.0 · You may redistribute and modify this software under the license. Provided without any warranty; see the full license and notices below."}
	}
	return aboutTexts{Developer: "维护者", Contact: "原版联系邮箱", Project: "项目 / 源码", Updates: "检查更新",
		Upstream: "原版项目", License: "许可证与声明", Source: "对应版本源码",
		Attribution: "GoTo 基于 Flyinsky2004 及贡献者的 GoRequest 修改并独立维护。修改部分 © 2026 Ericwyn 及 GoTo 贡献者；2026-12-01 更名，保留原版版权与 AGPL-3.0 声明，不代表原作者背书。",
		Warranty:    "GNU AGPL-3.0 · 你可以按许可证条款再分发和修改本软件。本软件不提供任何担保；完整条款与来源声明见下方。"}
}
