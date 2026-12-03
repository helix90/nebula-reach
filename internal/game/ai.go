package game

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
)

// runAI issues orders for a computer-controlled player.
func (g *Game) runAI(p *Player, rng *rand.Rand) {
	g.aiResearch(p)
	g.aiDesigns(p)
	g.aiProduction(p)
	g.aiFleets(p, rng)
	g.aiTankers(p)
	g.aiMiners(p)
	g.aiStationUpgrades(p)
	p.Submitted = true
}

func (g *Game) aiResearch(p *Player) {
	// Weighted round-robin: favor construction, weapons and propulsion.
	weights := [NumFields]float64{1.0, 0.8, 0.9, 0.8, 1.2, 1.0}
	best, bestV := 0, math.MaxFloat64
	for i := 0; i < NumFields; i++ {
		v := float64(p.Tech[i]) * weights[i]
		if p.Tech[i] < MaxTechLevel && v < bestV {
			best, bestV = i, v
		}
	}
	p.Researching = best
	p.ResearchPct = 30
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
	KindComputer: 1.2, KindScanner: 0.8, KindCargo: 0.3, KindColony: 0.3, KindFuel: 0.1}

// aiProject picks a branch technology to develop when nothing is underway.
func (g *Game) aiProject(p *Player) {
	if c := ComponentByID(p.Project); c != nil && p.CanResearch(c) {
		return
	}
	p.Project = ""
	doctrine := map[string]bool{}
	for _, id := range aiDoctrines[p.ID%len(aiDoctrines)] {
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
		if c.Kind == kind && p.CanUse(c) && (best == nil || better(c, best)) {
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
	for _, id := range aiDoctrines[p.ID%len(aiDoctrines)] {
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
	// Best warship hull available.
	var hull *Hull
	for i := range Hulls {
		h := &Hulls[i]
		n := 0
		for _, s := range h.Slots {
			if s == SlotWeapon {
				n++
			}
		}
		if n > 0 && p.HasTech(h.Req) && (hull == nil || h.Armor > hull.Armor) {
			hull = h
		}
	}
	slots := make([]string, len(hull.Slots))
	gen := 0
	for i, s := range hull.Slots {
		switch s {
		case SlotEngine:
			slots[i] = engine
		case SlotWeapon:
			slots[i] = weapon
		case SlotGeneral:
			if gen%2 == 1 && shield != "" {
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
	// Station ship: a kit plus the best drill.
	if kit := g.bestComponent(p, KindStation, func(a, b *Component) bool { return a.Mining > b.Mining }); kit != "" && drill != "" && hold != "" {
		ss := p.designByName("AI Station Ship")
		if ss == nil || ss.Slots[0] != tankEngine || ss.Slots[1] != kit || ss.Slots[2] != drill {
			if ss != nil {
				ss.Name = "AI Station Ship (old)"
			}
			p.addDesign("AI Station Ship", "miningbarge", tankEngine, kit, drill, hold)
		}
	}
	// Scouts use the race's best scanner and engine.
	scan := g.bestComponent(p, KindScanner, func(a, b *Component) bool { return a.Scan > b.Scan })
	scoutEngine := engine
	if scoop := g.bestComponent(p, KindEngine, func(a, b *Component) bool {
		return a.Ramscoop && (!b.Ramscoop || a.IdealWarp > b.IdealWarp)
	}); scoop != "" && ComponentByID(scoop).Ramscoop {
		scoutEngine = scoop
	}
	if sc := p.designByName("Scout"); sc != nil && (sc.Slots[0] != scoutEngine || sc.Slots[1] != scan) && !g.designInUse(p, sc.ID) {
		sc.Slots = []string{scoutEngine, scan}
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
		if p.Habitability(in.Env) >= 15 {
			out = append(out, pl)
		}
	}
	return out
}

func (g *Game) aiProduction(p *Player) {
	scouts := g.aiCountShips(p, func(s DesignStats) bool { return s.Damage == 0 && !s.CanColonize && s.Cargo == 0 && !s.Tanker })
	tankers := g.aiCountShips(p, func(s DesignStats) bool { return s.Tanker })
	tanker := p.designByName("AI Tanker")
	miner := p.designByName("AI Miner")
	miners := g.aiCountShips(p, func(s DesignStats) bool { return s.Mining > 0 && !s.Station })
	stationShip := p.designByName("AI Station Ship")
	stations := g.aiCountShips(p, func(s DesignStats) bool { return s.Station })
	for _, s := range g.Stations {
		if s.Owner == p.ID {
			stations++
		}
	}
	wantStations := 0
	if g.Turn > 20 {
		wantStations = min(4, len(g.aiStationSites(p)), 1+g.Turn/40)
	}
	wantMiners := 0
	if g.Turn > 8 {
		wantMiners = min(4, (len(g.aiMineTargets(p))+1)/2)
	}
	// One tanker once the fleet goes to war, more as the empire spreads out,
	// and another whenever a fleet is stranded.
	wantTankers := 0
	if g.Turn > 15 {
		wantTankers = min(3, 1+len(g.aiStranded(p))+g.aiCountShips(p, func(s DesignStats) bool { return s.Damage > 0 })/12)
	}
	colonizers := g.aiCountShips(p, func(s DesignStats) bool { return s.CanColonize })
	targets := len(g.aiColonyTargets(p))
	warship := p.designByName("AI Warship")
	colonizer := p.designByName("AI Colonizer")
	scout := p.designByName("Scout")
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
		if g.Turn > 20 && !hasKind[ItemAutoDefenses] && pl.Pop > 20000 {
			q = append(q, QueueItem{Kind: ItemAutoDefenses, Count: 2})
		}
		res := g.PlanetResources(pl)
		if shipsQueued == 0 && res >= 25 {
			switch {
			case scouts < 3 && scout != nil && g.Turn < 30:
				q = append(q, QueueItem{Kind: ItemShip, DesignID: scout.ID, Count: 1})
				scouts++
			case colonizers < min(3, targets) && pl.Pop > 40000:
				q = append(q, QueueItem{Kind: ItemShip, DesignID: colonizer.ID, Count: 1})
				colonizers++
			case stationShip != nil && stations < wantStations && res >= 40:
				q = append(q, QueueItem{Kind: ItemShip, DesignID: stationShip.ID, Count: 1})
				stations++
			case miner != nil && miners < wantMiners:
				q = append(q, QueueItem{Kind: ItemShip, DesignID: miner.ID, Count: 1})
				miners++
			case tanker != nil && tankers < wantTankers:
				q = append(q, QueueItem{Kind: ItemShip, DesignID: tanker.ID, Count: 1})
				tankers++
			case g.Turn > 12 && res >= 40:
				q = append(q, QueueItem{Kind: ItemShip, DesignID: warship.ID, Count: 1})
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

func (g *Game) aiFleets(p *Player, rng *rand.Rand) {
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
			for _, pl := range g.aiColonyTargets(p) {
				if g.aiCanReach(f, fs, pl.X, pl.Y, false) {
					reachable = append(reachable, pl)
				}
			}
			best := g.aiNearest(f, reachable, targeted, func(pl *Planet) float64 {
				return float64(p.Habitability(p.Intel[pl.ID].Env))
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
	// Warships: merge at home, then attack once strong enough. Fleets that
	// can't make it home on their fuel refuel at the nearest friendly world, and
	// strike from there if home is out of range.
	if home != nil {
		var atHome []*Fleet
		for _, f := range warFleets {
			if len(f.Waypoints) > 0 {
				continue
			}
			if dist(f.X, f.Y, home.X, home.Y) < 0.01 {
				atHome = append(atHome, f)
				continue
			}
			pl := g.PlanetAt(f.X, f.Y)
			if pl != nil && pl.Owner >= 0 && pl.Owner != p.ID {
				continue // keep bombarding / besieging
			}
			fs := g.FleetStats(f)
			switch {
			case g.aiCanReach(f, fs, home.X, home.Y, false):
				f.Waypoints = []Waypoint{{X: home.X, Y: home.Y, PlanetID: home.ID, Warp: fs.IdealWarp}}
			case pl != nil && pl.Owner == p.ID:
				g.aiLaunch(p, f, rng) // a forward base
			default:
				if dock := g.aiNearestOwn(p, f.X, f.Y); dock != nil {
					f.Waypoints = []Waypoint{{X: dock.X, Y: dock.Y, PlanetID: dock.ID, Warp: fs.IdealWarp}}
				}
			}
		}
		for i := 1; i < len(atHome); i++ {
			_ = g.mergeAI(atHome[0], atHome[i])
		}
		if len(atHome) > 0 {
			g.aiLaunch(p, atHome[0], rng)
		}
	}
}

// aiLaunch sends a war fleet at friendly planet to attack once it is strong
// enough, bringing a tanker if the nearest target is beyond its fuel range.
func (g *Game) aiLaunch(p *Player, f *Fleet, rng *rand.Rand) {
	fs := g.FleetStats(f)
	if fs.Ships < 3+g.Turn/15 {
		return
	}
	var enemies []*Planet
	for _, pl := range g.Planets {
		if in := p.Intel[pl.ID]; in != nil && in.Owner >= 0 && in.Owner != p.ID {
			enemies = append(enemies, pl)
		}
	}
	prefer := func(pl *Planet) float64 { return -float64(p.Intel[pl.ID].Defenses) * 3 }
	if t := g.aiNearest(f, enemies, nil, prefer); t != nil && !g.aiCanReach(f, fs, t.X, t.Y, true) && !fs.Tanker {
		for _, tf := range g.aiIdleTankers(p) {
			if dist(tf.X, tf.Y, f.X, f.Y) < 0.01 && g.mergeAI(f, tf) == nil {
				fs = g.FleetStats(f)
				break
			}
		}
	}
	var inRange []*Planet
	for _, pl := range enemies {
		if g.aiCanReach(f, fs, pl.X, pl.Y, true) {
			inRange = append(inRange, pl)
		}
	}
	if t := g.aiNearest(f, inRange, nil, prefer); t != nil {
		f.Waypoints = []Waypoint{{X: t.X, Y: t.Y, PlanetID: t.ID, Warp: fs.IdealWarp}}
	} else if rng.Intn(4) == 0 {
		// Patrol an owned world within range.
		var own []*Planet
		for _, pl := range g.Planets {
			if pl.Owner == p.ID && g.aiCanReach(f, fs, pl.X, pl.Y, false) && dist(f.X, f.Y, pl.X, pl.Y) > 0.01 {
				own = append(own, pl)
			}
		}
		if len(own) > 0 {
			t := own[rng.Intn(len(own))]
			f.Waypoints = []Waypoint{{X: t.X, Y: t.Y, PlanetID: t.ID, Warp: fs.IdealWarp}}
		}
	}
}

// aiCanReach reports whether a fleet has the fuel to fly to (x, y) at its
// efficient warp and, with andBack, on to its owner's nearest planet.
func (g *Game) aiCanReach(f *Fleet, fs FleetStats, x, y float64, andBack bool) bool {
	if fs.Ramscoop {
		return true
	}
	d := dist(f.X, f.Y, x, y)
	if andBack {
		if home := g.aiNearestOwn(g.Players[f.Owner], x, y); home != nil {
			d += dist(x, y, home.X, home.Y)
		}
	}
	return fs.FuelUse[fs.IdealWarp]*d <= f.Fuel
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

// aiTankers sends tankers to fleets that are running dry. The fleet holds
// position so the tanker can reach it; idle tankers away from home go back.
func (g *Game) aiTankers(p *Player) {
	stranded := g.aiStranded(p)
	// Tankers already on their way to someone.
	enRoute := func(f *Fleet) bool {
		for _, t := range g.Fleets {
			if t.Owner == p.ID && len(t.Waypoints) > 0 && g.aiIsTanker(g.FleetStats(t)) {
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
		if enRoute(f) {
			f.Waypoints = nil // wait for the tanker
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
		pid := -1
		if pl := g.PlanetAt(f.X, f.Y); pl != nil {
			pid = pl.ID
		}
		best.Waypoints = []Waypoint{{X: f.X, Y: f.Y, PlanetID: pid, Warp: g.FleetStats(best).IdealWarp}}
		f.Waypoints = nil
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

// aiStationUpgrades installs station upgrades whenever they are affordable,
// preferring drills, and storage once a station's hold is filling up.
func (g *Game) aiStationUpgrades(p *Player) {
	for _, s := range g.Stations {
		if s.Owner != p.ID || s.Upgrade != nil {
			continue
		}
		full := s.Stock.Total() > s.Cap*3/4
		for _, o := range g.StationOptions(s) {
			if o.OK && (o.Kind == UpgradeDrill || full) {
				_ = g.UpgradeStation(p, s.ID, o.Kind)
				break
			}
		}
	}
}
