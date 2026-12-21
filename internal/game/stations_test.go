package game

import (
	"math"
	"math/rand"
	"strings"
	"testing"
)

// stationTestGame gives two players every technology and returns a free
// asteroid field.
func stationTestGame(t *testing.T) (*Game, *Player, *Player, *Planet) {
	t.Helper()
	g := newTestGame(t, 2, 0, "small")
	for _, p := range g.Players {
		for i := range p.Tech {
			p.Tech[i] = 15
		}
		for _, c := range Components {
			p.Unlocked[c.ID] = true
		}
	}
	for _, pl := range g.Planets {
		if pl.Asteroid {
			return g, g.Players[0], g.Players[1], pl
		}
	}
	t.Skip("no asteroid field")
	return nil, nil, nil, nil
}

func placeStation(g *Game, p *Player, d *Design, pl *Planet) *Station {
	f := g.newFleet(p.ID, "Tow", pl.X, pl.Y)
	f.Stacks = []Stack{{DesignID: d.ID, Count: 1}}
	g.buildStation(f, pl)
	return g.StationAt(pl.ID)
}

func TestStationDesignRules(t *testing.T) {
	g, p, _, _ := stationTestGame(t)
	ok := []Design{
		{Name: "Fort", Hull: "starbase", Slots: []string{"heavybattery", "battery", "lance", "", "", "", "citadelplate", "bulwark", "tachyonnet", "dockmodule", "oresilo"}},
	}
	bad := map[string]Design{
		"station part on a ship": {Name: "X", Hull: "corvette", Slots: []string{"ion", "battery", "pulse", "steel"}},
		"engine on a station":    {Name: "X", Hull: "outpost", Slots: []string{"", "ion", ""}},
		"cloak on a station":     {Name: "X", Hull: "outpost", Slots: []string{"", "shadowweave", ""}},
		"obsolete kit":           {Name: "X", Hull: "miningbarge", Slots: []string{"ion", "stationkit", "", ""}},
	}
	for _, d := range ok {
		if err := g.ValidateDesign(p, &d); err != nil {
			t.Errorf("%s: %v", d.Name, err)
		}
	}
	for why, d := range bad {
		if err := g.ValidateDesign(p, &d); err == nil {
			t.Errorf("%s was accepted", why)
		}
	}
	// A packed station tows slowly, burns no fuel and can't fight.
	fort := p.addDesign("Fort", ok[0].Hull, ok[0].Slots...)
	ds := fort.Stats()
	if !ds.Packed || ds.MaxWarp != TowWarp || !ds.Ramscoop || ds.Damage == 0 || ds.Upkeep != 4 {
		t.Fatalf("packed stats %+v", ds)
	}
	f := g.newFleet(p.ID, "Tow", 0, 0)
	f.Stacks = []Stack{{DesignID: fort.ID, Count: 1}}
	if fs := g.FleetStats(f); fs.Damage != 0 || fs.Shield != 0 || fs.MaxWarp != TowWarp || fs.Mining != 0 {
		t.Errorf("packed fleet stats %+v", fs)
	}
	// AI ship designs never pick station-only parts.
	q := g.Players[1]
	q.IsAI = true
	g.aiDesigns(q)
	for _, d := range q.Designs {
		h := HullByID(d.Hull)
		for _, id := range d.Slots {
			if c := ComponentByID(id); c != nil && c.StationOnly && !h.Station {
				t.Errorf("AI design %s carries %s", d.Name, c.Name)
			}
		}
	}
	if d := q.designByName("AI Outpost"); d == nil || d.Stats().Mining == 0 || d.Stats().Damage == 0 {
		t.Errorf("AI outpost %+v", d)
	}
}

func TestStationsFight(t *testing.T) {
	g, p, enemy, rock := stationTestGame(t)
	fort := p.addDesign("Fort", "platform", "battery", "battery", "battery", "fortress", "fortress", "projector")
	s := placeStation(g, p, fort, rock)
	if s == nil || s.MaxArmor != 600+500 || s.Armor != s.MaxArmor {
		t.Fatalf("station %+v", s)
	}
	// An armed station holds its orbit: enemy colony and station ships
	// can't use it.
	tug := enemy.addDesign("Tug", "outpost", "", "drillrig", "")
	tf := g.newFleet(enemy.ID, "Tug", rock.X, rock.Y)
	tf.Stacks = []Stack{{DesignID: tug.ID, Count: 1}}
	if !g.blockedTask(tf, Waypoint{PlanetID: rock.ID, Task: TaskStation}) {
		t.Error("an armed station should block enemy station building")
	}
	g.Fleets = g.Fleets[:len(g.Fleets)-1]

	// A couple of light raiders lose to it; it keeps its damage afterwards.
	gun := enemy.addDesign("Gun", "corvette", "ion", "pulse", "pulse", "steel")
	raid := g.newFleet(enemy.ID, "Raid", rock.X, rock.Y)
	raid.Stacks = []Stack{{DesignID: gun.ID, Count: 2}}
	g.resolveCombat(rand.New(rand.NewSource(1)))
	if raid.ShipCount() != 0 {
		t.Errorf("raiders left: %d", raid.ShipCount())
	}
	rec := g.Battles[len(g.Battles)-1]
	stationUnit := -1
	for i, u := range rec.Units {
		if u.Station {
			stationUnit = i
		}
	}
	if stationUnit < 0 {
		t.Fatal("the station should be in the battle record")
	}
	fired := false
	for _, r := range rec.Rounds {
		for _, sh := range r.Shots {
			fired = fired || sh.From == stationUnit
		}
	}
	if !fired {
		t.Error("the station never fired")
	}
	// Crews repair between battles.
	s.Armor = s.MaxArmor / 2
	g.repairStations()
	if s.Armor != s.MaxArmor/2+s.MaxArmor/10 {
		t.Errorf("armor after repair %d", s.Armor)
	}

	// A big fleet destroys it, and both sides hear about it.
	cruiser := enemy.addDesign("Cruiser", "cruiser", "fusion", "fusion", "lance", "lance", "lance", "lance", "nanoweave", "nanoweave", "phase")
	big := g.newFleet(enemy.ID, "Armada", rock.X, rock.Y)
	big.Stacks = []Stack{{DesignID: cruiser.ID, Count: 6}}
	for i := 0; i < 5 && g.StationAt(rock.ID) != nil; i++ {
		g.resolveCombat(rand.New(rand.NewSource(int64(i))))
	}
	if g.StationAt(rock.ID) != nil {
		t.Fatal("the armada should destroy the station")
	}
	lost := false
	for _, m := range p.Messages {
		lost = lost || strings.Contains(m, "the station "+s.Name)
	}
	if !lost {
		t.Error("no loss report for the station")
	}

	// A packed station under tow is a helpless target.
	tow := g.newFleet(p.ID, "Tow", 7, 7)
	tow.Stacks = []Stack{{DesignID: fort.ID, Count: 1}}
	pirate := g.newFleet(enemy.ID, "Pirate", 7, 7)
	pirate.Stacks = []Stack{{DesignID: gun.ID, Count: 1}}
	g.resolveCombat(rand.New(rand.NewSource(3)))
	rec = g.Battles[len(g.Battles)-1]
	for _, r := range rec.Rounds {
		for _, sh := range r.Shots {
			if rec.Units[sh.From].Owner == p.ID {
				t.Fatal("a packed station fired")
			}
		}
	}
}

func TestStationUpkeepAndConversion(t *testing.T) {
	g, p, _, rock := stationTestGame(t)
	fort := p.addDesign("Fort", "starbase", "battery", "", "", "", "", "", "", "", "", "", "")
	placeStation(g, p, fort, rock)
	if g.StationUpkeep(p.ID) != 4 {
		t.Fatalf("upkeep %d", g.StationUpkeep(p.ID))
	}
	budget := make([]int, len(g.Players))
	budget[p.ID] = 10
	g.stationUpkeep(budget)
	if budget[p.ID] != 6 {
		t.Errorf("budget after upkeep %d", budget[p.ID])
	}

	// Stations from before station hulls get a design on load, finishing
	// any old upgrade, and keep their values.
	g.Stations = append(g.Stations,
		&Station{ID: 90, Owner: p.ID, Name: "Old", PlanetID: 1, Mining: 30, Cap: 300, Armor: 240, MaxArmor: 240, Scan: 30},
		&Station{ID: 91, Owner: p.ID, Name: "Old Dock", PlanetID: 2, Dock: true, Mining: 0, Cap: 300, Armor: 500, MaxArmor: 500,
			Upgrade: &StationUpgrade{Kind: "storage", Name: "Storage Bay I", TurnsLeft: 1}})
	g.Version = 2
	if !g.Migrate() {
		t.Fatal("migration should convert stations")
	}
	old, dock := g.Stations[1], g.Stations[2]
	if old.Design == nil || old.Design.Hull != "outpost" || old.Mining != 30 || old.MaxArmor != 240 {
		t.Errorf("converted station %+v", old)
	}
	if dock.Design == nil || !dock.Design.Stats().Dock || dock.Upgrade != nil || dock.Cap != 700 {
		t.Errorf("converted dock %+v", dock)
	}
	if p.designByName("Mining Outpost") == nil {
		t.Error("players should get a station design")
	}
	// Old kit ships still deploy, and their stations are converted too.
	kit := p.addDesign("Kit Ship", "miningbarge", "ion", "stationkit", "mininglaser", "cargopod")
	var free *Planet
	for _, pl := range g.Planets {
		if pl.Owner < 0 && g.StationAt(pl.ID) == nil {
			free = pl
			break
		}
	}
	if s := placeStation(g, p, kit, free); s == nil || s.Design == nil || s.Mining != 2*(10+5) {
		t.Errorf("kit station %+v", s)
	}
	g.GenerateTurn()
}

func TestShipDamageAndRepair(t *testing.T) {
	g, p, enemy, rock := stationTestGame(t)
	var home *Planet
	for _, pl := range g.Planets {
		if pl.Owner == p.ID {
			home = pl
		}
	}
	cruiser := p.addDesign("Cruiser", "cruiser", "fusion", "fusion", "lance", "lance", "lance", "lance", "steel", "", "")
	armor := cruiser.Stats().Armor
	gun := enemy.addDesign("Gun", "corvette", "ion", "siege", "siege", "")

	// A battle leaves wear on every surviving ship, and more on the lead.
	f := g.newFleet(p.ID, "Cruisers", 7, 7)
	f.Stacks = []Stack{{DesignID: cruiser.ID, Count: 2}}
	foe := g.newFleet(enemy.ID, "Raid", 7, 7)
	foe.Stacks = []Stack{{DesignID: gun.ID, Count: 2}}
	g.resolveCombat(rand.New(rand.NewSource(1)))
	if foe.ShipCount() != 0 || f.ShipCount() != 2 {
		t.Fatalf("battle went wrong: ours %d, theirs %d", f.ShipCount(), foe.ShipCount())
	}
	st := f.Stacks[0]
	dmg := st.TotalDamage()
	if st.Wear <= 0 || st.Wear+st.Damage >= armor {
		t.Fatalf("after battle: wear %d, lead damage %d (armor %d)", st.Wear, st.Damage, armor)
	}
	if fs := g.FleetStats(f); fs.Armor != 2*armor-dmg || fs.Damaged != dmg {
		t.Errorf("fleet armor %d, damaged %d", fs.Armor, fs.Damaged)
	}
	// It carries into the next battle.
	if c := g.newShipCombatant(f, 0); c.wear != float64(st.Wear) || c.leadDmg != float64(st.Damage) {
		t.Errorf("next battle starts with wear %v, lead %v", c.wear, c.leadDmg)
	}

	// Splitting off one ship: both keep the wear, the damaged lead stays.
	// Merging averages the wear and pools the lead damage, capped.
	f.Stacks[0].Wear, f.Stacks[0].Damage = 40, armor-50
	nf, err := g.SplitFleet(p, f.ID, cruiser.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if f.Stacks[0].Damage != armor-50 || nf.Stacks[0].Damage != 0 || nf.Stacks[0].Wear != 40 {
		t.Errorf("split: lead damage %d / %d, wear %d", f.Stacks[0].Damage, nf.Stacks[0].Damage, nf.Stacks[0].Wear)
	}
	nf.Stacks[0].Wear, nf.Stacks[0].Damage = 0, 50
	if err := g.MergeFleets(p, f.ID, nf.ID); err != nil {
		t.Fatal(err)
	}
	if m := f.Stacks[0]; m.Wear != 20 || m.Damage != armor-1-20 {
		t.Errorf("merged: wear %d, lead damage %d", m.Wear, m.Damage)
	}

	// No repairs in deep space.
	f.Stacks[0].Wear, f.Stacks[0].Damage = 0, 500
	g.repairShips()
	if f.Stacks[0].Damage != 500 {
		t.Errorf("repaired in deep space: %d", f.Stacks[0].Damage)
	}
	// Our own world repairs a fifth of a ship's armor a turn...
	f.X, f.Y = home.X, home.Y
	g.repairShips()
	if want := 500 - armor*shipyardRepair/100; f.Stacks[0].Damage != max(0, want) {
		t.Errorf("home repair left %d, want %d", f.Stacks[0].Damage, want)
	}
	// Wear is fixed first, on every ship at once.
	f.Stacks[0].Wear, f.Stacks[0].Damage = 100, 100
	g.repairShips()
	if fix := armor * shipyardRepair / 100; f.Stacks[0].Wear != 0 || f.Stacks[0].Damage != 100-(fix-100) {
		t.Errorf("repair of worn ships: wear %d, lead damage %d", f.Stacks[0].Wear, f.Stacks[0].Damage)
	}
	// ...but not with an armed enemy in orbit.
	f.Stacks[0].Wear, f.Stacks[0].Damage = 0, 500
	raid := g.newFleet(enemy.ID, "Siege", home.X, home.Y)
	raid.Stacks = []Stack{{DesignID: gun.ID, Count: 1}}
	g.repairShips()
	if f.Stacks[0].Damage != 500 || g.RepairRate(p.ID, home) != 0 {
		t.Error("repaired under siege")
	}
	g.Fleets = g.Fleets[:len(g.Fleets)-1]

	// A repair bay works anywhere we have a station, and faster.
	bay := p.addDesign("Bay", "outpost", "", "repairbay", "fortress")
	s := placeStation(g, p, bay, rock)
	if g.RepairRate(p.ID, rock) != 50 || !strings.Contains(stationSummary(s), "repair bay") {
		t.Fatalf("repair rate at the bay %d", g.RepairRate(p.ID, rock))
	}
	f.X, f.Y = rock.X, rock.Y
	f.Stacks[0].Wear, f.Stacks[0].Damage = 0, armor-1
	g.repairShips()
	if want := armor - 1 - armor/2; f.Stacks[0].Damage != want {
		t.Errorf("bay repair left %d, want %d", f.Stacks[0].Damage, want)
	}
	// The bay speeds up the station's own repairs too.
	s.Armor = 1
	g.repairStations()
	if s.Armor != 1+s.MaxArmor/2 {
		t.Errorf("station armor after a turn %d/%d", s.Armor, s.MaxArmor)
	}
	// The AI's forward dock carries one.
	q := g.Players[1]
	q.IsAI = true
	g.aiDesigns(q)
	if d := q.designByName("AI Dock"); d == nil || d.Stats().Repair == 0 {
		t.Errorf("AI dock %+v", d)
	}
}

func TestAIRepairsDamagedFleets(t *testing.T) {
	g, p, _, _ := stationTestGame(t)
	p.IsAI = true
	var home *Planet
	for _, pl := range g.Planets {
		if pl.Owner == p.ID {
			home = pl
		}
	}
	d := p.addDesign("Cruiser", "cruiser", "fusion", "fusion", "lance", "lance", "lance", "lance", "steel", "", "")
	armor := d.Stats().Armor
	f := g.newFleet(p.ID, "Battered", home.X+20, home.Y)
	f.Fuel = 10000
	f.Stacks = []Stack{{DesignID: d.ID, Count: 6, Wear: armor * 2 / 5}}
	g.aiWarships(p, home, []*Fleet{f})
	if len(f.Waypoints) != 1 || f.Waypoints[0].PlanetID != home.ID {
		t.Fatalf("damaged fleet orders %+v, want home", f.Waypoints)
	}
	// At home it waits for repairs instead of setting out.
	f.X, f.Y, f.Waypoints = home.X, home.Y, nil
	g.aiWarships(p, home, []*Fleet{f})
	if len(f.Waypoints) != 0 {
		t.Fatalf("damaged fleet left home: %+v", f.Waypoints)
	}
}

func TestScrapShips(t *testing.T) {
	g, p, enemy, rock := stationTestGame(t)
	var home *Planet
	for _, pl := range g.Planets {
		if pl.Owner == p.ID {
			home = pl
		}
	}
	picket := p.designByName("Picket")
	cost := picket.Stats().Cost.Minerals

	// Half the minerals back at our own world, plus the cargo.
	f := g.newFleet(p.ID, "Old guard", home.X, home.Y)
	f.Stacks = []Stack{{DesignID: picket.ID, Count: 4}}
	f.Cargo.Minerals = Minerals{5, 0, 0}
	before := home.Surface
	if err := g.ScrapFleet(p, f.ID); err != nil {
		t.Fatal(err)
	}
	if g.Fleet(f.ID) != nil {
		t.Fatal("scrapped fleet still exists")
	}
	if got := home.Surface[0] - before[0]; got != cost[0]*4/2+5 {
		t.Errorf("salvaged %d ferrite, want %d", got, cost[0]*4/2+5)
	}

	// Battle damage scraps for less.
	f = g.newFleet(p.ID, "Wrecks", home.X, home.Y)
	armor := picket.Stats().Armor
	f.Stacks = []Stack{{DesignID: picket.ID, Count: 2, Wear: armor / 2}}
	if v, pct, _ := g.ScrapValue(f); pct != 50 || v[0] != cost[0]*2*50*(armor-armor/2)/(100*armor) {
		t.Errorf("damaged ships scrap for %v at %d%%", v, pct)
	}

	// Not in deep space, not at someone else's world, not under fire.
	f.X, f.Y = rock.X+3, rock.Y+3
	if err := g.ScrapFleet(p, f.ID); err == nil {
		t.Error("scrapped in deep space")
	}
	f.X, f.Y = home.X, home.Y
	foe := g.newFleet(enemy.ID, "Raid", home.X, home.Y)
	foe.Stacks = []Stack{{DesignID: enemy.designByName("Picket").ID, Count: 1}}
	if err := g.ScrapFleet(p, f.ID); err == nil {
		t.Error("scrapped with an armed enemy in orbit")
	}
	foe.Stacks = nil
	g.removeDeadFleets()

	// Three quarters at our station with a repair bay, into its storage.
	bay := p.addDesign("Bay", "platform", "battery", "", "", "repairbay", "", "")
	if err := g.ValidateDesign(p, bay); err != nil {
		t.Fatal(err)
	}
	st := placeStation(g, p, bay, rock)
	if st == nil {
		t.Fatal("no station")
	}
	f = g.newFleet(p.ID, "Old guard 2", rock.X, rock.Y)
	f.Stacks = []Stack{{DesignID: picket.ID, Count: 4}}
	if _, pct, err := g.ScrapValue(f); err != nil || pct != 75 {
		t.Fatalf("at a repair bay: %d%%, %v", pct, err)
	}
	stock := st.Stock.Total()
	if err := g.ScrapFleet(p, f.ID); err != nil {
		t.Fatal(err)
	}
	if st.Stock.Total() <= stock {
		t.Error("salvage didn't reach the station's storage")
	}
}

func TestAIScrapsObsoleteWarships(t *testing.T) {
	g := newTestGame(t, 0, 2, "small")
	p := g.Players[0]
	for i := range p.Tech {
		p.Tech[i] = 12
	}
	for _, c := range Components {
		p.Unlocked[c.ID] = true
	}
	g.aiDesigns(p)
	var home *Planet
	for _, pl := range g.Planets {
		if pl.Owner == p.ID && pl.Homeworld {
			home = pl
		}
	}
	g.Fleets = nil
	old := g.newFleet(p.ID, "Pickets", home.X, home.Y)
	old.Stacks = []Stack{{DesignID: p.designByName("Picket").ID, Count: 3}}
	modern := g.newFleet(p.ID, "Line", home.X, home.Y)
	modern.Stacks = []Stack{{DesignID: p.designByName("AI Warship").ID, Count: 1}}

	// Plenty of minerals at home: keep them.
	home.Surface = Minerals{100000, 100000, 100000}
	g.aiScrap(p)
	if g.Fleet(old.ID) == nil {
		t.Fatal("scrapped old ships with minerals to spare")
	}
	// Short of minerals: the outclassed ships go, the modern one stays.
	home.Surface = Minerals{}
	g.aiScrap(p)
	if g.Fleet(old.ID) != nil {
		t.Error("kept obsolete pickets while short of minerals")
	}
	if g.Fleet(modern.ID) == nil {
		t.Error("scrapped a current warship")
	}
	if home.Surface.Total() == 0 {
		t.Error("no salvage landed")
	}
}

func TestShipRefitsAtDocks(t *testing.T) {
	g, p, enemy, rock := stationTestGame(t)
	old := p.addDesign("Gunboat", "cruiser", "fusion", "fusion", "pulse", "pulse", "pulse", "pulse", "steel", "", "")
	neu := p.addDesign("Gunboat II", "cruiser", "fusion", "fusion", "lance", "lance", "lance", "lance", "steel", "", "")
	other := p.addDesign("Corvette", "corvette", "ion", "pulse", "pulse", "steel")
	for _, d := range []*Design{old, neu, other} {
		if err := g.ValidateDesign(p, d); err != nil {
			t.Fatal(err)
		}
	}
	f := g.newFleet(p.ID, "Line", rock.X, rock.Y)
	f.Stacks = []Stack{{DesignID: old.ID, Count: 3}, {DesignID: other.ID, Count: 1}}

	// No dock yet.
	if _, err := g.ShipRefitOptions(f); err == nil {
		t.Fatal("refit offered without a dock")
	}
	dockD := p.addDesign("Yard", "platform", "battery", "", "", "dockmodule", "", "")
	if err := g.ValidateDesign(p, dockD); err != nil {
		t.Fatal(err)
	}
	dock := placeStation(g, p, dockD, rock)
	if dock == nil || !dock.Dock {
		t.Fatal("no dock")
	}
	opts, err := g.ShipRefitOptions(f)
	if err != nil {
		t.Fatal(err)
	}
	var o *ShipRefitOption
	for i := range opts {
		if p.Design(opts[i].From).Hull != p.Design(opts[i].To).Hull {
			t.Fatalf("refit across hulls offered: %+v", opts[i])
		}
		if opts[i].From == old.ID && opts[i].To == neu.ID {
			o = &opts[i]
		}
	}
	if o == nil {
		t.Fatal("no refit to the new design")
	}
	lance := ComponentByID("lance").Minerals
	if o.Cost[0] != 3*4*lance[0] || o.OK {
		t.Fatalf("cost %v (want 4 lances x 3 ships), ok %v with an empty dock", o.Cost, o.OK)
	}
	dock.Stock = Minerals{5000, 5000, 5000}
	if err := g.RefitShips(p, f.ID, old.ID, neu.ID); err != nil {
		t.Fatal(err)
	}
	if dock.Stock[0] != 5000-o.Cost[0] {
		t.Errorf("dock paid %d, want %d", 5000-dock.Stock[0], o.Cost[0])
	}
	// Held in place: no moving, splitting, scrapping or merging.
	if err := g.SetWaypoints(p, f.ID, []Waypoint{{X: 1, Y: 1, Warp: 5, PlanetID: -1}}); err == nil {
		t.Error("a refitting fleet took move orders")
	}
	if _, err := g.SplitFleet(p, f.ID, other.ID, 1); err == nil {
		t.Error("a refitting fleet split")
	}
	if err := g.DeleteDesign(p, neu.ID); err == nil {
		t.Error("deleted the design a refit is building")
	}

	// Paused while an armed enemy holds the orbit.
	foe := g.newFleet(enemy.ID, "Raid", rock.X, rock.Y)
	foe.Stacks = []Stack{{DesignID: enemy.designByName("Picket").ID, Count: 1}}
	g.progressShipRefits()
	if f.Refit.TurnsLeft != refitTurns {
		t.Errorf("refit progressed under blockade: %d left", f.Refit.TurnsLeft)
	}
	foe.Stacks = nil
	g.removeDeadFleets()

	f.Stacks[0].Wear = 10
	for range refitTurns {
		g.progressShipRefits()
	}
	if f.Refit != nil {
		t.Fatal("refit never finished")
	}
	if len(f.Stacks) != 2 || f.Stacks[1].DesignID != neu.ID || f.Stacks[1].Count != 3 || f.Stacks[1].Wear != 10 || f.Stacks[0].DesignID != other.ID {
		t.Fatalf("stacks after refit: %+v", f.Stacks)
	}

	// Cancelling refunds.
	f.Stacks = append(f.Stacks, Stack{DesignID: old.ID, Count: 2})
	before := dock.Stock
	if err := g.RefitShips(p, f.ID, old.ID, neu.ID); err != nil {
		t.Fatal(err)
	}
	if err := g.CancelRefit(p, f.ID); err != nil || dock.Stock != before || f.Refit != nil {
		t.Fatalf("cancel: %v, stock %v vs %v", err, dock.Stock, before)
	}
}

func TestAIRefitsAtDocks(t *testing.T) {
	g, p, _, rock := stationTestGame(t)
	p.IsAI = true
	g.aiDesigns(p)
	cur := p.designByName("AI Warship")
	old := p.addDesign("AI Warship (old)", cur.Hull, append([]string(nil), cur.Slots...)...)
	for i, id := range old.Slots {
		if c := ComponentByID(id); c != nil && c.Kind == KindWeapon {
			old.Slots[i] = "pulse"
		}
	}
	if err := g.ValidateDesign(p, old); err != nil {
		t.Fatal(err)
	}
	dockD := p.addDesign("Yard", "platform", "battery", "", "", "dockmodule", "", "")
	dock := placeStation(g, p, dockD, rock)
	dock.Stock = Minerals{50000, 50000, 50000}
	f := g.newFleet(p.ID, "Old line", rock.X, rock.Y)
	f.Stacks = []Stack{{DesignID: old.ID, Count: 2}}
	g.aiRefits(p)
	if f.Refit == nil || f.Refit.To != cur.ID {
		t.Fatalf("AI didn't refit its old warships: %+v", f.Refit)
	}
}

func TestShipRefitsAtPlanets(t *testing.T) {
	g, p, enemy, _ := stationTestGame(t)
	var home *Planet
	for _, pl := range g.Planets {
		if pl.Owner == p.ID {
			home = pl
		}
	}
	old := p.addDesign("Gunboat", "cruiser", "fusion", "fusion", "pulse", "pulse", "pulse", "pulse", "steel", "", "")
	neu := p.addDesign("Gunboat II", "cruiser", "fusion", "fusion", "lance", "lance", "lance", "lance", "steel", "", "")
	f := g.newFleet(p.ID, "Line", home.X, home.Y)
	f.Stacks = []Stack{{DesignID: old.ID, Count: 2}}
	home.Surface = Minerals{5000, 5000, 5000}
	opts, err := g.ShipRefitOptions(f)
	if err != nil {
		t.Fatal(err)
	}
	var cost Minerals
	for _, o := range opts {
		if o.To == neu.ID {
			cost = o.Cost
		}
	}
	if err := g.RefitShips(p, f.ID, old.ID, neu.ID); err != nil {
		t.Fatal(err)
	}
	if home.Surface != (Minerals{5000, 5000, 5000}).Sub(cost) {
		t.Errorf("world paid %v, want %v", Minerals{5000, 5000, 5000}.Sub(home.Surface), cost)
	}
	for range refitTurns {
		g.progressShipRefits()
	}
	if f.Refit != nil || f.Stacks[0].DesignID != neu.ID {
		t.Fatalf("refit at our world didn't finish: %+v", f.Stacks)
	}

	// Someone else's world is no yard; losing ours abandons the refit.
	f.Stacks = append(f.Stacks, Stack{DesignID: old.ID, Count: 1})
	if err := g.RefitShips(p, f.ID, old.ID, neu.ID); err != nil {
		t.Fatal(err)
	}
	home.Owner = enemy.ID
	if _, err := g.ShipRefitOptions(&Fleet{Owner: p.ID, X: home.X, Y: home.Y, Stacks: f.Stacks}); err == nil {
		t.Error("refit offered at an enemy world")
	}
	g.progressShipRefits()
	if f.Refit != nil {
		t.Error("refit carried on at a lost world")
	}
}

func TestStationIdleReasons(t *testing.T) {
	g, p, enemy, rock := stationTestGame(t)
	st := placeStation(g, p, p.designByName("Mining Outpost"), rock)
	if st == nil {
		t.Fatal("no station")
	}
	rock.Conc = Minerals{2, 3, 1}
	if y := g.StationYield(st); y.Total() != 0 {
		t.Fatalf("expected an idle station at concentration 1-3, got %v", y)
	}
	if r := g.stationIdleReason(st, rock); !strings.Contains(r, "worked out") || !strings.Contains(r, "2 / 3 / 1") {
		t.Errorf("exhausted reason: %q", r)
	}
	rock.Owner = enemy.ID
	if r := g.stationIdleReason(st, rock); !strings.Contains(r, enemy.Name) {
		t.Errorf("foreign world reason: %q", r)
	}
	st.Mining = 0
	if r := g.stationIdleReason(st, rock); r != "no mining parts" {
		t.Errorf("no drills reason: %q", r)
	}
}

func TestFasterWarshipsCatchFleeingShips(t *testing.T) {
	g, p, enemy, _ := stationTestGame(t)
	var home *Planet
	for _, pl := range g.Planets {
		if pl.Owner == p.ID {
			home = pl
		}
	}
	home.Defenses = 10
	scout := enemy.designByName("Scout")
	run := func(engine string) (caught int) {
		dd := p.addDesign("DD "+engine, "destroyer", engine, "pulse", "pulse", "pulse", "", "")
		for seed := int64(0); seed < 20; seed++ {
			g.Fleets = nil
			f := g.newFleet(p.ID, "DDs", home.X, home.Y)
			f.Stacks = []Stack{{DesignID: dd.ID, Count: 3}}
			s := g.newFleet(enemy.ID, "Scout", home.X, home.Y)
			s.Stacks = []Stack{{DesignID: scout.ID, Count: 1}}
			g.resolveCombat(rand.New(rand.NewSource(seed)))
			if s.ShipCount() == 0 {
				caught++
			}
		}
		return caught
	}
	// The scout has battle speed 1.75. Equally fast destroyers can't close
	// the gap; faster ones run it down, even at a defended world.
	if c := run("fusion"); c != 0 {
		t.Errorf("equally fast destroyers caught the scout %d/20 times", c)
	}
	if c := run("vector"); c != 20 {
		t.Errorf("faster destroyers caught the scout only %d/20 times", c)
	}
}

func TestStationsRefuelFleets(t *testing.T) {
	g, p, enemy, rock := stationTestGame(t)
	st := placeStation(g, p, p.designByName("Mining Outpost"), rock)
	if st == nil || st.Dock {
		t.Fatal("need a plain outpost")
	}
	scout := g.newFleet(p.ID, "Scout", rock.X, rock.Y)
	scout.Stacks = []Stack{{DesignID: p.designByName("Scout").ID, Count: 1}}
	fcap := float64(g.FleetStats(scout).FuelCap)
	scout.Fuel = 0
	g.refuel()
	if want := fcap * StationRefuelPct / 100; math.Abs(scout.Fuel-want) > 1e-9 {
		t.Fatalf("outpost refuelled %v, want %v", scout.Fuel, want)
	}
	for range 5 {
		g.refuel()
	}
	if scout.Fuel != fcap {
		t.Errorf("tank not full after several turns: %v / %v", scout.Fuel, fcap)
	}
	// Not while an armed enemy is in orbit.
	scout.Fuel = 0
	foe := g.newFleet(enemy.ID, "Raid", rock.X, rock.Y)
	foe.Stacks = []Stack{{DesignID: enemy.designByName("Picket").ID, Count: 1}}
	g.refuel()
	if scout.Fuel != 0 {
		t.Errorf("refuelled under blockade: %v", scout.Fuel)
	}
	// Another empire's station gives us nothing.
	foe.Stacks = nil
	g.removeDeadFleets()
	st.Owner = enemy.ID
	g.refuel()
	if scout.Fuel != 0 {
		t.Errorf("refuelled at an enemy station: %v", scout.Fuel)
	}
}

func TestUnloadIntoPlainStation(t *testing.T) {
	g, p, _, rock := stationTestGame(t)
	st := placeStation(g, p, p.designByName("Mining Outpost"), rock)
	if st == nil || st.Dock {
		t.Fatal("need a plain outpost")
	}
	st.Stock = Minerals{}
	surface := rock.Surface
	hauler := g.newFleet(p.ID, "Hauler", rock.X, rock.Y)
	hauler.Stacks = []Stack{{DesignID: p.designByName("Freighter").ID, Count: 1}}
	hauler.Cargo.Minerals = Minerals{40, 30, 20}
	hauler.Waypoints = []Waypoint{{X: rock.X, Y: rock.Y, PlanetID: rock.ID, Warp: 5, Task: TaskUnload}}
	g.arrivalTasks()
	if st.Stock != (Minerals{40, 30, 20}) || hauler.Cargo.Minerals.Total() != 0 || rock.Surface != surface {
		t.Fatalf("stock %v, aboard %v, surface %v (was %v)", st.Stock, hauler.Cargo.Minerals, rock.Surface, surface)
	}
	// The delivery pays for a refit there.
	p.Tech[FieldConstruction] = 1
	d := p.addDesign("Silo Outpost", "outpost", "", "oresilo", "drillrig")
	var opt *StationOption
	for _, o := range g.StationOptions(st) {
		if o.DesignID == d.ID {
			opt = &o
		}
	}
	if opt == nil || !opt.OK {
		t.Fatalf("refit not affordable from delivered stock: %+v", opt)
	}
	// What does not fit stays aboard rather than being dumped on the rock.
	st.Stock = Minerals{st.Cap - 10, 0, 0}
	hauler.Cargo.Minerals = Minerals{0, 30, 0}
	hauler.Waypoints = []Waypoint{{X: rock.X, Y: rock.Y, PlanetID: rock.ID, Warp: 5, Task: TaskUnload}}
	g.arrivalTasks()
	if st.Stock.Total() != st.Cap || hauler.Cargo.Minerals != (Minerals{0, 20, 0}) || rock.Surface != surface {
		t.Fatalf("full storage: stock %v/%d, aboard %v, surface %v", st.Stock, st.Cap, hauler.Cargo.Minerals, rock.Surface)
	}
}
