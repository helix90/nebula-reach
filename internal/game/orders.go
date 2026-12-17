package game

import (
	"errors"
	"fmt"
	"strings"
)

// Orders are applied immediately to the game state between turns. Each
// function validates that the player owns the objects involved.

var ErrNotActive = errors.New("game is not active")

func (g *Game) checkActive(p *Player) error {
	if g.Status != StatusActive {
		return ErrNotActive
	}
	if p.Eliminated {
		return errors.New("you have been eliminated")
	}
	return nil
}

func (g *Game) SetResearch(p *Player, field, pct int, project string) error {
	if err := g.checkActive(p); err != nil {
		return err
	}
	if field < 0 || field >= NumFields {
		return errors.New("invalid field")
	}
	if pct < 0 || pct > 100 {
		return errors.New("percent must be 0-100")
	}
	if project != "" {
		c := ComponentByID(project)
		if c == nil || !p.CanResearch(c) {
			return errors.New("that technology cannot be researched yet")
		}
	}
	p.Researching, p.ResearchPct, p.Project = field, pct, project
	return nil
}

// SetDockQueue replaces the ship queue at one of the player's orbital docks.
// Docks build ships only.
func (g *Game) SetDockQueue(p *Player, stationID int, items []QueueItem) error {
	if err := g.checkActive(p); err != nil {
		return err
	}
	var s *Station
	for _, st := range g.Stations {
		if st.ID == stationID {
			s = st
		}
	}
	if s == nil || s.Owner != p.ID || !s.Dock {
		return errors.New("not your dock")
	}
	if len(items) > 50 {
		return errors.New("queue too long")
	}
	old := s.Queue
	out := make([]QueueItem, 0, len(items))
	for _, it := range items {
		if it.Count < 1 {
			continue
		}
		if it.Kind != ItemShip {
			return errors.New("docks build ships only")
		}
		if _, ok := ItemCost(p, it); !ok {
			return errors.New("unknown design")
		}
		it.Count = min(it.Count, 999)
		it.ResPaid, it.MinPaid = 0, Minerals{}
		for i := range old {
			if old[i].DesignID == it.DesignID && (old[i].ResPaid > 0 || old[i].MinPaid.Total() > 0) {
				it.ResPaid, it.MinPaid = old[i].ResPaid, old[i].MinPaid
				old[i].ResPaid, old[i].MinPaid = 0, Minerals{}
				break
			}
		}
		out = append(out, it)
	}
	s.Queue = out
	return nil
}

func (g *Game) SetQueue(p *Player, planetID int, items []QueueItem) error {
	if err := g.checkActive(p); err != nil {
		return err
	}
	pl := g.Planet(planetID)
	if pl == nil || pl.Owner != p.ID {
		return errors.New("not your planet")
	}
	if len(items) > 50 {
		return errors.New("queue too long")
	}
	// Preserve progress on items that still match by position+kind.
	old := pl.Queue
	out := make([]QueueItem, 0, len(items))
	for _, it := range items {
		if it.Count < 1 {
			continue
		}
		if it.Count > 999 {
			it.Count = 999
		}
		if _, ok := ItemCost(p, it); !ok {
			return fmt.Errorf("invalid item %q", it.Kind)
		}
		if it.Kind != ItemShip {
			it.DesignID = 0
		}
		it.ResPaid, it.MinPaid = 0, Minerals{}
		for i := range old {
			if old[i].Kind == it.Kind && old[i].DesignID == it.DesignID && (old[i].ResPaid > 0 || old[i].MinPaid.Total() > 0) {
				it.ResPaid, it.MinPaid = old[i].ResPaid, old[i].MinPaid
				old[i].ResPaid, old[i].MinPaid = 0, Minerals{}
				break
			}
		}
		out = append(out, it)
	}
	// Refund minerals of abandoned partial builds.
	for _, o := range old {
		pl.Surface = pl.Surface.Add(o.MinPaid)
	}
	pl.Queue = out
	return nil
}

func (g *Game) ValidateDesign(p *Player, d *Design) error {
	d.Name = strings.TrimSpace(d.Name)
	if d.Name == "" || len(d.Name) > 40 {
		return errors.New("design needs a name (max 40 chars)")
	}
	h := HullByID(d.Hull)
	if h == nil {
		return errors.New("unknown hull")
	}
	if !p.HasTech(h.Req) {
		return fmt.Errorf("%s requires %s %d", h.Name, FieldNames[h.Req.Field], h.Req.Level)
	}
	if len(d.Slots) != len(h.Slots) {
		return errors.New("slot count does not match hull")
	}
	engines := 0
	for i, cid := range d.Slots {
		if cid == "" {
			continue
		}
		c := ComponentByID(cid)
		if c == nil {
			return fmt.Errorf("unknown component %q", cid)
		}
		if !SlotAccepts(h.Slots[i], c.Kind) {
			return fmt.Errorf("%s cannot go in a %s slot", c.Name, h.Slots[i])
		}
		if c.Race != "" && c.Race != CanonicalRaceID(p.Race.Archetype) {
			return fmt.Errorf("%s is a technology unique to another race", c.Name)
		}
		if !p.CanUse(c) {
			return fmt.Errorf("%s requires %s %d", c.Name, FieldNames[c.Req.Field], c.Req.Level)
		}
		if c.Obsolete {
			return fmt.Errorf("%s is obsolete: design a station instead", c.Name)
		}
		if c.StationOnly && !h.Station {
			return fmt.Errorf("%s only fits station hulls", c.Name)
		}
		if h.Station && !stationAccepts(c.Kind) {
			return fmt.Errorf("%s can't be fitted to a station", c.Name)
		}
		if c.Kind == KindEngine {
			engines++
		}
	}
	if engines == 0 && !h.Station {
		return errors.New("a design needs at least one engine")
	}
	return nil
}

func (g *Game) AddDesign(p *Player, d Design) (*Design, error) {
	if err := g.checkActive(p); err != nil {
		return nil, err
	}
	if err := g.ValidateDesign(p, &d); err != nil {
		return nil, err
	}
	if len(p.Designs) >= 60 {
		return nil, errors.New("too many designs")
	}
	for _, o := range p.Designs {
		if strings.EqualFold(o.Name, d.Name) {
			return nil, errors.New("a design with that name already exists")
		}
	}
	nd := p.addDesign(d.Name, d.Hull, d.Slots...)
	return nd, nil
}

func (g *Game) DeleteDesign(p *Player, id int) error {
	if err := g.checkActive(p); err != nil {
		return err
	}
	if p.Design(id) == nil {
		return errors.New("no such design")
	}
	for _, f := range g.Fleets {
		if f.Owner != p.ID {
			continue
		}
		for _, s := range f.Stacks {
			if s.DesignID == id {
				return errors.New("design is in use by a fleet")
			}
		}
		if f.Refit != nil && f.Refit.To == id {
			return errors.New("a fleet is being refitted to this design")
		}
	}
	for _, pl := range g.Planets {
		if pl.Owner != p.ID {
			continue
		}
		q := pl.Queue[:0]
		for _, it := range pl.Queue {
			if !(it.Kind == ItemShip && it.DesignID == id) {
				q = append(q, it)
			}
		}
		pl.Queue = q
	}
	out := p.Designs[:0]
	for _, d := range p.Designs {
		if d.ID != id {
			out = append(out, d)
		}
	}
	p.Designs = out
	return nil
}

func (g *Game) ownFleet(p *Player, id int) (*Fleet, error) {
	if err := g.checkActive(p); err != nil {
		return nil, err
	}
	f := g.Fleet(id)
	if f == nil || f.Owner != p.ID {
		return nil, errors.New("not your fleet")
	}
	return f, nil
}

func (g *Game) SetWaypoints(p *Player, fleetID int, wps []Waypoint) error {
	f, err := g.ownFleet(p, fleetID)
	if err != nil {
		return err
	}
	if err := refitBusy(f); err != nil && len(wps) > 0 {
		return err
	}
	if len(wps) > 20 {
		return errors.New("too many waypoints")
	}
	sc := g.scanners(p)
	for i := range wps {
		w := &wps[i]
		if w.FleetID != 0 {
			t := g.Fleet(w.FleetID)
			if t == nil || t.ShipCount() == 0 || t.ID == f.ID {
				return errors.New("that fleet can't be tracked")
			}
			if _, seen := g.fleetSeen(p, sc, t); !seen {
				return errors.New("that fleet can't be tracked")
			}
			if w.Task != TaskNone {
				return errors.New("a fleet waypoint can't have a task")
			}
			w.X, w.Y, w.PlanetID = t.X, t.Y, -1
		} else if pl := g.Planet(w.PlanetID); pl != nil {
			w.X, w.Y = pl.X, pl.Y
		} else {
			w.PlanetID = -1
			if w.X < 0 || w.Y < 0 || w.X > g.Width || w.Y > g.Height {
				return errors.New("waypoint outside the galaxy")
			}
		}
		if w.Warp < 1 || w.Warp > 10 {
			w.Warp = g.FleetStats(f).IdealWarp
		}
		if w.Task != TaskNone && w.Task != TaskColonize && w.Task != TaskUnload && w.Task != TaskMine && w.Task != TaskStation &&
			w.Task != TaskLoad && w.Task != TaskLoadCol {
			return errors.New("invalid task")
		}
		if w.Mineral < 0 || w.Mineral > NumMinerals {
			return errors.New("invalid mineral")
		}
	}
	f.Waypoints = wps
	// New orders end any mining run (a mine waypoint starts a new one).
	if len(wps) > 0 {
		f.Mining = false
	}
	return nil
}

// SetRepeat turns repeating orders on or off for a fleet.
func (g *Game) SetRepeat(p *Player, fleetID int, repeat bool) error {
	f, err := g.ownFleet(p, fleetID)
	if err != nil {
		return err
	}
	f.Repeat = repeat
	return nil
}

func (g *Game) RenameFleet(p *Player, fleetID int, name string) error {
	f, err := g.ownFleet(p, fleetID)
	if err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 40 {
		return errors.New("invalid name")
	}
	f.Name = name
	return nil
}

// SplitFleet moves count ships of a design into a new fleet.
func (g *Game) SplitFleet(p *Player, fleetID, designID, count int) (*Fleet, error) {
	f, err := g.ownFleet(p, fleetID)
	if err != nil {
		return nil, err
	}
	if err := refitBusy(f); err != nil {
		return nil, err
	}
	idx := -1
	for i, s := range f.Stacks {
		if s.DesignID == designID {
			idx = i
		}
	}
	if idx < 0 || count < 1 || count > f.Stacks[idx].Count {
		return nil, errors.New("invalid split")
	}
	if count == f.ShipCount() {
		return nil, errors.New("cannot split off every ship")
	}
	before := g.FleetStats(f)
	// Worn ships keep their wear; the damaged lead ship stays behind
	// unless the whole stack leaves.
	damage, wear := 0, f.Stacks[idx].Wear
	if count == f.Stacks[idx].Count {
		damage = f.Stacks[idx].Damage
	}
	f.Stacks[idx].Count -= count
	f.removeEmptyStacks()
	nf := g.newFleet(p.ID, fmt.Sprintf("%s #%d", p.Design(designID).Name, g.NextFleetID+1), f.X, f.Y)
	nf.Stacks = []Stack{{DesignID: designID, Count: count, Wear: wear, Damage: damage}}
	nf.Waypoints = append([]Waypoint(nil), f.Waypoints...)
	// Share fuel proportionally to capacity; cargo stays if it fits.
	ns := g.FleetStats(nf)
	share := f.Fuel * float64(ns.FuelCap) / float64(max(1, before.FuelCap))
	nf.Fuel = share
	f.Fuel -= share
	g.rebalanceCargo(f, nf)
	return nf, nil
}

func (g *Game) rebalanceCargo(f, nf *Fleet) {
	cap := g.FleetStats(f).CargoCap
	for f.Cargo.Total() > cap {
		moved := false
		if f.Cargo.Colonists > 0 {
			f.Cargo.Colonists--
			nf.Cargo.Colonists++
			moved = true
		} else {
			for m := 0; m < NumMinerals; m++ {
				if f.Cargo.Minerals[m] > 0 {
					f.Cargo.Minerals[m]--
					nf.Cargo.Minerals[m]++
					moved = true
					break
				}
			}
		}
		if !moved {
			break
		}
	}
}

func (g *Game) MergeFleets(p *Player, intoID, fromID int) error {
	into, err := g.ownFleet(p, intoID)
	if err != nil {
		return err
	}
	from, err := g.ownFleet(p, fromID)
	if err != nil {
		return err
	}
	if into == from {
		return errors.New("cannot merge a fleet with itself")
	}
	if err := refitBusy(into); err != nil {
		return err
	}
	if err := refitBusy(from); err != nil {
		return err
	}
	if dist(into.X, into.Y, from.X, from.Y) > 0.01 {
		return errors.New("fleets must be at the same location")
	}
	for _, s := range from.Stacks {
		found := false
		for i := range into.Stacks {
			if into.Stacks[i].DesignID == s.DesignID {
				// Wear averages over the merged stack, keeping the total;
				// lead-ship damage pools onto one lead ship, which can't be
				// wrecked by it.
				in := &into.Stacks[i]
				worn := in.Wear*in.Count + s.Wear*s.Count
				in.Count += s.Count
				if d := p.Design(s.DesignID); d != nil {
					in.Wear = worn / in.Count
					in.Damage = min(in.Damage+s.Damage+worn%in.Count, max(0, d.Stats().Armor-1-in.Wear))
				}
				found = true
			}
		}
		if !found {
			into.Stacks = append(into.Stacks, s)
		}
	}
	into.Fuel += from.Fuel
	into.Cargo.Colonists += from.Cargo.Colonists
	into.Cargo.Minerals = into.Cargo.Minerals.Add(from.Cargo.Minerals)
	from.Stacks = nil
	g.removeDeadFleets()
	return nil
}

// Transfer moves cargo between a fleet and the planet it orbits. Positive
// values load onto the fleet, negative values unload onto the planet.
// TransferFuel moves fuel from a tanker fleet to another of the player's fleets
// at the same location. An amount of zero or less fills the receiver.
func (g *Game) TransferFuel(p *Player, fromID, toID int, amount float64) error {
	from, err := g.ownFleet(p, fromID)
	if err != nil {
		return err
	}
	to, err := g.ownFleet(p, toID)
	if err != nil {
		return err
	}
	if from == to {
		return errors.New("a fleet cannot refuel itself")
	}
	if dist(from.X, from.Y, to.X, to.Y) > 0.01 {
		return errors.New("fleets must be at the same location")
	}
	if !g.FleetStats(from).Tanker {
		return errors.New("only fleets with a tanker can give fuel")
	}
	space := float64(g.FleetStats(to).FuelCap) - to.Fuel
	if amount <= 0 || amount > space {
		amount = space
	}
	amount = min(amount, from.Fuel)
	if amount < 0.01 {
		return errors.New("nothing to transfer")
	}
	from.Fuel -= amount
	to.Fuel += amount
	return nil
}

func (g *Game) Transfer(p *Player, fleetID int, colonists int, minerals Minerals) error {
	f, err := g.ownFleet(p, fleetID)
	if err != nil {
		return err
	}
	pl := g.PlanetAt(f.X, f.Y)
	if pl == nil {
		return errors.New("fleet is not at a planet")
	}
	own := pl.Owner == p.ID
	if !own && (colonists > 0 || minerals[0] > 0 || minerals[1] > 0 || minerals[2] > 0) {
		return errors.New("can only load from your own planets")
	}
	if !own && colonists < 0 {
		return errors.New("use an unload or colonize waypoint to land colonists on other worlds")
	}
	if colonists > 0 && colonists*100 > pl.Pop-100 {
		return errors.New("not enough colonists on the planet")
	}
	if colonists < 0 && -colonists > f.Cargo.Colonists {
		return errors.New("not enough colonists aboard")
	}
	for m := 0; m < NumMinerals; m++ {
		if minerals[m] > 0 && minerals[m] > pl.Surface[m] {
			return fmt.Errorf("not enough %s on the planet", MineralNames[m])
		}
		if minerals[m] < 0 && -minerals[m] > f.Cargo.Minerals[m] {
			return fmt.Errorf("not enough %s aboard", MineralNames[m])
		}
	}
	nc := f.Cargo
	nc.Colonists += colonists
	nc.Minerals = nc.Minerals.Add(minerals)
	if nc.Total() > g.FleetStats(f).CargoCap {
		return errors.New("not enough cargo space")
	}
	f.Cargo = nc
	pl.Pop -= colonists * 100
	pl.Surface = pl.Surface.Sub(minerals)
	return nil
}

func (g *Game) SetSubmitted(p *Player, v bool) error {
	if err := g.checkActive(p); err != nil {
		return err
	}
	p.Submitted = v
	return nil
}

// UpgradeStation starts installing the next drill or storage upgrade, paying
// for it at once.
func (g *Game) UpgradeStation(p *Player, stationID int, kind string) error {
	if err := g.checkActive(p); err != nil {
		return err
	}
	var s *Station
	for _, st := range g.Stations {
		if st.ID == stationID && st.Owner == p.ID {
			s = st
		}
	}
	if s == nil {
		return errors.New("no such station")
	}
	for _, o := range g.StationOptions(s) {
		if o.Kind != kind {
			continue
		}
		if !o.OK {
			return fmt.Errorf("cannot install %s: %s", o.Name, o.Reason)
		}
		if pl := g.Planet(s.PlanetID); pl != nil && pl.Owner == s.Owner {
			pl.Surface = pl.Surface.Sub(o.Cost)
		} else {
			s.Stock = s.Stock.Sub(o.Cost)
		}
		d := *p.Design(o.DesignID)
		d.Slots = append([]string(nil), d.Slots...)
		s.Upgrade = &StationUpgrade{Kind: UpgradeRefit, Name: o.Name, TurnsLeft: o.Turns, Design: &d}
		return nil
	}
	return errors.New("no such refit: pick one of our station designs with a different layout")
}

// Scrapping returns part of a ship's mineral cost: half at our own worlds,
// three quarters at a station of ours with a dock or repair bay. Battle
// damage scraps for less.
const (
	scrapPct     = 50
	scrapDockPct = 75
)

// ScrapValue is what scrapping fleet f where it is now would return, and
// the percent of the ships' mineral cost that is.
func (g *Game) ScrapValue(f *Fleet) (Minerals, int, error) {
	var out Minerals
	owner := g.Player(f.Owner)
	pl := g.PlanetAt(f.X, f.Y)
	if owner == nil || pl == nil {
		return out, 0, errors.New("ships can only be scrapped in orbit of our worlds or stations")
	}
	st := g.StationAt(pl.ID)
	ownSt := st != nil && st.Owner == f.Owner && (pl.Owner < 0 || pl.Owner == f.Owner)
	if pl.Owner != f.Owner && !ownSt {
		return out, 0, errors.New("ships can only be scrapped in orbit of our worlds or stations")
	}
	if g.hostileAt(f.Owner, pl.X, pl.Y) {
		return out, 0, errors.New("can't scrap ships with armed enemies in orbit")
	}
	if pl.Owner != f.Owner && f.Cargo.Colonists > 0 {
		return out, 0, errors.New("land the colonists at one of our worlds first")
	}
	pct := scrapPct
	if ownSt && (st.Dock || (st.Design != nil && st.Design.Stats().Repair > 0)) {
		pct = scrapDockPct
	}
	for _, s := range f.Stacks {
		d := owner.Design(s.DesignID)
		if d == nil || s.Count <= 0 {
			continue
		}
		ds := d.Stats()
		hp := max(1, ds.Armor*s.Count)
		healthy := max(0, hp-s.TotalDamage())
		for i := range out {
			out[i] += ds.Cost.Minerals[i] * s.Count * pct * healthy / (100 * hp)
		}
	}
	return out, pct, nil
}

// ScrapFleet breaks up a fleet in orbit, landing the salvage and its cargo
// on our world there, or in our station's storage.
func (g *Game) ScrapFleet(p *Player, fleetID int) error {
	f, err := g.ownFleet(p, fleetID)
	if err != nil {
		return err
	}
	if err := refitBusy(f); err != nil {
		return err
	}
	return g.scrap(f)
}

func (g *Game) scrap(f *Fleet) error {
	val, _, err := g.ScrapValue(f)
	if err != nil {
		return err
	}
	p := g.Player(f.Owner)
	pl := g.PlanetAt(f.X, f.Y)
	got := val.Add(f.Cargo.Minerals)
	lost := 0
	if pl.Owner == f.Owner {
		pl.Surface = pl.Surface.Add(got)
		pl.Pop += f.Cargo.Colonists * 100
	} else {
		st := g.StationAt(pl.ID)
		space := max(0, st.Cap-st.Stock.Total())
		if t := got.Total(); t > space {
			for i := range got {
				got[i] = got[i] * space / t
			}
			lost = t - got.Total()
		}
		st.Stock = st.Stock.Add(got)
	}
	msg := fmt.Sprintf("%s was scrapped at %s: %d %s, %d %s and %d %s salvaged.", f.Name, pl.Name,
		val[0], MineralNames[0], val[1], MineralNames[1], val[2], MineralNames[2])
	if lost > 0 {
		msg += fmt.Sprintf(" The station's storage is full: %d kT were lost.", lost)
	}
	p.Message(msg)
	f.Stacks = nil
	g.removeDeadFleets()
	return nil
}
