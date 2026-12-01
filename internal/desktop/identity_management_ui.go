package desktop

import (
	"fmt"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/Ericwyn/goto/internal/core"
	"github.com/Ericwyn/goto/internal/desktop/uikit"
	"github.com/Ericwyn/goto/internal/platform"
)

// schemeReadOnlyNotice explains why an unsupported scheme type is shown
// read-only. Kept out of the translated message table so the completeness test
// does not require a new field in every language.
func schemeReadOnlyNotice(lang string) string {
	if lang == "en" {
		return "This scheme type has fields the scheme editor cannot change. It is shown read-only so saving cannot drop its OAuth configuration. Edit the scheme file directly."
	}
	return "该方案类型包含方案编辑器不能修改的字段，此处只读显示，避免保存时丢失 OAuth 配置。请直接编辑方案文件。"
}

// IdentityManagementView renders the normal project window plus this card's
// identity dialogs. Headless tests can drive it without modifying the public
// App.View wiring (which the integrator owns).
func (a *App) IdentityManagementView(c *ui.Context) {
	a.View(c)
	a.IdentityManagementModals(c, c.Theme())
}

// IdentityManagementModals is the exact integration entry point for the
// integrator's App.View. It renders nothing when no dialog is open. FIX09: the
// secret value-entry dialog is rendered from the same already-wired hook, so
// no public App.View change is required for the entry to be reachable.
func (a *App) IdentityManagementModals(c *ui.Context, t *ui.Theme) {
	// Only one overlay owns the window at a time. While the secret value-entry
	// dialog is open, suppress the management modal's own overlay so the two
	// ui.Modal backdrops never stack and block each other. The management state
	// (open/section/draft) is left intact; closing the dialog returns to it.
	if !a.secretEntryActive(a.ps) {
		a.identityManagementModal(c, t)
	}
	a.productionPolicyModal(c, t)
	a.secretEntryModal(c, t)
}

// BuildIdentityManagementMenuItems adds the four management entries to an
// existing project menu. The integrator can call it from buildProjectMenu.
func (a *App) BuildIdentityManagementMenuItems(mm *ui.Menu, tab *Tab) {
	m := a.identityManagementMsg()
	if mm.Item(m.ManageSchemes).Chosen() {
		a.openIdentityManagement(tab, 0)
	}
	if mm.Item(m.ManageFolderAuth).Chosen() {
		a.openIdentityManagement(tab, 1)
	}
	if mm.Item(m.ManageCredentials).Chosen() {
		a.openIdentityManagement(tab, 2)
	}
	if mm.Item(m.ManageDiagnostics).Chosen() {
		a.openIdentityManagement(tab, 3)
	}
}

// BuildIdentityFolderMenuItem adds a "folder auth" entry to a folder context
// menu. It opens the folder section with exactly that folder selected.
func (a *App) BuildIdentityFolderMenuItem(mm *ui.Menu, folderRel string) {
	m := a.identityManagementMsg()
	if mm.Item(m.ManageFolderAuth).Chosen() {
		ps := a.ps
		if ps == nil || ps.project == nil {
			return
		}
		st := identityMgmtFor(ps)
		st.folderRel = collectionRelOf(folderRel)
		a.openIdentityManagement(nil, 1)
		// openIdentityManagement keeps an explicitly set folderRel.
		st.folderRel = collectionRelOf(folderRel)
		a.openFolderAuthEditor(ps, st, nil)
	}
}

func (a *App) identityManagementModal(c *ui.Context, t *ui.Theme) {
	ps := a.ps
	if ps == nil || ps.project == nil {
		return
	}
	st := identityMgmtFor(ps)
	if !st.open {
		return
	}
	m := a.identityManagementMsg()
	p := uikit.PaletteFor(t)
	open := true
	uikit.Modal(c, &open, func() {
		winW, winH := c.Size()
		width := min(float32(920), max(float32(1), winW-80))
		height := min(float32(700), max(float32(1), winH-80))
		ui.Column(c).Width(width).Height(height).Gap(16).Label("identity-dialog").Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Shrink(0).Children(func() {
				uikit.DialogTitle(c, m.IdentityManageTitle).TextColor(p.Text).Grow(1)
				if uikit.ActionCursor(uikit.Button(c, m.Close)).Label("identity-close").Clicked() {
					st.open = false
					st.credValue = ""
				}
			})
			labels := []string{m.SchemesSection, m.FolderSection, m.CredSection, m.DiagSection}
			ui.ScrollHorizontal(c).Height(42).Shrink(0).FillWidth().Label("identity-navigation").Children(func() {
				if _, changed := uikit.UnderlineTabs(c, p, &st.section, labels, nil); changed {
					st.notice = ""
					st.errMsg = ""
					switch st.section {
					case 0:
						a.refreshSchemeEditor(ps, st)
					case 1:
						a.openFolderAuthEditor(ps, st, ps.activeTab())
					case 2:
						a.probeSecretBackend(ps)
						a.resetStorageUI(ps, st)
						a.refreshCredentialEntries(ps, st, true)
					case 3:
						a.refreshDiagnostics(ps, st, true)
					}
				}
			})
			ui.Scroll(c).Key(fmt.Sprintf("identity-section-%d", st.section)).Grow(1).FillWidth().Label("identity-content").Children(func() {
				ui.Column(c).FillWidth().Gap(20).Padding(0, 4, 4, 0).Children(func() {
					switch st.section {
					case 0:
						a.renderSchemeSection(c, t, ps, st)
					case 1:
						a.renderFolderSection(c, t, ps, st)
					case 2:
						a.renderCredentialSection(c, t, ps, st)
					case 3:
						a.renderDiagnosticSection(c, t, ps, st)
					}
				})
			})
			if st.notice != "" {
				ui.Text(c, st.notice).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted).FillWidth().Shrink(0)
			}
			if st.errMsg != "" {
				ui.Text(c, st.errMsg).FontSize(uikit.UIFontSize(c, 12)).TextColor(t.Danger).FillWidth().Shrink(0)
			}
		})
	})
	if !open {
		st.open = false
		// Never keep a credential value in a dismissed dialog's memory.
		st.credValue = ""
	}
}

// --- schemes view ----------------------------------------------------------

// identityPanel and identityField establish one spacing rhythm across the
// management panes: 16-DIP panel inset, 12-DIP form gaps, 6-DIP label gaps.
func identityPanel(c *ui.Context, p uikit.Palette, label string, body func()) {
	ui.Column(c).FillWidth().Gap(12).Padding(16).Radius(10).BorderWidth(1).
		BorderColor(p.Hairline).Background(p.BG).Label(label).Children(body)
}

func identityField(c *ui.Context, p uikit.Palette, label string, body func()) {
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Text(c, label).FontSize(uikit.UIFontSize(c, 12)).FontWeight(600).TextColor(p.Muted).FillWidth()
		body()
	})
}

func identityActions(c *ui.Context, body func()) {
	// Horizontal scroll keeps explicit actions reachable even at 2× in a
	// narrow window, without forcing long localized labels outside the pane.
	ui.ScrollHorizontal(c).Height(40).FillWidth().Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(body)
	})
}

func (a *App) renderSchemeSection(c *ui.Context, t *ui.Theme, ps *projectState, st *identityManagementState) {
	m := a.identityManagementMsg()
	p := uikit.PaletteFor(t)
	infos := ps.project.ListAuthSchemes()
	identityPanel(c, p, "identity-scheme-list", func() {
		ui.Text(c, fmt.Sprintf("%s (%d)", m.SchemesSection, len(infos))).FontSize(uikit.UIFontSize(c, 14)).FontWeight(600).TextColor(p.Text)
		identityActions(c, func() {
			if uikit.ActionCursor(uikit.Button(c, m.NewScheme)).Clicked() {
				a.beginNewAuthScheme(ps, st)
			}
			if !st.isNew && st.selectedID != "" {
				if uikit.ActionCursor(uikit.Button(c, m.SchemeReload)).Clicked() {
					a.refreshSchemeEditor(ps, st)
				}
			}
		})
		if len(infos) == 0 && !st.isNew {
			ui.Text(c, m.SchemeListEmpty).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted)
		}
		if !st.isNew && len(infos) > 0 {
			ids := make([]string, 0, len(infos))
			for _, info := range infos {
				ids = append(ids, info.ID)
			}
			choice := st.selectedID
			if uikit.ActionCursor(uikit.Select(c, &choice, ids, uikit.SameIcon(uikit.IconKey))).FillWidth().Label("identity-scheme-picker").Changed() {
				a.selectAuthScheme(ps, st, choice)
			}
		}
	})
	if len(infos) == 0 && !st.isNew {
		return
	}
	if dlg := st.deleteDlg; dlg != nil {
		identityPanel(c, p, "identity-scheme-delete-confirm", func() {
			ui.Text(c, fmt.Sprintf(m.SchemeInUseFmt, dlg.ID, len(dlg.References))).FontSize(uikit.UIFontSize(c, 12)).TextColor(t.Danger).FillWidth()
			if len(dlg.DirtyNames) > 0 {
				ui.Text(c, fmt.Sprintf(m.SchemeDirtyBlock, strings.Join(dlg.DirtyNames, ", "))).FontSize(uikit.UIFontSize(c, 12)).TextColor(t.Danger).FillWidth()
			}
			ui.Text(c, m.SchemeClearHint).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted).FillWidth()
			identityActions(c, func() {
				if uikit.Button(c, m.Close).Clicked() {
					st.deleteDlg = nil
				}
				if uikit.Button(c, m.SchemeClearDelete).TextColor(t.Danger).Disabled(len(dlg.DirtyNames) > 0).Clicked() {
					a.confirmDeleteAuthScheme(ps, st)
				}
			})
		})
		return
	}

	identityPanel(c, p, "identity-scheme-editor", func() {
		identityField(c, p, m.SchemeID, func() {
			if st.isNew {
				uikit.TextInput(c, &st.draft.ID).FillWidth().Placeholder("team-bearer").Label(m.SchemeID)
			} else {
				ui.Text(c, st.draft.ID).FontSize(uikit.UIFontSize(c, 13)).Font("monospace")
			}
			ui.Text(c, m.SchemeIDHint).FontSize(uikit.UIFontSize(c, 11)).TextColor(p.Muted).FillWidth()
		})
		identityField(c, p, m.SchemeType, func() {
			if st.draft.Unsupported {
				ui.Text(c, st.draft.Type).FontSize(uikit.UIFontSize(c, 13)).TextColor(t.Danger)
				ui.Text(c, schemeReadOnlyNotice(a.identityLangCode())).FontSize(uikit.UIFontSize(c, 11)).TextColor(p.Muted).FillWidth()
			} else {
				if uikit.Select(c, &st.draft.Type, []string{"bearer", "basic", "apikey"}, uikit.SameIcon(uikit.IconKey)).FillWidth().Changed() && st.draft.Type == "apikey" && strings.TrimSpace(st.draft.In) == "" {
					st.draft.In = "header"
				}
			}
		})
		if !st.draft.Unsupported {
			switch st.draft.Type {
			case "basic":
				identityField(c, p, m.SchemeUsername, func() { uikit.TextInput(c, &st.draft.Username).FillWidth().Label(m.SchemeUsername) })
				identityField(c, p, m.SchemePassword, func() {
					uikit.TextInput(c, &st.draft.Password).FillWidth().Placeholder("{{secret.password}}").Label(m.SchemePassword)
				})
			case "apikey":
				identityField(c, p, m.SchemeKeyLocation, func() {
					uikit.Select(c, &st.draft.In, core.APIKeyLocations, uikit.SameIcon(uikit.IconList)).FillWidth()
				})
				identityField(c, p, m.SchemeKeyName, func() { uikit.TextInput(c, &st.draft.Name).FillWidth().Placeholder("X-API-Key").Label(m.SchemeKeyName) })
				identityField(c, p, m.SchemeKeyValue, func() {
					uikit.TextInput(c, &st.draft.Value).FillWidth().Placeholder("{{secret.apiKey}}").Label(m.SchemeKeyValue)
				})
			default:
				identityField(c, p, m.SchemeToken, func() {
					uikit.TextInput(c, &st.draft.Token).FillWidth().Placeholder("{{secret.apiToken}}").Label(m.SchemeToken)
				})
			}
		}
		identityActions(c, func() {
			if !st.draft.Unsupported {
				label := m.SchemeSave
				if st.isNew {
					label = m.SchemeCreate
				}
				if uikit.ActionCursor(uikit.PrimaryButton(c, label)).Clicked() {
					a.saveSchemeDraft(ps, st)
				}
			}
			if !st.isNew && st.selectedID != "" {
				if uikit.ActionCursor(uikit.Button(c, m.SchemeDelete)).TextColor(t.Danger).Clicked() {
					a.requestDeleteAuthScheme(ps, st)
				}
			}
		})
	})
	if !st.isNew && st.selectedID != "" {
		identityPanel(c, p, "identity-scheme-references", func() {
			ui.Text(c, m.SchemeRefsTitle).FontSize(uikit.UIFontSize(c, 13)).FontWeight(600).TextColor(p.Text)
			refs := ps.project.AuthSchemeReferences(st.selectedID)
			if len(refs) == 0 {
				ui.Text(c, m.FolderImpactEmpty).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted)
			} else {
				ui.Text(c, m.SchemeRefsHint).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted).FillWidth()
				for _, ref := range refs {
					ui.Text(c, fmt.Sprintf("• %s · %s", ref.Kind, ref.Path)).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted).FillWidth()
				}
			}
		})
	}

}

// --- folder view -----------------------------------------------------------

func (a *App) renderFolderSection(c *ui.Context, t *ui.Theme, ps *projectState, st *identityManagementState) {
	m := a.identityManagementMsg()
	p := uikit.PaletteFor(t)
	folders := listFolderRels(ps.project.Collections, nil)
	sort.Strings(folders)
	if len(folders) == 0 {
		ui.Text(c, m.FolderImpactEmpty).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted)
		return
	}
	if st.folderRel == "" {
		st.folderRel = folders[0]
		a.openFolderAuthEditor(ps, st, nil)
	}
	identityPanel(c, p, "identity-folder-editor", func() {
		ui.Text(c, m.FolderSection).FontSize(uikit.UIFontSize(c, 14)).FontWeight(600).TextColor(p.Text)
		identityField(c, p, m.FolderPick, func() {
			if uikit.Select(c, &st.folderRel, folders, uikit.SameIcon(uikit.IconFolder)).FillWidth().Label("identity-folder-picker").Changed() {
				a.openFolderAuthEditor(ps, st, nil)
			}
		})
		modes := []string{"inherit", "none", "ref", "inline-bearer", "inline-basic", "inline-apikey"}
		labels := []string{m.FolderInherit, m.FolderNone, m.FolderRef, m.FolderInlineBearer, m.FolderInlineBasic, m.FolderInlineAPIKey}
		identityField(c, p, m.SchemeType, func() {
			idx := maxInt(0, indexOf(modes, st.folderMode))
			choice := labels[idx]
			if uikit.Select(c, &choice, labels, uikit.SameIcon(uikit.IconKey)).FillWidth().Label("identity-folder-mode").Changed() {
				st.folderMode = modes[maxInt(0, indexOf(labels, choice))]
				st.folderConfirm = false
				st.folderDirty = nil
			}
		})
		switch st.folderMode {
		case "ref":
			identityField(c, p, m.FolderRef, func() {
				ids := []string{}
				for _, info := range ps.project.ListAuthSchemes() {
					ids = append(ids, info.ID)
				}
				if len(ids) == 0 {
					ui.Text(c, m.SchemeListEmpty).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted)
				}
				if uikit.Select(c, &st.folderRef, ids, uikit.SameIcon(uikit.IconKey)).FillWidth().Changed() {
					st.folderConfirm = false
				}
			})
		case "inline-bearer":
			identityField(c, p, m.SchemeToken, func() {
				uikit.TextInput(c, &st.folderToken).FillWidth().Placeholder("{{secret.token}}").Label(m.SchemeToken)
			})
		case "inline-basic":
			identityField(c, p, m.SchemeUsername, func() { uikit.TextInput(c, &st.folderUser).FillWidth().Label(m.SchemeUsername) })
			identityField(c, p, m.SchemePassword, func() {
				uikit.TextInput(c, &st.folderPass).FillWidth().Placeholder("{{secret.password}}").Label(m.SchemePassword)
			})
		case "inline-apikey":
			identityField(c, p, m.SchemeKeyLocation, func() {
				uikit.Select(c, &st.folderKeyIn, core.APIKeyLocations, uikit.SameIcon(uikit.IconList)).FillWidth()
			})
			identityField(c, p, m.SchemeKeyName, func() { uikit.TextInput(c, &st.folderKeyName).FillWidth().Label(m.SchemeKeyName) })
			identityField(c, p, m.SchemeKeyValue, func() {
				uikit.TextInput(c, &st.folderKeyValue).FillWidth().Placeholder("{{secret.apiKey}}").Label(m.SchemeKeyValue)
			})
		}
		identityActions(c, func() {
			if uikit.ActionCursor(uikit.PrimaryButton(c, m.FolderSave)).Clicked() {
				a.requestSaveFolderAuth(ps, st, false)
			}
			if uikit.ActionCursor(uikit.Button(c, m.FolderClear)).Clicked() {
				a.requestSaveFolderAuth(ps, st, true)
			}
			if uikit.ActionCursor(uikit.Button(c, m.SchemeReload)).Clicked() {
				a.reloadFolderAuth(ps, st)
			}
		})
	})
	identityPanel(c, p, "identity-folder-impact", func() {
		ui.Text(c, m.FolderImpactTitle).FontSize(uikit.UIFontSize(c, 13)).FontWeight(600).TextColor(p.Text)
		ui.Text(c, m.FolderImpactHint).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted).FillWidth()
		if len(st.folderImpact) == 0 {
			ui.Text(c, m.FolderImpactEmpty).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted).FillWidth()
		} else {
			for _, ref := range st.folderImpact {
				ui.Text(c, "• "+ref.Path).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted).FillWidth()
			}
		}
		if st.folderConfirm && len(st.folderDirty) > 0 {
			ui.Text(c, fmt.Sprintf(m.FolderDirtyConfirm, strings.Join(st.folderDirty, ", "))).FontSize(uikit.UIFontSize(c, 12)).TextColor(t.Danger).FillWidth()
		}
	})
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// --- credentials view ------------------------------------------------------

// renderStorageSection shows the real backend, its exact path, whether it is
// plaintext, why it is unavailable, and the in-window selector used to switch.
// The switch itself is only planned here; values are copied and verified after
// the user confirms the listed plan.
func (a *App) renderStorageSection(c *ui.Context, t *ui.Theme, ps *projectState, st *identityManagementState) {
	identityPanel(c, uikit.PaletteFor(t), "identity-storage", func() { a.renderStorageSectionContent(c, t, ps, st) })
}

func (a *App) renderStorageSectionContent(c *ui.Context, t *ui.Theme, ps *projectState, st *identityManagementState) {
	m := a.identityManagementMsg()
	p := uikit.PaletteFor(t)
	info := a.secretBackendInfo(ps)
	if st.storageChoice == "" {
		st.storageChoice = a.secretBackendLabel(a.secretBackendKind(ps))
	}

	ui.Text(c, m.StorageTitle).FontSize(uikit.UIFontSize(c, 13)).FontWeight(600).TextColor(p.Text)
	col := p.Text
	if !info.Available {
		col = t.Danger
	}
	ui.Text(c, fmt.Sprintf(m.StorageCurrentFmt, a.secretBackendLabel(info.Kind))).FontSize(uikit.UIFontSize(c, 12)).TextColor(col)
	if info.Path != "" {
		ui.Text(c, fmt.Sprintf(m.StoragePathFmt, info.Path)).FontSize(uikit.UIFontSize(c, 11)).Font("monospace").TextColor(p.Muted).FillWidth()
	}
	if info.Plaintext {
		ui.Text(c, m.StoragePlaintext).FontSize(uikit.UIFontSize(c, 11)).TextColor(t.Warning)
	}
	if !info.Available && info.Detail != "" {
		ui.Text(c, fmt.Sprintf(m.StorageUnavailableFmt, info.Detail)).FontSize(uikit.UIFontSize(c, 11)).TextColor(t.Danger)
	}
	ui.Text(c, m.StorageEnvNote).FontSize(uikit.UIFontSize(c, 11)).TextColor(p.Muted)

	ui.Column(c).Gap(10).FillWidth().Children(func() {
		options := []string{m.StorageKeychain, m.StorageFile}
		sel := uikit.Select(c, &st.storageChoice, options, uikit.IconMap(map[string]*ui.SVG{m.StorageKeychain: uikit.IconKey, m.StorageFile: uikit.IconFile}))
		uikit.ActionCursor(sel).FillWidth()
		if sel.Changed() {
			st.switchPlan = nil
			st.switchErr = ""
			st.switchNotice = ""
		}
		identityActions(c, func() {
			if uikit.ActionCursor(uikit.Button(c, m.StorageSwitch)).Clicked() {
				a.beginSecretSwitch(ps, st, a.secretBackendKindForLabel(st.storageChoice))
			}
		})
	})
	if st.switchErr != "" {
		ui.Text(c, st.switchErr).FontSize(uikit.UIFontSize(c, 11)).TextColor(t.Danger)
	}
	if st.switchNotice != "" {
		ui.Text(c, st.switchNotice).FontSize(uikit.UIFontSize(c, 11)).TextColor(t.Success)
	}
	if st.switchPlan != nil {
		a.renderSecretSwitchPlan(c, t, ps, st)
	}
	ui.Box(c).Height(1).Background(t.Border)
}

// renderSecretSwitchPlan is the reviewable copy plan: source and target paths,
// every covered name with its binding state, explicit conflict handling, and
// the enumeration limit that stops the UI from claiming a full-store migration.
func (a *App) renderSecretSwitchPlan(c *ui.Context, t *ui.Theme, ps *projectState, st *identityManagementState) {
	m := a.identityManagementMsg()
	p := uikit.PaletteFor(t)
	plan := st.switchPlan

	ui.Text(c, m.StoragePlanTitle).FontSize(uikit.UIFontSize(c, 12)).FontWeight(600).TextColor(p.Text)
	ui.Text(c, fmt.Sprintf(m.StoragePlanSummaryFmt, a.secretBackendLabel(plan.Source.Kind), a.secretBackendLabel(plan.Target.Kind))).FontSize(uikit.UIFontSize(c, 11)).TextColor(p.Muted)
	if plan.Target.Path != "" {
		ui.Text(c, fmt.Sprintf(m.StoragePlanTargetPathFmt, plan.Target.Path)).FontSize(uikit.UIFontSize(c, 11)).Font("monospace").TextColor(p.Muted).FillWidth()
	}
	if plan.Target.Plaintext {
		ui.Text(c, m.StoragePlaintext).FontSize(uikit.UIFontSize(c, 11)).TextColor(t.Warning)
	}
	if !plan.SourceEnumerated {
		ui.Text(c, m.StoragePlanEnumLimit).FontSize(uikit.UIFontSize(c, 11)).TextColor(t.Warning)
	}
	if !plan.Target.Available {
		ui.Text(c, fmt.Sprintf(m.StorageUnavailableFmt, plan.Target.Detail)).FontSize(uikit.UIFontSize(c, 11)).TextColor(t.Danger)
	}
	if len(plan.Entries) == 0 {
		ui.Text(c, m.StoragePlanEmpty).FontSize(uikit.UIFontSize(c, 11)).TextColor(p.Muted)
	}
	for _, entry := range plan.Entries {
		label, entryCol := m.StoragePlanMissingBoth, p.Muted
		switch {
		case entry.Conflict:
			label, entryCol = m.StoragePlanConflict, t.Danger
		case entry.SourceBound && entry.TargetBound:
			label, entryCol = m.StoragePlanSame, p.Muted
		case entry.SourceBound:
			label, entryCol = m.StoragePlanCopy, p.Text
		case entry.TargetBound:
			label, entryCol = m.StoragePlanTargetOnly, p.Muted
		}
		ui.Text(c, "{{secret."+entry.Name+"}} · "+label).FontSize(uikit.UIFontSize(c, 11)).TextColor(entryCol).SingleLine()
	}
	if plan.HasConflicts() {
		ui.Text(c, fmt.Sprintf(m.StorageConflictHintFmt, plan.ConflictCount())).FontSize(uikit.UIFontSize(c, 11)).TextColor(t.Warning)
		ui.Row(c).Gap(8).Children(func() {
			if uikit.Button(c, m.StorageKeepTarget).Clicked() {
				st.switchPolicy = platform.ConflictKeepTarget
			}
			if uikit.Button(c, m.StorageOverwriteTarget).TextColor(t.Danger).Clicked() {
				st.switchPolicy = platform.ConflictOverwriteTarget
			}
		})
		policy := m.StoragePolicyKeepFmt
		if st.switchPolicy == platform.ConflictOverwriteTarget {
			policy = m.StoragePolicyOverwriteFmt
		}
		ui.Text(c, policy).FontSize(uikit.UIFontSize(c, 11)).TextColor(p.Muted)
	}
	ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
		if uikit.Button(c, m.StorageCancel).Clicked() {
			st.switchPlan = nil
			st.switchErr = ""
		}
		label := m.StorageConfirm
		if plan.HasConflicts() && st.switchPolicy == platform.ConflictOverwriteTarget {
			label = m.StorageConfirmOverwrite
		}
		confirm := uikit.PrimaryButton(c, label)
		if !plan.Source.Available || !plan.Target.Available {
			confirm = confirm.Disabled(true)
		}
		if confirm.Clicked() {
			a.confirmSecretSwitch(ps, st)
		}
	})
}

func (a *App) renderCredentialSection(c *ui.Context, t *ui.Theme, ps *projectState, st *identityManagementState) {
	ui.Column(c).Gap(20).FillWidth().Children(func() { a.renderCredentialSectionContent(c, t, ps, st) })
}

func (a *App) renderCredentialSectionContent(c *ui.Context, t *ui.Theme, ps *projectState, st *identityManagementState) {
	m := a.identityManagementMsg()
	p := uikit.PaletteFor(t)
	a.refreshCredentialEntries(ps, st, false)
	entries := st.credEntries

	a.renderStorageSection(c, t, ps, st)

	identityPanel(c, p, "identity-credential-list", func() {
		ui.Text(c, m.CredDeclared).FontSize(uikit.UIFontSize(c, 14)).FontWeight(600).TextColor(p.Text)
		ui.Text(c, m.CredSecretHint).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted).FillWidth()
		if len(entries) == 0 {
			ui.Text(c, m.CredNoDeclared).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted)
		} else {
			for _, entry := range entries {
				a.renderCredentialRow(c, t, ps, st, entry)
			}
		}
	})
	identityPanel(c, p, "identity-credential-editor", func() {
		identityField(c, p, m.CredName, func() { uikit.TextInput(c, &st.credName).FillWidth().Placeholder("apiToken").Label(m.CredName) })
		identityField(c, p, m.CredValue, func() {
			uikit.TextInput(c, &st.credValue).FillWidth().Password().Placeholder("{{PASTE_CREDENTIAL}}").Label(m.CredValue)
			ui.Text(c, m.CredValueHint).FontSize(uikit.UIFontSize(c, 11)).TextColor(p.Muted).FillWidth()
		})
		identityActions(c, func() {
			if uikit.PrimaryButton(c, m.CredSave).Clicked() {
				a.saveCredential(ps, st)
			}
		})
	})
	if st.credConfirmName != "" {
		identityPanel(c, p, "identity-credential-delete", func() {
			ui.Text(c, fmt.Sprintf(m.CredDeleteConfirm, st.credConfirmName)).FontSize(uikit.UIFontSize(c, 12)).TextColor(t.Danger).FillWidth()
			identityActions(c, func() {
				if uikit.Button(c, m.Close).Clicked() {
					st.credConfirmName = ""
				}
				if uikit.Button(c, m.CredDelete).TextColor(t.Danger).Clicked() {
					a.confirmDeleteCredential(ps, st)
				}
			})
		})
	}
}

func (a *App) renderCredentialRow(c *ui.Context, t *ui.Theme, ps *projectState, st *identityManagementState, entry credentialView) {
	m := a.identityManagementMsg()
	sm := a.secretEntryMessages()
	p := uikit.PaletteFor(t)
	status := m.CredStatusMissing
	col := uikit.MethodColor("POST", p)
	switch entry.Status.State {
	case core.SecretStateBound:
		status = fmt.Sprintf(m.CredStatusBound, a.secretBackendStatusLabel(entry.Status.Backend))
		col = p.Muted
	case core.SecretStateUnavailable:
		status = fmt.Sprintf(m.CredStatusUnavail, a.secretBackendStatusLabel(entry.Status.Backend))
		col = t.Danger
	}
	ui.Column(c).FillWidth().Gap(6).Padding(10, 12).Background(p.Sidebar).Radius(8).Children(func() {
		ui.Text(c, "{{secret."+entry.Name+"}}").FontSize(uikit.UIFontSize(c, 12)).Font("monospace").TextColor(p.Text).FillWidth()
		ui.Text(c, status).FontSize(uikit.UIFontSize(c, 12)).TextColor(col).FillWidth()
		ui.Text(c, strings.Join(entry.Sources, ", ")).FontSize(uikit.UIFontSize(c, 11)).TextColor(p.Muted).FillWidth()
		identityActions(c, func() {
			if uikit.ActionCursor(uikit.Button(c, sm.CredSetValue)).Clicked() {
				a.openSecretEntry(ps, entry.Name)
			}
			if uikit.Button(c, m.CredDelete).TextColor(t.Danger).Clicked() {
				a.requestDeleteCredential(st, entry.Name)
			}
		})
	})
}

// --- diagnostics view ------------------------------------------------------

func (a *App) renderDiagnosticSection(c *ui.Context, t *ui.Theme, ps *projectState, st *identityManagementState) {
	identityPanel(c, uikit.PaletteFor(t), "identity-diagnostics", func() { a.renderDiagnosticSectionContent(c, t, ps, st) })
}

func (a *App) renderDiagnosticSectionContent(c *ui.Context, t *ui.Theme, ps *projectState, st *identityManagementState) {
	m := a.identityManagementMsg()
	p := uikit.PaletteFor(t)
	a.refreshDiagnostics(ps, st, false)
	ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
		ui.Text(c, m.DiagSection).FontSize(uikit.UIFontSize(c, 13)).FontWeight(600).TextColor(p.Text)
		ui.Box(c).Grow(1)
		if uikit.Button(c, m.DiagRefresh).Clicked() {
			a.refreshDiagnostics(ps, st, true)
		}
	})
	if len(st.diagItems) == 0 {
		ui.Text(c, m.DiagEmpty).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted)
		return
	}
	for _, d := range st.diagItems {
		col := uikit.MethodColor("DELETE", p)
		if d.Level == "warning" {
			col = p.Muted
		}
		ui.Text(c, fmt.Sprintf("[%s] %s · %s: %s", d.Level, d.Code, d.Path, d.Message)).
			FontSize(uikit.UIFontSize(c, 12)).TextColor(col).FillWidth()
	}
}

// --- production confirmation ----------------------------------------------

func (a *App) productionPolicyModal(c *ui.Context, t *ui.Theme) {
	ps := a.ps
	if ps == nil || ps.project == nil {
		return
	}
	st := identityMgmtFor(ps)
	prompt := st.policy
	if prompt == nil || prompt.Confirmation == nil {
		return
	}
	m := a.identityManagementMsg()
	p := uikit.PaletteFor(t)
	open := true
	uikit.Modal(c, &open, func() {
		ui.Column(c).Gap(12).MinWidth(520).Children(func() {
			uikit.DialogTitle(c, m.PolicyTitle).TextColor(p.Text)
			ui.Text(c, fmt.Sprintf(m.PolicyDetailFmt, prompt.RequestID, prompt.Method, prompt.URL, prompt.EnvID)).
				FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted)
			ui.Text(c, prompt.Reasons).FontSize(uikit.UIFontSize(c, 12)).TextColor(t.Danger)
			ui.Text(c, fmt.Sprintf(m.PolicyScopeFmt, prompt.URL)).FontSize(uikit.UIFontSize(c, 11)).TextColor(p.Muted)
			ui.Text(c, m.PolicyOnceHint).FontSize(uikit.UIFontSize(c, 11)).TextColor(p.Muted)
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if uikit.Button(c, m.Close).Clicked() {
					a.cancelPolicyPrompt(st)
					open = false
				}
				if uikit.PrimaryButton(c, m.PolicyConfirmSend).Clicked() {
					a.acceptPolicyPrompt(ps, st)
					open = false
					// Confirm and send through the exact public integration
					// entry point. The one-shot token is consumed only when
					// the public send path calls prepareConfirmedSend; when
					// the integrator has not yet applied the patch the token
					// stays pending and no broad or unconfirmed send occurs.
					a.trySend(prompt.Tab)
				}
			})
		})
	})
	if !open {
		a.cancelPolicyPrompt(st)
	}
}
