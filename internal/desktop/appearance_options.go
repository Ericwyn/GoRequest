package desktop

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/Ericwyn/goto/internal/desktop/uikit"
)

var interfaceScales = [...]float32{1, 1.1, 1.2, 1.3, 1.4, 1.5, 2}

func normalizedInterfaceScale(v float32) float32 {
	for _, allowed := range interfaceScales {
		if v == allowed {
			return v
		}
	}
	return 1
}

func (s *configStore) interfaceScale() float32 {
	if s == nil {
		return 1
	}
	return normalizedInterfaceScale(s.cfg.InterfaceScale)
}

func (s *configStore) setInterfaceScale(v float32) {
	s.cfg.InterfaceScale = normalizedInterfaceScale(v)
	_ = s.save()
	if s.onScaleChanged != nil {
		s.onScaleChanged()
	}
}

func (s *configStore) separateTitleBar() bool {
	return s != nil && s.cfg.SeparateTitleBar
}

func (s *configStore) setSeparateTitleBar(v bool) {
	s.cfg.SeparateTitleBar = v
	_ = s.save()
}

func interfaceScaleLabel(v float32) string { return fmt.Sprintf("%g×", v) }

func interfaceScaleChoices() []string {
	choices := make([]string, len(interfaceScales))
	for i, v := range interfaceScales {
		choices[i] = interfaceScaleLabel(v)
	}
	return choices
}

func appearanceExtraSettings(c *ui.Context, p uikit.Palette, m *messages, cfg *configStore) {
	settingsGroup(c, p, m.InterfaceScaleLabel, func() {
		ui.Column(c).Gap(8).FillWidth().Children(func() {
			choice := interfaceScaleLabel(cfg.interfaceScale())
			if uikit.ActionCursor(uikit.Select(c, &choice, interfaceScaleChoices(), uikit.SameIcon(uikit.IconMonitor))).Width(150).Changed() {
				for _, v := range interfaceScales {
					if interfaceScaleLabel(v) == choice {
						cfg.setInterfaceScale(v)
						// Request a rebuild at the new logical size in this frame,
						// rather than waiting for the next input event.
						c.SetZoom(v)
						break
					}
				}
			}
			ui.Text(c, m.InterfaceScaleHint).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted).FillWidth()
		})
	})
	settingsGroup(c, p, m.SeparateTitleBarLabel, func() {
		ui.Column(c).Gap(8).FillWidth().Children(func() {
			ui.Row(c).Gap(12).FillWidth().AlignItems(ui.Center).Children(func() {
				enabled := cfg.separateTitleBar()
				if uikit.Switch(c, &enabled).Label(m.SeparateTitleBarToggle).Changed() {
					cfg.setSeparateTitleBar(enabled)
				}
				ui.Text(c, m.SeparateTitleBarToggle).FontSize(uikit.UIFontSize(c, 13)).TextColor(p.Text).Grow(1)
			})
			ui.Text(c, m.SeparateTitleBarHint).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted).FillWidth()
		})
	})
}

// Invalidate, rather than rebuild windows: each keeps its buffers, selections
// and unsaved edits. Update also works with lifecycle test doubles.
func (m *Manager) invalidateWindows() {
	for _, a := range m.workspaces {
		if a.win != nil && !a.win.IsDestroyed() {
			a.win.Update(func() {})
		}
	}
	if m.welcome != nil && m.welcome.win != nil && !m.welcome.win.IsDestroyed() {
		m.welcome.win.Update(func() {})
	}
}
