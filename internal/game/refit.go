package game

import (
	"errors"
	"fmt"
)

// ---- Ship refits at our worlds and orbital docks ----
//
// A fleet orbiting one of our worlds, or at one of our working docks, can
// refit a stack of ships to another of our designs on the same hull. It
// pays for the new parts in minerals at once, from the world's surface (or
// the dock's storage at a world that isn't ours), and stays put for
// refitTurns while the yard works. A refitting fleet can't move, so its
// site is always the planet it orbits.

// FleetRefit is a refit under way on one of a fleet's stacks.
type FleetRefit struct {
	From      int      `json:"from"`
	To        int      `json:"to"`
	Count     int      `json:"count"`
	TurnsLeft int      `json:"turnsLeft"`
	Cost      Minerals `json:"cost"`
}

// ShipRefitOption is one refit open to a fleet's stack.
type ShipRefitOption struct {
	From   int      `json:"from"`
	To     int      `json:"to"`
	Name   string   `json:"name"`
	Count  int      `json:"count"`
	Cost   Minerals `json:"cost"`
	Turns  int      `json:"turns"`
	OK     bool     `json:"ok"`
	Reason string   `json:"reason,omitempty"`
}

// refitSite is where a fleet can be refitted: one of our worlds, or a
// world with our working dock. It returns the planet and the name of what
// pays ("on Cyryx", "in station storage").
func (g *Game) refitSite(f *Fleet) (*Planet, string, error) {
	pl := g.PlanetAt(f.X, f.Y)
	switch {
	case pl == nil || (pl.Owner != f.Owner && g.StationAt(pl.ID) == nil):
		return nil, "", errors.New("ships can only be refitted at our worlds or orbital docks")
	case g.hostileAt(f.Owner, pl.X, pl.Y):
		return nil, "", errors.New("can't refit with an armed enemy in orbit")
	case pl.Owner == f.Owner:
		return pl, "on " + pl.Name, nil
	case g.dockServes(pl, f.Owner):
		return pl, "in station storage", nil
	}
	return nil, "", errors.New("ships can only be refitted at our worlds or orbital docks")
}

// refitFunds is what pays for refits at a site: our world's surface, or
// our dock's storage.
func (g *Game) refitFunds(pl *Planet, owner int) *Minerals {
	if pl.Owner == owner {
		return &pl.Surface
	}
	if s := g.StationAt(pl.ID); s != nil && s.Owner == owner {
		return &s.Stock
	}
	return nil
}

// ShipRefitOptions lists what each of a fleet's stacks can be refitted to
// here, or why it can't be refitted at all.
func (g *Game) ShipRefitOptions(f *Fleet) ([]ShipRefitOption, error) {
	p := g.Player(f.Owner)
	if p == nil {
		return nil, errors.New("no owner")
	}
	if f.Refit != nil {
		return nil, errors.New("already refitting")
	}
	site, paysFrom, err := g.refitSite(f)
	if err != nil {
		return nil, err
	}
	funds := *g.refitFunds(site, f.Owner)
	var out []ShipRefitOption
	for _, s := range f.Stacks {
		from := p.Design(s.DesignID)
		if from == nil || s.Count <= 0 {
			continue
		}
		if h := HullByID(from.Hull); h == nil || h.Station {
			continue
		}
		for _, to := range p.Designs {
			if to.Hull != from.Hull || sameLayout(to, from) || g.ValidateDesign(p, to) != nil {
				continue
			}
			cost, _ := refitCost(from, to)
			for i := range cost {
				cost[i] *= s.Count
			}
			o := ShipRefitOption{From: from.ID, To: to.ID, Name: to.Name, Count: s.Count, Cost: cost, Turns: refitTurns}
			if funds.Covers(cost) {
				o.OK = true
			} else {
				o.Reason = "not enough minerals " + paysFrom
			}
			out = append(out, o)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("no other design of ours uses the same hull")
	}
	return out, nil
}

// RefitShips starts refitting a fleet's ships of one design to another.
func (g *Game) RefitShips(p *Player, fleetID, from, to int) error {
	f, err := g.ownFleet(p, fleetID)
	if err != nil {
		return err
	}
	return g.startRefit(f, from, to)
}

func (g *Game) startRefit(f *Fleet, from, to int) error {
	opts, err := g.ShipRefitOptions(f)
	if err != nil {
		return err
	}
	for _, o := range opts {
		if o.From != from || o.To != to {
			continue
		}
		if !o.OK {
			return fmt.Errorf("cannot refit to %s: %s", o.Name, o.Reason)
		}
		site, _, _ := g.refitSite(f)
		funds := g.refitFunds(site, f.Owner)
		*funds = funds.Sub(o.Cost)
		f.Refit = &FleetRefit{From: from, To: to, Count: o.Count, TurnsLeft: o.Turns, Cost: o.Cost}
		f.Waypoints, f.Mining, f.Repeat = nil, false, false
		return nil
	}
	return errors.New("no such refit")
}

// CancelRefit stops a refit and returns its minerals to the dock.
func (g *Game) CancelRefit(p *Player, fleetID int) error {
	f, err := g.ownFleet(p, fleetID)
	if err != nil {
		return err
	}
	if f.Refit == nil {
		return errors.New("the fleet isn't refitting")
	}
	g.refund(f, f.Refit.Cost)
	f.Refit = nil
	return nil
}

// refund puts minerals back where a fleet's refit was paid from, if that
// is still ours.
func (g *Game) refund(f *Fleet, m Minerals) {
	if pl := g.PlanetAt(f.X, f.Y); pl != nil {
		if funds := g.refitFunds(pl, f.Owner); funds != nil {
			*funds = funds.Add(m)
		}
	}
}

// refitBusy is the error for orders a refitting fleet can't take.
func refitBusy(f *Fleet) error {
	if f.Refit != nil {
		return fmt.Errorf("%s is refitting (%d turn%s left); cancel the refit first", f.Name, f.Refit.TurnsLeft, plural(f.Refit.TurnsLeft))
	}
	return nil
}

// progressShipRefits advances every refit. Work pauses while an armed enemy
// is in orbit; it ends if we lose the site or the ships.
func (g *Game) progressShipRefits() {
	for _, f := range g.Fleets {
		r := f.Refit
		if r == nil {
			continue
		}
		p := g.Player(f.Owner)
		pl := g.PlanetAt(f.X, f.Y)
		if pl == nil || g.refitFunds(pl, f.Owner) == nil {
			f.Refit = nil
			p.Message(fmt.Sprintf("%s lost its shipyard: the refit was abandoned.", f.Name))
			continue
		}
		if _, _, err := g.refitSite(f); err != nil {
			continue // blockaded: work pauses
		}
		r.TurnsLeft--
		if r.TurnsLeft > 0 {
			continue
		}
		f.Refit = nil
		to := p.Design(r.To)
		idx := -1
		for i, s := range f.Stacks {
			if s.DesignID == r.From {
				idx = i
			}
		}
		if to == nil || idx < 0 {
			g.refund(f, r.Cost)
			p.Message(fmt.Sprintf("%s's refit was abandoned and its minerals returned.", f.Name))
			continue
		}
		s := f.Stacks[idx]
		n := min(s.Count, r.Count)
		armor := to.Stats().Armor
		refit := Stack{DesignID: to.ID, Count: n, Wear: min(s.Wear, max(0, armor-1)), Damage: 0}
		if n == s.Count {
			refit.Damage = min(s.Damage, max(0, armor-1-refit.Wear))
			f.Stacks = append(f.Stacks[:idx], f.Stacks[idx+1:]...)
		} else {
			f.Stacks[idx].Count -= n
		}
		merged := false
		for i := range f.Stacks {
			if in := &f.Stacks[i]; in.DesignID == to.ID {
				worn := in.Wear*in.Count + refit.Wear*refit.Count
				in.Count += refit.Count
				in.Wear = worn / in.Count
				in.Damage = min(in.Damage+refit.Damage, max(0, armor-1-in.Wear))
				merged = true
			}
		}
		if !merged {
			f.Stacks = append(f.Stacks, refit)
		}
		// A smaller tank or hold: spill the excess into the yard.
		fs := g.FleetStats(f)
		f.Fuel = min(f.Fuel, float64(fs.FuelCap))
		if over := f.Cargo.Minerals.Total() + f.Cargo.Colonists - fs.CargoCap; over > 0 && f.Cargo.Minerals.Total() > 0 {
			var spill Minerals
			total := f.Cargo.Minerals.Total()
			for i := range spill {
				spill[i] = min(f.Cargo.Minerals[i], (f.Cargo.Minerals[i]*over+total-1)/total)
			}
			f.Cargo.Minerals = f.Cargo.Minerals.Sub(spill)
			g.refund(f, spill)
		}
		p.Message(fmt.Sprintf("%s finished refitting %d ship%s to %s.", f.Name, n, plural(n), to.Name))
	}
}
