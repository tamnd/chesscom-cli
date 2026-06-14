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
  }
}`

const fakeGamesJSON = `{
  "games": [
    {
      "url": "https://www.chess.com/game/live/123",
      "pgn": "[Event \"\"]\n...",
      "time_control": "60",
      "end_time": 1718000000,
      "white": {"username": "hikaru", "result": "win", "rating": 3443},
      "black": {"username": "opponent", "result": "resigned", "rating": 3200}
    },
    {
      "url": "https://www.chess.com/game/live/456",
      "pgn": "",
      "time_control": "180",
      "end_time": 1718000100,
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
  "live_blitz": [],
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
	if p.Title != "GM" {
		t.Errorf("Title = %q, want GM", p.Title)
	}
	if p.Followers != 1395650 {
		t.Errorf("Followers = %d, want 1395650", p.Followers)
	}
	if p.PlayerID != 15448422 {
		t.Errorf("PlayerID = %d, want 15448422", p.PlayerID)
	}
	if p.CountryCode != "US" {
		t.Errorf("CountryCode = %q, want US (extracted from URL)", p.CountryCode)
	}
	if p.Location != "USA" {
		t.Errorf("Location = %q, want USA", p.Location)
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
	if s.DailyRating != 2500 {
		t.Errorf("DailyRating = %d, want 2500", s.DailyRating)
	}
	if s.BulletWins != 12345 {
		t.Errorf("BulletWins = %d, want 12345", s.BulletWins)
	}
	if s.BulletLosses != 1234 {
		t.Errorf("BulletLosses = %d, want 1234", s.BulletLosses)
	}
	if s.BulletDraws != 456 {
		t.Errorf("BulletDraws = %d, want 456", s.BulletDraws)
	}
}

func TestGetGamesParsesMonth(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, fakeGamesJSON)
	}))
	defer ts.Close()

	c := newTestClient(ts)
	games, err := c.GetGames(context.Background(), "hikaru", 2026, 6, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(games) != 2 {
		t.Fatalf("want 2 games, got %d", len(games))
	}
	g0 := games[0]
	if g0.WhiteUsername != "hikaru" {
		t.Errorf("WhiteUsername = %q, want hikaru", g0.WhiteUsername)
	}
	if g0.WhiteRating != 3443 {
		t.Errorf("WhiteRating = %d, want 3443", g0.WhiteRating)
	}
	if g0.WhiteResult != "win" {
		t.Errorf("WhiteResult = %q, want win", g0.WhiteResult)
	}
	if g0.BlackResult != "resigned" {
		t.Errorf("BlackResult = %q, want resigned", g0.BlackResult)
	}
	if g0.TimeControl != "60" {
		t.Errorf("TimeControl = %q, want 60", g0.TimeControl)
	}
}

func TestGetGamesParsesMonthWithLimit(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, fakeGamesJSON)
	}))
	defer ts.Close()

	c := newTestClient(ts)
	games, err := c.GetGames(context.Background(), "hikaru", 2026, 6, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(games) != 1 {
		t.Fatalf("want 1 game (limit=1), got %d", len(games))
	}
}

func TestGetLeaderboardParsesEntries(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, fakeLeaderboardsJSON)
	}))
	defer ts.Close()

	c := newTestClient(ts)
	entries, err := c.GetLeaderboard(context.Background(), "live_bullet")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("want 2 entries, got %d", len(entries))
	}
	e0 := entries[0]
	if e0.Rank != 1 {
		t.Errorf("Rank = %d, want 1", e0.Rank)
	}
	if e0.Username != "hikaru" {
		t.Errorf("Username = %q, want hikaru", e0.Username)
	}
	if e0.Score != 3443 {
		t.Errorf("Score = %d, want 3443", e0.Score)
	}
	if e0.CountryCode != "US" {
		t.Errorf("CountryCode = %q, want US (extracted from URL)", e0.CountryCode)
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
