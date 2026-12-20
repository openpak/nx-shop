package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGameItemsOffByDefault(t *testing.T) {
	s := shopServerFor(t)
	m := decodeBody(t, shopReq(s, "GET", "/ashigaru/api/v1/game-items", naIDTokenFor(s), ""))
	if m["enabled"] != false {
		t.Fatalf("expected disabled, got %v", m)
	}
	if rec := shopReq(s, "POST", "/ashigaru/api/v1/game-items/redeem", naIDTokenFor(s), `{"game":"dst","game_ref":"x"}`); rec.Code != 503 {
		t.Fatalf("redeem off: %d", rec.Code)
	}
}

func TestGameItemsListAndRedeemThroughShopCore(t *testing.T) {
	var path, key, body string
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		path, key, body = r.URL.RequestURI(), r.Header.Get("X-Internal-Key"), string(b)
		if r.Method == "POST" {
			w.WriteHeader(402)
			w.Write([]byte(`{"code":"insufficient","balance":5}`))
			return
		}
		w.Write([]byte(`{"account":"acc","balance":120,"items":[{"game":"dst","game_ref":"pack_x","slot":"pack","name":"X Chest","price":80}]}`))
	}))
	defer core.Close()
	s := shopServerFor(t)
	s.shopCore = newShopCoreClient(core.URL, "k")
	tok := naIDTokenFor(s)
	m := decodeBody(t, shopReq(s, "GET", "/ashigaru/api/v1/game-items", tok, ""))
	if m["enabled"] != true || m["balance"] != float64(120) || m["linked"] != true || len(m["items"].([]any)) != 1 {
		t.Fatalf("list: %v", m)
	}
	if !strings.HasPrefix(path, "/v1/shop/switch/game-items?subject=0123456789abcdef") || key != "k" {
		t.Fatalf("relay: %s %s", path, key)
	}
	rec := shopReq(s, "POST", "/ashigaru/api/v1/game-items/redeem", tok, `{"game":"dst","game_ref":"pack_x","expected_price":80,"trans_id":"t1"}`)
	if rec.Code != 402 || !strings.Contains(body, `"subject":"0123456789abcdef"`) || !strings.Contains(body, `"expected_price":80`) {
		t.Fatalf("redeem: %d %s", rec.Code, body)
	}
	if rec := shopReq(s, "POST", "/ashigaru/api/v1/game-items/redeem", "", `{"game":"dst","game_ref":"pack_x"}`); rec.Code != 401 {
		t.Fatalf("anonymous redeem: %d", rec.Code)
	}
}

func TestGameItemArtRelay(t *testing.T) {
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/shop/switch/game-items/dst-pack-x/art" || r.Header.Get("X-Internal-Key") != "k" {
			w.WriteHeader(404)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Write([]byte("PNG"))
	}))
	defer core.Close()
	s := shopServerFor(t)
	if rec := shopReq(s, "GET", "/ashigaru/api/v1/game-items/dst-pack-x/art", "", ""); rec.Code != 404 {
		t.Fatalf("off: %d", rec.Code)
	}
	s.shopCore = newShopCoreClient(core.URL, "k")
	rec := shopReq(s, "GET", "/ashigaru/api/v1/game-items/dst-pack-x/art", "", "")
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/png" || rec.Body.String() != "PNG" {
		t.Fatalf("art: %d %q", rec.Code, rec.Body.String())
	}
	if rec := shopReq(s, "GET", "/ashigaru/api/v1/game-items/nope/art", "", ""); rec.Code != 404 {
		t.Fatalf("missing: %d", rec.Code)
	}
	// An item with no art of its own is not dressed up with the game's icon; the game's icon heads its section.
	icon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/titles/icon/010090100E334000" || r.URL.Path == "/titles/icon/0100A9E01AE9A000" {
			w.Header().Set("Content-Type", "image/jpeg")
			w.Write([]byte("JPG"))
			return
		}
		w.WriteHeader(404)
	}))
	defer icon.Close()
	t.Setenv("NX_SHOP_ICON_BASE", icon.URL)
	if rec := shopReq(s, "GET", "/ashigaru/api/v1/game-items/other/art", "", ""); rec.Code != 404 {
		t.Fatalf("no icon stand-in: %d", rec.Code)
	}
	if rec := shopReq(s, "GET", "/ashigaru/api/v1/game-items/icon?game=dst", "", ""); rec.Code != 200 || rec.Body.String() != "JPG" {
		t.Fatalf("game icon dst: %d %q", rec.Code, rec.Body.String())
	}
	if rec := shopReq(s, "GET", "/ashigaru/api/v1/game-items/icon?game=stumble-guys", "", ""); rec.Code != 200 || rec.Body.String() != "JPG" {
		t.Fatalf("game icon stumble-guys: %d %q", rec.Code, rec.Body.String())
	}
}

func TestGameItemsPaginationFilteringAndSearch(t *testing.T) {
	var seenPaths []string
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenPaths = append(seenPaths, r.URL.RequestURI())
		all := []gameShopItem{
			{Item: "fg-1", Art: true, Game: "fall-guys", GameRef: "c1", Slot: "colour", Name: "Sunset", Price: 40},
			{Item: "fg-2", Art: false, Game: "fall-guys", GameRef: "c2", Slot: "colour", Name: "No Art", Price: 40},
			{Item: "fg-3", Art: true, Game: "fall-guys", GameRef: "c3", Slot: "colour", Name: "Ocean", Price: 60},
			{Item: "s3-1", Art: true, Game: "splatoon-3", GameRef: "hat_1", Slot: "gear", Name: "Ink Cap", Price: 100},
			{Item: "custom-1", Art: true, Game: "new-game", GameRef: "x1", Slot: "skin", Name: "Mystery Skin", Price: 50},
		}
		g := r.URL.Query().Get("game")
		out := []gameShopItem{}
		for _, it := range all {
			if g == "" || it.Game == g {
				out = append(out, it)
			}
		}
		writeJSON(w, 200, map[string]any{"account": "acc", "balance": 250, "items": out})
	}))
	defer core.Close()

	s := shopServerFor(t)
	s.shopCore = newShopCoreClient(core.URL, "k")
	tok := naIDTokenFor(s)

	// Summary request for Home: has_art=1&limit=2 returns only 2 art items plus full game summary.
	m := decodeBody(t, shopReq(s, "GET", "/ashigaru/api/v1/game-items?limit=2&has_art=1", tok, ""))
	if m["total"] != float64(4) || m["offset"] != float64(0) {
		t.Fatalf("summary total/offset: %v", m)
	}
	items := m["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("expected 2 art items, got %d", len(items))
	}
	games := m["games"].([]any)
	if len(games) != 3 {
		t.Fatalf("expected 3 games in summary, got %v", games)
	}
	// Alphabetical by display name: Fall Guys, New Game, Splatoon 3.
	g0 := games[0].(map[string]any)
	g1 := games[1].(map[string]any)
	g2 := games[2].(map[string]any)
	if g0["game"] != "fall-guys" || g0["name"] != "Fall Guys" || g0["count"] != float64(3) || g0["icon"] != true {
		t.Fatalf("unexpected game[0]: %v", g0)
	}
	if g1["game"] != "new-game" || g1["name"] != "New Game" || g1["count"] != float64(1) {
		t.Fatalf("unexpected game[1]: %v", g1)
	}
	if _, hasIcon := g1["icon"]; hasIcon {
		t.Fatalf("unknown game should not advertise icon: %v", g1)
	}
	if g2["game"] != "splatoon-3" || g2["name"] != "Splatoon 3" || g2["count"] != float64(1) || g2["icon"] != true {
		t.Fatalf("unexpected game[2]: %v", g2)
	}

	// Single-game paged request forwards &game= to shop-core and slices offset/limit.
	m = decodeBody(t, shopReq(s, "GET", "/ashigaru/api/v1/game-items?game=fall-guys&offset=1&limit=2", tok, ""))
	if !strings.Contains(seenPaths[len(seenPaths)-1], "&game=fall-guys") {
		t.Fatalf("expected game param forwarded to shop-core, got %q", seenPaths[len(seenPaths)-1])
	}
	if m["total"] != float64(3) || m["offset"] != float64(1) {
		t.Fatalf("paged total/offset: %v", m)
	}
	items = m["items"].([]any)
	if len(items) != 2 || items[0].(map[string]any)["item"] != "fg-2" || items[1].(map[string]any)["item"] != "fg-3" {
		t.Fatalf("unexpected paged items: %v", items)
	}

	// Out-of-range offset returns empty slice, never nil or error.
	m = decodeBody(t, shopReq(s, "GET", "/ashigaru/api/v1/game-items?game=fall-guys&offset=99&limit=25", tok, ""))
	if len(m["items"].([]any)) != 0 || m["total"] != float64(3) {
		t.Fatalf("out of range offset: %v", m)
	}

	// Search query matches by item name and by game display name (case-insensitive).
	m = decodeBody(t, shopReq(s, "GET", "/ashigaru/api/v1/game-items?q=splatoon&limit=10", tok, ""))
	items = m["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["item"] != "s3-1" {
		t.Fatalf("search by game name: %v", items)
	}
	m = decodeBody(t, shopReq(s, "GET", "/ashigaru/api/v1/game-items?q=ocean&limit=10", tok, ""))
	items = m["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["item"] != "fg-3" {
		t.Fatalf("search by item name: %v", items)
	}
}

func TestGameItemsHostedIconsAndStorefrontHTML(t *testing.T) {
	icon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, meta := range gameMeta {
			if r.URL.Path == "/titles/icon/"+meta.TitleID {
				w.Header().Set("Content-Type", "image/jpeg")
				w.Write([]byte("JPG-" + meta.TitleID))
				return
			}
		}
		w.WriteHeader(404)
	}))
	defer icon.Close()
	t.Setenv("NX_SHOP_ICON_BASE", icon.URL)

	s := shopServerFor(t)
	s.shopCore = newShopCoreClient(icon.URL, "k")
	for _, slug := range []string{"fall-guys", "splatoon-3", "astroneer", "among-us", "super-animal-royale", "minecraft", "hello-kitty-island-adventure"} {
		rec := shopReq(s, "GET", "/ashigaru/api/v1/game-items/icon?game="+slug, "", "")
		if rec.Code != 200 || !strings.HasPrefix(rec.Body.String(), "JPG-") {
			t.Fatalf("icon for %s: %d %q", slug, rec.Code, rec.Body.String())
		}
	}

	// Storefront HTML must inject GAMES/GAMEICONS, use paged game-items API, and avoid global inline onerror GIFTBOX.
	html := storePage()
	for _, want := range []string{
		`var GAMES=`,
		`"fall-guys":"Fall Guys"`,
		`"splatoon-3":"Splatoon 3"`,
		`/game-items?limit=5&has_art=1`,
		`GI_PAGE=25`,
		`app.addEventListener('error'`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("storePage missing %q", want)
		}
	}
	if strings.Contains(html, `onerror="this.outerHTML=GIFTBOX"`) {
		t.Errorf("storePage still contains closure-scoped inline onerror GIFTBOX handler")
	}
}
