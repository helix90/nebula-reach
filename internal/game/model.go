package game

import (
	"fmt"
	"math"
	"strings"
	"time"
)

const (
	StatusLobby    = "lobby"
	StatusActive   = "active"
	StatusFinished = "finished"
)

type Settings struct {
	Size       string `json:"size"` // small, medium, large
	MaxPlayers int    `json:"maxPlayers"`
	NumAI      int    `json:"numAI"`
	TurnHours  int    `json:"turnHours"` // 0 = no deadline
	Seed       int64  `json:"seed"`
	// AIStyles is the host's choice for each AI slot: "" for the race's own
	// style, "random", or a style id.
	AIStyles []string `json:"aiStyles,omitempty"`
}

type Game struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	Status        string     `json:"status"`
	Turn          int        `json:"turn"`
	Settings      Settings   `json:"settings"`
	Width         float64    `json:"width"`
	Height        float64    `json:"height"`
	Players       []*Player  `json:"players"`
	Planets       []*Planet  `json:"planets"`
	Fleets        []*Fleet   `json:"fleets"`
	NextFleetID   int        `json:"nextFleetId"`
	Winner        int        `json:"winner"`
	CreatedAt     time.Time  `json:"createdAt"`
	TurnDeadline  time.Time  `json:"turnDeadline"`
	Stations      []*Station `json:"stations,omitempty"`
	NextStationID int        `json:"nextStationId,omitempty"`
	// Version is the save format, for upgrading older games.
	Version int `json:"version,omitempty"`
	// Battles fought during the most recent turn generation.
	Battles []*BattleRecord `json:"battles,omitempty"`
	// unseen[fleet][player] marks cloaked fleets a player could not detect
	// at the start of this turn's movement (for ambushes; not saved).
	unseen map[int]map[int]bool
}

type Race struct {
	Name       string      `json:"name"`
	Archetype  string      `json:"archetype"`
	Ideal      [NumEnv]int `json:"ideal"`
	Tolerance  int         `json:"tolerance"` // legacy single tolerance
	Tolerances [NumEnv]int `json:"tolerances"`
	Growth     float64     `json:"growth"`
	ResMult    float64     `json:"resMult"`
	MineMult   float64     `json:"mineMult"`
	SciMult    float64     `json:"sciMult"`
}

// FleetIntel is a foreign fleet as last scanned.
type FleetIntel struct {
	Turn   int         `json:"turn"`
	Stacks []StackView `json:"stacks"`
	Ships  int         `json:"ships"`
	Mass   int         `json:"mass"`
	// Damage and HP as scanned, for the AI's strength estimates.
	Damage int `json:"damage,omitempty"`
	HP     int `json:"hp,omitempty"`
}

type PlanetIntel struct {
	Turn      int         `json:"turn"`
	Owner     int         `json:"owner"`
	Pop       int         `json:"pop"`
	Env       [NumEnv]int `json:"env"`
	Conc      Minerals    `json:"conc"`
	Surface   Minerals    `json:"surface"`
	Mines     int         `json:"mines"`
	Factories int         `json:"factories"`
	Defenses  int         `json:"defenses"`
}

type Player struct {
	ID          int            `json:"id"`
	Name        string         `json:"name"`
	Token       string         `json:"token"`
	Color       string         `json:"color"`
	IsAI        bool           `json:"isAI"`
	AIStyle     string         `json:"aiStyle,omitempty"` // AI strategy id; "" = the race's own
	IsHost      bool           `json:"isHost"`
	Race        Race           `json:"race"`
	Submitted   bool           `json:"submitted"`
	Eliminated  bool           `json:"eliminated"`
	Tech        [NumFields]int `json:"tech"`
	Progress    [NumFields]int `json:"progress"`
	Researching int            `json:"researching"`
	// Project is a branch component being researched; empty = none.
	Project         string               `json:"project,omitempty"`
	ProjectProgress map[string]int       `json:"projectProgress,omitempty"`
	Unlocked        map[string]bool      `json:"unlocked,omitempty"`
	ResearchPct     int                  `json:"researchPct"`
	Designs         []*Design            `json:"designs"`
	NextDesign      int                  `json:"nextDesign"`
	Messages        []string             `json:"messages"`
	Intel           map[int]*PlanetIntel `json:"intel"`
	// FleetIntel remembers what foreign fleets were made of when last
	// scanned, for as long as they stay detected.
	FleetIntel map[int]*FleetIntel `json:"fleetIntel,omitempty"`
	// Sighted holds the armed enemy fleets near our worlds at the end of the
	// last turn, so each approach is reported once.
	Sighted []int `json:"sighted,omitempty"`
	// Contacts are fleets already reported at detection range.
	Contacts []int `json:"contacts,omitempty"`
	Score    int   `json:"score"`
}

type QueueItem struct {
	Kind     string   `json:"kind"`
	DesignID int      `json:"designId,omitempty"`
	Count    int      `json:"count"`
	ResPaid  int      `json:"resPaid"`
	MinPaid  Minerals `json:"minPaid"`
}

type Planet struct {
	ID        int         `json:"id"`
	Name      string      `json:"name"`
	X         float64     `json:"x"`
	Y         float64     `json:"y"`
	Env       [NumEnv]int `json:"env"`
	Conc      Minerals    `json:"conc"`
	Surface   Minerals    `json:"surface"`
	Owner     int         `json:"owner"`
	Pop       int         `json:"pop"`
	Mines     int         `json:"mines"`
	Factories int         `json:"factories"`
	Defenses  int         `json:"defenses"`
	Homeworld bool        `json:"homeworld"`
	Queue     []QueueItem `json:"queue"`
	// Asteroid fields can't be colonized, only mined by ships.
	Asteroid bool `json:"asteroid,omitempty"`
	// Dug counts kT stripped from the crust by mining ships; concentration
	// drops as it builds up.
	Dug Minerals `json:"dug"`
	// HabWatch remembers the owner's habitability here and any warning
	// already given, so a colony in trouble is reported once.
	HabWatch *HabWatch `json:"habWatch,omitempty"`
	// Blighted is the last turn bio-weapons struck this world. BlightLeft is
	// how many points of that damage terraforming has yet to undo, out of
	// BlightTotal since the world was last fully repaired.
	Blighted    int `json:"blighted,omitempty"`
	BlightLeft  int `json:"blightLeft,omitempty"`
	BlightTotal int `json:"blightTotal,omitempty"`
}

// HabWatch is a colony's last seen habitability and strain: "" (fine),
// "over" (more people than the world supports) or "hostile" (can't live
// there at all).
type HabWatch struct {
	Owner  int    `json:"owner"`
	Hab    int    `json:"hab"`
	Strain string `json:"strain,omitempty"`
}

type Design struct {
	ID    int      `json:"id"`
	Name  string   `json:"name"`
	Hull  string   `json:"hull"`
	Slots []string `json:"slots"`
}

type Stack struct {
	DesignID int `json:"designId"`
	Count    int `json:"count"`
	// Battle damage, repaired at our worlds, docks and repair bays. Wear is
	// armor every ship in the stack has lost; Damage is the extra on the lead
	// ship. Together they are always less than one ship's armor.
	Wear   int `json:"wear,omitempty"`
	Damage int `json:"damage,omitempty"`
}

// TotalDamage is all the armor the stack has lost.
func (s Stack) TotalDamage() int { return s.Wear*s.Count + s.Damage }

type Cargo struct {
	Minerals  Minerals `json:"minerals"`
	Colonists int      `json:"colonists"` // in kT; 1 kT = 100 colonists
}

func (c Cargo) Total() int { return c.Minerals.Total() + c.Colonists }

const (
	TaskNone     = ""
	TaskColonize = "colonize"
	TaskUnload   = "unload"
	TaskMine     = "mine"
	TaskStation  = "station"
	TaskLoad     = "load"
	TaskLoadCol  = "loadcol"
)

type Waypoint struct {
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	PlanetID int     `json:"planetId"` // -1 for deep space
	Warp     int     `json:"warp"`
	Task     string  `json:"task"`
	// Mineral picks what a load task takes: 0 = all minerals, 1-3 = only
	// that mineral.
	Mineral int `json:"mineral,omitempty"`
	// FleetID makes the waypoint another fleet: the fleet chases it each
	// turn (X, Y follow it) until it is caught, destroyed or lost.
	FleetID int `json:"fleetId,omitempty"`
}

type Fleet struct {
	ID        int        `json:"id"`
	Owner     int        `json:"owner"`
	Name      string     `json:"name"`
	X         float64    `json:"x"`
	Y         float64    `json:"y"`
	Stacks    []Stack    `json:"stacks"`
	Cargo     Cargo      `json:"cargo"`
	Fuel      float64    `json:"fuel"`
	Waypoints []Waypoint `json:"waypoints"`
	// Mining fleets harvest MineSite each turn they hold position there.
	Mining   bool `json:"mining,omitempty"`
	MineSite int  `json:"mineSite,omitempty"`
	// Move is how far the fleet travelled last turn (x, y), which others
	// see as its heading and speed.
	Move [2]float64 `json:"move,omitempty"`
	// Repeat sends the fleet back round its waypoints once it finishes them.
	Repeat bool `json:"repeat,omitempty"`
	// Refit is a refit under way at an orbital dock; the fleet holds still.
	Refit *FleetRefit `json:"refit,omitempty"`
}

// ---- Design statistics ----

type DesignStats struct {
	Mass        int       `json:"mass"`
	Armor       int       `json:"armor"`
	Shield      int       `json:"shield"`
	Damage      int       `json:"damage"`
	IdealWarp   int       `json:"idealWarp"`
	MaxWarp     int       `json:"maxWarp"`
	Fuel        int       `json:"fuel"`
	Cargo       int       `json:"cargo"`
	Scan        int       `json:"scan"`
	CanColonize bool      `json:"canColonize"`
	Cost        BuildCost `json:"cost"`
	Engines     int       `json:"engines"`
	// Tactical combat values.
	Range     float64 `json:"range"`     // longest weapon range
	MinRange  float64 `json:"minRange"`  // shortest weapon range
	Speed     float64 `json:"speed"`     // battle movement per round
	Regen     int     `json:"regen"`     // shield points restored per round
	Targeting int     `json:"targeting"` // accuracy bonus percent
	// Fuel.
	FuelEff   int     `json:"fuelEff"`   // percent of baseline burn
	Ramscoop  bool    `json:"ramscoop"`  // every engine is a ramscoop
	FuelPerLY float64 `json:"fuelPerLY"` // at the efficient warp
	FuelRange float64 `json:"fuelRange"` // light-years on a full tank at the efficient warp (0 = unlimited)
	Tanker    bool    `json:"tanker"`    // can refuel other fleets
	Mining    int     `json:"mining"`    // kT per mineral per turn at 100% concentration
	Station   bool    `json:"station"`   // can deploy as a station
	Dock      bool    `json:"dock"`      // can deploy an orbital dock
	// Packed designs are stations under tow: slow, unarmed until deployed.
	Packed  bool `json:"packed,omitempty"`
	Upkeep  int  `json:"upkeep,omitempty"` // resources per turn once deployed
	Repair  int  `json:"repair,omitempty"` // repair bay: percent of a ship's armor fixed per turn
	Blight  int  `json:"blight"`           // bio-weapon environment points per turn
	Stealth int  `json:"stealth"`          // best cloak, before racial stealth
}

func (d *Design) Stats() DesignStats {
	var s DesignStats
	h := HullByID(d.Hull)
	if h == nil {
		return s
	}
	s.Mass = h.Mass
	s.Armor = h.Armor
	s.Fuel = h.Fuel
	s.Cargo = h.Cargo
	s.Tanker = h.Refuel
	s.Cost = BuildCost{h.Cost, h.Minerals}
	s.Packed, s.Station, s.Upkeep = h.Station, h.Station, h.Upkeep
	minIdeal, minMax := 0, 0
	bonus := 0.0
	allScoop := true
	for _, cid := range d.Slots {
		c := ComponentByID(cid)
		if c == nil {
			continue
		}
		s.Mass += c.Mass
		s.Cost.Resources += c.Cost
		s.Cost.Minerals = s.Cost.Minerals.Add(c.Minerals)
		switch c.Kind {
		case KindEngine:
			s.Engines++
			if minIdeal == 0 || c.IdealWarp < minIdeal {
				minIdeal = c.IdealWarp
			}
			if minMax == 0 || c.MaxWarp < minMax {
				minMax = c.MaxWarp
			}
			bonus += c.BattleSpeed
			if !c.Ramscoop {
				allScoop = false
				eff := c.FuelEff
				if eff == 0 {
					eff = 100
				}
				// A design burns fuel at the rate of its thirstiest engine.
				s.FuelEff = max(s.FuelEff, eff)
			}
		case KindWeapon:
			s.Damage += c.Damage
			if c.Range > s.Range {
				s.Range = c.Range
			}
			if s.MinRange == 0 || c.Range < s.MinRange {
				s.MinRange = c.Range
			}
		case KindComputer:
			s.Targeting += c.Targeting
		case KindShield:
			s.Shield += c.Shield
			s.Regen += c.Shield * c.Regen / 100
		case KindArmor:
			s.Armor += c.Armor
		case KindScanner:
			if c.Scan > s.Scan {
				s.Scan = c.Scan
			}
			s.Targeting += c.Targeting
		case KindFuel:
			s.Fuel += c.Fuel
			s.Tanker = s.Tanker || c.Refuel
		case KindCargo:
			s.Cargo += c.Cargo
		case KindMining:
			s.Mining += c.Mining
		case KindStation:
			s.Mining += c.Mining
			s.Station = s.Station || (!c.Dock && c.Repair == 0)
			s.Dock = s.Dock || c.Dock
			s.Repair = max(s.Repair, c.Repair)
		case KindColony:
			s.Cargo += c.Cargo
			s.CanColonize = true
		case KindBlight:
			s.Blight += c.Blight
		case KindCloak:
			s.Stealth = max(s.Stealth, c.Stealth)
		}
	}
	s.IdealWarp, s.MaxWarp = minIdeal, minMax
	if s.Packed {
		s.IdealWarp, s.MaxWarp = TowWarp, TowWarp
		s.Ramscoop = true
	} else if s.Engines > 0 && allScoop {
		s.Ramscoop = true
		s.FuelEff = 0
	} else if s.Engines > 0 {
		s.FuelPerLY = math.Round(FuelPerLY(s.Mass, s.IdealWarp, s.IdealWarp)*float64(s.FuelEff)) / 100
		if s.FuelPerLY > 0 {
			s.FuelRange = math.Round(float64(s.Fuel) / s.FuelPerLY)
		}
	}
	if s.Engines > 0 {
		// Faster drives and dedicated thrusters move quicker in battle; heavy
		// ships per engine are sluggish.
		sp := 0.5 + float64(minIdeal)/4 + bonus/float64(s.Engines)
		sp -= float64(s.Mass) / float64(s.Engines) / 250
		s.Speed = math.Round(math.Max(0.75, math.Min(5, sp))*4) / 4
	}
	// Every hull has a tiny passive sensor.
	if s.Scan == 0 {
		s.Scan = 15
	}
	return s
}

// ---- Lookups ----

func (g *Game) Player(id int) *Player {
	if id < 0 || id >= len(g.Players) {
		return nil
	}
	return g.Players[id]
}

func (g *Game) Planet(id int) *Planet {
	if id < 0 || id >= len(g.Planets) {
		return nil
	}
	return g.Planets[id]
}

func (g *Game) Fleet(id int) *Fleet {
	for _, f := range g.Fleets {
		if f.ID == id {
			return f
		}
	}
	return nil
}

func (p *Player) Design(id int) *Design {
	for _, d := range p.Designs {
		if d.ID == id {
			return d
		}
	}
	return nil
}

func (p *Player) HasTech(r Requirement) bool { return p.Tech[r.Field] >= r.Level }

// CanUse reports whether the player may build with a component: they need the
// research, and race-unique parts are reserved for their race.
func (p *Player) CanUse(c *Component) bool {
	if !p.HasTech(c.Req) || !p.raceAllows(c) {
		return false
	}
	return len(c.Parents) == 0 || p.Unlocked[c.ID]
}

// RaceStealth is the stealth the player's race adds to every ship.
// raceBalance7 lists the race values version 7 replaced: growth, resource
// and research multipliers before the rebalance.
var raceBalance7 = map[string][3]float64{
	"solari": {0.075, 1, 1}, "thalassi": {0.055, 1, 1}, "ossuan": {0.095, 1, 1},
	"lyrran": {0.065, 1, 1.6}, "durmak": {0.065, 1, 1}, "umbrani": {0.065, 1, 1.1},
}

// migrateRaceBalance moves stock races onto the version 7 values. Values a
// player's race no longer has at their old defaults are left alone.
func (g *Game) migrateRaceBalance() {
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-9 }
	for _, p := range g.Players {
		id := CanonicalRaceID(p.Race.Archetype)
		old, ok := raceBalance7[id]
		a := ArchetypeByID(id)
		if !ok || a == nil {
			continue
		}
		if near(p.Race.Growth, old[0]) {
			p.Race.Growth = a.Growth
		}
		if near(p.Race.ResMult, old[1]) {
			p.Race.ResMult = a.ResourceMult
		}
		if near(p.Race.SciMult, old[2]) {
			p.Race.SciMult = a.ResearchMult
		}
		if g.Status == StatusActive && !p.Eliminated {
			p.Message("New: the races have been rebalanced. Your " + a.Name + " are now " + a.Trait +
				fmt.Sprintf(", with %.1f%% population growth.", a.Growth*100))
		}
	}
}

// DepleteMult is how many times longer this race's mining takes to wear a
// deposit down.
func (p *Player) DepleteMult() int {
	if p != nil {
		if a := ArchetypeByID(p.Race.Archetype); a != nil && a.DepleteMult > 1 {
			return a.DepleteMult
		}
	}
	return 1
}

func (p *Player) RaceStealth() int {
	if a := ArchetypeByID(p.Race.Archetype); a != nil {
		return a.Stealth
	}
	return 0
}

func (p *Player) raceAllows(c *Component) bool {
	return c.Race == "" || c.Race == CanonicalRaceID(p.Race.Archetype)
}

// CanResearch reports whether a branch component may be chosen as a research
// project: it is not yet known, the field level is met and a parent is known.
func (p *Player) CanResearch(c *Component) bool {
	if len(c.Parents) == 0 || c.Obsolete || p.Unlocked[c.ID] || !p.raceAllows(c) || !p.HasTech(c.Req) {
		return false
	}
	for _, par := range c.Parents {
		if pc := ComponentByID(par); pc != nil && p.CanUse(pc) {
			return true
		}
	}
	return false
}

// Migrate upgrades saved state from older versions of the game.
// Migrate upgrades games saved by older versions. It reports whether the game
// changed and should be saved.
func (g *Game) Migrate() bool {
	changed := false
	for _, p := range g.Players {
		if p.Unlocked == nil {
			// Saves from before the tech tree keep everything they could build.
			p.Unlocked = map[string]bool{}
			for _, c := range Components {
				if p.HasTech(c.Req) {
					p.Unlocked[c.ID] = true
				}
			}
		}
		if p.ProjectProgress == nil {
			p.ProjectProgress = map[string]int{}
		}
	}
	if g.addMissingAsteroids() {
		changed = true
	}
	if g.Version < 2 {
		// Mining stations arrived in version 2.
		if g.Status == StatusActive {
			for _, p := range g.Players {
				if !p.IsAI && p.designByName("Station Ship") == nil {
					p.addDesign("Station Ship", "miningbarge", "ion", "stationkit", "mininglaser", "cargopod")
				}
				if !p.Eliminated {
					p.Message("New: mining stations. A Station Ship can deploy a permanent mining station at an asteroid, an unclaimed world or one of our own planets.")
				}
			}
		}
	}
	if g.Version < 3 {
		// Version 3 replaced station kits with station hulls.
		if g.Status == StatusActive {
			for _, p := range g.Players {
				if !p.IsAI && p.designByName("Mining Outpost") == nil {
					p.addDesign("Mining Outpost", "outpost", "", "drillrig", "mininglaser")
				}
				if !p.Eliminated {
					p.Message("New: space stations. Design one on a station hull (Outpost, Platform, Starbase, Citadel) with station-only parts such as Orbital Batteries, Fortress Plating and Dock Modules. Build it packed at a planet, tow it to a planet or asteroid field and give it the Build station order. Stations fight in every battle at their planet and can be refitted to newer designs. Our existing stations have been converted.")
				}
			}
		}
	}
	if g.Version < 4 && g.Status == StatusActive {
		// Version 4 gave homeworlds core deposits.
		for _, pl := range g.Planets {
			for i := range pl.Conc {
				if pl.Homeworld && pl.Conc[i] < HomeworldMinConc {
					pl.Conc[i] = HomeworldMinConc
				}
			}
		}
		for _, p := range g.Players {
			if !p.Eliminated {
				p.Message(fmt.Sprintf("New: homeworld core deposits. Mining can no longer drive a homeworld's mineral concentrations below %d. Research now costs more at higher levels.", HomeworldMinConc))
			}
		}
	}
	if g.Version < 5 && g.Status == StatusActive {
		// Version 5 halved every race's population growth.
		for _, p := range g.Players {
			p.Race.Growth /= 2
			if !p.Eliminated {
				p.Message("Population now grows half as fast: a homeworld takes about 75 turns, not 40, to fill.")
			}
		}
	}
	if g.Version < 6 {
		// Version 6 raised the Scholarly research bonus from +30% to +60%.
		for _, p := range g.Players {
			if p.Race.Archetype == "lyrran" && p.Race.SciMult == 1.3 {
				p.Race.SciMult = 1.6
				if g.Status == StatusActive && !p.Eliminated {
					p.Message("New: the Lyrran Scholarly trait now gives +60% research, up from +30%.")
				}
			}
		}
	}
	if g.Version < 7 {
		g.migrateRaceBalance()
	}
	if g.Version < 8 {
		// The Ossuan Brood now start with a Brood Ship; their growth came
		// down from 8.5% to 8% to pay for it. Only stock values move.
		for _, p := range g.Players {
			if CanonicalRaceID(p.Race.Archetype) == "ossuan" && math.Abs(p.Race.Growth-0.085) < 1e-9 {
				p.Race.Growth = 0.08
				if g.Status == StatusActive && !p.Eliminated {
					p.Message("Balance change: the Ossuan Brood's population growth is now 8% (was 8.5%).")
				}
			}
		}
	}
	if g.convertStations() {
		changed = true
	}
	if g.Version < CurrentVersion {
		g.Version = CurrentVersion
		changed = true
	}
	return changed
}

// PlanetAt returns the planet at the fleet's exact location, if any.
func (g *Game) PlanetAt(x, y float64) *Planet {
	for _, p := range g.Planets {
		if math.Abs(p.X-x) < 0.01 && math.Abs(p.Y-y) < 0.01 {
			return p
		}
	}
	return nil
}

func dist(x1, y1, x2, y2 float64) float64 {
	return math.Hypot(x2-x1, y2-y1)
}

// ---- Habitability & economy ----

// EffectiveTolerance is the half-width of the habitable band on each
// environment axis. It grows with Biotech research.
func (p *Player) EffectiveTolerance() [NumEnv]int {
	var t [NumEnv]int
	for i := range t {
		base := p.Race.Tolerances[i]
		if base <= 0 {
			base = p.Race.Tolerance
		}
		t[i] = base + p.Tech[FieldBiotech] + p.geneticsBonus().TolBonus
	}
	return t
}

// geneticsBonus totals the genetics upgrades a player has researched.
func (p *Player) geneticsBonus() Component {
	var b Component
	for i := range Components {
		c := &Components[i]
		if c.Kind == KindGenetics && p.CanUse(c) {
			b.GrowthPct += c.GrowthPct
			b.TolBonus += c.TolBonus
		}
	}
	return b
}

// GrowthRate is the player's population growth rate per turn, after
// genetics upgrades.
func (p *Player) GrowthRate() float64 {
	return p.Race.Growth * (1 + float64(p.geneticsBonus().GrowthPct)/100)
}

// Habitability returns a value from -100 to 100 for how well a player's race
// can live in the given environment.
func (p *Player) Habitability(env [NumEnv]int) int {
	tols := p.EffectiveTolerance()
	worst := 1.0
	penalty := 0.0
	for i := 0; i < NumEnv; i++ {
		tol := float64(max(1, tols[i]))
		d := math.Abs(float64(env[i] - p.Race.Ideal[i]))
		if d > tol {
			penalty += (d - tol) / tol
			continue
		}
		v := 1 - (d/tol)*0.8
		if v < worst {
			worst = v
		}
	}
	if penalty > 0 {
		h := -int(math.Ceil(penalty * 50))
		if h < -100 {
			h = -100
		}
		return h
	}
	return int(math.Round(worst * 100))
}

const BasePlanetCapacity = 1_000_000

func (g *Game) MaxPop(pl *Planet, owner *Player) int {
	h := owner.Habitability(pl.Env)
	if h <= 0 {
		return 0
	}
	cap := BasePlanetCapacity * h / 100
	if pl.Homeworld && cap < BasePlanetCapacity/2 {
		cap = BasePlanetCapacity / 2
	}
	return cap
}

func operable(pop int) int { return pop / 1000 }

// PlanetResources returns the number of resources a planet produces per turn.
func (g *Game) PlanetResources(pl *Planet) int {
	owner := g.Player(pl.Owner)
	if owner == nil {
		return 0
	}
	workers := pl.Pop / 1000
	fac := pl.Factories
	if op := operable(pl.Pop); fac > op {
		fac = op
	}
	energyBonus := 1 + 0.03*float64(owner.Tech[FieldEnergy])
	return int(float64(workers+fac) * owner.Race.ResMult * energyBonus)
}

// MineOutput returns the minerals extracted per turn.
func (g *Game) MineOutput(pl *Planet) Minerals {
	var out Minerals
	owner := g.Player(pl.Owner)
	if owner == nil {
		return out
	}
	mines := pl.Mines
	if op := operable(pl.Pop); mines > op {
		mines = op
	}
	for i := range out {
		out[i] = int(float64(mines*pl.Conc[i]) / 50 * owner.Race.MineMult)
	}
	return out
}

func (g *Game) InstallationCap(pl *Planet, owner *Player) int {
	return g.MaxPop(pl, owner) / 1000
}

func (g *Game) PlanetScanRange(pl *Planet) float64 {
	owner := g.Player(pl.Owner)
	if owner == nil {
		return 0
	}
	return 40 + 12*float64(owner.Tech[FieldElectronics])
}

// ---- Fleet helpers ----

type FleetStats struct {
	Ships       int     `json:"ships"`
	Mass        int     `json:"mass"`
	MaxWarp     int     `json:"maxWarp"`
	IdealWarp   int     `json:"idealWarp"`
	FuelCap     int     `json:"fuelCap"`
	CargoCap    int     `json:"cargoCap"`
	Scan        int     `json:"scan"`
	Damage      int     `json:"damage"`
	Armor       int     `json:"armor"`
	Shield      int     `json:"shield"`
	CanColonize bool    `json:"canColonize"`
	Range       float64 `json:"range"`
	Speed       float64 `json:"speed"`
	// FuelUse is fuel burned per light-year at each warp (index = warp).
	FuelUse  [11]float64 `json:"fuelUse"`
	Ramscoop bool        `json:"ramscoop"`
	Tanker   bool        `json:"tanker"`  // has ships that can refuel other fleets
	Mining   int         `json:"mining"`  // mining rate (kT per mineral per turn at 100%)
	Station  bool        `json:"station"` // carries a station kit
	Dock     bool        `json:"dock"`    // carries an orbital dock kit
	Packed   bool        `json:"packed"`  // carries a packed station
	// Damaged is battle damage not yet repaired; Armor already excludes it.
	Damaged int `json:"damaged"`
	Blight  int `json:"blight"`
	// Stealth is the fleet's stealth percentage (its least stealthy ship,
	// racial stealth included) before the viewer's Electronics.
	Stealth int `json:"stealth"`
}

func (g *Game) FleetStats(f *Fleet) FleetStats {
	var fs FleetStats
	owner := g.Player(f.Owner)
	if owner == nil {
		return fs
	}
	for _, s := range f.Stacks {
		d := owner.Design(s.DesignID)
		if d == nil || s.Count <= 0 {
			continue
		}
		ds := d.Stats()
		fs.Ships += s.Count
		fs.Mass += ds.Mass * s.Count
		fs.FuelCap += ds.Fuel * s.Count
		if !ds.Packed {
			fs.Mining += ds.Mining * s.Count
		}
		fs.Blight += ds.Blight * s.Count
		st := min(MaxStealth, ds.Stealth+owner.RaceStealth())
		if fs.Ships == s.Count || st < fs.Stealth {
			fs.Stealth = st
		}
		fs.Station = fs.Station || ds.Station
		fs.Dock = fs.Dock || ds.Dock
		fs.Packed = fs.Packed || ds.Packed
		fs.Tanker = fs.Tanker || ds.Tanker
		fs.CargoCap += ds.Cargo * s.Count
		fs.Armor += ds.Armor*s.Count - s.TotalDamage()
		fs.Damaged += s.TotalDamage()
		if !ds.Packed {
			// Packed stations can't fire or raise shields until deployed.
			fs.Damage += ds.Damage * s.Count
			fs.Shield += ds.Shield * s.Count
		}
		if ds.Scan > fs.Scan {
			fs.Scan = ds.Scan
		}
		if ds.CanColonize {
			fs.CanColonize = true
		}
		fs.Range = math.Max(fs.Range, ds.Range)
		if fs.Speed == 0 || ds.Speed < fs.Speed {
			fs.Speed = ds.Speed
		}
		if fs.MaxWarp == 0 || ds.MaxWarp < fs.MaxWarp {
			fs.MaxWarp = ds.MaxWarp
		}
		if fs.IdealWarp == 0 || ds.IdealWarp < fs.IdealWarp {
			fs.IdealWarp = ds.IdealWarp
		}
	}
	fs.Mass += f.Cargo.Total()
	if owner.Tech[FieldElectronics] > 0 && fs.Scan > 15 {
		fs.Scan += owner.Tech[FieldElectronics] * 3
	}
	fs.Ramscoop = fs.Ships > 0
	for w := 0; w <= 10; w++ {
		fs.FuelUse[w] = g.fleetFuel(f, owner, w, fs.IdealWarp)
	}
	for _, s := range f.Stacks {
		if d := owner.Design(s.DesignID); d != nil && s.Count > 0 && !d.Stats().Ramscoop {
			fs.Ramscoop = false
		}
	}
	return fs
}

// fleetFuel returns the fuel a fleet burns per light-year at a given warp.
// Ramscoop ships burn nothing; cargo is hauled by the fuel-burning ships.
func (g *Game) fleetFuel(f *Fleet, owner *Player, warp, ideal int) float64 {
	total, mass, effMass := 0.0, 0, 0
	for _, s := range f.Stacks {
		d := owner.Design(s.DesignID)
		if d == nil || s.Count <= 0 {
			continue
		}
		ds := d.Stats()
		if ds.Ramscoop || ds.Engines == 0 {
			continue
		}
		m := ds.Mass * s.Count
		// Each ship burns according to its own drive's efficient warp.
		total += FuelPerLY(m, warp, ds.IdealWarp) * float64(ds.FuelEff) / 100
		mass += m
		effMass += m * ds.FuelEff
	}
	if mass > 0 && f.Cargo.Total() > 0 {
		total += FuelPerLY(f.Cargo.Total(), warp, ideal) * float64(effMass) / float64(mass) / 100
	}
	return math.Round(total*1000) / 1000
}

// FuelPerLY returns the fuel used per light-year at the given warp.
func FuelPerLY(mass, warp, ideal int) float64 {
	if warp <= 1 {
		return 0
	}
	mult := 0.5 * float64(warp) / float64(max(ideal, 1))
	if warp > ideal {
		over := float64(warp - ideal)
		mult = 1 + over*over*1.5
	}
	return float64(mass) / 100 * mult
}

func (f *Fleet) removeEmptyStacks() {
	out := f.Stacks[:0]
	for _, s := range f.Stacks {
		if s.Count > 0 {
			out = append(out, s)
		}
	}
	f.Stacks = out
}

func (f *Fleet) ShipCount() int {
	n := 0
	for _, s := range f.Stacks {
		n += s.Count
	}
	return n
}

func (g *Game) newFleet(owner int, name string, x, y float64) *Fleet {
	g.NextFleetID++
	f := &Fleet{ID: g.NextFleetID, Owner: owner, Name: name, X: x, Y: y}
	g.Fleets = append(g.Fleets, f)
	return f
}

func (g *Game) removeDeadFleets() {
	out := g.Fleets[:0]
	for _, f := range g.Fleets {
		f.removeEmptyStacks()
		if len(f.Stacks) > 0 {
			out = append(out, f)
		}
	}
	g.Fleets = out
}

// FleetLabel is how a fleet is named to a player: its own name for the
// owner, and a unique designation such as "Vorr Collective fleet #12" for
// everyone else.
func (g *Game) FleetLabel(f *Fleet, viewer int) string {
	if f.Owner == viewer {
		return f.Name
	}
	if o := g.Player(f.Owner); o != nil {
		return fmt.Sprintf("%s fleet #%d", o.Name, f.ID)
	}
	return fmt.Sprintf("fleet #%d", f.ID)
}

// fleetLabels lists fleets by the names a viewer knows them by.
func (g *Game) fleetLabels(fleets []*Fleet, viewer int) string {
	var names []string
	for i, f := range fleets {
		if i == 3 && len(fleets) > 4 {
			names = append(names, fmt.Sprintf("%d more fleets", len(fleets)-3))
			break
		}
		names = append(names, g.FleetLabel(f, viewer))
	}
	return strings.Join(names, ", ")
}

func (p *Player) Message(format string) {
	p.Messages = append(p.Messages, format)
}

// MiningYield is what a mining fleet extracts from a body in one turn, before
// cargo space limits.
func (g *Game) MiningYield(f *Fleet, pl *Planet) Minerals {
	var out Minerals
	owner := g.Player(f.Owner)
	if owner == nil || pl == nil {
		return out
	}
	rate := g.FleetStats(f).Mining
	for i := range out {
		out[i] = int(float64(rate*pl.Conc[i]) / 100 * owner.Race.MineMult)
	}
	return out
}

// CurrentVersion is the save format written by this build.
const CurrentVersion = 8

// HomeworldMinConc is the floor under a homeworld's mineral concentrations:
// its core deposits never run dry, however hard it is mined.
const HomeworldMinConc = 30

// MinConc is the lowest a planet's mineral concentration can be mined down to.
func (pl *Planet) MinConc() int {
	if pl.Homeworld {
		return HomeworldMinConc
	}
	return 1
}

// Station is a permanent mining station orbiting a planet or asteroid field.
type Station struct {
	ID       int      `json:"id"`
	Owner    int      `json:"owner"`
	Name     string   `json:"name"`
	PlanetID int      `json:"planetId"`
	Mining   int      `json:"mining"` // kT per mineral per turn at 100% concentration
	Cap      int      `json:"cap"`    // storage at remote sites
	Stock    Minerals `json:"stock"`
	Armor    int      `json:"armor"`
	MaxArmor int      `json:"maxArmor"`
	Scan     int      `json:"scan"`
	Built    int      `json:"built"`
	// Upgrades installed, and the one being installed.
	// An orbital dock refuels our fleets and builds ships from its storage.
	Dock    bool            `json:"dock,omitempty"`
	Queue   []QueueItem     `json:"queue,omitempty"`
	Upgrade *StationUpgrade `json:"upgrade,omitempty"`
	// Design is the station design it was deployed or last refitted to.
	Design *Design `json:"design,omitempty"`
}

// StationUpgrade is an upgrade being installed on a station.
type StationUpgrade struct {
	Kind      string  `json:"kind"` // "refit"
	Name      string  `json:"name"`
	TurnsLeft int     `json:"turnsLeft"`
	Design    *Design `json:"design,omitempty"` // the design being refitted to
}

// StationAt returns the station orbiting a planet, if any.
func (g *Game) StationAt(planetID int) *Station {
	for _, s := range g.Stations {
		if s.PlanetID == planetID {
			return s
		}
	}
	return nil
}

// StationYield is what a station extracts in one turn. Stations stop working
// while another empire holds the world they orbit.
func (g *Game) StationYield(s *Station) Minerals {
	var out Minerals
	pl, owner := g.Planet(s.PlanetID), g.Player(s.Owner)
	if pl == nil || owner == nil || (pl.Owner >= 0 && pl.Owner != s.Owner) {
		return out
	}
	for i := range out {
		out[i] = int(float64(s.Mining*pl.Conc[i]) / 100 * owner.Race.MineMult)
	}
	return out
}

// ---- Station refits ----

// StationOption describes a refit open to a station.
type StationOption struct {
	Kind     string   `json:"kind"`
	DesignID int      `json:"designId,omitempty"`
	Name     string   `json:"name"`
	Effect   string   `json:"effect"`
	Cost     Minerals `json:"cost"`
	Turns    int      `json:"turns"`
	OK       bool     `json:"ok"`
	Reason   string   `json:"reason,omitempty"`
}

// Covers reports whether m holds at least c of every mineral.
func (m Minerals) Covers(c Minerals) bool {
	for i := range m {
		if m[i] < c[i] {
			return false
		}
	}
	return true
}

// stationFunds is what pays for upgrades: the planet's surface at our own
// worlds, the station's storage elsewhere.
func (g *Game) stationFunds(s *Station) Minerals {
	if pl := g.Planet(s.PlanetID); pl != nil && pl.Owner == s.Owner {
		return pl.Surface
	}
	return s.Stock
}

func (g *Game) stationFundsName(s *Station) string {
	if pl := g.Planet(s.PlanetID); pl != nil && pl.Owner == s.Owner {
		return "on " + pl.Name
	}
	return "in station storage"
}
