package game

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strings"
)

// combatant is one ship stack or a planet's defenses in a battle.
type combatant struct {
	owner  int
	fleet  *Fleet
	stack  int // index into fleet.Stacks
	planet *Planet
	hpPer  int // hit points per ship (armor+shield) or per defense
	count  int
	damage int // accumulated damage on the lead unit
	fire   int // damage dealt per round by the whole group (per unit * count)
	per    int // per-unit fire
	start  int
}

const defenseHP = 60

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
		if len(owners) < 2 || !armed {
			continue
		}
		g.battle(rng, s.x, s.y, s.fleets, s.planet)
	}
	g.removeDeadFleets()
}

func (g *Game) battle(rng *rand.Rand, x, y float64, fleets []*Fleet, pl *Planet) {
	var units []*combatant
	for _, f := range fleets {
		owner := g.Players[f.Owner]
		for i, s := range f.Stacks {
			d := owner.Design(s.DesignID)
			if d == nil || s.Count <= 0 {
				continue
			}
			ds := d.Stats()
			shieldMult := 1 + 0.05*float64(owner.Tech[FieldEnergy])
			wpnMult := 1 + 0.03*float64(owner.Tech[FieldWeapons])
			per := int(float64(ds.Damage) * wpnMult)
			units = append(units, &combatant{owner: f.Owner, fleet: f, stack: i,
				hpPer: ds.Armor + int(float64(ds.Shield)*shieldMult), count: s.Count, start: s.Count,
				per: per})
		}
	}
	if pl != nil && pl.Owner >= 0 && pl.Defenses > 0 {
		owner := g.Players[pl.Owner]
		per := int(4 * (1 + 0.1*float64(owner.Tech[FieldWeapons])))
		hp := int(defenseHP * (1 + 0.1*float64(owner.Tech[FieldEnergy])))
		units = append(units, &combatant{owner: pl.Owner, planet: pl, hpPer: hp, count: pl.Defenses, start: pl.Defenses, per: per})
	}
	participants := map[int]bool{}
	for _, u := range units {
		participants[u.owner] = true
	}

	for round := 0; round < 8; round++ {
		order := rng.Perm(len(units))
		fired := false
		for _, idx := range order {
			a := units[idx]
			if a.count <= 0 || a.per <= 0 {
				continue
			}
			dmg := a.per * a.count
			for dmg > 0 {
				var targets []*combatant
				for _, t := range units {
					if t.count > 0 && t.owner != a.owner {
						targets = append(targets, t)
					}
				}
				if len(targets) == 0 {
					break
				}
				fired = true
				t := targets[rng.Intn(len(targets))]
				dmg = t.takeDamage(dmg)
			}
		}
		if !fired {
			break
		}
	}

	// Apply results and report.
	lost := map[int][]string{}
	killed := map[int]int{}
	for _, u := range units {
		dead := u.start - u.count
		if dead <= 0 {
			continue
		}
		owner := g.Players[u.owner]
		if u.planet != nil {
			u.planet.Defenses = u.count
			lost[u.owner] = append(lost[u.owner], fmt.Sprintf("%d defenses on %s", dead, u.planet.Name))
		} else {
			u.fleet.Stacks[u.stack].Count = u.count
			name := "ship"
			if d := owner.Design(u.fleet.Stacks[u.stack].DesignID); d != nil {
				name = d.Name
			}
			lost[u.owner] = append(lost[u.owner], fmt.Sprintf("%d × %s", dead, name))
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
		msg := fmt.Sprintf("Battle at %s between %s.", where, strings.Join(names, ", "))
		if l := lost[o]; len(l) > 0 {
			msg += " We lost " + strings.Join(l, ", ") + "."
		} else {
			msg += " We suffered no losses."
		}
		msg += fmt.Sprintf(" Enemy units destroyed: %d.", killed[o])
		g.Players[o].Message(msg)
	}
}

// takeDamage applies damage and returns any overkill.
func (c *combatant) takeDamage(dmg int) int {
	if c.hpPer <= 0 {
		c.count = 0
		return dmg
	}
	total := c.damage + dmg
	kills := total / c.hpPer
	if kills >= c.count {
		over := total - c.count*c.hpPer
		c.count = 0
		c.damage = 0
		return over
	}
	c.count -= kills
	c.damage = total % c.hpPer
	return 0
}
