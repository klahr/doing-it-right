package app

import (
	"git.sr.ht/~klahr/doing-it-right/dir/components"
)

func (m Model) View() string {
	switch m.view {
	case ViewConnect:
		return m.connect.View()
	}

	phase := ""
	keys := "ctrl+c: quit"
	switch m.view {
	case ViewPlanning:
		phase = "PLANNING"
		keys = "tab: section  ←→: adjust  r: ready  ctrl+c: quit"
	case ViewDiving:
		phase = "DIVING"
		keys = "k/j: inflate/deflate  0: stop  g: gas  !: abort  ctrl+c: quit"
	case ViewDebrief:
		phase = "DEBRIEF"
		keys = "c/enter: continue  q: quit"
	}

	statusBar := components.StatusBar(m.connected, phase, keys, m.width)

	var content string
	switch m.view {
	case ViewPlanning:
		content = m.planning.View()
	case ViewDiving:
		content = m.diving.View()
	case ViewDebrief:
		content = m.debrief.View()
	}

	return content + "\n" + statusBar
}
