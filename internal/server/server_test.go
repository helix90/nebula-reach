package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func do(t *testing.T, h http.Handler, method, path, token string, body any, out any) int {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	if token != "" {
		req.Header.Set("X-Player-Token", token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if out != nil {
		json.Unmarshal(rec.Body.Bytes(), out)
	}
	return rec.Code
}

func TestGameFlow(t *testing.T) {
	dir := t.TempDir()
	st, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	h := New(st, fstest.MapFS{"index.html": {Data: []byte("hi")}})

	var created struct {
		GameID string
		Token  string
	}
	if c := do(t, h, "POST", "/api/games", "", map[string]any{"name": "G", "playerName": "A", "size": "tiny", "maxPlayers": 2, "numAI": 1}, &created); c != 200 {
		t.Fatalf("create: %d", c)
	}
	var joined struct{ Token string }
	if c := do(t, h, "POST", "/api/games/"+created.GameID+"/join", "", map[string]any{"playerName": "B"}, &joined); c != 200 {
		t.Fatalf("join: %d", c)
	}
	base := "/api/games/" + created.GameID
	if c := do(t, h, "POST", base+"/start", joined.Token, map[string]any{}, nil); c != 403 {
		t.Fatalf("non-host start should be forbidden, got %d", c)
	}
	if c := do(t, h, "POST", base+"/start", created.Token, map[string]any{}, nil); c != 200 {
		t.Fatalf("start: %d", c)
	}
	var view struct {
		Turn int
		Me   struct{ ID int }
	}
	do(t, h, "GET", base, created.Token, nil, &view)
	if view.Turn != 1 {
		t.Fatalf("turn = %d", view.Turn)
	}
	if c := do(t, h, "PUT", base+"/research", created.Token, map[string]any{"field": 1, "pct": 40}, nil); c != 200 {
		t.Fatalf("research: %d", c)
	}
	do(t, h, "POST", base+"/submit", created.Token, map[string]any{"submitted": true}, nil)
	do(t, h, "GET", base, created.Token, nil, &view)
	if view.Turn != 1 {
		t.Fatal("turn advanced before everyone submitted")
	}
	do(t, h, "POST", base+"/submit", joined.Token, map[string]any{"submitted": true}, nil)
	do(t, h, "GET", base, created.Token, nil, &view)
	if view.Turn != 2 {
		t.Fatalf("turn should advance once all submitted, got %d", view.Turn)
	}
	// Reload from disk.
	st2, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if e := st2.Get(created.GameID); e == nil || e.g.Turn != 2 {
		t.Fatal("game not persisted")
	}
	if c := do(t, h, "GET", base, "", nil, nil); c != 200 {
		t.Fatalf("anonymous view: %d", c)
	}
}

func TestDeleteStartedGame(t *testing.T) {
	dir := t.TempDir()
	st, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	h := New(st, fstest.MapFS{"index.html": {Data: []byte("hi")}})
	var created struct {
		GameID   string
		Token    string
		PlayerID int
	}
	do(t, h, "POST", "/api/games", "", map[string]any{"name": "G", "playerName": "A", "size": "tiny", "maxPlayers": 2, "numAI": 1}, &created)
	var joined struct{ Token string }
	do(t, h, "POST", "/api/games/"+created.GameID+"/join", "", map[string]any{"playerName": "B"}, &joined)
	base := "/api/games/" + created.GameID
	do(t, h, "POST", base+"/start", created.Token, map[string]any{}, nil)

	var list []struct {
		ID     string
		HostID int
	}
	do(t, h, "GET", "/api/games", "", nil, &list)
	if len(list) != 1 || list[0].HostID != created.PlayerID {
		t.Fatalf("list = %+v, host %d", list, created.PlayerID)
	}
	if c := do(t, h, "DELETE", base, joined.Token, nil, nil); c != 403 {
		t.Fatalf("non-host delete should be forbidden, got %d", c)
	}
	if c := do(t, h, "DELETE", base, created.Token, nil, nil); c != 200 {
		t.Fatalf("delete: %d", c)
	}
	if c := do(t, h, "GET", base, created.Token, nil, nil); c != 404 {
		t.Fatalf("deleted game still served: %d", c)
	}
	st2, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(st2.All()) != 0 {
		t.Fatal("deleted game came back from disk")
	}
}
