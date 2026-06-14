package chesscom_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tamnd/chesscom-cli/chesscom"
)

func newTestClient(ts *httptest.Server) *chesscom.Client {
	cfg := chesscom.DefaultConfig()
	cfg.BaseURL = ts.URL
	cfg.Rate = 0
	return chesscom.NewClient(cfg)
}

const fakePlayerJSON = `{
  "@id": "https://api.chess.com/pub/player/hikaru",
  "url": "https://www.chess.com/member/hikaru",
  "username": "hikaru",
  "name": "Hikaru Nakamura",
  "player_id": 15448422,
  "title": "GM",
  "followers": 1395650,
  "country": "https://api.chess.com/pub/country/US",
  "location": "USA",
  "status": "premium",
  "joined": 1178920997,
  "last_online": 1718000000
}`

const fakeStatsJSON = `{
  "chess_bullet": {
    "last": {"rating": 3443, "date": 1718000000, "rd": 6},
    "best": {"rating": 3381},
    "record": {"win": 12345, "loss": 1234, "draw": 456}
  },
  "chess_blitz": {
    "last": {"rating": 3050},
    "record": {"win": 20000, "loss": 3000, "draw": 2000}
  },
  "chess_rapid": {
    "last": {"rating": 2900},
    "record": {"win": 1000, "loss": 200, "draw": 100}
  },
  "chess_daily": {
    "last": {"rating": 2500},
    "record": {"win": 500, "loss": 100, "draw": 50}
  },
  "tactics": {
    "highest": {"rating": 3200}
  }
}`

// fakeArchivesJSON is a template; %s is replaced with the test server URL.
const fakeArchivesJSONTmpl = `{
  "archives": [
    "%s/pub/player/hikaru/games/2026/04",
    "%s/pub/player/hikaru/games/2026/05",
    "%s/pub/player/hikaru/games/2026/06"
  ]
}`

const fakeGamesJSON = `{
  "games": [
    {
      "url": "https://www.chess.com/game/live/123",
      "pgn": "[Event \"\"]\n...",
      "time_control": "60",
      "time_class": "bullet",
      "end_time": 1718000000,
      "rated": true,
      "white": {"username": "hikaru", "result": "win", "rating": 3443},
      "black": {"username": "opponent", "result": "resigned", "rating": 3200}
    },
    {
      "url": "https://www.chess.com/game/live/456",
      "pgn": "",
      "time_control": "180",
      "time_class": "blitz",
      "end_time": 1718000100,
      "rated": true,
      "white": {"username": "opponent2", "result": "win", "rating": 3100},
      "black": {"username": "hikaru", "result": "checkmated", "rating": 3440}
    }
  ]
}`

const fakeLeaderboardsJSON = `{
  "live_bullet": [
    {"player_id": 15448422, "username": "hikaru", "score": 3443, "title": "GM",
     "country": "https://api.chess.com/pub/country/US",
     "url": "https://www.chess.com/member/hikaru"},
    {"player_id": 99999, "username": "magnuscarlsen", "score": 3400, "title": "GM",
     "country": "https://api.chess.com/pub/country/NO",
     "url": "https://www.chess.com/member/magnuscarlsen"}
  ],
  "live_blitz": [
    {"player_id": 15448422, "username": "hikaru", "score": 3395, "title": "GM",
     "country": "https://api.chess.com/pub/country/US",
     "url": "https://www.chess.com/member/hikaru"}
  ],
  "live_rapid": [],
  "live_chess960": [],
  "daily": [],
  "daily_chess960": []
}`

const fakeCountryJSON = `{
  "@id": "https://api.chess.com/pub/country/US",
  "name": "United States",
  "code": "US"
}`

func TestGetPlayerSendsUserAgent(t *testing.T) {
	var got string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("User-Agent")
		_, _ = fmt.Fprint(w, fakePlayerJSON)
	}))
	defer ts.Close()

	c := newTestClient(ts)
	_, _ = c.GetPlayer(context.Background(), "hikaru")
	if !strings.Contains(got, "chesscom-cli") {
		t.Errorf("User-Agent = %q, want to contain chesscom-cli", got)
	}
}

func TestGetPlayerParsesProfile(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, fakePlayerJSON)
	}))
	defer ts.Close()

	c := newTestClient(ts)
	p, err := c.GetPlayer(context.Background(), "hikaru")
	if err != nil {
		t.Fatal(err)
	}
	if p.Username != "hikaru" {
		t.Errorf("Username = %q, want hikaru", p.Username)
	}
	if p.Name != "Hikaru Nakamura" {
		t.Errorf("Name = %q, want Hikaru Nakamura", p.Name)
	}
	if p.Title != "GM" {
		t.Errorf("Title = %q, want GM", p.Title)
	}
	if p.Followers != 1395650 {
		t.Errorf("Followers = %d, want 1395650", p.Followers)
	}
	if p.Country != "US" {
		t.Errorf("Country = %q, want US (extracted from URL)", p.Country)
	}
	if p.URL != "https://www.chess.com/member/hikaru" {
		t.Errorf("URL = %q", p.URL)
	}
}

func TestGetStatsParsesRatings(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, fakeStatsJSON)
	}))
	defer ts.Close()

	c := newTestClient(ts)
	s, err := c.GetStats(context.Background(), "hikaru")
	if err != nil {
		t.Fatal(err)
	}
	if s.BulletRating != 3443 {
		t.Errorf("BulletRating = %d, want 3443", s.BulletRating)
	}
	if s.BlitzRating != 3050 {
		t.Errorf("BlitzRating = %d, want 3050", s.BlitzRating)
	}
	if s.RapidRating != 2900 {
		t.Errorf("RapidRating = %d, want 2900", s.RapidRating)
	}
	if s.TacticsRating != 3200 {
		t.Errorf("TacticsRating = %d, want 3200", s.TacticsRating)
	}
	if s.BulletWins != 12345 {
		t.Errorf("BulletWins = %d, want 12345", s.BulletWins)
	}
	if s.BlitzWins != 20000 {
		t.Errorf("BlitzWins = %d, want 20000", s.BlitzWins)
	}
	if s.RapidWins != 1000 {
		t.Errorf("RapidWins = %d, want 1000", s.RapidWins)
	}
}

func TestGetGamesAutoDetectsMonth(t *testing.T) {
	var lastPath string
	var tsURL string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastPath = r.URL.Path
		if strings.Contains(r.URL.Path, "archives") {
			_, _ = fmt.Fprintf(w, fakeArchivesJSONTmpl, tsURL, tsURL, tsURL)
			return
		}
		_, _ = fmt.Fprint(w, fakeGamesJSON)
	}))
	defer ts.Close()
	tsURL = ts.URL

	cfg := chesscom.DefaultConfig()
	cfg.BaseURL = ts.URL
	cfg.Rate = 0
	c := chesscom.NewClient(cfg)

	games, err := c.GetGames(context.Background(), "hikaru", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(games) != 2 {
		t.Fatalf("want 2 games, got %d", len(games))
	}
	// last fetched path should be the most-recent archive month
	if !strings.Contains(lastPath, "2026/06") {
		t.Errorf("last fetched path = %q, want to contain 2026/06", lastPath)
	}
}

func TestGetGamesParsesFields(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, fakeGamesJSON)
	}))
	defer ts.Close()

	c := newTestClient(ts)
	games, err := c.GetGames(context.Background(), "hikaru", "2026/06", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(games) != 2 {
		t.Fatalf("want 2 games, got %d", len(games))
	}
	g0 := games[0]
	if g0.White != "hikaru" {
		t.Errorf("White = %q, want hikaru", g0.White)
	}
	if g0.WhiteRating != 3443 {
		t.Errorf("WhiteRating = %d, want 3443", g0.WhiteRating)
	}
	if g0.Result != "win" {
		t.Errorf("Result = %q, want win", g0.Result)
	}
	if g0.TimeClass != "bullet" {
		t.Errorf("TimeClass = %q, want bullet", g0.TimeClass)
	}
	if !g0.Rated {
		t.Errorf("Rated = false, want true")
	}
}

func TestGetGamesLimit(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, fakeGamesJSON)
	}))
	defer ts.Close()

	c := newTestClient(ts)
	games, err := c.GetGames(context.Background(), "hikaru", "2026/06", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(games) != 1 {
		t.Fatalf("want 1 game (limit=1), got %d", len(games))
	}
}

func TestGetLeaderboardBlitz(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, fakeLeaderboardsJSON)
	}))
	defer ts.Close()

	c := newTestClient(ts)
	entries, err := c.GetLeaderboard(context.Background(), "blitz", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("want 1 blitz entry, got %d", len(entries))
	}
	e0 := entries[0]
	if e0.Rank != 1 {
		t.Errorf("Rank = %d, want 1", e0.Rank)
	}
	if e0.Username != "hikaru" {
		t.Errorf("Username = %q, want hikaru", e0.Username)
	}
	if e0.Rating != 3395 {
		t.Errorf("Rating = %d, want 3395", e0.Rating)
	}
}

func TestGetLeaderboardBulletLimit(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, fakeLeaderboardsJSON)
	}))
	defer ts.Close()

	c := newTestClient(ts)
	entries, err := c.GetLeaderboard(context.Background(), "bullet", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("want 1 entry (limit=1), got %d", len(entries))
	}
}

func TestGetCountryParsesInfo(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, fakeCountryJSON)
	}))
	defer ts.Close()

	c := newTestClient(ts)
	country, err := c.GetCountry(context.Background(), "US")
	if err != nil {
		t.Fatal(err)
	}
	if country.Name != "United States" {
		t.Errorf("Name = %q, want United States", country.Name)
	}
	if country.Code != "US" {
		t.Errorf("Code = %q, want US", country.Code)
	}
}

func TestClientRetriesOn503(t *testing.T) {
	calls := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer ts.Close()

	cfg := chesscom.DefaultConfig()
	cfg.BaseURL = ts.URL
	cfg.Rate = 0
	cfg.Retries = 2
	c := chesscom.NewClient(cfg)
	_, err := c.GetPlayer(context.Background(), "test")
	if err == nil {
		t.Fatal("expected error on persistent 503")
	}
	// initial attempt + 2 retries = 3 total calls
	if calls != 3 {
		t.Errorf("calls = %d, want 3", calls)
	}
}
