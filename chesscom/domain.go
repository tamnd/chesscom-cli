package chesscom

import (
	"context"
	"net/url"
	"strings"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

// domain.go exposes chesscom as a kit Domain: a driver that a multi-domain
// host (ant) enables with a single blank import,
//
//	import _ "github.com/tamnd/chesscom-cli/chesscom"
//
// The init below registers it; the host then dereferences chesscom:// URIs by
// routing to the operations Register installs. The same Domain also builds the
// standalone chesscom binary (see cli.NewApp), so the binary and a host share
// one source of truth.
func init() { kit.Register(Domain{}) }

// Domain is the chesscom driver. It carries no state; the per-run client is
// built by the factory Register hands kit.
type Domain struct{}

// Info describes the scheme, the hostnames a pasted link is matched against,
// and the identity reused for the binary's help and version.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "chesscom",
		Hosts:  []string{Host, "chess.com", "www.chess.com"},
		Identity: kit.Identity{
			Binary: "chesscom",
			Short:  "Browse public Chess.com data from the command line.",
			Long: `A command line for Chess.com (api.chess.com/pub).

chesscom reads public chess data over plain HTTPS, shapes it into clean records,
and prints output that pipes into the rest of your tools. No API key, nothing to
run alongside it.`,
			Site: Host,
			Repo: "https://github.com/tamnd/chesscom-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	// player: player profile
	kit.Handle(app, kit.OpMeta{Name: "player", Group: "player", Single: true,
		Summary: "Fetch a player profile", URIType: "player", Resolver: true,
		Args: []kit.Arg{{Name: "username", Help: "Chess.com username"}}}, getPlayer)

	// stats: player rating stats
	kit.Handle(app, kit.OpMeta{Name: "stats", Group: "player", Single: true,
		Summary: "Fetch player rating stats",
		Args:    []kit.Arg{{Name: "username", Help: "Chess.com username"}}}, getStats)

	// games: games for a player (auto-detects most recent month)
	kit.Handle(app, kit.OpMeta{Name: "games", Group: "content", List: true,
		Summary: "List recent games for a player",
		Args:    []kit.Arg{{Name: "username", Help: "Chess.com username"}}}, listGames)

	// leaderboard: leaderboard entries
	kit.Handle(app, kit.OpMeta{Name: "leaderboard", Group: "content", List: true,
		Summary: "Fetch top players by category"}, listLeaderboard)

	// country: country info
	kit.Handle(app, kit.OpMeta{Name: "country", Group: "content", Single: true,
		Summary: "Fetch country info by ISO code",
		Args:    []kit.Arg{{Name: "code", Help: "ISO country code (e.g. US, GB)"}}}, getCountry)
}

// newClient builds the client from the host-resolved config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := NewClient(DefaultConfig())
	if cfg.UserAgent != "" {
		c.cfg.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.cfg.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.cfg.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.cfg.Timeout = cfg.Timeout
		c.http.Timeout = cfg.Timeout
	}
	return c, nil
}

// --- input types ---

type playerIn struct {
	Username string  `kit:"arg" help:"Chess.com username"`
	Client   *Client `kit:"inject"`
}

type gamesIn struct {
	Username string  `kit:"arg" help:"Chess.com username"`
	Month    string  `kit:"flag,inherit" help:"month in YYYY/MM format (default: most recent)"`
	Limit    int     `kit:"flag,inherit" help:"max games to return (default 10)"`
	Client   *Client `kit:"inject"`
}

type leaderboardIn struct {
	Type   string  `kit:"flag" help:"category: rapid, blitz, bullet (default: blitz)"`
	Limit  int     `kit:"flag,inherit" help:"max entries to return (default 10)"`
	Client *Client `kit:"inject"`
}

type countryIn struct {
	Code   string  `kit:"arg" help:"ISO country code e.g. US"`
	Client *Client `kit:"inject"`
}

// --- handlers ---

func getPlayer(ctx context.Context, in playerIn, emit func(*Player) error) error {
	p, err := in.Client.GetPlayer(ctx, in.Username)
	if err != nil {
		return mapErr(err)
	}
	return emit(p)
}

func getStats(ctx context.Context, in playerIn, emit func(*PlayerStats) error) error {
	s, err := in.Client.GetStats(ctx, in.Username)
	if err != nil {
		return mapErr(err)
	}
	return emit(s)
}

func listGames(ctx context.Context, in gamesIn, emit func(*Game) error) error {
	limit := in.Limit
	if limit <= 0 {
		limit = 10
	}
	games, err := in.Client.GetGames(ctx, in.Username, in.Month, limit)
	if err != nil {
		return mapErr(err)
	}
	for i := range games {
		if err := emit(&games[i]); err != nil {
			return err
		}
	}
	return nil
}

func listLeaderboard(ctx context.Context, in leaderboardIn, emit func(*Leader) error) error {
	leaderType := in.Type
	if leaderType == "" {
		leaderType = "blitz"
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 10
	}
	entries, err := in.Client.GetLeaderboard(ctx, leaderType, limit)
	if err != nil {
		return mapErr(err)
	}
	for i := range entries {
		if err := emit(&entries[i]); err != nil {
			return err
		}
	}
	return nil
}

func getCountry(ctx context.Context, in countryIn, emit func(*Country) error) error {
	c, err := in.Client.GetCountry(ctx, in.Code)
	if err != nil {
		return mapErr(err)
	}
	return emit(c)
}

// --- URI driver ---

// Classify turns any accepted input into the canonical (type, id).
func (Domain) Classify(input string) (uriType, id string, err error) {
	id = pagePath(input)
	if id == "" {
		return "", "", errs.Usage("unrecognized chesscom reference: %q", input)
	}
	return "player", id, nil
}

// Locate is the inverse: the live https URL for a (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	switch uriType {
	case "player":
		return "https://www.chess.com/member/" + strings.Trim(id, "/"), nil
	default:
		return "", errs.Usage("chesscom has no resource type %q", uriType)
	}
}

// --- helpers ---

func pagePath(input string) string {
	input = strings.TrimSpace(input)
	if u, err := url.Parse(input); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
		return strings.Trim(u.Path, "/")
	}
	return strings.Trim(input, "/")
}

func mapErr(err error) error {
	return err
}
