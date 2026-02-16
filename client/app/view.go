package app

import (
	"fmt"

	"git.sr.ht/~klahr/doing-it-right/client/components"
)

func (m Model) View() string {
	switch m.view {
	case ViewConnect:
		return m.connect.View()
	}

	phase := ""
	keys := "ctrl+c: quit"
	switch m.view {
	case ViewLobby:
		phase = fmt.Sprintf("LOBBY [%s]", m.sessionCode)
		keys = "r: ready  s: start  ctrl+c: quit"
	case ViewPlanning:
		phase = fmt.Sprintf("PLANNING [%s]", m.sessionCode)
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
	case ViewLobby:
		content = m.lobby.View()
	case ViewPlanning:
		content = m.planning.View()
	case ViewDiving:
		content = m.diving.View()
	case ViewDebrief:
		content = m.debrief.View()
	}

	return content + "\n" + statusBar
}
