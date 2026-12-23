package game

import "time"

// The view types are what a single player is allowed to see.

type PlayerSummary struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	Color      string `json:"color"`
	IsAI       bool   `json:"isAI"`
	IsHost     bool   `json:"isHost"`
	Archetype  string `json:"archetype"`
	Submitted  bool   `json:"submitted"`
	Eliminated bool   `json:"eliminated"`
	Score      int    `json:"score"`
	// AI players' strategy, e.g. "Warlord".
	AIStyle     string `json:"aiStyle,omitempty"`
	AIStyleDesc string `json:"aiStyleDesc,omitempty"`
}

type PlanetView struct {
	ID        int         `json:"id"`
	Name      string      `json:"name"`
	X         float64     `json:"x"`
	Y         float64     `json:"y"`
	Known     bool        `json:"known"`
	SeenTurn  int         `json:"seenTurn"`
	Owner     int         `json:"owner"`
	Pop       int         `json:"pop"`
	Env       [NumEnv]int `json:"env"`
	Hab       int         `json:"hab"`
	Conc      Minerals    `json:"conc"`
	Surface   Minerals    `json:"surface"`
	Mines     int         `json:"mines"`
	Factories int         `json:"factories"`
	Defenses  int         `json:"defenses"`
	Homeworld bool        `json:"homeworld,omitempty"`
	Asteroid  bool        `json:"asteroid,omitempty"`
	// Owned-planet details.
	MaxPop    int         `json:"maxPop,omitempty"`
	Resources int         `json:"resources,omitempty"`
	MineRate  Minerals    `json:"mineRate,omitempty"`
	InstCap   int         `json:"instCap,omitempty"`
	ScanRange float64     `json:"scanRange,omitempty"`
	Queue     []QueueItem `json:"queue,omitempty"`
}

type StackView struct {
	DesignID int    `json:"designId"`
	Name     string `json:"name"`
	Hull     string `json:"hull"`
	Count    int    `json:"count"`
	// Own stacks: battle damage on the lead ship, and one ship's armor.
	Damage    int `json:"damage,omitempty"` // total on the stack
	Wear      int `json:"wear,omitempty"`   // on every ship
	ShipArmor int `json:"shipArmor,omitempty"`
}

type FleetView struct {
	ID           int               `json:"id"`
	Owner        int               `json:"owner"`
	Name         string            `json:"name"`
	X            float64           `json:"x"`
	Y            float64           `json:"y"`
	Stacks       []StackView       `json:"stacks"`
	Ships        int               `json:"ships"`
	Mass         int               `json:"mass"`
	Own          bool              `json:"own"`
	Cargo        *Cargo            `json:"cargo,omitempty"`
	Fuel         *float64          `json:"fuel,omitempty"` // our fleets only; sent even when empty
	Stats        *FleetStats       `json:"stats,omitempty"`
	Waypoints    []Waypoint        `json:"waypoints,omitempty"`
	PlanetID     int               `json:"planetId"`
	Mining       bool              `json:"mining,omitempty"`
	MineSite     int               `json:"mineSite,omitempty"`
	Repeat       bool              `json:"repeat,omitempty"`
	Repair       int               `json:"repair,omitempty"`       // percent of a ship's armor repaired per turn here
	Scrap        *Minerals         `json:"scrap,omitempty"`        // what scrapping the fleet here would return
	ScrapPct     int               `json:"scrapPct,omitempty"`     // as a percent of the ships' mineral cost
	ScrapNote    string            `json:"scrapNote,omitempty"`    // why it can't be scrapped here
	Refit        *FleetRefit       `json:"refit,omitempty"`        // refit under way
	RefitOptions []ShipRefitOption `json:"refitOptions,omitempty"` // refits open here
	RefitNote    string            `json:"refitNote,omitempty"`    // why none are
	MineYield    *Minerals         `json:"mineYield,omitempty"`
	// Move is last turn's movement (x, y): heading and speed, never the
	// destination.
	Move *[2]float64 `json:"move,omitempty"`
	// Contact marks a fleet detected beyond scanner range: Ships is then the
	// low end of ShipsApprox, and its ships are unknown.
	Contact     bool   `json:"contact,omitempty"`
	ShipsApprox string `json:"shipsApprox,omitempty"`
	// A contact we scanned earlier and have tracked since: Stacks and Mass
	// are as of ScannedTurn. Resized means its rough size has changed since.
	ScannedTurn int  `json:"scannedTurn,omitempty"`
	Resized     bool `json:"resized,omitempty"`
}

type DesignView struct {
	Design
	Stats DesignStats `json:"stats"`
}

type SelfView struct {
	ID           int            `json:"id"`
	Name         string         `json:"name"`
	Race         Race           `json:"race"`
	RaceID       string         `json:"raceId"`
	Tolerance    [NumEnv]int    `json:"tolerance"`
	Growth       float64        `json:"growth"` // effective growth rate per turn
	Tech         [NumFields]int `json:"tech"`
	Progress     [NumFields]int `json:"progress"`
	NextCost     [NumFields]int `json:"nextCost"`
	Researching  int            `json:"researching"`
	ResearchPct  int            `json:"researchPct"`
	Project      string         `json:"project"`
	ProjectDone  int            `json:"projectDone"`
	Available    []string       `json:"available"`
	Researchable []string       `json:"researchable"`
	Designs      []DesignView   `json:"designs"`
	Messages     []string       `json:"messages"`
	Submitted    bool           `json:"submitted"`
	Eliminated   bool           `json:"eliminated"`
	Totals       EmpireTotals   `json:"totals"`
}

type EmpireTotals struct {
	Planets   int      `json:"planets"`
	Pop       int      `json:"pop"`
	Resources int      `json:"resources"`
	Research  int      `json:"research"`
	Upkeep    int      `json:"upkeep"` // station upkeep, taken from research
	Minerals  Minerals `json:"minerals"`
	Ships     int      `json:"ships"`
}

type Catalog struct {
	Hulls      []Hull               `json:"hulls"`
	Components []Component          `json:"components"`
	Installs   map[string]BuildCost `json:"installs"`
	Fields     [NumFields]string    `json:"fields"`
	Minerals   [NumMinerals]string  `json:"minerals"`
	EnvNames   [NumEnv]string       `json:"envNames"`
	Archetypes []Archetype          `json:"archetypes"`
	AIStyles   []AIStyleInfo        `json:"aiStyles"`
}

func GetCatalog() Catalog {
	return Catalog{Hulls: Hulls, Components: Components, Installs: InstallationCosts, Fields: FieldNames,
		Minerals: MineralNames, EnvNames: EnvNames, Archetypes: Archetypes, AIStyles: aiStyleInfos()}
}

type GameView struct {
	ID           string          `json:"id"`
	Name         string          `json:"name"`
	Status       string          `json:"status"`
	Turn         int             `json:"turn"`
	Width        float64         `json:"width"`
	Height       float64         `json:"height"`
	Settings     Settings        `json:"settings"`
	Winner       int             `json:"winner"`
	TurnDeadline *time.Time      `json:"turnDeadline,omitempty"`
	Players      []PlayerSummary `json:"players"`
	Me           *SelfView       `json:"me,omitempty"`
	Planets      []PlanetView    `json:"planets,omitempty"`
	Fleets       []FleetView     `json:"fleets,omitempty"`
	Battles      []BattleRecord  `json:"battles,omitempty"`
	Stations     []StationView   `json:"stations,omitempty"`
}

type StationView struct {
	ID       int       `json:"id"`
	Owner    int       `json:"owner"`
	Name     string    `json:"name"`
	PlanetID int       `json:"planetId"`
	X        float64   `json:"x"`
	Y        float64   `json:"y"`
	Own      bool      `json:"own"`
	Armor    int       `json:"armor"`
	MaxArmor int       `json:"maxArmor"`
	Mining   int       `json:"mining,omitempty"`
	Cap      int       `json:"cap,omitempty"`
	Scan     int       `json:"scan,omitempty"`
	Stock    *Minerals `json:"stock,omitempty"`
	Yield    *Minerals `json:"yield,omitempty"`
	Idle     string    `json:"idle,omitempty"`   // why an own station mines nothing
	Refuel   int       `json:"refuel,omitempty"` // percent of a tank it refuels a turn; 0 while shut down
	Dock     bool      `json:"dock,omitempty"`
	Hull     string    `json:"hull,omitempty"`
	Armed    bool      `json:"armed,omitempty"`
	// Own stations only.
	Stats    *DesignStats    `json:"stats,omitempty"`
	Upkeep   int             `json:"upkeep,omitempty"`
	Queue    []QueueItem     `json:"queue,omitempty"`
	Working  bool            `json:"working,omitempty"` // dock: refuelling and building
	DockRate int             `json:"dockRate,omitempty"`
	Design   *Design         `json:"design,omitempty"`
	Upgrade  *StationUpgrade `json:"upgrade,omitempty"`
	Options  []StationOption `json:"options,omitempty"`
	PaysFrom string          `json:"paysFrom,omitempty"`
}

func (g *Game) Summary() []PlayerSummary {
	out := make([]PlayerSummary, 0, len(g.Players))
	for _, p := range g.Players {
		ps := PlayerSummary{ID: p.ID, Name: p.Name, Color: p.Color, IsAI: p.IsAI, IsHost: p.IsHost,
			Archetype: CanonicalRaceID(p.Race.Archetype), Submitted: p.Submitted, Eliminated: p.Eliminated, Score: p.Score}
		if p.IsAI {
			per := aiPersonaFor(p)
			ps.AIStyle, ps.AIStyleDesc = per.Style, per.Description
		}
		out = append(out, ps)
	}
	return out
}

// ViewFor builds the fog-of-war filtered state for one player (nil = spectator/lobby).
func (g *Game) ViewFor(p *Player) GameView {
	v := GameView{ID: g.ID, Name: g.Name, Status: g.Status, Turn: g.Turn, Width: g.Width, Height: g.Height,
		Settings: g.Settings, Winner: g.Winner, Players: g.Summary()}
	v.Settings.Seed = 0
	if !g.TurnDeadline.IsZero() {
		t := g.TurnDeadline
		v.TurnDeadline = &t
	}
	if p == nil || g.Status == StatusLobby {
		return v
	}
	me := &SelfView{ID: p.ID, Name: p.Name, Race: p.Race, RaceID: CanonicalRaceID(p.Race.Archetype), Tolerance: p.EffectiveTolerance(), Growth: p.GrowthRate(), Tech: p.Tech,
		Progress: p.Progress, Researching: p.Researching, ResearchPct: p.ResearchPct,
		Messages: p.Messages, Submitted: p.Submitted, Eliminated: p.Eliminated}
	for i := 0; i < NumFields; i++ {
		me.NextCost[i] = ResearchCost(p.Tech[i])
	}
	me.Project = p.Project
	me.ProjectDone = p.ProjectProgress[p.Project]
	me.Available, me.Researchable = []string{}, []string{}
	for i := range Components {
		c := &Components[i]
		if p.CanUse(c) {
			me.Available = append(me.Available, c.ID)
		} else if p.CanResearch(c) {
			me.Researchable = append(me.Researchable, c.ID)
		}
	}
	for _, d := range p.Designs {
		me.Designs = append(me.Designs, DesignView{*d, d.Stats()})
	}
	v.Me = me

	for _, pl := range g.Planets {
		pv := PlanetView{ID: pl.ID, Name: pl.Name, X: pl.X, Y: pl.Y, Owner: -1, Asteroid: pl.Asteroid}
		if in := p.Intel[pl.ID]; in != nil {
			pv.Known = true
			pv.SeenTurn = in.Turn
			pv.Owner = in.Owner
			pv.Pop = in.Pop
			pv.Env = in.Env
			pv.Hab = p.Habitability(in.Env)
			pv.Conc = in.Conc
			pv.Surface = in.Surface
			pv.Mines, pv.Factories, pv.Defenses = in.Mines, in.Factories, in.Defenses
		}
		if pl.Asteroid {
			pv.Hab = 0
		}
		if pl.Owner == p.ID {
			pv.Known, pv.SeenTurn, pv.Owner = true, g.Turn, p.ID
			pv.Pop, pv.Env, pv.Hab = pl.Pop, pl.Env, p.Habitability(pl.Env)
			pv.Conc, pv.Surface = pl.Conc, pl.Surface
			pv.Mines, pv.Factories, pv.Defenses = pl.Mines, pl.Factories, pl.Defenses
			pv.Homeworld = pl.Homeworld
			pv.MaxPop = g.MaxPop(pl, p)
			pv.Resources = g.PlanetResources(pl)
			pv.MineRate = g.MineOutput(pl)
			pv.InstCap = g.InstallationCap(pl, p)
			pv.ScanRange = g.PlanetScanRange(pl)
			pv.Queue = pl.Queue
			me.Totals.Planets++
			me.Totals.Pop += pl.Pop
			me.Totals.Resources += pv.Resources
			me.Totals.Research += pv.Resources * p.ResearchPct / 100
			me.Totals.Minerals = me.Totals.Minerals.Add(pl.Surface)
		}
		v.Planets = append(v.Planets, pv)
	}

	// Battles this player took part in. Enemy designs show only their hull.
	for _, b := range g.Battles {
		took := false
		for _, o := range b.Players {
			if o == p.ID {
				took = true
			}
		}
		if !took {
			continue
		}
		bv := *b
		bv.Units = make([]BattleUnit, len(b.Units))
		for i, u := range b.Units {
			if u.Owner != p.ID && !u.Planet {
				u.Name = u.Hull
			}
			bv.Units[i] = u
		}
		v.Battles = append(v.Battles, bv)
	}

	sc := g.scanners(p)
	me.Totals.Upkeep = g.StationUpkeep(p.ID)
	for _, s := range g.Stations {
		pl := g.Planet(s.PlanetID)
		own := s.Owner == p.ID
		if pl == nil || (!own && !inRange(sc, pl.X, pl.Y)) {
			continue
		}
		sv := StationView{ID: s.ID, Owner: s.Owner, Name: s.Name, PlanetID: s.PlanetID, X: pl.X, Y: pl.Y, Own: own, Armor: s.Armor, MaxArmor: s.MaxArmor, Dock: s.Dock}
		if s.Design != nil {
			ds := s.Design.Stats()
			sv.Hull, sv.Armed = HullByID(s.Design.Hull).Name, ds.Damage > 0
			if own {
				sv.Stats, sv.Upkeep = &ds, ds.Upkeep
			}
		}
		if own && s.Dock {
			sv.Queue, sv.Working, sv.DockRate = s.Queue, g.dockServes(pl, s.Owner), DockRate
		}
		if own {
			stock, yield := s.Stock, g.StationYield(s)
			sv.Mining, sv.Cap, sv.Scan, sv.Stock, sv.Yield = s.Mining, s.Cap, s.Scan, &stock, &yield
			if yield.Total() == 0 {
				sv.Idle = g.stationIdleReason(s, pl)
			}
			if g.dockServes(pl, s.Owner) {
				sv.Refuel = 100
			} else if g.stationServes(pl, s.Owner) {
				sv.Refuel = StationRefuelPct
			}
			sv.Upgrade, sv.Design = s.Upgrade, s.Design
			sv.Options, sv.PaysFrom = g.StationOptions(s), g.stationFundsName(s)
		}
		v.Stations = append(v.Stations, sv)
	}
	for _, f := range g.Fleets {
		own := f.Owner == p.ID
		scanned, detected := g.fleetSeen(p, sc, f)
		if !detected {
			continue
		}
		owner := g.Players[f.Owner]
		fv := FleetView{ID: f.ID, Owner: f.Owner, X: f.X, Y: f.Y, Own: own, Ships: f.ShipCount(), PlanetID: -1}
		if f.Move != ([2]float64{}) {
			mv := f.Move
			fv.Move = &mv
		}
		if pl := g.PlanetAt(f.X, f.Y); pl != nil {
			fv.PlanetID = pl.ID
		}
		if !scanned {
			// Detected but not scanned: owner, rough size and heading only.
			fv.Contact = true
			fv.ShipsApprox, fv.Ships = ShipsEstimate(f.ShipCount())
			fv.Name = g.FleetLabel(f, p.ID)
			if mem := p.FleetIntel[f.ID]; mem != nil {
				fv.Stacks, fv.Mass, fv.ScannedTurn = mem.Stacks, mem.Mass, mem.Turn
				was, _ := ShipsEstimate(mem.Ships)
				fv.Resized = was != fv.ShipsApprox
			}
			v.Fleets = append(v.Fleets, fv)
			continue
		}
		fs := g.FleetStats(f)
		fv.Mass = fs.Mass
		if own {
			for _, s := range f.Stacks {
				sv := StackView{Count: s.Count}
				if d := owner.Design(s.DesignID); d != nil {
					sv.Hull = HullByID(d.Hull).Name
					sv.DesignID, sv.Name = d.ID, d.Name
					sv.Damage, sv.Wear, sv.ShipArmor = s.TotalDamage(), s.Wear, d.Stats().Armor
				}
				fv.Stacks = append(fv.Stacks, sv)
			}
		} else {
			fv.Stacks = g.foreignStacks(f)
		}
		if own {
			fv.Name = f.Name
			c := f.Cargo
			fv.Cargo = &c
			fuel := f.Fuel
			fv.Fuel = &fuel
			fv.Stats = &fs
			fv.Waypoints = f.Waypoints
			fv.Repeat = f.Repeat
			if fs.Damaged > 0 {
				fv.Repair = g.RepairRate(f.Owner, g.PlanetAt(f.X, f.Y))
			}
			fv.Refit = f.Refit
			if opts, err := g.ShipRefitOptions(f); err == nil {
				fv.RefitOptions = opts
			} else if f.Refit == nil {
				fv.RefitNote = err.Error()
			}
			// A fleet busy refitting can't be scrapped until the refit ends.
			if val, pct, err := g.ScrapValue(f); f.Refit == nil && err == nil {
				fv.Scrap, fv.ScrapPct = &val, pct
			} else if f.Refit == nil {
				fv.ScrapNote = err.Error()
			}
			if f.Mining {
				fv.Mining, fv.MineSite = true, f.MineSite
				y := g.MiningYield(f, g.Planet(f.MineSite))
				fv.MineYield = &y
			}
			me.Totals.Ships += fv.Ships
		} else {
			fv.Name = g.FleetLabel(f, p.ID)
		}
		v.Fleets = append(v.Fleets, fv)
	}
	return v
}

// foreignStacks is what scanning a foreign fleet shows: hulls and counts.
func (g *Game) foreignStacks(f *Fleet) []StackView {
	owner := g.Players[f.Owner]
	var out []StackView
	for _, s := range f.Stacks {
		sv := StackView{Count: s.Count}
		if d := owner.Design(s.DesignID); d != nil {
			sv.Hull = HullByID(d.Hull).Name
			sv.Name = sv.Hull
		}
		out = append(out, sv)
	}
	return out
}

// AIStyleInfo describes an AI strategy for players choosing one.
type AIStyleInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Race        string `json:"race"` // the race that plays it by default
}

func aiStyleInfos() []AIStyleInfo {
	var out []AIStyleInfo
	for _, a := range AIStyleList {
		out = append(out, AIStyleInfo{a.ID, a.Style, a.Description, a.Race})
	}
	return out
}
