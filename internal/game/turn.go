package game

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strconv"
	"strings"
)

// ReadyForTurn reports whether every active human has submitted.
func (g *Game) ReadyForTurn() bool {
	if g.Status != StatusActive {
		return false
	}
	humans := 0
	for _, p := range g.Players {
		if p.IsAI || p.Eliminated {
			continue
		}
		humans++
		if !p.Submitted {
			return false
		}
	}
	return humans > 0
}

// GenerateTurn advances the game by one turn.
func (g *Game) GenerateTurn() {
	if g.Status != StatusActive {
		return
	}
	rng := rand.New(rand.NewSource(g.Settings.Seed + int64(g.Turn)*7919))
	for _, p := range g.Players {
		p.Messages = nil
	}
	g.Battles = nil
	for _, p := range g.Players {
		if p.IsAI && !p.Eliminated {
			g.runAI(p)
		}
	}
	g.unseen = g.unseenCloaked()
	g.moveFleets()
	g.resolveCombat(rng)
	g.unseen = nil
	g.bombPlanets()
	g.blightPlanets()
	g.repairStations()
	g.progressShipRefits()
	g.arrivalTasks()
	g.mining()
	g.production()
	g.growth()
	g.refuel()
	g.removeDeadFleets()
	g.Turn++
	g.updateIntel()
	g.reportSightings()
	g.checkElimination()
	g.updateScores()
	for _, p := range g.Players {
		p.Submitted = false
	}
	g.resetDeadline()
}

// ---- Movement ----

// unseenCloaked lists, for each cloaked fleet, the empires whose scanners
// can't detect it right now.
func (g *Game) unseenCloaked() map[int]map[int]bool {
	out := map[int]map[int]bool{}
	sc := map[int][][3]float64{}
	for _, f := range g.Fleets {
		if g.FleetStats(f).Stealth == 0 {
			continue
		}
		for _, p := range g.Players {
			if p.ID == f.Owner || p.Eliminated {
				continue
			}
			if _, ok := sc[p.ID]; !ok {
				sc[p.ID] = g.scanners(p)
			}
			if _, d := g.fleetSeen(p, sc[p.ID], f); !d {
				if out[f.ID] == nil {
					out[f.ID] = map[int]bool{}
				}
				out[f.ID][p.ID] = true
			}
		}
	}
	return out
}

// moveFleets moves every fleet, then records how far each moved, so other
// empires can see its heading and speed.
func (g *Game) moveFleets() {
	start := make(map[*Fleet][2]float64, len(g.Fleets))
	for _, f := range g.Fleets {
		start[f] = [2]float64{f.X, f.Y}
	}
	g.moveFleetsStep()
	for _, f := range g.Fleets {
		if s, ok := start[f]; ok {
			f.Move = [2]float64{f.X - s[0], f.Y - s[1]}
		} else {
			f.Move = [2]float64{}
		}
	}
}

func (g *Game) moveFleetsStep() {
	// Which fleets each empire can track this turn: what it saw at the start
	// of the turn, inside detection range.
	sc := map[int][][3]float64{}
	tracks := func(owner int, t *Fleet) bool {
		if t.Owner == owner {
			return true
		}
		s, ok := sc[owner]
		if !ok {
			s = g.scanners(g.Players[owner])
			sc[owner] = s
		}
		_, seen := g.fleetSeen(g.Players[owner], s, t)
		return seen
	}
	starts := map[*Fleet][2]float64{}
	for _, f := range g.Fleets {
		starts[f] = [2]float64{f.X, f.Y}
	}
	// Chasers move after everyone else, so they can steer for where their
	// target actually went.
	var chasers, movers []*Fleet
	for _, f := range g.Fleets {
		if len(f.Waypoints) == 0 || f.Refit != nil {
			continue
		}
		if wp := &f.Waypoints[0]; wp.FleetID != 0 {
			t := g.Fleet(wp.FleetID)
			if t != nil && t.ShipCount() > 0 && tracks(f.Owner, t) {
				chasers = append(chasers, f)
				continue
			}
			if t != nil && t.ShipCount() > 0 {
				g.Players[f.Owner].Message(fmt.Sprintf("%s lost track of %s and is heading for its last known position.",
					f.Name, g.FleetLabel(t, f.Owner)))
			}
			wp.FleetID = 0
		}
		movers = append(movers, f)
	}
	for _, f := range movers {
		g.moveFleet(f)
	}
	g.chase(chasers, starts)
}

// chase moves fleets whose first waypoint is another fleet. A chaser that
// can reach a point on its target's path this turn catches it there: both
// stop and fight. Otherwise it steers for where the target is heading,
// judged from the target's last move.
func (g *Game) chase(chasers []*Fleet, starts map[*Fleet][2]float64) {
	caught := map[*Fleet]bool{}
	for _, f := range chasers {
		if caught[f] {
			continue // intercepted before it could move
		}
		wp := &f.Waypoints[0]
		t := g.Fleet(wp.FleetID)
		owner := g.Players[f.Owner]
		ex, ey := t.X, t.Y // where the target is now
		sx, sy := starts[t][0], starts[t][1]
		if caught[t] || t.Owner == f.Owner {
			sx, sy = ex, ey // already stopped (or a friend we just follow)
		}
		warp, reach := g.planLeg(f, wp, dist(f.X, f.Y, ex, ey))
		// Earliest moment (fraction of the turn) at which the chaser can be
		// where the target is.
		hit := -1.0
		for i := 0; i <= 100; i++ {
			k := float64(i) / 100
			px, py := sx+(ex-sx)*k, sy+(ey-sy)*k
			if dist(f.X, f.Y, px, py) <= reach*k+0.01 {
				hit = k
				break
			}
		}
		if hit >= 0 {
			mx, my := sx+(ex-sx)*hit, sy+(ey-sy)*hit
			if mx != ex || my != ey {
				// Stop the target short where we caught it; it gets back the
				// fuel for the rest of its leg.
				ts := g.FleetStats(t)
				back := dist(mx, my, ex, ey)
				if tw := len(t.Waypoints); tw > 0 && !ts.Ramscoop {
					w := t.Waypoints[0].Warp
					if w < 1 || w > ts.MaxWarp {
						w = ts.IdealWarp
					}
					t.Fuel = math.Min(float64(ts.FuelCap), t.Fuel+ts.FuelUse[w]*back)
				}
				t.X, t.Y = mx, my
			}
			if t.Owner != f.Owner {
				caught[t] = true
				owner.Message(fmt.Sprintf("%s intercepted %s.", f.Name, g.FleetLabel(t, f.Owner)))
				g.Players[t.Owner].Message(fmt.Sprintf("%s was intercepted by %s.", t.Name, g.FleetLabel(f, t.Owner)))
			}
			g.spendLeg(f, wp, warp, dist(f.X, f.Y, mx, my))
			f.X, f.Y = mx, my
			wp.X, wp.Y = mx, my
			if t.Owner == f.Owner {
				// Meeting a fleet of ours ends the order; tankers top it up
				// at the end of the turn.
				f.Waypoints = f.Waypoints[1:]
				owner.Message(fmt.Sprintf("%s met up with %s.", f.Name, t.Name))
			}
			continue
		}
		// Not in reach this turn: lead the target along its course.
		vx, vy := ex-sx, ey-sy
		ax, ay := ex, ey
		for n := 1; n <= 10; n++ {
			px, py := ex+vx*float64(n), ey+vy*float64(n)
			if dist(f.X, f.Y, px, py) <= reach*float64(n+1) {
				ax, ay = px, py
				break
			}
		}
		d := dist(f.X, f.Y, ax, ay)
		leg := math.Min(d, reach)
		g.spendLeg(f, wp, warp, leg)
		if d > 0 {
			f.X += (ax - f.X) / d * leg
			f.Y += (ay - f.Y) / d * leg
		}
		wp.X, wp.Y = ex, ey
	}
}

// planLeg picks the warp for a leg of length d toward wp, dropping it until
// the fleet can afford the fuel, and returns how far it can go this turn.
func (g *Game) planLeg(f *Fleet, wp *Waypoint, d float64) (int, float64) {
	fs := g.FleetStats(f)
	warp := wp.Warp
	if warp < 1 {
		warp = fs.IdealWarp
	}
	if warp > fs.MaxWarp {
		warp = fs.MaxWarp
	}
	if warp < 1 {
		warp = 1
	}
	for warp > 1 {
		leg := math.Min(d, float64(warp*warp))
		if fs.FuelUse[warp]*leg <= f.Fuel+0.0001 {
			break
		}
		warp--
	}
	return warp, float64(warp * warp)
}

// spendLeg burns the fuel for a leg and warns when fuel forced a slowdown.
func (g *Game) spendLeg(f *Fleet, wp *Waypoint, warp int, leg float64) {
	fs := g.FleetStats(f)
	f.Fuel -= fs.FuelUse[warp] * leg
	if f.Fuel < 0 {
		f.Fuel = 0
	}
	if warp < wp.Warp && wp.Warp > 0 {
		msg := fmt.Sprintf("%s is low on fuel and slowed to warp %d.", f.Name, warp)
		if warp == 1 {
			msg = fmt.Sprintf("%s is out of fuel and drifting at warp 1. Refuel at one of our planets.", f.Name)
		}
		g.Players[f.Owner].Message(msg)
	}
}

// moveFleet moves a fleet along its first waypoint for one turn.
func (g *Game) moveFleet(f *Fleet) {
	if f.Mining && f.Repeat {
		if site := g.Planet(f.MineSite); site != nil && dist(f.X, f.Y, site.X, site.Y) < 0.01 {
			return // mining until the hold is full
		}
	}
	wp := &f.Waypoints[0]
	if pl := g.Planet(wp.PlanetID); pl != nil {
		wp.X, wp.Y = pl.X, pl.Y
	}
	d := dist(f.X, f.Y, wp.X, wp.Y)
	if d < 0.01 {
		return // already here; arrival task will run
	}
	warp, reach := g.planLeg(f, wp, d)
	leg := math.Min(d, reach)
	g.spendLeg(f, wp, warp, leg)
	if leg >= d {
		f.X, f.Y = wp.X, wp.Y
	} else {
		f.X += (wp.X - f.X) / d * leg
		f.Y += (wp.Y - f.Y) / d * leg
	}
}

func (g *Game) refuel() {
	for _, f := range g.Fleets {
		if pl := g.PlanetAt(f.X, f.Y); pl != nil && (pl.Owner == f.Owner || g.dockServes(pl, f.Owner)) {
			f.Fuel = float64(g.FleetStats(f).FuelCap)
		} else if pl != nil && g.stationServes(pl, f.Owner) {
			// Any station of ours tops up a share of the tank each turn.
			fcap := float64(g.FleetStats(f).FuelCap)
			f.Fuel = math.Min(fcap, f.Fuel+fcap*StationRefuelPct/100)
		}
		if cap := float64(g.FleetStats(f).FuelCap); f.Fuel > cap {
			f.Fuel = cap
		}
	}
	g.tankerRefuel()
}

// tankerRefuel lets tanker fleets top up the owner's other fleets at the same
// location. A tanker keeps enough fuel to get back to the nearest friendly
// planet; give fuel beyond that with the manual refuel order.
func (g *Game) tankerRefuel() {
	for _, t := range g.Fleets {
		ts := g.FleetStats(t)
		if !ts.Tanker || t.Fuel <= 0 {
			continue
		}
		reserve := g.homeReserve(t, ts)
		avail := t.Fuel - reserve
		given, n := 0.0, 0
		short := ""
		for _, r := range g.Fleets {
			if r == t || r.Owner != t.Owner || dist(r.X, r.Y, t.X, t.Y) > 0.01 {
				continue
			}
			rs := g.FleetStats(r)
			if rs.Ramscoop {
				continue
			}
			want := float64(rs.FuelCap) - r.Fuel
			if avail <= 0.5 {
				if !rs.Tanker && want >= 0.5 && short == "" {
					short = r.Name
				}
				continue
			}
			if rs.Tanker {
				// Tankers don't trade loads back and forth, but a stranded one
				// gets enough to make it home.
				want = g.homeReserve(r, rs) + 5 - r.Fuel
			}
			give := math.Min(want, avail)
			if give < 0.5 {
				continue
			}
			r.Fuel += give
			t.Fuel -= give
			avail -= give
			given += give
			n++
		}
		if n > 0 {
			g.Players[t.Owner].Message(fmt.Sprintf("%s refuelled %d fleet%s with %.0f mg of fuel (%.0f mg left).", t.Name, n, plural(n), given, t.Fuel))
		}
		if short != "" {
			g.Players[t.Owner].Message(fmt.Sprintf("%s can't spare fuel for %s: it is keeping its %.0f mg to get home. Use ⛽ Refuel in its fleet panel to give it anyway.",
				t.Name, short, math.Min(t.Fuel, reserve)))
		}
	}
}

// homeReserve is the fuel a fleet needs to reach its owner's nearest planet at
// its efficient warp.
func (g *Game) homeReserve(f *Fleet, fs FleetStats) float64 {
	if fs.Ramscoop {
		return 0
	}
	best := -1.0
	for _, pl := range g.Planets {
		if pl.Owner != f.Owner {
			continue
		}
		if d := dist(f.X, f.Y, pl.X, pl.Y); best < 0 || d < best {
			best = d
		}
	}
	if best < 0 {
		return 0
	}
	return fs.FuelUse[fs.IdealWarp] * best
}

// ---- Arrival tasks ----

func (g *Game) arrivalTasks() {
	for _, f := range g.Fleets {
		if len(f.Waypoints) == 0 || f.ShipCount() == 0 {
			continue
		}
		wp := f.Waypoints[0]
		if wp.FleetID != 0 {
			// A chase lasts until the target is gone.
			if t := g.Fleet(wp.FleetID); t == nil || t.ShipCount() == 0 {
				f.Waypoints = f.Waypoints[1:]
				g.Players[f.Owner].Message(fmt.Sprintf("%s: its target is destroyed or gone, so the chase is over.", f.Name))
			}
			continue
		}
		if dist(f.X, f.Y, wp.X, wp.Y) > 0.01 {
			continue
		}
		if g.blockedTask(f, wp) {
			continue
		}
		f.Waypoints = f.Waypoints[1:]
		if f.Repeat {
			f.Waypoints = append(f.Waypoints, wp)
		}
		owner := g.Players[f.Owner]
		pl := g.Planet(wp.PlanetID)
		switch wp.Task {
		case TaskColonize:
			g.colonize(f, pl)
		case TaskMine:
			g.startMining(f, pl)
		case TaskStation:
			g.buildStation(f, pl)
		case TaskLoad:
			g.loadMinerals(f, pl, wp.Mineral)
		case TaskLoadCol:
			g.loadColonists(f, pl)
		case TaskUnload:
			if pl == nil {
				owner.Message(fmt.Sprintf("%s cannot unload in deep space.", f.Name))
			} else if pl.Owner == f.Owner {
				pl.Surface = pl.Surface.Add(f.Cargo.Minerals)
				pl.Pop += f.Cargo.Colonists * 100
				if !f.Repeat {
					owner.Message(fmt.Sprintf("%s unloaded cargo at %s.", f.Name, pl.Name))
				}
				f.Cargo = Cargo{}
			} else if pl.Owner < 0 {
				if s := g.StationAt(pl.ID); s != nil && s.Owner == f.Owner {
					g.unloadToStation(f, s)
				} else {
					pl.Surface = pl.Surface.Add(f.Cargo.Minerals)
					f.Cargo.Minerals = Minerals{}
					if f.Cargo.Colonists > 0 {
						owner.Message(fmt.Sprintf("%s dropped minerals at %s; colonists need a colonize order.", f.Name, pl.Name))
					}
				}
			} else {
				g.invade(f, pl)
			}
		}
	}
	g.removeDeadFleets()
}

// unloadToStation moves a fleet's minerals into our station's storage at a
// world nobody holds, as far as the storage has room. What does not fit
// stays aboard, as do colonists.
func (g *Game) unloadToStation(f *Fleet, s *Station) {
	owner := g.Players[f.Owner]
	space := max(0, s.Cap-s.Stock.Total())
	moved := 0
	for i := range f.Cargo.Minerals {
		n := min(space, f.Cargo.Minerals[i])
		s.Stock[i] += n
		f.Cargo.Minerals[i] -= n
		space -= n
		moved += n
	}
	left := f.Cargo.Minerals.Total()
	switch {
	case left > 0:
		owner.Message(fmt.Sprintf("%s unloaded %d kT into %s; its storage is full (%d kT), so %d kT stay aboard.",
			f.Name, moved, s.Name, s.Cap, left))
	case !f.Repeat:
		owner.Message(fmt.Sprintf("%s unloaded %d kT into %s.", f.Name, moved, s.Name))
	}
	if f.Cargo.Colonists > 0 {
		owner.Message(fmt.Sprintf("%s kept its colonists aboard at %s; they need a colonize order.", f.Name, s.Name))
	}
}

// orbitHolder returns an armed fleet of another empire than owner in orbit
// at pl (after the turn's battles), or nil. Such a fleet blockades the world.
func (g *Game) orbitHolder(pl *Planet, owner int) *Fleet {
	if pl == nil {
		return nil
	}
	for _, o := range g.Fleets {
		if o.Owner != owner && o.ShipCount() > 0 && dist(o.X, o.Y, pl.X, pl.Y) < 0.01 && g.FleetStats(o).Damage > 0 {
			return o
		}
	}
	return nil
}

// blockedTask stops colonizing, station building and invading while enemy
// warships hold the orbit: ships that slipped away from the battle still
// can't land. A player's order waits and retries next turn; an AI drops it
// and picks another target.
func (g *Game) blockedTask(f *Fleet, wp Waypoint) bool {
	pl := g.Planet(wp.PlanetID)
	invading := wp.Task == TaskUnload && pl != nil && pl.Owner >= 0 && pl.Owner != f.Owner
	if wp.Task != TaskColonize && wp.Task != TaskStation && !invading {
		return false
	}
	holder := ""
	if h := g.orbitHolder(pl, f.Owner); h != nil {
		holder = g.FleetLabel(h, f.Owner)
	} else if st := g.StationAt(wp.PlanetID); pl != nil && st != nil && st.Owner != f.Owner && st.Design != nil && st.Design.Stats().Damage > 0 {
		// An armed enemy station holds its orbit just like warships.
		holder = "the " + g.Players[st.Owner].Name + " station " + st.Name
	}
	if holder == "" {
		return false
	}
	owner := g.Players[f.Owner]
	what := map[string]string{TaskColonize: "colonize", TaskStation: "build a station at", TaskUnload: "land troops on"}[wp.Task]
	if owner.IsAI {
		f.Waypoints = f.Waypoints[1:]
		return true
	}
	owner.Message(fmt.Sprintf("%s cannot %s %s while %s holds the orbit. It will try again next turn; clear the orbit or change its orders.",
		f.Name, what, pl.Name, holder))
	return true
}

func (g *Game) colonize(f *Fleet, pl *Planet) {
	owner := g.Players[f.Owner]
	if pl == nil {
		owner.Message(fmt.Sprintf("%s cannot colonize deep space.", f.Name))
		return
	}
	if pl.Owner >= 0 {
		owner.Message(fmt.Sprintf("%s cannot colonize %s: it is already inhabited.", f.Name, pl.Name))
		return
	}
	if pl.Asteroid {
		owner.Message(fmt.Sprintf("%s cannot colonize %s: asteroid fields can only be mined.", f.Name, pl.Name))
		return
	}
	if f.Cargo.Colonists <= 0 {
		owner.Message(fmt.Sprintf("%s has no colonists aboard to found a colony on %s.", f.Name, pl.Name))
		return
	}
	idx := -1
	for i, s := range f.Stacks {
		if d := owner.Design(s.DesignID); d != nil && d.Stats().CanColonize && s.Count > 0 {
			idx = i
			break
		}
	}
	if idx < 0 {
		owner.Message(fmt.Sprintf("%s has no colony module and cannot colonize %s.", f.Name, pl.Name))
		return
	}
	d := owner.Design(f.Stacks[idx].DesignID)
	f.Stacks[idx].Count--
	pl.Owner = owner.ID
	pl.Pop = f.Cargo.Colonists * 100
	pl.Surface = pl.Surface.Add(f.Cargo.Minerals)
	// The colony ship is scrapped to build the first installations.
	scrap := d.Stats().Cost.Minerals
	for i := range scrap {
		pl.Surface[i] += scrap[i] * 3 / 4
	}
	pl.Mines, pl.Factories, pl.Defenses = 0, 0, 0
	// Habitat modules land ready-built installations and reshape the world.
	prefab, terraform := 0, 0
	for _, id := range d.Slots {
		if c := ComponentByID(id); c != nil && c.Kind == KindColony {
			prefab += c.Prefab
			terraform = max(terraform, c.Terraform)
		}
	}
	pl.Mines, pl.Factories = prefab, prefab
	if terraform > 0 {
		for i := range pl.Env {
			diff := owner.Race.Ideal[i] - pl.Env[i]
			pl.Env[i] += max(-terraform, min(terraform, diff))
		}
	}
	pl.Queue = []QueueItem{{Kind: ItemAutoFactory, Count: 3}, {Kind: ItemAutoMines, Count: 3}}
	f.Cargo = Cargo{}
	h := owner.Habitability(pl.Env)
	owner.Message(fmt.Sprintf("A new colony has been founded on %s with %d colonists (habitability %d%%).", pl.Name, pl.Pop, h))
}

func (g *Game) invade(f *Fleet, pl *Planet) {
	attacker := g.Players[f.Owner]
	defender := g.Players[pl.Owner]
	if f.Cargo.Colonists <= 0 {
		attacker.Message(fmt.Sprintf("%s has no troops to land on %s.", f.Name, pl.Name))
		return
	}
	troops := float64(f.Cargo.Colonists * 100)
	f.Cargo.Colonists = 0
	defense := float64(pl.Pop) * (1 + 0.04*float64(pl.Defenses))
	troops *= 1 + 0.05*float64(attacker.Tech[FieldWeapons])
	if troops > defense {
		survivors := int((troops - defense) / (1 + 0.05*float64(attacker.Tech[FieldWeapons])))
		if survivors < 100 {
			survivors = 100
		}
		pl.Owner = attacker.ID
		pl.BlightLeft, pl.BlightTotal = 0, 0 // that damage was aimed at the old owner
		pl.Pop = survivors
		pl.Defenses = 0
		pl.Queue = nil
		pl.Homeworld = false
		attacker.Message(fmt.Sprintf("Our troops have captured %s from the %s! %d of our colonists survive.", pl.Name, defender.Name, survivors))
		defender.Message(fmt.Sprintf("%s has fallen to an invasion by %s!", pl.Name, g.FleetLabel(f, defender.ID)))
	} else {
		killed := int(troops / (1 + 0.04*float64(pl.Defenses)))
		pl.Pop -= killed
		if pl.Pop < 100 {
			pl.Pop = 100
		}
		attacker.Message(fmt.Sprintf("Our invasion of %s failed; all troops were lost.", pl.Name))
		defender.Message(fmt.Sprintf("We repelled an invasion of %s by %s, losing %d colonists.", pl.Name, g.FleetLabel(f, defender.ID), killed))
	}
}

// ---- Bombing ----

func (g *Game) bombPlanets() {
	for _, pl := range g.Planets {
		if pl.Owner < 0 || pl.Defenses > 0 {
			continue
		}
		damage := map[int]int{}
		bombers := map[int][]*Fleet{}
		for _, f := range g.Fleets {
			if f.Owner != pl.Owner && dist(f.X, f.Y, pl.X, pl.Y) < 0.01 {
				if d := g.FleetStats(f).Damage; d > 0 {
					damage[f.Owner] += d
					bombers[f.Owner] = append(bombers[f.Owner], f)
				}
			}
		}
		for att, dmg := range damage {
			if dmg <= 0 || pl.Owner < 0 {
				continue
			}
			killed := dmg * 20
			if killed > pl.Pop {
				killed = pl.Pop
			}
			lostInst := dmg / 60
			pl.Pop -= killed
			pl.Mines = max(0, pl.Mines-lostInst)
			pl.Factories = max(0, pl.Factories-lostInst)
			victim := g.Players[pl.Owner]
			a := g.Players[att]
			a.Message(fmt.Sprintf("Our ships bombarded %s, killing %d colonists.", pl.Name, killed))
			victim.Message(fmt.Sprintf("%s was bombarded by %s; %d colonists died.", pl.Name, g.fleetLabels(bombers[att], victim.ID), killed))
			if pl.Pop <= 0 {
				a.Message(fmt.Sprintf("%s has been depopulated.", pl.Name))
				victim.Message(fmt.Sprintf("We have lost %s.", pl.Name))
				g.abandon(pl)
			}
		}
	}
}

// blightPlanets lets fleets with bio-weapons over an enemy colony push its
// environment away from the owner's ideal. Planetary defenses halve it.
// Terraforming undoes it one point at a time.
func (g *Game) blightPlanets() {
	for _, pl := range g.Planets {
		victim := g.Player(pl.Owner)
		if victim == nil {
			continue
		}
		points := map[int]int{}
		carriers := map[int][]*Fleet{}
		for _, f := range g.Fleets {
			if f.Owner != pl.Owner && dist(f.X, f.Y, pl.X, pl.Y) < 0.01 {
				if b := g.FleetStats(f).Blight; b > 0 {
					points[f.Owner] += b
					carriers[f.Owner] = append(carriers[f.Owner], f)
				}
			}
		}
		for _, att := range sortedKeys(points) {
			n := points[att]
			if pl.Defenses > 0 {
				n /= 2
			}
			before := victim.Habitability(pl.Env)
			moved := 0
			for ; moved < n; moved++ {
				if !blightStep(pl, victim) {
					break
				}
			}
			if moved == 0 {
				continue
			}
			after := victim.Habitability(pl.Env)
			pl.Blighted = g.Turn
			pl.BlightLeft += moved
			pl.BlightTotal += moved
			a := g.Players[att]
			a.Message(fmt.Sprintf("Our bio-weapons blighted %s: habitability for %s fell from %d%% to %d%%.", pl.Name, victim.Name, before, after))
			victim.Message(fmt.Sprintf("⚠ %s was struck by bio-weapons from %s: habitability fell from %d%% to %d%%. Terraforming can repair it.", pl.Name, g.fleetLabels(carriers[att], victim.ID), before, after))
		}
	}
}

// blightStep moves a world one point away from the owner's ideal on the
// axis that hurts most: the one already furthest out (relative to the
// race's tolerance) that still has room to move. It reports false when
// every axis is at its limit.
func blightStep(pl *Planet, owner *Player) bool {
	tols := owner.EffectiveTolerance()
	best, bestScore, dir := -1, -1.0, 0
	for i := 0; i < NumEnv; i++ {
		ideal, v := owner.Race.Ideal[i], pl.Env[i]
		d := 1
		if v < ideal || (v == ideal && ideal > 50) {
			d = -1
		}
		if v+d < 0 || v+d > 100 {
			continue
		}
		score := math.Abs(float64(v-ideal)) / float64(max(1, tols[i]))
		if score > bestScore {
			best, bestScore, dir = i, score, d
		}
	}
	if best < 0 {
		return false
	}
	pl.Env[best] += dir
	return true
}

func (g *Game) abandon(pl *Planet) {
	pl.Owner = -1
	pl.Pop = 0
	pl.Mines, pl.Factories, pl.Defenses = 0, 0, 0
	pl.Queue = nil
	pl.Homeworld = false
	pl.HabWatch = nil
	pl.Blighted, pl.BlightLeft, pl.BlightTotal = 0, 0, 0
}

// ---- Production, mining and research ----

func (g *Game) production() {
	resources := make([]int, len(g.Players))
	for _, pl := range g.Planets {
		owner := g.Player(pl.Owner)
		if owner == nil {
			continue
		}
		// Mining.
		mined := g.MineOutput(pl)
		pl.Surface = pl.Surface.Add(mined)
		for i := range mined {
			if mined[i] > 0 && pl.Conc[i] > pl.MinConc() {
				// Concentration slowly decays as the crust is stripped.
				if g.Turn%max(1, 100*owner.DepleteMult()/max(1, mined[i])) == 0 {
					pl.Conc[i]--
				}
			}
		}
		res := g.PlanetResources(pl)
		research := res * owner.ResearchPct / 100
		avail := res - research
		leftover := g.buildQueue(pl, owner, avail)
		resources[owner.ID] += research + leftover
	}
	g.stationUpkeep(resources)
	g.dockProduction(resources)
	for _, p := range g.Players {
		if p.Eliminated {
			continue
		}
		g.research(p, resources[p.ID])
	}
}

// DockRate is the most resources an orbital dock spends per turn. They come
// out of the owner's research budget.
const DockRate = 40

// StationRefuelPct is the share of a fleet's tank that a station of ours
// without a dock refuels each turn. Docks and our worlds fill it.
const StationRefuelPct = 25

// dockServes reports whether an orbital dock at pl works for player id: the
// dock is theirs, nobody else holds the world, and no armed enemy fleet is
// there.
func (g *Game) dockServes(pl *Planet, id int) bool {
	s := g.StationAt(pl.ID)
	return s != nil && s.Dock && g.stationServes(pl, id)
}

// stationServes reports whether a station at pl works for player id: it is
// theirs, nobody else holds the world, and no armed enemy fleet is there.
func (g *Game) stationServes(pl *Planet, id int) bool {
	s := g.StationAt(pl.ID)
	if s == nil || s.Owner != id || (pl.Owner >= 0 && pl.Owner != id) {
		return false
	}
	for _, f := range g.Fleets {
		if f.Owner != id && dist(f.X, f.Y, pl.X, pl.Y) < 0.01 && g.FleetStats(f).Damage > 0 {
			return false
		}
	}
	return true
}

// dockProduction builds the ships queued at orbital docks. Each dock pays
// up to DockRate resources from its owner's research budget, and minerals
// from its storage (or from the surface when it orbits the owner's world).
func (g *Game) dockProduction(budget []int) {
	for _, s := range g.Stations {
		pl, owner := g.Planet(s.PlanetID), g.Player(s.Owner)
		if !s.Dock || len(s.Queue) == 0 || pl == nil || owner == nil || owner.Eliminated || !g.dockServes(pl, s.Owner) {
			continue
		}
		avail := min(DockRate, budget[owner.ID])
		yard := &Planet{ID: pl.ID, Name: s.Name, X: pl.X, Y: pl.Y, Owner: s.Owner, Surface: s.Stock, Queue: s.Queue}
		ownWorld := pl.Owner == s.Owner
		if ownWorld {
			yard.Surface = pl.Surface
		}
		left := g.buildQueue(yard, owner, avail)
		budget[owner.ID] -= avail - left
		s.Queue = yard.Queue
		if ownWorld {
			pl.Surface = yard.Surface
		} else {
			s.Stock = yard.Surface
		}
	}
}

func (g *Game) research(p *Player, points int) {
	pts := int(float64(points) * p.Race.SciMult)
	if p.ProjectProgress == nil {
		p.ProjectProgress = map[string]int{}
	}
	if p.Unlocked == nil {
		p.Unlocked = map[string]bool{}
	}
	// A chosen branch project gets points first; overflow goes to the field.
	if c := ComponentByID(p.Project); c != nil {
		if !p.CanResearch(c) {
			p.Project = ""
		} else {
			need := c.UnlockCost - p.ProjectProgress[c.ID]
			if pts < need {
				p.ProjectProgress[c.ID] += pts
				return
			}
			pts -= need
			delete(p.ProjectProgress, c.ID)
			p.Unlocked[c.ID] = true
			p.Project = ""
			p.Message(fmt.Sprintf("Breakthrough! Our engineers have developed the %s.", c.Name))
			g.announceOptions(p, c)
		}
	}
	field := p.Researching
	for pts > 0 {
		if field < 0 || field >= NumFields {
			field = 0
		}
		if p.Tech[field] >= MaxTechLevel {
			// Move to the lowest field still available.
			next := -1
			for i := 0; i < NumFields; i++ {
				if p.Tech[i] < MaxTechLevel && (next < 0 || p.Tech[i] < p.Tech[next]) {
					next = i
				}
			}
			if next < 0 {
				return
			}
			field = next
			p.Researching = next
		}
		need := ResearchCost(p.Tech[field]) - p.Progress[field]
		if pts < need {
			p.Progress[field] += pts
			return
		}
		pts -= need
		p.Progress[field] = 0
		p.Tech[field]++
		p.Message(fmt.Sprintf("Our scientists have reached %s level %d.", FieldNames[field], p.Tech[field]))
		for i := range Components {
			c := &Components[i]
			if c.Req.Field != field || c.Req.Level != p.Tech[field] || !p.raceAllows(c) {
				continue
			}
			if len(c.Parents) == 0 {
				p.Message(fmt.Sprintf("New component available: %s.", c.Name))
			} else if p.CanResearch(c) {
				p.Message(fmt.Sprintf("New research option: %s (%d points).", c.Name, c.UnlockCost))
			}
		}
		for _, h := range Hulls {
			if h.Req.Field == field && h.Req.Level == p.Tech[field] {
				p.Message(fmt.Sprintf("New hull available: %s.", h.Name))
			}
		}
	}
}

// announceOptions tells the player which branches a new component opened up.
func (g *Game) announceOptions(p *Player, parent *Component) {
	for i := range Components {
		c := &Components[i]
		for _, par := range c.Parents {
			if par == parent.ID && p.CanResearch(c) {
				p.Message(fmt.Sprintf("New research option: %s (%d points).", c.Name, c.UnlockCost))
			}
		}
	}
}

// ItemCost returns the cost of one unit of a queue item.
func ItemCost(owner *Player, it QueueItem) (BuildCost, bool) {
	switch it.Kind {
	case ItemAutoMines:
		return InstallationCosts[ItemMine], true
	case ItemAutoFactory:
		return InstallationCosts[ItemFactory], true
	case ItemAutoDefenses:
		return InstallationCosts[ItemDefense], true
	case ItemShip:
		d := owner.Design(it.DesignID)
		if d == nil {
			return BuildCost{}, false
		}
		return d.Stats().Cost, true
	}
	c, ok := InstallationCosts[it.Kind]
	return c, ok
}

func isAuto(kind string) bool {
	return kind == ItemAutoMines || kind == ItemAutoFactory || kind == ItemAutoDefenses
}

// unitsWanted returns how many more units an item can usefully build now.
func (g *Game) unitsWanted(pl *Planet, owner *Player, it QueueItem) int {
	cap := g.InstallationCap(pl, owner)
	switch it.Kind {
	case ItemMine, ItemAutoMines:
		return min(it.Count, cap-pl.Mines)
	case ItemFactory, ItemAutoFactory:
		return min(it.Count, cap-pl.Factories)
	case ItemDefense, ItemAutoDefenses:
		return min(it.Count, MaxDefenses-pl.Defenses)
	case ItemTerraform:
		if g.terraformAxis(pl, owner) < 0 {
			return 0
		}
		return it.Count
	}
	return it.Count
}

func (g *Game) terraformAxis(pl *Planet, owner *Player) int {
	best, bestD := -1, 0
	for i := 0; i < NumEnv; i++ {
		d := pl.Env[i] - owner.Race.Ideal[i]
		if d < 0 {
			d = -d
		}
		if d > bestD {
			best, bestD = i, d
		}
	}
	return best
}

// buildQueue spends resources on a planet's queue and returns leftovers.
func (g *Game) buildQueue(pl *Planet, owner *Player, avail int) int {
	defer g.reportTerraforming(pl, owner, pl.Env, owner.Habitability(pl.Env), findQueue(pl, ItemTerraform) != nil, pl.BlightLeft)()
	built := map[int]int{} // design id -> count built this turn
	var keep []QueueItem
	blocked := false
	for qi := range pl.Queue {
		it := pl.Queue[qi]
		if blocked {
			keep = append(keep, it)
			continue
		}
		cost, ok := ItemCost(owner, it)
		if !ok {
			continue // design deleted; drop item
		}
		want := g.unitsWanted(pl, owner, it)
		if isAuto(it.Kind) {
			// Auto items only build what can be afforded outright, and never block.
			for n := 0; n < want; n++ {
				if avail < cost.Resources || !hasMinerals(pl.Surface, cost.Minerals) {
					break
				}
				avail -= cost.Resources
				pl.Surface = pl.Surface.Sub(cost.Minerals)
				g.completeUnit(pl, owner, it, built)
			}
			keep = append(keep, it)
			continue
		}
		if want <= 0 {
			if it.Kind != ItemShip {
				continue // nothing useful left to build; drop
			}
		}
		for it.Count > 0 {
			// Pay as much as possible towards the current unit.
			needRes := cost.Resources - it.ResPaid
			pay := min(needRes, avail)
			it.ResPaid += pay
			avail -= pay
			for m := 0; m < NumMinerals; m++ {
				need := cost.Minerals[m] - it.MinPaid[m]
				p := min(need, pl.Surface[m])
				it.MinPaid[m] += p
				pl.Surface[m] -= p
			}
			if it.ResPaid < cost.Resources || it.MinPaid != cost.Minerals {
				blocked = true
				break
			}
			it.ResPaid, it.MinPaid = 0, Minerals{}
			it.Count--
			g.completeUnit(pl, owner, it, built)
			if it.Kind != ItemShip && g.unitsWanted(pl, owner, it) <= 0 {
				it.Count = 0
			}
		}
		if it.Count > 0 {
			keep = append(keep, it)
		}
	}
	pl.Queue = keep
	// Launch any ships built this turn as new fleets.
	ids := make([]int, 0, len(built))
	for id := range built {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	for _, id := range ids {
		d := owner.Design(id)
		n := built[id]
		f := g.newFleet(owner.ID, fmt.Sprintf("%s #%d", d.Name, g.NextFleetID+1), pl.X, pl.Y)
		f.Stacks = []Stack{{DesignID: id, Count: n}}
		fs := g.FleetStats(f)
		f.Fuel = float64(fs.FuelCap)
		if fs.CanColonize {
			load := min(fs.CargoCap, pl.Pop/2/100)
			f.Cargo.Colonists = load
			pl.Pop -= load * 100
		}
		owner.Message(fmt.Sprintf("%d × %s built at %s.", n, d.Name, pl.Name))
	}
	return avail
}

// reportTerraforming returns a function that, once the queue has run, tells
// the owner what terraforming did on pl this turn: which axes moved, the
// habitability change and any bio-weapon damage still to undo, or that the
// world is as close to ideal as it gets and the terraform order is done.
func (g *Game) reportTerraforming(pl *Planet, owner *Player, env [NumEnv]int, hab int, queued bool, blight int) func() {
	return func() {
		var moved []string
		for i := range env {
			if pl.Env[i] != env[i] {
				moved = append(moved, fmt.Sprintf("%s %d → %d", strings.ToLower(EnvNames[i]), env[i], pl.Env[i]))
			}
		}
		if len(moved) > 0 {
			msg := fmt.Sprintf("Terraforming on %s: %s. Habitability %d%% → %d%%.", pl.Name, strings.Join(moved, ", "), hab, owner.Habitability(pl.Env))
			if blight > 0 {
				if pl.BlightLeft == 0 {
					msg += " Bio-weapon damage fully repaired."
					pl.BlightTotal = 0
				} else {
					msg += fmt.Sprintf(" %d of %d points of bio-weapon damage repaired.", pl.BlightTotal-pl.BlightLeft, pl.BlightTotal)
				}
			}
			owner.Message(msg)
		}
		if queued && findQueue(pl, ItemTerraform) == nil && g.terraformAxis(pl, owner) < 0 {
			owner.Message(fmt.Sprintf("Terraforming on %s is complete: it is as close to our ideal as it can get (habitability %d%%).", pl.Name, owner.Habitability(pl.Env)))
			pl.BlightLeft, pl.BlightTotal = 0, 0
		}
	}
}

func hasMinerals(have, need Minerals) bool {
	for i := range have {
		if have[i] < need[i] {
			return false
		}
	}
	return true
}

func (g *Game) completeUnit(pl *Planet, owner *Player, it QueueItem, built map[int]int) {
	switch it.Kind {
	case ItemMine, ItemAutoMines:
		pl.Mines++
	case ItemFactory, ItemAutoFactory:
		pl.Factories++
	case ItemDefense, ItemAutoDefenses:
		pl.Defenses++
	case ItemTerraform:
		if ax := g.terraformAxis(pl, owner); ax >= 0 {
			if pl.Env[ax] < owner.Race.Ideal[ax] {
				pl.Env[ax]++
			} else {
				pl.Env[ax]--
			}
			if pl.BlightLeft > 0 {
				pl.BlightLeft--
			}
		}
	case ItemShip:
		built[it.DesignID]++
	}
}

// ---- Population ----

func (g *Game) growth() {
	for _, pl := range g.Planets {
		owner := g.Player(pl.Owner)
		if owner == nil {
			continue
		}
		maxPop := g.MaxPop(pl, owner)
		g.watchHabitability(pl, owner, maxPop)
		if maxPop <= 0 {
			h := owner.Habitability(pl.Env)
			die := int(float64(pl.Pop)*(0.05+float64(-h)/400)) + 100
			pl.Pop -= die
		} else if pl.Pop > maxPop {
			pl.Pop -= max(100, (pl.Pop-maxPop)/10)
		} else {
			crowd := 1 - float64(pl.Pop)/float64(maxPop)
			grow := float64(pl.Pop) * owner.GrowthRate() * crowd
			pl.Pop += int(grow)
			if pl.Pop > maxPop {
				pl.Pop = maxPop
			}
		}
		pl.Pop = pl.Pop / 100 * 100
		if pl.Pop <= 0 {
			owner.Message(fmt.Sprintf("The colony on %s has died out.", pl.Name))
			g.abandon(pl)
		}
	}
}

// watchHabitability warns a colony's owner, once, when the colony starts
// to shrink: it holds more people than the world supports, or the world has
// become unlivable (e.g. after a change to habitable ranges). The warning
// comes again only after the colony has recovered.
func (g *Game) watchHabitability(pl *Planet, owner *Player, maxPop int) {
	h := owner.Habitability(pl.Env)
	w := pl.HabWatch
	if w == nil || w.Owner != owner.ID {
		w = &HabWatch{Owner: owner.ID, Hab: h}
		pl.HabWatch = w
	}
	strain := ""
	switch {
	case maxPop <= 0:
		strain = "hostile"
	case pl.Pop > maxPop:
		strain = "over"
	}
	fell := ""
	if h < w.Hab {
		fell = fmt.Sprintf(" (habitability fell from %d%% to %d%%)", w.Hab, h)
	}
	if strain == "hostile" && w.Strain != "hostile" {
		owner.Message(fmt.Sprintf("⚠ %s is no longer livable for our people%s. Its %s colonists will die out in about %d turns unless moved.",
			pl.Name, fell, fmtPop(pl.Pop), turnsToDieOut(pl.Pop, h)))
	} else if strain == "over" && w.Strain == "" {
		owner.Message(fmt.Sprintf("⚠ %s can support only %s people%s but holds %s. It will lose about %s a turn until it fits.",
			pl.Name, fmtPop(maxPop), fell, fmtPop(pl.Pop), fmtPop(max(100, (pl.Pop-maxPop)/10))))
	}
	w.Hab, w.Strain = h, strain
}

// turnsToDieOut is how many turns a colony lasts on an unlivable world.
func turnsToDieOut(pop, hab int) int {
	n := 0
	for pop > 0 && n < 999 {
		pop -= int(float64(pop)*(0.05+float64(-hab)/400)) + 100
		pop = pop / 100 * 100
		n++
	}
	return n
}

// fmtPop writes a population with thousands separators.
func fmtPop(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// ---- Intel, elimination and score ----

func (g *Game) scanners(p *Player) [][3]float64 {
	var out [][3]float64
	for _, pl := range g.Planets {
		if pl.Owner == p.ID {
			out = append(out, [3]float64{pl.X, pl.Y, g.PlanetScanRange(pl)})
		}
	}
	for _, s := range g.Stations {
		if pl := g.Planet(s.PlanetID); s.Owner == p.ID && pl != nil {
			out = append(out, [3]float64{pl.X, pl.Y, float64(s.Scan)})
		}
	}
	for _, f := range g.Fleets {
		if f.Owner == p.ID {
			out = append(out, [3]float64{f.X, f.Y, float64(g.FleetStats(f).Scan)})
		}
	}
	return out
}

// DetectMult is how much farther than its scanner range a scanner detects
// fleets: far enough to see them as contacts (owner, rough size, heading),
// not to identify their ships.
const DetectMult = 2

// inDetect reports whether (x, y) is within detection range of a scanner.
func inDetect(sc [][3]float64, x, y float64) bool {
	for _, s := range sc {
		if dist(s[0], s[1], x, y) <= s[2]*DetectMult+0.01 {
			return true
		}
	}
	return false
}

// ShipsEstimate is how a contact's size reads at detection range: a band,
// and its lower bound.
func ShipsEstimate(n int) (string, int) {
	for _, b := range []struct {
		lo, hi int
	}{{1, 1}, {2, 4}, {5, 9}, {10, 19}, {20, 49}} {
		if n <= b.hi {
			if b.lo == b.hi {
				return fmt.Sprint(b.lo), b.lo
			}
			return fmt.Sprintf("%d–%d", b.lo, b.hi), b.lo
		}
	}
	return "50+", 50
}

// FleetStealth is how far f's stealth shrinks viewer's scanner ranges
// against it (0 to 1), after the viewer's Electronics cuts through.
func (g *Game) FleetStealth(viewer *Player, f *Fleet) float64 {
	s := g.FleetStats(f).Stealth - StealthPerElectronics*viewer.Tech[FieldElectronics]
	return float64(max(0, s)) / 100
}

// fleetSeen reports whether viewer, with scanners sc, sees fleet f in full
// (scanned) or only as a contact (detected). Stealth shrinks every scanner's
// range against the fleet.
func (g *Game) fleetSeen(viewer *Player, sc [][3]float64, f *Fleet) (scanned, detected bool) {
	if f.Owner == viewer.ID {
		return true, true
	}
	mult := 1 - g.FleetStealth(viewer, f)
	for _, s := range sc {
		d := dist(s[0], s[1], f.X, f.Y)
		if d <= s[2]*mult+0.01 {
			return true, true
		}
		if d <= s[2]*mult*DetectMult+0.01 {
			detected = true
		}
	}
	return false, detected
}

func inRange(sc [][3]float64, x, y float64) bool {
	for _, s := range sc {
		if dist(s[0], s[1], x, y) <= s[2]+0.01 {
			return true
		}
	}
	return false
}

func (g *Game) updateIntel() {
	for _, p := range g.Players {
		if p.Intel == nil {
			p.Intel = map[int]*PlanetIntel{}
		}
		sc := g.scanners(p)
		for _, pl := range g.Planets {
			if pl.Owner == p.ID || inRange(sc, pl.X, pl.Y) {
				p.Intel[pl.ID] = &PlanetIntel{Turn: g.Turn, Owner: pl.Owner, Pop: pl.Pop, Env: pl.Env,
					Conc: pl.Conc, Surface: pl.Surface, Mines: pl.Mines, Factories: pl.Factories, Defenses: pl.Defenses}
			}
		}
		// Foreign fleets: remember a scan for as long as the fleet stays
		// detected; forget it once it slips out of detection or is gone.
		known := map[int]*FleetIntel{}
		for _, f := range g.Fleets {
			if f.Owner == p.ID || f.ShipCount() == 0 {
				continue
			}
			switch scanned, detected := g.fleetSeen(p, sc, f); {
			case scanned:
				fs := g.FleetStats(f)
				known[f.ID] = &FleetIntel{Turn: g.Turn, Stacks: g.foreignStacks(f), Ships: f.ShipCount(), Mass: fs.Mass,
					Damage: fs.Damage, HP: fs.Armor + fs.Shield}
			case detected && p.FleetIntel[f.ID] != nil:
				known[f.ID] = p.FleetIntel[f.ID]
			}
		}
		p.FleetIntel = known
	}
}

func (g *Game) checkElimination() {
	alive := []*Player{}
	for _, p := range g.Players {
		if p.Eliminated {
			continue
		}
		has := false
		for _, pl := range g.Planets {
			if pl.Owner == p.ID {
				has = true
				break
			}
		}
		if !has {
			// A player with only ships left can still recolonize.
			for _, f := range g.Fleets {
				if f.Owner == p.ID && f.Cargo.Colonists > 0 && g.FleetStats(f).CanColonize {
					has = true
					break
				}
			}
		}
		if !has {
			p.Eliminated = true
			for _, o := range g.Players {
				o.Message(fmt.Sprintf("The %s have been eliminated from the galaxy.", p.Name))
			}
			for _, f := range g.Fleets {
				if f.Owner == p.ID {
					f.Stacks = nil
				}
			}
			continue
		}
		alive = append(alive, p)
	}
	g.removeDeadFleets()
	if len(alive) == 1 && len(g.Players) > 1 {
		g.Status = StatusFinished
		g.Winner = alive[0].ID
		for _, o := range g.Players {
			o.Message(fmt.Sprintf("The %s have conquered the galaxy and won the game!", alive[0].Name))
		}
	} else if len(alive) == 0 {
		g.Status = StatusFinished
	}
}

func (g *Game) updateScores() {
	for _, p := range g.Players {
		s := 0
		for _, pl := range g.Planets {
			if pl.Owner == p.ID {
				s += 10 + pl.Pop/10000 + g.PlanetResources(pl)/10
			}
		}
		for _, f := range g.Fleets {
			if f.Owner == p.ID {
				s += f.ShipCount()
			}
		}
		for _, t := range p.Tech {
			s += t * 2
		}
		p.Score = s
	}
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// ---- Ship mining ----

// startMining begins (or resumes) harvesting at a body.
func (g *Game) startMining(f *Fleet, pl *Planet) {
	owner := g.Players[f.Owner]
	switch {
	case pl == nil:
		owner.Message(fmt.Sprintf("%s has nothing to mine in deep space.", f.Name))
	case g.FleetStats(f).Mining == 0 && !g.ownStationAt(f.Owner, pl):
		owner.Message(fmt.Sprintf("%s has no mining equipment (and we have no station at %s to collect from).", f.Name, pl.Name))
	case g.FleetStats(f).CargoCap == 0:
		owner.Message(fmt.Sprintf("%s has no cargo hold to carry minerals.", f.Name))
	case pl.Owner == f.Owner:
		owner.Message(fmt.Sprintf("%s cannot mine %s: our own worlds are worked by planetary mines.", f.Name, pl.Name))
	case pl.Owner >= 0:
		owner.Message(fmt.Sprintf("%s cannot mine %s: it is inhabited.", f.Name, pl.Name))
	default:
		if (!f.Mining && !f.Repeat) || f.MineSite != pl.ID {
			owner.Message(fmt.Sprintf("%s began mining %s.", f.Name, pl.Name))
		}
		f.Mining, f.MineSite = true, pl.ID
		return
	}
	f.Mining = false
}

// Crust stripped per point of concentration lost: asteroids run out quickly.
const (
	planetWear   = 40
	asteroidWear = 10
)

// mining lets mining fleets holding position at their site harvest minerals.
// When the hold is full they haul the load to the nearest friendly world and
// come back.
func (g *Game) mining() {
	g.stationMining()
	for _, f := range g.Fleets {
		// A repeating route mines in place; otherwise a fleet mines only
		// while it holds position.
		if !f.Mining || (len(f.Waypoints) > 0 && !f.Repeat) {
			continue
		}
		owner := g.Players[f.Owner]
		pl := g.Planet(f.MineSite)
		if pl == nil || dist(f.X, f.Y, pl.X, pl.Y) > 0.01 {
			f.Mining = false
			continue
		}
		if pl.Owner >= 0 {
			owner.Message(fmt.Sprintf("%s stopped mining: %s has been settled.", f.Name, pl.Name))
			f.Mining = false
			if !f.Repeat {
				g.haulHome(f, false)
			}
			continue
		}
		fs := g.FleetStats(f)
		space := fs.CargoCap - f.Cargo.Total()
		// Collect from our station first.
		st := g.StationAt(pl.ID)
		if st != nil && st.Owner != f.Owner {
			st = nil
		}
		if st != nil && space > 0 && st.Stock.Total() > 0 {
			take := st.Stock
			if total := take.Total(); total > space {
				for i := range take {
					take[i] = take[i] * space / total
				}
			}
			for i := range take {
				st.Stock[i] -= take[i]
				f.Cargo.Minerals[i] += take[i]
			}
			space -= take.Total()
		}
		yield := g.MiningYield(f, pl)
		if total := yield.Total(); total > space && total > 0 {
			for i := range yield {
				yield[i] = yield[i] * space / total
			}
		}
		if yield.Total() == 0 && space > 0 && st == nil {
			owner.Message(fmt.Sprintf("%s is exhausted; %s stopped mining.", pl.Name, f.Name))
			f.Mining = false
			if !f.Repeat {
				g.haulHome(f, false)
			}
			continue
		}
		wear := planetWear
		if pl.Asteroid {
			wear = asteroidWear
		}
		wear *= owner.DepleteMult()
		for i, amt := range yield {
			// Loose surface minerals first, then the crust.
			loose := min(amt, pl.Surface[i])
			pl.Surface[i] -= loose
			pl.Dug[i] += amt - loose
			for pl.Dug[i] >= wear && pl.Conc[i] > pl.MinConc() {
				pl.Conc[i]--
				pl.Dug[i] -= wear
			}
			f.Cargo.Minerals[i] += amt
		}
		// Hold full (or too full for another turn's work): take it home.
		next := g.MiningYield(f, pl).Total()
		if st != nil {
			next += g.StationYield(st).Total()
		}
		if fs.CargoCap-f.Cargo.Total() < max(1, next/2) {
			if f.Repeat {
				f.Mining = false // the route takes it on from here
			} else {
				g.haulHome(f, true)
			}
		}
	}
}

// haulHome sends a fleet to unload at the nearest friendly world, and back to
// its mining site if andReturn.
func (g *Game) haulHome(f *Fleet, andReturn bool) {
	if f.Cargo.Minerals.Total() == 0 {
		return
	}
	var dock *Planet
	for _, pl := range g.Planets {
		if pl.Owner == f.Owner && (dock == nil || dist(f.X, f.Y, pl.X, pl.Y) < dist(f.X, f.Y, dock.X, dock.Y)) {
			dock = pl
		}
	}
	if dock == nil {
		return
	}
	warp := g.FleetStats(f).IdealWarp
	f.Waypoints = []Waypoint{{X: dock.X, Y: dock.Y, PlanetID: dock.ID, Warp: warp, Task: TaskUnload}}
	if site := g.Planet(f.MineSite); andReturn && site != nil {
		f.Waypoints = append(f.Waypoints, Waypoint{X: site.X, Y: site.Y, PlanetID: site.ID, Warp: warp, Task: TaskMine})
	}
}

// ---- Mining stations ----

func (g *Game) ownStationAt(owner int, pl *Planet) bool {
	s := g.StationAt(pl.ID)
	return s != nil && s.Owner == owner
}

// buildStation turns one station-kit ship in the fleet into a mining station.
func (g *Game) buildStation(f *Fleet, pl *Planet) {
	owner := g.Players[f.Owner]
	if pl == nil {
		owner.Message(fmt.Sprintf("%s cannot build a station in deep space: it needs a planet or asteroid field.", f.Name))
		return
	}
	if pl.Owner >= 0 && pl.Owner != f.Owner {
		owner.Message(fmt.Sprintf("%s cannot build a station at %s: another empire holds it.", f.Name, pl.Name))
		return
	}
	if g.deployStation(f, pl) {
		return
	}
	// Ships from before station hulls carry kits: a dock kit adds a dock to
	// our station here, or deploys a new one.
	defer g.convertStations()
	for i, st := range f.Stacks {
		d := owner.Design(st.DesignID)
		if d == nil || st.Count <= 0 || !d.Stats().Dock {
			continue
		}
		s := g.StationAt(pl.ID)
		switch {
		case s != nil && s.Owner != f.Owner:
			owner.Message(fmt.Sprintf("%s cannot build at %s: %s already orbits there.", f.Name, pl.Name, s.Name))
			return
		case s != nil && s.Dock:
			continue // already docked here; try a mining kit instead
		case s != nil:
			s.Dock = true
			s.MaxArmor += 300
			s.Armor += 300
			owner.Message(fmt.Sprintf("An orbital dock has been added to %s. It refuels our fleets and can build ships.", s.Name))
		default:
			ds := d.Stats()
			g.NextStationID++
			s = &Station{ID: g.NextStationID, Owner: f.Owner, Name: pl.Name + " Dock", PlanetID: pl.ID, Dock: true, Mining: ds.Mining * 2,
				Cap: 300 + ds.Cargo*2, Armor: 500 + ds.Armor, Scan: max(30, ds.Scan), Built: g.Turn}
			s.MaxArmor = s.Armor
			g.Stations = append(g.Stations, s)
			owner.Message(fmt.Sprintf("%s is operational. It refuels our fleets and can build ships.", s.Name))
		}
		f.Stacks[i].Count--
		f.removeEmptyStacks()
		return
	}
	if s := g.StationAt(pl.ID); s != nil {
		owner.Message(fmt.Sprintf("%s cannot build at %s: %s already orbits there.", f.Name, pl.Name, s.Name))
		return
	}
	for i, st := range f.Stacks {
		d := owner.Design(st.DesignID)
		if d == nil || st.Count <= 0 || !d.Stats().Station {
			continue
		}
		ds := d.Stats()
		g.NextStationID++
		s := &Station{ID: g.NextStationID, Owner: f.Owner, Name: pl.Name + " Station", PlanetID: pl.ID,
			Mining: ds.Mining * 2, Cap: 300 + ds.Cargo*2, Armor: 200 + ds.Armor, Scan: max(30, ds.Scan), Built: g.Turn}
		s.MaxArmor = s.Armor
		g.Stations = append(g.Stations, s)
		f.Stacks[i].Count--
		f.removeEmptyStacks()
		if f.ShipCount() == 0 {
			f.Mining = false
		}
		owner.Message(fmt.Sprintf("%s is operational, mining %d kT per mineral per turn at full concentration.", s.Name, s.Mining))
		return
	}
	owner.Message(fmt.Sprintf("%s has no packed station to deploy.", f.Name))
}

// stationMining runs every station: output goes straight onto the surface of
// our own worlds, and into the station's storage elsewhere.
func (g *Game) stationMining() {
	for _, s := range g.Stations {
		g.progressUpgrade(s)
	}
	for _, s := range g.Stations {
		pl := g.Planet(s.PlanetID)
		yield := g.StationYield(s)
		if pl == nil || yield.Total() == 0 {
			continue
		}
		if pl.Owner != s.Owner {
			space := s.Cap - s.Stock.Total()
			if total := yield.Total(); total > space {
				for i := range yield {
					yield[i] = yield[i] * max(0, space) / total
				}
			}
		}
		wear := planetWear
		if pl.Asteroid {
			wear = asteroidWear
		}
		wear *= g.Player(s.Owner).DepleteMult()
		for i, amt := range yield {
			pl.Dug[i] += amt
			for pl.Dug[i] >= wear && pl.Conc[i] > pl.MinConc() {
				pl.Conc[i]--
				pl.Dug[i] -= wear
			}
			if pl.Owner == s.Owner {
				pl.Surface[i] += amt
			} else {
				s.Stock[i] += amt
			}
		}
	}
}

// Repairs. Crews patch up a station's armor each turn no armed enemy is in
// its orbit: a tenth, or its repair bay's rate if that is faster. Damaged
// ships repair at our own worlds and working docks (shipyardRepair), and
// faster at a station with a repair bay; nowhere else. Attacks on stations
// and ships happen in battle.
const (
	stationRepair  = 10 // percent of a station's armor per turn
	shipyardRepair = 20 // percent of a ship's armor per turn
)

// hostileAt reports whether an armed fleet of another empire is at (x, y).
func (g *Game) hostileAt(owner int, x, y float64) bool {
	for _, f := range g.Fleets {
		if f.Owner != owner && dist(f.X, f.Y, x, y) < 0.01 && g.FleetStats(f).Damage > 0 {
			return true
		}
	}
	return false
}

// RepairRate is the percent of a ship's armor our ships at pl repair each
// turn: 0 when there's nowhere to repair or an armed enemy is in orbit.
func (g *Game) RepairRate(owner int, pl *Planet) int {
	if pl == nil {
		return 0
	}
	rate := 0
	if pl.Owner == owner || g.dockServes(pl, owner) {
		rate = shipyardRepair
	}
	if st := g.StationAt(pl.ID); st != nil && st.Owner == owner && st.Design != nil && (pl.Owner < 0 || pl.Owner == owner) {
		rate = max(rate, st.Design.Stats().Repair)
	}
	if rate > 0 && g.hostileAt(owner, pl.X, pl.Y) {
		return 0
	}
	return rate
}

func (g *Game) repairStations() {
	for _, s := range g.Stations {
		pl := g.Planet(s.PlanetID)
		if pl == nil || s.Armor >= s.MaxArmor || g.hostileAt(s.Owner, pl.X, pl.Y) {
			continue
		}
		rate := stationRepair
		if s.Design != nil {
			rate = max(rate, s.Design.Stats().Repair)
		}
		s.Armor = min(s.MaxArmor, s.Armor+max(1, s.MaxArmor*rate/100))
	}
	g.repairShips()
}

// repairShips fixes battle damage on our ships at our worlds, docks and
// repair bays.
func (g *Game) repairShips() {
	for _, f := range g.Fleets {
		owner := g.Player(f.Owner)
		if owner == nil {
			continue
		}
		var rate int
		checked := false
		for i := range f.Stacks {
			st := &f.Stacks[i]
			if st.TotalDamage() <= 0 {
				continue
			}
			if !checked {
				rate, checked = g.RepairRate(f.Owner, g.PlanetAt(f.X, f.Y)), true
			}
			d := owner.Design(st.DesignID)
			if rate == 0 || d == nil {
				continue
			}
			// Every ship fixes the same amount: its wear, then the lead
			// ship's extra damage.
			fix := max(1, d.Stats().Armor*rate/100)
			w := min(st.Wear, fix)
			st.Wear -= w
			st.Damage = max(0, st.Damage-fix+w)
		}
	}
}

// ---- Load tasks ----

// minColonistsLeft is the population a load task always leaves behind.
const minColonistsLeft = 5000

// loadMinerals fills the hold from one of our worlds, or from our station's
// storage at a remote site. mineral 0 takes all three in proportion to what
// is there; 1-3 takes only that one.
func (g *Game) loadMinerals(f *Fleet, pl *Planet, mineral int) {
	owner := g.Players[f.Owner]
	if pl == nil {
		owner.Message(fmt.Sprintf("%s has nothing to load in deep space.", f.Name))
		return
	}
	var src *Minerals
	switch st := g.StationAt(pl.ID); {
	case pl.Owner == f.Owner:
		src = &pl.Surface
	case st != nil && st.Owner == f.Owner:
		src = &st.Stock
	default:
		owner.Message(fmt.Sprintf("%s can only load at our own worlds and stations, not %s.", f.Name, pl.Name))
		return
	}
	space := g.FleetStats(f).CargoCap - f.Cargo.Total()
	if space <= 0 {
		if g.FleetStats(f).CargoCap == 0 {
			owner.Message(fmt.Sprintf("%s has no cargo hold.", f.Name))
		}
		return
	}
	var take Minerals
	if mineral >= 1 && mineral <= NumMinerals {
		take[mineral-1] = min(space, src[mineral-1])
	} else {
		take = *src
		if total := take.Total(); total > space {
			for i := range take {
				take[i] = take[i] * space / total
			}
		}
	}
	*src = src.Sub(take)
	f.Cargo.Minerals = f.Cargo.Minerals.Add(take)
	if !f.Repeat && take.Total() > 0 {
		owner.Message(fmt.Sprintf("%s loaded %d kT of minerals at %s.", f.Name, take.Total(), pl.Name))
	}
}

// loadColonists fills the hold with colonists from one of our worlds, always
// leaving at least minColonistsLeft behind.
func (g *Game) loadColonists(f *Fleet, pl *Planet) {
	owner := g.Players[f.Owner]
	if pl == nil || pl.Owner != f.Owner {
		owner.Message(fmt.Sprintf("%s can only load colonists at our own worlds.", f.Name))
		return
	}
	space := g.FleetStats(f).CargoCap - f.Cargo.Total()
	kt := min(space, max(0, pl.Pop-minColonistsLeft)/100)
	if kt <= 0 {
		return
	}
	pl.Pop -= kt * 100
	f.Cargo.Colonists += kt
	if !f.Repeat {
		owner.Message(fmt.Sprintf("%s took on %d colonists at %s.", f.Name, kt*100, pl.Name))
	}
}

// reportSightings warns each player when an armed enemy fleet comes within
// threatRange of one of their worlds, once per approach.
func (g *Game) reportSightings() {
	for _, p := range g.Players {
		if p.IsAI || p.Eliminated {
			continue
		}
		was := map[int]bool{}
		for _, id := range p.Sighted {
			was[id] = true
		}
		var now []int
		sc := g.scanners(p)
		for _, e := range g.aiVisibleEnemies(p) {
			f := e.Fleet
			if scanned, _ := g.fleetSeen(p, sc, f); !scanned {
				continue // tracked contacts get the contact warning instead
			}
			pl := g.aiNearestOwn(p, f.X, f.Y)
			if pl == nil {
				continue
			}
			d := dist(f.X, f.Y, pl.X, pl.Y)
			if d > threatRange {
				continue
			}
			now = append(now, f.ID)
			if was[f.ID] {
				continue
			}
			ships := g.FleetStats(f).Ships
			where := fmt.Sprintf("%.0f ly from %s", d, pl.Name)
			if d < 0.01 {
				where = "at " + pl.Name
			}
			p.Message(fmt.Sprintf("Enemy sighted: %s (%d armed ship%s) %s.", g.FleetLabel(f, p.ID), ships, plural(ships), where))
		}
		p.Sighted = now
		g.reportContacts(p)
	}
}

// reportContacts gives early warning of armed fleets detected beyond
// scanner range but within twice the threat range of our worlds, once per
// approach. Their ships stay unknown until they are scanned.
func (g *Game) reportContacts(p *Player) {
	sc := g.scanners(p)
	was := map[int]bool{}
	for _, id := range p.Contacts {
		was[id] = true
	}
	var now []int
	for _, f := range g.Fleets {
		scanned, detected := g.fleetSeen(p, sc, f)
		if f.Owner == p.ID || scanned || !detected || g.FleetStats(f).Damage == 0 {
			continue
		}
		pl := g.aiNearestOwn(p, f.X, f.Y)
		if pl == nil {
			continue
		}
		d := dist(f.X, f.Y, pl.X, pl.Y)
		if d > threatRange*DetectMult {
			continue
		}
		now = append(now, f.ID)
		if was[f.ID] {
			continue
		}
		size, _ := ShipsEstimate(f.ShipCount())
		move := "holding position"
		if f.Move != ([2]float64{}) {
			move = "heading " + compass(f.Move[0], f.Move[1])
		}
		p.Message(fmt.Sprintf("Contact: %s (%s ship%s, unidentified) detected %.0f ly from %s, %s.",
			g.FleetLabel(f, p.ID), size, plural(f.ShipCount()), d, pl.Name, move))
	}
	p.Contacts = now
}

// compass names the direction of (dx, dy) on the map, where y grows south.
func compass(dx, dy float64) string {
	dirs := []string{"east", "southeast", "south", "southwest", "west", "northwest", "north", "northeast"}
	return dirs[(int(math.Round(math.Atan2(dy, dx)/(math.Pi/4)))+8)%8]
}

// sortedKeys returns a map's int keys in order, for deterministic turns.
func sortedKeys(m map[int]int) []int {
	keys := make([]int, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	return keys
}
