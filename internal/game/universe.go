package game

import (
	"errors"
	"fmt"
	"math"
	"math/rand"
	"sort"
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
	return &Game{ID: id, Name: name, Status: StatusLobby, Settings: s, Winner: -1, CreatedAt: time.Now(), Version: CurrentVersion}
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
		Race: Race{Name: name, Archetype: a.ID, Ideal: a.Ideal, Tolerances: a.Tolerances, Tolerance: a.Tolerances[0], Growth: a.Growth,
			ResMult: a.ResourceMult, MineMult: a.MiningMult, SciMult: a.ResearchMult},
		ResearchPct: 25, Researching: FieldPropulsion, Intel: map[int]*PlanetIntel{},
		Unlocked: map[string]bool{}, ProjectProgress: map[string]int{},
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
	// Random styles use their own stream so they don't change the galaxy.
	styleRng := rand.New(rand.NewSource(g.Settings.Seed ^ 0x57e1e))
	for i := 0; i < g.Settings.NumAI && len(g.Players) < 8; i++ {
		// Prefer races nobody has picked yet.
		taken := map[string]bool{}
		for _, p := range g.Players {
			taken[p.Race.Archetype] = true
		}
		var free []string
		for _, a := range Archetypes {
			if !taken[a.ID] {
				free = append(free, a.ID)
			}
		}
		arch := Archetypes[rng.Intn(len(Archetypes))].ID
		if len(free) > 0 {
			arch = free[rng.Intn(len(free))]
		}
		p, err := g.AddPlayer(aiNames[i%len(aiNames)], arch, "", true)
		if err != nil {
			return err
		}
		choice := AIStyleDefault
		if i < len(g.Settings.AIStyles) {
			choice = g.Settings.AIStyles[i]
		}
		switch {
		case choice == AIStyleRandom:
			p.AIStyle = AIStyleList[styleRng.Intn(len(AIStyleList))].ID
		case aiPersonas[choice] != nil:
			p.AIStyle = choice
		default:
			p.AIStyle = raceStyles[CanonicalRaceID(arch)]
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
		scout := pl.roleDesign("Scout")
		colony := pl.roleDesign("Colony Ship")
		for k := 0; k < 2; k++ {
			f := g.newFleet(pl.ID, fmt.Sprintf("%s #%d", scout.Name, k+1), hw.X, hw.Y)
			f.Stacks = []Stack{{DesignID: scout.ID, Count: 1}}
			f.Fuel = float64(g.FleetStats(f).FuelCap)
		}
		f := g.newFleet(pl.ID, colony.Name+" #1", hw.X, hw.Y)
		f.Stacks = []Stack{{DesignID: colony.ID, Count: 1}}
		f.Cargo.Colonists = colony.Stats().Cargo
		f.Fuel = float64(g.FleetStats(f).FuelCap)
		hw.Pop -= f.Cargo.Colonists * 100
		pl.Message(fmt.Sprintf("Welcome, %s! Your homeworld %s awaits your orders.", pl.Name, hw.Name))
	}
	g.seedNearbyWorlds(rng)
	g.placeAsteroids(rng, numPlanets/5, minSep*0.6, used)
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
	a := ArchetypeByID(p.Race.Archetype)
	std := func(name, hull string, slots ...string) {
		if a != nil && a.Replaces == name {
			return // the race's signature design does this job better
		}
		p.addDesign(name, hull, slots...)
	}
	std("Scout", "skiff", "ion", "optic")
	std("Colony Ship", "settler", "ion", "colony")
	std("Freighter", "hauler", "ion", "cargopod", "fueltank")
	std("Tanker", "tanker", "ion", "fueltank", "fueltank")
	std("Miner", "miningbarge", "ion", "mininglaser", "mininglaser", "cargopod")
	std("Mining Outpost", "outpost", "", "drillrig", "mininglaser")
	std("Picket", "corvette", "ion", "pulse", "pulse", "steel")
	if a != nil && a.SigName != "" {
		p.addDesign(a.SigName, a.SigHull, a.SigSlots...)
	}
}

// roleDesign finds the design filling a standard role ("Scout", "Colony
// Ship", ...): the standard design, or the race's signature design where it
// replaces it.
func (p *Player) roleDesign(name string) *Design {
	if d := p.designByName(name); d != nil {
		return d
	}
	if a := ArchetypeByID(p.Race.Archetype); a != nil && a.Replaces == name {
		return p.designByName(a.SigName)
	}
	return nil
}

func (g *Game) resetDeadline() {
	if g.Settings.TurnHours > 0 {
		g.TurnDeadline = time.Now().Add(time.Duration(g.Settings.TurnHours) * time.Hour)
	} else {
		g.TurnDeadline = time.Time{}
	}
}

// seedNearbyWorlds makes sure each empire has at least two livable worlds
// close to home, so specialist races are not crippled by an unlucky map.
func (g *Game) seedNearbyWorlds(rng *rand.Rand) {
	reserved := map[int]bool{}
	for _, p := range g.Players {
		var hw *Planet
		for _, pl := range g.Planets {
			if pl.Owner == p.ID {
				hw = pl
			}
		}
		if hw == nil {
			continue
		}
		var near []*Planet
		for _, pl := range g.Planets {
			if pl.Owner < 0 && !reserved[pl.ID] {
				near = append(near, pl)
			}
		}
		sort.Slice(near, func(i, j int) bool {
			return dist(hw.X, hw.Y, near[i].X, near[i].Y) < dist(hw.X, hw.Y, near[j].X, near[j].Y)
		})
		need := 2
		for _, pl := range near[:min(5, len(near))] {
			if p.Habitability(pl.Env) > 0 {
				need--
				reserved[pl.ID] = true
			}
		}
		for _, pl := range near[:min(5, len(near))] {
			if need <= 0 {
				break
			}
			if reserved[pl.ID] {
				continue
			}
			tol := p.EffectiveTolerance()
			for e := 0; e < NumEnv; e++ {
				spread := max(1, tol[e]*6/10)
				v := p.Race.Ideal[e] + rng.Intn(2*spread+1) - spread
				pl.Env[e] = min(100, max(0, v))
			}
			reserved[pl.ID] = true
			need--
		}
	}
}

// placeAsteroids scatters mineral-rich asteroid fields between the planets.
func (g *Game) placeAsteroids(rng *rand.Rand, n int, sep float64, used map[string]bool) {
	n = max(n, 3)
	kinds := []string{"Belt", "Field", "Cluster", "Drift"}
	for tries := 0; n > 0 && tries < 5000; tries++ {
		x := 10 + rng.Float64()*(g.Width-20)
		y := 10 + rng.Float64()*(g.Height-20)
		ok := true
		for _, p := range g.Planets {
			if dist(x, y, p.X, p.Y) < sep {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		name := namePrefixes[rng.Intn(len(namePrefixes))] + nameSuffixes[rng.Intn(len(nameSuffixes))] + " " + kinds[rng.Intn(len(kinds))]
		if used[name] {
			continue
		}
		used[name] = true
		a := &Planet{ID: len(g.Planets), Name: name, X: math.Round(x*10) / 10, Y: math.Round(y*10) / 10, Owner: -1, Asteroid: true}
		for i := 0; i < NumEnv; i++ {
			a.Env[i] = rng.Intn(101)
		}
		// Rich in one mineral, decent in the others.
		rich := rng.Intn(NumMinerals)
		for i := 0; i < NumMinerals; i++ {
			a.Conc[i] = 30 + rng.Intn(50)
			if i == rich {
				a.Conc[i] = 90 + rng.Intn(60)
			}
		}
		g.Planets = append(g.Planets, a)
		n--
	}
}

// addMissingAsteroids gives games started before asteroid fields existed their
// share of them, along with the starting Miner design.
func (g *Game) addMissingAsteroids() bool {
	if g.Status != StatusActive || len(g.Planets) == 0 {
		return false
	}
	for _, pl := range g.Planets {
		if pl.Asteroid {
			return false
		}
	}
	used := map[string]bool{}
	for _, pl := range g.Planets {
		used[pl.Name] = true
	}
	n := len(g.Planets)
	sep := 0.6 * 0.55 * math.Sqrt(g.Width*g.Height/float64(n))
	// Deterministic, so the result is the same however often the save loads.
	rng := rand.New(rand.NewSource(g.Settings.Seed ^ 0x5a17e401d))
	before := len(g.Planets)
	g.placeAsteroids(rng, n/5, sep, used)
	added := len(g.Planets) - before
	if added == 0 {
		return false
	}
	for _, p := range g.Players {
		if p.designByName("Miner") == nil && !p.IsAI {
			p.addDesign("Miner", "miningbarge", "ion", "mininglaser", "mininglaser", "cargopod")
		}
		if !p.Eliminated {
			p.Message(fmt.Sprintf("Astronomers have charted %d asteroid fields. Mining ships can harvest them for minerals: see the new Miner design.", added))
		}
	}
	return true
}
