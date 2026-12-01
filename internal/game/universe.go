package game

import (
	"errors"
	"fmt"
	"math"
	"math/rand"
	"time"
)

var namePrefixes = []string{"Ar", "Bel", "Cor", "Dra", "Eri", "Fen", "Gal", "Hal", "Ix", "Jor", "Kel", "Lum", "Mor", "Nex", "Ol", "Pra", "Quo", "Ryn", "Sol", "Tal", "Ul", "Vex", "Wyn", "Xan", "Yor", "Zel", "Ast", "Bry", "Cyr", "Del", "Est", "Gor", "Ith", "Kai", "Lyr", "Myr", "Nor", "Orr", "Pel", "Syl", "Thr", "Vor"}
var nameSuffixes = []string{"is", "on", "ara", "ion", "ux", "eth", "ora", "an", "ia", "os", "ar", "en", "ith", "um", "ax", "ae", "or", "yx", "elle", "ine", "aris", "oth"}

var sizes = map[string]struct {
	W, H    float64
	Planets int
}{
	"tiny":   {300, 300, 20},
	"small":  {450, 450, 36},
	"medium": {650, 650, 64},
	"large":  {900, 900, 110},
}

func NewGame(id, name string, s Settings) *Game {
	if _, ok := sizes[s.Size]; !ok {
		s.Size = "small"
	}
	if s.MaxPlayers < 1 {
		s.MaxPlayers = 4
	}
	if s.MaxPlayers > 8 {
		s.MaxPlayers = 8
	}
	if s.Seed == 0 {
		s.Seed = time.Now().UnixNano()
	}
	return &Game{ID: id, Name: name, Status: StatusLobby, Settings: s, Winner: -1, CreatedAt: time.Now()}
}

// AddPlayer adds a player while the game is in its lobby.
func (g *Game) AddPlayer(name, archetype, token string, ai bool) (*Player, error) {
	if g.Status != StatusLobby {
		return nil, errors.New("game already started")
	}
	if len(g.Players) >= 8 {
		return nil, errors.New("game is full")
	}
	if !ai && g.humanCount() >= g.Settings.MaxPlayers {
		return nil, errors.New("game is full")
	}
	a := ArchetypeByID(archetype)
	if a == nil {
		a = &Archetypes[0]
	}
	id := len(g.Players)
	p := &Player{
		ID: id, Name: name, Token: token, IsAI: ai, Color: PlayerColors[id%len(PlayerColors)],
		Race: Race{Name: name, Archetype: a.ID, Tolerance: a.Tolerance, Growth: a.Growth,
			ResMult: a.ResourceMult, MineMult: a.MiningMult, SciMult: a.ResearchMult},
		ResearchPct: 25, Researching: FieldPropulsion, Intel: map[int]*PlanetIntel{},
	}
	g.Players = append(g.Players, p)
	return p, nil
}

func (g *Game) humanCount() int {
	n := 0
	for _, p := range g.Players {
		if !p.IsAI {
			n++
		}
	}
	return n
}

var aiNames = []string{"Vorr Collective", "Siltari Union", "Kethic Swarm", "Ondra Concord", "Pallid Choir", "Ruun Hegemony", "Ilex Directorate", "Mire Syndicate"}

// Start generates the universe and begins turn 1.
func (g *Game) Start() error {
	if g.Status != StatusLobby {
		return errors.New("game already started")
	}
	rng := rand.New(rand.NewSource(g.Settings.Seed))
	for i := 0; i < g.Settings.NumAI && len(g.Players) < 8; i++ {
		arch := Archetypes[rng.Intn(len(Archetypes))].ID
		if _, err := g.AddPlayer(aiNames[i%len(aiNames)], arch, "", true); err != nil {
			return err
		}
	}
	if len(g.Players) < 1 {
		return errors.New("no players")
	}
	sz := sizes[g.Settings.Size]
	g.Width, g.Height = sz.W, sz.H
	numPlanets := sz.Planets
	if min := len(g.Players) * 8; numPlanets < min {
		numPlanets = min
	}

	// Place planets with a minimum separation.
	used := map[string]bool{}
	minSep := 0.55 * math.Sqrt(sz.W*sz.H/float64(numPlanets))
	for tries := 0; len(g.Planets) < numPlanets && tries < 20000; tries++ {
		x := 15 + rng.Float64()*(sz.W-30)
		y := 15 + rng.Float64()*(sz.H-30)
		ok := true
		for _, p := range g.Planets {
			if dist(x, y, p.X, p.Y) < minSep {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		var name string
		for {
			name = namePrefixes[rng.Intn(len(namePrefixes))] + nameSuffixes[rng.Intn(len(nameSuffixes))]
			if !used[name] {
				break
			}
			if rng.Intn(3) == 0 {
				name += " " + []string{"II", "III", "IV", "Prime", "Minor", "Major"}[rng.Intn(6)]
				if !used[name] {
					break
				}
			}
		}
		used[name] = true
		pl := &Planet{ID: len(g.Planets), Name: name, X: math.Round(x*10) / 10, Y: math.Round(y*10) / 10, Owner: -1}
		for i := 0; i < NumEnv; i++ {
			pl.Env[i] = rng.Intn(101)
		}
		for i := 0; i < NumMinerals; i++ {
			pl.Conc[i] = 1 + rng.Intn(100)
			pl.Surface[i] = rng.Intn(60)
		}
		g.Planets = append(g.Planets, pl)
	}
	if len(g.Planets) < len(g.Players) {
		return errors.New("could not place enough planets")
	}

	// Pick homeworlds spread apart: greedy farthest-point selection.
	homes := []*Planet{g.Planets[rng.Intn(len(g.Planets))]}
	for len(homes) < len(g.Players) {
		var best *Planet
		bestD := -1.0
		for _, p := range g.Planets {
			d := math.MaxFloat64
			for _, h := range homes {
				d = math.Min(d, dist(p.X, p.Y, h.X, h.Y))
			}
			// Keep homeworlds away from the very edge.
			edge := math.Min(math.Min(p.X, sz.W-p.X), math.Min(p.Y, sz.H-p.Y))
			if edge < 40 {
				d *= 0.6
			}
			if d > bestD {
				bestD, best = d, p
			}
		}
		homes = append(homes, best)
	}
	rng.Shuffle(len(homes), func(i, j int) { homes[i], homes[j] = homes[j], homes[i] })

	for i, pl := range g.Players {
		hw := homes[i]
		for e := 0; e < NumEnv; e++ {
			pl.Race.Ideal[e] = 20 + rng.Intn(61)
		}
		hw.Env = pl.Race.Ideal
		hw.Owner = pl.ID
		hw.Homeworld = true
		hw.Pop = 25000
		hw.Mines, hw.Factories, hw.Defenses = 10, 10, 5
		for m := 0; m < NumMinerals; m++ {
			if hw.Conc[m] < 35 {
				hw.Conc[m] = 35 + rng.Intn(30)
			}
			hw.Surface[m] = 250 + rng.Intn(150)
		}
		hw.Queue = []QueueItem{{Kind: ItemAutoFactory, Count: 5}, {Kind: ItemAutoMines, Count: 5}}
		g.seedDesigns(pl)
		// Starting fleets.
		scout := pl.designByName("Scout")
		colony := pl.designByName("Colony Ship")
		for k := 0; k < 2; k++ {
			f := g.newFleet(pl.ID, fmt.Sprintf("Scout #%d", k+1), hw.X, hw.Y)
			f.Stacks = []Stack{{scout.ID, 1}}
			f.Fuel = float64(g.FleetStats(f).FuelCap)
		}
		f := g.newFleet(pl.ID, "Colony Ship #1", hw.X, hw.Y)
		f.Stacks = []Stack{{colony.ID, 1}}
		f.Cargo.Colonists = colony.Stats().Cargo
		f.Fuel = float64(g.FleetStats(f).FuelCap)
		hw.Pop -= f.Cargo.Colonists * 100
		pl.Message(fmt.Sprintf("Welcome, %s! Your homeworld %s awaits your orders.", pl.Name, hw.Name))
	}
	g.Status = StatusActive
	g.Turn = 1
	g.updateIntel()
	g.updateScores()
	g.resetDeadline()
	return nil
}

func (p *Player) designByName(name string) *Design {
	for _, d := range p.Designs {
		if d.Name == name {
			return d
		}
	}
	return nil
}

func (p *Player) addDesign(name, hull string, slots ...string) *Design {
	p.NextDesign++
	d := &Design{ID: p.NextDesign, Name: name, Hull: hull, Slots: slots}
	p.Designs = append(p.Designs, d)
	return d
}

func (g *Game) seedDesigns(p *Player) {
	p.addDesign("Scout", "skiff", "ion", "optic")
	p.addDesign("Colony Ship", "settler", "ion", "colony")
	p.addDesign("Freighter", "hauler", "ion", "cargopod", "fueltank")
	p.addDesign("Picket", "corvette", "ion", "pulse", "pulse", "steel")
}

func (g *Game) resetDeadline() {
	if g.Settings.TurnHours > 0 {
		g.TurnDeadline = time.Now().Add(time.Duration(g.Settings.TurnHours) * time.Hour)
	} else {
		g.TurnDeadline = time.Time{}
	}
}
