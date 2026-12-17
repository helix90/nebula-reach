package game

import (
	"errors"
	"fmt"
)

// ---- Ship refits at orbital docks ----
//
// A fleet at one of our working docks can refit a stack of ships to another
// of our designs on the same hull. It pays for the new parts in minerals at
// once, from the dock's storage (or the surface of our world it orbits),
// and stays put for refitTurns while the yard works.

// FleetRefit is a refit under way on one of a fleet's stacks.
type FleetRefit struct {
	From      int      `json:"from"`
	To        int      `json:"to"`
	Count     int      `json:"count"`
	TurnsLeft int      `json:"turnsLeft"`
	Cost      Minerals `json:"cost"`
	DockID    int      `json:"dockId"`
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

// refitDock is the working dock of ours a fleet is at, if any.
func (g *Game) refitDock(f *Fleet) *Station {
	pl := g.PlanetAt(f.X, f.Y)
	if pl == nil || !g.dockServes(pl, f.Owner) {
		return nil
	}
	return g.StationAt(pl.ID)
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
	dock := g.refitDock(f)
	if dock == nil {
		return nil, errors.New("ships can only be refitted at one of our orbital docks, with no armed enemy in orbit")
	}
	funds := g.stationFunds(dock)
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
				o.Reason = "not enough minerals " + g.stationFundsName(dock)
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
		dock := g.refitDock(f)
		g.payDock(dock, o.Cost, -1)
		f.Refit = &FleetRefit{From: from, To: to, Count: o.Count, TurnsLeft: o.Turns, Cost: o.Cost, DockID: dock.ID}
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
	if dock := g.stationByID(f.Refit.DockID); dock != nil {
		g.payDock(dock, f.Refit.Cost, 1)
	}
	f.Refit = nil
	return nil
}

// payDock adds (sign 1) or takes (sign -1) minerals from what pays for a
// dock's work.
func (g *Game) payDock(s *Station, m Minerals, sign int) {
	if sign < 0 {
		m = Minerals{}.Sub(m)
	}
	if pl := g.Planet(s.PlanetID); pl != nil && pl.Owner == s.Owner {
		pl.Surface = pl.Surface.Add(m)
	} else {
		s.Stock = s.Stock.Add(m)
	}
}

func (g *Game) stationByID(id int) *Station {
	for _, s := range g.Stations {
		if s.ID == id {
			return s
		}
	}
	return nil
}

// refitBusy is the error for orders a refitting fleet can't take.
func refitBusy(f *Fleet) error {
	if f.Refit != nil {
		return fmt.Errorf("%s is refitting (%d turn%s left); cancel the refit first", f.Name, f.Refit.TurnsLeft, plural(f.Refit.TurnsLeft))
	}
	return nil
}

// progressShipRefits advances every refit. Work pauses while the dock can't
// serve (an armed enemy in orbit); it ends if the dock or the ships are lost.
func (g *Game) progressShipRefits() {
	for _, f := range g.Fleets {
		r := f.Refit
		if r == nil {
			continue
		}
		p := g.Player(f.Owner)
		dock := g.refitDock(f)
		if dock == nil || dock.ID != r.DockID {
			if g.stationByID(r.DockID) == nil {
				f.Refit = nil
				p.Message(fmt.Sprintf("%s lost its dock: the refit was abandoned.", f.Name))
			}
			continue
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
			g.payDock(dock, r.Cost, 1)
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
		// A smaller tank or hold: spill the excess into the dock.
		fs := g.FleetStats(f)
		f.Fuel = min(f.Fuel, float64(fs.FuelCap))
		if over := f.Cargo.Minerals.Total() + f.Cargo.Colonists - fs.CargoCap; over > 0 && f.Cargo.Minerals.Total() > 0 {
			var spill Minerals
			total := f.Cargo.Minerals.Total()
			for i := range spill {
				spill[i] = min(f.Cargo.Minerals[i], (f.Cargo.Minerals[i]*over+total-1)/total)
			}
			f.Cargo.Minerals = f.Cargo.Minerals.Sub(spill)
			g.payDock(dock, spill, 1)
		}
		p.Message(fmt.Sprintf("%s finished refitting %d ship%s to %s.", f.Name, n, plural(n), to.Name))
	}
}
