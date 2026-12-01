package game

// Static rules data: minerals, research fields, hulls, components and races.

const NumMinerals = 3

var MineralNames = [NumMinerals]string{"Ferrite", "Silicor", "Xenite"}

// Minerals is an amount of each mineral, in kilotons.
type Minerals [NumMinerals]int

func (m Minerals) Add(o Minerals) Minerals {
	for i := range m {
		m[i] += o[i]
	}
	return m
}

func (m Minerals) Sub(o Minerals) Minerals {
	for i := range m {
		m[i] -= o[i]
	}
	return m
}

func (m Minerals) Scale(n int) Minerals {
	for i := range m {
		m[i] *= n
	}
	return m
}

func (m Minerals) Total() int { return m[0] + m[1] + m[2] }

const (
	FieldEnergy = iota
	FieldWeapons
	FieldPropulsion
	FieldConstruction
	FieldElectronics
	FieldBiotech
	NumFields
)

var FieldNames = [NumFields]string{"Energy", "Weapons", "Propulsion", "Construction", "Electronics", "Biotech"}

const MaxTechLevel = 20

// ResearchCost is the number of resources needed to go from level to level+1.
func ResearchCost(level int) int {
	return 40 * (level + 1) * (level + 1)
}

// Environment axes.
const (
	EnvTemp = iota
	EnvGrav
	EnvRad
	NumEnv
)

var EnvNames = [NumEnv]string{"Temperature", "Gravity", "Radiation"}

type Requirement struct {
	Field int `json:"field"`
	Level int `json:"level"`
}

// Slot categories.
const (
	SlotEngine  = "engine"
	SlotWeapon  = "weapon"
	SlotGeneral = "general"
	SlotCargo   = "cargo"
	SlotColony  = "colony"
)

type Hull struct {
	ID       string      `json:"id"`
	Name     string      `json:"name"`
	Slots    []string    `json:"slots"`
	Armor    int         `json:"armor"`
	Mass     int         `json:"mass"`
	Fuel     int         `json:"fuel"`
	Cargo    int         `json:"cargo"`
	Cost     int         `json:"cost"`
	Minerals Minerals    `json:"minerals"`
	Req      Requirement `json:"req"`
}

// Component kinds.
const (
	KindEngine  = "engine"
	KindWeapon  = "weapon"
	KindShield  = "shield"
	KindArmor   = "armor"
	KindScanner = "scanner"
	KindFuel    = "fuel"
	KindCargo   = "cargo"
	KindColony  = "colony"
)

type Component struct {
	ID       string      `json:"id"`
	Name     string      `json:"name"`
	Kind     string      `json:"kind"`
	Mass     int         `json:"mass"`
	Cost     int         `json:"cost"`
	Minerals Minerals    `json:"minerals"`
	Req      Requirement `json:"req"`
	// Kind specific values.
	IdealWarp int `json:"idealWarp,omitempty"`
	MaxWarp   int `json:"maxWarp,omitempty"`
	Damage    int `json:"damage,omitempty"`
	Shield    int `json:"shield,omitempty"`
	Armor     int `json:"armor,omitempty"`
	Scan      int `json:"scan,omitempty"`
	Fuel      int `json:"fuel,omitempty"`
	Cargo     int `json:"cargo,omitempty"`
}

var Hulls = []Hull{
	{ID: "skiff", Name: "Skiff", Slots: []string{SlotEngine, SlotGeneral}, Armor: 20, Mass: 8, Fuel: 60, Cost: 8, Minerals: Minerals{3, 1, 3}, Req: Requirement{FieldConstruction, 0}},
	{ID: "settler", Name: "Settler Barge", Slots: []string{SlotEngine, SlotColony}, Armor: 20, Mass: 20, Fuel: 200, Cost: 15, Minerals: Minerals{10, 0, 8}, Req: Requirement{FieldConstruction, 0}},
	{ID: "hauler", Name: "Hauler", Slots: []string{SlotEngine, SlotCargo, SlotGeneral}, Armor: 25, Mass: 25, Fuel: 130, Cargo: 70, Cost: 18, Minerals: Minerals{12, 0, 14}, Req: Requirement{FieldConstruction, 0}},
	{ID: "corvette", Name: "Corvette", Slots: []string{SlotEngine, SlotWeapon, SlotWeapon, SlotGeneral}, Armor: 50, Mass: 30, Fuel: 125, Cost: 25, Minerals: Minerals{12, 2, 10}, Req: Requirement{FieldConstruction, 0}},
	{ID: "destroyer", Name: "Destroyer", Slots: []string{SlotEngine, SlotWeapon, SlotWeapon, SlotWeapon, SlotGeneral, SlotGeneral}, Armor: 180, Mass: 60, Fuel: 280, Cost: 45, Minerals: Minerals{25, 4, 10}, Req: Requirement{FieldConstruction, 3}},
	{ID: "bulk_hauler", Name: "Bulk Hauler", Slots: []string{SlotEngine, SlotCargo, SlotCargo, SlotGeneral}, Armor: 60, Mass: 60, Fuel: 450, Cargo: 250, Cost: 40, Minerals: Minerals{25, 0, 20}, Req: Requirement{FieldConstruction, 5}},
	{ID: "cruiser", Name: "Cruiser", Slots: []string{SlotEngine, SlotEngine, SlotWeapon, SlotWeapon, SlotWeapon, SlotWeapon, SlotGeneral, SlotGeneral, SlotGeneral}, Armor: 600, Mass: 120, Fuel: 600, Cost: 90, Minerals: Minerals{50, 10, 25}, Req: Requirement{FieldConstruction, 7}},
	{ID: "ark", Name: "Colony Ark", Slots: []string{SlotEngine, SlotEngine, SlotColony, SlotColony, SlotColony, SlotGeneral}, Armor: 150, Mass: 80, Fuel: 800, Cost: 60, Minerals: Minerals{30, 5, 30}, Req: Requirement{FieldConstruction, 8}},
	{ID: "battleship", Name: "Battleship", Slots: []string{SlotEngine, SlotEngine, SlotWeapon, SlotWeapon, SlotWeapon, SlotWeapon, SlotWeapon, SlotWeapon, SlotGeneral, SlotGeneral, SlotGeneral, SlotGeneral}, Armor: 1800, Mass: 250, Fuel: 1400, Cost: 200, Minerals: Minerals{110, 30, 50}, Req: Requirement{FieldConstruction, 12}},
	{ID: "dreadnought", Name: "Dreadnought", Slots: []string{SlotEngine, SlotEngine, SlotEngine, SlotWeapon, SlotWeapon, SlotWeapon, SlotWeapon, SlotWeapon, SlotWeapon, SlotWeapon, SlotWeapon, SlotGeneral, SlotGeneral, SlotGeneral, SlotGeneral, SlotGeneral, SlotGeneral}, Armor: 4200, Mass: 450, Fuel: 2500, Cost: 400, Minerals: Minerals{220, 70, 90}, Req: Requirement{FieldConstruction, 17}},
}

var Components = []Component{
	// Engines
	{ID: "ion", Name: "Ion Thruster", Kind: KindEngine, Mass: 6, Cost: 5, Minerals: Minerals{3, 0, 1}, Req: Requirement{FieldPropulsion, 0}, IdealWarp: 5, MaxWarp: 7},
	{ID: "fusion", Name: "Fusion Coil Drive", Kind: KindEngine, Mass: 8, Cost: 10, Minerals: Minerals{5, 0, 2}, Req: Requirement{FieldPropulsion, 3}, IdealWarp: 6, MaxWarp: 8},
	{ID: "antimatter", Name: "Antimatter Drive", Kind: KindEngine, Mass: 10, Cost: 18, Minerals: Minerals{8, 0, 4}, Req: Requirement{FieldPropulsion, 6}, IdealWarp: 7, MaxWarp: 9},
	{ID: "tachyon", Name: "Tachyon Sail", Kind: KindEngine, Mass: 10, Cost: 30, Minerals: Minerals{10, 2, 6}, Req: Requirement{FieldPropulsion, 10}, IdealWarp: 8, MaxWarp: 10},
	{ID: "fold", Name: "Fold Drive", Kind: KindEngine, Mass: 12, Cost: 50, Minerals: Minerals{12, 6, 10}, Req: Requirement{FieldPropulsion, 15}, IdealWarp: 10, MaxWarp: 10},
	// Weapons
	{ID: "pulse", Name: "Pulse Laser", Kind: KindWeapon, Mass: 2, Cost: 5, Minerals: Minerals{0, 4, 0}, Req: Requirement{FieldWeapons, 0}, Damage: 10},
	{ID: "rail", Name: "Rail Driver", Kind: KindWeapon, Mass: 4, Cost: 8, Minerals: Minerals{4, 4, 0}, Req: Requirement{FieldWeapons, 2}, Damage: 18},
	{ID: "lance", Name: "Particle Lance", Kind: KindWeapon, Mass: 4, Cost: 12, Minerals: Minerals{0, 8, 2}, Req: Requirement{FieldWeapons, 5}, Damage: 30},
	{ID: "plasma", Name: "Plasma Cannon", Kind: KindWeapon, Mass: 6, Cost: 20, Minerals: Minerals{0, 12, 4}, Req: Requirement{FieldWeapons, 8}, Damage: 50},
	{ID: "graviton", Name: "Graviton Spear", Kind: KindWeapon, Mass: 8, Cost: 32, Minerals: Minerals{4, 16, 6}, Req: Requirement{FieldWeapons, 12}, Damage: 85},
	{ID: "nova", Name: "Nova Projector", Kind: KindWeapon, Mass: 10, Cost: 50, Minerals: Minerals{6, 24, 10}, Req: Requirement{FieldWeapons, 16}, Damage: 140},
	// Shields
	{ID: "deflector", Name: "Deflector", Kind: KindShield, Mass: 1, Cost: 5, Minerals: Minerals{1, 0, 2}, Req: Requirement{FieldEnergy, 1}, Shield: 20},
	{ID: "barrier", Name: "Barrier Field", Kind: KindShield, Mass: 1, Cost: 10, Minerals: Minerals{2, 0, 5}, Req: Requirement{FieldEnergy, 4}, Shield: 50},
	{ID: "phase", Name: "Phase Screen", Kind: KindShield, Mass: 2, Cost: 18, Minerals: Minerals{4, 0, 8}, Req: Requirement{FieldEnergy, 8}, Shield: 100},
	{ID: "aegis", Name: "Aegis Lattice", Kind: KindShield, Mass: 2, Cost: 30, Minerals: Minerals{6, 2, 14}, Req: Requirement{FieldEnergy, 13}, Shield: 180},
	// Armor
	{ID: "steel", Name: "Steel Plating", Kind: KindArmor, Mass: 9, Cost: 5, Minerals: Minerals{8, 0, 0}, Req: Requirement{FieldConstruction, 0}, Armor: 50},
	{ID: "ceramite", Name: "Ceramite Plating", Kind: KindArmor, Mass: 8, Cost: 10, Minerals: Minerals{8, 2, 0}, Req: Requirement{FieldConstruction, 3}, Armor: 100},
	{ID: "nanoweave", Name: "Nanoweave Armor", Kind: KindArmor, Mass: 6, Cost: 18, Minerals: Minerals{10, 4, 2}, Req: Requirement{FieldConstruction, 7}, Armor: 180},
	{ID: "neutronic", Name: "Neutronic Shell", Kind: KindArmor, Mass: 8, Cost: 30, Minerals: Minerals{16, 6, 4}, Req: Requirement{FieldConstruction, 12}, Armor: 300},
	// Scanners
	{ID: "optic", Name: "Optic Array", Kind: KindScanner, Mass: 2, Cost: 3, Minerals: Minerals{1, 0, 1}, Req: Requirement{FieldElectronics, 0}, Scan: 50},
	{ID: "gravimetric", Name: "Gravimetric Array", Kind: KindScanner, Mass: 3, Cost: 8, Minerals: Minerals{2, 0, 3}, Req: Requirement{FieldElectronics, 3}, Scan: 100},
	{ID: "hyperwave", Name: "Hyperwave Array", Kind: KindScanner, Mass: 3, Cost: 15, Minerals: Minerals{3, 0, 5}, Req: Requirement{FieldElectronics, 7}, Scan: 160},
	{ID: "omniscope", Name: "Omniscope", Kind: KindScanner, Mass: 4, Cost: 25, Minerals: Minerals{4, 2, 8}, Req: Requirement{FieldElectronics, 12}, Scan: 250},
	// Utility
	{ID: "fueltank", Name: "Fuel Cell", Kind: KindFuel, Mass: 3, Cost: 4, Minerals: Minerals{5, 0, 0}, Req: Requirement{FieldPropulsion, 0}, Fuel: 150},
	{ID: "cargopod", Name: "Cargo Pod", Kind: KindCargo, Mass: 5, Cost: 5, Minerals: Minerals{5, 0, 2}, Req: Requirement{FieldConstruction, 0}, Cargo: 50},
	{ID: "superpod", Name: "Compression Hold", Kind: KindCargo, Mass: 7, Cost: 12, Minerals: Minerals{8, 0, 6}, Req: Requirement{FieldConstruction, 6}, Cargo: 120},
	{ID: "colony", Name: "Colony Module", Kind: KindColony, Mass: 15, Cost: 10, Minerals: Minerals{8, 4, 8}, Req: Requirement{FieldBiotech, 0}, Cargo: 25},
}

var hullByID = map[string]*Hull{}
var compByID = map[string]*Component{}

func init() {
	for i := range Hulls {
		hullByID[Hulls[i].ID] = &Hulls[i]
	}
	for i := range Components {
		compByID[Components[i].ID] = &Components[i]
	}
}

func HullByID(id string) *Hull           { return hullByID[id] }
func ComponentByID(id string) *Component { return compByID[id] }

// SlotAccepts reports whether a component kind may be placed in a slot category.
func SlotAccepts(slot, kind string) bool {
	switch slot {
	case SlotEngine:
		return kind == KindEngine
	case SlotWeapon:
		return kind == KindWeapon
	case SlotCargo:
		return kind == KindCargo
	case SlotColony:
		return kind == KindColony || kind == KindCargo
	case SlotGeneral:
		return kind != KindEngine
	}
	return false
}

// Planetary installations and other production items.
type BuildCost struct {
	Resources int      `json:"resources"`
	Minerals  Minerals `json:"minerals"`
}

const (
	ItemMine         = "mine"
	ItemFactory      = "factory"
	ItemDefense      = "defense"
	ItemTerraform    = "terraform"
	ItemAutoMines    = "auto_mines"
	ItemAutoFactory  = "auto_factories"
	ItemAutoDefenses = "auto_defenses"
	ItemShip         = "ship"
)

var InstallationCosts = map[string]BuildCost{
	ItemMine:      {5, Minerals{1, 0, 0}},
	ItemFactory:   {10, Minerals{0, 0, 4}},
	ItemDefense:   {15, Minerals{5, 5, 5}},
	ItemTerraform: {25, Minerals{0, 2, 2}},
}

const MaxDefenses = 100

// Race archetypes chosen at game join.
type Archetype struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Description  string  `json:"description"`
	Tolerance    int     `json:"tolerance"`
	Growth       float64 `json:"growth"`
	ResourceMult float64 `json:"resourceMult"`
	MiningMult   float64 `json:"miningMult"`
	ResearchMult float64 `json:"researchMult"`
}

var Archetypes = []Archetype{
	{"balanced", "Balanced", "No weaknesses, no particular strengths.", 25, 0.15, 1, 1, 1},
	{"adaptive", "Adaptive", "Tolerates a wide range of worlds but breeds slowly.", 35, 0.11, 1, 1, 1},
	{"prolific", "Prolific", "Very fast population growth on a narrow band of worlds.", 18, 0.19, 1, 1, 1},
	{"industrious", "Industrious", "Factories and workers produce 25% more resources.", 22, 0.13, 1.25, 1, 1},
	{"scholarly", "Scholarly", "Research spending is 30% more effective.", 22, 0.13, 1, 1, 1.3},
	{"excavators", "Excavators", "Mines extract 40% more minerals.", 22, 0.13, 1, 1.4, 1},
}

func ArchetypeByID(id string) *Archetype {
	for i := range Archetypes {
		if Archetypes[i].ID == id {
			return &Archetypes[i]
		}
	}
	return nil
}

var PlayerColors = []string{"#4fc3f7", "#ef5350", "#66bb6a", "#ffca28", "#ab47bc", "#ff7043", "#26c6da", "#ec407a"}
