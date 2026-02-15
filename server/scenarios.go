package main

import "git.sr.ht/~klahr/doing-it-right/protocol"

// Scenarios returns all available mission scenarios.
func Scenarios() map[string]*protocol.Scenario {
	m := make(map[string]*protocol.Scenario)
	for _, s := range scenarioList() {
		m[s.ID] = s
	}
	return m
}

func scenarioList() []*protocol.Scenario {
	return []*protocol.Scenario{
		scenarioSunkenGallery(),
		scenarioMineshaft(),
		scenarioAbyss(),
		scenarioTwinTunnels(),
		scenarioLabyrinth(),
		scenarioDragonsThroat(),
	}
}

// ── Scenario 1: Sunken Gallery (solo easy) ──

func scenarioSunkenGallery() *protocol.Scenario {
	return &protocol.Scenario{
		ID:           "sunken_gallery",
		Name:         "Sunken Gallery",
		Description:  "A gentle cave with a small shaft. Swim from the boat, collect treasures, and exit.",
		MaxDepthM:    24,
		BottomType:   "cave",
		VisibilityM:  12,
		CurrentKnots: 0,
		TempProfile: []protocol.TemperatureProfile{
			{DepthM: 0, TemperatureC: 24},
			{DepthM: 24, TemperatureC: 21},
		},
		AvailableCylinders: []protocol.CylinderState{
			airCylinder(),
		},
		DefaultPlan: protocol.DivePlan{
			ScenarioID:  "sunken_gallery",
			MaxDepthM:   20,
			BottomTimeM: 30,
			GFLow:       40,
			GFHigh:      85,
			Cylinders:   []protocol.CylinderState{airCylinder()},
		},
		Cave: &protocol.CaveMap{
			Points: []protocol.CavePoint{
				{PosM: 25, CeilingM: 2, FloorM: 8},
				{PosM: 40, CeilingM: 3, FloorM: 10},
				{PosM: 60, CeilingM: 4, FloorM: 14},
				{PosM: 80, CeilingM: 5, FloorM: 16},
				{PosM: 100, CeilingM: 5, FloorM: 16},
				{PosM: 115, CeilingM: 5, FloorM: 16},
				{PosM: 120, CeilingM: 6, FloorM: 22},  // shaft
				{PosM: 130, CeilingM: 8, FloorM: 24},  // shaft bottom
				{PosM: 150, CeilingM: 8, FloorM: 24},  // chamber
				{PosM: 170, CeilingM: 7, FloorM: 20},  // ascending
				{PosM: 190, CeilingM: 5, FloorM: 14},  // back room
				{PosM: 210, CeilingM: 4, FloorM: 12},
			},
		},
		Treasures: []protocol.Treasure{
			{ID: "coin1", Name: "Gold Coin", PosM: 70, DepthM: 12, MassKg: 1, Value: 100},
			{ID: "coin2", Name: "Gold Coin", PosM: 135, DepthM: 22, MassKg: 1, Value: 100},
			{ID: "goblet1", Name: "Silver Goblet", PosM: 200, DepthM: 12, MassKg: 2, Value: 300},
		},
	}
}

// ── Scenario 2: The Mineshaft (solo medium) ──

func scenarioMineshaft() *protocol.Scenario {
	return &protocol.Scenario{
		ID:           "mineshaft",
		Name:         "The Mineshaft",
		Description:  "A deep cave with a 22m vertical shaft and a tight restriction. Manage your deco carefully.",
		MaxDepthM:    38,
		BottomType:   "cave",
		VisibilityM:  6,
		CurrentKnots: 0,
		TempProfile: []protocol.TemperatureProfile{
			{DepthM: 0, TemperatureC: 22},
			{DepthM: 20, TemperatureC: 19},
			{DepthM: 38, TemperatureC: 16},
		},
		AvailableCylinders: []protocol.CylinderState{
			airCylinder(),
			ean50Cylinder(),
		},
		DefaultPlan: protocol.DivePlan{
			ScenarioID:  "mineshaft",
			MaxDepthM:   35,
			BottomTimeM: 15,
			GFLow:       30,
			GFHigh:      70,
			Cylinders:   []protocol.CylinderState{airCylinder(), ean50Cylinder()},
		},
		Cave: &protocol.CaveMap{
			Points: []protocol.CavePoint{
				{PosM: 25, CeilingM: 3, FloorM: 10},
				{PosM: 45, CeilingM: 4, FloorM: 12},
				{PosM: 65, CeilingM: 5, FloorM: 12},
				{PosM: 75, CeilingM: 5, FloorM: 14},   // shaft lip
				{PosM: 80, CeilingM: 6, FloorM: 24},   // shaft starts
				{PosM: 85, CeilingM: 8, FloorM: 32},
				{PosM: 90, CeilingM: 10, FloorM: 36},  // shaft widens
				{PosM: 110, CeilingM: 12, FloorM: 38}, // deep chamber 1
				{PosM: 130, CeilingM: 14, FloorM: 38},
				{PosM: 140, CeilingM: 30, FloorM: 34}, // restriction (4m gap)
				{PosM: 150, CeilingM: 28, FloorM: 36},
				{PosM: 175, CeilingM: 20, FloorM: 37}, // deep chamber 2
				{PosM: 195, CeilingM: 18, FloorM: 35},
				{PosM: 210, CeilingM: 16, FloorM: 28}, // ascending chimney
				{PosM: 225, CeilingM: 12, FloorM: 22},
				{PosM: 245, CeilingM: 10, FloorM: 18},
				{PosM: 260, CeilingM: 8, FloorM: 16},  // dead end
			},
		},
		Treasures: []protocol.Treasure{
			{ID: "statue1", Name: "Bronze Statue", PosM: 105, DepthM: 35, MassKg: 5, Value: 500},
			{ID: "pendant1", Name: "Gold Pendant", PosM: 145, DepthM: 32, MassKg: 1, Value: 400},
			{ID: "urn1", Name: "Clay Urn", PosM: 185, DepthM: 34, MassKg: 4, Value: 350},
			{ID: "coin1", Name: "Silver Coin", PosM: 250, DepthM: 16, MassKg: 0.5, Value: 100},
		},
	}
}

// ── Scenario 3: The Abyss (solo hard) ──

func scenarioAbyss() *protocol.Scenario {
	return &protocol.Scenario{
		ID:           "abyss",
		Name:         "The Abyss",
		Description:  "A terrifying 33m drop into darkness. Trimix required. Only the brave return.",
		MaxDepthM:    52,
		BottomType:   "cave",
		VisibilityM:  4,
		CurrentKnots: 0,
		TempProfile: []protocol.TemperatureProfile{
			{DepthM: 0, TemperatureC: 21},
			{DepthM: 20, TemperatureC: 18},
			{DepthM: 52, TemperatureC: 14},
		},
		AvailableCylinders: []protocol.CylinderState{
			trimixCylinder(),
			ean50Cylinder(),
		},
		DefaultPlan: protocol.DivePlan{
			ScenarioID:  "abyss",
			MaxDepthM:   48,
			BottomTimeM: 10,
			GFLow:       25,
			GFHigh:      65,
			Cylinders:   []protocol.CylinderState{trimixCylinder(), ean50Cylinder()},
		},
		Cave: &protocol.CaveMap{
			Points: []protocol.CavePoint{
				{PosM: 25, CeilingM: 3, FloorM: 10},
				{PosM: 50, CeilingM: 5, FloorM: 14},
				{PosM: 70, CeilingM: 6, FloorM: 15},
				{PosM: 80, CeilingM: 6, FloorM: 16},   // shelf before abyss
				{PosM: 85, CeilingM: 7, FloorM: 28},   // abyss lip
				{PosM: 90, CeilingM: 8, FloorM: 38},
				{PosM: 95, CeilingM: 10, FloorM: 45},
				{PosM: 105, CeilingM: 12, FloorM: 48},  // abyss floor
				{PosM: 130, CeilingM: 14, FloorM: 48},  // deep chamber
				{PosM: 155, CeilingM: 16, FloorM: 48},
				{PosM: 170, CeilingM: 38, FloorM: 44},  // deep restriction (6m gap)
				{PosM: 180, CeilingM: 36, FloorM: 46},
				{PosM: 195, CeilingM: 34, FloorM: 48},
				{PosM: 200, CeilingM: 34, FloorM: 52},  // secondary shaft (deepest)
				{PosM: 210, CeilingM: 36, FloorM: 52},
				{PosM: 230, CeilingM: 32, FloorM: 48},  // ascending
				{PosM: 260, CeilingM: 26, FloorM: 42},
				{PosM: 290, CeilingM: 20, FloorM: 36},
				{PosM: 315, CeilingM: 16, FloorM: 30},
				{PosM: 340, CeilingM: 12, FloorM: 24},
				{PosM: 360, CeilingM: 8, FloorM: 18},  // dead end
			},
		},
		Treasures: []protocol.Treasure{
			{ID: "crown1", Name: "Golden Crown", PosM: 120, DepthM: 46, MassKg: 3, Value: 1000},
			{ID: "scepter1", Name: "Royal Scepter", PosM: 205, DepthM: 50, MassKg: 4, Value: 800},
			{ID: "tablet1", Name: "Stone Tablet", PosM: 300, DepthM: 34, MassKg: 6, Value: 600},
			{ID: "ring1", Name: "Signet Ring", PosM: 175, DepthM: 42, MassKg: 0.5, Value: 500},
		},
	}
}

// ── Scenario 4: Twin Tunnels (multi easy) ──

func scenarioTwinTunnels() *protocol.Scenario {
	return &protocol.Scenario{
		ID:           "twin_tunnels",
		Name:         "Twin Tunnels",
		Description:  "A wide cave with a 12m shaft. The iron chest requires both divers to lift.",
		MaxDepthM:    28,
		BottomType:   "cave",
		VisibilityM:  10,
		CurrentKnots: 0,
		Multiplayer:  true,
		TempProfile: []protocol.TemperatureProfile{
			{DepthM: 0, TemperatureC: 23},
			{DepthM: 28, TemperatureC: 19},
		},
		AvailableCylinders: []protocol.CylinderState{
			airCylinder(),
		},
		DefaultPlan: protocol.DivePlan{
			ScenarioID:  "twin_tunnels",
			MaxDepthM:   25,
			BottomTimeM: 25,
			GFLow:       35,
			GFHigh:      75,
			Cylinders:   []protocol.CylinderState{airCylinder()},
		},
		Cave: &protocol.CaveMap{
			Points: []protocol.CavePoint{
				{PosM: 25, CeilingM: 3, FloorM: 10},
				{PosM: 45, CeilingM: 4, FloorM: 12},
				{PosM: 60, CeilingM: 4, FloorM: 14},
				{PosM: 75, CeilingM: 4, FloorM: 16},   // cavern
				{PosM: 85, CeilingM: 4, FloorM: 16},   // shaft lip
				{PosM: 90, CeilingM: 4, FloorM: 24},   // shaft (12m drop)
				{PosM: 100, CeilingM: 4, FloorM: 28},  // full depth
				{PosM: 120, CeilingM: 5, FloorM: 28},  // twin zone (23m clearance)
				{PosM: 140, CeilingM: 5, FloorM: 26},
				{PosM: 160, CeilingM: 6, FloorM: 22},
				{PosM: 175, CeilingM: 6, FloorM: 18},
				{PosM: 190, CeilingM: 5, FloorM: 14},  // back chamber
				{PosM: 210, CeilingM: 4, FloorM: 12},
			},
		},
		Treasures: []protocol.Treasure{
			{ID: "chest1", Name: "Iron Chest", PosM: 80, DepthM: 14, MassKg: 20, Value: 800, NeedsBuddy: true},
			{ID: "coin1", Name: "Gold Coin", PosM: 110, DepthM: 8, MassKg: 1, Value: 100},
			{ID: "coin2", Name: "Gold Coin", PosM: 130, DepthM: 8, MassKg: 1, Value: 100},
			{ID: "vase1", Name: "Clay Vase", PosM: 115, DepthM: 26, MassKg: 3, Value: 300},
			{ID: "mask1", Name: "Bronze Mask", PosM: 195, DepthM: 12, MassKg: 2, Value: 400},
		},
	}
}

// ── Scenario 5: The Labyrinth (multi medium) ──

func scenarioLabyrinth() *protocol.Scenario {
	return &protocol.Scenario{
		ID:           "labyrinth",
		Name:         "The Labyrinth",
		Description:  "Two shafts, two restrictions, and a heavy anchor. Split up or stick together.",
		MaxDepthM:    40,
		BottomType:   "cave",
		VisibilityM:  6,
		CurrentKnots: 0,
		Multiplayer:  true,
		TempProfile: []protocol.TemperatureProfile{
			{DepthM: 0, TemperatureC: 22},
			{DepthM: 20, TemperatureC: 19},
			{DepthM: 40, TemperatureC: 16},
		},
		AvailableCylinders: []protocol.CylinderState{
			airCylinder(),
			ean50Cylinder(),
		},
		DefaultPlan: protocol.DivePlan{
			ScenarioID:  "labyrinth",
			MaxDepthM:   36,
			BottomTimeM: 15,
			GFLow:       30,
			GFHigh:      70,
			Cylinders:   []protocol.CylinderState{airCylinder(), ean50Cylinder()},
		},
		Cave: &protocol.CaveMap{
			Points: []protocol.CavePoint{
				{PosM: 25, CeilingM: 4, FloorM: 12},
				{PosM: 45, CeilingM: 5, FloorM: 14},
				{PosM: 65, CeilingM: 6, FloorM: 18},   // first chamber entrance
				{PosM: 85, CeilingM: 6, FloorM: 20},   // first chamber
				{PosM: 95, CeilingM: 14, FloorM: 18},   // restriction 1 (4m gap)
				{PosM: 105, CeilingM: 12, FloorM: 20},
				{PosM: 110, CeilingM: 10, FloorM: 22},  // shaft 1 lip
				{PosM: 115, CeilingM: 10, FloorM: 30},  // shaft 1 (8m drop)
				{PosM: 125, CeilingM: 10, FloorM: 32},
				{PosM: 145, CeilingM: 12, FloorM: 34},  // large middle chamber
				{PosM: 165, CeilingM: 12, FloorM: 34},
				{PosM: 180, CeilingM: 10, FloorM: 28},  // ascending
				{PosM: 195, CeilingM: 8, FloorM: 22},   // ridge
				{PosM: 205, CeilingM: 16, FloorM: 20},  // restriction 2 (4m gap)
				{PosM: 215, CeilingM: 14, FloorM: 24},
				{PosM: 225, CeilingM: 14, FloorM: 32},  // shaft 2 lip
				{PosM: 230, CeilingM: 16, FloorM: 40},  // shaft 2 (8m drop, deepest)
				{PosM: 245, CeilingM: 18, FloorM: 40},  // deep chamber
				{PosM: 265, CeilingM: 20, FloorM: 40},
				{PosM: 280, CeilingM: 18, FloorM: 36},  // ascending exit
				{PosM: 300, CeilingM: 14, FloorM: 30},
				{PosM: 315, CeilingM: 10, FloorM: 24},
			},
		},
		Treasures: []protocol.Treasure{
			{ID: "bell1", Name: "Bronze Bell", PosM: 80, DepthM: 18, MassKg: 25, Value: 800, NeedsBuddy: true},
			{ID: "sword1", Name: "Iron Sword", PosM: 140, DepthM: 32, MassKg: 4, Value: 500},
			{ID: "plate1", Name: "Silver Plate", PosM: 190, DepthM: 24, MassKg: 3, Value: 300},
			{ID: "anchor1", Name: "Bronze Anchor", PosM: 255, DepthM: 38, MassKg: 30, Value: 1500, NeedsBuddy: true},
			{ID: "coin1", Name: "Gold Coin", PosM: 120, DepthM: 28, MassKg: 1, Value: 100},
		},
	}
}

// ── Scenario 6: Dragon's Throat (multi hard) ──

func scenarioDragonsThroat() *protocol.Scenario {
	return &protocol.Scenario{
		ID:           "dragons_throat",
		Name:         "Dragon's Throat",
		Description:  "A 36m vertical throat plunges into a cathedral cavern. Trimix mandatory. Don't linger.",
		MaxDepthM:    58,
		BottomType:   "cave",
		VisibilityM:  3,
		CurrentKnots: 0,
		Multiplayer:  true,
		TempProfile: []protocol.TemperatureProfile{
			{DepthM: 0, TemperatureC: 20},
			{DepthM: 30, TemperatureC: 17},
			{DepthM: 58, TemperatureC: 13},
		},
		AvailableCylinders: []protocol.CylinderState{
			deepTrimixCylinder(),
			ean50Cylinder(),
		},
		DefaultPlan: protocol.DivePlan{
			ScenarioID:  "dragons_throat",
			MaxDepthM:   54,
			BottomTimeM: 8,
			GFLow:       25,
			GFHigh:      65,
			Cylinders:   []protocol.CylinderState{deepTrimixCylinder(), ean50Cylinder()},
		},
		Cave: &protocol.CaveMap{
			Points: []protocol.CavePoint{
				{PosM: 30, CeilingM: 3, FloorM: 8},
				{PosM: 50, CeilingM: 4, FloorM: 12},
				{PosM: 70, CeilingM: 5, FloorM: 14},
				{PosM: 85, CeilingM: 5, FloorM: 14},    // ledge
				{PosM: 90, CeilingM: 6, FloorM: 26},    // the throat
				{PosM: 95, CeilingM: 8, FloorM: 38},
				{PosM: 100, CeilingM: 10, FloorM: 46},
				{PosM: 110, CeilingM: 12, FloorM: 50},  // throat bottom
				{PosM: 135, CeilingM: 14, FloorM: 50},  // cathedral cavern
				{PosM: 165, CeilingM: 14, FloorM: 50},
				{PosM: 190, CeilingM: 16, FloorM: 50},
				{PosM: 205, CeilingM: 40, FloorM: 46},  // silted restriction (6m gap)
				{PosM: 215, CeilingM: 38, FloorM: 48},
				{PosM: 230, CeilingM: 36, FloorM: 50},
				{PosM: 240, CeilingM: 36, FloorM: 56},  // secondary shaft
				{PosM: 250, CeilingM: 38, FloorM: 58},  // deepest point
				{PosM: 270, CeilingM: 36, FloorM: 56},  // treasure vault
				{PosM: 290, CeilingM: 32, FloorM: 50},  // ascending
				{PosM: 320, CeilingM: 26, FloorM: 44},
				{PosM: 350, CeilingM: 20, FloorM: 36},
				{PosM: 375, CeilingM: 16, FloorM: 28},
				{PosM: 400, CeilingM: 12, FloorM: 22},
				{PosM: 415, CeilingM: 8, FloorM: 16},
			},
		},
		Treasures: []protocol.Treasure{
			{ID: "dragon1", Name: "Dragon Figurine", PosM: 150, DepthM: 48, MassKg: 3, Value: 800},
			{ID: "chalice1", Name: "Golden Chalice", PosM: 260, DepthM: 56, MassKg: 2, Value: 1000},
			{ID: "armor1", Name: "Bronze Armor", PosM: 180, DepthM: 48, MassKg: 35, Value: 2000, NeedsBuddy: true},
			{ID: "ruby1", Name: "Ruby", PosM: 210, DepthM: 44, MassKg: 0.5, Value: 600},
			{ID: "sapphire1", Name: "Sapphire", PosM: 340, DepthM: 40, MassKg: 0.5, Value: 600},
		},
	}
}

// ── Gas cylinder helpers ──

// airCylinder returns a standard AL80 air cylinder.
func airCylinder() protocol.CylinderState {
	return protocol.CylinderState{
		GasMix:        protocol.GasMix{Label: "Air", FO2: 0.21, FHe: 0, FN2: 0.79, MOD: 56.7},
		VolumeLiters:  11.1,
		StartPressure: 207,
		Pressure:      207,
		IsActive:      true,
	}
}

// ean50Cylinder returns an EAN50 deco cylinder.
func ean50Cylinder() protocol.CylinderState {
	return protocol.CylinderState{
		GasMix:        protocol.GasMix{Label: "EAN50", FO2: 0.50, FHe: 0, FN2: 0.50, MOD: 22},
		VolumeLiters:  11.1,
		StartPressure: 207,
		Pressure:      207,
	}
}

// trimixCylinder returns a Tx18/45 travel/bottom gas in a 24L cylinder.
func trimixCylinder() protocol.CylinderState {
	return protocol.CylinderState{
		GasMix:        protocol.GasMix{Label: "Tx18/45", FO2: 0.18, FHe: 0.45, FN2: 0.37, MOD: 56},
		VolumeLiters:  24,
		StartPressure: 207,
		Pressure:      207,
		IsActive:      true,
	}
}

// deepTrimixCylinder returns a Tx15/50 bottom gas in a 24L cylinder.
func deepTrimixCylinder() protocol.CylinderState {
	return protocol.CylinderState{
		GasMix:        protocol.GasMix{Label: "Tx15/50", FO2: 0.15, FHe: 0.50, FN2: 0.35, MOD: 66},
		VolumeLiters:  24,
		StartPressure: 207,
		Pressure:      207,
		IsActive:      true,
	}
}
