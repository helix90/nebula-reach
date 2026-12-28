# Nebula Reach

A web-based, turn-based multiplayer space strategy game in the classic 4X tradition
(explore, expand, exploit, exterminate). It is written in Go with a no-build-step
JavaScript client, and it runs on Fly.io.

## Gameplay

- **Simultaneous turns.** Everyone gives orders, then submits. The turn is generated
  once every human has submitted, or when the host forces it, or when an optional
  turn deadline passes.
- **Races.** Pick one of eight races from a dropdown. Each has fixed homeworld
  conditions (temperature / gravity / radiation) with its own tolerance on each
  axis, a trait, and one **unique technology** no other race can build:

  | Race | Trait | Unique technology |
  |------|-------|-------------------|
  | Solari | Balanced: +5% resources, +5% research | Harmonic Ward: a strong early shield |
  | Thalassi | Adaptive: wide habitable range, slightly slower growth | Tidecaller Hold: a 90 kT cargo pod |
  | Ossuan Brood | Prolific: fast growth, narrow range | Brood Chamber: a colony module carrying 50 kT |
  | Vhorr | Industrious: +25% resources, slightly slower growth | Forge Hammer: a heavy early weapon |
  | Lyrran | Scholarly: +60% research | Lattice Eye: a 90 ly scanner |
  | Durmak | Excavators: +40% mining, and their mining wears deposits down half as fast | Bedrock Plating: heavy early armor |
  | Ny'kesh | Nomads | Void Skimmer: a fast early engine |
  | Umbrani | Shrouded: +20% stealth on every ship, +20% research | Veil Mantle: a 45% cloak from turn one |

  Most races have a base population growth rate of 7%. The Thalassi and Vhorr
  grow at 6.5%, and the Ossuan Brood at 8%. The traits were balanced with
  simulated AI games: on otherwise identical empires, no trait averages better
  than about 2.1 or worse than about 2.9 for its place among four.

  Every empire starts with a signature ship design that uses its unique part, and is
  guaranteed two livable worlds near home. Where the signature design is a straight
  upgrade of a standard one, it replaces it: the Ossuan Brood Ship replaces the Colony
  Ship (so the Brood start with a 50 kT colony ship), the Thalassi Tide Freighter the
  Freighter, and the Lyrran Watcher and Ny'kesh Skimmer Scout the Scout (both start
  with two of them). Warship signatures sit beside the standard Picket. Biotech research widens every race's range.
- **Planets.** Colonists work factories (resources) and mines (three minerals:
  Ferrite, Silicor, Xenite). Each planet has a production queue: mines, factories,
  defenses, terraforming and ships. "Auto" items keep building up to the useful limit.
  Population grows 5.5–9.5% a turn depending on race, slowing as a world fills up, so
  a homeworld takes about 75 turns to reach its million.
  Mines wear a planet's mineral concentrations down over time, but a homeworld has
  core deposits: its concentrations never fall below 30, so home mining slows but
  never stops.
- **Branching tech tree.** Six fields (Energy, Weapons, Propulsion, Construction,
  Electronics, Biotech) raise levels that open new parts. A level costs 60 × (level+1)^2.5
  research (level 1 costs 60, level 10 costs about 19,000), so reaching level 10
  across the board is a late-game goal, well past turn 150. Branch projects cost 1.5 times a level. Parts below a fork must be
  developed as a research **project**, so you choose a path. The Research tab lists
  everything you can research right now under **Ready to research**, with a cost,
  a rough turn count and a ⌕ button that finds it in the tree. The tree has a
  section per category showing how much is researched and how many parts are
  ready; sections fold away, branches you have finished fold into one line, and a
  search box finds any part. For example:

  ```
  Pulse Laser ─┬─ Heavy Laser ── Plasma Cannon ── Nova Projector     (short range, hard hitting)
               └─ Beam Laser ── Particle Lance ── Graviton Spear     (long range)
  Seeker Missile ─┬─ Swarm Rack ───┬─ Hellfire Torpedo               (accurate / heavy)
                  └─ Siege Torpedo ┘
  Steel ─┬─ Ceramite ── Nanoweave ─┬─ Neutronic Shell                (light / heavy armor)
         └─ Reactive ── Bastion ───┘
  Deflector ─┬─ Barrier ── Phase ─┬─ Aegis Lattice                   (strong / regenerating shields)
             └─ Reflex ── Flux ───┘
  Ion ─┬─ Fusion ── Antimatter ─┬─ Tachyon ── Fold                   (warp speed / battle agility)
       ├─ Vector Thrusters ─────┴─ Gimbal Drive
       └─ Ion Ramscoop ── Fusion ── Antimatter ── Tachyon ── Fold Ramscoop   (no fuel, one warp slower)
  Colony Module ─┬─ Cryo Berth ── Ark Habitat ──┬─ Worldseed Vault   (more settlers per ship)
                 └─ Pioneer Habitat ── Gaia Seeder ┘                  (lands factories/mines, terraforms)
  Gene Tailoring ─┬─ Rapid Gestation ── Hive Nurseries ─┬─ Panspecies Genome   (population growth)
                  └─ Adaptive Physiology ───────────────┘                      (habitable range)
  ```
- **Biotech.** Each level widens your habitable range by 1 on every axis. Its parts are
  bigger **colony modules** (Cryo Berth 60 kT of colonists, Ark Habitat 140, Worldseed
  Vault 300), **habitats** that land a new colony with ready-built factories and mines
  (Pioneer Habitat 6 each, Gaia Seeder 12 plus terraforming 8 points toward your ideal
  on each axis, Worldseed Vault 10), and **genetics**: empire-wide upgrades researched
  once and never fitted to ships: Gene Tailoring +15% growth, Rapid Gestation +20%,
  Hive Nurseries +30%, Adaptive Physiology ±4 habitable range, Panspecies Genome +10%
  growth and ±6 range. Growth bonuses add up and multiply the race's own rate.
- **Bio-weapons** (Biotech, fit weapon or general slots): Spore Canister (level 5,
  blight 1), Mycoblight Dispenser (9, blight 2) and Gene Plague Projector (13, blight 4).
  Each turn a fleet carrying them sits over an enemy colony, every point of blight moves
  the world one step away from its owner's ideal environment, on the axis that hurts
  most; planetary defenses halve it. The world's habitability and population cap fall
  for good, until the owner terraforms it back (25 resources a point). A ship
  carrying only bio-weapons is unarmed, so escort it. Warlord and Raider AIs fit one to their warships, and
  every AI terraforms blighted worlds.
- **Ship design.** Fill hull slots with engines, weapons, shields, armor, scanners,
  targeting computers, fuel cells, cargo pods and colony modules. The designer shows
  range, battle speed, shield regeneration and targeting. Slots are grouped by type,
  each with a **Set all** picker, and part lists are sorted best first. **Quick fill**
  buttons (Warship, Gunship, Armored, Freighter, Clear) fill a hull in one click,
  switching hulls keeps the parts you chose, and unnamed designs are named
  "<Hull> Mk N". **Upgrade** on an older design loads it into the designer with the
  best parts you now have (same weapon class and fuel type) under a new mark.
  Every part in the slot lists shows its mass and battle-speed cost (mass ÷ engines
  ÷ 250); engines show the battle speed the ship would have with them. The stats box
  breaks mass into hull and parts and explains the battle speed. Mass also sets fuel
  use: 0.5 mg per light-year per 100 kT at the efficient warp, times the engine's
  fuel rating, rising steeply above it.
- **Fleets.** Waypoints with per-leg warp speed (distance per turn = warp²) and tasks
  (colonize, unload/invade, load minerals or colonists, mine/collect, build station). Fleets can split, merge and
  transfer cargo.
  **Scrap fleet** (fleet panel) breaks up outdated ships for minerals while they orbit one of
  your worlds: 50% of their mineral cost, or 75% at a station of yours with a dock or repair
  bay (the salvage goes into its storage). Battle damage scraps for less, cargo is unloaded,
  and you can't scrap with armed enemies in orbit. Split off the ships to scrap first. The AI
  scraps warships its current design far outclasses when it's at peace and short of minerals.
  **Refit** (fleet panel) upgrades ships in orbit of one of your worlds or at one of your
  orbital docks: pick another of your designs on the same hull, pay minerals for the new parts
  only (from the world's surface, or the dock's storage at a world that isn't yours), and the
  fleet holds position for 3 turns. Work pauses while an armed enemy is in orbit, the refit is
  abandoned if you lose the world or dock, and Cancel refunds the minerals. Split off ships to
  refit only some of them. The AI refits idle older warships to its current design when it
  isn't under threat. Fleets of one empire at the same spot share one map marker with a
  count; click it to list them, pick one, or (for your own) merge them all into the largest. Count badges never touch
  each other, and a marker that would cover a planet name is nudged aside, with a thin
  line back to the fleet's real position. Tick **↻ Repeat orders** to send a fleet round its waypoints again
  and again. In a repeating route, a Mine waypoint means "mine until the hold is full,
  then carry on", so *asteroid (Mine) → home (Unload) + Repeat* is a complete mining
  run.
- **Fleets tab.** Every fleet you own in one sortable list. Each row shows:
  - a role icon (warships, colony, mining, stations, tankers, cargo, scouts);
  - its ships and damage per round;
  - where it is and what it is doing (holding, moving with turns to arrive,
    intercepting, mining);
  - its fuel, with low fuel highlighted.

  You can filter by role, by orders (holding, moving, intercepting, mining, low
  fuel) and by search text that matches names, places and designs. Tick fleets to
  send them all to a planet, clear their orders, or merge them when they share a
  spot. **Ships by design** counts your ships per design; click a design to list
  the fleets carrying it. Clicking a fleet selects it and centres the map on it.
  The Empire tab keeps only a one-line summary with a link here.
- **Intercepting fleets.** A waypoint can be another fleet. With one of your fleets
  selected, Shift+click an enemy fleet, or pick a chaser under **🎯 Intercept** on the
  enemy fleet's panel. Contacts in detection range count too. Chasers move after
  everyone else:
  - If a chaser can reach a point on its target's path during the turn, it catches
    the target there. Both stop and fight, even in deep space, and the target's
    owner is told it was intercepted.
  - Otherwise the chaser steers for where the target is heading, judged from its
    last move.
  - The chase lasts until the target is destroyed or disbanded. If the target
    leaves detection range, the chaser heads for its last known position.
- **Load tasks.**
  - **Load minerals** fills the hold at one of your worlds, or from your station's
    storage at a remote site. It takes all minerals, or just Ferrite, Silicor or
    Xenite.
  - **Load colonists** takes colonists aboard but always leaves at least 5,000
    people behind.
  - Combined with Unload and Repeat, they make automatic supply runs between your
    worlds, e.g. *home (Load Silicor) → colony (Unload) + Repeat*.
- **Fuel.** Every hull carries a fuel tank, and Fuel Cells / Deep Tanks add more.
  - Ships burn fuel in proportion to their mass and any cargo they haul. Burn rises
    sharply above an engine's efficient warp.
  - Better drives burn less: Fold Drives use half the fuel of Ion Drives, and Vector
    Thrusters use more.
  - Fleets refuel fully at your own planets and orbital docks, and a quarter of
    their tank each turn at any other station of yours (not while an armed enemy is
    in orbit or another empire holds the world). A fleet that runs low slows down,
    and an empty one drifts at warp 1.
  - The fleet panel shows the fuel each leg needs and flags legs it can't afford,
    counting a full tank at your worlds and docks and a top-up at your other stations
    on the way (a fleet ends a turn at every waypoint).
    The designer shows each design's burn rate and range.
- **Fuel tankers.** The Fuel Tanker hull (500 mg tank plus two general slots) and
  the Fuel Transfer Boom part (Propulsion 2, fits any hull) can refuel other fleets.
  - Every empire starts with a Tanker design.
  - At the end of each turn, a tanker tops up your other fleets at the same
    location. It keeps enough fuel to get back to your nearest planet, and sends a
    message when that reserve stops it from helping.
  - **To meet a fleet in space**, open the fleet that needs fuel and use **Send a
    tanker**, or select the tanker and Shift+click (or add a waypoint on) your other
    fleet on the map. The tanker follows that fleet, even while it drifts, and the
    order ends when they meet; it refuels the fleet at the end of that turn.
  - The ⛽ Refuel / Take fuel buttons move fuel by hand, including the tanker's
    reserve.
  - Send a tanker along with a fleet on the same waypoints, or merge it in, to
    extend the fleet's range. A ramscoop tanker spends none of its load on travel.
- **Mining ships.** Asteroid fields are scattered between the stars. They can't be
  colonized, but they are rich in minerals. Ships with mining parts harvest asteroids
  and unclaimed worlds:
  - Parts: Mining Laser → Strip Miner → Deep Core Drill → Gravitic Harvester
    (Construction 0 / 4 / 8 / 13). They go on the Mining Barge hull or any other hull.
  - Every empire starts with a Miner design.
  - Use the **Mine** waypoint task, or **⛏ Mine here** on the planet panel. Each turn
    the fleet extracts its mining rate × concentration of each mineral, picking up
    loose surface minerals first. Racial mining bonuses apply.
  - When the hold is full, the fleet hauls the load to your nearest world, unloads it,
    and flies back to carry on. New orders end the run.
  - Mining wears down a body's concentration, and asteroids wear out four times as
    fast as planets. Homeworlds never drop below 30.
  - The AI builds miners and works the richest sites within its reach.
  - Games started before asteroid fields existed get them automatically the next
    time the server loads them. Players also get the Miner design and a notice.
- **Space stations.** Stations are designs like ships, built on engineless station
  hulls with their own station-only parts. One station may orbit each planet or
  asteroid field.
  - **Hulls** (in their own group in the Designer):

    | Hull | Construction | Slots | Armor | Upkeep |
    |---|---|---|---|---|
    | Orbital Outpost | 0 | 1 weapon, 2 general | 150 | 1 |
    | Defense Platform | 4 | 3 weapon, 3 general | 600 | 2 |
    | Starbase | 9 | 6 weapon, 5 general | 2000 | 4 |
    | Citadel | 15 | 10 weapon, 8 general | 5500 | 8 |

    Upkeep is resources a turn, taken from research once the station is deployed.
    Stations can't carry engines, cloaks, colony modules or bio-weapons.
  - **Station-only parts** (marked 🛰): Orbital Battery (Weapons 1, 26 damage, range
    5) → Heavy Battery (Weapons 7, 65, range 6); Fortress Plating (Construction 2,
    250 armor) → Citadel Plating (Construction 10, 700); Shield Projector (Energy 3,
    150 shields) → Bulwark Projector (Energy 10, 450); Deep Space Array (Electronics 2,
    150 ly) → Tachyon Net (Electronics 10, 300 ly, +15% targeting); Drill Rig (mines
    10); Ore Silo (200 kT storage, Construction 1); Dock Module (Construction 5);
    Repair Bay (Construction 3, repairs 50% a turn) → Nanite Drydock (Construction 9,
    100%).
    Ordinary ship weapons, armor, shields, scanners and mining parts fit too.
  - **Building and deploying.** A station design is built packed at a planet like any
    ship, or at a dock. A packed station is towed at warp 4, burns no fuel, and can't
    fire or raise shields until it is deployed, so escort it. Give it the **Build
    station** waypoint task (or click **🛰 Deploy station** on the planet panel) at an
    asteroid, an unclaimed world or one of your own planets. Armed enemy warships or
    an armed enemy station in orbit block deployment, like colonizing.
  - **What a station does**, from its parts:
    - its mining parts dig at twice their rate on a ship, wearing the body down like
      other mining. At your own worlds the output goes straight onto the surface;
      elsewhere it fills the station's storage (300 kT plus twice its cargo space).
      Collect it with any fleet that has a hold, using the **Mine / collect** task;
    - a Dock Module makes it an orbital dock (below);
    - it is a scanner outpost (30 ly or its best scanner);
    - it fights in every battle at its planet. It never moves, sits beside the planet
      with its owner's defenses and ships, and an armed station holds the orbit
      against enemy colony and station ships. Battle damage carries over; crews
      repair a tenth of its armor each turn no armed enemy is in orbit (its repair
      bay's rate, if it has a faster one). Destroyed
      stations are gone for good, and battle reports list them.
  - **Refits.** The station's panel lists every other station design you own. A refit
    rebuilds the station to that design: you pay minerals for the new parts only,
    plus the new hull less half the old one when the hull changes. It takes 3 turns
    (5 for a new hull) and is paid from the station's storage, or the planet's
    surface at your own worlds. A refit under way survives deleting the design.
    To pay for a refit away from your worlds, send a freighter with the **Unload**
    task: at any station of yours (dock or not) the minerals go into its storage.
    Whatever doesn't fit stays aboard. Fleets on **Mine / collect** at that station
    empty its storage first, so take them off while you stock it up.
  - The Empire tab lists your stations with their design and total upkeep.
  - **Older games.** Stations built from the old Mining Station and Orbital Dock kits
    are converted when the server loads the game: they keep their mining, storage
    and armor, get the nearest station design (outpost or platform) for refits, and
    any old drill or storage upgrade in progress is finished. Kit ships already built
    can still deploy, but kits can't go in new designs. Every player gets a Mining
    Outpost design and a notice.
  - **The AI** keeps two station designs current: an **AI Outpost** (a battery, a
    Drill Rig and its best mining part) that it deploys at rich mining sites and
    sends miners to collect from, and an **AI Dock** platform (three batteries, a Dock
    Module, a drill and a repair bay once it has one, armor before that). It refits its stations whenever those designs improve
    and it can pay.
- **Orbital docks.** A station with a Dock Module (Construction 5) is an orbital dock.
  Docks show as a diamond on the map. A dock:
  - refuels your fleets there each turn, just like your own worlds;
  - builds ships, including packed stations, from its own **Dock queue** (ships only),
    paying up to 40 resources a turn out of your research budget and minerals from its
    storage. Unload minerals there to fill it, or give it drills so it mines its own.
    At your own world it uses the planet's surface instead. New ships start at the
    dock with full tanks;
  - shuts down while an armed enemy fleet is in orbit or another empire holds the
    world.

  The AI builds one forward dock once it is at war and the nearest enemy world is
  90 ly or more from its own worlds. It picks an unclaimed asteroid field or world close
  to that enemy but within 120 ly of its own worlds, preferring rich mining sites, since
  its dock carries a drill. Its fleets treat the dock as a base for fuel range and
  retreats, the dock builds warships whenever its storage can pay for one, and those
  ships gather there until there are enough to attack.
- **Ramscoops.** A separate engine line at Propulsion 1, 4, 7, 11 and 16 burns no
  fuel at all, but each is one warp slower than the fueled drive of its tier. Ramscoop
  escorts add nothing to their fleet's fuel bill.
- **Fog of war.** Planet details and enemy fleets are only visible inside scanner range.
  Foreign fleets in transit point the way they moved last turn, with a dashed line as
  far as they travel in a turn. Their panel gives the heading, rough warp and the first
  world in their path ("Heading northeast at about warp 6 · toward Vexeth (2 turns at
  this speed)"). Their actual orders stay hidden, so a fleet can still change course.
  Scanners work at two levels. Inside scanner range you see everything: ship classes,
  counts and mass. Out to twice that range (the dashed outer ring) fleets are only
  **contacts**: drawn as hollow markers with their owner, a rough size ("5–9 ships")
  and heading, but no ship details. Planets and stations still need a full scan.
  A fleet you have scanned stays identified while it remains detected: its panel
  shows its ships as last scanned (with the turn), and flags it if its rough size
  has changed since. Once it slips out of detection, it is forgotten.
  AI empires know what you would: fleets they scan, plus tracked contacts at their
  strength as last scanned. Contacts they never scanned stay unknown to them.
- **Stealth.** Cloaks (Electronics) shrink enemy scanner ranges against a ship. Every
  scanner sees and detects a cloaked ship only at a fraction of its usual range:
  - Cloaks: Shadow Weave 35% (Electronics 4), then the Phase Cloak 55% (9) and Void
    Shroud 75% (14) projects.
  - The Umbrani add 20% to every ship they build, and their Veil Mantle is a 45% cloak
    from the start.
  - Cloaks don't stack, and stealth is capped at 85%.
  - A fleet is only as stealthy as its least stealthy ship, so a cloaked escort can't
    hide an uncloaked freighter.
  - The viewer's Electronics cuts through 2 points of stealth per level. A 55% cloak
    means little against Electronics 20.

  Hidden fleets don't show on the map, can't be targeted for interception and trigger
  no warnings. Your fleet panel and the ship designer show each fleet's and design's
  stealth, and the Fleets tab marks stealthy fleets with 👻.

  **Ambush.** An armed cloaked fleet that none of the other empires in a battle could
  detect at the start of the turn gets a free opening round. Unseen, it closes to its
  weapon range and fires before anyone else moves or shoots. The 16 normal rounds
  follow. Battle reports and replays mark the ambush. A fleet that was spotted,
  even only as a contact, fights normally.
- **Tactical combat.** Battles are fought on a 2D battlefield over up to 16 rounds.
  Sides start about 10 units apart and close at their battle speed, which comes from
  their engines and is reduced by mass. Every weapon has a range:
  - **Beams** lose up to 30% damage at long range.
  - **Missiles** can miss, but half their damage bypasses shields.
  - **Kinetics** are steady.

  **Defenders fight under their guns.** Ships defending a world with batteries, or
  alongside one of their own stations, hold where both what they shoot at and
  whatever can shoot back are inside the batteries' (or station's) range, so the
  heavier guns join every exchange. They break out to fight freely when the
  batteries fall, when an attacker outranges the batteries (holding would only let
  it shell them), when only unarmed ships are left to run down, or when they are
  outranged by a slower attacker they can catch. In simulated defenses this helps
  most early on, when batteries are short-ranged.

  Weapon stats were balanced with simulated fights between equal-cost fleets of
  the weapons available at the same tech level, with and without shields. No
  weapon wins every matchup decisively: the leader at each tier (Seeker or Rail
  Driver early, Siege Torpedo or Plasma mid-game, Mass Driver, Siege or Hellfire
  late) is challenged by at least one other weapon.
  Armor and shields were balanced the same way: at each tech level, heavy and
  light armor, big shield pools and regenerating shields all trade within a few
  points of each other. Heavy armor is cheap but slows ships down; light armor
  costs more and keeps them fast. Pool shields (Barrier, Phase) soak a big first
  volley; regenerating ones (Reflex, Flux) win long fights.
  Engines trade battle speed against travel: Vector Thrusters (and later the
  Gimbal Drive) win fights, Fusion, Antimatter and Tachyon drives cross the map
  faster and further on a tank, and ramscoops never need fuel but cost the most
  for what they do in battle. Battle speed has diminishing returns: past about
  2.5, extra speed adds little.
  Warship hulls were checked the same way, fitted alike and fought at equal cost:
  each new hull (Destroyer at Construction 3, Cruiser at 7, Battleship at 12,
  Dreadnought at 17) leads modestly when it arrives, while the hull before it
  stays a reasonable, cheaper choice.

  Shields are a pool shared by the whole stack, and some shields regenerate each
  round. Ships that outrange their enemy keep their distance and fire from beyond its
  reach, while chasers lead their targets. Backing away while firing is slow (half
  speed), and the battlefield has an edge that ships backing away can't cross, so
  equally fast pursuers do catch kiting ships. Pursuers may cross it to run down
  fleeing ships.
  - Planetary defense batteries outrange every ship weapon (range 6 + Weapons
    level / 4). Attackers must come within reach and take their fire before they
    can bombard. Unarmed ships flee, and escape once they are 15 units from every
    armed enemy: faster warships run them down, equally fast ones can't close the gap
    (the ships survive if the battle runs out of rounds), and slower ones lose them. Armed
  ships over an undefended enemy world bombard it, and colonists unloaded onto an
  enemy world fight for control.
  - **Blockades.** Armed warships of another empire left in orbit after the battle
    blockade a world. Ships that escaped the battle can't colonize it, build a
    station there or land troops on it. Your order waits, with a message each turn,
    and goes ahead once the orbit is clear. AIs pick another target instead, and
    don't send settlers to worlds they can see are blockaded.
  - **Damage and repairs.** In battle, half of the armor damage a stack takes
    wears down every ship in it; the rest hits the lead ship, and ships are lost as
    each one's remaining armor runs out. Survivors keep their wear, and the lead
    ship its extra damage, into the next battle. The fleet panel shows it per stack,
    the battle report totals it, and the Fleets tab marks damaged fleets with 🔧 and
    can filter for them. Each turn, every ship repairs 20% of its armor at your own
    worlds and working docks, and 50% or 100% at a station with a Repair Bay or
    Nanite Drydock: wear first, then the lead ship. There are no repairs in deep
    space or while an armed enemy is in orbit. Split-off ships keep their wear but
    leave the damaged lead ship behind; merging averages the wear and adds the lead
    damage together, up to one ship's armor.
    AI fleets that have lost more than 30% of their armor go home (or to a forward
    dock) and wait there until repaired before taking on new missions.
- **Battle replays.** Every battle you take part in can be replayed from the
  **⚔ battles** button in the top bar or the **▶ Replay** button on its report.
  The replay animates movement and fire round by round:
  - Weapon fire is drawn by type, with damage and kill numbers.
  - Planetary defenses are circles and stations are squares; neither moves.
  - Weapon ranges and shield levels are shown on each unit, beside a roster of forces.
  - Controls: play/pause, step, scrub, and speed. Keys: space, ← / →, Esc.

  Enemy designs appear only by their hull type.
- **AI opponents** that explore, colonize, research, design ships and attack. When
  creating a game the host picks a style for each AI slot (or uses **Set all**):
  **Race default** (each race plays its own style, listed below), **Random** (picked
  when the game starts) or any specific style. AI races are still assigned at start,
  so a Warlord-style AI may turn out to be Lyrran. Each AI's style is shown in the
  Scores tab. The styles, and the race that plays each by default:

  | Race | Style | How it plays |
  |---|---|---|
  | Solari | Balanced | Steady expansion, solid brawler fleet, attacks with a clear edge |
  | Thalassi | Expansionist | Settles even marginal worlds, mines widely, guards it all with a missile fleet and fights only when it must |
  | Ossuan Brood | Swarm | Floods the map with settlers, early waves of light warships, few defenses |
  | Vhorr | Warlord | Heavy brawlers from the start, attacks with the smallest margin |
  | Lyrran | Technocrat | Heavy research behind strong defenses, strikes late with better ships |
  | Durmak | Fortress | Fortified worlds, mining stations everywhere, a cautious missile fleet |
  | Ny'kesh | Raider | Wide scouting, fast missile ships that hit poorly defended worlds; fits a cloak when it has one |
  | Umbrani | Infiltrator | Wide quiet expansion, cloaked warships; prefers targets whose scanners give less than a turn or two of warning |

  The styles were tuned in simulated eight-race games: over 80 games of 200 turns,
  every race playing its own style averages between about 3.5th and 4.9th of eight.

  Every AI weighs its fleet against the batteries and visible fleets at each target
  before attacking, prefers rich and nearby targets, and calls off an attack if the
  target turns out stronger. It sends its fleet to defend threatened worlds, rushes
  defenses and warships there, cuts research while under attack, retreats when
  outgunned, and settles worlds its warships have emptied. The AI also plans
  around fuel:
  - Scouts only explore worlds they can get back from, and colony ships only target
    worlds they can reach.
  - Attack fleets bring a tanker when their target is out of round-trip range.
  - Attack fleets set out with 10% spare fuel for the round trip, and turn back
    while home is still in reach if the trip stops fitting their tanks (the world
    they meant to return to or defend fell, or the trip ran long).
  - Fleets that run low on fuel turn for the nearest friendly world, drifting if
    they must, and a tanker flies out to meet them on the way, then returns home to
    refill.
  - Warships out of range of the capital use the nearest colony as a base.
- **Turn reports.** The Messages tab links every planet, station, fleet and deep-space
  location a message mentions: click one to select it and centre the map on it.
  Enemy fleets are known by a unique designation such as "Vorr Collective fleet #12",
  used on the map and in battle, bombardment, invasion and station reports.
  When an armed enemy fleet comes within 80 ly of one of your worlds you get an
  **Enemy sighted** warning (once per approach). An armed fleet picked up as a
  contact within 160 ly gives an earlier **Contact** warning with its owner, rough
  size and heading. Battle reports also have a Replay
  button. Each report gives the damage you dealt (and how much enemy shields absorbed)
  and the damage you took, so a battle with no kills still shows whether your guns
  hit. If any of your armed ships never fired, the report says why. For example:
  "outranged and outpaced: their Corvette (speed 2.75, range 5) kept away from ours
  (speed 1.25, range 1)". It can also blame planetary batteries that outrange
  attackers.
  A colony that starts to shrink gets a ⚠ warning once: either it holds more people
  than its world now supports (with the expected loss per turn), or the world is no
  longer livable at all (with how many turns until it dies out). It warns again only
  after the colony has recovered.
  Each turn a world terraforms, its report names the axes that moved, the habitability
  change and, after a bio-weapon attack, how much of the damage is repaired ("8 of 10
  points"). When a world is as close to your ideal as it can get, a last message says
  terraforming there is complete.
- **Victory:** be the last empire standing.

## Running locally

```bash
go run .
```

Then open http://localhost:8080. Games are saved as JSON files in `./data`
(override with `DATA_DIR`). `PORT` sets the listen port.

```bash
go test ./...
```

## Deploying to Fly.io

1. Install `flyctl` and log in: `fly auth login`
2. Pick a unique app name in `fly.toml` (`app = "..."`), then create the app and its
   save-game volume:

   ```bash
   fly apps create <your-app-name>
   fly volumes create nebula_data --size 1 --region ord
   fly deploy
   ```

3. Optional continuous deployment: create a token with `fly tokens create deploy`
   and add it as the `FLY_API_TOKEN` secret in the GitHub repository. Every push to
   `main` will then run the tests and deploy.

The app runs on a single machine with a persistent volume. It stops when idle and
starts on the next request. Turn deadlines are checked while the machine is running.

## Layout

| Path | Purpose |
|------|---------|
| `main.go` | HTTP server entry point |
| `internal/game` | Game rules: universe generation, turn engine, combat, AI, fog-of-war views |
| `internal/server` | JSON API, auth tokens, persistence, turn deadlines |
| `web/static` | Browser client (HTML/CSS/JS, embedded in the binary) |

Players are identified by a secret token stored in the browser's localStorage when
they create or join a game. There are no accounts.

To clear out abandoned games, use the buttons beside each entry in **Your games** on
the lobby page (the **← Lobby** button in the game's top bar takes you there): the host can **Delete** a
game at any stage, which removes it for every player; other players can **Leave**,
which only takes it off their list in that browser. Games that no longer exist on the
server drop off the list by themselves.
