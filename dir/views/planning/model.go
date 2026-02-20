package planning

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"git.sr.ht/~klahr/doing-it-right/dir/components"
	"git.sr.ht/~klahr/doing-it-right/protocol"
)

// Focus tracks which section of the plan editor is active.
type Focus int

const (
	FocusPlan Focus = iota
	FocusGear
	FocusSlate
	FocusGas
	focusCount
)

// Field tracks which specific field is selected within the plan section.
type Field int

const (
	FieldMaxDepth Field = iota
	FieldBottomTime
	FieldGFLow
	FieldGFHigh
	fieldCount
)

// GearField tracks which sub-row is active within the gear section.
type GearField int

const (
	GearFieldSuit GearField = iota
	GearFieldWing
	GearFieldBackplate
	GearFieldFins
	GearFieldLead
	gearFieldCount
)

// Internal messages emitted by the planning view.

type SendPlanMsg struct {
	Plan protocol.DivePlan
}

type StartDiveMsg struct{}

// Model is the planning phase view.
type Model struct {
	Scenario *protocol.Scenario
	Plan     protocol.DivePlan

	focus          Focus
	field          Field
	gearField      GearField
	gearCursor     int
	availableGear  []protocol.GearPreset
	wingCursor          int
	availableWings      []protocol.Wing
	backplateCursor     int
	availableBackplates []protocol.Backplate
	finCursor           int
	availableFins       []protocol.Fin
	availableGas        []protocol.GasPreset
	gasCursor      int
	slateCursor   int
	slateCol      int  // 0=type, 1=depth, 2=time, 3=gas
	slateEditing  bool // true when editing a cell value
	err           string
	width         int
	height        int
}

func New() Model {
	return Model{
		Plan: protocol.DivePlan{
			MaxDepthM:   30,
			BottomTimeM: 20,
			GFLow:       30,
			GFHigh:      70,
		},
	}
}

// Init initializes the planning view with scenario data.
func (m *Model) Init(scenario *protocol.Scenario) {
	m.Scenario = scenario

	m.Plan = protocol.DivePlan{
		GFLow:  30,
		GFHigh: 70,
	}
	if scenario != nil {
		m.Plan.ScenarioID = scenario.ID
		m.Plan.MaxDepthM = scenario.TargetDepthM
		if len(scenario.AvailableCylinders) > 0 {
			m.Plan.Cylinders = scenario.AvailableCylinders
		}
		if len(scenario.AvailableGear) > 0 {
			m.availableGear = scenario.AvailableGear
		}
		// Build available gas list from scenario cylinders
		m.availableGas = nil
		for _, c := range scenario.AvailableCylinders {
			for _, p := range protocol.GasPresets {
				if p.Label == c.GasMix.Label {
					m.availableGas = append(m.availableGas, p)
					break
				}
			}
		}
	}

	// Default gas: all presets
	if len(m.availableGas) == 0 {
		m.availableGas = protocol.GasPresets
	}

	// Default gear
	if len(m.availableGear) == 0 {
		m.availableGear = []protocol.GearPreset{protocol.DefaultGearPreset()}
	}
	m.gearCursor = 0
	m.Plan.Gear = m.availableGear[0]
	m.Plan.WeightbeltKg = m.availableGear[0].OverweightKg

	// Wings
	if scenario != nil && len(scenario.AvailableWings) > 0 {
		m.availableWings = scenario.AvailableWings
	}
	if len(m.availableWings) == 0 {
		m.availableWings = protocol.WingPresets
	}
	m.wingCursor = 0
	m.Plan.Wing = m.availableWings[0]

	// Backplates
	if scenario != nil && len(scenario.AvailableBackplates) > 0 {
		m.availableBackplates = scenario.AvailableBackplates
	}
	if len(m.availableBackplates) == 0 {
		m.availableBackplates = protocol.BackplatePresets
	}
	m.backplateCursor = 0
	if m.Plan.Wing.BPW {
		m.Plan.Backplate = m.availableBackplates[0]
	}

	// Fins
	if scenario != nil && len(scenario.AvailableFins) > 0 {
		m.availableFins = scenario.AvailableFins
	}
	if len(m.availableFins) == 0 {
		m.availableFins = protocol.FinPresets
	}
	m.finCursor = 0
	m.Plan.Fins = m.availableFins[0]

	// Ensure at least one default cylinder
	if len(m.Plan.Cylinders) == 0 {
		m.Plan.Cylinders = []protocol.CylinderState{{
			GasMix:        protocol.GasMix{Label: "Air", FO2: 0.21, FN2: 0.79, MOD: 56.7},
			VolumeLiters:  11.1,
			StartPressure: 207,
			Pressure:      207,
			IsActive:      true,
		}}
	}

	// Seed the dive slate with default segments
	if scenario != nil {
		m.Plan.Segments = m.Plan.DefaultSegments()
	}
}

func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tea.KeyMsg:
		m.err = ""
		return m.handleKey(msg)
	}
	return m, nil
}

func (m Model) handleKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	if m.slateEditing {
		switch msg.String() {
		case "k", "up":
			return m.adjustSlateField(1)
		case "j", "down":
			return m.adjustSlateField(-1)
		case "enter", "esc":
			m.slateEditing = false
			return m, nil
		case "ctrl+c":
			return m, tea.Quit
		}
		return m, nil
	}

	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit

	case "tab":
		m.focus = (m.focus + 1) % focusCount
		return m, nil

	case "shift+tab":
		m.focus = (m.focus + focusCount - 1) % focusCount
		return m, nil

	case "up", "k":
		switch m.focus {
		case FocusPlan:
			if m.field > 0 {
				m.field--
			}
		case FocusGear:
			m.gearField = m.prevGearField()
		case FocusSlate:
			if m.slateCursor > 0 {
				m.slateCursor--
			}
		case FocusGas:
			if m.gasCursor > 0 {
				m.gasCursor--
			}
		}
		return m, nil

	case "down", "j":
		switch m.focus {
		case FocusPlan:
			if m.field < fieldCount-1 {
				m.field++
			}
		case FocusGear:
			m.gearField = m.nextGearField()
		case FocusSlate:
			if m.slateCursor < len(m.Plan.Segments)-1 {
				m.slateCursor++
			}
		case FocusGas:
			if m.gasCursor < len(m.Plan.Cylinders)-1 {
				m.gasCursor++
			}
		}
		return m, nil

	case "right", "l":
		switch m.focus {
		case FocusPlan:
			return m.adjustField(1)
		case FocusGear:
			return m.cycleGearField(1)
		case FocusSlate:
			if m.slateCol < 3 {
				m.slateCol++
			}
			return m, nil
		case FocusGas:
			return m.cycleGas(1)
		}
		return m, nil

	case "left", "h":
		switch m.focus {
		case FocusPlan:
			return m.adjustField(-1)
		case FocusGear:
			return m.cycleGearField(-1)
		case FocusSlate:
			if m.slateCol > 0 {
				m.slateCol--
			}
			return m, nil
		case FocusGas:
			return m.cycleGas(-1)
		}
		return m, nil

	case "+", "=":
		switch m.focus {
		case FocusPlan:
			return m.adjustField(1)
		case FocusGear:
			return m.cycleGearField(1)
		case FocusSlate:
			return m.adjustSlateField(1)
		case FocusGas:
			return m.cycleGas(1)
		}
		return m, nil

	case "-":
		switch m.focus {
		case FocusPlan:
			return m.adjustField(-1)
		case FocusGear:
			return m.cycleGearField(-1)
		case FocusSlate:
			return m.adjustSlateField(-1)
		case FocusGas:
			return m.cycleGas(-1)
		}
		return m, nil

	case "a":
		switch m.focus {
		case FocusSlate:
			return m.addSlateSegment()
		case FocusGas:
			return m.addCylinder()
		}
		return m, nil

	case "x", "delete", "backspace":
		switch m.focus {
		case FocusSlate:
			return m.removeSlateSegment()
		case FocusGas:
			return m.removeCylinder()
		}
		return m, nil

	case "enter":
		if m.focus == FocusSlate && len(m.Plan.Segments) > 0 {
			m.slateEditing = true
			return m, nil
		}
		return m, nil

	case "K":
		if m.focus == FocusSlate && m.slateCursor > 0 && len(m.Plan.Segments) > 1 {
			i := m.slateCursor
			m.Plan.Segments[i], m.Plan.Segments[i-1] = m.Plan.Segments[i-1], m.Plan.Segments[i]
			m.slateCursor--
			m = m.propagateGas()
			plan := m.Plan
			return m, func() tea.Msg { return SendPlanMsg{Plan: plan} }
		}
		return m, nil

	case "J":
		if m.focus == FocusSlate && m.slateCursor < len(m.Plan.Segments)-1 && len(m.Plan.Segments) > 1 {
			i := m.slateCursor
			m.Plan.Segments[i], m.Plan.Segments[i+1] = m.Plan.Segments[i+1], m.Plan.Segments[i]
			m.slateCursor++
			m = m.propagateGas()
			plan := m.Plan
			return m, func() tea.Msg { return SendPlanMsg{Plan: plan} }
		}
		return m, nil

	case "D":
		if err := m.validatePlan(); err != "" {
			m.err = err
			return m, nil
		}
		return m, func() tea.Msg { return StartDiveMsg{} }
	}

	return m, nil
}

func (m Model) adjustField(dir int) (Model, tea.Cmd) {
	if m.focus != FocusPlan {
		return m, nil
	}

	switch m.field {
	case FieldMaxDepth:
		m.Plan.MaxDepthM += float64(dir)
		if m.Plan.MaxDepthM < 1 {
			m.Plan.MaxDepthM = 1
		}
		if m.Scenario != nil && m.Plan.MaxDepthM > m.Scenario.MaxDepthM {
			m.Plan.MaxDepthM = m.Scenario.MaxDepthM
		}
	case FieldBottomTime:
		m.Plan.BottomTimeM += float64(dir) * 5
		if m.Plan.BottomTimeM < 5 {
			m.Plan.BottomTimeM = 5
		}
		if m.Plan.BottomTimeM > 120 {
			m.Plan.BottomTimeM = 120
		}
	case FieldGFLow:
		m.Plan.GFLow += dir * 5
		if m.Plan.GFLow < 10 {
			m.Plan.GFLow = 10
		}
		if m.Plan.GFLow > 100 {
			m.Plan.GFLow = 100
		}
	case FieldGFHigh:
		m.Plan.GFHigh += dir * 5
		if m.Plan.GFHigh < m.Plan.GFLow {
			m.Plan.GFHigh = m.Plan.GFLow
		}
		if m.Plan.GFHigh > 100 {
			m.Plan.GFHigh = 100
		}
	}

	plan := m.Plan
	return m, func() tea.Msg {
		return SendPlanMsg{Plan: plan}
	}
}

func (m Model) cycleSuit(dir int) (Model, tea.Cmd) {
	n := len(m.availableGear)
	if n <= 1 {
		return m, nil
	}
	m.gearCursor = (m.gearCursor + dir + n) % n
	m.Plan.Gear = m.availableGear[m.gearCursor]
	plan := m.Plan
	return m, func() tea.Msg { return SendPlanMsg{Plan: plan} }
}

func (m Model) cycleWing(dir int) (Model, tea.Cmd) {
	n := len(m.availableWings)
	if n <= 1 {
		return m, nil
	}
	m.wingCursor = (m.wingCursor + dir + n) % n
	m.Plan.Wing = m.availableWings[m.wingCursor]
	if m.Plan.Wing.BPW {
		// Restore backplate if switching to a BPW wing
		if m.Plan.Backplate.ID == "" && len(m.availableBackplates) > 0 {
			m.Plan.Backplate = m.availableBackplates[m.backplateCursor]
		}
	} else {
		// Clear backplate for non-BPW wings (wing-vests)
		m.Plan.Backplate = protocol.Backplate{}
	}
	plan := m.Plan
	return m, func() tea.Msg { return SendPlanMsg{Plan: plan} }
}

func (m Model) cycleBackplate(dir int) (Model, tea.Cmd) {
	if !m.Plan.Wing.BPW {
		return m, nil
	}
	n := len(m.availableBackplates)
	if n <= 1 {
		return m, nil
	}
	m.backplateCursor = (m.backplateCursor + dir + n) % n
	m.Plan.Backplate = m.availableBackplates[m.backplateCursor]
	plan := m.Plan
	return m, func() tea.Msg { return SendPlanMsg{Plan: plan} }
}

func (m Model) cycleFins(dir int) (Model, tea.Cmd) {
	n := len(m.availableFins)
	if n <= 1 {
		return m, nil
	}
	m.finCursor = (m.finCursor + dir + n) % n
	m.Plan.Fins = m.availableFins[m.finCursor]
	plan := m.Plan
	return m, func() tea.Msg { return SendPlanMsg{Plan: plan} }
}

func (m Model) adjustLead(dir int) (Model, tea.Cmd) {
	m.Plan.WeightbeltKg += float64(dir)
	if m.Plan.WeightbeltKg < 0 {
		m.Plan.WeightbeltKg = 0
	}
	if m.Plan.WeightbeltKg > 30 {
		m.Plan.WeightbeltKg = 30
	}
	plan := m.Plan
	return m, func() tea.Msg { return SendPlanMsg{Plan: plan} }
}

// nextGearField returns the next navigable gear field, skipping backplate
// when the current wing is not a BPW system.
func (m Model) nextGearField() GearField {
	next := m.gearField + 1
	// Skip backplate if wing doesn't use a backplate
	if next == GearFieldBackplate && !m.Plan.Wing.BPW {
		next++
	}
	if next >= gearFieldCount {
		return m.gearField
	}
	return next
}

// prevGearField returns the previous navigable gear field, skipping backplate
// when the current wing is not a BPW system.
func (m Model) prevGearField() GearField {
	prev := m.gearField - 1
	// Skip backplate if wing doesn't use a backplate
	if prev == GearFieldBackplate && !m.Plan.Wing.BPW {
		prev--
	}
	if prev < GearFieldSuit {
		return m.gearField
	}
	return prev
}

func (m Model) cycleGearField(dir int) (Model, tea.Cmd) {
	switch m.gearField {
	case GearFieldSuit:
		return m.cycleSuit(dir)
	case GearFieldWing:
		return m.cycleWing(dir)
	case GearFieldBackplate:
		return m.cycleBackplate(dir)
	case GearFieldFins:
		return m.cycleFins(dir)
	case GearFieldLead:
		return m.adjustLead(dir)
	}
	return m, nil
}

// findGasIndex returns the index of a gas label in the available gas list, or -1.
func findGasIndex(gas []protocol.GasPreset, label string) int {
	for i, p := range gas {
		if p.Label == label {
			return i
		}
	}
	return -1
}

func (m Model) addCylinder() (Model, tea.Cmd) {
	// Find the first available gas not already in the plan
	used := make(map[string]bool)
	for _, c := range m.Plan.Cylinders {
		used[c.GasMix.Label] = true
	}
	found := false
	for _, p := range m.availableGas {
		if !used[p.Label] {
			m.Plan.Cylinders = append(m.Plan.Cylinders, protocol.MakeCylinder(p))
			found = true
			break
		}
	}
	if !found {
		return m, nil
	}
	m.gasCursor = len(m.Plan.Cylinders) - 1
	plan := m.Plan
	return m, func() tea.Msg { return SendPlanMsg{Plan: plan} }
}

func (m Model) removeCylinder() (Model, tea.Cmd) {
	if len(m.Plan.Cylinders) <= 1 {
		return m, nil
	}
	if m.gasCursor >= len(m.Plan.Cylinders) {
		m.gasCursor = len(m.Plan.Cylinders) - 1
	}
	i := m.gasCursor
	m.Plan.Cylinders = append(m.Plan.Cylinders[:i], m.Plan.Cylinders[i+1:]...)
	if m.gasCursor >= len(m.Plan.Cylinders) {
		m.gasCursor = len(m.Plan.Cylinders) - 1
	}
	plan := m.Plan
	return m, func() tea.Msg { return SendPlanMsg{Plan: plan} }
}

func (m Model) cycleGas(dir int) (Model, tea.Cmd) {
	if len(m.Plan.Cylinders) == 0 {
		return m, nil
	}
	if m.gasCursor >= len(m.Plan.Cylinders) {
		m.gasCursor = len(m.Plan.Cylinders) - 1
	}
	cyl := &m.Plan.Cylinders[m.gasCursor]
	idx := findGasIndex(m.availableGas, cyl.GasMix.Label)
	n := len(m.availableGas)
	if n == 0 {
		return m, nil
	}
	if idx < 0 {
		idx = 0
	}
	idx = (idx + dir + n) % n
	newCyl := protocol.MakeCylinder(m.availableGas[idx])
	// Preserve cylinder volume/pressure if user customized them
	newCyl.VolumeLiters = cyl.VolumeLiters
	newCyl.StartPressure = cyl.StartPressure
	newCyl.Pressure = cyl.StartPressure
	m.Plan.Cylinders[m.gasCursor] = newCyl
	plan := m.Plan
	return m, func() tea.Msg { return SendPlanMsg{Plan: plan} }
}

func (m Model) addSlateSegment() (Model, tea.Cmd) {
	gas := 0
	depth := 0.0
	if m.slateCursor >= len(m.Plan.Segments) {
		m.slateCursor = max(0, len(m.Plan.Segments)-1)
	}
	if m.slateCursor < len(m.Plan.Segments) {
		depth = m.Plan.Segments[m.slateCursor].DepthM
		gas = m.Plan.Segments[m.slateCursor].Gas
	}
	seg := protocol.PlanSegment{
		Type:   protocol.SegStop,
		DepthM: depth,
		DurMin: 1,
		Gas:    gas,
	}
	if len(m.Plan.Segments) == 0 {
		m.Plan.Segments = []protocol.PlanSegment{seg}
		m.slateCursor = 0
	} else {
		idx := m.slateCursor + 1
		m.Plan.Segments = append(m.Plan.Segments[:idx], append([]protocol.PlanSegment{seg}, m.Plan.Segments[idx:]...)...)
		m.slateCursor = idx
	}
	m = m.propagateGas()
	plan := m.Plan
	return m, func() tea.Msg { return SendPlanMsg{Plan: plan} }
}

func (m Model) removeSlateSegment() (Model, tea.Cmd) {
	if len(m.Plan.Segments) <= 1 {
		return m, nil
	}
	if m.slateCursor >= len(m.Plan.Segments) {
		m.slateCursor = len(m.Plan.Segments) - 1
	}
	i := m.slateCursor
	m.Plan.Segments = append(m.Plan.Segments[:i], m.Plan.Segments[i+1:]...)
	if m.slateCursor >= len(m.Plan.Segments) {
		m.slateCursor = len(m.Plan.Segments) - 1
	}
	m = m.propagateGas()
	plan := m.Plan
	return m, func() tea.Msg { return SendPlanMsg{Plan: plan} }
}

// propagateGas ensures non-SWITCH segments inherit gas from the preceding
// SWITCH (or from the first segment if no SWITCH precedes them).
func (m Model) propagateGas() Model {
	if len(m.Plan.Segments) == 0 {
		return m
	}
	gas := m.Plan.Segments[0].Gas
	for i := range m.Plan.Segments {
		if m.Plan.Segments[i].Type == protocol.SegSwitch {
			gas = m.Plan.Segments[i].Gas
		} else {
			m.Plan.Segments[i].Gas = gas
		}
	}
	return m
}

func (m Model) adjustSlateField(dir int) (Model, tea.Cmd) {
	if len(m.Plan.Segments) == 0 {
		return m, nil
	}
	if m.slateCursor >= len(m.Plan.Segments) {
		m.slateCursor = len(m.Plan.Segments) - 1
	}
	seg := &m.Plan.Segments[m.slateCursor]
	switch m.slateCol {
	case 0: // type cycles through SegmentTypes
		types := protocol.SegmentTypes
		cur := 0
		for i, t := range types {
			if t == seg.Type {
				cur = i
				break
			}
		}
		cur = (cur + dir + len(types)) % len(types)
		seg.Type = types[cur]
	case 1: // depth ±1m
		seg.DepthM += float64(dir)
		if seg.DepthM < 0 {
			seg.DepthM = 0
		}
		if m.Scenario != nil && seg.DepthM > m.Scenario.MaxDepthM {
			seg.DepthM = m.Scenario.MaxDepthM
		}
	case 2: // time ±1min
		seg.DurMin += float64(dir)
		if seg.DurMin < 0 {
			seg.DurMin = 0
		}
	case 3: // gas — only adjustable on first segment or SWITCH
		if m.slateCursor != 0 && seg.Type != protocol.SegSwitch {
			return m, nil
		}
		n := len(m.Plan.Cylinders)
		if n > 0 {
			seg.Gas = (seg.Gas + dir + n) % n
		}
	}
	m = m.propagateGas()
	plan := m.Plan
	return m, func() tea.Msg { return SendPlanMsg{Plan: plan} }
}

// SetPlan updates the displayed plan, clamping cursors to valid ranges.
func (m *Model) SetPlan(plan protocol.DivePlan) {
	m.Plan = plan
	if m.slateCursor >= len(m.Plan.Segments) {
		m.slateCursor = max(0, len(m.Plan.Segments)-1)
	}
	if m.gasCursor >= len(m.Plan.Cylinders) {
		m.gasCursor = max(0, len(m.Plan.Cylinders)-1)
	}
	// Sync wing cursor to match plan's Wing
	if m.Plan.Wing.ID != "" {
		for i, w := range m.availableWings {
			if w.ID == m.Plan.Wing.ID {
				m.wingCursor = i
				break
			}
		}
	}
	// Sync backplate cursor to match plan's Backplate
	if m.Plan.Backplate.ID != "" {
		for i, b := range m.availableBackplates {
			if b.ID == m.Plan.Backplate.ID {
				m.backplateCursor = i
				break
			}
		}
	}
	// Sync fin cursor to match plan's Fins
	if m.Plan.Fins.ID != "" {
		for i, f := range m.availableFins {
			if f.ID == m.Plan.Fins.ID {
				m.finCursor = i
				break
			}
		}
	}
}

// SetError sets an error to display.
func (m *Model) SetError(err string) {
	m.err = err
}

// SetSize updates terminal dimensions.
func (m *Model) SetSize(w, h int) {
	m.width = w
	m.height = h
}

// validatePlan checks the plan is ready to dive.
func (m Model) validatePlan() string {
	if len(m.Plan.Segments) == 0 {
		return "Add at least one segment to the dive slate"
	}
	if len(m.Plan.Cylinders) == 0 {
		return "Add at least one gas cylinder"
	}
	return ""
}

func (m Model) View() string {
	if m.width < 40 {
		return "Terminal too narrow"
	}

	leftWidth := m.width/2 - 1
	rightWidth := m.width - leftWidth - 1

	left := m.viewPlan(leftWidth)
	right := m.viewSidebar(rightWidth)

	content := lipgloss.JoinHorizontal(lipgloss.Top, left, " ", right)

	// Controls at the bottom
	controls := m.viewControls()

	return content + "\n" + controls
}

func (m Model) viewPlan(width int) string {
	var sb strings.Builder

	// Scenario header
	if m.Scenario != nil {
		sb.WriteString(components.TitleStyle.Render("Scenario: "+m.Scenario.Name) + "\n")
		sb.WriteString(components.SubtleStyle.Render(fmt.Sprintf(
			"  Max: %.0fm  Vis: %.0fm  Current: %.1f kn",
			m.Scenario.MaxDepthM, m.Scenario.VisibilityM, m.Scenario.CurrentKnots,
		)) + "\n")
		if len(m.Scenario.TempProfile) > 0 {
			sb.WriteString(components.SubtleStyle.Render(fmt.Sprintf(
				"  Temp: %.0f°C", m.Scenario.TempProfile[0].TemperatureC,
			)) + "\n")
		}
		if m.Scenario.Description != "" {
			sb.WriteString(components.SubtleStyle.Render("  "+m.Scenario.Description) + "\n")
		}
		if m.Scenario.TargetDepthM > 0 {
			sb.WriteString(components.SubtleStyle.Render(fmt.Sprintf(
				"  Target: %.0fm", m.Scenario.TargetDepthM,
			)) + "\n")
		}
		sb.WriteString("\n")
	}

	// Dive plan fields
	sb.WriteString(components.TitleStyle.Render("Dive Plan") + "\n\n")

	fields := []struct {
		label string
		value string
		field Field
	}{
		{"Max Depth", fmt.Sprintf("%.0f m", m.Plan.MaxDepthM), FieldMaxDepth},
		{"Bottom Time", fmt.Sprintf("%.0f min", m.Plan.BottomTimeM), FieldBottomTime},
		{"GF Low", fmt.Sprintf("%d", m.Plan.GFLow), FieldGFLow},
		{"GF High", fmt.Sprintf("%d", m.Plan.GFHigh), FieldGFHigh},
	}

	for _, f := range fields {
		cursor := "  "
		style := lipgloss.NewStyle()
		if m.focus == FocusPlan && m.field == f.field {
			cursor = components.ActiveStyle.Render("> ")
			style = components.ActiveStyle
		}

		label := fmt.Sprintf("%-14s", f.label)
		sb.WriteString(fmt.Sprintf("  %s%s %s\n", cursor, label, style.Render(f.value)))
	}

	// Gear selection (suit + wing)
	sb.WriteString("\n")
	gearTitle := "Gear"
	if m.focus == FocusGear {
		gearTitle = components.ActiveStyle.Render(gearTitle)
	} else {
		gearTitle = components.TitleStyle.Render(gearTitle)
	}
	sb.WriteString(gearTitle + "\n")

	focusGear := m.focus == FocusGear

	// Suit row
	suitCursor := "    "
	suitStyle := lipgloss.NewStyle()
	if focusGear && m.gearField == GearFieldSuit {
		suitCursor = "  " + components.ActiveStyle.Render("> ")
		suitStyle = components.ActiveStyle
	}
	sb.WriteString(fmt.Sprintf("%s%-6s %s\n",
		suitCursor, "Suit:", suitStyle.Render(fmt.Sprintf("%s (%s)", m.Plan.Gear.Label, m.Plan.Gear.SuitType))))

	// Wing row
	wingCursor := "    "
	wingStyle := lipgloss.NewStyle()
	if focusGear && m.gearField == GearFieldWing {
		wingCursor = "  " + components.ActiveStyle.Render("> ")
		wingStyle = components.ActiveStyle
	}
	wingLabel := "none"
	if m.Plan.Wing.ID != "" {
		wingLabel = fmt.Sprintf("%s (%dL, %.1fkg)", m.Plan.Wing.Label, int(m.Plan.Wing.CapacityL), m.Plan.Wing.WeightKg)
	}
	sb.WriteString(fmt.Sprintf("%s%-6s %s\n",
		wingCursor, "Wing:", wingStyle.Render(wingLabel)))

	// Backplate row
	plateCursor := "    "
	plateStyle := lipgloss.NewStyle()
	if focusGear && m.gearField == GearFieldBackplate {
		plateCursor = "  " + components.ActiveStyle.Render("> ")
		plateStyle = components.ActiveStyle
	}
	var plateLabel string
	if !m.Plan.Wing.BPW {
		plateLabel = components.SubtleStyle.Render("—")
	} else if m.Plan.Backplate.ID != "" {
		plateLabel = plateStyle.Render(fmt.Sprintf("%s (%.1fkg in-water)", m.Plan.Backplate.Label, m.Plan.Backplate.InWaterKg))
	} else {
		plateLabel = "none"
	}
	sb.WriteString(fmt.Sprintf("%s%-6s %s\n",
		plateCursor, "Plate:", plateLabel))

	// Fins row
	finsCursor := "    "
	finsStyle := lipgloss.NewStyle()
	if focusGear && m.gearField == GearFieldFins {
		finsCursor = "  " + components.ActiveStyle.Render("> ")
		finsStyle = components.ActiveStyle
	}
	finsLabel := "none"
	if m.Plan.Fins.ID != "" {
		finsLabel = fmt.Sprintf("%s (%.1fkg)", m.Plan.Fins.Label, m.Plan.Fins.WeightKg)
	}
	sb.WriteString(fmt.Sprintf("%s%-6s %s\n",
		finsCursor, "Fins:", finsStyle.Render(finsLabel)))

	// Lead row
	leadCursor := "    "
	leadStyle := lipgloss.NewStyle()
	if focusGear && m.gearField == GearFieldLead {
		leadCursor = "  " + components.ActiveStyle.Render("> ")
		leadStyle = components.ActiveStyle
	}
	sb.WriteString(fmt.Sprintf("%s%-6s %s\n",
		leadCursor, "Lead:", leadStyle.Render(fmt.Sprintf("%.0f kg", m.Plan.WeightbeltKg))))

	// Buoyancy summary
	sinkKg := m.Plan.WeightbeltKg + m.Plan.ResolveBackplateInWaterKg()
	surfBuoy := m.Plan.Gear.SuitBuoyKg
	netKg := sinkKg - surfBuoy
	wingL := m.Plan.ResolveWingCapacityL()
	sb.WriteString(components.SubtleStyle.Render(
		fmt.Sprintf("    ↓ %.1f kg  ↑ suit %.1f kg  net %.1f kg / %dL wing", sinkKg, surfBuoy, netKg, int(wingL))) + "\n")

	if focusGear {
		sb.WriteString(components.SubtleStyle.Render("  ↑↓: row  ←→: cycle/adjust") + "\n")
	}

	// Segment table (editable dive slate)
	sb.WriteString("\n")
	slateTitle := "Dive Slate"
	if m.focus == FocusSlate {
		slateTitle = components.ActiveStyle.Render(slateTitle)
	} else {
		slateTitle = components.TitleStyle.Render(slateTitle)
	}
	sb.WriteString(slateTitle + "\n")

	if len(m.Plan.Segments) == 0 {
		sb.WriteString(components.SubtleStyle.Render("  (empty slate — press 'a' to add a segment)") + "\n")
	} else {
		sb.WriteString(components.SubtleStyle.Render("  Type     Depth  Time   Run   Gas") + "\n")
		sb.WriteString(components.SubtleStyle.Render("  " + strings.Repeat("─", width-4)) + "\n")

		var runMin float64
		for i, seg := range m.Plan.Segments {
			runMin += seg.DurMin
			typeStr := components.SegTypeLabel(seg.Type)
			depthStr := components.SegDepthStr(seg)
			durStr := components.SegDurStr(seg)
			runStr := components.FmtMMSS(runMin)
			gasStr := "?"
			if seg.Gas < len(m.Plan.Cylinders) {
				gasStr = m.Plan.Cylinders[seg.Gas].GasMix.Label
			}

			isActive := m.focus == FocusSlate && i == m.slateCursor
			cursor := "  "
			if isActive {
				cursor = components.ActiveStyle.Render("> ")
			}

			if isActive {
				cols := [4]string{typeStr, depthStr, durStr, gasStr}
				for c := 0; c < 4; c++ {
					if c == m.slateCol {
						if m.slateEditing {
							cols[c] = components.ActiveStyle.Reverse(true).Render(cols[c])
						} else {
							cols[c] = components.ActiveStyle.Render(cols[c])
						}
					}
				}
				sb.WriteString(fmt.Sprintf("  %s%-7s  %5s  %5s %5s  %-7s\n", cursor, cols[0], cols[1], cols[2], runStr, cols[3]))
			} else {
				sb.WriteString(fmt.Sprintf("  %s%-7s  %5s  %5s %5s  %-7s\n", cursor, typeStr, depthStr, durStr, runStr, gasStr))
			}
		}
	}

	return lipgloss.NewStyle().Width(width).Render(sb.String())
}


func (m Model) viewSidebar(width int) string {
	var sb strings.Builder

	// Gas plan
	focusGas := m.focus == FocusGas
	gasTitle := "Gas Plan"
	if focusGas {
		gasTitle = components.ActiveStyle.Render(gasTitle)
	} else {
		gasTitle = components.TitleStyle.Render(gasTitle)
	}
	sb.WriteString(gasTitle + "\n\n")

	for i, cyl := range m.Plan.Cylinders {
		cursor := "  "
		if focusGas && i == m.gasCursor {
			cursor = components.ActiveStyle.Render("> ")
		}

		active := " "
		if cyl.IsActive {
			active = lipgloss.NewStyle().Foreground(lipgloss.Color("82")).Render("*")
		}

		pct := 0.0
		if cyl.StartPressure > 0 {
			pct = cyl.Pressure / cyl.StartPressure * 100
		}
		sb.WriteString(fmt.Sprintf("  %s%s %s (%.1fL, %.0f bar, %.0f%%)\n",
			cursor, active, cyl.GasMix.Label, cyl.VolumeLiters, cyl.Pressure, pct))
		sb.WriteString(fmt.Sprintf("       O2:%.0f%% He:%.0f%% MOD:%.0fm\n",
			cyl.GasMix.FO2*100, cyl.GasMix.FHe*100, cyl.GasMix.MOD))
	}

	if focusGas {
		sb.WriteString(components.SubtleStyle.Render("  a:add  x:remove  ←→:cycle mix") + "\n")
	}
	sb.WriteString("\n")

	if m.err != "" {
		sb.WriteString("\n  " + components.ErrorStyle.Render(m.err))
	}

	return lipgloss.NewStyle().Width(width).Render(sb.String())
}

func (m Model) viewControls() string {
	var parts []string
	parts = append(parts, "tab: section")
	switch m.focus {
	case FocusPlan:
		parts = append(parts, "↑↓: field  ←→: adjust")
	case FocusGear:
		parts = append(parts, "↑↓: row  ←→: cycle")
	case FocusSlate:
		if m.slateEditing {
			parts = append(parts, "↑↓: adjust  enter/esc: done")
		} else {
			parts = append(parts, "↑↓: row  ←→: col  enter: edit  +/-: adjust  a: add  x: del  J/K: move")
		}
	case FocusGas:
		parts = append(parts, "↑↓: select  ←→: cycle  a: add  x: remove")
	}
	parts = append(parts, components.ActiveStyle.Render("D: dive"))

	return "  " + strings.Join(parts, "  ")
}
