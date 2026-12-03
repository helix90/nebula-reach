package game

import (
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

// Every doctrine also develops the first ramscoop for long-range scouting.
func init() {
	for i := range aiDoctrines {
		aiDoctrines[i] = append(aiDoctrines[i], "ionscoop")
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
		if in == nil || in.Owner >= 0 {
			continue
		}
		if p.Habitability(in.Env) >= 15 {
			out = append(out, pl)
		}
	}
	return out
}

func (g *Game) aiProduction(p *Player) {
	scouts := g.aiCountShips(p, func(s DesignStats) bool { return s.Damage == 0 && !s.CanColonize && s.Cargo == 0 })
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
			best := g.aiNearest(f, g.aiColonyTargets(p), targeted, func(pl *Planet) float64 {
				return float64(p.Habitability(p.Intel[pl.ID].Env))
			})
			if best != nil {
				targeted[best.ID] = true
				f.Waypoints = []Waypoint{{X: best.X, Y: best.Y, PlanetID: best.ID, Warp: fs.IdealWarp, Task: TaskColonize}}
			}
		case fs.Damage == 0 && fs.Scan > 15:
			var unknown []*Planet
			for _, pl := range g.Planets {
				if in := p.Intel[pl.ID]; in == nil || g.Turn-in.Turn > 25 {
					unknown = append(unknown, pl)
				}
			}
			if best := g.aiNearest(f, unknown, targeted, nil); best != nil {
				targeted[best.ID] = true
				f.Waypoints = []Waypoint{{X: best.X, Y: best.Y, PlanetID: best.ID, Warp: fs.IdealWarp}}
			}
		}
	}
	// Warships: merge at home, then attack once strong enough.
	if home != nil {
		var atHome []*Fleet
		for _, f := range warFleets {
			if len(f.Waypoints) == 0 && dist(f.X, f.Y, home.X, home.Y) < 0.01 {
				atHome = append(atHome, f)
			} else if len(f.Waypoints) == 0 {
				if pl := g.PlanetAt(f.X, f.Y); pl != nil && pl.Owner >= 0 && pl.Owner != p.ID {
					continue // keep bombarding / besieging
				}
				f.Waypoints = []Waypoint{{X: home.X, Y: home.Y, PlanetID: home.ID, Warp: g.FleetStats(f).IdealWarp}}
			}
		}
		for i := 1; i < len(atHome); i++ {
			_ = g.mergeAI(atHome[0], atHome[i])
		}
		if len(atHome) > 0 {
			f := atHome[0]
			fs := g.FleetStats(f)
			threshold := 3 + g.Turn/15
			if fs.Ships >= threshold {
				var enemies []*Planet
				for _, pl := range g.Planets {
					if in := p.Intel[pl.ID]; in != nil && in.Owner >= 0 && in.Owner != p.ID {
						enemies = append(enemies, pl)
					}
				}
				if t := g.aiNearest(f, enemies, nil, func(pl *Planet) float64 {
					return -float64(p.Intel[pl.ID].Defenses) * 3
				}); t != nil {
					f.Waypoints = []Waypoint{{X: t.X, Y: t.Y, PlanetID: t.ID, Warp: fs.IdealWarp}}
				} else if rng.Intn(4) == 0 {
					// Patrol a random owned world.
					var own []*Planet
					for _, pl := range g.Planets {
						if pl.Owner == p.ID {
							own = append(own, pl)
						}
					}
					t := own[rng.Intn(len(own))]
					f.Waypoints = []Waypoint{{X: t.X, Y: t.Y, PlanetID: t.ID, Warp: fs.IdealWarp}}
				}
			}
		}
	}
	// Warships sitting at a depopulated enemy target: go home.
	for _, f := range warFleets {
		if len(f.Waypoints) == 0 && home != nil {
			if pl := g.PlanetAt(f.X, f.Y); pl != nil && pl.Owner != p.ID && pl.Owner < 0 {
				f.Waypoints = []Waypoint{{X: home.X, Y: home.Y, PlanetID: home.ID, Warp: g.FleetStats(f).IdealWarp}}
			}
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
