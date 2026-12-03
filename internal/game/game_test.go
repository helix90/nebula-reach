package game

import (
	"encoding/json"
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
	fa.Stacks = []Stack{{a.designByName("Picket").ID, 5}}
	fb := g.newFleet(b.ID, "B", 100, 100)
	fb.Stacks = []Stack{{b.designByName("Picket").ID, 1}}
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
