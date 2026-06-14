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
const DefaultUserAgent = "chesscom-cli/0.1 (tamnd87@gmail.com)"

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
		Rate:      300 * time.Millisecond,
		Timeout:   15 * time.Second,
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
	Username  string `kit:"id" json:"username"`
	Name      string `json:"name"`
	Title     string `json:"title,omitempty"`
	Status    string `json:"status,omitempty"`
	Country   string `json:"country,omitempty"` // ISO code e.g. "US"
	Followers int    `json:"followers"`
	URL       string `json:"url"`
}

// PlayerStats holds rating info for a Chess.com player.
type PlayerStats struct {
	Username      string `kit:"id" json:"username"`
	RapidRating   int    `json:"rapid_rating,omitempty"`
	BlitzRating   int    `json:"blitz_rating,omitempty"`
	BulletRating  int    `json:"bullet_rating,omitempty"`
	TacticsRating int    `json:"tactics_rating,omitempty"`
	RapidWins     int    `json:"rapid_wins,omitempty"`
	BlitzWins     int    `json:"blitz_wins,omitempty"`
	BulletWins    int    `json:"bullet_wins,omitempty"`
}

// Game is one Chess.com game.
type Game struct {
	URL         string `kit:"id" json:"url"`
	White       string `json:"white"`
	WhiteRating int    `json:"white_rating"`
	Black       string `json:"black"`
	BlackRating int    `json:"black_rating"`
	Result      string `json:"result"`     // white.result
	TimeClass   string `json:"time_class"`
	Rated       bool   `json:"rated"`
	EndTime     int64  `json:"end_time"`
}

// Leader is one entry from a Chess.com leaderboard.
type Leader struct {
	Rank     int    `kit:"id" json:"rank"`
	Username string `json:"username"`
	Rating   int    `json:"rating"` // = score field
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
	Name       string `json:"name"`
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
	Best   struct{ Rating int `json:"rating"` } `json:"best"`
	Record struct {
		Win  int `json:"win"`
		Loss int `json:"loss"`
		Draw int `json:"draw"`
	} `json:"record"`
}

type apiTactics struct {
	Highest struct{ Rating int `json:"rating"` } `json:"highest"`
}

type apiPlayerStats struct {
	Bullet  apiRatingRecord `json:"chess_bullet"`
	Blitz   apiRatingRecord `json:"chess_blitz"`
	Rapid   apiRatingRecord `json:"chess_rapid"`
	Daily   apiRatingRecord `json:"chess_daily"`
	Tactics apiTactics      `json:"tactics"`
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
	TimeClass   string      `json:"time_class"`
	EndTime     int64       `json:"end_time"`
	Rated       bool        `json:"rated"`
	White       apiGameSide `json:"white"`
	Black       apiGameSide `json:"black"`
}

type apiGamesResp struct {
	Games []apiGame `json:"games"`
}

type apiArchivesResp struct {
	Archives []string `json:"archives"`
}

type apiLeaderEntry struct {
	PlayerID int    `json:"player_id"`
	Username string `json:"username"`
	Score    int    `json:"score"`
	Rank     int    `json:"rank"`
	Title    string `json:"title"`
	Country  string `json:"country"`
	URL      string `json:"url"`
}

type apiLeaderboards struct {
	LiveBullet []apiLeaderEntry `json:"live_bullet"`
	LiveBlitz  []apiLeaderEntry `json:"live_blitz"`
	LiveRapid  []apiLeaderEntry `json:"live_rapid"`
	Daily      []apiLeaderEntry `json:"daily"`
	Daily960   []apiLeaderEntry `json:"daily_chess960"`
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
		Username:  api.Username,
		Name:      api.Name,
		Title:     api.Title,
		URL:       api.URL,
		Country:   countryCode(api.Country),
		Followers: api.Followers,
		Status:    api.Status,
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
		Username:      username,
		BulletRating:  api.Bullet.Last.Rating,
		BlitzRating:   api.Blitz.Last.Rating,
		RapidRating:   api.Rapid.Last.Rating,
		TacticsRating: api.Tactics.Highest.Rating,
		BulletWins:    api.Bullet.Record.Win,
		BlitzWins:     api.Blitz.Record.Win,
		RapidWins:     api.Rapid.Record.Win,
	}, nil
}

// GetArchives fetches the list of game archive month URLs for a player.
func (c *Client) GetArchives(ctx context.Context, username string) ([]string, error) {
	u := fmt.Sprintf("%s/player/%s/games/archives", c.cfg.BaseURL, url.PathEscape(strings.ToLower(username)))
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	var resp apiArchivesResp
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("decode archives: %w", err)
	}
	return resp.Archives, nil
}

// GetGamesByURL fetches games from an archive URL directly (e.g. .../games/2026/06).
func (c *Client) GetGamesByURL(ctx context.Context, archiveURL string, limit int) ([]Game, error) {
	body, err := c.get(ctx, archiveURL)
	if err != nil {
		return nil, err
	}
	var resp apiGamesResp
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("decode games: %w", err)
	}
	raw := resp.Games
	// take last N games
	if limit > 0 && len(raw) > limit {
		raw = raw[len(raw)-limit:]
	}
	games := make([]Game, 0, len(raw))
	for _, ag := range raw {
		games = append(games, Game{
			URL:         ag.URL,
			White:       ag.White.Username,
			WhiteRating: ag.White.Rating,
			Black:       ag.Black.Username,
			BlackRating: ag.Black.Rating,
			Result:      ag.White.Result,
			TimeClass:   ag.TimeClass,
			Rated:       ag.Rated,
			EndTime:     ag.EndTime,
		})
	}
	return games, nil
}

// GetGames fetches games for a player in a given month (YYYY/MM format or "").
// If month is empty it auto-detects the most recent month from the archives.
func (c *Client) GetGames(ctx context.Context, username, month string, limit int) ([]Game, error) {
	var archiveURL string
	if month == "" {
		archives, err := c.GetArchives(ctx, username)
		if err != nil {
			return nil, err
		}
		if len(archives) == 0 {
			return nil, fmt.Errorf("no game archives found for %s", username)
		}
		// Replace the archive URL's base with our configured BaseURL so tests
		// (and non-standard deployments) stay on the same server.
		last := archives[len(archives)-1]
		archiveURL = rebaseURL(last, c.cfg.BaseURL)
	} else {
		archiveURL = fmt.Sprintf("%s/player/%s/games/%s",
			c.cfg.BaseURL, url.PathEscape(strings.ToLower(username)), month)
	}
	return c.GetGamesByURL(ctx, archiveURL, limit)
}

// rebaseURL replaces the scheme+host+prefix of an archive URL with base.
// e.g. "https://api.chess.com/pub/player/hikaru/games/2026/06", "http://127.0.0.1:PORT"
//   → "http://127.0.0.1:PORT/player/hikaru/games/2026/06"
func rebaseURL(archiveURL, base string) string {
	// strip the /pub prefix from the standard API base
	const pubPrefix = "/pub"
	parsed, err := url.Parse(archiveURL)
	if err != nil {
		return archiveURL
	}
	p := parsed.Path
	if strings.HasPrefix(p, pubPrefix) {
		p = p[len(pubPrefix):]
	}
	// strip /pub from base too if present
	b := strings.TrimRight(base, "/")
	if strings.HasSuffix(b, pubPrefix) {
		// base already ends with /pub — just append the remaining path
		return b + p
	}
	return b + p
}

// GetLeaderboard fetches leaderboard entries for the given type (rapid/blitz/bullet).
func (c *Client) GetLeaderboard(ctx context.Context, leaderType string, limit int) ([]Leader, error) {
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
	case "rapid":
		raw = lb.LiveRapid
	case "bullet":
		raw = lb.LiveBullet
	default: // blitz
		raw = lb.LiveBlitz
	}
	if limit > 0 && len(raw) > limit {
		raw = raw[:limit]
	}
	entries := make([]Leader, 0, len(raw))
	for i, e := range raw {
		rank := i + 1
		if e.Rank > 0 {
			rank = e.Rank
		}
		entries = append(entries, Leader{
			Rank:     rank,
			Username: e.Username,
			Rating:   e.Score,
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
