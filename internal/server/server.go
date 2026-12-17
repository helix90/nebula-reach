package server

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"nebulareach/internal/game"
)

type Server struct {
	store  *Store
	static fs.FS
	mux    *http.ServeMux
}

func New(store *Store, static fs.FS) *Server {
	s := &Server{store: store, static: static, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

func (s *Server) routes() {
	m := s.mux
	m.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	m.HandleFunc("GET /api/catalog", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, game.GetCatalog()) })
	m.HandleFunc("GET /api/games", s.listGames)
	m.HandleFunc("POST /api/games", s.createGame)
	m.HandleFunc("GET /api/games/{id}", s.getGame)
	m.HandleFunc("DELETE /api/games/{id}", s.player(true, s.deleteGame))
	m.HandleFunc("POST /api/games/{id}/join", s.joinGame)
	m.HandleFunc("POST /api/games/{id}/start", s.player(true, func(c *ctx) error { return c.g.Start() }))
	m.HandleFunc("POST /api/games/{id}/generate", s.player(true, func(c *ctx) error {
		if c.g.Status != game.StatusActive {
			return game.ErrNotActive
		}
		c.g.GenerateTurn()
		return nil
	}))
	m.HandleFunc("POST /api/games/{id}/submit", s.player(false, func(c *ctx) error {
		var b struct{ Submitted bool }
		if err := c.decode(&b); err != nil {
			return err
		}
		return c.g.SetSubmitted(c.p, b.Submitted)
	}))
	m.HandleFunc("PUT /api/games/{id}/research", s.player(false, func(c *ctx) error {
		var b struct {
			Field, Pct int
			Project    string
		}
		if err := c.decode(&b); err != nil {
			return err
		}
		return c.g.SetResearch(c.p, b.Field, b.Pct, b.Project)
	}))
	m.HandleFunc("PUT /api/games/{id}/planets/{pid}/queue", s.player(false, func(c *ctx) error {
		var b struct{ Items []game.QueueItem }
		if err := c.decode(&b); err != nil {
			return err
		}
		return c.g.SetQueue(c.p, c.intParam("pid"), b.Items)
	}))
	m.HandleFunc("PUT /api/games/{id}/stations/{sid}/queue", s.player(false, func(c *ctx) error {
		var b struct{ Items []game.QueueItem }
		if err := c.decode(&b); err != nil {
			return err
		}
		return c.g.SetDockQueue(c.p, c.intParam("sid"), b.Items)
	}))
	m.HandleFunc("POST /api/games/{id}/designs/preview", s.player(false, func(c *ctx) error {
		var d game.Design
		if err := c.decode(&d); err != nil {
			return err
		}
		resp := map[string]any{"stats": d.Stats()}
		if d.Name == "" {
			d.Name = "preview"
		}
		if err := c.g.ValidateDesign(c.p, &d); err != nil {
			resp["error"] = err.Error()
		}
		c.result = resp
		return nil
	}))
	m.HandleFunc("POST /api/games/{id}/designs", s.player(false, func(c *ctx) error {
		var d game.Design
		if err := c.decode(&d); err != nil {
			return err
		}
		_, err := c.g.AddDesign(c.p, d)
		return err
	}))
	m.HandleFunc("DELETE /api/games/{id}/designs/{did}", s.player(false, func(c *ctx) error {
		return c.g.DeleteDesign(c.p, c.intParam("did"))
	}))
	m.HandleFunc("PUT /api/games/{id}/fleets/{fid}/waypoints", s.player(false, func(c *ctx) error {
		var b struct{ Waypoints []game.Waypoint }
		if err := c.decode(&b); err != nil {
			return err
		}
		return c.g.SetWaypoints(c.p, c.intParam("fid"), b.Waypoints)
	}))
	m.HandleFunc("PUT /api/games/{id}/fleets/{fid}/name", s.player(false, func(c *ctx) error {
		var b struct{ Name string }
		if err := c.decode(&b); err != nil {
			return err
		}
		return c.g.RenameFleet(c.p, c.intParam("fid"), b.Name)
	}))
	m.HandleFunc("PUT /api/games/{id}/fleets/{fid}/repeat", s.player(false, func(c *ctx) error {
		var b struct {
			Repeat bool `json:"repeat"`
		}
		if err := c.decode(&b); err != nil {
			return err
		}
		return c.g.SetRepeat(c.p, c.intParam("fid"), b.Repeat)
	}))
	m.HandleFunc("POST /api/games/{id}/fleets/{fid}/split", s.player(false, func(c *ctx) error {
		var b struct{ DesignID, Count int }
		if err := c.decode(&b); err != nil {
			return err
		}
		f, err := c.g.SplitFleet(c.p, c.intParam("fid"), b.DesignID, b.Count)
		if err == nil {
			c.result = map[string]int{"fleetId": f.ID}
		}
		return err
	}))
	m.HandleFunc("POST /api/games/{id}/fleets/{fid}/refit", s.player(false, func(c *ctx) error {
		var b struct{ From, To int }
		if err := c.decode(&b); err != nil {
			return err
		}
		return c.g.RefitShips(c.p, c.intParam("fid"), b.From, b.To)
	}))
	m.HandleFunc("DELETE /api/games/{id}/fleets/{fid}/refit", s.player(false, func(c *ctx) error {
		return c.g.CancelRefit(c.p, c.intParam("fid"))
	}))
	m.HandleFunc("POST /api/games/{id}/fleets/{fid}/scrap", s.player(false, func(c *ctx) error {
		return c.g.ScrapFleet(c.p, c.intParam("fid"))
	}))
	m.HandleFunc("POST /api/games/{id}/fleets/{fid}/merge", s.player(false, func(c *ctx) error {
		var b struct{ FromID int }
		if err := c.decode(&b); err != nil {
			return err
		}
		return c.g.MergeFleets(c.p, c.intParam("fid"), b.FromID)
	}))
	m.HandleFunc("POST /api/games/{id}/fleets/{fid}/transfer", s.player(false, func(c *ctx) error {
		var b struct {
			Colonists int
			Minerals  game.Minerals
		}
		if err := c.decode(&b); err != nil {
			return err
		}
		return c.g.Transfer(c.p, c.intParam("fid"), b.Colonists, b.Minerals)
	}))

	m.HandleFunc("POST /api/games/{id}/fleets/{fid}/refuel", s.player(false, func(c *ctx) error {
		var b struct {
			Target int     `json:"target"`
			Amount float64 `json:"amount"`
		}
		if err := c.decode(&b); err != nil {
			return err
		}
		return c.g.TransferFuel(c.p, c.intParam("fid"), b.Target, b.Amount)
	}))

	m.HandleFunc("POST /api/games/{id}/stations/{sid}/upgrade", s.player(false, func(c *ctx) error {
		var b struct {
			Kind string `json:"kind"`
		}
		if err := c.decode(&b); err != nil {
			return err
		}
		return c.g.UpgradeStation(c.p, c.intParam("sid"), b.Kind)
	}))

	static := http.FileServerFS(s.static)
	m.Handle("GET /", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		static.ServeHTTP(w, r)
	}))
}

// ---- helpers ----

type httpError struct {
	code int
	msg  string
}

func (e httpError) Error() string { return e.msg }

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	code := http.StatusBadRequest
	var he httpError
	if errors.As(err, &he) {
		code = he.code
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func decodeBody(r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 64<<10)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return httpError{400, "invalid request body: " + err.Error()}
	}
	return nil
}

type ctx struct {
	r      *http.Request
	g      *game.Game
	p      *game.Player
	result any
}

func (c *ctx) decode(v any) error { return decodeBody(c.r, v) }

func (c *ctx) intParam(name string) int {
	n, err := strconv.Atoi(c.r.PathValue(name))
	if err != nil {
		return -1
	}
	return n
}

func playerByToken(g *game.Game, tok string) *game.Player {
	if tok == "" {
		return nil
	}
	for _, p := range g.Players {
		if !p.IsAI && p.Token == tok {
			return p
		}
	}
	return nil
}

// player wraps an authenticated, state-mutating handler. After the handler
// runs, the turn is generated if everyone is ready, and the game is saved.
func (s *Server) player(hostOnly bool, fn func(c *ctx) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		e := s.store.Get(r.PathValue("id"))
		if e == nil {
			writeErr(w, httpError{404, "game not found"})
			return
		}
		e.mu.Lock()
		defer e.mu.Unlock()
		p := playerByToken(e.g, r.Header.Get("X-Player-Token"))
		if p == nil {
			writeErr(w, httpError{401, "not a player in this game"})
			return
		}
		if hostOnly && !p.IsHost {
			writeErr(w, httpError{403, "only the host can do that"})
			return
		}
		c := &ctx{r: r, g: e.g, p: p}
		if err := fn(c); err != nil {
			writeErr(w, err)
			return
		}
		if !e.deleted && e.g.ReadyForTurn() {
			e.g.GenerateTurn()
		}
		if r.Method == http.MethodDelete && r.PathValue("did") == "" {
			writeJSON(w, map[string]bool{"ok": true})
			return
		}
		if err := s.store.Save(e); err != nil {
			log.Printf("save %s: %v", e.g.ID, err)
			writeErr(w, httpError{500, "could not save game"})
			return
		}
		if c.result != nil {
			writeJSON(w, c.result)
			return
		}
		writeJSON(w, map[string]any{"ok": true, "turn": e.g.Turn})
	}
}

// ---- lobby handlers ----

type gameListItem struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	Turn       int    `json:"turn"`
	Size       string `json:"size"`
	Humans     int    `json:"humans"`
	MaxPlayers int    `json:"maxPlayers"`
	NumAI      int    `json:"numAI"`
	Host       string `json:"host"`
	HostID     int    `json:"hostId"`
}

func (s *Server) listGames(w http.ResponseWriter, r *http.Request) {
	out := []gameListItem{}
	for _, e := range s.store.All() {
		e.mu.Lock()
		g := e.g
		it := gameListItem{ID: g.ID, Name: g.Name, Status: g.Status, Turn: g.Turn, Size: g.Settings.Size,
			MaxPlayers: g.Settings.MaxPlayers, NumAI: g.Settings.NumAI}
		for _, p := range g.Players {
			if !p.IsAI {
				it.Humans++
			}
			if p.IsHost {
				it.Host, it.HostID = p.Name, p.ID
			}
		}
		e.mu.Unlock()
		out = append(out, it)
		if len(out) >= 100 {
			break
		}
	}
	writeJSON(w, out)
}

type joinReq struct {
	PlayerName string `json:"playerName"`
	Archetype  string `json:"archetype"`
}

func cleanName(s string, def string) string {
	s = strings.TrimSpace(s)
	if len(s) > 32 {
		s = s[:32]
	}
	if s == "" {
		return def
	}
	return s
}

func (s *Server) createGame(w http.ResponseWriter, r *http.Request) {
	var b struct {
		joinReq
		Name       string   `json:"name"`
		Size       string   `json:"size"`
		MaxPlayers int      `json:"maxPlayers"`
		NumAI      int      `json:"numAI"`
		TurnHours  int      `json:"turnHours"`
		AIStyles   []string `json:"aiStyles"`
	}
	if err := decodeBody(r, &b); err != nil {
		writeErr(w, err)
		return
	}
	if len(b.AIStyles) > 7 {
		b.AIStyles = b.AIStyles[:7]
	}
	for _, st := range b.AIStyles {
		if !game.ValidAIStyle(st) {
			writeErr(w, errors.New("unknown AI style: "+st))
			return
		}
	}
	if b.NumAI < 0 || b.NumAI > 7 {
		writeErr(w, errors.New("AI players must be 0-7"))
		return
	}
	if b.TurnHours < 0 || b.TurnHours > 24*14 {
		writeErr(w, errors.New("turn hours must be 0-336"))
		return
	}
	if len(s.store.All()) >= 500 {
		writeErr(w, httpError{503, "server has too many games"})
		return
	}
	if b.MaxPlayers+b.NumAI > 8 {
		b.MaxPlayers = 8 - b.NumAI
	}
	g := game.NewGame(randomHex(6), cleanName(b.Name, "New Galaxy"), game.Settings{
		Size: b.Size, MaxPlayers: b.MaxPlayers, NumAI: b.NumAI, TurnHours: b.TurnHours, AIStyles: b.AIStyles})
	tok := randomHex(16)
	p, err := g.AddPlayer(cleanName(b.PlayerName, "Player"), b.Archetype, tok, false)
	if err != nil {
		writeErr(w, err)
		return
	}
	p.IsHost = true
	e := s.store.Create(g)
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := s.store.Save(e); err != nil {
		writeErr(w, httpError{500, err.Error()})
		return
	}
	writeJSON(w, map[string]any{"gameId": g.ID, "playerId": p.ID, "token": tok})
}

func (s *Server) joinGame(w http.ResponseWriter, r *http.Request) {
	e := s.store.Get(r.PathValue("id"))
	if e == nil {
		writeErr(w, httpError{404, "game not found"})
		return
	}
	var b joinReq
	if err := decodeBody(r, &b); err != nil {
		writeErr(w, err)
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	tok := randomHex(16)
	p, err := e.g.AddPlayer(cleanName(b.PlayerName, "Player"), b.Archetype, tok, false)
	if err != nil {
		writeErr(w, err)
		return
	}
	if err := s.store.Save(e); err != nil {
		writeErr(w, httpError{500, err.Error()})
		return
	}
	writeJSON(w, map[string]any{"gameId": e.g.ID, "playerId": p.ID, "token": tok})
}

func (s *Server) getGame(w http.ResponseWriter, r *http.Request) {
	e := s.store.Get(r.PathValue("id"))
	if e == nil {
		writeErr(w, httpError{404, "game not found"})
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	p := playerByToken(e.g, r.Header.Get("X-Player-Token"))
	writeJSON(w, e.g.ViewFor(p))
}

func (s *Server) deleteGame(c *ctx) error {
	return s.store.Delete(c.g.ID)
}

// RunDeadlines generates turns whose deadline has passed.
func (s *Server) RunDeadlines(stop <-chan struct{}) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case now := <-t.C:
			for _, e := range s.store.All() {
				e.mu.Lock()
				g := e.g
				if g.Status == game.StatusActive && !g.TurnDeadline.IsZero() && now.After(g.TurnDeadline) {
					g.GenerateTurn()
					if err := s.store.Save(e); err != nil {
						log.Printf("save %s: %v", g.ID, err)
					}
				}
				e.mu.Unlock()
			}
		}
	}
}
