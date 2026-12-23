package game

import (
	"math"
	"sort"
)

// ---- AI war planning: strength estimates, defense, targeting, retreat ----

// aiStrength is a Lanchester-style estimate of a force: total damage per
// round and total hit points. Forces add up by summing both.
type aiStrength struct{ dmg, hp float64 }

func (a aiStrength) add(b aiStrength) aiStrength { return aiStrength{a.dmg + b.dmg, a.hp + b.hp} }

// power is damage times hit points: doubling a fleet quadruples its power,
// which is how massed fleets fight.
func (a aiStrength) power() float64 { return a.dmg * a.hp }

func fleetStrength(fs FleetStats) aiStrength {
	return aiStrength{float64(fs.Damage), float64(fs.Armor + fs.Shield)}
}

// defenseStrength estimates a world's batteries, using our own tech as a
// guess at the owner's.
func defenseStrength(p *Player, defenses int) aiStrength {
	d := float64(defenses)
	return aiStrength{d * defenseDamage * (1 + 0.1*float64(p.Tech[FieldWeapons])),
		d * defenseHP * (1 + 0.1*float64(p.Tech[FieldEnergy]))}
}

// stationStrength estimates a deployed station in battle.
func (g *Game) stationStrength(st *Station) aiStrength {
	if st == nil || st.Design == nil {
		return aiStrength{}
	}
	ds := st.Design.Stats()
	w := 1.0
	if o := g.Player(st.Owner); o != nil {
		w += 0.03 * float64(o.Tech[FieldWeapons])
	}
	return aiStrength{float64(ds.Damage) * w, float64(st.Armor + ds.Shield)}
}

// aiEnemy is an armed enemy fleet as the AI knows it: where it is now, and
// how strong it was when last scanned.
type aiEnemy struct {
	*Fleet
	str aiStrength
}

// aiVisibleEnemies lists the armed enemy fleets p knows of: those its
// scanners see, and tracked contacts (scanned earlier and detected since)
// at their strength as last scanned, just as a player sees them.
func (g *Game) aiVisibleEnemies(p *Player) []aiEnemy {
	sc := g.scanners(p)
	var out []aiEnemy
	for _, f := range g.Fleets {
		if f.Owner == p.ID {
			continue
		}
		scanned, detected := g.fleetSeen(p, sc, f)
		if scanned {
			if fs := g.FleetStats(f); fs.Damage > 0 {
				out = append(out, aiEnemy{f, fleetStrength(fs)})
			}
		} else if mem := p.FleetIntel[f.ID]; detected && mem != nil && mem.Damage > 0 {
			out = append(out, aiEnemy{f, aiStrength{float64(mem.Damage), float64(mem.HP)}})
		}
	}
	return out
}

// aiNearStrength sums the known enemy fleets within r of (x, y).
func (g *Game) aiNearStrength(enemies []aiEnemy, x, y, r float64) aiStrength {
	var s aiStrength
	for _, e := range enemies {
		if dist(e.X, e.Y, x, y) <= r {
			s = s.add(e.str)
		}
	}
	return s
}

// threatRange is how close an armed enemy fleet must come to one of our
// worlds before the AI treats it as an attack.
const threatRange = 80.0

type aiThreat struct {
	pl  *Planet
	str aiStrength
}

// aiThreats lists our worlds with armed enemies close by, most valuable
// first, so the fleet guards the core worlds before outlying colonies.
func (g *Game) aiThreats(p *Player, enemies []aiEnemy) []aiThreat {
	if len(enemies) == 0 {
		return nil
	}
	var out []aiThreat
	for _, pl := range g.Planets {
		if pl.Owner != p.ID {
			continue
		}
		if s := g.aiNearStrength(enemies, pl.X, pl.Y, threatRange); s.dmg > 0 {
			out = append(out, aiThreat{pl, s})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].pl.Pop > out[j].pl.Pop })
	return out
}

// aiWarBatch is how many warships a world queues at once: as many as it can
// build in about two turns, up to the persona's limit.
func (g *Game) aiWarBatch(p *Player, d *Design, res int, per *aiPersona) int {
	cost := max(1, d.Stats().Cost.Resources)
	return max(1, min(per.MaxWarQueue, 2*res/cost))
}

func findQueue(pl *Planet, kind string) *QueueItem {
	for i := range pl.Queue {
		if pl.Queue[i].Kind == kind {
			return &pl.Queue[i]
		}
	}
	return nil
}

// aiTargetStrength estimates what a fleet attacking pl would face: its
// batteries as last seen, plus any enemy fleets seen nearby.
func (g *Game) aiTargetStrength(p *Player, pl *Planet, enemies []aiEnemy) aiStrength {
	s := g.aiNearStrength(enemies, pl.X, pl.Y, 30)
	if in := p.Intel[pl.ID]; in != nil && in.Owner >= 0 && in.Owner != p.ID {
		s = s.add(defenseStrength(p, in.Defenses))
	}
	if st := g.StationAt(pl.ID); st != nil && st.Owner != p.ID && p.Intel[pl.ID] != nil {
		s = s.add(g.stationStrength(st))
	}
	return s
}

// aiSend orders a fleet to a planet at its efficient warp.
func aiSend(f *Fleet, fs FleetStats, pl *Planet) {
	f.Waypoints = []Waypoint{{X: pl.X, Y: pl.Y, PlanetID: pl.ID, Warp: fs.IdealWarp}}
}

// aiRepairAt is the percent of a fleet's armor lost before the AI pulls it
// back to repair. (A/B tests: 30% was neutral to slightly positive; 15%
// kept fleets out of fights too long.)
const aiRepairAt = 30

// aiWarships commands the war fleets: retreat from fights they can't win,
// defend threatened worlds, regroup at home and strike when strong enough.
func (g *Game) aiWarships(p *Player, home *Planet, warFleets []*Fleet) {
	if home == nil {
		return
	}
	per := aiPersonaFor(p)
	enemies := g.aiVisibleEnemies(p)
	var ready []*Fleet // idle fleets that can be given a mission
	var atHome []*Fleet
	atDock := map[int][]*Fleet{} // idle fleets gathering at our forward docks
	for _, f := range warFleets {
		fs := g.FleetStats(f)
		mine := fleetStrength(fs)
		// Fleets on their way to attack call it off if the target turns out
		// to be much stronger than expected.
		if n := len(f.Waypoints); n > 0 {
			if t := g.Planet(f.Waypoints[n-1].PlanetID); t != nil && t.Owner >= 0 && t.Owner != p.ID {
				// Also turn back while home is still in reach if the trip
				// there and back no longer fits the tanks: the world we meant
				// to return to (or defend) fell, or the trip ran long.
				if mine.power() < g.aiTargetStrength(p, t, enemies).power() || !g.aiFuelFor(f, fs, t.X, t.Y, true, 1) {
					g.aiRetreat(p, f, fs)
				}
			}
			continue
		}
		pl := g.PlanetAt(f.X, f.Y)
		// Badly damaged fleets go home to repair, and wait there until
		// they're back in shape.
		if fs.Damaged*100 > (fs.Armor+fs.Damaged)*aiRepairAt {
			if g.RepairRate(p.ID, pl) == 0 {
				g.aiRetreat(p, f, fs)
			}
			continue
		}
		// Outgunned where we stand: fall back to the nearest friendly world.
		if near := g.aiNearStrength(enemies, f.X, f.Y, 40); near.dmg > 0 && (pl == nil || pl.Owner != p.ID) &&
			mine.power() < near.power()*1.2 {
			g.aiRetreat(p, f, fs)
			continue
		}
		switch {
		case dist(f.X, f.Y, home.X, home.Y) < 0.01:
			atHome = append(atHome, f)
		case pl != nil && pl.Owner < 0 && g.dockServes(pl, p.ID):
			atDock[pl.ID] = append(atDock[pl.ID], f)
		case pl != nil && pl.Owner >= 0 && pl.Owner != p.ID:
			// Keep bombarding.
		case pl != nil && pl.Owner == p.ID:
			if fs.Ships < per.MinFleet && g.aiCanReach(f, fs, home.X, home.Y, false) {
				aiSend(f, fs, home) // too small alone: regroup
			} else {
				ready = append(ready, f) // a forward base
			}
		default:
			// Deep space or a world we just emptied: strike on if strong,
			// otherwise go home.
			if fs.Ships >= per.MinFleet {
				ready = append(ready, f)
			} else {
				g.aiRetreat(p, f, fs)
			}
		}
	}
	for i := 1; i < len(atHome); i++ {
		_ = g.mergeAI(atHome[0], atHome[i])
	}
	if len(atHome) > 0 {
		ready = append(ready, atHome[0])
	}
	// Fleets at a forward dock merge, and set out once there are enough.
	for _, id := range sortedKeys(func() map[int]int {
		m := map[int]int{}
		for k := range atDock {
			m[k] = 1
		}
		return m
	}()) {
		fl := atDock[id]
		for i := 1; i < len(fl); i++ {
			_ = g.mergeAI(fl[0], fl[i])
		}
		if g.FleetStats(fl[0]).Ships >= per.MinFleet {
			ready = append(ready, fl[0])
		}
	}

	// Defense: send the nearest fleet that can win to each threatened world.
	used := map[*Fleet]bool{}
	for _, t := range g.aiThreats(p, enemies) {
		ours := defenseStrength(p, t.pl.Defenses)
		if st := g.StationAt(t.pl.ID); st != nil && st.Owner == p.ID {
			ours = ours.add(g.stationStrength(st))
		}
		var best *Fleet
		bestD := 0.0
		for _, f := range ready {
			if used[f] {
				continue
			}
			fs := g.FleetStats(f)
			d := dist(f.X, f.Y, t.pl.X, t.pl.Y)
			if d < 0.01 {
				best = f // already there: stay and fight
				break
			}
			need := t.str.power()
			if per.Raider {
				need *= 1.5
			}
			if ours.add(fleetStrength(fs)).power() >= need && g.aiCanReach(f, fs, t.pl.X, t.pl.Y, false) &&
				(best == nil || d < bestD) {
				best, bestD = f, d
			}
		}
		if best != nil {
			used[best] = true
			if bestD > 0 {
				aiSend(best, g.FleetStats(best), t.pl)
			}
		}
	}

	// Offense with whatever is left.
	for _, f := range ready {
		if !used[f] {
			g.aiLaunch(p, f, enemies)
		}
	}
}

// aiSurpriseBonus multiplies a Stealthy AI's value for targets that get
// under one, and under two, turns of warning.
var aiSurpriseBonus = [2]float64{2, 1.4}

// aiWarningTurns estimates how many turns of warning the owner of pl gets
// before fleet f arrives: how far from pl its scanners (sc) would first
// detect the fleet, given its stealth, over the fleet's speed per turn.
func (g *Game) aiWarningTurns(owner *Player, sc [][3]float64, f *Fleet, fs FleetStats, pl *Planet) float64 {
	mult := 1 - g.FleetStealth(owner, f)
	reach := 0.0
	for _, s := range sc {
		reach = math.Max(reach, s[2]*mult*DetectMult-dist(s[0], s[1], pl.X, pl.Y))
	}
	speed := float64(max(1, fs.IdealWarp*fs.IdealWarp))
	return reach / speed
}

// aiRetreat sends a fleet back to the nearest friendly world.
func (g *Game) aiRetreat(p *Player, f *Fleet, fs FleetStats) {
	if dock := g.aiNearestBase(p, f.X, f.Y); dock != nil && dist(dock.X, dock.Y, f.X, f.Y) > 0.01 {
		aiSend(f, fs, dock)
	} else {
		f.Waypoints = nil
	}
}

// aiLaunch picks the best enemy world a fleet can take on and attacks it,
// bringing a tanker if the nearest target is beyond its fuel range. Targets
// are weighed by value, distance and how decisively the fleet outclasses
// them; the persona sets how big an edge it wants.
func (g *Game) aiLaunch(p *Player, f *Fleet, enemies []aiEnemy) {
	per := aiPersonaFor(p)
	fs := g.FleetStats(f)
	if fs.Ships < per.MinFleet {
		return
	}
	var targets []*Planet
	for _, pl := range g.Planets {
		if in := p.Intel[pl.ID]; in != nil && in.Owner >= 0 && in.Owner != p.ID {
			targets = append(targets, pl)
		}
	}
	if t := g.aiNearest(f, targets, nil, nil); t != nil && !g.aiCanReach(f, fs, t.X, t.Y, true) && !fs.Tanker {
		for _, tf := range g.aiIdleTankers(p) {
			if dist(tf.X, tf.Y, f.X, f.Y) < 0.01 && g.mergeAI(f, tf) == nil {
				fs = g.FleetStats(f)
				break
			}
		}
	}
	mine := fleetStrength(fs).power()
	scan := map[int][][3]float64{}
	var best *Planet
	bestV := 0.0
	for _, pl := range targets {
		if !g.aiCanReach(f, fs, pl.X, pl.Y, true) {
			continue
		}
		in := p.Intel[pl.ID]
		ratio := mine / max(1, g.aiTargetStrength(p, pl, enemies).power())
		if ratio < per.AttackRatio {
			continue
		}
		value := 1 + float64(in.Pop)/10000 + float64(in.Factories)/20
		if per.Raider && in.Defenses == 0 {
			value *= 2.5
		}
		if per.Stealthy {
			// Strike where the defender gets little or no warning.
			if _, ok := scan[in.Owner]; !ok {
				scan[in.Owner] = g.scanners(g.Players[in.Owner])
			}
			switch w := g.aiWarningTurns(g.Players[in.Owner], scan[in.Owner], f, fs, pl); {
			case w < 1:
				value *= aiSurpriseBonus[0]
			case w < 2:
				value *= aiSurpriseBonus[1]
			}
		}
		if per.Defender {
			// Defenders strike close to home.
			if own := g.aiNearestOwn(p, pl.X, pl.Y); own != nil {
				value /= 1 + dist(own.X, own.Y, pl.X, pl.Y)/100
			}
		}
		v := value * min(ratio/per.AttackRatio, 3) / (dist(f.X, f.Y, pl.X, pl.Y) + 40)
		if v > bestV {
			best, bestV = pl, v
		}
	}
	if best != nil {
		aiSend(f, fs, best)
		return
	}
	// Nothing worth attacking: a fleet away from home goes back to regroup.
	if pl := g.PlanetAt(f.X, f.Y); pl == nil || pl.Owner != p.ID {
		g.aiRetreat(p, f, fs)
	}
}
