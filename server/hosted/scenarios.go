package hosted

import "git.sr.ht/~klahr/doing-it-right/protocol"

// Scenarios returns all available mission scenarios keyed by ID.
func Scenarios() map[string]*protocol.Scenario {
	m := make(map[string]*protocol.Scenario)
	for _, s := range MissionList() {
		m[s.ID] = s
	}
	return m
}

// MissionList returns missions in progression order.
func MissionList() []*protocol.Scenario {
	return []*protocol.Scenario{
		mission1(),
		mission2(),
		mission3(),
		mission4(),
		mission5(),
		mission6(),
		mission7(),
		mission8(),
		mission9(),
		mission10(),
		mission11(),
		mission12(),
	}
}

// All gear available in every mission
var (
	allGear       = protocol.GearPresets
	allWings      = protocol.WingPresets
	allBackplates = protocol.BackplatePresets
	allFins       = protocol.FinPresets
)

// Gas cylinder helpers
func cyl(label string) protocol.CylinderState {
	for _, p := range protocol.GasPresets {
		if p.Label == label {
			return protocol.MakeCylinder(p)
		}
	}
	return protocol.MakeCylinder(protocol.GasPresets[0])
}

func cylActive(label string) protocol.CylinderState {
	c := cyl(label)
	c.IsActive = true
	return c
}

// Missions

func mission1() *protocol.Scenario {
	return &protocol.Scenario{
		ID: "dive_6m", Name: "First Breath", Order: 1,
		Description:  "Your first dive. Descend to 6m and come back up.",
		Briefing:     "Learn to inflate and deflate your wing to control buoyancy.",
		TargetDepthM: 6, MaxDepthM: 10,
		BottomType: "reef", VisibilityM: 20, CurrentKnots: 0,
		TempProfile: []protocol.TemperatureProfile{
			{DepthM: 0, TemperatureC: 26}, {DepthM: 10, TemperatureC: 25},
		},
		AvailableCylinders: []protocol.CylinderState{cylActive("Air")},
		AvailableGear:      allGear,
		AvailableWings:     allWings,
		AvailableBackplates: allBackplates,
		AvailableFins:       allFins,
		DefaultPlan:        protocol.DivePlan{},
	}
}

func mission2() *protocol.Scenario {
	return &protocol.Scenario{
		ID: "dive_12m", Name: "The Shallows", Order: 2,
		Description:  "Explore 12m depth. Feel the pressure squeezing your suit.",
		Briefing:     "Depth compresses your suit, making you less buoyant. Adjust your wing.",
		TargetDepthM: 12, MaxDepthM: 15,
		BottomType: "reef", VisibilityM: 18, CurrentKnots: 0,
		TempProfile: []protocol.TemperatureProfile{
			{DepthM: 0, TemperatureC: 26}, {DepthM: 15, TemperatureC: 24},
		},
		AvailableCylinders: []protocol.CylinderState{cylActive("Air")},
		AvailableGear:      allGear,
		AvailableWings:     allWings,
		AvailableBackplates: allBackplates,
		AvailableFins:       allFins,
		DefaultPlan:        protocol.DivePlan{},
	}
}

func mission3() *protocol.Scenario {
	return &protocol.Scenario{
		ID: "dive_18m", Name: "Reef Cruise", Order: 3,
		Description:  "Cruise the reef at 18m. Watch your no-deco limit.",
		Briefing:     "Your NDL counts down at depth. Surface before it reaches zero.",
		TargetDepthM: 18, MaxDepthM: 22,
		BottomType: "reef", VisibilityM: 15, CurrentKnots: 0.3,
		TempProfile: []protocol.TemperatureProfile{
			{DepthM: 0, TemperatureC: 25}, {DepthM: 22, TemperatureC: 22},
		},
		AvailableCylinders: []protocol.CylinderState{cylActive("Air")},
		AvailableGear:      allGear,
		AvailableWings:     allWings,
		AvailableBackplates: allBackplates,
		AvailableFins:       allFins,
		DefaultPlan:        protocol.DivePlan{},
	}
}

func mission4() *protocol.Scenario {
	return &protocol.Scenario{
		ID: "dive_24m", Name: "The Wall", Order: 4,
		Description:  "Descend the wall to 24m. Manage your NDL carefully.",
		Briefing:     "NDL gets much shorter at depth. Plan your bottom time.",
		TargetDepthM: 24, MaxDepthM: 28,
		BottomType: "wall", VisibilityM: 12, CurrentKnots: 0.5,
		TempProfile: []protocol.TemperatureProfile{
			{DepthM: 0, TemperatureC: 25}, {DepthM: 28, TemperatureC: 21},
		},
		AvailableCylinders: []protocol.CylinderState{cylActive("Air")},
		AvailableGear:      allGear,
		AvailableWings:     allWings,
		AvailableBackplates: allBackplates,
		AvailableFins:       allFins,
		DefaultPlan:        protocol.DivePlan{},
	}
}

func mission5() *protocol.Scenario {
	return &protocol.Scenario{
		ID: "dive_30m", Name: "Deep Air", Order: 5,
		Description:  "30m on air. Do a safety stop on the way up.",
		Briefing:     "At 30m you're burning gas fast. Don't skip your safety stop.",
		TargetDepthM: 30, MaxDepthM: 35,
		BottomType: "wall", VisibilityM: 10, CurrentKnots: 0.5,
		TempProfile: []protocol.TemperatureProfile{
			{DepthM: 0, TemperatureC: 24}, {DepthM: 35, TemperatureC: 20},
		},
		AvailableCylinders: []protocol.CylinderState{cylActive("Air")},
		AvailableGear:      allGear,
		AvailableWings:     allWings,
		AvailableBackplates: allBackplates,
		AvailableFins:       allFins,
		DefaultPlan:        protocol.DivePlan{},
	}
}

func mission6() *protocol.Scenario {
	air24 := cylActive("Air")
	air24.VolumeLiters = 24.0
	return &protocol.Scenario{
		ID: "dive_36m", Name: "Narcosis", Order: 6,
		Description:  "36m on air. Narcosis is real. Watch your END.",
		Briefing:     "Nitrogen narcosis impairs judgment at depth. Carry enough gas.",
		TargetDepthM: 36, MaxDepthM: 40,
		BottomType: "wall", VisibilityM: 8, CurrentKnots: 0.5,
		TempProfile: []protocol.TemperatureProfile{
			{DepthM: 0, TemperatureC: 23}, {DepthM: 40, TemperatureC: 18},
		},
		AvailableCylinders: []protocol.CylinderState{air24},
		AvailableGear:      allGear,
		AvailableWings:     allWings,
		AvailableBackplates: allBackplates,
		AvailableFins:       allFins,
		DefaultPlan:        protocol.DivePlan{},
	}
}

func mission7() *protocol.Scenario {
	return &protocol.Scenario{
		ID: "dive_42m", Name: "First Nitrox", Order: 7,
		Description:  "30m on nitrox. Longer NDL and faster off-gassing than air.",
		Briefing:     "EAN32 gives you more bottom time and shorter surface intervals than air at the same depth.",
		TargetDepthM: 30, MaxDepthM: 33,
		BottomType: "wall", VisibilityM: 8, CurrentKnots: 0.3,
		TempProfile: []protocol.TemperatureProfile{
			{DepthM: 0, TemperatureC: 23}, {DepthM: 33, TemperatureC: 18},
		},
		AvailableCylinders: []protocol.CylinderState{cylActive("EAN32")},
		AvailableGear:      allGear,
		AvailableWings:     allWings,
		AvailableBackplates: allBackplates,
		AvailableFins:       allFins,
		DefaultPlan:        protocol.DivePlan{},
	}
}

func mission8() *protocol.Scenario {
	return &protocol.Scenario{
		ID: "dive_50m", Name: "Deco Obligation", Order: 8,
		Description:  "50m. Mandatory deco stops. EAN50 deco gas available.",
		Briefing:     "You will have deco obligation. Do not ascend above your ceiling.",
		TargetDepthM: 50, MaxDepthM: 55,
		BottomType: "wall", VisibilityM: 6, CurrentKnots: 0.3,
		TempProfile: []protocol.TemperatureProfile{
			{DepthM: 0, TemperatureC: 22}, {DepthM: 55, TemperatureC: 16},
		},
		AvailableCylinders: []protocol.CylinderState{cylActive("Air"), cyl("EAN32"), cyl("EAN50")},
		AvailableGear:      allGear,
		AvailableWings:     allWings,
		AvailableBackplates: allBackplates,
		AvailableFins:       allFins,
	}
}

func mission9() *protocol.Scenario {
	return &protocol.Scenario{
		ID: "dive_60m", Name: "Trimix Intro", Order: 9,
		Description:  "60m. Air is too narcotic here. Switch to trimix.",
		Briefing:     "Trimix replaces nitrogen with helium to reduce narcosis at depth.",
		TargetDepthM: 60, MaxDepthM: 65,
		BottomType: "wall", VisibilityM: 5, CurrentKnots: 0.5,
		TempProfile: []protocol.TemperatureProfile{
			{DepthM: 0, TemperatureC: 22}, {DepthM: 65, TemperatureC: 14},
		},
		AvailableCylinders: []protocol.CylinderState{cylActive("Air"), cyl("EAN32"), cyl("EAN50"), cyl("Tx21/35")},
		AvailableGear:      allGear,
		AvailableWings:     allWings,
		AvailableBackplates: allBackplates,
		AvailableFins:       allFins,
	}
}

func mission10() *protocol.Scenario {
	return &protocol.Scenario{
		ID: "dive_72m", Name: "Deep Trimix", Order: 10,
		Description:  "72m. Deeper trimix for the cold, dark depths.",
		Briefing:     "Tx18/45 gives you a clear head at extreme depth.",
		TargetDepthM: 72, MaxDepthM: 78,
		BottomType: "wall", VisibilityM: 4, CurrentKnots: 0.5,
		TempProfile: []protocol.TemperatureProfile{
			{DepthM: 0, TemperatureC: 21}, {DepthM: 78, TemperatureC: 13},
		},
		AvailableCylinders: []protocol.CylinderState{cylActive("Air"), cyl("EAN32"), cyl("EAN50"), cyl("Tx21/35"), cyl("Tx18/45")},
		AvailableGear:      allGear,
		AvailableWings:     allWings,
		AvailableBackplates: allBackplates,
		AvailableFins:       allFins,
	}
}

func mission11() *protocol.Scenario {
	return &protocol.Scenario{
		ID: "dive_85m", Name: "Heavy Deco", Order: 11,
		Description:  "85m. Long deco obligation. Pure O2 at 6m.",
		Briefing:     "O2 deco unlocked. Switch to pure oxygen at 6m for fastest off-gassing.",
		TargetDepthM: 85, MaxDepthM: 90,
		BottomType: "wall", VisibilityM: 3, CurrentKnots: 0.3,
		TempProfile: []protocol.TemperatureProfile{
			{DepthM: 0, TemperatureC: 21}, {DepthM: 90, TemperatureC: 12},
		},
		AvailableCylinders: []protocol.CylinderState{cylActive("Air"), cyl("EAN32"), cyl("EAN50"), cyl("O2"), cyl("Tx21/35"), cyl("Tx18/45")},
		AvailableGear:      allGear,
		AvailableWings:     allWings,
		AvailableBackplates: allBackplates,
		AvailableFins:       allFins,
	}
}

func mission12() *protocol.Scenario {
	return &protocol.Scenario{
		ID: "dive_100m", Name: "The Hundred", Order: 12,
		Description:  "100m. The ultimate depth. Full gas library at your disposal.",
		Briefing:     "You have every gas available. Plan meticulously. Surface alive to win.",
		TargetDepthM: 100, MaxDepthM: 105,
		BottomType: "wall", VisibilityM: 2, CurrentKnots: 0.5,
		TempProfile: []protocol.TemperatureProfile{
			{DepthM: 0, TemperatureC: 21}, {DepthM: 105, TemperatureC: 10},
		},
		AvailableCylinders: []protocol.CylinderState{cylActive("Air"), cyl("EAN32"), cyl("EAN50"), cyl("O2"), cyl("Tx21/35"), cyl("Tx18/45"), cyl("Tx15/55")},
		AvailableGear:      allGear,
		AvailableWings:     allWings,
		AvailableBackplates: allBackplates,
		AvailableFins:       allFins,
	}
}
