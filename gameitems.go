package main

// Game items for Rewards points (card #148). The shop lists a game's cosmetics (for example the Don't
// Starve Together Wilson packs) next to its homebrew and unlocks them for Rewards points. It is an
// adapter: shop-core relays to the one Rewards ledger, so this shop, the website and the games' own
// shops spend the same points. Points only, never money. Off (no shop-core configured) the list is
// empty and the shop shows nothing new.

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const maxGameItemsLimit = 200

type gameMetaEntry struct {
	Name    string
	TitleID string
}

// gameMeta maps hosted Rewards game slugs to their display names and Switch title IDs
// (the website draws the same title icons via /titles/icon/<id>).
var gameMeta = map[string]gameMetaEntry{
	"among-us":                     {Name: "Among Us", TitleID: "0100B0C013912000"},
	"astroneer":                    {Name: "ASTRONEER", TitleID: "0100E63013E60000"},
	"crash-team-racing":            {Name: "Crash Team Racing Nitro-Fueled", TitleID: "0100F9F00C696000"},
	"dst":                          {Name: "Don't Starve Together", TitleID: "010090100E334000"},
	"fall-guys":                    {Name: "Fall Guys", TitleID: "0100C3C015738000"},
	"hello-kitty-island-adventure": {Name: "Hello Kitty Island Adventure", TitleID: "010027901C89C000"},
	"minecraft":                    {Name: "Minecraft", TitleID: "0100D71004694000"},
	"splatoon-2":                   {Name: "Splatoon 2", TitleID: "0100F8F0000A2000"},
	"splatoon-3":                   {Name: "Splatoon 3", TitleID: "0100C2500FC20000"},
	"stumble-guys":                 {Name: "Stumble Guys", TitleID: "0100A9E01AE9A000"},
	"super-animal-royale":          {Name: "Super Animal Royale", TitleID: "0100DB3011E8C000"},
}

func gameDisplayName(slug string) string {
	if m, ok := gameMeta[slug]; ok && m.Name != "" {
		return m.Name
	}
	parts := strings.FieldsFunc(slug, func(r rune) bool { return r == '-' || r == '_' })
	for i, p := range parts {
		if p != "" {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	if len(parts) == 0 {
		return strings.ToUpper(slug)
	}
	return strings.Join(parts, " ")
}

func shopGamesJS() string {
	names := make(map[string]string, len(gameMeta))
	icons := make(map[string]bool, len(gameMeta))
	for k, v := range gameMeta {
		names[k] = v.Name
		if v.TitleID != "" {
			icons[k] = true
		}
	}
	nb, _ := json.Marshal(names)
	ib, _ := json.Marshal(icons)
	return "var GAMES=" + string(nb) + ",GAMEICONS=" + string(ib) + ";\n"
}

type gameShopItem struct {
	Item    string   `json:"item,omitempty"`
	Art     bool     `json:"art,omitempty"`
	Game    string   `json:"game"`
	GameRef string   `json:"game_ref"`
	Slot    string   `json:"slot,omitempty"`
	Name    string   `json:"name"`
	Price   int      `json:"price"`
	Owned   bool     `json:"owned,omitempty"`
	Locked  []string `json:"locked,omitempty"`
}

type gameShopSummary struct {
	Game  string `json:"game"`
	Name  string `json:"name"`
	Count int    `json:"count"`
	Icon  bool   `json:"icon,omitempty"`
}

type shopCoreClient struct {
	base, key string
	hc        *http.Client
}

func newShopCoreClient(base, key string) *shopCoreClient {
	if base == "" || key == "" {
		return nil
	}
	return &shopCoreClient{base: strings.TrimRight(base, "/"), key: key, hc: &http.Client{Timeout: 10 * time.Second}}
}

func (c *shopCoreClient) do(r *http.Request, method, path string, body any) (int, []byte, error) {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(r.Context(), method, c.base+path, rd)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("X-Internal-Key", c.key)
	req.Header.Set("X-Shop-Actor", "nx-shop")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	return resp.StatusCode, b, err
}

// shopGameItems answers GET /ashigaru/api/v1/game-items: {enabled, balance, linked, total, offset, games, items}.
// Optional query parameters keep Switch WebApplet payloads small: game=<slug>, q=<search>, has_art=1,
// offset=<n>, limit=<n> (capped at 200; omitted returns all items for backwards compatibility).
// Not configured: {enabled:false, items:[]}, so the page hides the section.
func (s *server) shopGameItems(w http.ResponseWriter, r *http.Request, baasUser string) {
	if s.shopCore == nil {
		writeJSON(w, 200, map[string]any{"enabled": false, "items": []any{}})
		return
	}
	subject := baasUser
	if subject == "" {
		subject = "-"
	}
	q := r.URL.Query()
	gameFilter := strings.TrimSpace(q.Get("game"))
	if gameFilter == "all" {
		gameFilter = ""
	}
	search := strings.ToLower(strings.TrimSpace(q.Get("q")))
	hasArt := q.Get("has_art") == "1" || strings.EqualFold(q.Get("has_art"), "true")
	offset, _ := strconv.Atoi(q.Get("offset"))
	if offset < 0 {
		offset = 0
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit < 0 {
		limit = 0
	}
	if limit > maxGameItemsLimit {
		limit = maxGameItemsLimit
	}

	corePath := "/v1/shop/switch/game-items?subject=" + url.QueryEscape(subject)
	if gameFilter != "" {
		corePath += "&game=" + url.QueryEscape(gameFilter)
	}
	code, b, err := s.shopCore.do(r, "GET", corePath, nil)
	if err != nil || code != 200 {
		log.Printf("%s game items: shop-core status %d err %v", logPrefix, code, err)
		writeJSON(w, 200, map[string]any{"enabled": false, "items": []any{}})
		return
	}
	var in struct {
		Account string         `json:"account"`
		Balance int64          `json:"balance"`
		Items   []gameShopItem `json:"items"`
	}
	if json.Unmarshal(b, &in) != nil {
		writeJSON(w, 200, map[string]any{"enabled": false, "items": []any{}})
		return
	}

	counts := map[string]int{}
	for _, it := range in.Items {
		if it.Game != "" {
			counts[it.Game]++
		}
	}
	games := make([]gameShopSummary, 0, len(counts))
	for g, n := range counts {
		games = append(games, gameShopSummary{
			Game:  g,
			Name:  gameDisplayName(g),
			Count: n,
			Icon:  gameMeta[g].TitleID != "",
		})
	}
	sort.Slice(games, func(i, j int) bool {
		if games[i].Name != games[j].Name {
			return games[i].Name < games[j].Name
		}
		return games[i].Game < games[j].Game
	})

	filtered := make([]gameShopItem, 0, len(in.Items))
	for _, it := range in.Items {
		if gameFilter != "" && it.Game != gameFilter {
			continue
		}
		if hasArt && (!it.Art || it.Item == "") {
			continue
		}
		if search != "" {
			hay := strings.ToLower(it.Name + " " + gameDisplayName(it.Game) + " " + it.Game)
			if !strings.Contains(hay, search) {
				continue
			}
		}
		filtered = append(filtered, it)
	}
	total := len(filtered)
	paged := []gameShopItem{}
	if offset < len(filtered) {
		end := len(filtered)
		if limit > 0 && offset+limit < end {
			end = offset + limit
		}
		paged = filtered[offset:end]
	}

	writeJSON(w, 200, map[string]any{
		"enabled": true,
		"linked":  in.Account != "",
		"balance": in.Balance,
		"total":   total,
		"offset":  offset,
		"games":   games,
		"items":   paged,
	})
}

// shopGameRedeem answers POST /ashigaru/api/v1/game-items/redeem {game, game_ref, expected_price, trans_id}. The
// ledger's answer and status pass through: 200 {balance}, 402 insufficient, 409 owned | price_mismatch | not_for_sale,
// 404 not linked to an OpenPak account.
func (s *server) shopGameRedeem(w http.ResponseWriter, r *http.Request, baasUser string, body []byte) {
	if s.shopCore == nil {
		writeJSON(w, 503, map[string]any{"error": map[string]any{"code": "3001", "message": "game items are not available"}})
		return
	}
	if baasUser == "" {
		writeJSON(w, 401, map[string]any{"error": map[string]any{"code": "1002", "message": "account identity required"}})
		return
	}
	var in struct {
		Game          string `json:"game"`
		GameRef       string `json:"game_ref"`
		ExpectedPrice *int   `json:"expected_price"`
		TransID       string `json:"trans_id"`
	}
	if json.Unmarshal(body, &in) != nil || in.Game == "" || in.GameRef == "" {
		writeJSON(w, 400, map[string]any{"error": map[string]any{"code": "1001", "message": "game and game_ref are required"}})
		return
	}
	out := map[string]any{"subject": baasUser, "game": in.Game, "game_ref": in.GameRef, "trans_id": in.TransID}
	if in.ExpectedPrice != nil {
		out["expected_price"] = *in.ExpectedPrice
	}
	code, b, err := s.shopCore.do(r, "POST", "/v1/shop/switch/game-items/redeem", out)
	if err != nil {
		log.Printf("%s game redeem: shop-core err %v", logPrefix, err)
		writeJSON(w, 502, map[string]any{"error": map[string]any{"code": "3002", "message": "the points ledger did not answer"}})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	w.Write(b)
}

var gameIcons sync.Map // game -> iconBlob

type iconBlob struct {
	ct   string
	data []byte
}

// shopGameItemArt answers GET /ashigaru/api/v1/game-items/{item}/art: the pack's own picture from the ledger (through
// shop-core). Every item has one; 404 when the ledger holds none. Public like the catalog icons.
func (s *server) shopGameItemArt(w http.ResponseWriter, r *http.Request, item string) {
	if s.shopCore == nil || item == "" || strings.ContainsAny(item, "/?#% ") {
		http.NotFound(w, r)
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), "GET", s.shopCore.base+"/v1/shop/switch/game-items/"+url.PathEscape(item)+"/art", nil)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	req.Header.Set("X-Internal-Key", s.shopCore.key)
	resp, err := s.shopCore.hc.Do(req)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode != 200 || len(data) == 0 {
		http.NotFound(w, r)
		return
	}
	writeArt(w, resp.Header.Get("Content-Type"), data)
}

// shopGameIcon answers GET /ashigaru/api/v1/game-items/icon?game=: the game's own icon for its section header.
func (s *server) shopGameIcon(w http.ResponseWriter, r *http.Request) {
	g := r.URL.Query().Get("game")
	id := gameMeta[g].TitleID
	if s.shopCore == nil || id == "" {
		http.NotFound(w, r)
		return
	}
	if v, ok := gameIcons.Load(g); ok {
		b := v.(iconBlob)
		writeArt(w, b.ct, b.data)
		return
	}
	base := getenv("NX_SHOP_ICON_BASE", "https://openpak.org")
	rq, _ := http.NewRequestWithContext(r.Context(), "GET", strings.TrimRight(base, "/")+"/titles/icon/"+id, nil)
	resp, err := s.shopCore.hc.Do(rq)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	ct := resp.Header.Get("Content-Type")
	if resp.StatusCode != 200 || !strings.HasPrefix(ct, "image/") || len(data) == 0 {
		http.NotFound(w, r)
		return
	}
	gameIcons.Store(g, iconBlob{ct, data})
	writeArt(w, ct, data)
}

func writeArt(w http.ResponseWriter, ct string, data []byte) {
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write(data)
}
