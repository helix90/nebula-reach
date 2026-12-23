package game

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strings"
)

// Tactical combat: every ship stack (and a planet's defenses) is a token on
// a 2D battle field. Sides start about 10 units apart and close in at their
// battle speed. Each round tokens move, then every weapon fires at the
// nearest enemy within its range.

const (
	battleRounds   = 16
	battleStart    = 10.0 // distance between opposing sides at the start
	escapeDistance = 15.0 // unarmed ships this far from every armed enemy escape
	arenaRadius    = 15.0 // armed ships can't retreat beyond this
	defenseHP      = 80
	defenseDamage  = 8.0
	// Ships backing away while firing move slower than ships closing in, so
	// equally fast pursuers catch kiting ships.
	retreatSpeed = 0.5
	// Planetary batteries have big guns and power plants: they outrange
	// every ship weapon, so attackers have to close in and take the fire.
	defenseRange = 6.0
	// damageSpread is the share of armor damage that wears down every ship
	// in a stack rather than the lead ship alone.
	damageSpread = 0.5
)

// ---- Battle recordings for the replay viewer ----

// BattleUnit describes one combatant in a recorded battle.
type BattleUnit struct {
	Owner     int     `json:"owner"`
	Name      string  `json:"name"` // design name (owner only; others see the hull)
	Hull      string  `json:"hull"`
	Planet    bool    `json:"planet,omitempty"`
	Station   bool    `json:"station,omitempty"`
	Start     int     `json:"start"`
	Range     float64 `json:"range"`
	Speed     float64 `json:"speed"`
	ShieldMax float64 `json:"shieldMax"`
}

// UnitState is a unit's state at the end of a round.
type UnitState struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Count  int     `json:"n"`
	Shield float64 `json:"s"`
	Fled   bool    `json:"f,omitempty"`
}

// Shot is the combined fire of one weapon type from one unit at one target.
type Shot struct {
	From   int    `json:"from"`
	To     int    `json:"to"`
	Damage int    `json:"dmg"`
	Kills  int    `json:"kills,omitempty"`
	Class  string `json:"class"`
}

type BattleRound struct {
	Units []UnitState `json:"units"`
	Shots []Shot      `json:"shots,omitempty"`
	// Ambush marks the free opening round of cloaked fleets nobody saw.
	Ambush bool `json:"ambush,omitempty"`
}

// BattleRecord is a full replay of one battle. Rounds[0] is the deployment.
type BattleRecord struct {
	ID      int           `json:"id"`
	Turn    int           `json:"turn"`
	Where   string        `json:"where"`
	Players []int         `json:"players"`
	Units   []BattleUnit  `json:"units"`
	Rounds  []BattleRound `json:"rounds"`
}

func snapshot(units []*combatant) []UnitState {
	out := make([]UnitState, len(units))
	for i, u := range units {
		out[i] = UnitState{X: math.Round(u.x*100) / 100, Y: math.Round(u.y*100) / 100, Count: u.count,
			Shield: math.Round(u.shield), Fled: u.fled}
	}
	return out
}

// battleTrace, when set (in tests), observes each round of every battle.
var battleTrace func(round int, units []*combatant)

type weaponGroup struct {
	dmg      float64 // per weapon
	rng      float64
	class    string
	accuracy float64 // 0..1
	perShip  int
}

type combatant struct {
	owner     int
	fleet     *Fleet
	stack     int
	planet    *Planet
	station   *Station
	name      string
	hull      string
	x, y      float64
	speed     float64
	armor     float64 // per ship / per defense
	leadDmg   float64 // armor damage on the lead unit, on top of wear
	wear      float64 // armor damage on every unit
	shield    float64 // stack-wide shield pool
	shieldMax float64
	regen     float64
	weapons   []weaponGroup
	maxRange  float64
	count     int
	start     int
	fled      bool
	fired     bool
	// Damage this unit dealt, by target owner, and how much of it enemy
	// shields soaked up.
	dealtTo  map[int]float64
	absorbed float64
	ambush   bool // strikes first: cloaked, and no enemy here saw it coming
}

func (c *combatant) alive() bool { return c.count > 0 && !c.fled }
func (c *combatant) armed() bool { return len(c.weapons) > 0 }

func (c *combatant) dist(o *combatant) float64 { return math.Hypot(o.x-c.x, o.y-c.y) }

// hit applies damage; bypass is the fraction that ignores shields. It returns
// any damage left over after the whole stack is destroyed.
func (c *combatant) hit(dmg, bypass float64) float64 {
	toShield := dmg * (1 - bypass)
	absorbed := math.Min(c.shield, toShield)
	c.shield -= absorbed
	armorDmg := dmg - absorbed
	pool := float64(c.count)*(c.armor-c.wear) - c.leadDmg
	if armorDmg >= pool {
		c.count = 0
		c.leadDmg, c.wear = 0, 0
		return armorDmg - pool
	}
	// Part of the damage wears down every ship in the stack; the rest falls
	// on the lead ship, and destroys ships as each one's armor runs out.
	c.wear += armorDmg * damageSpread / float64(c.count)
	eff := c.armor - c.wear
	total := c.leadDmg + armorDmg*(1-damageSpread)
	kills := min(c.count-1, int(total/eff))
	c.count -= kills
	c.leadDmg = total - float64(kills)*eff
	return 0
}

func locKey(x, y float64) string {
	return fmt.Sprintf("%.1f,%.1f", math.Round(x*10)/10, math.Round(y*10)/10)
}

func (g *Game) resolveCombat(rng *rand.Rand) {
	type site struct {
		x, y   float64
		fleets []*Fleet
		planet *Planet
	}
	sites := map[string]*site{}
	var keys []string
	for _, f := range g.Fleets {
		k := locKey(f.X, f.Y)
		s := sites[k]
		if s == nil {
			s = &site{x: f.X, y: f.Y}
			sites[k] = s
			keys = append(keys, k)
		}
		s.fleets = append(s.fleets, f)
	}
	for _, k := range keys {
		s := sites[k]
		s.planet = g.PlanetAt(s.x, s.y)
		owners := map[int]bool{}
		armed := false
		for _, f := range s.fleets {
			owners[f.Owner] = true
			if g.FleetStats(f).Damage > 0 {
				armed = true
			}
		}
		if s.planet != nil && s.planet.Owner >= 0 && s.planet.Defenses > 0 {
			owners[s.planet.Owner] = true
			armed = true
		}
		if s.planet != nil {
			if st := g.StationAt(s.planet.ID); st != nil {
				owners[st.Owner] = true
				if st.Design != nil && st.Design.Stats().Damage > 0 {
					armed = true
				}
			}
		}
		if len(owners) < 2 || !armed {
			continue
		}
		g.battle(rng, s.x, s.y, s.fleets, s.planet)
	}
	g.removeDeadFleets()
}

func (g *Game) newShipCombatant(f *Fleet, idx int) *combatant {
	owner := g.Players[f.Owner]
	s := f.Stacks[idx]
	d := owner.Design(s.DesignID)
	if d == nil || s.Count <= 0 {
		return nil
	}
	ds := d.Stats()
	c := &combatant{owner: f.Owner, fleet: f, stack: idx, name: d.Name, hull: HullByID(d.Hull).Name, speed: ds.Speed,
		armor: float64(max(1, ds.Armor)), count: s.Count, start: s.Count}
	// Unrepaired damage from earlier battles is still there.
	c.wear = math.Min(float64(s.Wear), c.armor-1)
	c.leadDmg = math.Min(float64(s.Damage), c.armor-1-c.wear)
	if ds.Packed {
		// A packed station under tow can't fire or raise its shields.
		return c
	}
	shieldMult := 1 + 0.05*float64(owner.Tech[FieldEnergy])
	c.shieldMax = float64(ds.Shield) * shieldMult * float64(s.Count)
	c.shield = c.shieldMax
	c.regen = float64(ds.Regen) * shieldMult * float64(s.Count)
	c.weapons, c.maxRange = weaponGroups(owner, d, ds)
	return c
}

func (g *Game) battle(rng *rand.Rand, x, y float64, fleets []*Fleet, pl *Planet) {
	var units []*combatant
	for _, f := range fleets {
		for i := range f.Stacks {
			if c := g.newShipCombatant(f, i); c != nil {
				units = append(units, c)
			}
		}
	}
	if pl != nil && pl.Owner >= 0 && pl.Defenses > 0 {
		owner := g.Players[pl.Owner]
		w := float64(owner.Tech[FieldWeapons])
		units = append(units, &combatant{owner: pl.Owner, planet: pl, name: pl.Name + " defenses", hull: "Planetary defenses",
			armor: defenseHP * (1 + 0.1*float64(owner.Tech[FieldEnergy])), count: pl.Defenses, start: pl.Defenses,
			weapons:  []weaponGroup{{dmg: defenseDamage * (1 + 0.1*w), rng: defenseRange + w/4, class: ClassKinetic, accuracy: 1, perShip: 1}},
			maxRange: defenseRange + w/4})
	}
	var station *combatant
	if pl != nil {
		if st := g.StationAt(pl.ID); st != nil && g.Player(st.Owner) != nil {
			station = g.newStationCombatant(st)
			units = append(units, station)
		}
	}

	// Cloaked armed fleets that every other empire in the battle failed to
	// detect at the start of the turn get the ambush.
	present := map[int]bool{}
	for _, u := range units {
		present[u.owner] = true
	}
	for _, u := range units {
		if u.fleet == nil || !u.armed() || g.unseen[u.fleet.ID] == nil {
			continue
		}
		u.ambush = true
		for o := range present {
			if o != u.owner && !g.unseen[u.fleet.ID][o] {
				u.ambush = false
			}
		}
	}

	// Deploy sides. A defended planet sits at the centre with its owner's
	// ships; everyone else arrives from evenly spaced directions.
	var sides []int
	seen := map[int]bool{}
	centre := -1
	if pl != nil && pl.Owner >= 0 && pl.Defenses > 0 {
		centre = pl.Owner
	} else if station != nil {
		centre = station.owner
	}
	for _, u := range units {
		if !seen[u.owner] {
			seen[u.owner] = true
			if u.owner != centre {
				sides = append(sides, u.owner)
			}
		}
	}
	sort.Ints(sides)
	radius := battleStart / 2
	if centre >= 0 {
		radius = battleStart
	}
	offset := rng.Float64() * 2 * math.Pi
	pos := map[int][2]float64{}
	for i, o := range sides {
		a := offset + 2*math.Pi*float64(i)/float64(len(sides))
		if len(sides) == 1 && centre < 0 {
			a = offset
		}
		pos[o] = [2]float64{radius * math.Cos(a), radius * math.Sin(a)}
	}
	for _, u := range units {
		if u.owner != centre {
			p := pos[u.owner]
			u.x, u.y = p[0]+rng.Float64()*0.4-0.2, p[1]+rng.Float64()*0.4-0.2
		}
	}
	if station != nil && station.owner == centre {
		// The station orbits just off the planet.
		station.x = 1.5
	}

	rec := &BattleRecord{ID: len(g.Battles) + 1, Turn: g.Turn, Where: fmt.Sprintf("deep space (%.0f, %.0f)", x, y)}
	if pl != nil {
		rec.Where = pl.Name
	}
	index := map[*combatant]int{}
	inBattle := map[int]bool{}
	for i, u := range units {
		index[u] = i
		rec.Units = append(rec.Units, BattleUnit{Owner: u.owner, Name: u.name, Hull: u.hull, Planet: u.planet != nil, Station: u.station != nil,
			Start: u.start, Range: u.maxRange, Speed: u.speed, ShieldMax: math.Round(u.shieldMax)})
		if !inBattle[u.owner] {
			inBattle[u.owner] = true
			rec.Players = append(rec.Players, u.owner)
		}
	}
	sort.Ints(rec.Players)
	rec.Rounds = append(rec.Rounds, BattleRound{Units: snapshot(units)})

	// fireRound has every living unit (or those only picks) shoot once, and
	// returns the round's shots.
	fireRound := func(only func(*combatant) bool) []Shot {
		type shotKey struct {
			from, to int
			class    string
		}
		fire := map[shotKey]*Shot{}
		var fireOrder []shotKey
		shots := map[*combatant]int{}
		for _, u := range units {
			if u.alive() && (only == nil || only(u)) {
				shots[u] = u.count
			}
		}
		for _, i := range rng.Perm(len(units)) {
			u := units[i]
			n := shots[u]
			if n == 0 {
				continue
			}
			for _, w := range u.weapons {
				dmg := w.dmg * float64(w.perShip*n)
				bypass := 0.0
				if w.class == ClassMissile {
					dmg *= w.accuracy
					bypass = 0.5
				}
				for dmg > 0.01 {
					t := nearestEnemy(u, units, w.rng)
					if t == nil {
						break
					}
					u.fired = true
					d := dmg
					if w.class == ClassBeam {
						// Beams lose up to 30% of their punch at maximum range.
						d *= 1 - 0.3*math.Min(1, u.dist(t)/math.Max(w.rng, 0.1))
					}
					before := t.count
					shieldBefore := t.shield
					over := t.hit(d, bypass)
					if u.dealtTo == nil {
						u.dealtTo = map[int]float64{}
					}
					u.dealtTo[t.owner] += d - over
					u.absorbed += shieldBefore - t.shield
					k := shotKey{index[u], index[t], w.class}
					sh := fire[k]
					if sh == nil {
						sh = &Shot{From: k.from, To: k.to, Class: w.class}
						fire[k] = sh
						fireOrder = append(fireOrder, k)
					}
					sh.Damage += int(math.Round(d - over))
					sh.Kills += before - t.count
					if over <= 0 {
						break
					}
					dmg = over
				}
			}
		}
		var out []Shot
		for _, k := range fireOrder {
			out = append(out, *fire[k])
		}
		return out
	}

	// Ambush: cloaked fleets no enemy here saw coming close in unopposed
	// and fire a free round before anyone can react.
	ambush := false
	for _, u := range units {
		if u.ambush && u.armed() {
			ambush = true
			if t := nearestEnemy(u, units, math.MaxFloat64); t != nil {
				if d, want := u.dist(t), u.maxRange*0.95; d > want {
					u.x, u.y = t.x+(u.x-t.x)*want/d, t.y+(u.y-t.y)*want/d
				}
			}
		}
	}
	if ambush && battleContinues(units) {
		shots := fireRound(func(u *combatant) bool { return u.ambush })
		rec.Rounds = append(rec.Rounds, BattleRound{Units: snapshot(units), Shots: shots, Ambush: true})
	}

	rounds := 0
	for round := 1; round <= battleRounds; round++ {
		if !battleContinues(units) {
			break
		}
		rounds = round
		for _, u := range units {
			if u.alive() {
				u.shield = math.Min(u.shieldMax, u.shield+u.regen)
			}
		}
		// Movement is decided from the positions at the start of the round.
		type move struct {
			u       *combatant
			x, y    float64
			retreat bool
		}
		var moves []move
		for _, u := range units {
			if !u.alive() || u.planet != nil || u.station != nil || u.speed <= 0 {
				continue
			}
			nx, ny, back := u.tactic(units)
			moves = append(moves, move{u, nx, ny, back})
		}
		for _, m := range moves {
			m.u.x, m.u.y = m.x, m.y
			// The battlefield has an edge: armed ships can't retreat forever.
			// Pursuers may cross it to run down ships fleeing past it.
			if r := math.Hypot(m.u.x, m.u.y); m.u.armed() && m.retreat && r > arenaRadius {
				m.u.x, m.u.y = m.u.x*arenaRadius/r, m.u.y*arenaRadius/r
			}
		}
		// Unarmed ships escape once they have outrun every armed enemy:
		// faster pursuers catch them, equally fast ones keep their distance.
		for _, m := range moves {
			if !m.u.armed() && clearOfArmedEnemies(m.u, units) {
				m.u.fled = true
			}
		}
		shots := fireRound(nil)
		rec.Rounds = append(rec.Rounds, BattleRound{Units: snapshot(units), Shots: shots})
		if battleTrace != nil {
			battleTrace(round, units)
		}
	}

	g.Battles = append(g.Battles, rec)
	g.reportBattle(x, y, pl, units, rounds)
}

// clearOfArmedEnemies reports whether u is at least escapeDistance from
// every living armed enemy.
func clearOfArmedEnemies(u *combatant, units []*combatant) bool {
	for _, t := range units {
		if t.alive() && t.armed() && t.owner != u.owner && u.dist(t) < escapeDistance {
			return false
		}
	}
	return true
}

// battleContinues reports whether some armed unit still has a living enemy.
func battleContinues(units []*combatant) bool {
	for _, a := range units {
		if !a.alive() || !a.armed() {
			continue
		}
		for _, b := range units {
			if b.alive() && b.owner != a.owner {
				return true
			}
		}
	}
	return false
}

func nearestEnemy(u *combatant, units []*combatant, within float64) *combatant {
	var best *combatant
	bd := math.MaxFloat64
	for _, t := range units {
		if !t.alive() || t.owner == u.owner {
			continue
		}
		if d := u.dist(t); d <= within+1e-9 && d < bd {
			best, bd = t, d
		}
	}
	return best
}

// tactic returns where a unit wants to move this round, and whether it is
// backing away from an armed enemy. Ships defending alongside their own
// planet's batteries or station hold inside its umbrella (see anchor).
func (u *combatant) tactic(units []*combatant) (float64, float64, bool) {
	x, y, back := u.freeTactic(units)
	a, leash := u.anchor(units)
	if a == nil {
		return x, y, back
	}
	if d := math.Hypot(x-a.x, y-a.y); d > leash {
		// Stop at the edge of the umbrella, or, if pushed outside it, head
		// back in at full speed.
		if math.Hypot(u.x-a.x, u.y-a.y) <= leash+1e-9 {
			x, y = a.x+(x-a.x)*leash/d, a.y+(y-a.y)*leash/d
		} else if cd := math.Hypot(u.x-a.x, u.y-a.y); cd > 1e-9 {
			f := math.Min(u.speed, cd-leash) / cd
			x, y = u.x+(a.x-u.x)*f, u.y+(a.y-u.y)*f
		}
	}
	return x, y, back
}

// anchor finds the planetary defenses or station that an armed ship should
// fight under, and how far from it the ship may go: no further than keeps
// both what it shoots at and whatever can shoot back inside the anchor's
// range, so the heavier guns join every exchange. None while an armed enemy outranges the
// anchor (holding would only let it shell us), once the anchor is
// destroyed, when only unarmed enemies are left to run down, or when the
// nearest threat outranges us but is slower: then we charge and run it down
// rather than let it snipe from the edge of the guns' reach.
func (u *combatant) anchor(units []*combatant) (*combatant, float64) {
	if !u.armed() {
		return nil, 0
	}
	var a, threat *combatant
	enemyArmed, enemyRange := false, 0.0
	for _, t := range units {
		if !t.alive() || !t.armed() {
			continue
		}
		if t.owner != u.owner {
			enemyArmed = true
			enemyRange = math.Max(enemyRange, t.maxRange)
			if threat == nil || u.dist(t) < u.dist(threat) {
				threat = t
			}
		} else if (t.planet != nil || t.station != nil) && (a == nil || t.maxRange > a.maxRange) {
			a = t
		}
	}
	if a == nil || !enemyArmed || enemyRange > a.maxRange+1e-9 {
		return nil, 0
	}
	if threat.maxRange > u.maxRange+0.25 && u.speed > threat.speed+0.01 {
		return nil, 0
	}
	return a, math.Max(0, a.maxRange-math.Max(u.maxRange, enemyRange))
}

// freeTactic is how an armed ship manoeuvres on its own: close to its range
// of the nearest enemy, kiting anything it outranges.
func (u *combatant) freeTactic(units []*combatant) (float64, float64, bool) {
	var target, threat *combatant
	td, thd := math.MaxFloat64, math.MaxFloat64
	for _, t := range units {
		if !t.alive() || t.owner == u.owner {
			continue
		}
		d := u.dist(t)
		if d < td {
			target, td = t, d
		}
		if t.armed() && d < thd {
			threat, thd = t, d
		}
	}
	step := func(toward *combatant, dist float64) (float64, float64) {
		d := u.dist(toward)
		if d < 1e-9 {
			return u.x, u.y
		}
		f := dist / d
		return u.x + (toward.x-u.x)*f, u.y + (toward.y-u.y)*f
	}
	if !u.armed() {
		// Non-combatants run from the nearest armed enemy (or the centre).
		if threat == nil {
			return u.x, u.y, false
		}
		x, y := step(threat, -u.speed)
		return x, y, true
	}
	if target == nil {
		return u.x, u.y, false
	}
	want := u.maxRange * 0.95
	// Kite: if we outrange the nearest threat and it can reach us, back off
	// while keeping it inside our range.
	if threat != nil && u.maxRange > threat.maxRange+0.25 && thd <= threat.maxRange+threat.speed+0.01 {
		if back := math.Min(u.speed*retreatSpeed, want-thd); back > 0 {
			x, y := step(threat, -back)
			return x, y, true
		}
		return u.x, u.y, false
	}
	// Pursue. A target that outranges us (or is fleeing) will back away, so
	// lead it by its speed.
	lead := 0.0
	if !target.armed() || target.maxRange > u.maxRange+0.25 {
		lead = target.speed
	}
	if move := td - want + lead; move > 0 {
		x, y := step(target, math.Min(u.speed, move))
		return x, y, false
	}
	return u.x, u.y, false
}

func (g *Game) reportBattle(x, y float64, pl *Planet, units []*combatant, rounds int) {
	lost := map[int][]string{}
	killed := map[int]int{}
	fled := map[int][]string{}
	participants := map[int]bool{}
	for _, u := range units {
		participants[u.owner] = true
	}
	for _, u := range units {
		dead := u.start - u.count
		switch {
		case u.planet != nil:
			u.planet.Defenses = u.count
		case u.station != nil:
			if u.count == 0 {
				g.removeStation(u.station)
			} else {
				u.station.Armor = max(1, int(math.Round(float64(u.station.MaxArmor)-u.wear-u.leadDmg)))
			}
		default:
			st := &u.fleet.Stacks[u.stack]
			st.Count = u.count
			st.Wear, st.Damage = 0, 0
			if u.count > 0 {
				st.Wear = int(math.Round(math.Min(u.wear, u.armor-1)))
				st.Damage = int(math.Round(math.Min(u.leadDmg, u.armor-1-float64(st.Wear))))
			}
		}
		if u.fled {
			fled[u.owner] = append(fled[u.owner], fmt.Sprintf("%d × %s", u.count, u.name))
		}
		if dead <= 0 {
			continue
		}
		if u.planet != nil {
			lost[u.owner] = append(lost[u.owner], fmt.Sprintf("%d defenses on %s", dead, u.planet.Name))
		} else if u.station != nil {
			lost[u.owner] = append(lost[u.owner], "the station "+u.name)
		} else {
			lost[u.owner] = append(lost[u.owner], fmt.Sprintf("%d × %s", dead, u.name))
		}
		for o := range participants {
			if o != u.owner {
				killed[o] += dead
			}
		}
	}
	where := fmt.Sprintf("deep space (%.0f, %.0f)", x, y)
	if pl != nil {
		where = pl.Name
	}
	var ids []int
	for o := range participants {
		ids = append(ids, o)
	}
	sort.Ints(ids)
	var names []string
	for _, o := range ids {
		names = append(names, g.Players[o].Name)
	}
	for _, o := range ids {
		msg := fmt.Sprintf("Battle at %s between %s (%d rounds).", where, strings.Join(names, ", "), rounds)
		if l := lost[o]; len(l) > 0 {
			msg += " We lost " + strings.Join(l, ", ") + "."
		} else {
			msg += " We suffered no losses."
		}
		msg += fmt.Sprintf(" Enemy units destroyed: %d.", killed[o])
		var enemies []*Fleet
		seen := map[*Fleet]bool{}
		for _, u := range units {
			if u.fleet != nil && u.owner != o && !seen[u.fleet] {
				seen[u.fleet] = true
				enemies = append(enemies, u.fleet)
			}
		}
		if len(enemies) > 0 {
			msg += " Enemy fleets: " + g.fleetLabels(enemies, o) + "."
		}
		if f := fled[o]; len(f) > 0 {
			msg += " Escaped: " + strings.Join(f, ", ") + "."
		}
		if dmg := survivorDamage(units, o); dmg > 0 {
			msg += fmt.Sprintf(" Our surviving ships carry %s armor of damage: they repair at our worlds, docks and repair bays.", thousands(float64(dmg)))
		}
		msg += ambushNote(units, o)
		msg += damageSummary(units, o)
		msg += outrangedNote(units, o)
		g.Players[o].Message(msg)
	}
}

// damageSummary reports the damage a player dealt and took, so a battle
// with no kills still shows whether its guns did anything.
func damageSummary(units []*combatant, o int) string {
	var dealt, absorbed, taken float64
	for _, u := range units {
		if u.owner == o {
			for _, d := range u.dealtTo {
				dealt += d
			}
			absorbed += u.absorbed
		} else {
			taken += u.dealtTo[o]
		}
	}
	s := fmt.Sprintf(" We dealt %s damage", thousands(dealt))
	if absorbed >= 0.5 {
		s += fmt.Sprintf(" (%s absorbed by shields)", thousands(absorbed))
	}
	return s + fmt.Sprintf(" and took %s.", thousands(taken))
}

// outrangedNote explains why armed stacks never fired: the enemy that hurt
// them most had longer range, and often more speed, so they never closed.
func outrangedNote(units []*combatant, o int) string {
	var idle []*combatant
	for _, u := range units {
		if u.owner == o && u.armed() && !u.fired {
			idle = append(idle, u)
		}
	}
	if len(idle) == 0 {
		return ""
	}
	myRange, mySpeed := 0.0, 0.0
	var names []string
	for _, u := range idle {
		myRange = math.Max(myRange, u.maxRange)
		mySpeed = math.Max(mySpeed, u.speed)
		names = append(names, u.name)
	}
	who := "Our " + strings.Join(names, ", ") + " never fired"
	var foe *combatant
	for _, u := range units {
		if u.owner != o && u.maxRange > myRange && u.dealtTo[o] > 0 && (foe == nil || u.dealtTo[o] > foe.dealtTo[o]) {
			foe = u
		}
	}
	if foe == nil {
		return " " + who + ": no enemy came within range."
	}
	them := "their " + foe.hull
	if foe.planet != nil || foe.station != nil {
		return fmt.Sprintf(" %s: %s (range %s) outranged ours (range %s) and wore them down on the approach.",
			who, foe.name, num(foe.maxRange), num(myRange))
	}
	if foe.speed*retreatSpeed >= mySpeed {
		return fmt.Sprintf(" %s: outranged and outpaced. %s (speed %s, range %s) kept away from ours (speed %s, range %s). Faster ships or longer-range weapons would let ours hit back.",
			who, upperFirst(them), num(foe.speed), num(foe.maxRange), num(mySpeed), num(myRange))
	}
	return fmt.Sprintf(" %s: outranged. %s (range %s) hit ours (range %s) before they closed.",
		who, upperFirst(them), num(foe.maxRange), num(myRange))
}

func num(v float64) string {
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.2f", v), "0"), ".")
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func thousands(v float64) string {
	n := int(math.Round(v))
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// ambushNote tells a player that their cloaked ships struck first, or that
// unseen enemies did.
func ambushNote(units []*combatant, o int) string {
	var ours, theirs []string
	seen := map[string]bool{}
	for _, u := range units {
		if !u.ambush || !u.armed() {
			continue
		}
		if u.owner == o {
			ours = append(ours, u.name)
		} else if !seen[u.hull] {
			seen[u.hull] = true
			theirs = append(theirs, u.hull)
		}
	}
	s := ""
	if len(ours) > 0 {
		s += " Ambush! Unseen, our cloaked " + strings.Join(ours, ", ") + " closed in and struck first."
	}
	if len(theirs) > 0 {
		s += " We were ambushed: cloaked enemy " + strings.Join(theirs, ", ") + " struck from hiding before we could react."
	}
	return s
}

// survivorDamage is the battle damage left on o's surviving ships.
func survivorDamage(units []*combatant, o int) int {
	n := 0
	for _, u := range units {
		if u.owner == o && u.fleet != nil && u.count > 0 {
			n += u.fleet.Stacks[u.stack].TotalDamage()
		}
	}
	return n
}
