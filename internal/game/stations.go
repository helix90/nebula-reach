package game

import (
	"fmt"
	"math"
	"strings"
)

// Space stations are designs on engineless station hulls. They are built
// packed at a planet, towed slowly to a planet or asteroid field and
// deployed there: one station per planet. A deployed station mines with its
// drills, stores ore in its silos, builds ships at its dock and fights in
// every battle at its planet. It can be refitted to another station design.

const (
	stationBaseCap  = 300 // kT of storage before silos
	stationMineMult = 2   // mining parts on a station dig twice as fast
	refitTurns      = 3
	rehullTurns     = 5
	UpgradeRefit    = "refit"
)

// stationShortName is the last word of a station hull's name ("Outpost").
func stationShortName(hullID string) string {
	h := HullByID(hullID)
	if h == nil {
		return "Station"
	}
	f := strings.Fields(h.Name)
	return f[len(f)-1]
}

// applyStationDesign sets a station's working values from its design,
// keeping the share of armor it has left.
func applyStationDesign(s *Station, d *Design) {
	cp := *d
	cp.Slots = append([]string(nil), d.Slots...)
	s.Design = &cp
	ds := d.Stats()
	s.Mining = stationMineMult * ds.Mining
	s.Cap = stationBaseCap + stationMineMult*ds.Cargo
	old := s.MaxArmor
	s.MaxArmor = max(1, ds.Armor)
	if old > 0 {
		s.Armor = max(1, s.MaxArmor*s.Armor/old)
	} else {
		s.Armor = s.MaxArmor
	}
	s.Scan = max(30, ds.Scan)
	s.Dock = ds.Dock
	if !s.Dock {
		s.Queue = nil
	}
}

// deployStation unfolds a packed station from the fleet at a planet. It
// reports whether the fleet carried one.
func (g *Game) deployStation(f *Fleet, pl *Planet) bool {
	owner := g.Players[f.Owner]
	for i, st := range f.Stacks {
		d := owner.Design(st.DesignID)
		if d == nil || st.Count <= 0 || !d.Stats().Packed {
			continue
		}
		if s := g.StationAt(pl.ID); s != nil {
			why := "a planet holds only one station"
			if s.Owner == f.Owner {
				why += "; refit it to a new design instead"
			}
			owner.Message(fmt.Sprintf("%s cannot deploy at %s: %s already orbits there (%s).", f.Name, pl.Name, s.Name, why))
			return true
		}
		g.NextStationID++
		s := &Station{ID: g.NextStationID, Owner: f.Owner, Name: pl.Name + " " + stationShortName(d.Hull), PlanetID: pl.ID, Built: g.Turn}
		applyStationDesign(s, d)
		if st.Count == 1 && st.TotalDamage() > 0 {
			// Damage taken under tow carries over.
			s.Armor = max(1, s.Armor-st.TotalDamage())
		}
		g.Stations = append(g.Stations, s)
		f.Stacks[i].Count--
		f.removeEmptyStacks()
		owner.Message(fmt.Sprintf("%s is operational: %s.", s.Name, stationSummary(s)))
		return true
	}
	return false
}

// stationSummary describes what a station does, for messages.
func stationSummary(s *Station) string {
	var parts []string
	ds := s.Design.Stats()
	if ds.Damage > 0 {
		parts = append(parts, fmt.Sprintf("%d damage per round", ds.Damage))
	}
	parts = append(parts, fmt.Sprintf("%d armor", s.MaxArmor))
	if ds.Shield > 0 {
		parts = append(parts, fmt.Sprintf("%d shields", ds.Shield))
	}
	if s.Mining > 0 {
		parts = append(parts, fmt.Sprintf("mining %d kT per mineral per turn at full concentration", s.Mining))
	}
	if s.Dock {
		parts = append(parts, "a dock that refuels our fleets and builds ships")
	}
	if ds.Repair > 0 {
		parts = append(parts, fmt.Sprintf("a repair bay fixing %d%% of a ship's armor a turn", ds.Repair))
	}
	if ds.Upkeep > 0 {
		parts = append(parts, fmt.Sprintf("upkeep %d resources a turn", ds.Upkeep))
	}
	return strings.Join(parts, ", ")
}

// legacyStationDesign describes a station built from an old kit as the
// nearest station design. The station keeps its own mining, storage and
// armor values until it is refitted.
func legacyStationDesign(s *Station) *Design {
	drill := "mininglaser"
	for _, id := range []string{"gravharvester", "coredrill", "stripminer"} {
		if c := ComponentByID(id); c != nil && s.Mining >= stationMineMult*(10+c.Mining) {
			drill = id
			break
		}
	}
	if s.Dock {
		return &Design{Name: "Legacy Dock", Hull: "platform", Slots: []string{"", "", "", "dockmodule", "drillrig", drill}}
	}
	return &Design{Name: "Legacy Station", Hull: "outpost", Slots: []string{"", "drillrig", drill}}
}

// convertStations gives stations built from old kits a design, finishing any
// old-style upgrade they were installing.
func (g *Game) convertStations() bool {
	changed := false
	for _, s := range g.Stations {
		if s.Design != nil {
			continue
		}
		if u := s.Upgrade; u != nil {
			switch u.Kind {
			case "drill":
				s.Mining += 40
			case "storage":
				s.Cap += 400
				s.MaxArmor += 60
				s.Armor += 60
			}
			s.Upgrade = nil
		}
		s.Design = legacyStationDesign(s)
		changed = true
	}
	return changed
}

// stationDesigns lists a player's station designs.
func (p *Player) stationDesigns() []*Design {
	var out []*Design
	for _, d := range p.Designs {
		if h := HullByID(d.Hull); h != nil && h.Station {
			out = append(out, d)
		}
	}
	return out
}

// refitCost is the minerals for refitting a station from one design to
// another: the new parts, and the new hull less half the old one when the
// hull changes. Parts it already has are kept.
func refitCost(from, to *Design) (Minerals, int) {
	var cost Minerals
	turns := refitTurns
	if from.Hull != to.Hull {
		turns = rehullTurns
		nh, oh := HullByID(to.Hull), HullByID(from.Hull)
		cost = nh.Minerals
		if oh != nil {
			for i := range cost {
				cost[i] = max(0, cost[i]-oh.Minerals[i]/2)
			}
		}
	}
	have := map[string]int{}
	for _, id := range from.Slots {
		have[id]++
	}
	for _, id := range to.Slots {
		if id == "" {
			continue
		}
		if have[id] > 0 {
			have[id]--
			continue
		}
		if c := ComponentByID(id); c != nil {
			cost = cost.Add(c.Minerals)
		}
	}
	return cost, turns
}

// refitEffect summarises what a refit changes.
func refitEffect(s *Station, to *Design) string {
	tmp := &Station{MaxArmor: s.MaxArmor, Armor: s.MaxArmor}
	applyStationDesign(tmp, to)
	a, b := s.Design.Stats(), to.Stats()
	var out []string
	add := func(name string, x, y int) {
		if x != y {
			out = append(out, fmt.Sprintf("%s %d → %d", name, x, y))
		}
	}
	add("damage", a.Damage, b.Damage)
	add("armor", s.MaxArmor, tmp.MaxArmor)
	add("shields", a.Shield, b.Shield)
	add("mining", s.Mining, tmp.Mining)
	add("storage", s.Cap, tmp.Cap)
	add("scan", s.Scan, tmp.Scan)
	if s.Dock != tmp.Dock {
		if tmp.Dock {
			out = append(out, "adds a dock")
		} else {
			out = append(out, "removes the dock")
		}
	}
	if a.Repair != b.Repair {
		out = append(out, fmt.Sprintf("repair bay %d%% → %d%%", a.Repair, b.Repair))
	}
	add("upkeep", a.Upkeep, b.Upkeep)
	if len(out) == 0 {
		return "same values, new layout"
	}
	return strings.Join(out, ", ")
}

// sameLayout reports whether two designs have the same hull and parts.
func sameLayout(a, b *Design) bool {
	return a != nil && b != nil && a.Hull == b.Hull && equalSlots(a.Slots, b.Slots)
}

// StationOptions lists the refits open to a station: one for every station
// design of ours with a different layout.
func (g *Game) StationOptions(s *Station) []StationOption {
	p := g.Player(s.Owner)
	if p == nil || s.Design == nil {
		return nil
	}
	var out []StationOption
	for _, d := range p.stationDesigns() {
		if sameLayout(d, s.Design) {
			continue
		}
		cost, turns := refitCost(s.Design, d)
		o := StationOption{Kind: fmt.Sprintf("%s:%d", UpgradeRefit, d.ID), DesignID: d.ID, Name: "Refit to " + d.Name,
			Effect: refitEffect(s, d), Cost: cost, Turns: turns}
		switch {
		case s.Upgrade != nil:
			o.Reason = "already installing " + s.Upgrade.Name
		case !g.stationFunds(s).Covers(o.Cost):
			o.Reason = "not enough minerals " + g.stationFundsName(s)
		default:
			o.OK = true
		}
		out = append(out, o)
	}
	return out
}

// progressUpgrade advances a station's refit and applies it when done.
func (g *Game) progressUpgrade(s *Station) {
	u := s.Upgrade
	if u == nil {
		return
	}
	u.TurnsLeft--
	if u.TurnsLeft > 0 {
		return
	}
	s.Upgrade = nil
	if u.Design == nil {
		return
	}
	// A station named after its hull takes the new hull's name.
	if s.Design != nil && s.Name == g.planetName(s.PlanetID)+" "+stationShortName(s.Design.Hull) {
		s.Name = g.planetName(s.PlanetID) + " " + stationShortName(u.Design.Hull)
	}
	applyStationDesign(s, u.Design)
	g.Players[s.Owner].Message(fmt.Sprintf("%s finished its %s: %s.", s.Name, strings.ToLower(u.Name[:1])+u.Name[1:], stationSummary(s)))
}

func (g *Game) planetName(id int) string {
	if pl := g.Planet(id); pl != nil {
		return pl.Name
	}
	return ""
}

// stationUpkeep charges every deployed station's upkeep to its owner's
// research budget.
func (g *Game) stationUpkeep(budget []int) {
	for _, s := range g.Stations {
		if s.Design == nil || s.Owner < 0 || s.Owner >= len(budget) {
			continue
		}
		budget[s.Owner] = max(0, budget[s.Owner]-s.Design.Stats().Upkeep)
	}
}

// StationUpkeep is a player's total station upkeep per turn.
func (g *Game) StationUpkeep(id int) int {
	n := 0
	for _, s := range g.Stations {
		if s.Owner == id && s.Design != nil {
			n += s.Design.Stats().Upkeep
		}
	}
	return n
}

// newStationCombatant puts a station into a battle at its planet. It never
// moves; its armor carries over from earlier fights.
func (g *Game) newStationCombatant(s *Station) *combatant {
	owner := g.Players[s.Owner]
	d := s.Design
	if d == nil {
		d = legacyStationDesign(s)
	}
	ds := d.Stats()
	c := &combatant{owner: s.Owner, station: s, name: s.Name, hull: HullByID(d.Hull).Name,
		armor: float64(max(1, s.MaxArmor)), count: 1, start: 1}
	c.leadDmg = float64(max(0, s.MaxArmor-s.Armor))
	shieldMult := 1 + 0.05*float64(owner.Tech[FieldEnergy])
	c.shieldMax = float64(ds.Shield) * shieldMult
	c.shield = c.shieldMax
	c.regen = float64(ds.Regen) * shieldMult
	c.weapons, c.maxRange = weaponGroups(owner, d, ds)
	return c
}

// weaponGroups builds the weapon groups for one ship of a design.
func weaponGroups(owner *Player, d *Design, ds DesignStats) ([]weaponGroup, float64) {
	wpnMult := 1 + 0.03*float64(owner.Tech[FieldWeapons])
	accBonus := float64(ds.Targeting+owner.Tech[FieldElectronics]) / 100
	var out []weaponGroup
	maxRange := 0.0
	idx := map[string]int{}
	for _, cid := range d.Slots {
		comp := ComponentByID(cid)
		if comp == nil || comp.Kind != KindWeapon {
			continue
		}
		i, ok := idx[cid]
		if !ok {
			acc := 1.0
			if comp.Class == ClassMissile {
				acc = math.Min(0.98, float64(comp.Accuracy)/100+accBonus)
			}
			i = len(out)
			idx[cid] = i
			out = append(out, weaponGroup{dmg: float64(comp.Damage) * wpnMult, rng: comp.Range, class: comp.Class, accuracy: acc})
		}
		out[i].perShip++
		maxRange = math.Max(maxRange, comp.Range)
	}
	return out, maxRange
}

// removeStation takes a destroyed station out of the game.
func (g *Game) removeStation(s *Station) {
	out := g.Stations[:0]
	for _, o := range g.Stations {
		if o != s {
			out = append(out, o)
		}
	}
	g.Stations = out
}

// stationIdleReason says why a station mines nothing.
func (g *Game) stationIdleReason(s *Station, pl *Planet) string {
	switch {
	case s.Mining == 0:
		return "no mining parts"
	case pl == nil:
		return "no planet"
	case pl.Owner >= 0 && pl.Owner != s.Owner:
		if o := g.Player(pl.Owner); o != nil {
			return o.Name + " holds this world"
		}
		return "another empire holds this world"
	}
	rate := float64(s.Mining)
	if o := g.Player(s.Owner); o != nil {
		rate *= o.Race.MineMult
	}
	need := int(math.Ceil(100 / rate))
	return fmt.Sprintf("the deposits are worked out. Concentrations are %d / %d / %d, and this station's drills need at least %d to bring up 1 kT a turn",
		pl.Conc[0], pl.Conc[1], pl.Conc[2], need)
}
