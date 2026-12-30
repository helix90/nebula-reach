package game

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"strings"
	"testing"
)

func newTestGame(t *testing.T, humans, ai int, size string) *Game {
	t.Helper()
	g := NewGame("t", "Test", Settings{Size: size, MaxPlayers: 8, NumAI: ai, Seed: 42})
	for i := 0; i < humans; i++ {
		p, err := g.AddPlayer("Human", "balanced", "tok", false)
		if err != nil {
			t.Fatal(err)
		}
		p.IsHost = i == 0
	}
	if err := g.Start(); err != nil {
		t.Fatal(err)
	}
	return g
}

func TestStart(t *testing.T) {
	g := newTestGame(t, 1, 3, "small")
	if len(g.Players) != 4 {
		t.Fatalf("players = %d", len(g.Players))
	}
	for _, p := range g.Players {
		homes := 0
		for _, pl := range g.Planets {
			if pl.Owner == p.ID {
				homes++
				if h := p.Habitability(pl.Env); h != 100 {
					t.Errorf("homeworld habitability %d", h)
				}
			}
		}
		if homes != 1 {
			t.Errorf("player %d has %d homeworlds", p.ID, homes)
		}
	}
	if len(g.Fleets) != 12 {
		t.Errorf("fleets = %d", len(g.Fleets))
	}
}

func TestAIGameRunsAndGrows(t *testing.T) {
	g := newTestGame(t, 0, 4, "small")
	for i := 0; i < 150 && g.Status == StatusActive; i++ {
		g.GenerateTurn()
	}
	planets := 0
	maxTech := 0
	for _, pl := range g.Planets {
		if pl.Owner >= 0 {
			planets++
		}
	}
	for _, p := range g.Players {
		for _, l := range p.Tech {
			maxTech = max(maxTech, l)
		}
	}
	t.Logf("turn %d status %s owned planets %d fleets %d maxTech %d winner %d", g.Turn, g.Status, planets, len(g.Fleets), maxTech, g.Winner)
	for _, p := range g.Players {
		t.Logf("  %s score=%d elim=%v tech=%v", p.Name, p.Score, p.Eliminated, p.Tech)
	}
	if planets <= 4 && g.Status == StatusActive {
		t.Errorf("expected colonization; owned planets = %d", planets)
	}
	if maxTech < 3 {
		t.Errorf("expected research progress, max tech %d", maxTech)
	}
	// State must survive a JSON round-trip.
	b, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	var g2 Game
	if err := json.Unmarshal(b, &g2); err != nil {
		t.Fatal(err)
	}
	if g2.Turn != g.Turn || len(g2.Planets) != len(g.Planets) {
		t.Fatal("round trip mismatch")
	}
	v := g.ViewFor(g.Players[0])
	if v.Me == nil || len(v.Planets) != len(g.Planets) {
		t.Fatal("bad view")
	}
}

func TestColonizeAndTransfer(t *testing.T) {
	g := newTestGame(t, 1, 0, "tiny")
	p := g.Players[0]
	var col *Fleet
	for _, f := range g.Fleets {
		if g.FleetStats(f).CanColonize {
			col = f
		}
	}
	// Pick any unowned planet and fly there.
	var target *Planet
	for _, pl := range g.Planets {
		if pl.Owner < 0 {
			target = pl
			break
		}
	}
	if err := g.SetWaypoints(p, col.ID, []Waypoint{{PlanetID: target.ID, Warp: 5, Task: TaskColonize}}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 60 && target.Owner < 0; i++ {
		g.GenerateTurn()
	}
	if target.Owner != p.ID && p.Habitability(target.Env) > 0 {
		t.Fatalf("colonization failed; fleet at %.1f,%.1f target %.1f,%.1f fuel %.1f", col.X, col.Y, target.X, target.Y, col.Fuel)
	}
}

func TestQueueBuildsShips(t *testing.T) {
	g := newTestGame(t, 1, 0, "tiny")
	p := g.Players[0]
	var hw *Planet
	for _, pl := range g.Planets {
		if pl.Owner == p.ID {
			hw = pl
		}
	}
	picket := p.designByName("Picket")
	if err := g.SetQueue(p, hw.ID, []QueueItem{{Kind: ItemShip, DesignID: picket.ID, Count: 2}}); err != nil {
		t.Fatal(err)
	}
	before := len(g.Fleets)
	for i := 0; i < 5; i++ {
		g.GenerateTurn()
	}
	if len(g.Fleets) <= before {
		t.Fatalf("no ships built; queue=%+v surface=%v", hw.Queue, hw.Surface)
	}
}

func TestCombat(t *testing.T) {
	g := newTestGame(t, 2, 0, "tiny")
	a, b := g.Players[0], g.Players[1]
	fa := g.newFleet(a.ID, "A", 100, 100)
	fa.Stacks = []Stack{{DesignID: a.designByName("Picket").ID, Count: 5}}
	fb := g.newFleet(b.ID, "B", 100, 100)
	fb.Stacks = []Stack{{DesignID: b.designByName("Picket").ID, Count: 1}}
	g.GenerateTurn()
	if g.Fleet(fb.ID) != nil {
		t.Fatal("outnumbered fleet should be destroyed")
	}
	if g.Fleet(fa.ID) == nil {
		t.Fatal("winning fleet destroyed")
	}
}

func TestDesignValidation(t *testing.T) {
	g := newTestGame(t, 1, 0, "tiny")
	p := g.Players[0]
	if _, err := g.AddDesign(p, Design{Name: "Bad", Hull: "cruiser", Slots: make([]string, 9)}); err == nil {
		t.Error("expected tech requirement error")
	}
	if _, err := g.AddDesign(p, Design{Name: "NoEngine", Hull: "skiff", Slots: []string{"", "optic"}}); err == nil {
		t.Error("expected engine error")
	}
	if _, err := g.AddDesign(p, Design{Name: "Wrong slot", Hull: "skiff", Slots: []string{"pulse", "optic"}}); err == nil {
		t.Error("expected slot error")
	}
	if _, err := g.AddDesign(p, Design{Name: "Gunboat", Hull: "corvette", Slots: []string{"ion", "pulse", "pulse", "pulse"}}); err != nil {
		t.Error(err)
	}
}

func TestRaces(t *testing.T) {
	for _, a := range Archetypes {
		g := NewGame("r", "R", Settings{Size: "tiny", MaxPlayers: 2, Seed: 7})
		p, _ := g.AddPlayer("P", a.ID, "tok", false)
		other := "solari"
		if a.ID == "solari" {
			other = "vhorr"
		}
		q, _ := g.AddPlayer("Q", other, "tok2", false)
		if err := g.Start(); err != nil {
			t.Fatal(err)
		}
		c := ComponentByID(a.UniqueTech)
		if c == nil || c.Race != a.ID {
			t.Fatalf("%s: unique tech %q missing or not reserved", a.ID, a.UniqueTech)
		}
		if !p.CanUse(c) || q.CanUse(c) {
			t.Errorf("%s: unique tech availability wrong", a.ID)
		}
		// The signature design must be valid for its own race.
		sig := p.designByName(a.SigName)
		if sig == nil {
			t.Fatalf("%s: no signature design", a.ID)
		}
		d := *sig
		d.Name = "copy"
		if err := g.ValidateDesign(p, &d); err != nil {
			t.Errorf("%s: signature design invalid: %v", a.ID, err)
		}
		// Another race may not build it.
		if err := g.ValidateDesign(q, &d); err == nil {
			t.Errorf("%s: other race could use the unique tech", a.ID)
		}
		for _, pl := range g.Planets {
			if pl.Owner == p.ID && pl.Env != a.Ideal {
				t.Errorf("%s: homeworld env %v != ideal %v", a.ID, pl.Env, a.Ideal)
			}
		}
		// Some other worlds should be habitable.
		hab := 0
		for _, pl := range g.Planets {
			if p.Habitability(pl.Env) > 0 {
				hab++
			}
		}
		if hab < 3 {
			t.Errorf("%s: only %d habitable worlds", a.ID, hab)
		}
	}
}

func TestLegacyRaceGetsUniqueTech(t *testing.T) {
	p := &Player{Race: Race{Archetype: "industrious", Tolerance: 22}}
	if !p.CanUse(ComponentByID("forge")) {
		t.Error("legacy industrious race should map to vhorr")
	}
	if tol := p.EffectiveTolerance(); tol != [NumEnv]int{22, 22, 22} {
		t.Errorf("legacy tolerance fallback: %v", tol)
	}
}

func TestTechTreeBranches(t *testing.T) {
	g := newTestGame(t, 1, 0, "tiny")
	p := g.Players[0]
	p.Race.SciMult = 1 // exact point accounting
	heavy, beam := ComponentByID("heavylaser"), ComponentByID("beamlaser")
	if p.CanUse(heavy) || p.CanResearch(heavy) {
		t.Fatal("heavy laser should need Weapons 2 and research")
	}
	p.Tech[FieldWeapons] = 2
	if p.CanUse(heavy) {
		t.Fatal("branch components must be researched, not granted by level")
	}
	if !p.CanResearch(heavy) || !p.CanResearch(beam) {
		t.Fatal("both laser branches should be researchable from the pulse laser")
	}
	if p.CanResearch(ComponentByID("plasma")) {
		t.Fatal("plasma needs the heavy laser first")
	}
	if err := g.SetResearch(p, FieldWeapons, 100, "heavylaser"); err != nil {
		t.Fatal(err)
	}
	if err := g.SetResearch(p, FieldWeapons, 100, "plasma"); err == nil {
		t.Fatal("should not be able to pick plasma yet")
	}
	g.research(p, heavy.UnlockCost+5)
	if !p.CanUse(heavy) || p.Project != "" {
		t.Fatal("heavy laser should be unlocked and the project cleared")
	}
	if p.Progress[FieldWeapons] != 5 {
		t.Fatalf("overflow should go to the field, got %d", p.Progress[FieldWeapons])
	}
	if p.CanUse(beam) {
		t.Fatal("the other branch stays locked")
	}
	// Roots unlock on level alone.
	p.Tech[FieldWeapons] = 3
	if !p.CanUse(ComponentByID("rail")) {
		t.Fatal("rail driver is a root and should unlock at Weapons 3")
	}
	// Multi-parent node: hellfire from either missile branch.
	p.Tech[FieldWeapons] = 12
	if p.CanResearch(ComponentByID("hellfire")) {
		t.Fatal("hellfire needs swarm or siege")
	}
	p.Unlocked["siege"] = true
	if !p.CanResearch(ComponentByID("hellfire")) {
		t.Fatal("hellfire should be researchable via siege")
	}
}

func TestMigrateKeepsOldTech(t *testing.T) {
	p := &Player{}
	p.Tech[FieldWeapons] = 8
	g := &Game{Players: []*Player{p}}
	g.Migrate()
	if !p.CanUse(ComponentByID("plasma")) || !p.CanUse(ComponentByID("lance")) {
		t.Fatal("old saves should keep access to components at their level")
	}
	if p.CanUse(ComponentByID("graviton")) {
		t.Fatal("migration should not grant higher-level parts")
	}
}

// duel sets up two fleets at the same point in space and fights one round of combat.
func duel(t *testing.T, a, b Design, na, nb int) (*Game, *Fleet, *Fleet) {
	t.Helper()
	g := newTestGame(t, 2, 0, "tiny")
	pa, pb := g.Players[0], g.Players[1]
	for _, p := range g.Players {
		for i := range p.Tech {
			p.Tech[i] = 15
		}
		for _, c := range Components {
			p.Unlocked[c.ID] = true
		}
	}
	da := pa.addDesign("A", a.Hull, a.Slots...)
	db := pb.addDesign("B", b.Hull, b.Slots...)
	fa := g.newFleet(pa.ID, "A", 5, 5)
	fa.Stacks = []Stack{{DesignID: da.ID, Count: na}}
	fb := g.newFleet(pb.ID, "B", 5, 5)
	fb.Stacks = []Stack{{DesignID: db.ID, Count: nb}}
	g.resolveCombat(rand.New(rand.NewSource(1)))
	return g, fa, fb
}

func TestRangeBeatsBrawlersWhenFaster(t *testing.T) {
	// Fast long-range snipers should kite slow short-range brawlers.
	sniper := Design{Hull: "corvette", Slots: []string{"gimbal", "lance", "lance", "nanoweave"}}
	brawler := Design{Hull: "corvette", Slots: []string{"ion", "plasma", "plasma", "nanoweave"}}
	g, fa, fb := duel(t, sniper, brawler, 3, 3)
	if fb.ShipCount() != 0 {
		t.Errorf("brawlers should be destroyed, %d left", fb.ShipCount())
	}
	if fa.ShipCount() != 3 {
		t.Errorf("kiting snipers should take no losses, %d left; %v", fa.ShipCount(), g.Players[0].Messages)
	}
	// The same brawlers with fast engines close the gap and win the knife fight.
	fastBrawler := Design{Hull: "corvette", Slots: []string{"gimbal", "plasma", "plasma", "nanoweave"}}
	slowSniper := Design{Hull: "corvette", Slots: []string{"ion", "lance", "lance", "nanoweave"}}
	_, fa, fb = duel(t, fastBrawler, slowSniper, 3, 3)
	if fa.ShipCount() == 0 || fb.ShipCount() != 0 {
		t.Errorf("fast brawlers should win up close: %d vs %d", fa.ShipCount(), fb.ShipCount())
	}
}

func TestMissilesBypassShields(t *testing.T) {
	c := &combatant{armor: 100, count: 1, start: 1, shield: 100, shieldMax: 100}
	c.hit(50, 0)
	if c.shield != 50 || c.leadDmg != 0 {
		t.Errorf("beam should be absorbed by shields: shield=%v armor dmg=%v", c.shield, c.leadDmg)
	}
	c = &combatant{armor: 100, count: 1, start: 1, shield: 100, shieldMax: 100}
	c.hit(50, 0.5)
	if c.shield != 75 || math.Abs(c.leadDmg+c.wear-25) > 1e-9 {
		t.Errorf("missile should split damage: shield=%v armor dmg=%v", c.shield, c.leadDmg+c.wear)
	}
}

func TestDamageSpreadsAcrossShips(t *testing.T) {
	// 400 damage on ten 100-armor ships: half wears every ship down by 20,
	// the rest kills two worn ships and leaves 40 on the next one.
	c := &combatant{armor: 100, count: 10, start: 10}
	c.hit(400, 0)
	if c.count != 8 || math.Abs(c.wear-20) > 1e-9 || math.Abs(c.leadDmg-40) > 1e-9 {
		t.Fatalf("count %d, wear %v, lead %v", c.count, c.wear, c.leadDmg)
	}
	// The ships destroyed took their wear with them: 8 ships at 80, less 40.
	if left := float64(c.count)*(c.armor-c.wear) - c.leadDmg; math.Abs(left-600) > 1e-9 {
		t.Errorf("hit points left %v", left)
	}
	// Overkill destroys the stack and returns the rest.
	if over := c.hit(650, 0); c.count != 0 || math.Abs(over-50) > 1e-9 {
		t.Errorf("after overkill: count %d, over %v", c.count, over)
	}
}

func TestUnarmedShipsCanEscape(t *testing.T) {
	runner := Design{Hull: "skiff", Slots: []string{"gimbal", "optic"}}
	hunter := Design{Hull: "corvette", Slots: []string{"ion", "heavylaser", "heavylaser", "steel"}}
	_, fa, _ := duel(t, runner, hunter, 1, 2)
	if fa.ShipCount() != 1 {
		t.Error("a fast unarmed scout should escape slow short-range hunters")
	}
}

func TestBattleRecording(t *testing.T) {
	sniper := Design{Hull: "corvette", Slots: []string{"gimbal", "lance", "lance", "nanoweave"}}
	brawler := Design{Hull: "corvette", Slots: []string{"ion", "plasma", "plasma", "nanoweave"}}
	g, _, fb := duel(t, sniper, brawler, 3, 3)
	if len(g.Battles) != 1 {
		t.Fatalf("battles = %d", len(g.Battles))
	}
	b := g.Battles[0]
	if len(b.Units) != 2 || len(b.Rounds) < 2 || len(b.Players) != 2 {
		t.Fatalf("bad record: units=%d rounds=%d players=%v", len(b.Units), len(b.Rounds), b.Players)
	}
	first, last := b.Rounds[0], b.Rounds[len(b.Rounds)-1]
	if d := math.Hypot(first.Units[0].X-first.Units[1].X, first.Units[0].Y-first.Units[1].Y); d < 9 {
		t.Errorf("sides should deploy ~10 apart, got %.1f", d)
	}
	if last.Units[1].Count != fb.ShipCount() {
		t.Errorf("final count %d != fleet %d", last.Units[1].Count, fb.ShipCount())
	}
	kills, shots := 0, 0
	for _, r := range b.Rounds[1:] {
		for _, s := range r.Shots {
			shots++
			kills += s.Kills
			if s.Damage <= 0 || s.From == s.To {
				t.Errorf("bad shot %+v", s)
			}
		}
	}
	if shots == 0 || kills != 3-fb.ShipCount() {
		t.Errorf("shots=%d kills=%d, want kills %d", shots, kills, 3-fb.ShipCount())
	}
	// Each player sees the battle, with enemy designs reduced to hull names.
	v := g.ViewFor(g.Players[0])
	if len(v.Battles) != 1 || v.Battles[0].Units[0].Name != "A" || v.Battles[0].Units[1].Name != "Corvette" {
		t.Errorf("view filtering wrong: %+v", v.Battles)
	}
	if g.Battles[0].Units[1].Name != "B" {
		t.Error("view filtering must not modify the stored record")
	}
	// Battles are cleared on the next turn.
	g.GenerateTurn()
	for _, b := range g.Battles {
		if b.Turn != g.Turn-1 {
			t.Error("stale battle kept")
		}
	}
}

func TestFuelAndRamscoops(t *testing.T) {
	g := newTestGame(t, 1, 0, "tiny")
	p := g.Players[0]
	for i := range p.Tech {
		p.Tech[i] = 16
	}
	for _, c := range Components {
		p.Unlocked[c.ID] = true
	}
	// Each ramscoop is one warp slower than the fueled drive of its tier.
	for scoop, fueled := range map[string]string{"ionscoop": "ion", "fusionscoop": "fusion", "antiscoop": "antimatter", "tachyscoop": "tachyon", "foldscoop": "fold"} {
		a, b := ComponentByID(scoop), ComponentByID(fueled)
		if !a.Ramscoop || a.IdealWarp != b.IdealWarp-1 || a.Req.Level <= b.Req.Level {
			t.Errorf("%s vs %s: ramscoop %v warp %d/%d level %d/%d", scoop, fueled, a.Ramscoop, a.IdealWarp, b.IdealWarp, a.Req.Level, b.Req.Level)
		}
	}
	ion := p.addDesign("IonScout", "skiff", "ion", "optic")
	fold := p.addDesign("FoldScout", "skiff", "fold", "optic")
	scoop := p.addDesign("ScoopScout", "skiff", "ionscoop", "optic")
	is, fsx, ss := ion.Stats(), fold.Stats(), scoop.Stats()
	if is.Ramscoop || !ss.Ramscoop || ss.FuelPerLY != 0 || is.FuelPerLY <= 0 || is.FuelRange <= 0 {
		t.Fatalf("design fuel stats: ion %+v scoop %+v", is, ss)
	}
	if fsx.FuelPerLY >= FuelPerLY(fsx.Mass, fsx.IdealWarp, fsx.IdealWarp) {
		t.Errorf("efficient engine should burn less: %v", fsx.FuelPerLY)
	}

	launch := func(d *Design, fuel float64) *Fleet {
		f := g.newFleet(p.ID, d.Name, 500, 500)
		f.Stacks = []Stack{{DesignID: d.ID, Count: 1}}
		f.Fuel = fuel
		f.Waypoints = []Waypoint{{X: 900, Y: 500, PlanetID: -1, Warp: 4}}
		return f
	}
	fs := launch(scoop, 0)
	fi := launch(ion, float64(is.Fuel))
	empty := launch(ion, 0)
	mixed := launch(ion, float64(is.Fuel))
	mixed.Stacks = append(mixed.Stacks, Stack{DesignID: scoop.ID, Count: 3})
	if st := g.FleetStats(mixed); st.Ramscoop || st.FuelUse[4] != g.FleetStats(fi).FuelUse[4] {
		t.Errorf("ramscoop escorts should add no fuel burn: %+v", st.FuelUse)
	}
	g.moveFleets()
	if fs.X != 516 || fs.Fuel != 0 {
		t.Errorf("ramscoop fleet moved to %v with fuel %v", fs.X, fs.Fuel)
	}
	if fi.X != 516 || fi.Fuel >= float64(is.Fuel) {
		t.Errorf("fueled fleet moved to %v with fuel %v", fi.X, fi.Fuel)
	}
	if empty.X != 501 {
		t.Errorf("empty fleet should drift at warp 1, moved to %v", empty.X)
	}
}

func TestTankers(t *testing.T) {
	g := newTestGame(t, 1, 0, "tiny")
	p := g.Players[0]
	tanker, warship := p.designByName("Tanker"), p.designByName("Picket")
	if tanker == nil || !tanker.Stats().Tanker || warship.Stats().Tanker {
		t.Fatal("expected a seeded tanker design")
	}
	var home *Planet
	for _, pl := range g.Planets {
		if pl.Owner == p.ID && pl.Homeworld {
			home = pl
		}
	}
	x, y := home.X+40, home.Y
	tk := g.newFleet(p.ID, "Tanker", x, y)
	tk.Stacks = []Stack{{DesignID: tanker.ID, Count: 1}}
	tk.Fuel = float64(tanker.Stats().Fuel)
	wf := g.newFleet(p.ID, "War", x, y)
	wf.Stacks = []Stack{{DesignID: warship.ID, Count: 2}}
	away := g.newFleet(p.ID, "Away", x+30, y)
	away.Stacks = []Stack{{DesignID: warship.ID, Count: 1}}

	g.refuel()
	cap := float64(g.FleetStats(wf).FuelCap)
	if wf.Fuel != cap || away.Fuel != 0 {
		t.Fatalf("auto refuel: here %v/%v, away %v", wf.Fuel, cap, away.Fuel)
	}
	if want := float64(tanker.Stats().Fuel) - cap; math.Abs(tk.Fuel-want) > 0.01 {
		t.Errorf("tanker fuel %v, want %v", tk.Fuel, want)
	}

	// The tanker keeps enough to get home on its own.
	tk.Fuel = 5
	wf.Fuel = 0
	g.tankerRefuel()
	if res := g.homeReserve(tk, g.FleetStats(tk)); wf.Fuel > math.Max(0, 5-res)+0.01 || tk.Fuel < math.Min(5, res)-0.01 {
		t.Errorf("tanker gave away its reserve: tanker %v reserve %v, fleet %v", tk.Fuel, res, wf.Fuel)
	}

	// Manual transfers can drain it, but only between co-located fleets and from a tanker.
	if err := g.TransferFuel(p, tk.ID, wf.ID, 0); err != nil || tk.Fuel != 0 || wf.Fuel != 5 {
		t.Errorf("manual transfer: %v tanker %v fleet %v", err, tk.Fuel, wf.Fuel)
	}
	if err := g.TransferFuel(p, wf.ID, tk.ID, 1); err == nil {
		t.Error("a warship should not be able to give fuel")
	}
	tk.Fuel = 100
	if err := g.TransferFuel(p, tk.ID, away.ID, 0); err == nil {
		t.Error("transfer to a distant fleet should fail")
	}
}

func TestAITankersRescueStrandedFleets(t *testing.T) {
	g := newTestGame(t, 0, 2, "small")
	p := g.Players[0]
	g.aiDesigns(p)
	tanker, warship := p.designByName("AI Tanker"), p.designByName("AI Warship")
	if tanker == nil || !tanker.Stats().Tanker {
		t.Fatal("AI should design a tanker")
	}
	home := g.aiNearestOwn(p, 0, 0)
	tk := g.newFleet(p.ID, "Tanker", home.X, home.Y)
	tk.Stacks = []Stack{{DesignID: tanker.ID, Count: 1}}
	tk.Fuel = float64(tanker.Stats().Fuel)
	wf := g.newFleet(p.ID, "Stranded", home.X+60, home.Y)
	wf.Stacks = []Stack{{DesignID: warship.ID, Count: 2}}
	wf.Waypoints = []Waypoint{{X: home.X, Y: home.Y, PlanetID: home.ID, Warp: 4}}

	if got := g.aiStranded(p); len(got) != 1 || got[0] != wf {
		t.Fatalf("stranded fleets: %v", got)
	}
	g.aiTankers(p)
	// The tanker follows the fleet, which keeps drifting home to meet it.
	if len(tk.Waypoints) != 1 || tk.Waypoints[0].FleetID != wf.ID || len(wf.Waypoints) != 1 || wf.Waypoints[0].PlanetID != home.ID {
		t.Fatalf("tanker orders %v, fleet orders %v", tk.Waypoints, wf.Waypoints)
	}
	start := dist(wf.X, wf.Y, home.X, home.Y)
	for i := 0; i < 10 && wf.Fuel == 0; i++ {
		g.moveFleets()
		g.arrivalTasks()
		g.refuel()
		g.aiTankers(p) // must not send a second tanker or stop the fleet
	}
	if d := dist(wf.X, wf.Y, home.X, home.Y); d >= start {
		t.Errorf("the dry fleet should drift toward home while it waits: %.1f -> %.1f ly", start, d)
	}
	if wf.Fuel <= 0 {
		t.Fatal("tanker never refuelled the stranded fleet")
	}
	// With fuel again, the fleet is no longer stranded and the tanker heads home.
	g.aiTankers(p)
	if len(g.aiStranded(p)) != 0 || len(tk.Waypoints) != 1 || tk.Waypoints[0].PlanetID != home.ID {
		t.Errorf("after rescue: stranded %d, tanker orders %v", len(g.aiStranded(p)), tk.Waypoints)
	}
}

func TestMiningShips(t *testing.T) {
	g := newTestGame(t, 1, 0, "small")
	p := g.Players[0]
	var home, rock, other *Planet
	for _, pl := range g.Planets {
		switch {
		case pl.Owner == p.ID:
			home = pl
		case pl.Asteroid && rock == nil:
			rock = pl
		case !pl.Asteroid && pl.Owner < 0 && other == nil:
			other = pl
		}
	}
	if rock == nil || home == nil {
		t.Fatal("expected asteroid fields")
	}
	miner := p.designByName("Miner")
	ms := miner.Stats()
	if ms.Mining != 10 || ms.Cargo == 0 {
		t.Fatalf("miner stats %+v", ms)
	}
	// Park the miner next to the asteroid so the trip is short.
	f := g.newFleet(p.ID, "Miner", rock.X, rock.Y)
	f.Stacks = []Stack{{DesignID: miner.ID, Count: 1}}
	f.Fuel = float64(ms.Fuel)
	f.Waypoints = []Waypoint{{X: rock.X, Y: rock.Y, PlanetID: rock.ID, Warp: 5, Task: TaskMine}}

	// Colony ships can't settle asteroids.
	col := g.newFleet(p.ID, "Col", rock.X, rock.Y)
	col.Stacks = []Stack{{DesignID: p.roleDesign("Colony Ship").ID, Count: 1}}
	col.Cargo.Colonists = 10
	g.colonize(col, rock)
	if rock.Owner >= 0 {
		t.Fatal("asteroid was colonized")
	}

	g.arrivalTasks()
	if !f.Mining || f.MineSite != rock.ID {
		t.Fatalf("mining not started: %v %d", f.Mining, f.MineSite)
	}
	want := g.MiningYield(f, rock)
	conc := rock.Conc
	g.mining()
	if f.Cargo.Minerals != want || want.Total() == 0 {
		t.Fatalf("mined %v, want %v", f.Cargo.Minerals, want)
	}
	// Keep mining until the hold is full; then it heads home and back.
	for i := 0; i < 50 && len(f.Waypoints) == 0; i++ {
		g.mining()
	}
	if f.Cargo.Total() > ms.Cargo || len(f.Waypoints) != 2 || f.Waypoints[0].PlanetID != home.ID || f.Waypoints[1].Task != TaskMine {
		t.Fatalf("haul orders %+v cargo %v/%d", f.Waypoints, f.Cargo, ms.Cargo)
	}
	if rock.Conc == conc {
		t.Error("asteroid concentration should wear down")
	}
	load := f.Cargo.Minerals
	before := home.Surface
	for i := 0; i < 40 && f.Cargo.Total() > 0; i++ {
		g.moveFleets()
		g.arrivalTasks()
		g.mining()
		g.refuel()
	}
	if got := home.Surface; got[0] != before[0]+load[0] || got[1] != before[1]+load[1] || got[2] != before[2]+load[2] {
		t.Errorf("home surface %v, want %v + %v", got, before, load)
	}
	// It goes back to the asteroid to carry on.
	for i := 0; i < 40 && dist(f.X, f.Y, rock.X, rock.Y) > 0.01; i++ {
		g.moveFleets()
		g.arrivalTasks()
		g.mining()
		g.refuel()
	}
	if !f.Mining || dist(f.X, f.Y, rock.X, rock.Y) > 0.01 {
		t.Errorf("miner did not return to the asteroid")
	}

	// Inhabited worlds can't be mined; new orders end the run.
	if err := g.SetWaypoints(p, f.ID, []Waypoint{{PlanetID: home.ID, Warp: 5, Task: TaskMine}}); err != nil {
		t.Fatal(err)
	}
	if f.Mining {
		t.Error("new orders should stop mining")
	}
	f.X, f.Y = home.X, home.Y
	g.arrivalTasks()
	if f.Mining {
		t.Error("should not mine our own planet")
	}
}

func TestMigrateAddsAsteroids(t *testing.T) {
	old := func() *Game {
		g := newTestGame(t, 1, 1, "small")
		// Make it look like a save from before asteroid fields.
		var keep []*Planet
		for _, pl := range g.Planets {
			if !pl.Asteroid {
				keep = append(keep, pl)
			}
		}
		g.Planets = keep
		for _, p := range g.Players {
			var ds []*Design
			for _, d := range p.Designs {
				if d.Name != "Miner" {
					ds = append(ds, d)
				}
			}
			p.Designs = ds
		}
		b, _ := json.Marshal(g)
		var out Game
		if err := json.Unmarshal(b, &out); err != nil {
			t.Fatal(err)
		}
		return &out
	}
	a, b := old(), old()
	planets := len(a.Planets)
	if !a.Migrate() || !b.Migrate() {
		t.Fatal("migration should add asteroids")
	}
	var rocks []*Planet
	for i, pl := range a.Planets {
		if pl.ID != i {
			t.Fatalf("planet %d has ID %d", i, pl.ID)
		}
		if pl.Asteroid {
			rocks = append(rocks, pl)
			if o := b.Planets[i]; o.Name != pl.Name || o.X != pl.X || o.Y != pl.Y || o.Conc != pl.Conc {
				t.Error("migration should be deterministic")
			}
		}
	}
	if len(rocks) < 3 || len(a.Planets) != planets+len(rocks) {
		t.Fatalf("added %d asteroids", len(rocks))
	}
	human := a.Players[0]
	if human.designByName("Miner") == nil || len(human.Messages) == 0 {
		t.Error("players should get the Miner design and a notice")
	}
	if a.Migrate() {
		t.Error("second migration should change nothing")
	}
	// The game keeps running with them.
	a.GenerateTurn()
}

func TestMiningStations(t *testing.T) {
	g := newTestGame(t, 2, 0, "small")
	p, enemy := g.Players[0], g.Players[1]
	var home, rock *Planet
	for _, pl := range g.Planets {
		if pl.Owner == p.ID {
			home = pl
		}
		if pl.Asteroid && rock == nil {
			rock = pl
		}
	}
	ship := p.designByName("Mining Outpost")
	if ship == nil || !ship.Stats().Station || !ship.Stats().Packed {
		t.Fatal("expected a Mining Outpost design")
	}
	deploy := func(pl *Planet) *Fleet {
		f := g.newFleet(p.ID, "Builder", pl.X, pl.Y)
		f.Stacks = []Stack{{DesignID: ship.ID, Count: 1}}
		f.Waypoints = []Waypoint{{X: pl.X, Y: pl.Y, PlanetID: pl.ID, Warp: 5, Task: TaskStation}}
		g.arrivalTasks()
		return f
	}

	// A station at our own world drops its output straight onto the surface.
	deploy(home)
	hs := g.StationAt(home.ID)
	if hs == nil || hs.Mining != ship.Stats().Mining*2 {
		t.Fatalf("home station %+v", hs)
	}
	for _, f := range g.Fleets {
		if f.Name == "Builder" {
			t.Fatal("the station ship should be used up")
		}
	}
	before, want := home.Surface, g.StationYield(hs)
	g.stationMining()
	if home.Surface != before.Add(want) || want.Total() == 0 {
		t.Errorf("home surface %v, want %v + %v", home.Surface, before, want)
	}

	// Remote stations fill their storage; collectors empty it.
	deploy(rock)
	rs := g.StationAt(rock.ID)
	if rs == nil {
		t.Fatal("no asteroid station")
	}
	if f := deploy(rock); f.ShipCount() != 1 || len(g.Stations) != 2 {
		t.Error("only one station may orbit a body")
	}
	for i := 0; i < 100; i++ {
		g.stationMining()
	}
	if rs.Stock.Total() > rs.Cap || rs.Stock.Total() < rs.Cap-3 {
		t.Errorf("station stock %v, cap %d", rs.Stock, rs.Cap)
	}
	freighter := p.roleDesign("Freighter")
	c := g.newFleet(p.ID, "Collector", rock.X, rock.Y)
	c.Stacks = []Stack{{DesignID: freighter.ID, Count: 1}}
	c.Waypoints = []Waypoint{{X: rock.X, Y: rock.Y, PlanetID: rock.ID, Warp: 5, Task: TaskMine}}
	g.arrivalTasks()
	stock := rs.Stock.Total()
	g.mining()
	cs := g.FleetStats(c)
	if !c.Mining || c.Cargo.Total() < cs.CargoCap-3 || rs.Stock.Total() >= stock || len(c.Waypoints) != 2 {
		t.Errorf("collector cargo %v/%d, stock %d -> %d, orders %v", c.Cargo, cs.CargoCap, stock, rs.Stock.Total(), c.Waypoints)
	}

	// Stations are visible to their owner and act as scanners.
	if v := g.ViewFor(p); len(v.Stations) != 2 || v.Stations[0].Stock == nil {
		t.Errorf("own station views: %+v", v.Stations)
	}

	// Armed enemies wear a station down and destroy it.
	gun := enemy.addDesign("Gun", "corvette", "ion", "pulse", "pulse", "steel")
	raid := g.newFleet(enemy.ID, "Raid", rock.X, rock.Y)
	raid.Stacks = []Stack{{DesignID: gun.ID, Count: 3}}
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 50 && g.StationAt(rock.ID) != nil; i++ {
		g.resolveCombat(rng)
	}
	if g.StationAt(rock.ID) != nil || g.StationAt(home.ID) == nil {
		t.Error("the raided station should be destroyed, the other kept")
	}
}

func TestStationRefits(t *testing.T) {
	g := newTestGame(t, 1, 0, "small")
	p := g.Players[0]
	var rock *Planet
	for _, pl := range g.Planets {
		if pl.Asteroid {
			rock = pl
			break
		}
	}
	f := g.newFleet(p.ID, "Builder", rock.X, rock.Y)
	f.Stacks = []Stack{{DesignID: p.designByName("Mining Outpost").ID, Count: 1}}
	g.buildStation(f, rock)
	s := g.StationAt(rock.ID)
	if s == nil || s.Design == nil || s.Name != rock.Name+" Outpost" {
		t.Fatalf("station %+v", s)
	}
	if len(g.StationOptions(s)) != 0 {
		t.Fatal("no other station designs yet, so no refits")
	}
	p.Tech[FieldConstruction], p.Tech[FieldWeapons] = 4, 1
	armed := p.addDesign("Armed Outpost", "outpost", "battery", "drillrig", "drillrig")
	opts := g.StationOptions(s)
	if len(opts) != 1 || opts[0].OK || opts[0].DesignID != armed.ID {
		t.Fatalf("refit can't be afforded yet: %+v", opts)
	}
	// Only the new parts are paid for: a battery and a drill rig.
	want := ComponentByID("battery").Minerals.Add(ComponentByID("drillrig").Minerals)
	if opts[0].Cost != want || opts[0].Turns != refitTurns {
		t.Errorf("refit cost %v in %d turns, want %v", opts[0].Cost, opts[0].Turns, want)
	}
	if err := g.UpgradeStation(p, s.ID, opts[0].Kind); err == nil {
		t.Error("refit without minerals should fail")
	}
	s.Stock = Minerals{500, 500, 500}
	if err := g.UpgradeStation(p, s.ID, opts[0].Kind); err != nil {
		t.Fatal(err)
	}
	if s.Stock != (Minerals{500, 500, 500}).Sub(want) || s.Upgrade == nil {
		t.Errorf("stock after paying %v", s.Stock)
	}
	if err := g.UpgradeStation(p, s.ID, opts[0].Kind); err == nil {
		t.Error("only one refit at a time")
	}
	// Deleting the design doesn't stop a refit under way.
	if err := g.DeleteDesign(p, armed.ID); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < refitTurns; i++ {
		g.progressUpgrade(s)
	}
	if s.Upgrade != nil || s.Mining != 2*(10+10) || s.Design.Stats().Damage == 0 {
		t.Errorf("refit not installed: mining %d, design %+v", s.Mining, s.Design)
	}
	// A bigger hull takes longer and renames the station.
	plat := p.addDesign("Platform", "platform", "battery", "", "", "drillrig", "drillrig", "fortress")
	var o StationOption
	for _, x := range g.StationOptions(s) {
		if x.DesignID == plat.ID {
			o = x
		}
	}
	if o.Turns != rehullTurns || !o.OK {
		t.Fatalf("rehull option %+v", o)
	}
	_ = g.UpgradeStation(p, s.ID, o.Kind)
	for i := 0; i < rehullTurns; i++ {
		g.progressUpgrade(s)
	}
	if s.Name != rock.Name+" Platform" || s.MaxArmor != 600+250 {
		t.Errorf("after rehull: %s with %d armor", s.Name, s.MaxArmor)
	}
	if v := g.ViewFor(p); len(v.Stations) != 1 || v.Stations[0].Design == nil || v.Stations[0].PaysFrom == "" {
		t.Errorf("station view %+v", v.Stations)
	}
}

func TestRepeatingMiningRoute(t *testing.T) {
	g := newTestGame(t, 1, 0, "small")
	p := g.Players[0]
	var home, rock *Planet
	for _, pl := range g.Planets {
		if pl.Owner == p.ID {
			home = pl
		}
		if pl.Asteroid && (rock == nil || dist(pl.X, pl.Y, home.X, home.Y) < dist(rock.X, rock.Y, home.X, home.Y)) {
			rock = pl
		}
	}
	miner := p.designByName("Miner")
	f := g.newFleet(p.ID, "Route", home.X, home.Y)
	f.Stacks = []Stack{{DesignID: miner.ID, Count: 1}}
	f.Fuel = float64(miner.Stats().Fuel)
	route := []Waypoint{
		{PlanetID: rock.ID, Warp: 5, Task: TaskMine},
		{PlanetID: home.ID, Warp: 5, Task: TaskUnload},
	}
	if err := g.SetWaypoints(p, f.ID, route); err != nil {
		t.Fatal(err)
	}
	if err := g.SetRepeat(p, f.ID, true); err != nil {
		t.Fatal(err)
	}
	cap := g.FleetStats(f).CargoCap
	start := home.Surface.Total()
	unloads := 0
	minedTurns := 0
	for turn := 0; turn < 150 && unloads < 3; turn++ {
		before := home.Surface.Total()
		carried := f.Cargo.Total()
		g.moveFleets()
		g.arrivalTasks()
		g.mining()
		g.refuel()
		if f.Mining && dist(f.X, f.Y, rock.X, rock.Y) < 0.01 {
			minedTurns++
		}
		if home.Surface.Total() > before {
			unloads++
			if carried < cap-10 {
				t.Errorf("unloaded a part load of %d/%d", carried, cap)
			}
		}
		if len(f.Waypoints) != 2 {
			t.Fatalf("turn %d: route lost: %+v", turn, f.Waypoints)
		}
	}
	if unloads < 3 || home.Surface.Total() < start+3*(cap-10) {
		t.Errorf("unloads %d, surface %d -> %d", unloads, start, home.Surface.Total())
	}
	if minedTurns < 3 {
		t.Errorf("should hold at the asteroid while mining, held %d turns", minedTurns)
	}

	// Turning repeat off: the fleet finishes its list and stops.
	_ = g.SetRepeat(p, f.ID, false)
	for i := 0; i < 80 && len(f.Waypoints) > 0; i++ {
		g.moveFleets()
		g.arrivalTasks()
		g.mining()
	}
	if len(f.Waypoints) != 0 {
		t.Errorf("non-repeating fleet still has orders %+v", f.Waypoints)
	}
}

func TestLoadTasks(t *testing.T) {
	g := newTestGame(t, 1, 0, "small")
	p := g.Players[0]
	var home, colony, rock *Planet
	for _, pl := range g.Planets {
		switch {
		case pl.Owner == p.ID:
			home = pl
		case pl.Asteroid && rock == nil:
			rock = pl
		}
	}
	for _, pl := range g.Planets {
		if pl.Owner < 0 && !pl.Asteroid && (colony == nil || dist(pl.X, pl.Y, home.X, home.Y) < dist(colony.X, colony.Y, home.X, home.Y)) {
			colony = pl
		}
	}
	colony.Owner, colony.Pop, colony.Surface = p.ID, 8000, Minerals{}
	home.Surface = Minerals{5000, 5000, 5000}

	// A repeating supply run carrying only Silicor from home to the colony.
	freighter := p.roleDesign("Freighter")
	f := g.newFleet(p.ID, "Supply", home.X, home.Y)
	f.Stacks = []Stack{{DesignID: freighter.ID, Count: 1}}
	f.Fuel = float64(freighter.Stats().Fuel)
	if err := g.SetWaypoints(p, f.ID, []Waypoint{
		{PlanetID: home.ID, Warp: 5, Task: TaskLoad, Mineral: 2},
		{PlanetID: colony.ID, Warp: 5, Task: TaskUnload},
	}); err != nil {
		t.Fatal(err)
	}
	if err := g.SetWaypoints(p, f.ID, []Waypoint{{PlanetID: home.ID, Task: TaskLoad, Mineral: 4}}); err == nil {
		t.Error("mineral 4 should be rejected")
	}
	_ = g.SetWaypoints(p, f.ID, []Waypoint{
		{PlanetID: home.ID, Warp: 5, Task: TaskLoad, Mineral: 2},
		{PlanetID: colony.ID, Warp: 5, Task: TaskUnload},
	})
	_ = g.SetRepeat(p, f.ID, true)
	hold := g.FleetStats(f).CargoCap
	for i := 0; i < 200 && colony.Surface[1] < 3*hold; i++ {
		g.moveFleets()
		g.arrivalTasks()
		g.refuel()
	}
	if colony.Surface[1] < 3*hold || colony.Surface[0] != 0 || colony.Surface[2] != 0 {
		t.Errorf("colony received %v, want only Silicor, at least %d", colony.Surface, 3*hold)
	}
	if home.Surface[0] != 5000 || home.Surface[1] >= 5000 {
		t.Errorf("home surface %v", home.Surface)
	}

	// All-mineral loads split by what is there.
	f2 := g.newFleet(p.ID, "Mixed", home.X, home.Y)
	f2.Stacks = []Stack{{DesignID: freighter.ID, Count: 1}}
	home.Surface = Minerals{100, 0, 300}
	g.loadMinerals(f2, home, 0)
	if c := f2.Cargo.Minerals; c[1] != 0 || c[0] == 0 || c[2] <= c[0] || c.Total() > hold {
		t.Errorf("mixed load %v", c)
	}

	// Colonists: never below the floor.
	home.Pop = minColonistsLeft + 2000
	f3 := g.newFleet(p.ID, "Ferry", home.X, home.Y)
	f3.Stacks = []Stack{{DesignID: freighter.ID, Count: 1}}
	g.loadColonists(f3, home)
	if home.Pop != minColonistsLeft || f3.Cargo.Colonists != 20 {
		t.Errorf("pop %d, aboard %d kT", home.Pop, f3.Cargo.Colonists)
	}

	// Loading at our station takes from its storage; elsewhere nothing.
	sf := g.newFleet(p.ID, "Builder", rock.X, rock.Y)
	sf.Stacks = []Stack{{DesignID: p.designByName("Mining Outpost").ID, Count: 1}}
	g.buildStation(sf, rock)
	st := g.StationAt(rock.ID)
	st.Stock = Minerals{40, 0, 0}
	f4 := g.newFleet(p.ID, "Pickup", rock.X, rock.Y)
	f4.Stacks = []Stack{{DesignID: freighter.ID, Count: 1}}
	g.loadMinerals(f4, rock, 0)
	if f4.Cargo.Minerals != (Minerals{40, 0, 0}) || st.Stock.Total() != 0 {
		t.Errorf("station pickup %v, stock left %v", f4.Cargo.Minerals, st.Stock)
	}
}

// raidHome sends n attacker ships of the given design at player 0's homeworld.
func raidHome(t *testing.T, slots []string, n, defenses int, pickets int) (dealtByDefender, defensesLeft int) {
	t.Helper()
	g := newTestGame(t, 2, 0, "tiny")
	def, att := g.Players[0], g.Players[1]
	for _, p := range g.Players {
		for i := range p.Tech {
			p.Tech[i] = 3
		}
		for _, c := range Components {
			if c.Req.Level <= 3 {
				p.Unlocked[c.ID] = true
			}
		}
	}
	var home *Planet
	for _, pl := range g.Planets {
		if pl.Owner == def.ID {
			home = pl
		}
	}
	home.Defenses = defenses
	d := att.addDesign("Raider", "corvette", slots...)
	g.Fleets = nil
	fa := g.newFleet(att.ID, "Raid", home.X, home.Y)
	fa.Stacks = []Stack{{DesignID: d.ID, Count: n}}
	if pickets > 0 {
		fp := g.newFleet(def.ID, "Pickets", home.X, home.Y)
		fp.Stacks = []Stack{{DesignID: def.designByName("Picket").ID, Count: pickets}}
	}
	g.resolveCombat(rand.New(rand.NewSource(1)))
	b := g.Battles[0]
	for _, r := range b.Rounds {
		for _, s := range r.Shots {
			if b.Units[s.From].Owner == def.ID {
				dealtByDefender += s.Damage
			}
		}
	}
	return dealtByDefender, home.Defenses
}

func TestPlanetaryDefensesFightBack(t *testing.T) {
	missiles := []string{"ion", "seeker", "seeker", "steel"}
	// Long-range raiders can no longer sit outside the batteries' reach.
	if dealt, _ := raidHome(t, missiles, 6, 5, 0); dealt < 100 {
		t.Errorf("defenses dealt only %d damage to missile raiders", dealt)
	}
	// The starting batteries see off a small raid.
	if _, left := raidHome(t, missiles, 3, 5, 0); left == 0 {
		t.Error("five defenses should survive three missile corvettes")
	}
	// Pickets chasing equally fast kiters get some shots in.
	if dealt, _ := raidHome(t, missiles, 3, 0, 3); dealt == 0 {
		t.Error("pickets never reached the kiting raiders")
	}
}

// aiDuel sets up two AI empires of the given races on a tiny map.
func aiDuel(t *testing.T, a, b string) *Game {
	t.Helper()
	g := NewGame("t", "Duel", Settings{Size: "tiny", MaxPlayers: 8, Seed: 7})
	for _, r := range []string{a, b} {
		if _, err := g.AddPlayer(r, r, "tok-"+r, true); err != nil {
			t.Fatal(err)
		}
	}
	if err := g.Start(); err != nil {
		t.Fatal(err)
	}
	return g
}

func TestEveryRaceHasAnAIPersona(t *testing.T) {
	styles := map[string]bool{}
	for _, a := range Archetypes {
		per := aiPersonas[raceStyles[a.ID]]
		if per == nil {
			t.Fatalf("no AI persona for %s", a.ID)
		}
		if styles[per.Style] {
			t.Fatalf("two races share the %s style", per.Style)
		}
		styles[per.Style] = true
		if per.Doctrine < 0 || per.Doctrine >= len(aiDoctrines) {
			t.Fatalf("%s has a bad doctrine", a.ID)
		}
	}
	g := aiDuel(t, "vhorr", "lyrran")
	for _, ps := range g.ViewFor(g.Players[0]).Players {
		if ps.AIStyle == "" {
			t.Fatalf("player %s has no AI style in the view", ps.Name)
		}
	}
}

func TestAIPersonasPlayDifferently(t *testing.T) {
	g := aiDuel(t, "ossuan", "lyrran")
	swarm, tech := g.Players[0], g.Players[1]
	for i := 0; i < 40; i++ {
		g.GenerateTurn()
	}
	// Count warships before dropping the fleets below.
	war := func(p *Player) int { return g.aiCountShips(p, func(s DesignStats) bool { return s.Damage > 0 }) }
	if war(swarm) <= war(tech) {
		t.Fatalf("Swarm should have more warships by turn 40: %d vs %d", war(swarm), war(tech))
	}
	// Compare peacetime research: drop the fleets so neither feels threatened.
	g.Fleets = nil
	g.aiResearch(swarm)
	g.aiResearch(tech)
	if swarm.ResearchPct >= tech.ResearchPct {
		t.Fatalf("Technocrat should research harder: %d%% vs %d%%", tech.ResearchPct, swarm.ResearchPct)
	}
	// Light-hull personas build one size down once bigger hulls are known.
	for _, p := range g.Players {
		p.Tech[FieldConstruction] = 12
		g.aiDesigns(p)
	}
	if h := swarm.designByName("AI Warship").Hull; h != "cruiser" {
		t.Fatalf("Swarm warship hull = %s, want cruiser", h)
	}
	if h := tech.designByName("AI Warship").Hull; h != "battleship" {
		t.Fatalf("Technocrat warship hull = %s, want battleship", h)
	}
}

func TestAIDefendsAndRetreats(t *testing.T) {
	g := aiDuel(t, "solari", "vhorr")
	me, foe := g.Players[0], g.Players[1]
	var home, foeHome, colony *Planet
	for _, pl := range g.Planets {
		switch {
		case pl.Owner == me.ID:
			home = pl
		case pl.Owner == foe.ID:
			foeHome = pl
		}
	}
	for _, pl := range g.Planets {
		// The nearest world far enough from home that a raid on it is no
		// threat to the capital.
		if d := dist(pl.X, pl.Y, home.X, home.Y); pl.Owner < 0 && !pl.Asteroid && d > threatRange+25 &&
			(colony == nil || d < dist(colony.X, colony.Y, home.X, home.Y)) {
			colony = pl
		}
	}
	colony.Owner, colony.Pop = me.ID, 20000
	g.Fleets = nil
	warship := me.designByName("AI Warship")
	foeShip := foe.designByName("AI Warship")
	if warship == nil || foeShip == nil {
		g.aiDesigns(me)
		g.aiDesigns(foe)
		warship, foeShip = me.designByName("AI Warship"), foe.designByName("AI Warship")
	}

	// A raid closes on the colony; our fleet at home, stronger, goes to meet it.
	ours := g.newFleet(me.ID, "Home Fleet", home.X, home.Y)
	ours.Stacks = []Stack{{DesignID: warship.ID, Count: 8}}
	ours.Fuel = float64(g.FleetStats(ours).FuelCap)
	raid := g.newFleet(foe.ID, "Raid", colony.X+(colony.X-home.X)*10/dist(colony.X, colony.Y, home.X, home.Y), colony.Y+(colony.Y-home.Y)*10/dist(colony.X, colony.Y, home.X, home.Y))
	raid.Stacks = []Stack{{DesignID: foeShip.ID, Count: 2}}
	g.updateIntel()
	g.aiFleets(me)
	if len(ours.Waypoints) == 0 || ours.Waypoints[0].PlanetID != colony.ID {
		t.Fatalf("home fleet should defend %s, orders %+v", colony.Name, ours.Waypoints)
	}

	// A lone ship bombarding an enemy world falls back when a big enemy
	// fleet turns up.
	g.Fleets = nil
	lone := g.newFleet(me.ID, "Lone", foeHome.X, foeHome.Y)
	lone.Stacks = []Stack{{DesignID: warship.ID, Count: 1}}
	lone.Fuel = float64(g.FleetStats(lone).FuelCap)
	big := g.newFleet(foe.ID, "Armada", foeHome.X+5, foeHome.Y)
	big.Stacks = []Stack{{DesignID: foeShip.ID, Count: 10}}
	g.updateIntel()
	g.aiFleets(me)
	if len(lone.Waypoints) == 0 || g.Planet(lone.Waypoints[0].PlanetID).Owner != me.ID {
		t.Fatalf("outgunned fleet should retreat to a friendly world, orders %+v", lone.Waypoints)
	}

	// A strong fleet at home attacks a weak, reachable enemy world.
	g.Fleets = nil
	strike := g.newFleet(me.ID, "Strike", home.X, home.Y)
	strike.Stacks = []Stack{{DesignID: warship.ID, Count: 12}}
	strike.Fuel = float64(g.FleetStats(strike).FuelCap)
	colony.Owner, colony.Defenses = foe.ID, 0
	me.Intel[colony.ID] = &PlanetIntel{Turn: g.Turn, Owner: foe.ID, Pop: colony.Pop, Env: colony.Env}
	g.aiFleets(me)
	if len(strike.Waypoints) == 0 || strike.Waypoints[0].PlanetID != colony.ID {
		t.Fatalf("strong fleet should attack %s, orders %+v", colony.Name, strike.Waypoints)
	}
	// ...but not one whose batteries it can't beat.
	strike.Waypoints = nil
	colony.Defenses = MaxDefenses
	me.Intel[colony.ID].Defenses = MaxDefenses
	g.aiFleets(me)
	if len(strike.Waypoints) > 0 {
		t.Fatalf("fleet should not attack a fortress it can't beat, orders %+v", strike.Waypoints)
	}
}

func TestHostPicksAIStyles(t *testing.T) {
	g := NewGame("t", "Styles", Settings{Size: "small", MaxPlayers: 1, NumAI: 4, Seed: 11,
		AIStyles: []string{"warlord", "", AIStyleRandom}})
	if _, err := g.AddPlayer("Host", "solari", "tok", false); err != nil {
		t.Fatal(err)
	}
	if err := g.Start(); err != nil {
		t.Fatal(err)
	}
	ais := g.Players[1:]
	if ais[0].AIStyle != "warlord" {
		t.Fatalf("picked style = %q", ais[0].AIStyle)
	}
	if want := raceStyles[ais[1].Race.Archetype]; ais[1].AIStyle != want {
		t.Fatalf("default style = %q, want the race's %q", ais[1].AIStyle, want)
	}
	if aiPersonas[ais[2].AIStyle] == nil {
		t.Fatalf("random style %q is not a real style", ais[2].AIStyle)
	}
	if want := raceStyles[ais[3].Race.Archetype]; ais[3].AIStyle != want {
		t.Fatalf("slots without a choice use the race's style: %q, want %q", ais[3].AIStyle, want)
	}
	// The chosen style drives the AI and shows in the view.
	if aiPersonaFor(ais[0]).Style != "Warlord" {
		t.Fatal("chosen style not used")
	}
	for _, ps := range g.ViewFor(g.Players[0]).Players {
		if ps.ID == ais[0].ID && ps.AIStyle != "Warlord" {
			t.Fatalf("view shows %q", ps.AIStyle)
		}
	}
	// Random styles don't change the galaxy itself.
	h := NewGame("t", "Styles", Settings{Size: "small", MaxPlayers: 1, NumAI: 4, Seed: 11})
	h.AddPlayer("Host", "solari", "tok", false)
	h.Start()
	for i := range g.Planets {
		if g.Planets[i].X != h.Planets[i].X || g.Planets[i].Env != h.Planets[i].Env {
			t.Fatal("AI style choices changed the galaxy")
		}
	}
	// Games saved before styles existed fall back to the race's style.
	ais[1].AIStyle = ""
	if aiPersonaFor(ais[1]).ID != raceStyles[CanonicalRaceID(ais[1].Race.Archetype)] {
		t.Fatal("legacy fallback broken")
	}
	if ValidAIStyle("pacifist") || !ValidAIStyle("raider") || !ValidAIStyle(AIStyleRandom) || !ValidAIStyle("") {
		t.Fatal("ValidAIStyle")
	}
}

func TestBiotechParts(t *testing.T) {
	g := newTestGame(t, 1, 0, "small")
	p := g.Players[0]
	base := p.GrowthRate()
	tol := p.EffectiveTolerance()

	// Genetics: researched once, apply empire-wide.
	p.Tech[FieldBiotech] = 2
	if got := p.GrowthRate(); math.Abs(got-base*1.15) > 1e-9 {
		t.Fatalf("Gene Tailoring growth = %v, want %v", got, base*1.15)
	}
	p.Tech[FieldBiotech] = 7
	p.Unlocked["gestation"], p.Unlocked["adaptive"] = true, true
	if got := p.GrowthRate(); math.Abs(got-base*1.35) > 1e-9 {
		t.Fatalf("growth with two genetics = %v, want %v", got, base*1.35)
	}
	if got := p.EffectiveTolerance(); got[0] != tol[0]+7+4 {
		t.Fatalf("tolerance = %v, want %v", got[0], tol[0]+7+4)
	}
	// Genetics can't be fitted to a ship.
	if err := g.ValidateDesign(p, &Design{Name: "x", Hull: "corvette", Slots: []string{"ion", "", "", "genetailor"}}); err == nil {
		t.Fatal("genetics accepted in a ship slot")
	}
	// Growth uses the boosted rate.
	var home *Planet
	for _, pl := range g.Planets {
		if pl.Owner == p.ID {
			home = pl
		}
	}
	home.Pop = 100000
	g.growth()
	max := g.MaxPop(home, p)
	want := 100000 + int(100000*p.GrowthRate()*(1-100000.0/float64(max)))/100*100
	if home.Pop < want-100 || home.Pop > want+100 {
		t.Fatalf("pop after growth = %d, want about %d", home.Pop, want)
	}

	// Bigger colony modules carry more settlers.
	p.Tech[FieldBiotech] = 9
	p.Unlocked["cryoberth"], p.Unlocked["pioneer"], p.Unlocked["gaiaseeder"] = true, true, true
	cryo := p.addDesign("Cryo Settler", "settler", "ion", "cryoberth")
	if cap := cryo.Stats().Cargo; cap != 60 {
		t.Fatalf("cryo berth capacity = %d", cap)
	}

	// Habitats land installations and terraform the world.
	var target *Planet
	for _, pl := range g.Planets {
		if pl.Owner < 0 && !pl.Asteroid {
			target = pl
			break
		}
	}
	env := target.Env
	seeder := p.addDesign("Seeder", "settler", "ion", "gaiaseeder")
	f := g.newFleet(p.ID, "Seed", target.X, target.Y)
	f.Stacks = []Stack{{DesignID: seeder.ID, Count: 1}}
	f.Cargo.Colonists = 50
	g.colonize(f, target)
	if target.Owner != p.ID || target.Factories != 12 || target.Mines != 12 {
		t.Fatalf("colony owner %d factories %d mines %d", target.Owner, target.Factories, target.Mines)
	}
	for i := range env {
		d0 := abs(p.Race.Ideal[i] - env[i])
		d1 := abs(p.Race.Ideal[i] - target.Env[i])
		if d1 != max0(d0-8) {
			t.Fatalf("axis %d: distance to ideal %d -> %d, want %d", i, d0, d1, max0(d0-8))
		}
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func max0(x int) int {
	if x < 0 {
		return 0
	}
	return x
}

func TestEnemyFleetNamesAndSightings(t *testing.T) {
	g := newTestGame(t, 2, 0, "tiny")
	me, foe := g.Players[0], g.Players[1]
	var home *Planet
	for _, pl := range g.Planets {
		if pl.Owner == me.ID {
			home = pl
		}
	}
	g.Fleets = nil
	ship := foe.designByName("Picket")
	a := g.newFleet(foe.ID, "Raiders", home.X+30, home.Y)
	a.Stacks = []Stack{{DesignID: ship.ID, Count: 2}}
	b := g.newFleet(foe.ID, "Raiders", home.X+31, home.Y)
	b.Stacks = []Stack{{DesignID: ship.ID, Count: 1}}

	// Each enemy fleet gets its own designation; the owner sees its real name.
	names := map[string]bool{}
	for _, fv := range g.ViewFor(me).Fleets {
		if fv.Owner == foe.ID {
			if names[fv.Name] || fv.Name == "Raiders" {
				t.Fatalf("enemy fleet name %q is not a unique designation", fv.Name)
			}
			names[fv.Name] = true
		}
	}
	if g.FleetLabel(a, foe.ID) != "Raiders" {
		t.Fatal("owner should see the fleet's own name")
	}

	// Approaching armed fleets are reported once, by designation.
	me.Messages, foe.Messages = nil, nil
	g.reportSightings()
	want := g.FleetLabel(a, me.ID)
	found := 0
	for _, m := range me.Messages {
		if strings.Contains(m, "Enemy sighted: "+want+" (2 armed ships)") {
			found++
		}
	}
	if found != 1 {
		t.Fatalf("sighting messages: %v", me.Messages)
	}
	me.Messages = nil
	g.reportSightings()
	if len(me.Messages) != 0 {
		t.Fatalf("repeat sighting reported: %v", me.Messages)
	}
	if len(foe.Messages) != 0 {
		t.Fatalf("no enemy near the foe's worlds, got %v", foe.Messages)
	}

	// Bombardment names the fleets doing it.
	a.X, a.Y = home.X, home.Y
	home.Defenses = 0
	me.Messages = nil
	g.bombPlanets()
	if len(me.Messages) == 0 || !strings.Contains(me.Messages[0], "bombarded by "+want) {
		t.Fatalf("bombard message: %v", me.Messages)
	}
}

func TestHabitabilityWarnings(t *testing.T) {
	g := newTestGame(t, 1, 0, "small")
	p := g.Players[0]
	var col *Planet
	for _, pl := range g.Planets {
		if pl.Owner < 0 && !pl.Asteroid {
			col = pl
			break
		}
	}
	col.Owner, col.Pop, col.Env = p.ID, 20000, p.Race.Ideal
	warnings := func() (n int, last string) {
		for _, m := range p.Messages {
			if strings.Contains(m, col.Name) && strings.HasPrefix(m, "⚠") {
				n++
				last = m
			}
		}
		return
	}
	p.Messages = nil
	g.growth()
	if n, _ := warnings(); n != 0 {
		t.Fatalf("healthy colony warned: %v", p.Messages)
	}
	// The world turns hostile: one warning naming the drop, then silence.
	for i := range col.Env {
		if p.Race.Ideal[i] < 50 {
			col.Env[i] = 100
		} else {
			col.Env[i] = 0
		}
	}
	g.growth()
	g.growth()
	n, last := warnings()
	if n != 1 || !strings.Contains(last, "no longer livable") || !strings.Contains(last, "habitability fell from 100%") {
		t.Fatalf("hostile warnings = %d, last %q", n, last)
	}
	// Livable again but crowded: a new warning about capacity.
	col.Env = p.Race.Ideal
	g.growth()
	col.Pop = g.MaxPop(col, p) * 2
	p.Messages = nil
	g.growth()
	g.growth()
	if n, last := warnings(); n != 1 || !strings.Contains(last, "can support only") {
		t.Fatalf("crowding warnings = %d, last %q", n, last)
	}
	// Losing the colony clears the watch.
	g.abandon(col)
	if col.HabWatch != nil {
		t.Fatal("abandoned colony kept its watch")
	}
}

func TestBioWeapons(t *testing.T) {
	g := newTestGame(t, 2, 0, "tiny")
	a, b := g.Players[0], g.Players[1]
	a.Tech[FieldBiotech] = 13
	a.Unlocked["mycoblight"], a.Unlocked["geneplague"] = true, true
	// Bio-weapons fit weapon and general slots.
	if err := g.ValidateDesign(a, &Design{Name: "Plaguer", Hull: "corvette", Slots: []string{"ion", "geneplague", "spores", "spores"}}); err != nil {
		t.Fatal(err)
	}
	d := a.addDesign("Plaguer", "corvette", "ion", "geneplague", "spores", "spores")
	if got := d.Stats().Blight; got != 6 {
		t.Fatalf("design blight = %d, want 6", got)
	}
	var home *Planet
	for _, pl := range g.Planets {
		if pl.Owner == b.ID && pl.Homeworld {
			home = pl
		}
	}
	home.Env = b.Race.Ideal
	home.Defenses = 0
	f := g.newFleet(a.ID, "Blight", home.X, home.Y)
	f.Stacks = []Stack{{DesignID: d.ID, Count: 2}}
	a.Messages, b.Messages = nil, nil
	before := b.Habitability(home.Env)
	g.blightPlanets()
	moved := 0
	for i := range home.Env {
		moved += abs(home.Env[i] - b.Race.Ideal[i])
	}
	if moved != 12 {
		t.Fatalf("blight moved env %d points, want 12", moved)
	}
	if after := b.Habitability(home.Env); after >= before {
		t.Fatalf("habitability %d -> %d, want a drop", before, after)
	}
	if len(a.Messages) != 1 || len(b.Messages) != 1 || !strings.Contains(b.Messages[0], "bio-weapons") {
		t.Fatalf("messages: %v / %v", a.Messages, b.Messages)
	}
	// Planetary defenses halve it.
	home.Env, home.Defenses = b.Race.Ideal, 10
	g.blightPlanets()
	moved = 0
	for i := range home.Env {
		moved += abs(home.Env[i] - b.Race.Ideal[i])
	}
	if moved != 6 {
		t.Fatalf("blight past defenses moved %d points, want 6", moved)
	}
	// Terraforming repairs it, and the AI queues it after an attack.
	if g.terraformAxis(home, b) < 0 {
		t.Fatal("blighted world has nothing to terraform")
	}
	b.IsAI = true
	home.Queue = nil
	g.aiProduction(b)
	if findQueue(home, ItemTerraform) == nil {
		t.Fatal("AI did not queue terraforming on a blighted world")
	} // A warlord AI fits one in its warships; a balanced one doesn't.
	hasBlight := func(p *Player) bool {
		for _, id := range p.designByName("AI Warship").Slots {
			if c := ComponentByID(id); c != nil && c.Kind == KindBlight {
				return true
			}
		}
		return false
	}
	for _, style := range []string{"warlord", "balanced"} {
		b.AIStyle = style
		b.Tech[FieldBiotech], b.Tech[FieldConstruction] = 9, 7
		g.aiDesigns(b)
		if hasBlight(b) != (style == "warlord") {
			t.Fatalf("%s warship slots %v", style, b.designByName("AI Warship").Slots)
		}
	}
}

func TestOrbitalDocks(t *testing.T) {
	g := newTestGame(t, 2, 0, "small")
	p, enemy := g.Players[0], g.Players[1]
	p.Tech[FieldConstruction] = 5
	var rocks []*Planet
	for _, pl := range g.Planets {
		if pl.Asteroid {
			rocks = append(rocks, pl)
		}
	}
	if len(rocks) < 2 {
		t.Skip("map has fewer than two asteroid fields")
	}
	rock, rock2 := rocks[0], rocks[1]
	if err := g.ValidateDesign(p, &Design{Name: "Dock Ship", Hull: "miningbarge", Slots: []string{"ion", "dockmodule", "", "cargopod"}}); err == nil {
		t.Fatal("dock modules only fit stations")
	}
	if err := g.ValidateDesign(p, &Design{Name: "Old Kit", Hull: "miningbarge", Slots: []string{"ion", "stationkit", "", "cargopod"}}); err == nil {
		t.Fatal("station kits are obsolete")
	}
	if err := g.ValidateDesign(p, &Design{Name: "Dock Platform", Hull: "platform", Slots: []string{"", "", "", "dockmodule", "", ""}}); err != nil {
		t.Fatal(err)
	}
	dockShip := p.addDesign("Dock Platform", "platform", "", "", "", "dockmodule", "", "")
	if st := dockShip.Stats(); !st.Dock || !st.Packed {
		t.Fatalf("dock platform stats %+v", st)
	}
	deploy := func(d *Design, pl *Planet) {
		f := g.newFleet(p.ID, "Builder", pl.X, pl.Y)
		f.Stacks = []Stack{{DesignID: d.ID, Count: 1}}
		f.Waypoints = []Waypoint{{X: pl.X, Y: pl.Y, PlanetID: pl.ID, Warp: 5, Task: TaskStation}}
		g.arrivalTasks()
	}
	// A new dock at an empty asteroid field.
	deploy(dockShip, rock)
	s := g.StationAt(rock.ID)
	if s == nil || !s.Dock || s.Mining != 0 {
		t.Fatalf("dock %+v", s)
	}
	// One station per planet: a second one stays packed.
	deploy(p.designByName("Mining Outpost"), rock2)
	deploy(dockShip, rock2)
	if s2 := g.StationAt(rock2.ID); s2 == nil || s2.Dock || len(g.Stations) != 2 {
		t.Fatalf("second station at %s: %+v", rock2.Name, s2)
	}
	// It refuels our fleets.
	scout := p.roleDesign("Scout")
	f := g.newFleet(p.ID, "Visitor", rock.X, rock.Y)
	f.Stacks = []Stack{{DesignID: scout.ID, Count: 1}}
	g.refuel()
	if f.Fuel != float64(g.FleetStats(f).FuelCap) {
		t.Fatalf("fuel %v after docking", f.Fuel)
	}
	// Minerals unloaded there go into its storage.
	hauler := g.newFleet(p.ID, "Hauler", rock.X, rock.Y)
	hauler.Stacks = []Stack{{DesignID: p.roleDesign("Freighter").ID, Count: 1}}
	hauler.Cargo.Minerals = Minerals{40, 40, 40}
	hauler.Waypoints = []Waypoint{{X: rock.X, Y: rock.Y, PlanetID: rock.ID, Warp: 5, Task: TaskUnload}}
	g.arrivalTasks()
	if s.Stock != (Minerals{40, 40, 40}) {
		t.Fatalf("dock stock %v", s.Stock)
	}
	// It builds ships from its storage, paying resources from research.
	cost, _ := ItemCost(p, QueueItem{Kind: ItemShip, DesignID: scout.ID})
	if err := g.SetDockQueue(p, s.ID, []QueueItem{{Kind: ItemShip, DesignID: scout.ID, Count: 1}}); err != nil {
		t.Fatal(err)
	}
	if err := g.SetDockQueue(p, s.ID, []QueueItem{{Kind: ItemFactory, Count: 1}}); err == nil {
		t.Fatal("dock accepted a factory")
	}
	budget := make([]int, len(g.Players))
	budget[p.ID] = 100
	before := len(g.Fleets)
	g.dockProduction(budget)
	if len(g.Fleets) != before+1 || budget[p.ID] != 100-cost.Resources || s.Stock != (Minerals{40, 40, 40}).Sub(cost.Minerals) {
		t.Fatalf("after build: fleets %d->%d, budget %d, stock %v (cost %+v)", before, len(g.Fleets), budget[p.ID], s.Stock, cost)
	}
	// An armed enemy fleet there shuts it down.
	foe := g.newFleet(enemy.ID, "Raider", rock.X, rock.Y)
	foe.Stacks = []Stack{{DesignID: enemy.designByName("Picket").ID, Count: 1}}
	f.Fuel = 0
	g.refuel()
	if f.Fuel != 0 || g.dockServes(rock, p.ID) {
		t.Fatal("dock worked with an enemy warship in orbit")
	}
	// The view shows our dock and its queue.
	for _, sv := range g.ViewFor(p).Stations {
		if sv.ID == s.ID && (!sv.Dock || sv.DockRate != DockRate) {
			t.Fatalf("dock view %+v", sv)
		}
	}
}

func TestAIForwardDocks(t *testing.T) {
	g := newTestGame(t, 2, 0, "medium")
	p, enemy := g.Players[0], g.Players[1]
	p.IsAI = true
	p.Tech[FieldConstruction], p.Tech[FieldWeapons] = 6, 3
	g.aiDesigns(p)
	ds := p.designByName("AI Dock")
	if ds == nil || !ds.Stats().Dock || ds.Stats().Mining == 0 || ds.Stats().Damage == 0 {
		t.Fatalf("AI dock %+v", ds)
	}
	// Let it see the whole galaxy, then look for a front site.
	for _, pl := range g.Planets {
		in := &PlanetIntel{Turn: g.Turn, Owner: pl.Owner, Env: pl.Env, Conc: pl.Conc}
		p.Intel[pl.ID] = in
	}
	if site := g.aiFrontSite(p); site != nil {
		own := g.aiNearestOwn(p, site.X, site.Y)
		if d := dist(site.X, site.Y, own.X, own.Y); site.Owner >= 0 || d < 25 || d > aiDockReach {
			t.Fatalf("front site %s is %.0f ly from our nearest world", site.Name, d)
		}
	}
	// A dock deployed from it mines, counts as a base, and builds warships.
	var rock *Planet
	for _, pl := range g.Planets {
		if pl.Asteroid && g.StationAt(pl.ID) == nil {
			rock = pl
			break
		}
	}
	f := g.newFleet(p.ID, "Docker", rock.X, rock.Y)
	f.Stacks = []Stack{{DesignID: ds.ID, Count: 1}}
	f.Waypoints = []Waypoint{{X: rock.X, Y: rock.Y, PlanetID: rock.ID, Warp: 5, Task: TaskStation}}
	g.arrivalTasks()
	s := g.StationAt(rock.ID)
	if s == nil || !s.Dock || s.Mining != ds.Stats().Mining*2 {
		t.Fatalf("deployed dock %+v", s)
	}
	if b := g.aiNearestBase(p, rock.X, rock.Y); b != rock {
		t.Fatalf("nearest base to the dock is %v", b)
	}
	s.Stock = Minerals{500, 500, 500}
	g.aiDockQueues(p)
	if len(s.Queue) != 1 || s.Queue[0].DesignID != p.designByName("AI Warship").ID {
		t.Fatalf("dock queue %+v", s.Queue)
	}
	// An enemy warship in orbit takes it off the list of bases.
	foe := g.newFleet(enemy.ID, "Raider", rock.X, rock.Y)
	foe.Stacks = []Stack{{DesignID: enemy.designByName("Picket").ID, Count: 1}}
	if b := g.aiNearestBase(p, rock.X, rock.Y); b == rock {
		t.Fatal("blockaded dock still counted as a base")
	}
}

func TestTerraformingReports(t *testing.T) {
	g := newTestGame(t, 1, 0, "small")
	p := g.Players[0]
	var home *Planet
	for _, pl := range g.Planets {
		if pl.Owner == p.ID {
			home = pl
		}
	}
	home.Env = p.Race.Ideal
	home.Env[EnvTemp] += 6 // 6 points off on one axis
	home.Surface = Minerals{1000, 1000, 1000}
	home.BlightLeft, home.BlightTotal = 6, 10
	// Part way: one report naming the axis, habitability and repair.
	home.Queue = []QueueItem{{Kind: ItemTerraform, Count: 4}}
	p.Messages = nil
	g.buildQueue(home, p, 1000)
	if len(p.Messages) != 1 {
		t.Fatalf("messages %v", p.Messages)
	}
	want := fmt.Sprintf("Terraforming on %s: temperature %d → %d.", home.Name, p.Race.Ideal[EnvTemp]+6, p.Race.Ideal[EnvTemp]+2)
	if m := p.Messages[0]; !strings.HasPrefix(m, want) || !strings.Contains(m, "8 of 10 points of bio-weapon damage repaired") {
		t.Fatalf("report %q", m)
	}
	// Finishing: the last points, then a completion report.
	home.Queue = []QueueItem{{Kind: ItemTerraform, Count: 10}}
	p.Messages = nil
	g.buildQueue(home, p, 1000)
	if len(p.Messages) != 2 || !strings.Contains(p.Messages[0], "Bio-weapon damage fully repaired") ||
		!strings.Contains(p.Messages[1], "is complete") || home.Env != p.Race.Ideal {
		t.Fatalf("messages %v, env %v", p.Messages, home.Env)
	}
	// Nothing queued, nothing said.
	p.Messages = nil
	g.buildQueue(home, p, 1000)
	if len(p.Messages) != 0 {
		t.Fatalf("idle planet reported %v", p.Messages)
	}
}

func TestFleetHeadingVisible(t *testing.T) {
	g := newTestGame(t, 2, 0, "small")
	a, b := g.Players[0], g.Players[1]
	f := g.newFleet(b.ID, "Mover", 100, 100)
	f.Stacks = []Stack{{DesignID: b.roleDesign("Scout").ID, Count: 1}}
	f.Fuel = 1000
	f.Waypoints = []Waypoint{{X: 200, Y: 100, PlanetID: -1, Warp: 5}}
	idle := g.newFleet(b.ID, "Idle", 110, 110)
	idle.Stacks = []Stack{{DesignID: b.roleDesign("Scout").ID, Count: 1}}
	g.moveFleets()
	if f.Move[0] != 25 || f.Move[1] != 0 || idle.Move != ([2]float64{}) {
		t.Fatalf("moves %v / %v", f.Move, idle.Move)
	}
	// The other empire sees the movement (heading and speed), never the orders.
	scout := g.newFleet(a.ID, "Watcher", f.X, f.Y)
	scout.Stacks = []Stack{{DesignID: a.roleDesign("Scout").ID, Count: 1}}
	for _, fv := range g.ViewFor(a).Fleets {
		if fv.ID == f.ID && (fv.Move == nil || fv.Move[0] != 25 || len(fv.Waypoints) != 0) {
			t.Fatalf("enemy fleet view %+v", fv)
		}
		if fv.ID == idle.ID && fv.Move != nil {
			t.Fatalf("idle fleet shows a move: %+v", fv)
		}
	}
}

func TestTwoLevelScanners(t *testing.T) {
	g := newTestGame(t, 2, 0, "medium")
	a, b := g.Players[0], g.Players[1]
	var home *Planet
	for _, pl := range g.Planets {
		if pl.Owner == a.ID {
			home = pl
		}
	}
	// Clear the field so only our homeworld scans.
	g.Fleets = nil
	g.Stations = nil
	r := g.PlanetScanRange(home)
	place := func(name string, d float64, ships int) *Fleet {
		f := g.newFleet(b.ID, name, home.X+d, home.Y)
		f.Stacks = []Stack{{DesignID: b.designByName("Picket").ID, Count: ships}}
		f.Move = [2]float64{-9, 0}
		return f
	}
	near := place("Near", r*0.5, 3)
	mid := place("Mid", r*1.5, 7)
	far := place("Far", r*2.5, 1)
	got := map[int]FleetView{}
	for _, fv := range g.ViewFor(a).Fleets {
		got[fv.ID] = fv
	}
	if fv, ok := got[near.ID]; !ok || fv.Contact || len(fv.Stacks) == 0 || fv.Ships != 3 {
		t.Fatalf("scanned fleet view %+v", fv)
	}
	if fv, ok := got[mid.ID]; !ok || !fv.Contact || len(fv.Stacks) != 0 || fv.ShipsApprox != "5–9" || fv.Ships != 5 || fv.Move == nil || fv.Mass != 0 {
		t.Fatalf("contact view %+v", fv)
	}
	if _, ok := got[far.ID]; ok {
		t.Fatal("fleet beyond detection range is visible")
	}
	// An armed contact approaching gets one early warning, naming no ships.
	if r*1.5 > threatRange*DetectMult {
		t.Skip("homeworld scanner too long for the warning distance")
	}
	a.Messages = nil
	g.reportContacts(a)
	g.reportContacts(a)
	n := 0
	for _, m := range a.Messages {
		if strings.HasPrefix(m, "Contact:") {
			n++
			if !strings.Contains(m, "5–9 ships, unidentified") || !strings.Contains(m, "heading west") || strings.Contains(m, "Picket") {
				t.Fatalf("contact message %q", m)
			}
		}
	}
	if n != 1 {
		t.Fatalf("contact messages %v", a.Messages)
	}
}

func TestBattleReportExplainsKiting(t *testing.T) {
	sniper := Design{Hull: "corvette", Slots: []string{"gimbal", "lance", "lance", "nanoweave"}}
	brawler := Design{Hull: "corvette", Slots: []string{"ion", "plasma", "plasma", "nanoweave"}}
	g, _, fb := duel(t, sniper, brawler, 3, 3)
	if fb.ShipCount() != 0 {
		t.Fatalf("brawlers should be destroyed")
	}
	find := func(p *Player) string {
		for _, m := range p.Messages {
			if strings.HasPrefix(m, "Battle at") {
				return m
			}
		}
		t.Fatalf("no battle report for %s: %v", p.Name, p.Messages)
		return ""
	}
	lost, won := find(g.Players[1]), find(g.Players[0])
	for _, want := range []string{"We dealt 0 damage and took ", "Our B never fired: outranged and outpaced.", "(speed ", "range 4)", "range 1)"} {
		if !strings.Contains(lost, want) {
			t.Errorf("loser's report should mention %q: %s", want, lost)
		}
	}
	if !strings.Contains(won, "We dealt ") || !strings.Contains(won, "and took 0.") || strings.Contains(won, "never fired") {
		t.Errorf("winner's report: %s", won)
	}
	t.Log(lost)
	t.Log(won)
}

func TestInterceptFleets(t *testing.T) {
	g := newTestGame(t, 2, 0, "large")
	a, b := g.Players[0], g.Players[1]
	// Find an empty patch of space, away from planets and other fleets.
	g.Fleets = nil
	g.Stations = nil
	var cx, cy float64
	for x := 100.0; x < g.Width-100 && cx == 0; x += 20 {
		for y := 100.0; y < g.Height-100; y += 20 {
			clear := true
			for _, pl := range g.Planets {
				if dist(pl.X, pl.Y, x, y) < 60 {
					clear = false
				}
			}
			if clear {
				cx, cy = x, y
				break
			}
		}
	}
	if cx == 0 {
		t.Skip("no empty space on this map")
	}
	mk := func(p *Player, design string, x, y float64) *Fleet {
		f := g.newFleet(p.ID, design, cx+x, cy+y)
		f.Stacks = []Stack{{DesignID: p.designByName(design).ID, Count: 2}}
		f.Fuel = 1000
		return f
	}

	// Head-on: the prey flies west past the hunter, which cuts it off mid-path.
	prey := mk(b, "Picket", 20, 0)
	prey.Waypoints = []Waypoint{{X: cx - 200, Y: cy, PlanetID: -1, Warp: 5}}
	hunter := mk(a, "Picket", 0, 20)
	if err := g.SetWaypoints(a, hunter.ID, []Waypoint{{FleetID: prey.ID, Warp: 5}}); err != nil {
		t.Fatal(err)
	}
	g.moveFleets()
	if dist(prey.X, prey.Y, hunter.X, hunter.Y) > 0.01 || prey.X <= cx-5 {
		t.Fatalf("hunter should catch the prey on its path: prey (%.1f,%.1f) hunter (%.1f,%.1f)", prey.X-cx, prey.Y-cy, hunter.X-cx, hunter.Y-cy)
	}
	g.resolveCombat(rand.New(rand.NewSource(1)))
	if len(g.Battles) != 1 {
		t.Fatalf("an interception should start a battle, got %d", len(g.Battles))
	}
	if !strings.Contains(strings.Join(a.Messages, "\n"), "intercepted") || !strings.Contains(strings.Join(b.Messages, "\n"), "was intercepted by") {
		t.Errorf("messages: %v / %v", a.Messages, b.Messages)
	}

	// Tail chase: a faster hunter leads a slower target and catches it.
	g.Fleets, g.Battles = nil, nil
	prey = mk(b, "Picket", 0, 0)
	prey.Waypoints = []Waypoint{{X: cx + 300, Y: cy, PlanetID: -1, Warp: 3}}
	hunter = mk(a, "Picket", -25, 0)
	hunter.Waypoints = []Waypoint{{FleetID: prey.ID, X: prey.X, Y: prey.Y, PlanetID: -1, Warp: 5}}
	turns := 0
	for ; turns < 5 && dist(prey.X, prey.Y, hunter.X, hunter.Y) > 0.01; turns++ {
		g.moveFleets()
	}
	if dist(prey.X, prey.Y, hunter.X, hunter.Y) > 0.01 || turns != 2 {
		t.Fatalf("tail chase: caught=%v after %d turns", dist(prey.X, prey.Y, hunter.X, hunter.Y) < 0.01, turns)
	}
	// The chase only ends once the target is gone.
	g.arrivalTasks()
	if len(hunter.Waypoints) != 1 {
		t.Fatal("the chase should continue while the target lives")
	}
	prey.Stacks[0].Count = 0
	g.arrivalTasks()
	if len(hunter.Waypoints) != 0 || !strings.Contains(strings.Join(a.Messages, "\n"), "chase is over") {
		t.Fatalf("a dead target should end the chase: %v", hunter.Waypoints)
	}

	// Out of detection range the hunter heads for the last known position.
	g.Fleets = nil
	prey = mk(b, "Picket", 0, 0)
	hunter = mk(a, "Picket", -100, 0)
	if err := g.SetWaypoints(a, hunter.ID, []Waypoint{{FleetID: prey.ID}}); err == nil {
		t.Fatal("an undetected fleet should not be targetable")
	}
	hunter.Waypoints = []Waypoint{{FleetID: prey.ID, X: cx - 50, Y: cy, PlanetID: -1, Warp: 5}}
	g.moveFleets()
	if hunter.Waypoints[0].FleetID != 0 || hunter.X != cx-75 || !strings.Contains(strings.Join(a.Messages, "\n"), "lost track") {
		t.Fatalf("lost target: wp %+v at %.1f", hunter.Waypoints[0], hunter.X-cx)
	}
}

func TestStealth(t *testing.T) {
	g := newTestGame(t, 2, 0, "medium")
	a, b := g.Players[0], g.Players[1]
	var home *Planet
	for _, pl := range g.Planets {
		if pl.Owner == a.ID {
			home = pl
		}
	}
	g.Fleets, g.Stations = nil, nil
	a.Tech[FieldElectronics] = 0
	b.Tech[FieldElectronics] = 5
	r := g.PlanetScanRange(home)
	plain := b.designByName("Picket")
	cloaked := b.addDesign("Ghost", "corvette", "ion", "pulse", "pulse", "shadowweave")
	if cloaked.Stats().Stealth != 35 {
		t.Fatalf("design stealth %d", cloaked.Stats().Stealth)
	}
	place := func(d float64, stacks ...Stack) *Fleet {
		f := g.newFleet(b.ID, "F", home.X+d, home.Y)
		f.Stacks = stacks
		return f
	}
	seen := func(f *Fleet) (bool, bool) { return g.fleetSeen(a, g.scanners(a), f) }

	// 35% stealth: scanner range shrinks to 0.65r and detection to 1.3r.
	close := place(r*0.8, Stack{DesignID: cloaked.ID, Count: 2})
	if s, d := seen(close); s || !d {
		t.Fatalf("cloaked fleet at 0.8r: scanned %v detected %v", s, d)
	}
	mid := place(r*1.5, Stack{DesignID: cloaked.ID, Count: 2})
	if _, d := seen(mid); d {
		t.Fatal("cloaked fleet at 1.5r should be hidden")
	}
	open := place(r*1.5, Stack{DesignID: plain.ID, Count: 2})
	if _, d := seen(open); !d {
		t.Fatal("an uncloaked fleet at 1.5r is a contact")
	}
	// A fleet is only as stealthy as its least stealthy ship.
	mixed := place(r*0.8, Stack{DesignID: cloaked.ID, Count: 2}, Stack{DesignID: plain.ID, Count: 1})
	if g.FleetStats(mixed).Stealth != 0 {
		t.Fatalf("mixed fleet stealth %d", g.FleetStats(mixed).Stealth)
	}
	if s, _ := seen(mixed); !s {
		t.Fatal("a mixed fleet should be scanned")
	}
	// The view hides what the scanners can't see.
	got := map[int]FleetView{}
	for _, fv := range g.ViewFor(a).Fleets {
		got[fv.ID] = fv
	}
	if fv, ok := got[close.ID]; !ok || !fv.Contact {
		t.Fatalf("close cloaked fleet should be a contact: %+v", fv)
	}
	if _, ok := got[mid.ID]; ok {
		t.Fatal("hidden fleet in view")
	}
	// Electronics cuts through stealth: 10 levels take 20 points off.
	a.Tech[FieldElectronics] = 10
	if s, _ := seen(close); !s {
		t.Fatal("with Electronics 10, 15% stealth leaves 0.85r: 0.8r is scanned")
	}
	if got := g.FleetStealth(a, close); math.Abs(got-0.15) > 1e-9 {
		t.Fatalf("effective stealth %v", got)
	}
	// Umbrani ships carry racial stealth, cloaks on top, capped.
	b.Race.Archetype = "umbrani"
	if s := g.FleetStats(open).Stealth; s != 20 {
		t.Fatalf("racial stealth %d", s)
	}
	veil := b.addDesign("Shade", "corvette", "ion", "pulse", "pulse", "voidshroud")
	if s := g.FleetStats(place(0, Stack{DesignID: veil.ID, Count: 1})).Stealth; s != MaxStealth {
		t.Fatalf("stealth cap: %d", s)
	}
	// Hidden fleets can't be targeted for interception.
	a.Tech[FieldElectronics] = 0
	hunter := g.newFleet(a.ID, "Hunter", home.X, home.Y)
	hunter.Stacks = []Stack{{DesignID: a.designByName("Picket").ID, Count: 1}}
	if err := g.SetWaypoints(a, hunter.ID, []Waypoint{{FleetID: mid.ID}}); err == nil {
		t.Fatal("targeting a hidden fleet should fail")
	}
}

func TestBlockadeStopsColonizing(t *testing.T) {
	g := newTestGame(t, 2, 0, "medium")
	a, b := g.Players[0], g.Players[1]
	g.Fleets = nil
	var target *Planet
	for _, pl := range g.Planets {
		if pl.Owner < 0 && !pl.Asteroid {
			target = pl
			break
		}
	}
	colony := g.newFleet(a.ID, "Settlers", target.X, target.Y)
	colony.Stacks = []Stack{{DesignID: a.roleDesign("Colony Ship").ID, Count: 3}}
	colony.Cargo.Colonists = 25
	colony.Fuel = 500
	colony.Waypoints = []Waypoint{{X: target.X, Y: target.Y, PlanetID: target.ID, Warp: 5, Task: TaskColonize}}
	picket := g.newFleet(b.ID, "Blockade", target.X, target.Y)
	picket.Stacks = []Stack{{DesignID: b.designByName("Picket").ID, Count: 1}}
	picket.Fuel = 500

	g.GenerateTurn()
	if target.Owner >= 0 {
		t.Fatalf("colonized %s under blockade", target.Name)
	}
	if colony.ShipCount() > 0 {
		if len(colony.Waypoints) != 1 || !strings.Contains(strings.Join(a.Messages, "\n"), "cannot colonize "+target.Name+" while") {
			t.Fatalf("blocked colony ship should keep its order and be told why: %v / %v", colony.Waypoints, a.Messages)
		}
	} else {
		t.Log("colony ships were destroyed this time")
	}
	// Once the blockade is gone, the waiting order goes ahead.
	if colony.ShipCount() == 0 {
		return
	}
	picket.Stacks[0].Count = 0
	g.removeDeadFleets()
	g.GenerateTurn()
	if target.Owner != a.ID {
		t.Fatalf("colony should be founded once the orbit is clear: %v", a.Messages)
	}

	// An AI drops a blockaded colonize order rather than waiting forever.
	b.IsAI = true
	f := g.newFleet(b.ID, "AI settlers", target.X, target.Y)
	f.Stacks = []Stack{{DesignID: b.roleDesign("Colony Ship").ID, Count: 1}}
	f.Waypoints = []Waypoint{{X: target.X, Y: target.Y, PlanetID: -1, Task: TaskStation}}
	guard := g.newFleet(a.ID, "Guard", target.X, target.Y)
	guard.Stacks = []Stack{{DesignID: a.designByName("Picket").ID, Count: 1}}
	f.Waypoints[0].PlanetID = target.ID
	if !g.blockedTask(f, f.Waypoints[0]) || len(f.Waypoints) != 0 {
		t.Fatalf("AI order under blockade: %v", f.Waypoints)
	}
}

func TestAIWarningTurns(t *testing.T) {
	g := newTestGame(t, 2, 0, "medium")
	a, b := g.Players[0], g.Players[1]
	var home *Planet
	for _, pl := range g.Planets {
		if pl.Owner == b.ID {
			home = pl
		}
	}
	g.Fleets, g.Stations = nil, nil
	a.Tech[FieldElectronics], b.Tech[FieldElectronics] = 0, 0
	plain := g.newFleet(a.ID, "Plain", 0, 0)
	plain.Stacks = []Stack{{DesignID: a.designByName("Picket").ID, Count: 4}}
	ghost := g.newFleet(a.ID, "Ghost", 0, 0)
	ghost.Stacks = []Stack{{DesignID: a.addDesign("Ghost", "corvette", "ion", "pulse", "pulse", "phasecloak").ID, Count: 4}}
	sc := g.scanners(b)
	wp := g.aiWarningTurns(b, sc, plain, g.FleetStats(plain), home)
	wg := g.aiWarningTurns(b, sc, ghost, g.FleetStats(ghost), home)
	if !(wg < wp) || math.Abs(wg-wp*0.45) > 0.01 {
		t.Fatalf("warning: plain %.2f turns, cloaked %.2f (want 45%% of plain)", wp, wg)
	}
	// Better Electronics on the defender's side gives back warning time:
	// level 20 cuts 40 points, leaving the 55% cloak at 15%.
	b.Tech[FieldElectronics] = 20
	if w := g.aiWarningTurns(b, sc, ghost, g.FleetStats(ghost), home); math.Abs(w-wp*0.85) > 0.01 {
		t.Fatalf("Electronics 20 against a 55%% cloak: %.2f vs plain %.2f", w, wp)
	}
	if !aiPersonas["infiltrator"].Stealthy {
		t.Fatal("the Infiltrator should prefer unseen targets")
	}
}

func TestCloakedAmbush(t *testing.T) {
	setup := func(unseen bool) (*Game, *Fleet, *Fleet) {
		g := newTestGame(t, 2, 0, "tiny")
		a, b := g.Players[0], g.Players[1]
		for _, p := range g.Players {
			for _, c := range Components {
				p.Unlocked[c.ID] = true
			}
			p.Tech = [NumFields]int{5, 5, 5, 5, 5, 5}
		}
		g.Fleets = nil
		ghost := a.addDesign("Ghost", "corvette", "ion", "lance", "lance", "phasecloak")
		fa := g.newFleet(a.ID, "Ghosts", 5, 5)
		fa.Stacks = []Stack{{DesignID: ghost.ID, Count: 3}}
		fb := g.newFleet(b.ID, "Line", 5, 5)
		fb.Stacks = []Stack{{DesignID: b.designByName("Picket").ID, Count: 3}}
		if unseen {
			g.unseen = map[int]map[int]bool{fa.ID: {b.ID: true}}
		}
		g.resolveCombat(rand.New(rand.NewSource(1)))
		return g, fa, fb
	}
	g, _, _ := setup(true)
	rec := g.Battles[0]
	r1 := rec.Rounds[1]
	if !r1.Ambush || len(r1.Shots) == 0 {
		t.Fatalf("round 1 should be the ambush: %+v", r1)
	}
	for _, sh := range r1.Shots {
		if rec.Units[sh.From].Owner != 0 {
			t.Fatal("only the ambushers fire in the ambush round")
		}
	}
	if len(rec.Rounds) > 2 && rec.Rounds[2].Ambush {
		t.Fatal("only one ambush round")
	}
	ma, mb := strings.Join(g.Players[0].Messages, "\n"), strings.Join(g.Players[1].Messages, "\n")
	if !strings.Contains(ma, "Ambush! Unseen, our cloaked Ghost") || !strings.Contains(mb, "We were ambushed: cloaked enemy Corvette") {
		t.Fatalf("reports:\n%s\n%s", ma, mb)
	}
	// A fleet the enemy saw coming gets no ambush.
	g, _, _ = setup(false)
	for _, r := range g.Battles[0].Rounds {
		if r.Ambush {
			t.Fatal("seen fleet ambushed")
		}
	}
	// unseenCloaked records cloaked fleets beyond the enemy's detection.
	g = newTestGame(t, 2, 0, "medium")
	a, b := g.Players[0], g.Players[1]
	g.Fleets, g.Stations = nil, nil
	a.Tech[FieldElectronics], b.Tech[FieldElectronics] = 0, 0
	var home *Planet
	for _, pl := range g.Planets {
		if pl.Owner == b.ID {
			home = pl
		}
	}
	r := g.PlanetScanRange(home)
	cloak := a.addDesign("Ghost", "corvette", "ion", "pulse", "pulse", "phasecloak")
	far := g.newFleet(a.ID, "Far", home.X+r*1.2, home.Y)
	far.Stacks = []Stack{{DesignID: cloak.ID, Count: 1}}
	near := g.newFleet(a.ID, "Near", home.X+r*0.5, home.Y)
	near.Stacks = []Stack{{DesignID: cloak.ID, Count: 1}}
	plain := g.newFleet(a.ID, "Plain", home.X+r*3, home.Y)
	plain.Stacks = []Stack{{DesignID: a.designByName("Picket").ID, Count: 1}}
	u := g.unseenCloaked()
	if !u[far.ID][b.ID] || u[near.ID][b.ID] || u[plain.ID] != nil {
		t.Fatalf("unseen: %v", u)
	}
}

func TestResearchCostCurve(t *testing.T) {
	if ResearchCost(0) != 60 || UnlockCost(0) != 90 {
		t.Fatalf("level 0 costs %d / %d", ResearchCost(0), UnlockCost(0))
	}
	total := 0
	for l := 0; l < 10; l++ {
		if ResearchCost(l+1) <= ResearchCost(l) {
			t.Fatalf("cost not rising at level %d", l)
		}
		total += ResearchCost(l)
	}
	// Level 10 in one field should cost well over the old 15,400.
	if total < 40000 {
		t.Fatalf("level 10 costs only %d in total", total)
	}
}

func TestHomeworldCoreDeposits(t *testing.T) {
	g := newTestGame(t, 1, 0, "small")
	var hw *Planet
	for _, pl := range g.Planets {
		if pl.Homeworld && pl.Owner == 0 {
			hw = pl
		}
	}
	hw.Pop, hw.Mines = 1_000_000, 1000
	hw.Queue = nil
	for range 120 {
		g.GenerateTurn()
	}
	for i, c := range hw.Conc {
		if c != HomeworldMinConc {
			t.Fatalf("mineral %d at concentration %d after heavy mining", i, c)
		}
	}
	if out := g.MineOutput(hw); out[0] < 500 {
		t.Fatalf("exhausted homeworld only mines %v", out)
	}

	// Old saves are lifted to the floor; other worlds still mine down to 1.
	hw.Conc = Minerals{3, 1, 40}
	g.Version = 3
	g.Migrate()
	if hw.Conc != (Minerals{30, 30, 40}) {
		t.Fatalf("migration left %v", hw.Conc)
	}
	other := &Planet{}
	if other.MinConc() != 1 {
		t.Fatal("ordinary worlds should mine down to 1")
	}
}

func TestScholarlyBuffMigrates(t *testing.T) {
	g := aiDuel(t, "vhorr", "lyrran")
	lyrran := g.Players[1]
	if lyrran.Race.SciMult != 1.6 {
		t.Fatalf("new Lyrran research bonus = %v, want 1.6", lyrran.Race.SciMult)
	}
	lyrran.Race.SciMult = 1.3
	growth := g.Players[0].Race.Growth
	g.Version = 5
	g.Migrate()
	if lyrran.Race.SciMult != 1.6 {
		t.Fatalf("migration left Lyrran research bonus at %v", lyrran.Race.SciMult)
	}
	if g.Players[0].Race.SciMult != 1 || g.Players[0].Race.Growth != growth {
		t.Fatal("migration changed another race")
	}
}

func TestDurmakDepositsLastLonger(t *testing.T) {
	g := aiDuel(t, "durmak", "solari")
	if g.Players[0].DepleteMult() != 2 || g.Players[1].DepleteMult() != 1 {
		t.Fatal("only the Durmak should have slow depletion")
	}
	var hws [2]*Planet
	for _, pl := range g.Planets {
		if pl.Owner >= 0 && pl.Owner < 2 {
			hws[pl.Owner] = pl
		}
	}
	for _, hw := range hws {
		hw.Conc = Minerals{100, 100, 100}
	}
	var mined [2]int
	for i := 0; i < 200; i++ {
		g.Turn++
		for o, hw := range hws {
			mined[o] += g.MineOutput(hw).Total()
		}
		g.production()
	}
	// Wear per kT mined: the Durmak should strip about half as fast.
	var wear [2]float64
	for o, hw := range hws {
		wear[o] = float64(300-hw.Conc.Total()) / float64(mined[o])
	}
	if wear[0] <= 0 || wear[1] <= 0 || wear[0] > wear[1]*0.7 {
		t.Fatalf("concentration lost per kT mined: Durmak %.4f, Solari %.4f", wear[0], wear[1])
	}
}

func TestRaceRebalanceMigrates(t *testing.T) {
	g := aiDuel(t, "solari", "thalassi")
	sol, tha := g.Players[0], g.Players[1]
	sol.Race.Growth, sol.Race.ResMult, sol.Race.SciMult = 0.075, 1, 1
	tha.Race.Growth = 0.04 // not a stock value: left alone
	g.Version = 6
	g.Migrate()
	if sol.Race.Growth != 0.07 || sol.Race.ResMult != 1.05 || sol.Race.SciMult != 1.05 {
		t.Fatalf("Solari after migration: %+v", sol.Race)
	}
	if tha.Race.Growth != 0.04 {
		t.Fatalf("non-stock growth changed to %v", tha.Race.Growth)
	}
}

func TestTankerMeetsDriftingFleet(t *testing.T) {
	g := newTestGame(t, 1, 0, "small")
	p := g.Players[0]
	tanker, warship := p.designByName("Tanker"), p.designByName("Picket")
	var home *Planet
	for _, pl := range g.Planets {
		if pl.Owner == p.ID && pl.Homeworld {
			home = pl
		}
	}
	// A fleet out of fuel 60 ly out, drifting at warp 1 back toward home.
	wf := g.newFleet(p.ID, "Stranded", home.X+60, home.Y)
	wf.Stacks = []Stack{{DesignID: warship.ID, Count: 1}}
	wf.Waypoints = []Waypoint{{X: home.X, Y: home.Y, PlanetID: home.ID, Warp: 4}}
	tk := g.newFleet(p.ID, "Tanker", home.X, home.Y)
	tk.Stacks = []Stack{{DesignID: tanker.ID, Count: 1}}
	tk.Fuel = float64(tanker.Stats().Fuel)
	// Ordered to meet our own fleet, the tanker follows it, not the spot.
	if err := g.SetWaypoints(p, tk.ID, []Waypoint{{X: wf.X, Y: wf.Y, PlanetID: -1, Warp: 5, FleetID: wf.ID}}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 6 && wf.Fuel == 0; i++ {
		g.moveFleets()
		g.arrivalTasks()
		g.refuel()
	}
	if wf.Fuel <= 0 {
		t.Fatalf("tanker never refuelled the drifting fleet: tanker at (%.1f,%.1f) fleet at (%.1f,%.1f)", tk.X, tk.Y, wf.X, wf.Y)
	}
	if len(tk.Waypoints) != 0 {
		t.Errorf("meeting should end the tanker's order: %v", tk.Waypoints)
	}
	// A tanker with nothing to spare says so.
	tk.Fuel, wf.Fuel = 1, 0
	n := len(p.Messages)
	g.tankerRefuel()
	found := false
	for _, m := range p.Messages[n:] {
		if strings.Contains(m, "can't spare fuel") {
			found = true
		}
	}
	if !found {
		t.Errorf("no message when the tanker kept its reserve: %v", p.Messages[n:])
	}
}

func TestViewSendsEmptyFuel(t *testing.T) {
	g := newTestGame(t, 1, 0, "tiny")
	p := g.Players[0]
	f := g.newFleet(p.ID, "Dry", 10, 10)
	f.Stacks = []Stack{{DesignID: p.designByName("Picket").ID, Count: 1}}
	f.Fuel = 0
	for _, fv := range g.ViewFor(p).Fleets {
		if fv.ID == f.ID {
			b, _ := json.Marshal(fv)
			if !strings.Contains(string(b), `"fuel":0`) {
				t.Fatalf("an empty fleet's fuel is missing from the view: %s", b)
			}
			return
		}
	}
	t.Fatal("fleet not in view")
}

func TestAIFleetTurnsBackWhenFuelRunsShort(t *testing.T) {
	g := newTestGame(t, 0, 2, "small")
	p := g.Players[0]
	g.aiDesigns(p)
	home := g.aiNearestOwn(p, 0, 0)
	var target *Planet
	for _, pl := range g.Planets {
		if pl.Owner == 1 {
			target = pl
		}
	}
	wf := g.newFleet(p.ID, "Strike", home.X, home.Y)
	wf.Stacks = []Stack{{DesignID: p.designByName("AI Warship").ID, Count: 3}}
	fs := g.FleetStats(wf)
	use := fs.FuelUse[fs.IdealWarp]
	// Halfway out, with fuel for the target but not the trip back.
	wf.X, wf.Y = (home.X+target.X)/2, (home.Y+target.Y)/2
	d := dist(wf.X, wf.Y, target.X, target.Y)
	wf.Fuel = use * d * 1.2
	wf.Waypoints = []Waypoint{{X: target.X, Y: target.Y, PlanetID: target.ID, Warp: fs.IdealWarp}}
	p.Intel[target.ID] = &PlanetIntel{Turn: g.Turn, Owner: 1}
	g.aiWarships(p, home, []*Fleet{wf})
	if n := len(wf.Waypoints); n == 0 || wf.Waypoints[n-1].PlanetID == target.ID {
		t.Fatalf("a fleet without fuel to get back should turn for home: %v", wf.Waypoints)
	}
	// With plenty of fuel it presses on.
	wf.Fuel = use * 10 * d
	wf.Waypoints = []Waypoint{{X: target.X, Y: target.Y, PlanetID: target.ID, Warp: fs.IdealWarp}}
	g.aiWarships(p, home, []*Fleet{wf})
	if n := len(wf.Waypoints); n == 0 || wf.Waypoints[n-1].PlanetID != target.ID {
		t.Errorf("a fully fuelled fleet should keep going: %v", wf.Waypoints)
	}
}

func TestTrackedContactsRememberTheirShips(t *testing.T) {
	g := newTestGame(t, 2, 0, "small")
	me, foe := g.Players[0], g.Players[1]
	g.Fleets = nil
	var home *Planet
	for _, pl := range g.Planets {
		if pl.Owner == me.ID && pl.Homeworld {
			home = pl
		}
	}
	// Our only scanner is a scout parked in deep space well away from home.
	sx, sy := home.X, home.Y+200
	scout := g.newFleet(me.ID, "Eye", sx, sy)
	scout.Stacks = []Stack{{DesignID: me.roleDesign("Scout").ID, Count: 1}}
	r := float64(g.FleetStats(scout).Scan)
	foeFleet := g.newFleet(foe.ID, "Raiders", sx+r/2, sy)
	foeFleet.Stacks = []Stack{{DesignID: foe.designByName("Picket").ID, Count: 3}}
	find := func() *FleetView {
		for _, fv := range g.ViewFor(me).Fleets {
			if fv.ID == foeFleet.ID {
				return &fv
			}
		}
		return nil
	}
	if inRange(g.scanners(me), foeFleet.X, foeFleet.Y) == false {
		t.Fatal("test setup: fleet should start in scanner range")
	}
	g.updateIntel()
	scanTurn := g.Turn

	// It moves out to long-range detection: still identified.
	foeFleet.X = sx + r*1.5
	g.Turn++
	g.updateIntel()
	fv := find()
	if fv == nil || !fv.Contact || fv.ScannedTurn != scanTurn || len(fv.Stacks) != 1 || fv.Stacks[0].Count != 3 || fv.Resized {
		t.Fatalf("tracked contact lost its ships: %+v", fv)
	}
	// Ships joining show up as a size change.
	foeFleet.Stacks[0].Count = 30
	g.Turn++
	g.updateIntel()
	if fv = find(); fv == nil || !fv.Resized || fv.Stacks[0].Count != 3 {
		t.Errorf("a grown fleet should keep its old scan but flag the change: %+v", fv)
	}
	// Out of detection, then back as a contact: forgotten.
	foeFleet.X = sx + r*5
	g.Turn++
	g.updateIntel()
	foeFleet.X = sx + r*1.5
	if fv = find(); fv == nil || fv.ScannedTurn != 0 || len(fv.Stacks) != 0 {
		t.Errorf("a fleet that left detection should be unknown again: %+v", fv)
	}
}

func TestAIUsesTrackedContacts(t *testing.T) {
	g := newTestGame(t, 0, 2, "small")
	me, foe := g.Players[0], g.Players[1]
	g.aiDesigns(foe)
	g.Fleets = nil
	home := g.aiNearestOwn(me, 0, 0)
	ship := foe.designByName("AI Warship")
	// Put the raid just beyond our scanner range but inside detection.
	sc := g.scanners(me)
	x, y := home.X, home.Y
	for inRange(sc, x, y) {
		y += 1
	}
	y += 2
	raid := g.newFleet(foe.ID, "Raid", x, y)
	raid.Stacks = []Stack{{DesignID: ship.ID, Count: 2}}
	if scanned, detected := g.fleetSeen(me, sc, raid); scanned || !detected {
		t.Fatalf("test setup: raid should be a contact (scanned %v detected %v)", scanned, detected)
	}
	if dist(x, y, home.X, home.Y) > threatRange {
		t.Skip("scanner range too long for this map to test a threat")
	}
	// An unscanned contact is not counted.
	if got := g.aiVisibleEnemies(me); len(got) != 0 {
		t.Fatalf("an unscanned contact should be unknown to the AI: %d", len(got))
	}
	// Scanned earlier, as 2 ships; it has since grown to 20.
	fs := g.FleetStats(raid)
	me.FleetIntel = map[int]*FleetIntel{raid.ID: {Turn: g.Turn, Ships: 2, Damage: fs.Damage, HP: fs.Armor + fs.Shield}}
	raid.Stacks[0].Count = 20
	got := g.aiVisibleEnemies(me)
	if len(got) != 1 || got[0].str != fleetStrength(fs) {
		t.Fatalf("a tracked contact should count at its scanned strength: %+v", got)
	}
	if th := g.aiThreats(me, got); len(th) == 0 {
		t.Error("a tracked raid near our world should be a threat")
	}
}

func TestDefendersHoldUnderTheirGuns(t *testing.T) {
	gun := func() *combatant {
		return &combatant{owner: 1, planet: &Planet{}, count: 5, start: 5, maxRange: 6.75,
			weapons: []weaponGroup{{dmg: 10, rng: 6.75, perShip: 1}}}
	}
	ship := func(owner int, x, rng, speed float64) *combatant {
		return &combatant{owner: owner, x: x, count: 3, start: 3, maxRange: rng, speed: speed,
			weapons: []weaponGroup{{dmg: 10, rng: rng, perShip: 1}}}
	}
	// Short-range defenders face beam attackers (range 3) closing in: they
	// stop where whatever can shoot them is still under the batteries.
	def, att := ship(1, 0, 1, 2), ship(0, 6, 3, 2)
	units := []*combatant{gun(), def, att}
	for i := 0; i < 6; i++ {
		x, y, _ := def.tactic(units)
		def.x, def.y = x, y
	}
	if leash := 6.75 - 3; math.Hypot(def.x, def.y) > leash+1e-6 {
		t.Errorf("defender left the guns' cover: %.2f from the planet, leash %.2f", math.Hypot(def.x, def.y), leash)
	}
	// A faster defender runs down slower attackers that outrange it.
	fast := ship(1, 0, 1, 4)
	units = []*combatant{gun(), fast, ship(0, 6, 3, 2)}
	if x, _, _ := fast.tactic(units); x < 3.75 {
		t.Errorf("a faster defender should charge outranging attackers, moved to %.2f", x)
	}
	// Once the batteries are gone, defenders fight freely.
	g0 := gun()
	g0.count = 0
	free := ship(1, 0, 1, 2)
	units = []*combatant{g0, free, ship(0, 6, 3, 2)}
	if x, _, _ := free.tactic(units); x < 2-1e-9 {
		t.Errorf("with the batteries destroyed the defender should advance, moved to %.2f", x)
	}
}

func TestSignatureDesignsReplaceStandardOnes(t *testing.T) {
	g := NewGame("t", "S", Settings{Size: "small", MaxPlayers: 8, Seed: 5})
	for _, a := range Archetypes {
		g.AddPlayer(a.ID, a.ID, "tok"+a.ID, a.ID != "nykesh")
	}
	g.Start()
	for _, p := range g.Players {
		a := ArchetypeByID(p.Race.Archetype)
		if a.Replaces == "" {
			if p.designByName("Scout") == nil || p.designByName("Colony Ship") == nil || p.designByName("Freighter") == nil {
				t.Errorf("%s lost a standard design", a.ID)
			}
			continue
		}
		if p.designByName(a.Replaces) != nil {
			t.Errorf("%s still has the %s its %s replaces", a.ID, a.Replaces, a.SigName)
		}
		if d := p.roleDesign(a.Replaces); d == nil || d.Name != a.SigName {
			t.Errorf("%s: role %s should be filled by %s, got %v", a.ID, a.Replaces, a.SigName, d)
		}
	}
	// Starting fleets use the signature ships.
	for _, f := range g.Fleets {
		p := g.Players[f.Owner]
		d := p.Design(f.Stacks[0].DesignID)
		switch p.Race.Archetype {
		case "ossuan":
			if d.Stats().CanColonize && (d.Name != "Brood Ship" || f.Cargo.Colonists != 50 || f.Name != "Brood Ship #1") {
				t.Errorf("Ossuan colony fleet %q: %s with %d kT", f.Name, d.Name, f.Cargo.Colonists)
			}
		case "nykesh", "lyrran":
			if d.Hull == "skiff" && d.Name != ArchetypeByID(p.Race.Archetype).SigName {
				t.Errorf("%s scout: %s", p.Race.Archetype, d.Name)
			}
		}
	}
	// The AI's scout refit keeps a signature part better than the common one.
	var ny *Player
	for _, p := range g.Players {
		if p.Race.Archetype == "nykesh" {
			ny = p
		}
	}
	g.Fleets = nil // design not in use, so the AI may refit it
	g.aiDesigns(ny)
	if sc := ny.roleDesign("Scout"); sc.Slots[0] != "skimmer" {
		t.Errorf("AI refit swapped the Void Skimmer for %s", sc.Slots[0])
	}
}

func TestOssuanGrowthMigrates(t *testing.T) {
	g := aiDuel(t, "ossuan", "ossuan")
	a, b := g.Players[0], g.Players[1]
	a.Race.Growth = 0.085
	b.Race.Growth = 0.05 // not a stock value: left alone
	g.Version = 7
	g.Migrate()
	if a.Race.Growth != 0.08 || b.Race.Growth != 0.05 {
		t.Fatalf("Ossuan growth after migration: %v, custom %v", a.Race.Growth, b.Race.Growth)
	}
}
