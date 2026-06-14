// Package chesscom is the library behind the chesscom command line:
// the HTTP client, request shaping, and the typed data models for Chess.com.
//
// The Client here is the spine every command shares. It sets a real
// User-Agent, paces requests so a busy session stays polite, and retries the
// transient failures (429 and 5xx) that any public site throws under load.
package chesscom

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"
)

// DefaultUserAgent identifies the client to Chess.com.
const DefaultUserAgent = "chesscom-cli/0.1.0 (github.com/tamnd/chesscom-cli)"

// Host is the site this client talks to.
const Host = "api.chess.com"

// BaseURL is the root every request is built from.
const BaseURL = "https://" + Host + "/pub"

// Config holds all tunables for the client.
type Config struct {
	BaseURL   string
	UserAgent string
	Rate      time.Duration
	Timeout   time.Duration
	Retries   int
}

// DefaultConfig returns a Config with sensible defaults for the Chess.com API.
func DefaultConfig() Config {
	return Config{
		BaseURL:   BaseURL,
		UserAgent: DefaultUserAgent,
		Rate:      200 * time.Millisecond,
		Timeout:   30 * time.Second,
		Retries:   3,
	}
}

// Client talks to Chess.com over HTTP.
type Client struct {
	cfg  Config
	http *http.Client
	mu   sync.Mutex
	last time.Time
}

// NewClient returns a Client with the given config.
func NewClient(cfg Config) *Client {
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: cfg.Timeout},
	}
}

// --- Domain types ---

// Player is a Chess.com player profile.
type Player struct {
	Username    string `json:"username"`
	Title       string `json:"title,omitempty"`
	URL         string `json:"url"`
	CountryCode string `json:"country_code,omitempty"`
	Location    string `json:"location,omitempty"`
	Followers   int    `json:"followers"`
	PlayerID    int    `json:"player_id"`
	Status      string `json:"status,omitempty"`
	Joined      int64  `json:"joined,omitempty"`
	LastOnline  int64  `json:"last_online,omitempty"`
}

// PlayerStats holds rating info for a Chess.com player.
type PlayerStats struct {
	Username     string `json:"username"`
	BulletRating int    `json:"bullet_rating,omitempty"`
	BlitzRating  int    `json:"blitz_rating,omitempty"`
	RapidRating  int    `json:"rapid_rating,omitempty"`
	DailyRating  int    `json:"daily_rating,omitempty"`
	BulletWins   int    `json:"bullet_wins,omitempty"`
	BulletLosses int    `json:"bullet_losses,omitempty"`
	BulletDraws  int    `json:"bullet_draws,omitempty"`
	BlitzWins    int    `json:"blitz_wins,omitempty"`
	BlitzLosses  int    `json:"blitz_losses,omitempty"`
	BlitzDraws   int    `json:"blitz_draws,omitempty"`
	RapidWins    int    `json:"rapid_wins,omitempty"`
	RapidLosses  int    `json:"rapid_losses,omitempty"`
	RapidDraws   int    `json:"rapid_draws,omitempty"`
}

// Game is one Chess.com game.
type Game struct {
	URL           string `json:"url"`
	TimeControl   string `json:"time_control"`
	EndTime       int64  `json:"end_time"`
	WhiteUsername string `json:"white_username"`
	BlackUsername string `json:"black_username"`
	WhiteResult   string `json:"white_result"`
	BlackResult   string `json:"black_result"`
	WhiteRating   int    `json:"white_rating"`
	BlackRating   int    `json:"black_rating"`
	PGN           string `json:"pgn,omitempty"`
}

// LeaderEntry is one entry from a Chess.com leaderboard.
type LeaderEntry struct {
	Rank        int    `json:"rank"`
	Username    string `json:"username"`
	Score       int    `json:"score"`
	Title       string `json:"title,omitempty"`
	CountryCode string `json:"country_code,omitempty"`
	URL         string `json:"url,omitempty"`
}

// Country is Chess.com country info.
type Country struct {
	Name string `json:"name"`
	Code string `json:"code"`
}

// --- internal API response types ---

type apiPlayer struct {
	URL        string `json:"url"`
	Username   string `json:"username"`
	PlayerID   int    `json:"player_id"`
	Title      string `json:"title"`
	Followers  int    `json:"followers"`
	Country    string `json:"country"`
	Location   string `json:"location"`
	Status     string `json:"status"`
	Joined     int64  `json:"joined"`
	LastOnline int64  `json:"last_online"`
}

type apiRatingRecord struct {
	Last   struct{ Rating int `json:"rating"` } `json:"last"`
	Record struct {
		Win  int `json:"win"`
		Loss int `json:"loss"`
		Draw int `json:"draw"`
	} `json:"record"`
}

type apiPlayerStats struct {
	Bullet apiRatingRecord `json:"chess_bullet"`
	Blitz  apiRatingRecord `json:"chess_blitz"`
	Rapid  apiRatingRecord `json:"chess_rapid"`
	Daily  apiRatingRecord `json:"chess_daily"`
}

type apiGameSide struct {
	Username string `json:"username"`
	Result   string `json:"result"`
	Rating   int    `json:"rating"`
}

type apiGame struct {
	URL         string      `json:"url"`
	PGN         string      `json:"pgn"`
	TimeControl string      `json:"time_control"`
	EndTime     int64       `json:"end_time"`
	White       apiGameSide `json:"white"`
	Black       apiGameSide `json:"black"`
}

type apiGamesResp struct {
	Games []apiGame `json:"games"`
}

type apiLeaderEntry struct {
	PlayerID int    `json:"player_id"`
	Username string `json:"username"`
	Score    int    `json:"score"`
	Title    string `json:"title"`
	Country  string `json:"country"`
	URL      string `json:"url"`
}

type apiLeaderboards struct {
	LiveBullet   []apiLeaderEntry `json:"live_bullet"`
	LiveBlitz    []apiLeaderEntry `json:"live_blitz"`
	LiveRapid    []apiLeaderEntry `json:"live_rapid"`
	LiveChess960 []apiLeaderEntry `json:"live_chess960"`
	Daily        []apiLeaderEntry `json:"daily"`
	Daily960     []apiLeaderEntry `json:"daily_chess960"`
}

type apiCountry struct {
	Name string `json:"name"`
	Code string `json:"code"`
}

// --- Client methods ---

// GetPlayer fetches a player profile by username.
func (c *Client) GetPlayer(ctx context.Context, username string) (*Player, error) {
	u := fmt.Sprintf("%s/player/%s", c.cfg.BaseURL, url.PathEscape(strings.ToLower(username)))
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	var api apiPlayer
	if err := json.Unmarshal(body, &api); err != nil {
		return nil, fmt.Errorf("decode player: %w", err)
	}
	return &Player{
		Username:    api.Username,
		Title:       api.Title,
		URL:         api.URL,
		CountryCode: countryCode(api.Country),
		Location:    api.Location,
		Followers:   api.Followers,
		PlayerID:    api.PlayerID,
		Status:      api.Status,
		Joined:      api.Joined,
		LastOnline:  api.LastOnline,
	}, nil
}

// GetStats fetches player rating stats.
func (c *Client) GetStats(ctx context.Context, username string) (*PlayerStats, error) {
	u := fmt.Sprintf("%s/player/%s/stats", c.cfg.BaseURL, url.PathEscape(strings.ToLower(username)))
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	var api apiPlayerStats
	if err := json.Unmarshal(body, &api); err != nil {
		return nil, fmt.Errorf("decode stats: %w", err)
	}
	return &PlayerStats{
		Username:     username,
		BulletRating: api.Bullet.Last.Rating,
		BlitzRating:  api.Blitz.Last.Rating,
		RapidRating:  api.Rapid.Last.Rating,
		DailyRating:  api.Daily.Last.Rating,
		BulletWins:   api.Bullet.Record.Win,
		BulletLosses: api.Bullet.Record.Loss,
		BulletDraws:  api.Bullet.Record.Draw,
		BlitzWins:    api.Blitz.Record.Win,
		BlitzLosses:  api.Blitz.Record.Loss,
		BlitzDraws:   api.Blitz.Record.Draw,
		RapidWins:    api.Rapid.Record.Win,
		RapidLosses:  api.Rapid.Record.Loss,
		RapidDraws:   api.Rapid.Record.Draw,
	}, nil
}

// GetGames fetches games for a player in a given month.
func (c *Client) GetGames(ctx context.Context, username string, year, month, limit int) ([]Game, error) {
	u := fmt.Sprintf("%s/player/%s/games/%04d/%02d",
		c.cfg.BaseURL, url.PathEscape(strings.ToLower(username)), year, month)
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	var resp apiGamesResp
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("decode games: %w", err)
	}
	games := make([]Game, 0, len(resp.Games))
	for _, ag := range resp.Games {
		games = append(games, Game{
			URL:           ag.URL,
			TimeControl:   ag.TimeControl,
			EndTime:       ag.EndTime,
			WhiteUsername: ag.White.Username,
			BlackUsername: ag.Black.Username,
			WhiteResult:   ag.White.Result,
			BlackResult:   ag.Black.Result,
			WhiteRating:   ag.White.Rating,
			BlackRating:   ag.Black.Rating,
			PGN:           ag.PGN,
		})
		if limit > 0 && len(games) >= limit {
			break
		}
	}
	return games, nil
}

// GetLeaderboard fetches leaderboard entries for the given type.
func (c *Client) GetLeaderboard(ctx context.Context, leaderType string) ([]LeaderEntry, error) {
	u := fmt.Sprintf("%s/leaderboards", c.cfg.BaseURL)
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	var lb apiLeaderboards
	if err := json.Unmarshal(body, &lb); err != nil {
		return nil, fmt.Errorf("decode leaderboards: %w", err)
	}
	var raw []apiLeaderEntry
	switch leaderType {
	case "live_blitz":
		raw = lb.LiveBlitz
	case "live_rapid":
		raw = lb.LiveRapid
	case "live_chess960":
		raw = lb.LiveChess960
	case "daily":
		raw = lb.Daily
	case "daily960":
		raw = lb.Daily960
	default: // live_bullet
		raw = lb.LiveBullet
	}
	entries := make([]LeaderEntry, 0, len(raw))
	for i, e := range raw {
		entries = append(entries, LeaderEntry{
			Rank:        i + 1,
			Username:    e.Username,
			Score:       e.Score,
			Title:       e.Title,
			CountryCode: countryCode(e.Country),
			URL:         e.URL,
		})
	}
	return entries, nil
}

// GetCountry fetches country info by ISO code.
func (c *Client) GetCountry(ctx context.Context, code string) (*Country, error) {
	u := fmt.Sprintf("%s/country/%s", c.cfg.BaseURL, url.PathEscape(strings.ToUpper(code)))
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	var api apiCountry
	if err := json.Unmarshal(body, &api); err != nil {
		return nil, fmt.Errorf("decode country: %w", err)
	}
	return &Country{Name: api.Name, Code: api.Code}, nil
}

// countryCode extracts the ISO code from a Chess.com country URL.
// e.g. "https://api.chess.com/pub/country/US" → "US"
func countryCode(countryURL string) string {
	if countryURL == "" {
		return ""
	}
	return path.Base(countryURL)
}

// --- HTTP layer ---

func (c *Client) get(ctx context.Context, u string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, u)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", u, lastErr)
}

func (c *Client) do(ctx context.Context, u string) ([]byte, bool, error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

func (c *Client) pace() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cfg.Rate <= 0 {
		return
	}
	if wait := c.cfg.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	return min(time.Duration(attempt)*500*time.Millisecond, 5*time.Second)
}

// --- scaffold compatibility: Page type kept for domain.go ---

// Page is used by the kit domain driver as the URI-addressable resource.
type Page struct {
	ID    string `json:"id" kit:"id"`
	URL   string `json:"url"`
	Title string `json:"title,omitempty"`
	Body  string `json:"body,omitempty" kit:"body"`
}

// GetPage fetches one page by its path.
func (c *Client) GetPage(ctx context.Context, p string) (*Page, error) {
	p = strings.Trim(p, "/")
	u := "https://www.chess.com/" + p
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	return &Page{ID: p, URL: u, Title: p, Body: pageText(body)}, nil
}

// PageLinks is kept for the kit domain driver.
func (c *Client) PageLinks(ctx context.Context, p string, limit int) ([]*Page, error) {
	p = strings.Trim(p, "/")
	body, err := c.get(ctx, "https://www.chess.com/"+p)
	if err != nil {
		return nil, err
	}
	var out []*Page
	seen := map[string]bool{}
	for _, lp := range linkPaths(body) {
		if seen[lp] {
			continue
		}
		seen[lp] = true
		out = append(out, &Page{ID: lp, URL: "https://www.chess.com/" + lp})
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, nil
}

func linkPaths(body []byte) []string {
	var out []string
	s := string(body)
	for {
		i := strings.Index(s, `href="`)
		if i < 0 {
			break
		}
		s = s[i+6:]
		j := strings.IndexByte(s, '"')
		if j < 0 {
			break
		}
		p := s[:j]
		s = s[j:]
		if strings.HasPrefix(p, "/") && !strings.ContainsAny(p, "#?:") {
			p = strings.Trim(p, "/")
			if p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}

func pageText(body []byte) string {
	s := string(body)
	out := make([]byte, 0, len(s))
	inTag := false
	for i := 0; i < len(s); i++ {
		if s[i] == '<' {
			inTag = true
		} else if s[i] == '>' {
			inTag = false
			out = append(out, ' ')
		} else if !inTag {
			out = append(out, s[i])
		}
	}
	r := strings.Join(strings.Fields(string(out)), " ")
	if len(r) > 500 {
		r = r[:500]
	}
	return r
}
