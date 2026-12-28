package game

import (
	"fmt"
	"math"
	"sort"
)

// runAI issues orders for a computer-controlled player.
func (g *Game) runAI(p *Player) {
	g.aiResearch(p)
	g.aiDesigns(p)
	g.aiRefits(p)
	g.aiScrap(p)
	g.aiProduction(p)
	g.aiFleets(p)
	g.aiTankers(p)
	g.aiMiners(p)
	g.aiStationUpgrades(p)
	p.Submitted = true
}

func (g *Game) aiResearch(p *Player) {
	// Weighted round-robin by the persona's priorities.
	per := aiPersonaFor(p)
	best, bestV := -1, math.MaxFloat64
	for i := 0; i < NumFields; i++ {
		v := float64(p.Tech[i]+1) / per.Research[i]
		if p.Tech[i] < MaxTechLevel && v < bestV {
			best, bestV = i, v
		}
	}
	if best < 0 {
		p.ResearchPct = 0 // nothing left to learn
		return
	}
	p.Researching = best
	p.ResearchPct = per.ResearchPct
	if g.Turn < 25 {
		p.ResearchPct /= 2 // grow the economy first
	}
	// An empire under attack puts everything into its fleet and defenses.
	if len(g.aiThreats(p, g.aiVisibleEnemies(p))) > 0 {
		p.ResearchPct = min(p.ResearchPct, 10)
	}
	g.aiProject(p)
}

// Each AI follows a weapons doctrine so empires develop different fleets.
var aiDoctrines = [][]string{
	{"heavylaser", "plasma", "nova", "reactive", "bastion", "vector", "gimbal"}, // brawler
	{"beamlaser", "lance", "graviton", "ceramite", "nanoweave", "fusion"},       // sniper
	{"seeker", "siege", "swarm", "hellfire", "reflex", "flux", "battlecomp"},    // missileer
}

// Every doctrine also develops the first ramscoop for long-range scouting,
// and the mining drills that station refits need.
func init() {
	for i := range aiDoctrines {
		aiDoctrines[i] = append(aiDoctrines[i], "ionscoop", "stripminer", "coredrill", "gravharvester")
	}
}

var aiKindPriority = map[string]float64{KindWeapon: 3, KindArmor: 2.5, KindShield: 2, KindEngine: 1.8,
	KindComputer: 1.2, KindScanner: 0.8, KindCargo: 0.3, KindColony: 1.2, KindFuel: 0.1, KindGenetics: 2.2, KindBlight: 0.8, KindStation: 1, KindCloak: 0.6}

// aiProject picks a branch technology to develop when nothing is underway.
func (g *Game) aiProject(p *Player) {
	if c := ComponentByID(p.Project); c != nil && p.CanResearch(c) {
		return
	}
	p.Project = ""
	doctrine := map[string]bool{}
	for _, id := range aiDoctrines[aiPersonaFor(p).Doctrine] {
		doctrine[id] = true
	}
	bestV := 0.0
	for i := range Components {
		c := &Components[i]
		if !p.CanResearch(c) {
			continue
		}
		v := aiKindPriority[c.Kind] + float64(c.Req.Level)*0.1
		if doctrine[c.ID] {
			v += 3
		}
		if v > bestV {
			bestV, p.Project = v, c.ID
		}
	}
}

func weaponScore(c *Component) float64 {
	acc := 1.0
	if c.Class == ClassMissile {
		acc = float64(c.Accuracy) / 100
	}
	return float64(c.Damage) * acc * (1 + 0.15*c.Range)
}

func (g *Game) bestComponent(p *Player, kind string, better func(a, b *Component) bool) string {
	var best *Component
	for i := range Components {
		c := &Components[i]
		if c.Kind == kind && p.CanUse(c) && !c.StationOnly && !c.Obsolete && (best == nil || better(c, best)) {
			best = c
		}
	}
	if best == nil {
		return ""
	}
	return best.ID
}

func (g *Game) aiDesigns(p *Player) {
	engine := g.bestComponent(p, KindEngine, func(a, b *Component) bool {
		return float64(a.IdealWarp)+a.BattleSpeed > float64(b.IdealWarp)+b.BattleSpeed
	})
	doctrine := map[string]bool{}
	for _, id := range aiDoctrines[aiPersonaFor(p).Doctrine] {
		doctrine[id] = true
	}
	score := func(c *Component) float64 {
		v := weaponScore(c)
		if doctrine[c.ID] {
			v *= 1.6
		}
		return v
	}
	weapon := g.bestComponent(p, KindWeapon, func(a, b *Component) bool { return score(a) > score(b) })
	armor := g.bestComponent(p, KindArmor, func(a, b *Component) bool { return a.Armor > b.Armor })
	shield := g.bestComponent(p, KindShield, func(a, b *Component) bool {
		return float64(a.Shield)*(1+float64(a.Regen)/50) > float64(b.Shield)*(1+float64(b.Regen)/50)
	})
	// Best warship hull available; light-hull personas build one size down
	// so they can field more ships.
	var hulls []*Hull
	for i := range Hulls {
		h := &Hulls[i]
		n := 0
		for _, s := range h.Slots {
			if s == SlotWeapon {
				n++
			}
		}
		if n > 0 && p.HasTech(h.Req) && !h.Station {
			hulls = append(hulls, h)
		}
	}
	sort.Slice(hulls, func(i, j int) bool { return hulls[i].Armor < hulls[j].Armor })
	hull := hulls[len(hulls)-1]
	if aiPersonaFor(p).LightHulls && len(hulls) > 2 {
		hull = hulls[len(hulls)-2]
	}
	slots := make([]string, len(hull.Slots))
	gen := 0
	// Aggressive styles give up one armor slot for a bio-weapon, so the
	// worlds they besiege wither.
	blight, generals := "", 0
	for _, s := range hull.Slots {
		if s == SlotGeneral {
			generals++
		}
	}
	if id := aiPersonaFor(p).ID; (id == "warlord" || id == "raider") && generals >= 2 {
		blight = g.bestComponent(p, KindBlight, func(a, b *Component) bool { return a.Blight > b.Blight })
	}
	// Stealthy races, and raiders who strike unseen, give one general
	// slot to their best cloak.
	cloak := ""
	if id := aiPersonaFor(p).ID; p.RaceStealth() > 0 || id == "raider" || id == "infiltrator" {
		cloak = g.bestComponent(p, KindCloak, func(a, b *Component) bool { return a.Stealth > b.Stealth })
	}
	for i, s := range hull.Slots {
		switch s {
		case SlotEngine:
			slots[i] = engine
		case SlotWeapon:
			slots[i] = weapon
		case SlotGeneral:
			if cloak != "" && gen == 0 {
				slots[i] = cloak
			} else if blight != "" && gen == generals-1 {
				slots[i] = blight
			} else if gen%2 == 1 && shield != "" {
				slots[i] = shield
			} else {
				slots[i] = armor
			}
			gen++
		}
	}
	d := &Design{Hull: hull.ID, Slots: slots}
	cur := p.designByName("AI Warship")
	if cur == nil || cur.Hull != d.Hull || !equalSlots(cur.Slots, d.Slots) {
		if cur != nil && !g.designInUse(p, cur.ID) {
			_ = g.DeleteDesign(p, cur.ID)
		} else if cur != nil {
			cur.Name = "AI Warship (old)"
			for _, o := range p.Designs {
				if o != cur && o.Name == "AI Warship (old)" && !g.designInUse(p, o.ID) {
					_ = g.DeleteDesign(p, o.ID)
					break
				}
			}
		}
		p.addDesign("AI Warship", d.Hull, d.Slots...)
	}
	// Colony ship using the best engine.
	pod := g.bestComponent(p, KindColony, func(a, b *Component) bool { return a.Cargo > b.Cargo })
	col := p.designByName("AI Colonizer")
	if col == nil || col.Slots[0] != engine || col.Slots[1] != pod {
		if col != nil {
			col.Name = "AI Colonizer (old)"
		}
		p.addDesign("AI Colonizer", "settler", engine, pod)
	}
	// Tanker: the biggest tanks, and an engine that keeps up with the warships.
	// A ramscoop that is just as fast is better, since it spends none of its load.
	tankEngine := g.bestComponent(p, KindEngine, func(a, b *Component) bool {
		if a.IdealWarp != b.IdealWarp {
			return a.IdealWarp > b.IdealWarp
		}
		if a.Ramscoop != b.Ramscoop {
			return a.Ramscoop
		}
		return a.FuelEff < b.FuelEff
	})
	tank := g.bestComponent(p, KindFuel, func(a, b *Component) bool { return a.Fuel > b.Fuel })
	tk := p.designByName("AI Tanker")
	if tank != "" && (tk == nil || tk.Slots[0] != tankEngine || tk.Slots[1] != tank) {
		if tk != nil {
			tk.Name = "AI Tanker (old)"
		}
		p.addDesign("AI Tanker", "tanker", tankEngine, tank, tank)
	}
	// Miner: best drills, a cargo pod and a fuel-free engine if it keeps pace.
	drill := g.bestComponent(p, KindMining, func(a, b *Component) bool { return a.Mining > b.Mining })
	hold := g.bestComponent(p, KindCargo, func(a, b *Component) bool { return a.Cargo > b.Cargo })
	mn := p.designByName("AI Miner")
	if drill != "" && hold != "" && (mn == nil || mn.Slots[0] != tankEngine || mn.Slots[1] != drill || mn.Slots[3] != hold) {
		if mn != nil {
			mn.Name = "AI Miner (old)"
		}
		p.addDesign("AI Miner", "miningbarge", tankEngine, drill, drill, hold)
	}
	// Stations: a mining outpost, and a dock platform for the front.
	g.aiStationDesigns(p)
	// Scouts use the race's best scanner and engine.
	scan := g.bestComponent(p, KindScanner, func(a, b *Component) bool { return a.Scan > b.Scan })
	scoutEngine := engine
	if scoop := g.bestComponent(p, KindEngine, func(a, b *Component) bool {
		return a.Ramscoop && (!b.Ramscoop || a.IdealWarp > b.IdealWarp)
	}); scoop != "" && ComponentByID(scoop).Ramscoop {
		scoutEngine = scoop
	}
	// Only swap in a part that beats the current one: a race's signature
	// scout may already carry something better than the common parts.
	if sc := p.roleDesign("Scout"); sc != nil && len(sc.Slots) == 2 && !g.designInUse(p, sc.ID) {
		eng, scn := sc.Slots[0], sc.Slots[1]
		if cur, nw := ComponentByID(eng), ComponentByID(scoutEngine); nw != nil && (cur == nil ||
			nw.Ramscoop && !cur.Ramscoop || nw.Ramscoop == cur.Ramscoop && nw.IdealWarp > cur.IdealWarp) {
			eng = scoutEngine
		}
		if cur, nw := ComponentByID(scn), ComponentByID(scan); nw != nil && (cur == nil || nw.Scan > cur.Scan) {
			scn = scan
		}
		sc.Slots = []string{eng, scn}
	}
}

func equalSlots(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (g *Game) designInUse(p *Player, id int) bool {
	for _, f := range g.Fleets {
		if f.Owner == p.ID {
			for _, s := range f.Stacks {
				if s.DesignID == id {
					return true
				}
			}
			if f.Refit != nil && f.Refit.To == id {
				return true
			}
		}
	}
	for _, pl := range g.Planets {
		if pl.Owner == p.ID {
			for _, it := range pl.Queue {
				if it.Kind == ItemShip && it.DesignID == id {
					return true
				}
			}
		}
	}
	return false
}

func (g *Game) aiCountShips(p *Player, pred func(DesignStats) bool) int {
	n := 0
	for _, f := range g.Fleets {
		if f.Owner != p.ID {
			continue
		}
		for _, s := range f.Stacks {
			if d := p.Design(s.DesignID); d != nil && pred(d.Stats()) {
				n += s.Count
			}
		}
	}
	for _, pl := range g.Planets {
		if pl.Owner != p.ID {
			continue
		}
		for _, it := range pl.Queue {
			if it.Kind == ItemShip {
				if d := p.Design(it.DesignID); d != nil && pred(d.Stats()) {
					n += it.Count
				}
			}
		}
	}
	return n
}

func (g *Game) aiColonyTargets(p *Player) []*Planet {
	var out []*Planet
	for _, pl := range g.Planets {
		in := p.Intel[pl.ID]
		if in == nil || in.Owner >= 0 || pl.Asteroid {
			continue
		}
		if p.Habitability(in.Env) >= aiPersonaFor(p).MinHab {
			out = append(out, pl)
		}
	}
	return out
}

func (g *Game) aiProduction(p *Player) {
	per := aiPersonaFor(p)
	threats := map[int]bool{}
	for _, t := range g.aiThreats(p, g.aiVisibleEnemies(p)) {
		threats[t.pl.ID] = true
	}
	scouts := g.aiCountShips(p, func(s DesignStats) bool {
		return s.Damage == 0 && !s.CanColonize && s.Cargo == 0 && !s.Tanker && !s.Station
	})
	tankers := g.aiCountShips(p, func(s DesignStats) bool { return s.Tanker })
	tanker := p.designByName("AI Tanker")
	miner := p.designByName("AI Miner")
	miners := g.aiCountShips(p, func(s DesignStats) bool { return s.Mining > 0 && !s.Station })
	stationShip := p.designByName("AI Outpost")
	dockShip := p.designByName("AI Dock")
	docks := g.aiCountShips(p, func(s DesignStats) bool { return s.Dock })
	for _, s := range g.Stations {
		if s.Owner == p.ID && s.Dock {
			docks++
		}
	}
	wantDocks := 0
	if dockShip != nil && g.Turn > per.WarTurn && g.aiFrontSite(p) != nil {
		wantDocks = 1
	}
	g.aiDockQueues(p)
	stations := g.aiCountShips(p, func(s DesignStats) bool { return s.Station })
	for _, s := range g.Stations {
		if s.Owner == p.ID {
			stations++
		}
	}
	wantStations := 0
	if g.Turn > 20 {
		wantStations = min(per.Stations, len(g.aiStationSites(p)), 1+g.Turn/40)
	}
	wantMiners := 0
	if g.Turn > 8 {
		wantMiners = min(per.Miners, (len(g.aiMineTargets(p))+1)/2)
	}
	// One tanker once the fleet goes to war, more as the empire spreads out,
	// and another whenever a fleet is stranded.
	wantTankers := 0
	if g.Turn > 15 {
		wantTankers = min(3, 1+len(g.aiStranded(p))+g.aiCountShips(p, func(s DesignStats) bool { return s.Damage > 0 && !s.Packed })/12)
	}
	colonizers := g.aiCountShips(p, func(s DesignStats) bool { return s.CanColonize })
	targets := len(g.aiColonyTargets(p))
	warship := p.designByName("AI Warship")
	colonizer := p.designByName("AI Colonizer")
	scout := p.roleDesign("Scout")
	for _, pl := range g.Planets {
		if pl.Owner != p.ID {
			continue
		}
		hasKind := map[string]bool{}
		shipsQueued := 0
		for _, it := range pl.Queue {
			hasKind[it.Kind] = true
			if it.Kind == ItemShip {
				shipsQueued += it.Count
			}
		}
		var q []QueueItem
		if !hasKind[ItemAutoFactory] {
			q = append(q, QueueItem{Kind: ItemAutoFactory, Count: 10})
		}
		if !hasKind[ItemAutoMines] {
			q = append(q, QueueItem{Kind: ItemAutoMines, Count: 10})
		}
		switch {
		case threats[pl.ID] && pl.Defenses < MaxDefenses:
			// Under threat: rush defenses ahead of everything else.
			if it := findQueue(pl, ItemDefense); it == nil {
				pl.Queue = append([]QueueItem{{Kind: ItemDefense, Count: 5}}, pl.Queue...)
			}
		case g.Turn > per.DefenseTurn && !hasKind[ItemAutoDefenses] && (pl.Pop > 15000 || per.Defender && pl.Pop > 6000):
			q = append(q, QueueItem{Kind: ItemAutoDefenses, Count: per.DefenseRate})
		}
		// Repair a blighted or failing world by terraforming it back.
		if !hasKind[ItemTerraform] && g.terraformAxis(pl, p) >= 0 &&
			(pl.Blighted > 0 && g.Turn-pl.Blighted < 10 || pl.HabWatch != nil && pl.HabWatch.Strain != "") {
			pl.Queue = append([]QueueItem{{Kind: ItemTerraform, Count: 5}}, pl.Queue...)
		}
		res := g.PlanetResources(pl)
		if shipsQueued == 0 && res >= 25 {
			switch {
			case threats[pl.ID] && res >= 40:
				q = append(q, QueueItem{Kind: ItemShip, DesignID: warship.ID, Count: g.aiWarBatch(p, warship, res, per)})
			case scouts < per.Scouts && scout != nil && g.Turn < 40:
				q = append(q, QueueItem{Kind: ItemShip, DesignID: scout.ID, Count: 1})
				scouts++
			case colonizers < min(per.Colonizers, targets) && pl.Pop > per.ColonyPop:
				q = append(q, QueueItem{Kind: ItemShip, DesignID: colonizer.ID, Count: 1})
				colonizers++
			case docks < wantDocks && res >= 50:
				q = append(q, QueueItem{Kind: ItemShip, DesignID: dockShip.ID, Count: 1})
				docks++
			case stationShip != nil && stations < wantStations && res >= 40:
				q = append(q, QueueItem{Kind: ItemShip, DesignID: stationShip.ID, Count: 1})
				stations++
			case miner != nil && miners < wantMiners:
				q = append(q, QueueItem{Kind: ItemShip, DesignID: miner.ID, Count: 1})
				miners++
			case tanker != nil && tankers < wantTankers:
				q = append(q, QueueItem{Kind: ItemShip, DesignID: tanker.ID, Count: 1})
				tankers++
			case g.Turn > per.WarTurn && res >= 40:
				q = append(q, QueueItem{Kind: ItemShip, DesignID: warship.ID, Count: g.aiWarBatch(p, warship, res, per)})
			}
		}
		if len(q) > 0 {
			// New ship orders go to the front so they are not starved by auto items.
			var ships, rest []QueueItem
			for _, it := range append(pl.Queue, q...) {
				if it.Kind == ItemShip {
					ships = append(ships, it)
				} else {
					rest = append(rest, it)
				}
			}
			pl.Queue = append(rest, ships...)
		}
	}
}

func (g *Game) aiFleets(p *Player) {
	targeted := map[int]bool{}
	for _, f := range g.Fleets {
		if f.Owner == p.ID && len(f.Waypoints) > 0 {
			targeted[f.Waypoints[len(f.Waypoints)-1].PlanetID] = true
		}
	}
	var home *Planet
	for _, pl := range g.Planets {
		if pl.Owner == p.ID && (home == nil || pl.Pop > home.Pop) {
			home = pl
		}
	}
	// Gather idle warships at home into a single fleet.
	var warFleets []*Fleet
	for _, f := range g.Fleets {
		if f.Owner != p.ID {
			continue
		}
		fs := g.FleetStats(f)
		if fs.Damage > 0 {
			warFleets = append(warFleets, f)
		}
	}
	for _, f := range g.Fleets {
		if f.Owner != p.ID || len(f.Waypoints) > 0 {
			continue
		}
		fs := g.FleetStats(f)
		switch {
		case fs.CanColonize && f.Cargo.Colonists > 0:
			var reachable []*Planet
			blockaded := map[[2]float64]bool{}
			for _, e := range g.aiVisibleEnemies(p) {
				blockaded[[2]float64{e.X, e.Y}] = true
			}
			for _, pl := range g.aiColonyTargets(p) {
				if blockaded[[2]float64{pl.X, pl.Y}] {
					continue // enemy warships hold the orbit
				}
				if g.aiCanReach(f, fs, pl.X, pl.Y, false) {
					reachable = append(reachable, pl)
				}
			}
			best := g.aiNearest(f, reachable, targeted, func(pl *Planet) float64 {
				v := float64(p.Habitability(p.Intel[pl.ID].Env))
				// Worlds our warships hold (often ones they just emptied)
				// are safe to settle.
				for _, wf := range warFleets {
					if dist(wf.X, wf.Y, pl.X, pl.Y) < 0.01 {
						v += 60
						break
					}
				}
				return v
			})
			if best != nil {
				targeted[best.ID] = true
				f.Waypoints = []Waypoint{{X: best.X, Y: best.Y, PlanetID: best.ID, Warp: fs.IdealWarp, Task: TaskColonize}}
			}
		case fs.Damage == 0 && fs.Scan > 15 && !fs.Tanker && fs.Mining == 0:
			var unknown []*Planet
			for _, pl := range g.Planets {
				if in := p.Intel[pl.ID]; (in == nil || g.Turn-in.Turn > 25) && g.aiCanReach(f, fs, pl.X, pl.Y, true) {
					unknown = append(unknown, pl)
				}
			}
			if best := g.aiNearest(f, unknown, targeted, nil); best != nil {
				targeted[best.ID] = true
				f.Waypoints = []Waypoint{{X: best.X, Y: best.Y, PlanetID: best.ID, Warp: fs.IdealWarp}}
			} else if pl := g.PlanetAt(f.X, f.Y); (pl == nil || pl.Owner != p.ID) && f.Fuel < float64(fs.FuelCap) {
				// Nothing in range: head to the nearest friendly world to refuel.
				if dock := g.aiNearestOwn(p, f.X, f.Y); dock != nil {
					f.Waypoints = []Waypoint{{X: dock.X, Y: dock.Y, PlanetID: dock.ID, Warp: fs.IdealWarp}}
				}
			}
		}
	}
	g.aiWarships(p, home, warFleets)
}

// aiCanReach reports whether a fleet has the fuel to fly to (x, y) at its
// efficient warp and, with andBack, on to its owner's nearest base. Round
// trips keep a margin, since the base can be lost or the last leg run long.
func (g *Game) aiCanReach(f *Fleet, fs FleetStats, x, y float64, andBack bool) bool {
	if !andBack {
		return g.aiFuelFor(f, fs, x, y, false, 1)
	}
	return g.aiFuelFor(f, fs, x, y, true, aiFuelMargin)
}

// aiFuelMargin is the spare fuel, as a multiple of the need, that a fleet
// sets out with on a round trip.
const aiFuelMargin = 1.1

// aiFuelFor reports whether a fleet's fuel covers margin times the trip to
// (x, y), and with andBack on to the nearest base from there.
func (g *Game) aiFuelFor(f *Fleet, fs FleetStats, x, y float64, andBack bool, margin float64) bool {
	if fs.Ramscoop {
		return true
	}
	d := dist(f.X, f.Y, x, y)
	if andBack {
		if home := g.aiNearestBase(g.Players[f.Owner], x, y); home != nil {
			d += dist(x, y, home.X, home.Y)
		}
	}
	return fs.FuelUse[fs.IdealWarp]*d*margin <= f.Fuel
}

// aiNearestOwn returns the player's planet closest to (x, y).
func (g *Game) aiNearestOwn(p *Player, x, y float64) *Planet {
	var best *Planet
	for _, pl := range g.Planets {
		if pl.Owner == p.ID && (best == nil || dist(x, y, pl.X, pl.Y) < dist(x, y, best.X, best.Y)) {
			best = pl
		}
	}
	return best
}

// aiMineTargets lists known asteroids and unclaimed worlds worth mining.
func (g *Game) aiMineTargets(p *Player) []*Planet {
	var out []*Planet
	for _, pl := range g.Planets {
		in := p.Intel[pl.ID]
		if in == nil || in.Owner >= 0 {
			continue
		}
		if in.Conc.Total() >= 150 || (pl.Asteroid && in.Conc.Total() >= 60) {
			out = append(out, pl)
		}
	}
	return out
}

// aiStationSites lists mining targets without a station.
func (g *Game) aiStationSites(p *Player) []*Planet {
	var out []*Planet
	for _, pl := range g.aiMineTargets(p) {
		if g.StationAt(pl.ID) == nil {
			out = append(out, pl)
		}
	}
	return out
}

// aiDeployStation sends a station ship to the richest reachable free site.
func (g *Game) aiDeployStation(p *Player, f *Fleet, fs FleetStats, taken map[int]bool) {
	var reach []*Planet
	for _, pl := range g.aiStationSites(p) {
		if g.aiCanReach(f, fs, pl.X, pl.Y, false) && !g.aiStationPlanned(p, pl.ID) {
			reach = append(reach, pl)
		}
	}
	if best := g.aiNearest(f, reach, nil, func(pl *Planet) float64 {
		return float64(p.Intel[pl.ID].Conc.Total())
	}); best != nil {
		f.Waypoints = []Waypoint{{X: best.X, Y: best.Y, PlanetID: best.ID, Warp: fs.IdealWarp, Task: TaskStation}}
	}
}

// aiStationPlanned reports whether one of our fleets is already on its way to
// build a station at a planet.
func (g *Game) aiStationPlanned(p *Player, planetID int) bool {
	for _, f := range g.Fleets {
		if f.Owner != p.ID {
			continue
		}
		for _, w := range f.Waypoints {
			if w.Task == TaskStation && w.PlanetID == planetID {
				return true
			}
		}
	}
	return false
}

// aiMiners sends idle mining fleets to the richest reachable site that no
// other miner is working. The mining run then hauls loads home by itself.
func (g *Game) aiMiners(p *Player) {
	taken := map[int]bool{}
	for _, f := range g.Fleets {
		if f.Owner != p.ID {
			continue
		}
		if f.Mining {
			taken[f.MineSite] = true
		}
		for _, w := range f.Waypoints {
			if w.Task == TaskMine {
				taken[w.PlanetID] = true
			}
		}
	}
	targets := g.aiMineTargets(p)
	for _, f := range g.Fleets {
		if f.Owner != p.ID || f.Mining || len(f.Waypoints) > 0 {
			continue
		}
		fs := g.FleetStats(f)
		if fs.Dock {
			if site := g.aiFrontSite(p); site != nil && g.aiCanReach(f, fs, site.X, site.Y, false) {
				f.Waypoints = []Waypoint{{X: site.X, Y: site.Y, PlanetID: site.ID, Warp: fs.IdealWarp, Task: TaskStation}}
			}
			continue
		}
		if fs.Station {
			g.aiDeployStation(p, f, fs, taken)
			continue
		}
		if fs.Mining == 0 || fs.Damage > 0 {
			continue
		}
		if f.Cargo.Minerals.Total() > 0 {
			g.haulHome(f, false)
			continue
		}
		var reach []*Planet
		for _, pl := range targets {
			if g.aiCanReach(f, fs, pl.X, pl.Y, true) {
				reach = append(reach, pl)
			}
		}
		if best := g.aiNearest(f, reach, taken, func(pl *Planet) float64 {
			v := float64(p.Intel[pl.ID].Conc.Total()) / 2
			if g.ownStationAt(p.ID, pl) {
				v += 150 // collect from our own station too
			}
			return v
		}); best != nil {
			taken[best.ID] = true
			f.Waypoints = []Waypoint{{X: best.X, Y: best.Y, PlanetID: best.ID, Warp: fs.IdealWarp, Task: TaskMine}}
		}
	}
}

// aiIsTanker reports whether a fleet is made up only of support tankers.
func (g *Game) aiIsTanker(fs FleetStats) bool {
	return fs.Tanker && fs.Damage == 0 && !fs.CanColonize
}

// aiIdleTankers lists the player's tanker fleets that have no orders.
func (g *Game) aiIdleTankers(p *Player) []*Fleet {
	var out []*Fleet
	for _, f := range g.Fleets {
		if f.Owner == p.ID && len(f.Waypoints) == 0 && g.aiIsTanker(g.FleetStats(f)) {
			out = append(out, f)
		}
	}
	return out
}

// aiStranded lists fleets away from friendly planets that are out of fuel or
// can't afford the next leg of their orders.
func (g *Game) aiStranded(p *Player) []*Fleet {
	var out []*Fleet
	for _, f := range g.Fleets {
		if f.Owner != p.ID {
			continue
		}
		fs := g.FleetStats(f)
		if fs.Ramscoop || fs.Ships == 0 || (g.aiIsTanker(fs) && f.Fuel >= 1) {
			continue
		}
		if pl := g.PlanetAt(f.X, f.Y); pl != nil && pl.Owner == p.ID {
			continue
		}
		need := 1.0
		if len(f.Waypoints) > 0 {
			wp := f.Waypoints[0]
			need = fs.FuelUse[fs.IdealWarp] * dist(f.X, f.Y, wp.X, wp.Y)
		}
		if f.Fuel < need {
			out = append(out, f)
		}
	}
	return out
}

// aiTankers sends tankers to meet fleets that are running dry. The fleet
// makes for the nearest friendly world, drifting if it must, and the tanker
// follows it until they meet; idle tankers away from home go back.
func (g *Game) aiTankers(p *Player) {
	stranded := g.aiStranded(p)
	// Tankers already on their way to someone.
	enRoute := func(f *Fleet) bool {
		for _, t := range g.Fleets {
			if t.Owner == p.ID && len(t.Waypoints) > 0 && g.aiIsTanker(g.FleetStats(t)) {
				if t.Waypoints[0].FleetID == f.ID {
					return true
				}
				last := t.Waypoints[len(t.Waypoints)-1]
				if dist(last.X, last.Y, f.X, f.Y) < 0.01 {
					return true
				}
			}
		}
		return false
	}
	idle := g.aiIdleTankers(p)
	for _, f := range stranded {
		// Head for home: it shortens the tanker's trip, and keeps a dry
		// fleet from drifting deeper into enemy space.
		if home := g.aiNearestOwn(p, f.X, f.Y); home != nil && !g.aiTankerChasing(p, f) {
			if n := len(f.Waypoints); n == 0 || f.Waypoints[n-1].PlanetID != home.ID {
				f.Waypoints = []Waypoint{{X: home.X, Y: home.Y, PlanetID: home.ID, Warp: g.FleetStats(f).IdealWarp}}
				f.Repeat = false
			}
		}
		if enRoute(f) {
			continue
		}
		// Nearest idle tanker with fuel to spare for the trip.
		var best *Fleet
		bestD := 0.0
		for _, t := range idle {
			ts := g.FleetStats(t)
			d := dist(t.X, t.Y, f.X, f.Y)
			back := 0.0
			if dock := g.aiNearestOwn(p, f.X, f.Y); dock != nil {
				back = dist(f.X, f.Y, dock.X, dock.Y)
			}
			// Enough for the trip out and back, with fuel left to hand over.
			if t.Fuel-ts.FuelUse[ts.IdealWarp]*(d+back) < 20 {
				continue
			}
			if best == nil || d < bestD {
				best, bestD = t, d
			}
		}
		if best == nil {
			continue
		}
		for i, t := range idle {
			if t == best {
				idle = append(idle[:i], idle[i+1:]...)
				break
			}
		}
		best.Waypoints = []Waypoint{{X: f.X, Y: f.Y, PlanetID: -1, Warp: g.FleetStats(best).IdealWarp, FleetID: f.ID}}
		best.Repeat = false
		g.Players[p.ID].Message(fmt.Sprintf("%s is heading out to refuel %s.", best.Name, f.Name))
	}
	// Idle tankers out in space refill at the nearest friendly world (their
	// reserve only covers that trip).
	for _, t := range idle {
		if pl := g.PlanetAt(t.X, t.Y); (pl != nil && pl.Owner == p.ID) || enRoute(t) {
			continue // home already, or waiting for another tanker
		}
		if dock := g.aiNearestOwn(p, t.X, t.Y); dock != nil {
			t.Waypoints = []Waypoint{{X: dock.X, Y: dock.Y, PlanetID: dock.ID, Warp: g.FleetStats(t).IdealWarp}}
		}
	}
}

// aiTankerChasing reports whether f is itself a tanker following another
// fleet of ours, which keeps its orders even when low on fuel.
func (g *Game) aiTankerChasing(p *Player, f *Fleet) bool {
	return len(f.Waypoints) > 0 && f.Waypoints[0].FleetID != 0 && g.aiIsTanker(g.FleetStats(f))
}

func (g *Game) mergeAI(into, from *Fleet) error {
	return g.MergeFleets(g.Players[into.Owner], into.ID, from.ID)
}

// aiNearest picks the planet minimizing distance minus a bonus score.
func (g *Game) aiNearest(f *Fleet, cands []*Planet, skip map[int]bool, bonus func(*Planet) float64) *Planet {
	type c struct {
		pl *Planet
		v  float64
	}
	var cs []c
	for _, pl := range cands {
		if skip != nil && skip[pl.ID] {
			continue
		}
		if dist(f.X, f.Y, pl.X, pl.Y) < 0.01 {
			continue
		}
		v := dist(f.X, f.Y, pl.X, pl.Y)
		if bonus != nil {
			v -= bonus(pl)
		}
		cs = append(cs, c{pl, v})
	}
	if len(cs) == 0 {
		return nil
	}
	sort.Slice(cs, func(i, j int) bool { return cs[i].v < cs[j].v })
	return cs[0].pl
}

// aiStationUpgrades refits stations to our current station design for
// their role whenever the refit is affordable.
func (g *Game) aiStationUpgrades(p *Player) {
	for _, s := range g.Stations {
		if s.Owner != p.ID || s.Upgrade != nil || s.Design == nil {
			continue
		}
		want := p.designByName("AI Outpost")
		if s.Dock {
			want = p.designByName("AI Dock")
		}
		if want == nil || sameLayout(want, s.Design) || HullByID(want.Hull).Armor < HullByID(s.Design.Hull).Armor {
			continue
		}
		for _, o := range g.StationOptions(s) {
			if o.OK && o.DesignID == want.ID {
				_ = g.UpgradeStation(p, s.ID, o.Kind)
				break
			}
		}
	}
}

// bestStationPart is the best part of a kind a station can carry, station-only
// parts included.
func (g *Game) bestStationPart(p *Player, kind string, better func(a, b *Component) bool) string {
	var best *Component
	for i := range Components {
		c := &Components[i]
		if c.Kind == kind && p.CanUse(c) && !c.Obsolete && stationAccepts(c.Kind) && (best == nil || better(c, best)) {
			best = c
		}
	}
	if best == nil {
		return ""
	}
	return best.ID
}

// aiStationDesigns keeps the AI's station designs current: "AI Outpost"
// mines with a light battery, "AI Dock" is a gun platform with a dock.
func (g *Game) aiStationDesigns(p *Player) {
	weapon := g.bestStationPart(p, KindWeapon, func(a, b *Component) bool { return weaponScore(a) > weaponScore(b) })
	drill := g.bestStationPart(p, KindMining, func(a, b *Component) bool { return a.Mining > b.Mining })
	armor := g.bestStationPart(p, KindArmor, func(a, b *Component) bool { return a.Armor > b.Armor })
	set := func(name, hull string, slots ...string) {
		cur := p.designByName(name)
		if cur != nil && cur.Hull == hull && equalSlots(cur.Slots, slots) {
			return
		}
		if cur != nil && !g.designInUse(p, cur.ID) {
			_ = g.DeleteDesign(p, cur.ID)
		} else if cur != nil {
			cur.Name = name + " (old)"
		}
		p.addDesign(name, hull, slots...)
	}
	if drill != "" {
		set("AI Outpost", "outpost", weapon, "drillrig", drill)
	}
	if dock := ComponentByID("dockmodule"); p.CanUse(dock) && p.HasTech(HullByID("platform").Req) {
		// Its forward dock patches up the fleets that gather there.
		bay := g.bestStationPart(p, KindStation, func(a, b *Component) bool { return a.Repair > b.Repair })
		if c := ComponentByID(bay); c == nil || c.Repair == 0 {
			bay = armor
		}
		set("AI Dock", "platform", weapon, weapon, weapon, "dockmodule", drill, bay)
	}
}

// ---- Forward docks ----

func (g *Game) aiOwnPlanets(p *Player) int {
	n := 0
	for _, pl := range g.Planets {
		if pl.Owner == p.ID {
			n++
		}
	}
	return n
}

// aiNearestBase is the closest place a fleet can refuel: one of our worlds
// or a working orbital dock of ours.
func (g *Game) aiNearestBase(p *Player, x, y float64) *Planet {
	best := g.aiNearestOwn(p, x, y)
	for _, s := range g.Stations {
		if s.Owner != p.ID || !s.Dock {
			continue
		}
		if pl := g.Planet(s.PlanetID); pl != nil && g.dockServes(pl, p.ID) &&
			(best == nil || dist(x, y, pl.X, pl.Y) < dist(x, y, best.X, best.Y)) {
			best = pl
		}
	}
	return best
}

// aiFrontSite picks where a forward dock should go: an unclaimed asteroid
// field or world, close to the nearest known enemy world but no more than
// aiDockReach from our own worlds, and not on top of either. Mineable sites
// are preferred, since the dock mines what it builds with.
const aiDockReach = 120

func (g *Game) aiFrontSite(p *Player) *Planet {
	var enemy []*Planet
	for _, pl := range g.Planets {
		if in := p.Intel[pl.ID]; in != nil && in.Owner >= 0 && in.Owner != p.ID {
			enemy = append(enemy, pl)
		}
	}
	if len(enemy) == 0 {
		return nil
	}
	var best *Planet
	bestV := 0.0
	for _, pl := range g.Planets {
		in := p.Intel[pl.ID]
		if in == nil || in.Owner >= 0 {
			continue
		}
		if g.StationAt(pl.ID) != nil {
			continue
		}
		own := g.aiNearestOwn(p, pl.X, pl.Y)
		if own == nil {
			return nil
		}
		dOwn := dist(pl.X, pl.Y, own.X, own.Y)
		if dOwn < 25 || dOwn > aiDockReach {
			continue
		}
		dEnemy := math.Inf(1)
		for _, e := range enemy {
			dEnemy = math.Min(dEnemy, dist(pl.X, pl.Y, e.X, e.Y))
		}
		if dEnemy < 15 {
			continue
		}
		v := dEnemy + dOwn/2 - float64(in.Conc.Total())/20
		if best == nil || v < bestV {
			best, bestV = pl, v
		}
	}
	if best != nil {
		// Only worth it when the front is well away from our worlds. (A/B
		// tests: building docks for closer fronts, or two of them, made the
		// AI weaker.)
		own := g.aiNearestOwn(p, best.X, best.Y)
		near := math.Inf(1)
		for _, e := range enemy {
			near = math.Min(near, dist(own.X, own.Y, e.X, e.Y))
		}
		if near < 90 {
			return nil
		}
	}
	return best
}

// aiDockQueues has our working docks build warships whenever their storage
// holds enough minerals for one.
func (g *Game) aiDockQueues(p *Player) {
	warship := p.designByName("AI Warship")
	if warship == nil {
		return
	}
	cost, ok := ItemCost(p, QueueItem{Kind: ItemShip, DesignID: warship.ID})
	if !ok {
		return
	}
	for _, s := range g.Stations {
		pl := g.Planet(s.PlanetID)
		if s.Owner != p.ID || !s.Dock || len(s.Queue) > 0 || pl == nil || !g.dockServes(pl, p.ID) {
			continue
		}
		if s.Stock.Covers(cost.Minerals) {
			s.Queue = []QueueItem{{Kind: ItemShip, DesignID: warship.ID, Count: 1}}
		}
	}
}

// aiScrapBelow is how outclassed (in damage × hit points per ship) an old
// warship must be before the AI scraps it.
const aiScrapBelow = 0.2

// aiScrap breaks up idle warships at home that the current warship design
// far outclasses, when the world they orbit is short of the minerals to
// build new ones. It never scraps while the empire is under threat.
func (g *Game) aiScrap(p *Player) {
	cur := p.designByName("AI Warship")
	if cur == nil || len(g.aiThreats(p, g.aiVisibleEnemies(p))) > 0 {
		return
	}
	cs := cur.Stats()
	best := float64(cs.Damage) * float64(cs.Armor+cs.Shield)
	if best <= 0 {
		return
	}
	for _, f := range append([]*Fleet(nil), g.Fleets...) {
		if f.Owner != p.ID || len(f.Waypoints) > 0 || f.Mining || f.Refit != nil {
			continue
		}
		pl := g.PlanetAt(f.X, f.Y)
		if pl == nil || pl.Owner != p.ID {
			continue
		}
		short := false
		for i, m := range cs.Cost.Minerals {
			short = short || pl.Surface[i] < 2*m
		}
		old := short
		for _, s := range f.Stacks {
			d := p.Design(s.DesignID)
			if d == nil {
				old = false
				break
			}
			ds := d.Stats()
			if ds.Damage == 0 || ds.Packed || float64(ds.Damage)*float64(ds.Armor+ds.Shield) > best*aiScrapBelow {
				old = false
			}
		}
		if old {
			_ = g.scrap(f)
		}
	}
}

// aiRefits brings idle older warships at our worlds and docks up to the
// current warship design, when it shares their hull and the yard can pay.
// It doesn't tie up warships this way while the empire is under threat.
func (g *Game) aiRefits(p *Player) {
	cur := p.designByName("AI Warship")
	if cur == nil || len(g.aiThreats(p, g.aiVisibleEnemies(p))) > 0 {
		return
	}
	for _, f := range g.Fleets {
		if f.Owner != p.ID || f.Refit != nil || len(f.Waypoints) > 0 {
			continue
		}
		opts, err := g.ShipRefitOptions(f)
		if err != nil {
			continue
		}
		for _, o := range opts {
			if d := p.Design(o.From); o.OK && o.To == cur.ID && d != nil && d.Stats().Damage > 0 {
				_ = g.startRefit(f, o.From, o.To)
				break
			}
		}
	}
}
