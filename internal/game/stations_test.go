package game

import (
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
	f.Stacks = []Stack{{d.ID, 1}}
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
	f.Stacks = []Stack{{fort.ID, 1}}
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
	tf.Stacks = []Stack{{tug.ID, 1}}
	if !g.blockedTask(tf, Waypoint{PlanetID: rock.ID, Task: TaskStation}) {
		t.Error("an armed station should block enemy station building")
	}
	g.Fleets = g.Fleets[:len(g.Fleets)-1]

	// A couple of light raiders lose to it; it keeps its damage afterwards.
	gun := enemy.addDesign("Gun", "corvette", "ion", "pulse", "pulse", "steel")
	raid := g.newFleet(enemy.ID, "Raid", rock.X, rock.Y)
	raid.Stacks = []Stack{{gun.ID, 2}}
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
	big.Stacks = []Stack{{cruiser.ID, 6}}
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
	tow.Stacks = []Stack{{fort.ID, 1}}
	pirate := g.newFleet(enemy.ID, "Pirate", 7, 7)
	pirate.Stacks = []Stack{{gun.ID, 1}}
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
