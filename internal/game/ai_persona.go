package game

// aiPersona is the strategy an AI empire plays. Each race has its own,
// shaped by its traits, so computer opponents feel different to fight.
type aiPersona struct {
	ID          string
	Style       string // shown to players, e.g. "Warlord"
	Description string
	Race        string // the race that plays this style by default
	// Doctrine indexes aiDoctrines: 0 brawler, 1 sniper, 2 missileer.
	Doctrine int
	// Research priorities per field (higher is studied more) and the share
	// of resources spent on research.
	Research    [NumFields]float64
	ResearchPct int
	// Expansion.
	Scouts     int // scouts kept in the early game
	Colonizers int // colony ships in flight at once
	MinHab     int // worst habitability worth settling
	ColonyPop  int // population a world needs before it sends settlers
	// Industry.
	Miners      int
	Stations    int
	DefenseTurn int // first turn worlds build defenses
	DefenseRate int // defenses queued per turn per world
	// War.
	WarTurn     int     // first turn warships are built
	MaxWarQueue int     // warships a rich world queues at once
	MinFleet    int     // smallest strike force
	AttackRatio float64 // our strength / target strength needed to attack
	LightHulls  bool    // many cheap hulls rather than the heaviest
	Raider      bool    // hits soft, undefended worlds and avoids fair fights
	Defender    bool    // keeps the fleet home until it greatly outclasses a target
	Stealthy    bool    // prefers targets whose scanners won't see its fleets coming
}

// Research field order: Energy, Weapons, Propulsion, Construction,
// Electronics, Biotech. Keyed by style id.
var aiPersonas = map[string]*aiPersona{
	"balanced": {Race: "solari", Style: "Balanced", Description: "Expands steadily, keeps a solid fleet and attacks when it has the edge.",
		Doctrine: 0, Research: [NumFields]float64{1, 1.2, 0.9, 1.2, 0.8, 1}, ResearchPct: 30,
		Scouts: 3, Colonizers: 4, MinHab: 15, ColonyPop: 40000,
		Miners: 4, Stations: 3, DefenseTurn: 20, DefenseRate: 2,
		WarTurn: 12, MaxWarQueue: 2, MinFleet: 4, AttackRatio: 1.5},
	"expansionist": {Race: "thalassi", Style: "Expansionist", Description: "Settles everything it can reach, mines widely and defends it all with a missile fleet, fighting only when it must.",
		Doctrine: 2, Research: [NumFields]float64{0.9, 1.3, 1.1, 1.1, 0.8, 1.3}, ResearchPct: 30,
		Scouts: 4, Colonizers: 6, MinHab: 5, ColonyPop: 25000,
		Miners: 6, Stations: 5, DefenseTurn: 25, DefenseRate: 2,
		WarTurn: 25, MaxWarQueue: 2, MinFleet: 5, AttackRatio: 2},
	"swarm": {Race: "ossuan", Style: "Swarm", Description: "Breeds fast, floods the map with settlers and throws waves of light warships at its neighbours early.",
		Doctrine: 0, Research: [NumFields]float64{0.8, 1.4, 1, 1, 0.6, 1.3}, ResearchPct: 20,
		Scouts: 3, Colonizers: 5, MinHab: 10, ColonyPop: 20000,
		Miners: 2, Stations: 1, DefenseTurn: 40, DefenseRate: 1,
		WarTurn: 6, MaxWarQueue: 4, MinFleet: 6, AttackRatio: 1.1, LightHulls: true},
	"warlord": {Race: "vhorr", Style: "Warlord", Description: "Builds heavy brawlers from the start and goes looking for a fight.",
		Doctrine: 0, Research: [NumFields]float64{1, 1.5, 0.9, 1.4, 0.6, 0.7}, ResearchPct: 25,
		Scouts: 3, Colonizers: 4, MinHab: 15, ColonyPop: 40000,
		Miners: 3, Stations: 2, DefenseTurn: 25, DefenseRate: 2,
		WarTurn: 8, MaxWarQueue: 3, MinFleet: 4, AttackRatio: 1.25},
	"technocrat": {Race: "lyrran", Style: "Technocrat", Description: "Out-researches everyone behind strong planetary defenses, then strikes with superior ships.",
		Doctrine: 1, Research: [NumFields]float64{1.4, 1.1, 0.9, 1, 1.4, 0.9}, ResearchPct: 35,
		Scouts: 3, Colonizers: 4, MinHab: 10, ColonyPop: 30000,
		Miners: 3, Stations: 3, DefenseTurn: 12, DefenseRate: 3,
		WarTurn: 15, MaxWarQueue: 2, MinFleet: 6, AttackRatio: 2.5, Defender: true},
	"fortress": {Race: "durmak", Style: "Fortress", Description: "Digs in: heavy defenses, mining stations everywhere and a missile fleet that only moves when it is sure.",
		Doctrine: 2, Research: [NumFields]float64{1, 1, 0.8, 1.5, 0.9, 0.8}, ResearchPct: 30,
		Scouts: 2, Colonizers: 3, MinHab: 15, ColonyPop: 40000,
		Miners: 6, Stations: 6, DefenseTurn: 10, DefenseRate: 4,
		WarTurn: 18, MaxWarQueue: 2, MinFleet: 6, AttackRatio: 2, Defender: true},
	"raider": {Race: "nykesh", Style: "Raider", Description: "Scouts far and wide and strikes poorly defended worlds with fast missile ships, avoiding even fights.",
		Doctrine: 2, Research: [NumFields]float64{0.9, 1.6, 1.1, 0.9, 1, 0.8}, ResearchPct: 30,
		Scouts: 4, Colonizers: 5, MinHab: 15, ColonyPop: 30000,
		Miners: 3, Stations: 2, DefenseTurn: 30, DefenseRate: 1,
		WarTurn: 10, MaxWarQueue: 4, MinFleet: 4, AttackRatio: 2, Raider: true, LightHulls: true},
	"infiltrator": {Race: "umbrani", Style: "Infiltrator", Description: "Spreads quietly across the map, hides its cloaked fleets from enemy scanners and strikes worlds that never saw it coming.",
		Doctrine: 1, Research: [NumFields]float64{1.1, 1.5, 1, 1.2, 1.1, 0.9}, ResearchPct: 30,
		Scouts: 4, Colonizers: 6, MinHab: 10, ColonyPop: 25000,
		Miners: 3, Stations: 2, DefenseTurn: 25, DefenseRate: 2,
		WarTurn: 12, MaxWarQueue: 3, MinFleet: 4, AttackRatio: 1.6, Raider: true, Stealthy: true},
}

// raceStyles gives each race's default AI style.
var raceStyles = map[string]string{}

// AIStyleList is every AI style, in display order.
var AIStyleList []*aiPersona

func init() {
	for _, id := range []string{"balanced", "expansionist", "swarm", "warlord", "technocrat", "fortress", "raider", "infiltrator"} {
		per := aiPersonas[id]
		per.ID = id
		raceStyles[per.Race] = id
		AIStyleList = append(AIStyleList, per)
	}
}

// Choices for an AI slot besides a style id.
const (
	AIStyleDefault = ""       // the race's own style
	AIStyleRandom  = "random" // any style, picked at game start
)

// ValidAIStyle reports whether s is an accepted AI slot choice.
func ValidAIStyle(s string) bool {
	return s == AIStyleDefault || s == AIStyleRandom || aiPersonas[s] != nil
}

// aiPersonaFor returns the strategy an AI player follows: the style picked
// for it, or its race's own.
func aiPersonaFor(p *Player) *aiPersona {
	if a := aiPersonas[p.AIStyle]; a != nil {
		return a
	}
	if a := aiPersonas[raceStyles[CanonicalRaceID(p.Race.Archetype)]]; a != nil {
		return a
	}
	return aiPersonas["balanced"]
}
