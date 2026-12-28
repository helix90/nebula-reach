package game

import "math"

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

// techCost grows with the 2.5th power of the level, rounded to tens: steep
// enough that a growing economy still takes about 200 turns to reach level 10
// everywhere.
func techCost(base float64, level int) int {
	return int(math.Round(base*math.Pow(float64(level+1), 2.5)/10)) * 10
}

// UnlockCost is the research needed to develop a branch component.
func UnlockCost(level int) int { return techCost(90, level) }

// ResearchCost is the number of resources needed to go from level to level+1.
func ResearchCost(level int) int { return techCost(60, level) }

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
	// Refuel hulls carry transfer rigs and can refuel other fleets.
	Refuel bool `json:"refuel,omitempty"`
	// Station hulls have no engines. A station design is built packed, towed
	// slowly to a planet and deployed there as a permanent station; Upkeep is
	// the resources it costs every turn once deployed.
	Station bool `json:"station,omitempty"`
	Upkeep  int  `json:"upkeep,omitempty"`
}

// TowWarp is the speed of a packed station under tow.
const TowWarp = 4

// Component kinds.
const (
	KindEngine  = "engine"
	KindWeapon  = "weapon"
	KindShield  = "shield"
	KindArmor   = "armor"
	KindScanner = "scanner"
	KindFuel    = "fuel"
	KindMining  = "mining"
	KindStation = "station"
	KindCargo   = "cargo"
	KindColony  = "colony"
	// Genetics are empire-wide Biotech upgrades, not fitted to ships.
	KindGenetics = "genetics"
	// Bio-weapons blight enemy worlds, pushing their environment away from
	// the owner's ideal while the carrier sits over an undefended colony.
	KindBlight   = "blight"
	KindComputer = "computer"
	// Cloaks hide ships from enemy scanners.
	KindCloak = "cloak"
)

// MaxStealth caps a ship's stealth, so a close enough scanner always sees it.
const MaxStealth = 85

// StealthPerElectronics is how many stealth points each Electronics level
// of the viewer cuts through.
const StealthPerElectronics = 2

// Weapon classes. Beams lose damage at long range; missiles can miss but
// half their damage bypasses shields; kinetics are steady.
const (
	ClassBeam    = "beam"
	ClassMissile = "missile"
	ClassKinetic = "kinetic"
)

type Component struct {
	ID       string      `json:"id"`
	Name     string      `json:"name"`
	Kind     string      `json:"kind"`
	Mass     int         `json:"mass"`
	Cost     int         `json:"cost"`
	Minerals Minerals    `json:"minerals"`
	Req      Requirement `json:"req"`
	Race     string      `json:"race,omitempty"` // only this race may use it
	// Parents are the components this one branches from. A component with
	// parents must be researched as a project once any parent is known;
	// components without parents unlock automatically at their level.
	Parents    []string `json:"parents,omitempty"`
	UnlockCost int      `json:"unlockCost,omitempty"`
	// Kind specific values.
	IdealWarp   int     `json:"idealWarp,omitempty"`
	MaxWarp     int     `json:"maxWarp,omitempty"`
	BattleSpeed float64 `json:"battleSpeed,omitempty"` // engine bonus to tactical speed
	// FuelEff is fuel burned relative to a baseline drive (percent, 0 = 100).
	FuelEff int `json:"fuelEff,omitempty"`
	// Mining is kT of each mineral extracted per turn at 100% concentration.
	Mining int `json:"mining,omitempty"`
	// Station kits let a ship deploy as a permanent mining station. They are
	// obsolete: station hulls replaced them.
	Station bool `json:"station,omitempty"`
	// Dock parts give a station an orbital dock.
	Dock bool `json:"dock,omitempty"`
	// Repair bays fix this percent of a ship's armor per turn for our ships
	// at the station, and speed up the station's own repairs.
	Repair int `json:"repair,omitempty"`
	// StationOnly parts fit station hulls only; Obsolete parts can't go in
	// new designs.
	StationOnly bool `json:"stationOnly,omitempty"`
	Obsolete    bool `json:"obsolete,omitempty"`
	// Refuel parts let any ship transfer fuel to other fleets.
	Refuel bool `json:"refuel,omitempty"`
	// Colony modules: Prefab is factories and mines a new colony starts with;
	// Terraform moves the world that many points toward the race's ideal on
	// each axis when the colony is founded.
	Prefab    int `json:"prefab,omitempty"`
	Terraform int `json:"terraform,omitempty"`
	// Genetics: GrowthPct adds to population growth (percent of the race's
	// rate); TolBonus widens the habitable range on every axis.
	GrowthPct int `json:"growthPct,omitempty"`
	TolBonus  int `json:"tolBonus,omitempty"`
	// Blight is environment points per ship per turn a bio-weapon pushes an
	// enemy world away from its owner's ideal.
	Blight int `json:"blight,omitempty"`
	// Ramscoop engines gather interstellar hydrogen and burn no fuel.
	Ramscoop  bool    `json:"ramscoop,omitempty"`
	Damage    int     `json:"damage,omitempty"`
	Range     float64 `json:"range,omitempty"`
	Class     string  `json:"class,omitempty"`
	Accuracy  int     `json:"accuracy,omitempty"` // percent, missiles only
	Shield    int     `json:"shield,omitempty"`
	Regen     int     `json:"regen,omitempty"` // percent of shield restored per round
	Armor     int     `json:"armor,omitempty"`
	Scan      int     `json:"scan,omitempty"`
	Targeting int     `json:"targeting,omitempty"` // accuracy bonus percent
	// Stealth is the percentage by which enemy scanners' range against the
	// ship shrinks. Cloaks don't stack: a ship uses its best one.
	Stealth int `json:"stealth,omitempty"`
	Fuel    int `json:"fuel,omitempty"`
	Cargo   int `json:"cargo,omitempty"`
}

var Hulls = []Hull{
	{ID: "skiff", Name: "Skiff", Slots: []string{SlotEngine, SlotGeneral}, Armor: 20, Mass: 8, Fuel: 60, Cost: 8, Minerals: Minerals{3, 1, 3}, Req: Requirement{FieldConstruction, 0}},
	{ID: "settler", Name: "Settler Barge", Slots: []string{SlotEngine, SlotColony}, Armor: 20, Mass: 20, Fuel: 200, Cost: 15, Minerals: Minerals{10, 0, 8}, Req: Requirement{FieldConstruction, 0}},
	{ID: "hauler", Name: "Hauler", Slots: []string{SlotEngine, SlotCargo, SlotGeneral}, Armor: 25, Mass: 25, Fuel: 130, Cargo: 70, Cost: 18, Minerals: Minerals{12, 0, 14}, Req: Requirement{FieldConstruction, 0}},
	{ID: "tanker", Name: "Fuel Tanker", Slots: []string{SlotEngine, SlotGeneral, SlotGeneral}, Armor: 30, Mass: 22, Fuel: 500, Cost: 16, Minerals: Minerals{10, 0, 8}, Req: Requirement{FieldConstruction, 0}, Refuel: true},
	{ID: "miningbarge", Name: "Mining Barge", Slots: []string{SlotEngine, SlotGeneral, SlotGeneral, SlotCargo}, Armor: 40, Mass: 32, Fuel: 300, Cargo: 60, Cost: 20, Minerals: Minerals{14, 2, 8}, Req: Requirement{FieldConstruction, 0}},
	{ID: "corvette", Name: "Corvette", Slots: []string{SlotEngine, SlotWeapon, SlotWeapon, SlotGeneral}, Armor: 50, Mass: 30, Fuel: 125, Cost: 25, Minerals: Minerals{12, 2, 10}, Req: Requirement{FieldConstruction, 0}},
	{ID: "destroyer", Name: "Destroyer", Slots: []string{SlotEngine, SlotWeapon, SlotWeapon, SlotWeapon, SlotGeneral, SlotGeneral}, Armor: 180, Mass: 60, Fuel: 280, Cost: 45, Minerals: Minerals{25, 4, 10}, Req: Requirement{FieldConstruction, 3}},
	{ID: "bulk_hauler", Name: "Bulk Hauler", Slots: []string{SlotEngine, SlotCargo, SlotCargo, SlotGeneral}, Armor: 60, Mass: 60, Fuel: 450, Cargo: 250, Cost: 40, Minerals: Minerals{25, 0, 20}, Req: Requirement{FieldConstruction, 5}},
	{ID: "cruiser", Name: "Cruiser", Slots: []string{SlotEngine, SlotEngine, SlotWeapon, SlotWeapon, SlotWeapon, SlotWeapon, SlotGeneral, SlotGeneral, SlotGeneral}, Armor: 750, Mass: 120, Fuel: 600, Cost: 90, Minerals: Minerals{50, 10, 25}, Req: Requirement{FieldConstruction, 7}},
	{ID: "ark", Name: "Colony Ark", Slots: []string{SlotEngine, SlotEngine, SlotColony, SlotColony, SlotColony, SlotGeneral}, Armor: 150, Mass: 80, Fuel: 800, Cost: 60, Minerals: Minerals{30, 5, 30}, Req: Requirement{FieldConstruction, 8}},
	{ID: "battleship", Name: "Battleship", Slots: []string{SlotEngine, SlotEngine, SlotWeapon, SlotWeapon, SlotWeapon, SlotWeapon, SlotWeapon, SlotWeapon, SlotGeneral, SlotGeneral, SlotGeneral, SlotGeneral}, Armor: 2300, Mass: 250, Fuel: 1400, Cost: 200, Minerals: Minerals{110, 30, 50}, Req: Requirement{FieldConstruction, 12}},
	// Stations: no engines, many slots, and station-only parts.
	{ID: "outpost", Name: "Orbital Outpost", Station: true, Upkeep: 1, Slots: []string{SlotWeapon, SlotGeneral, SlotGeneral}, Armor: 150, Mass: 40, Cost: 20, Minerals: Minerals{15, 3, 8}, Req: Requirement{FieldConstruction, 0}},
	{ID: "platform", Name: "Defense Platform", Station: true, Upkeep: 2, Slots: []string{SlotWeapon, SlotWeapon, SlotWeapon, SlotGeneral, SlotGeneral, SlotGeneral}, Armor: 600, Mass: 100, Cost: 50, Minerals: Minerals{35, 8, 15}, Req: Requirement{FieldConstruction, 4}},
	{ID: "starbase", Name: "Starbase", Station: true, Upkeep: 4, Slots: []string{SlotWeapon, SlotWeapon, SlotWeapon, SlotWeapon, SlotWeapon, SlotWeapon, SlotGeneral, SlotGeneral, SlotGeneral, SlotGeneral, SlotGeneral}, Armor: 2000, Mass: 250, Cost: 120, Minerals: Minerals{80, 20, 35}, Req: Requirement{FieldConstruction, 9}},
	{ID: "citadel", Name: "Citadel", Station: true, Upkeep: 8, Slots: []string{SlotWeapon, SlotWeapon, SlotWeapon, SlotWeapon, SlotWeapon, SlotWeapon, SlotWeapon, SlotWeapon, SlotWeapon, SlotWeapon, SlotGeneral, SlotGeneral, SlotGeneral, SlotGeneral, SlotGeneral, SlotGeneral, SlotGeneral, SlotGeneral}, Armor: 5500, Mass: 500, Cost: 280, Minerals: Minerals{180, 50, 80}, Req: Requirement{FieldConstruction, 15}},
	{ID: "dreadnought", Name: "Dreadnought", Slots: []string{SlotEngine, SlotEngine, SlotEngine, SlotWeapon, SlotWeapon, SlotWeapon, SlotWeapon, SlotWeapon, SlotWeapon, SlotWeapon, SlotWeapon, SlotGeneral, SlotGeneral, SlotGeneral, SlotGeneral, SlotGeneral, SlotGeneral}, Armor: 6200, Mass: 450, Fuel: 2500, Cost: 400, Minerals: Minerals{220, 70, 90}, Req: Requirement{FieldConstruction, 17}},
}

var Components = []Component{
	// ---- Engines (Propulsion) ----
	// ion ─┬─ fusion ── antimatter ─┬─ tachyon ── fold
	//      └─ vector ───────────────┴─ gimbal
	{ID: "ion", Name: "Ion Thruster", Kind: KindEngine, Mass: 6, Cost: 5, Minerals: Minerals{3, 0, 1}, Req: Requirement{FieldPropulsion, 0}, IdealWarp: 5, MaxWarp: 7, FuelEff: 100},
	{ID: "fusion", Name: "Fusion Coil Drive", Kind: KindEngine, Parents: []string{"ion"}, Mass: 8, Cost: 10, Minerals: Minerals{5, 0, 2}, Req: Requirement{FieldPropulsion, 3}, IdealWarp: 6, MaxWarp: 8, FuelEff: 85},
	{ID: "vector", Name: "Vector Thrusters", Kind: KindEngine, Parents: []string{"ion"}, Mass: 9, Cost: 10, Minerals: Minerals{6, 0, 2}, Req: Requirement{FieldPropulsion, 3}, IdealWarp: 5, MaxWarp: 7, BattleSpeed: 1.5, FuelEff: 110},
	{ID: "antimatter", Name: "Antimatter Drive", Kind: KindEngine, Parents: []string{"fusion"}, Mass: 10, Cost: 14, Minerals: Minerals{8, 0, 4}, Req: Requirement{FieldPropulsion, 6}, IdealWarp: 7, MaxWarp: 9, FuelEff: 70},
	{ID: "gimbal", Name: "Gimbal Drive", Kind: KindEngine, Parents: []string{"vector", "antimatter"}, Mass: 11, Cost: 10, Minerals: Minerals{9, 1, 4}, Req: Requirement{FieldPropulsion, 8}, IdealWarp: 7, MaxWarp: 9, BattleSpeed: 2.5, FuelEff: 80},
	{ID: "tachyon", Name: "Tachyon Sail", Kind: KindEngine, Parents: []string{"antimatter"}, Mass: 10, Cost: 22, Minerals: Minerals{10, 2, 6}, Req: Requirement{FieldPropulsion, 10}, IdealWarp: 8, MaxWarp: 10, FuelEff: 60},
	{ID: "fold", Name: "Fold Drive", Kind: KindEngine, Parents: []string{"tachyon"}, Mass: 12, Cost: 38, Minerals: Minerals{12, 6, 10}, Req: Requirement{FieldPropulsion, 15}, IdealWarp: 10, MaxWarp: 10, BattleSpeed: 1, FuelEff: 50},

	// Ramscoops: no fuel at all, but one warp slower than the fueled drive of
	// the same tier.
	// ion ── ionscoop ── fusionscoop ── antiscoop ── tachyscoop ── foldscoop
	{ID: "ionscoop", Name: "Ion Ramscoop", Kind: KindEngine, Ramscoop: true, Parents: []string{"ion"}, Mass: 8, Cost: 8, Minerals: Minerals{4, 0, 2}, Req: Requirement{FieldPropulsion, 1}, IdealWarp: 4, MaxWarp: 6},
	{ID: "fusionscoop", Name: "Fusion Ramscoop", Kind: KindEngine, Ramscoop: true, Parents: []string{"ionscoop"}, Mass: 10, Cost: 11, Minerals: Minerals{6, 0, 3}, Req: Requirement{FieldPropulsion, 4}, IdealWarp: 5, MaxWarp: 7},
	{ID: "antiscoop", Name: "Antimatter Ramscoop", Kind: KindEngine, Ramscoop: true, Parents: []string{"fusionscoop"}, Mass: 12, Cost: 18, Minerals: Minerals{9, 0, 5}, Req: Requirement{FieldPropulsion, 7}, IdealWarp: 6, MaxWarp: 8},
	{ID: "tachyscoop", Name: "Tachyon Ramscoop", Kind: KindEngine, Ramscoop: true, Parents: []string{"antiscoop"}, Mass: 12, Cost: 28, Minerals: Minerals{11, 2, 7}, Req: Requirement{FieldPropulsion, 11}, IdealWarp: 7, MaxWarp: 9},
	{ID: "foldscoop", Name: "Fold Ramscoop", Kind: KindEngine, Ramscoop: true, Parents: []string{"tachyscoop"}, Mass: 14, Cost: 45, Minerals: Minerals{13, 6, 11}, Req: Requirement{FieldPropulsion, 16}, IdealWarp: 9, MaxWarp: 9, BattleSpeed: 1},

	// ---- Weapons ----
	// Beams:    pulse ─┬─ heavylaser ── plasma ── nova        (short range, hard hitting)
	//                  └─ beamlaser ── lance ── graviton     (long range)
	// Missiles: seeker ─┬─ swarm ───┬─ hellfire              (accurate / heavy)
	//                   └─ siege ───┘
	// Kinetic:  rail ── massdriver
	{ID: "pulse", Name: "Pulse Laser", Kind: KindWeapon, Class: ClassBeam, Mass: 2, Cost: 5, Minerals: Minerals{0, 4, 0}, Req: Requirement{FieldWeapons, 0}, Damage: 10, Range: 2},
	{ID: "heavylaser", Name: "Heavy Laser", Kind: KindWeapon, Class: ClassBeam, Parents: []string{"pulse"}, Mass: 4, Cost: 9, Minerals: Minerals{0, 7, 1}, Req: Requirement{FieldWeapons, 2}, Damage: 22, Range: 1},
	{ID: "beamlaser", Name: "Beam Laser", Kind: KindWeapon, Class: ClassBeam, Parents: []string{"pulse"}, Mass: 3, Cost: 9, Minerals: Minerals{0, 6, 2}, Req: Requirement{FieldWeapons, 2}, Damage: 15, Range: 3},
	{ID: "plasma", Name: "Plasma Cannon", Kind: KindWeapon, Class: ClassBeam, Parents: []string{"heavylaser"}, Mass: 6, Cost: 20, Minerals: Minerals{0, 12, 4}, Req: Requirement{FieldWeapons, 6}, Damage: 48, Range: 1},
	{ID: "lance", Name: "Particle Lance", Kind: KindWeapon, Class: ClassBeam, Parents: []string{"beamlaser"}, Mass: 4, Cost: 14, Minerals: Minerals{0, 8, 3}, Req: Requirement{FieldWeapons, 5}, Damage: 28, Range: 4},
	{ID: "graviton", Name: "Graviton Spear", Kind: KindWeapon, Class: ClassBeam, Parents: []string{"lance"}, Mass: 8, Cost: 32, Minerals: Minerals{4, 16, 6}, Req: Requirement{FieldWeapons, 11}, Damage: 55, Range: 5},
	{ID: "nova", Name: "Nova Projector", Kind: KindWeapon, Class: ClassBeam, Parents: []string{"plasma"}, Mass: 10, Cost: 50, Minerals: Minerals{6, 24, 10}, Req: Requirement{FieldWeapons, 14}, Damage: 120, Range: 1.5},
	{ID: "seeker", Name: "Seeker Missile", Kind: KindWeapon, Class: ClassMissile, Mass: 4, Cost: 8, Minerals: Minerals{3, 2, 3}, Req: Requirement{FieldWeapons, 1}, Damage: 19, Range: 5, Accuracy: 65},
	{ID: "swarm", Name: "Swarm Rack", Kind: KindWeapon, Class: ClassMissile, Parents: []string{"seeker"}, Mass: 5, Cost: 14, Minerals: Minerals{4, 3, 4}, Req: Requirement{FieldWeapons, 5}, Damage: 30, Range: 4, Accuracy: 95},
	{ID: "siege", Name: "Siege Torpedo", Kind: KindWeapon, Class: ClassMissile, Parents: []string{"seeker"}, Mass: 8, Cost: 18, Minerals: Minerals{6, 4, 6}, Req: Requirement{FieldWeapons, 5}, Damage: 42, Range: 6, Accuracy: 55},
	{ID: "hellfire", Name: "Hellfire Torpedo", Kind: KindWeapon, Class: ClassMissile, Parents: []string{"swarm", "siege"}, Mass: 9, Cost: 36, Minerals: Minerals{8, 8, 10}, Req: Requirement{FieldWeapons, 12}, Damage: 60, Range: 6, Accuracy: 75},
	{ID: "rail", Name: "Rail Driver", Kind: KindWeapon, Class: ClassKinetic, Mass: 5, Cost: 8, Minerals: Minerals{5, 3, 0}, Req: Requirement{FieldWeapons, 3}, Damage: 18, Range: 3},
	{ID: "massdriver", Name: "Mass Driver", Kind: KindWeapon, Class: ClassKinetic, Parents: []string{"rail"}, Mass: 9, Cost: 20, Minerals: Minerals{12, 4, 0}, Req: Requirement{FieldWeapons, 8}, Damage: 45, Range: 3},

	// ---- Shields (Energy) ----
	// deflector ─┬─ barrier ── phase ─┬─ aegis
	//            └─ reflex ── flux ───┘     (regenerating)
	{ID: "deflector", Name: "Deflector", Kind: KindShield, Mass: 1, Cost: 5, Minerals: Minerals{1, 0, 2}, Req: Requirement{FieldEnergy, 1}, Shield: 20},
	{ID: "barrier", Name: "Barrier Field", Kind: KindShield, Parents: []string{"deflector"}, Mass: 1, Cost: 10, Minerals: Minerals{2, 0, 5}, Req: Requirement{FieldEnergy, 4}, Shield: 70},
	{ID: "reflex", Name: "Reflex Screen", Kind: KindShield, Parents: []string{"deflector"}, Mass: 1, Cost: 10, Minerals: Minerals{1, 1, 5}, Req: Requirement{FieldEnergy, 4}, Shield: 32, Regen: 18},
	{ID: "phase", Name: "Phase Screen", Kind: KindShield, Parents: []string{"barrier"}, Mass: 2, Cost: 18, Minerals: Minerals{4, 0, 8}, Req: Requirement{FieldEnergy, 8}, Shield: 140},
	{ID: "flux", Name: "Flux Mantle", Kind: KindShield, Parents: []string{"reflex"}, Mass: 2, Cost: 18, Minerals: Minerals{3, 2, 8}, Req: Requirement{FieldEnergy, 8}, Shield: 65, Regen: 16},
	{ID: "aegis", Name: "Aegis Lattice", Kind: KindShield, Parents: []string{"phase", "flux"}, Mass: 2, Cost: 30, Minerals: Minerals{6, 2, 14}, Req: Requirement{FieldEnergy, 13}, Shield: 150, Regen: 10},

	// ---- Armor (Construction) ----
	// steel ─┬─ ceramite ── nanoweave ─┬─ neutronic   (light)
	//        └─ reactive ── bastion ───┘              (heavy)
	{ID: "steel", Name: "Steel Plating", Kind: KindArmor, Mass: 9, Cost: 5, Minerals: Minerals{8, 0, 0}, Req: Requirement{FieldConstruction, 0}, Armor: 50},
	{ID: "ceramite", Name: "Ceramite Plating", Kind: KindArmor, Parents: []string{"steel"}, Mass: 6, Cost: 10, Minerals: Minerals{8, 2, 0}, Req: Requirement{FieldConstruction, 3}, Armor: 110},
	{ID: "reactive", Name: "Reactive Plating", Kind: KindArmor, Parents: []string{"steel"}, Mass: 15, Cost: 9, Minerals: Minerals{14, 0, 1}, Req: Requirement{FieldConstruction, 3}, Armor: 135},
	{ID: "nanoweave", Name: "Nanoweave Armor", Kind: KindArmor, Parents: []string{"ceramite"}, Mass: 5, Cost: 18, Minerals: Minerals{10, 4, 2}, Req: Requirement{FieldConstruction, 7}, Armor: 260},
	{ID: "bastion", Name: "Bastion Plate", Kind: KindArmor, Parents: []string{"reactive"}, Mass: 22, Cost: 16, Minerals: Minerals{22, 2, 2}, Req: Requirement{FieldConstruction, 7}, Armor: 270},
	{ID: "neutronic", Name: "Neutronic Shell", Kind: KindArmor, Parents: []string{"nanoweave", "bastion"}, Mass: 8, Cost: 30, Minerals: Minerals{16, 6, 4}, Req: Requirement{FieldConstruction, 12}, Armor: 420},

	// ---- Electronics ----
	// optic ── gravimetric ── hyperwave ── omniscope
	// targeting ── battlecomp
	{ID: "optic", Name: "Optic Array", Kind: KindScanner, Mass: 2, Cost: 3, Minerals: Minerals{1, 0, 1}, Req: Requirement{FieldElectronics, 0}, Scan: 50},
	{ID: "gravimetric", Name: "Gravimetric Array", Kind: KindScanner, Parents: []string{"optic"}, Mass: 3, Cost: 8, Minerals: Minerals{2, 0, 3}, Req: Requirement{FieldElectronics, 3}, Scan: 100},
	{ID: "hyperwave", Name: "Hyperwave Array", Kind: KindScanner, Parents: []string{"gravimetric"}, Mass: 3, Cost: 15, Minerals: Minerals{3, 0, 5}, Req: Requirement{FieldElectronics, 7}, Scan: 160},
	{ID: "omniscope", Name: "Omniscope", Kind: KindScanner, Parents: []string{"hyperwave"}, Mass: 4, Cost: 25, Minerals: Minerals{4, 2, 8}, Req: Requirement{FieldElectronics, 12}, Scan: 250},
	{ID: "targeting", Name: "Targeting Computer", Kind: KindComputer, Mass: 2, Cost: 8, Minerals: Minerals{0, 1, 3}, Req: Requirement{FieldElectronics, 2}, Targeting: 15},
	{ID: "shadowweave", Name: "Shadow Weave", Kind: KindCloak, Mass: 3, Cost: 10, Minerals: Minerals{0, 2, 4}, Req: Requirement{FieldElectronics, 4}, Stealth: 35},
	{ID: "phasecloak", Name: "Phase Cloak", Kind: KindCloak, Parents: []string{"shadowweave"}, Mass: 4, Cost: 24, Minerals: Minerals{0, 4, 8}, Req: Requirement{FieldElectronics, 9}, Stealth: 55},
	{ID: "voidshroud", Name: "Void Shroud", Kind: KindCloak, Parents: []string{"phasecloak"}, Mass: 5, Cost: 45, Minerals: Minerals{2, 6, 14}, Req: Requirement{FieldElectronics, 14}, Stealth: 75},
	{ID: "battlecomp", Name: "Battle Computer", Kind: KindComputer, Parents: []string{"targeting"}, Mass: 3, Cost: 18, Minerals: Minerals{0, 2, 6}, Req: Requirement{FieldElectronics, 7}, Targeting: 30},

	// ---- Utility ----
	{ID: "fueltank", Name: "Fuel Cell", Kind: KindFuel, Mass: 3, Cost: 4, Minerals: Minerals{5, 0, 0}, Req: Requirement{FieldPropulsion, 0}, Fuel: 150},
	{ID: "bigtank", Name: "Deep Tank", Kind: KindFuel, Parents: []string{"fueltank"}, Mass: 6, Cost: 10, Minerals: Minerals{8, 0, 2}, Req: Requirement{FieldPropulsion, 4}, Fuel: 450},
	{ID: "fuelboom", Name: "Fuel Transfer Boom", Kind: KindFuel, Refuel: true, Mass: 5, Cost: 8, Minerals: Minerals{6, 1, 2}, Req: Requirement{FieldPropulsion, 2}, Fuel: 80},
	// Mining: harvest minerals from asteroids and unclaimed worlds.
	// Mining Laser ── Strip Miner ── Deep Core Drill ── Gravitic Harvester
	{ID: "mininglaser", Name: "Mining Laser", Kind: KindMining, Mass: 8, Cost: 6, Minerals: Minerals{4, 1, 2}, Req: Requirement{FieldConstruction, 0}, Mining: 5},
	{ID: "stripminer", Name: "Strip Miner", Kind: KindMining, Parents: []string{"mininglaser"}, Mass: 12, Cost: 14, Minerals: Minerals{8, 2, 3}, Req: Requirement{FieldConstruction, 4}, Mining: 12},
	{ID: "coredrill", Name: "Deep Core Drill", Kind: KindMining, Parents: []string{"stripminer"}, Mass: 16, Cost: 28, Minerals: Minerals{12, 4, 6}, Req: Requirement{FieldConstruction, 8}, Mining: 25},
	{ID: "gravharvester", Name: "Gravitic Harvester", Kind: KindMining, Parents: []string{"coredrill"}, Mass: 18, Cost: 50, Minerals: Minerals{14, 8, 12}, Req: Requirement{FieldConstruction, 13}, Mining: 45},
	{ID: "dockkit", Name: "Orbital Dock Kit", Kind: KindStation, Dock: true, Obsolete: true, Parents: []string{"stationkit"}, Mass: 50, Cost: 60, Minerals: Minerals{35, 12, 20}, Req: Requirement{FieldConstruction, 5}},
	{ID: "stationkit", Name: "Mining Station Kit", Kind: KindStation, Station: true, Obsolete: true, Mass: 40, Cost: 35, Minerals: Minerals{25, 8, 12}, Req: Requirement{FieldConstruction, 0}, Mining: 10},
	{ID: "cargopod", Name: "Cargo Pod", Kind: KindCargo, Mass: 5, Cost: 5, Minerals: Minerals{5, 0, 2}, Req: Requirement{FieldConstruction, 0}, Cargo: 50},
	{ID: "superpod", Name: "Compression Hold", Kind: KindCargo, Parents: []string{"cargopod"}, Mass: 7, Cost: 12, Minerals: Minerals{8, 0, 6}, Req: Requirement{FieldConstruction, 6}, Cargo: 120},
	{ID: "colony", Name: "Colony Module", Kind: KindColony, Mass: 15, Cost: 10, Minerals: Minerals{8, 4, 8}, Req: Requirement{FieldBiotech, 0}, Cargo: 25},

	// ---- Biotech: colony modules ----
	// Bigger berths carry more settlers; habitats land with ready-built
	// installations and seed the world toward the race's ideal.
	{ID: "cryoberth", Name: "Cryo Berth", Kind: KindColony, Parents: []string{"colony"}, Mass: 18, Cost: 16, Minerals: Minerals{10, 4, 10}, Req: Requirement{FieldBiotech, 3}, Cargo: 60},
	{ID: "arkhabitat", Name: "Ark Habitat", Kind: KindColony, Parents: []string{"cryoberth"}, Mass: 25, Cost: 30, Minerals: Minerals{16, 6, 16}, Req: Requirement{FieldBiotech, 8}, Cargo: 140},
	{ID: "worldseed", Name: "Worldseed Vault", Kind: KindColony, Parents: []string{"arkhabitat", "gaiaseeder"}, Mass: 35, Cost: 55, Minerals: Minerals{24, 10, 24}, Req: Requirement{FieldBiotech, 14}, Cargo: 300, Prefab: 10},
	{ID: "pioneer", Name: "Pioneer Habitat", Kind: KindColony, Parents: []string{"colony"}, Mass: 22, Cost: 22, Minerals: Minerals{14, 4, 10}, Req: Requirement{FieldBiotech, 4}, Cargo: 40, Prefab: 6},
	{ID: "gaiaseeder", Name: "Gaia Seeder", Kind: KindColony, Parents: []string{"pioneer"}, Mass: 28, Cost: 40, Minerals: Minerals{18, 8, 16}, Req: Requirement{FieldBiotech, 9}, Cargo: 80, Prefab: 12, Terraform: 8},

	// ---- Biotech: genetics (empire-wide, researched once) ----
	{ID: "genetailor", Name: "Gene Tailoring", Kind: KindGenetics, Cost: 0, Req: Requirement{FieldBiotech, 2}, GrowthPct: 15},
	{ID: "gestation", Name: "Rapid Gestation", Kind: KindGenetics, Parents: []string{"genetailor"}, Req: Requirement{FieldBiotech, 6}, GrowthPct: 20},
	{ID: "nurseries", Name: "Hive Nurseries", Kind: KindGenetics, Parents: []string{"gestation"}, Req: Requirement{FieldBiotech, 11}, GrowthPct: 30},
	{ID: "adaptive", Name: "Adaptive Physiology", Kind: KindGenetics, Parents: []string{"genetailor"}, Req: Requirement{FieldBiotech, 7}, TolBonus: 4},
	{ID: "panspecies", Name: "Panspecies Genome", Kind: KindGenetics, Parents: []string{"adaptive", "nurseries"}, Req: Requirement{FieldBiotech, 15}, TolBonus: 6, GrowthPct: 10},

	// ---- Biotech: bio-weapons ----
	// Fitted in weapon or general slots. Each turn a fleet sits over an
	// enemy colony, every part pushes the world Blight points away from the
	// owner's ideal (half while the world has planetary defenses).
	{ID: "spores", Name: "Spore Canister", Kind: KindBlight, Mass: 6, Cost: 12, Minerals: Minerals{3, 2, 4}, Req: Requirement{FieldBiotech, 5}, Blight: 1},
	{ID: "mycoblight", Name: "Mycoblight Dispenser", Kind: KindBlight, Parents: []string{"spores"}, Mass: 8, Cost: 24, Minerals: Minerals{5, 4, 8}, Req: Requirement{FieldBiotech, 9}, Blight: 2},
	{ID: "geneplague", Name: "Gene Plague Projector", Kind: KindBlight, Parents: []string{"mycoblight"}, Mass: 10, Cost: 45, Minerals: Minerals{8, 8, 14}, Req: Requirement{FieldBiotech, 13}, Blight: 4},

	// ---- Station-only parts ----
	// Stations don't move, so they carry big guns, thick plating and
	// projectors no ship could power. Mining parts on a station dig twice as
	// fast as on a ship.
	// drillrig, dockmodule, oresilo, repairbay ── drydock
	// battery ── heavybattery        fortress ── citadelplate
	// projector ── bulwark          deeparray ── tachyonnet
	{ID: "drillrig", Name: "Drill Rig", Kind: KindMining, StationOnly: true, Mass: 20, Cost: 12, Minerals: Minerals{10, 3, 5}, Req: Requirement{FieldConstruction, 0}, Mining: 10},
	{ID: "oresilo", Name: "Ore Silo", Kind: KindCargo, StationOnly: true, Mass: 10, Cost: 8, Minerals: Minerals{12, 0, 3}, Req: Requirement{FieldConstruction, 1}, Cargo: 200},
	{ID: "dockmodule", Name: "Dock Module", Kind: KindStation, Dock: true, StationOnly: true, Mass: 50, Cost: 40, Minerals: Minerals{25, 8, 15}, Req: Requirement{FieldConstruction, 5}},
	{ID: "repairbay", Name: "Repair Bay", Kind: KindStation, StationOnly: true, Mass: 30, Cost: 20, Minerals: Minerals{15, 5, 10}, Req: Requirement{FieldConstruction, 3}, Repair: 50},
	{ID: "drydock", Name: "Nanite Drydock", Kind: KindStation, StationOnly: true, Parents: []string{"repairbay"}, Mass: 40, Cost: 45, Minerals: Minerals{20, 10, 25}, Req: Requirement{FieldConstruction, 9}, Repair: 100},
	{ID: "battery", Name: "Orbital Battery", Kind: KindWeapon, Class: ClassKinetic, StationOnly: true, Mass: 12, Cost: 10, Minerals: Minerals{8, 4, 0}, Req: Requirement{FieldWeapons, 1}, Damage: 26, Range: 5},
	{ID: "heavybattery", Name: "Heavy Battery", Kind: KindWeapon, Class: ClassKinetic, StationOnly: true, Parents: []string{"battery"}, Mass: 20, Cost: 24, Minerals: Minerals{18, 8, 2}, Req: Requirement{FieldWeapons, 7}, Damage: 65, Range: 6},
	{ID: "fortress", Name: "Fortress Plating", Kind: KindArmor, StationOnly: true, Mass: 30, Cost: 10, Minerals: Minerals{20, 0, 0}, Req: Requirement{FieldConstruction, 2}, Armor: 250},
	{ID: "citadelplate", Name: "Citadel Plating", Kind: KindArmor, StationOnly: true, Parents: []string{"fortress"}, Mass: 40, Cost: 24, Minerals: Minerals{40, 4, 4}, Req: Requirement{FieldConstruction, 10}, Armor: 700},
	{ID: "projector", Name: "Shield Projector", Kind: KindShield, StationOnly: true, Mass: 4, Cost: 16, Minerals: Minerals{2, 2, 10}, Req: Requirement{FieldEnergy, 3}, Shield: 150, Regen: 20},
	{ID: "bulwark", Name: "Bulwark Projector", Kind: KindShield, StationOnly: true, Parents: []string{"projector"}, Mass: 6, Cost: 36, Minerals: Minerals{4, 4, 20}, Req: Requirement{FieldEnergy, 10}, Shield: 450, Regen: 20},
	{ID: "deeparray", Name: "Deep Space Array", Kind: KindScanner, StationOnly: true, Mass: 6, Cost: 10, Minerals: Minerals{3, 1, 4}, Req: Requirement{FieldElectronics, 2}, Scan: 150},
	{ID: "tachyonnet", Name: "Tachyon Net", Kind: KindScanner, StationOnly: true, Parents: []string{"deeparray"}, Mass: 8, Cost: 28, Minerals: Minerals{4, 2, 12}, Req: Requirement{FieldElectronics, 10}, Scan: 300, Targeting: 15},

	// ---- Race-unique components ----
	{ID: "harmonic", Name: "Harmonic Ward", Kind: KindShield, Race: "solari", Mass: 1, Cost: 6, Minerals: Minerals{1, 0, 3}, Req: Requirement{FieldEnergy, 0}, Shield: 30, Regen: 10},
	{ID: "tidecaller", Name: "Tidecaller Hold", Kind: KindCargo, Race: "thalassi", Mass: 5, Cost: 8, Minerals: Minerals{6, 0, 3}, Req: Requirement{FieldConstruction, 0}, Cargo: 90},
	{ID: "brood", Name: "Brood Chamber", Kind: KindColony, Race: "ossuan", Mass: 15, Cost: 12, Minerals: Minerals{8, 4, 8}, Req: Requirement{FieldBiotech, 0}, Cargo: 50},
	{ID: "forge", Name: "Forge Hammer", Kind: KindWeapon, Class: ClassKinetic, Race: "vhorr", Mass: 6, Cost: 7, Minerals: Minerals{6, 2, 0}, Req: Requirement{FieldWeapons, 0}, Damage: 16, Range: 2},
	{ID: "lattice", Name: "Lattice Eye", Kind: KindScanner, Race: "lyrran", Mass: 2, Cost: 6, Minerals: Minerals{1, 1, 2}, Req: Requirement{FieldElectronics, 0}, Scan: 90, Targeting: 10},
	{ID: "bedrock", Name: "Bedrock Plating", Kind: KindArmor, Race: "durmak", Mass: 10, Cost: 7, Minerals: Minerals{12, 0, 0}, Req: Requirement{FieldConstruction, 0}, Armor: 80},
	{ID: "veil", Name: "Veil Mantle", Kind: KindCloak, Race: "umbrani", Mass: 2, Cost: 8, Minerals: Minerals{0, 2, 3}, Req: Requirement{FieldElectronics, 0}, Stealth: 45},
	{ID: "skimmer", Name: "Void Skimmer", Kind: KindEngine, Race: "nykesh", Mass: 6, Cost: 9, Minerals: Minerals{4, 0, 2}, Req: Requirement{FieldPropulsion, 0}, IdealWarp: 6, MaxWarp: 8, BattleSpeed: 1, FuelEff: 90},
}

var hullByID = map[string]*Hull{}
var compByID = map[string]*Component{}

func init() {
	for i := range Hulls {
		hullByID[Hulls[i].ID] = &Hulls[i]
	}
	for i := range Components {
		c := &Components[i]
		if len(c.Parents) > 0 {
			c.UnlockCost = UnlockCost(c.Req.Level)
		}
		compByID[c.ID] = c
	}
}

func HullByID(id string) *Hull           { return hullByID[id] }
func ComponentByID(id string) *Component { return compByID[id] }

// SlotAccepts reports whether a component kind may be placed in a slot category.
// stationAccepts reports whether a part of this kind works on a station:
// stations can't cloak, carry colonists or spread blight.
func stationAccepts(kind string) bool {
	return kind != KindCloak && kind != KindColony && kind != KindBlight && kind != KindEngine
}

func SlotAccepts(slot, kind string) bool {
	switch slot {
	case SlotEngine:
		return kind == KindEngine
	case SlotWeapon:
		return kind == KindWeapon || kind == KindBlight
	case SlotCargo:
		return kind == KindCargo
	case SlotColony:
		return kind == KindColony || kind == KindCargo
	case SlotGeneral:
		return kind != KindEngine && kind != KindGenetics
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

// Archetype is a playable race, chosen when creating or joining a game.
// Each race has a fixed home environment, its own tolerance per axis, a trait
// and one unique component that no other race can build.
type Archetype struct {
	ID           string      `json:"id"`
	Name         string      `json:"name"`
	Description  string      `json:"description"`
	Trait        string      `json:"trait"`
	Ideal        [NumEnv]int `json:"ideal"`
	Tolerances   [NumEnv]int `json:"tolerances"`
	Growth       float64     `json:"growth"`
	ResourceMult float64     `json:"resourceMult"`
	MiningMult   float64     `json:"miningMult"`
	ResearchMult float64     `json:"researchMult"`
	// Stealth is added to every ship the race builds.
	Stealth int `json:"stealth,omitempty"`
	// DepleteMult stretches how long the race's mining takes to wear
	// deposits down (2 = deposits last twice as long).
	DepleteMult int    `json:"depleteMult,omitempty"`
	UniqueTech  string `json:"uniqueTech"` // component id
	// Signature starting design that uses the unique component.
	SigName  string   `json:"sigName"`
	SigHull  string   `json:"sigHull"`
	SigSlots []string `json:"sigSlots"`
	// Replaces names the standard starting design the signature design
	// supersedes; the race starts without it (and with the signature ship
	// in its starting fleet where that design is part of it).
	Replaces string `json:"replaces,omitempty"`
}

var Archetypes = []Archetype{
	{ID: "solari", Name: "Solari", Trait: "Balanced (+5% resources, +5% research)",
		Description: "Steady, adaptable settlers from a mild world. No weaknesses, and a little better at everything.",
		Ideal:       [NumEnv]int{50, 50, 50}, Tolerances: [NumEnv]int{25, 25, 25}, Growth: 0.07, ResourceMult: 1.05, MiningMult: 1, ResearchMult: 1.05,
		UniqueTech: "harmonic", SigName: "Warden", SigHull: "corvette", SigSlots: []string{"ion", "pulse", "pulse", "harmonic"}},
	{ID: "thalassi", Name: "Thalassi", Trait: "Adaptive",
		Description: "Amphibious traders who can live almost anywhere, but breed slowly.",
		Ideal:       [NumEnv]int{40, 60, 30}, Tolerances: [NumEnv]int{35, 32, 35}, Growth: 0.065, ResourceMult: 1, MiningMult: 1, ResearchMult: 1,
		UniqueTech: "tidecaller", SigName: "Tide Freighter", SigHull: "hauler", SigSlots: []string{"ion", "tidecaller", "fueltank"}, Replaces: "Freighter"},
	{ID: "ossuan", Name: "Ossuan Brood", Trait: "Prolific",
		Description: "A radiation-loving hive that multiplies explosively on a narrow band of worlds.",
		Ideal:       [NumEnv]int{60, 45, 78}, Tolerances: [NumEnv]int{21, 21, 19}, Growth: 0.08, ResourceMult: 1, MiningMult: 1, ResearchMult: 1,
		UniqueTech: "brood", SigName: "Brood Ship", SigHull: "settler", SigSlots: []string{"ion", "brood"}, Replaces: "Colony Ship"},
	{ID: "vhorr", Name: "Vhorr", Trait: "Industrious (+25% resources)",
		Description: "Heavy-boned smiths from a hot, high-gravity forge world.",
		Ideal:       [NumEnv]int{78, 82, 40}, Tolerances: [NumEnv]int{20, 16, 24}, Growth: 0.065, ResourceMult: 1.25, MiningMult: 1, ResearchMult: 1,
		UniqueTech: "forge", SigName: "Hammer", SigHull: "corvette", SigSlots: []string{"ion", "forge", "forge", "steel"}},
	{ID: "lyrran", Name: "Lyrran", Trait: "Scholarly (+60% research)",
		Description: "Delicate, long-lived thinkers from a cold, low-gravity moon.",
		Ideal:       [NumEnv]int{18, 25, 58}, Tolerances: [NumEnv]int{22, 22, 22}, Growth: 0.07, ResourceMult: 1, MiningMult: 1, ResearchMult: 1.6,
		UniqueTech: "lattice", SigName: "Watcher", SigHull: "skiff", SigSlots: []string{"ion", "lattice"}, Replaces: "Scout"},
	{ID: "durmak", Name: "Durmak", Trait: "Excavators (+40% mining, deposits last twice as long)",
		Description: "Burrowing lithovores who strip-mine worlds with unnerving efficiency.",
		Ideal:       [NumEnv]int{65, 72, 68}, Tolerances: [NumEnv]int{22, 20, 24}, Growth: 0.07, ResourceMult: 1, MiningMult: 1.4, ResearchMult: 1, DepleteMult: 2,
		UniqueTech: "bedrock", SigName: "Bulwark", SigHull: "corvette", SigSlots: []string{"ion", "pulse", "pulse", "bedrock"}},
	{ID: "nykesh", Name: "Ny'kesh", Trait: "Nomads (fast early engines)",
		Description: "Void-born wanderers whose ancestral drives outpace anything their rivals can build.",
		Ideal:       [NumEnv]int{30, 38, 72}, Tolerances: [NumEnv]int{26, 24, 22}, Growth: 0.07, ResourceMult: 1, MiningMult: 1, ResearchMult: 1,
		UniqueTech: "skimmer", SigName: "Skimmer Scout", SigHull: "skiff", SigSlots: []string{"skimmer", "optic"}, Replaces: "Scout"},
	{ID: "umbrani", Name: "Umbrani", Trait: "Shrouded (+20% stealth on every ship, +20% research)",
		Description: "Shadow-dwellers from a dim, temperate world, who learned long ago that the unseen survive. Their hulls drink light, and their scholars study what others cannot see.",
		Ideal:       [NumEnv]int{40, 48, 45}, Tolerances: [NumEnv]int{28, 27, 27}, Growth: 0.07, ResourceMult: 1, MiningMult: 1, ResearchMult: 1.2, Stealth: 20,
		UniqueTech: "veil", SigName: "Shade", SigHull: "corvette", SigSlots: []string{"ion", "pulse", "pulse", "veil"}},
}

// Races from the original release are mapped onto the current set so that
// games saved before races existed keep working and get a unique technology.
var legacyRaceIDs = map[string]string{
	"balanced": "solari", "adaptive": "thalassi", "prolific": "ossuan",
	"industrious": "vhorr", "scholarly": "lyrran", "excavators": "durmak",
}

// CanonicalRaceID resolves legacy race ids.
func CanonicalRaceID(id string) string {
	if n, ok := legacyRaceIDs[id]; ok {
		return n
	}
	return id
}

func ArchetypeByID(id string) *Archetype {
	id = CanonicalRaceID(id)
	for i := range Archetypes {
		if Archetypes[i].ID == id {
			return &Archetypes[i]
		}
	}
	return nil
}

var PlayerColors = []string{"#4fc3f7", "#ef5350", "#66bb6a", "#ffca28", "#ab47bc", "#ff7043", "#26c6da", "#ec407a"}
