package main

// The OpenPak storefront on the native shop applet's hosts (SHP-01/02).
//
// On 22.5.0 the shop is not the old LibAppletOff page on bugyo: qlaunch hands LibAppletShop a
// scene query, and systemWeb (EcUsage) opens https://hac.<env>.savanna.srv.nintendo.net/<scene
// path> [firmware, systemWeb 0100000000001042: "https://hac.%.savanna.srv", the scene-to-path
// table and the eshop_hac_urls allowlist]. `ashigaru` does not occur anywhere in 22.5.0; the
// bugyo /ashigaru/ pages stay as an alias because older firmware and the public research
// (kinnay's eShop-Applet-(Switch) wiki page, accessed 2026-09-11) use them.
//
// Scene paths served on savanna: /top[?landing_page=], /detail/<id>,
// /detail/application_items/<id>/{dlc_items,ticket_item_groups,consumable_item_groups,
// manage_subscriptions}, /catalog_tickets/<id>, /search/result/conditions, /my[?tab=],
// /membership, /redeem/input and /shelf (the "list" scene). Every one renders the same
// storefront, which reads its own location to pick the view. Query parameters the applet adds
// (mode, dst_app_id, dst_nsuid, news_id, edition, pwl_reason, pwl_app_id, ...) are accepted
// and ignored unless the view can use them. Leaving the shop is a navigation to eshop://success,
// the callback URL qlaunch passes and checks.
//
// The page reaches the console through window.nx. The 22.5.0 systemWeb binary names the
// functions (requestNaIdToken, setNsaIdTokenAvailableCallback, requestSyncRights,
// requestDownloadTaskListOnEnd, ...) but not which object carries each one, nor any argument
// or callback shape. So the pages look each name up on window.nx.shop, window.nx.ec,
// window.nx.account, window.nx.lhub and window.nx in turn, the diagnostic page (SHP-01)
// reports where each one was found, and the storefront (SHP-02) degrades honestly where one
// is absent. Nothing here claims a native install happened.

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
)

type shopUI struct {
	mu sync.Mutex
	// diag keeps the last 32 bridge diagnostics the pages reported, for the review
	// evidence trail. Diagnostics are memory-only: they describe one console session.
	diag [][2]any
}

func (s *server) shopDiag() *shopUI {
	if s.shopUI == nil {
		s.shopUI = &shopUI{}
	}
	return s.shopUI
}

func (s *server) shopHandler(w http.ResponseWriter, r *http.Request, body []byte) {
	if s.shop == nil {
		s.shop = newShopState("")
	}
	p := r.URL.Path
	switch {
	case p == "/ashigaru" || p == "/ashigaru/":
		if reason := s.inGameUnavailableReason(r); reason != "" {
			log.Printf("[shop] bugyo unsupported in-game/DLC scene %s query=%q reason=%s ua=%q", p, r.URL.RawQuery, reason, r.UserAgent())
			s.shopUnavailablePage(w, r, reason)
			return
		}
		s.shopEntryPage(w, r)
	case p == "/ashigaru/diag":
		s.shopDiagPage(w, r)
	case p == "/ashigaru/api/v1/diag" && r.Method == "POST":
		s.shopDiagReport(w, r, body)
	case strings.HasPrefix(p, "/ashigaru/api/v1/"):
		s.shopAPI(w, r, body)
	case strings.HasPrefix(p, "/ashigaru/icon/"):
		s.shopIcon(w, r)
	case strings.HasPrefix(p, "/ashigaru/screen/"):
		s.shopScreen(w, r)
	default:
		// The applet asks for favicons and (on the real store) many more paths.
		// Record rather than 404 silently: SHP-01 wants the actual request sequence.
		dump(r, body, "!! SHOP unhandled shop path")
		http.NotFound(w, r)
	}
}

// savanna serves hac.<env>.savanna.srv.nintendo.net, where 22.5.0's systemWeb opens the
// shop. Scene paths render the storefront; /ashigaru/* (the page's own API, icons and the
// diagnostic page) is shared with bugyo so both hosts run one implementation.
func (s *server) savanna(w http.ResponseWriter, r *http.Request, body []byte) {
	p := r.URL.Path
	if strings.HasPrefix(p, "/ashigaru") {
		s.shopHandler(w, r, body)
		return
	}
	if savannaScene(p) {
		// The applet's query is recorded in full once per page load: which scene and
		// parameters qlaunch sends is still a hardware question (report, eShop "Needs
		// hardware" 1).
		log.Printf("[shop] savanna scene %s query=%q ua=%q", p, r.URL.RawQuery, r.UserAgent())
		if s.shop == nil {
			s.shop = newShopState("")
		}
		if reason := s.inGameUnavailableReason(r); reason != "" {
			log.Printf("[shop] savanna unsupported in-game/DLC scene %s query=%q reason=%s", p, r.URL.RawQuery, reason)
			s.shopUnavailablePage(w, r, reason)
			return
		}
		s.shopEntryPage(w, r)
		return
	}
	dump(r, body, "!! SHOP unhandled savanna path")
	http.NotFound(w, r)
}

// isSystemOrZeroTitleID reports whether id is empty, all zeroes, or a Switch system
// title/applet id (0100000000000000..010000000000ffff, e.g. qlaunch 0100000000001000).
func isSystemOrZeroTitleID(id string) bool {
	id = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(id)), "0x")
	if id == "" || strings.Trim(id, "0") == "" {
		return true
	}
	return len(id) == 16 && strings.HasPrefix(id, "010000000000")
}

// inGameUnavailableReason returns a non-empty reason key when a shop request is an
// in-game / Nintendo eShop DLC, add-on, ticket, subscription, or unlisted-title request
// rather than a normal OpenPak storefront visit. Those requests show a dedicated notice
// explaining that OpenPak does not support DLC or commercial purchases, with a button
// that cleanly exits the shop applet back to the game.
func (s *server) inGameUnavailableReason(r *http.Request) string {
	p := strings.TrimSuffix(r.URL.Path, "/")
	q := r.URL.Query()

	// Dedicated Nintendo add-on / DLC / consumable / subscription / catalog-ticket paths.
	if strings.HasPrefix(p, "/detail/application_items/") {
		return "application_items"
	}
	if strings.HasPrefix(p, "/catalog_tickets/") {
		return "catalog_tickets"
	}

	// Legacy bugyo /ashigaru/ scene query parameters for DLC / consumables / subscriptions / tickets.
	scene := strings.ToLower(strings.TrimSpace(q.Get("scene")))
	switch scene {
	case "add_on_content_list", "dlc_items", "dlc", "add_on_content",
		"consumable_service_item_list", "consumable_item_groups",
		"subscription_list", "manage_subscriptions",
		"ticket_item_groups", "catalog_ticket", "catalog_tickets":
		return "scene:" + scene
	}

	// Membership and redeem-code scenes keep their own specific messages in the storefront.
	if p == "/membership" || p == "/redeem/input" {
		return ""
	}

	// Direct product detail path (/detail/<id>): serve the storefront only if the
	// requested ID is an OpenPak catalog title; retail game IDs and Nintendo NSUIDs
	// (such as DLC packs) get the unavailable notice instead of falling back to Home.
	if rest, ok := strings.CutPrefix(p, "/detail/"); ok && rest != "" {
		id := strings.TrimSpace(strings.SplitN(rest, "/", 2)[0])
		if id != "" && s.shop != nil && s.shop.listed(id) != nil {
			return ""
		}
		return "unlisted_detail"
	}

	// Nintendo NSUID target (e.g. ?dst_nsuid=70050000003941): OpenPak never distributes
	// commercial games or DLC identified by Nintendo NSUIDs.
	if strings.TrimSpace(q.Get("dst_nsuid")) != "" || strings.TrimSpace(q.Get("nsuid")) != "" {
		return "dst_nsuid"
	}

	// Explicit destination application ID: open the storefront only if it is in OpenPak's
	// catalog; otherwise it targets a commercial game or DLC.
	for _, key := range []string{"dst_app_id", "app_id", "application_id"} {
		if id := strings.TrimSpace(q.Get(key)); id != "" {
			if s.shop != nil && s.shop.listed(id) != nil {
				return ""
			}
			return "unlisted_" + key
		}
	}

	// In-game overlay launch indicators: mode=mini (used when a running game opens the
	// eShop overlay) or src_app_id naming a non-system, non-catalog title (a retail game).
	if strings.EqualFold(strings.TrimSpace(q.Get("mode")), "mini") {
		return "mode_mini"
	}
	if src := strings.TrimSpace(q.Get("src_app_id")); src != "" && !isSystemOrZeroTitleID(src) {
		if s.shop == nil || s.shop.listed(src) == nil {
			return "src_app_id"
		}
	}

	return ""
}

// savannaScene reports whether p is one of the scene paths systemWeb builds from a shop
// query [firmware, systemWeb ConvertEcSceneQueryToPathname].
func savannaScene(p string) bool {
	p = strings.TrimSuffix(p, "/")
	switch p {
	case "", "/top", "/search/result/conditions", "/my", "/membership", "/redeem/input", "/shelf":
		return true
	}
	for _, prefix := range []string{"/detail/", "/catalog_tickets/"} {
		if rest, ok := strings.CutPrefix(p, prefix); ok && rest != "" {
			return true
		}
	}
	return false
}

// ---------- catalog / acquisition / task API (OpenPak-owned protocol) ----------

func (s *server) shopLang(r *http.Request) string {
	lang := r.URL.Query().Get("lang")
	if lang == "" {
		lang = "en-US"
	}
	return lang
}

func (s *server) shopAPI(w http.ResponseWriter, r *http.Request, body []byte) {
	p := strings.TrimPrefix(r.URL.Path, "/ashigaru/api/v1")
	lang := s.shopLang(r)
	account, _ := s.shopPrincipal(r)

	switch {
	case p == "/me/avatar" && r.Method == "GET":
		// The signed-in user's picture for the corner of the storefront: the same one
		// the console's profile shows, served on the shop's own origin.
		_, baasUser := s.shopPrincipal(r)
		if baasUser == "" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		s.serveAvatar(w, r, baasUser)
		return
	case p == "/game-items/icon" && r.Method == "GET":
		s.shopGameIcon(w, r)
	case strings.HasPrefix(p, "/game-items/") && strings.HasSuffix(p, "/art") && r.Method == "GET":
		s.shopGameItemArt(w, r, strings.TrimSuffix(strings.TrimPrefix(p, "/game-items/"), "/art"))
	case p == "/game-items" && r.Method == "GET":
		_, baasUser := s.shopPrincipal(r)
		s.shopGameItems(w, r, baasUser)
	case p == "/game-items/redeem" && r.Method == "POST":
		_, baasUser := s.shopPrincipal(r)
		s.shopGameRedeem(w, r, baasUser, body)
	case p == "/catalog" && r.Method == "GET":
		owned := map[string]*ShopEntitlement{}
		if account != "" {
			owned = s.shop.ownedTitles(account)
		}
		s.shop.mu.Lock()
		items := []map[string]any{}
		for _, t := range s.shop.Catalog {
			if t.Unpublished {
				continue
			}
			tx := t.text(lang)
			item := map[string]any{
				"title_id": t.TitleID, "name": tx.Name, "publisher": t.Publisher,
				"category": t.Category, "size_bytes": t.SizeBytes, "version": t.Version,
				"version_label": t.VersionLabel, "updated_at": t.UpdatedAt,
				"released_at": t.ReleasedAt, "revised_at": t.RevisedAt,
				"icon": iconURL(t),
			}
			if account != "" {
				if e := owned[t.TitleID]; e != nil {
					item["ownership"] = "owned"
					item["version_owned"] = e.Version
				} else {
					item["ownership"] = "not_owned"
				}
			}
			items = append(items, item)
		}
		s.shop.mu.Unlock()
		writeJSON(w, 200, map[string]any{"count": len(items), "titles": items, "lang": lang})

	case strings.HasPrefix(p, "/catalog/") && !strings.HasSuffix(p, "/acquire") && r.Method == "GET":
		tid := strings.TrimPrefix(p, "/catalog/")
		t := s.shop.listed(tid)
		if t == nil {
			writeJSON(w, 404, map[string]any{"error": map[string]any{"code": "2001", "message": "no such title"}})
			return
		}
		tx := t.text(lang)
		detail := map[string]any{
			"title_id": t.TitleID, "name": tx.Name, "description": tx.Description,
			"publisher": t.Publisher, "category": t.Category, "size_bytes": t.SizeBytes,
			"version": t.Version, "version_label": t.VersionLabel,
			"compatibility": t.Compatibility, "languages": t.Languages,
			"icon": iconURL(t), "screenshots": screenURLs(t),
			"distribution": t.Distribution, "updated_at": t.UpdatedAt, "changelog": t.Changelog,
			"released_at": t.ReleasedAt, "revised_at": t.RevisedAt,
		}
		if account != "" {
			ownership := "not_owned"
			if e := s.shop.entitlementFor(account, tid); e != nil {
				if e.Status == "active" {
					ownership = "owned"
					detail["version_owned"] = e.Version
				} else {
					ownership = "revoked"
				}
			}
			detail["ownership"] = ownership
		}
		writeJSON(w, 200, detail)

	case p == "/ownership" && r.Method == "GET":
		if account == "" {
			writeJSON(w, 401, map[string]any{"error": map[string]any{"code": "1002", "message": "account identity required"}})
			return
		}
		items := []map[string]any{}
		for _, e := range s.shop.ownedTitles(account) {
			items = append(items, map[string]any{
				"title_id": e.TitleID, "elicense_id": e.ELicenseID, "rights_id": e.RightsID,
				"version": e.Version, "status": e.Status, "created_at": e.CreatedAt,
			})
		}
		writeJSON(w, 200, map[string]any{"entitlements": items})

	case strings.HasPrefix(p, "/catalog/") && strings.HasSuffix(p, "/acquire") && r.Method == "POST":
		tid := strings.TrimSuffix(strings.TrimPrefix(p, "/catalog/"), "/acquire")
		s.shopAcquire(w, r, tid)

	case p == "/tasks" && r.Method == "GET":
		if account == "" {
			writeJSON(w, 401, map[string]any{"error": map[string]any{"code": "1002", "message": "account identity required"}})
			return
		}
		items := []map[string]any{}
		for _, t := range s.shop.tasksFor(account) {
			items = append(items, map[string]any{
				"id": t.ID, "title_id": t.TitleID, "version": t.Version, "state": t.State,
				"fail_reason": t.FailReason, "created_at": t.CreatedAt, "updated_at": t.UpdatedAt,
			})
		}
		writeJSON(w, 200, map[string]any{"tasks": items})
	case p == "/tasks" && r.Method == "POST":
		if account == "" {
			writeJSON(w, 401, map[string]any{"error": map[string]any{"code": "1002", "message": "account identity required"}})
			return
		}
		var in struct {
			TitleID string `json:"title_id"`
		}
		json.Unmarshal(body, &in)
		e := s.shop.entitlementFor(account, in.TitleID)
		if e == nil || e.Status != "active" {
			// No false ownership: a task for an unowned (or revoked) title is refused.
			writeJSON(w, 403, map[string]any{"error": map[string]any{"code": "2003", "message": "no active entitlement for this title"}})
			return
		}
		t, err := s.shop.createTask(account, in.TitleID)
		if err != nil {
			writeJSON(w, 404, map[string]any{"error": map[string]any{"code": "2001", "message": "no such title"}})
			return
		}
		writeJSON(w, 200, map[string]any{"id": t.ID, "title_id": t.TitleID, "version": t.Version, "state": t.State})

	case strings.HasPrefix(p, "/tasks/") && strings.HasSuffix(p, "/progress") && r.Method == "POST":
		// The storefront's own progress channel (OpenPak protocol): the page mirrors what
		// it observed — the applet's download-task callbacks — into the server's task
		// projection. This records the page's observation; it is not the native install
		// itself, and the review ledger says so (SHP-04).
		id := strings.TrimSuffix(strings.TrimPrefix(p, "/tasks/"), "/progress")
		if account == "" {
			writeJSON(w, 401, map[string]any{"error": map[string]any{"code": "1002", "message": "account identity required"}})
			return
		}
		var in struct {
			State string `json:"state"`
		}
		json.Unmarshal(body, &in)
		switch in.State {
		case "downloading", "paused", "completed":
			if t := s.shop.updateTask(id, account, in.State, ""); t != nil {
				writeJSON(w, 200, map[string]any{"id": t.ID, "state": t.State})
				return
			}
			writeJSON(w, 404, map[string]any{"error": map[string]any{"code": "2004", "message": "no such open task"}})
		default:
			writeJSON(w, 400, map[string]any{"error": map[string]any{"code": "2005", "message": "state must be downloading, paused or completed"}})
		}

	case strings.HasPrefix(p, "/tasks/") && strings.HasSuffix(p, "/cancel") && r.Method == "POST":
		id := strings.TrimSuffix(strings.TrimPrefix(p, "/tasks/"), "/cancel")
		if account == "" {
			writeJSON(w, 401, map[string]any{"error": map[string]any{"code": "1002", "message": "account identity required"}})
			return
		}
		if t := s.shop.updateTask(id, account, "canceled", ""); t != nil {
			writeJSON(w, 200, map[string]any{"id": t.ID, "state": t.State})
			return
		}
		writeJSON(w, 404, map[string]any{"error": map[string]any{"code": "2004", "message": "no such open task"}})
	default:
		dump(r, body, "!! SHOP unhandled api path")
		writeJSON(w, 404, map[string]any{"error": map[string]any{"code": "1001", "message": "api not found"}})
	}
}

// shopAcquire is the acquisition gate (SHP-03): authenticated, idempotent, durable.
// Repeating the call — including after a restart — returns the same elicense id.
func (s *server) shopAcquire(w http.ResponseWriter, r *http.Request, tid string) {
	account, baasUser := s.shopPrincipal(r)
	if account == "" {
		writeJSON(w, 401, map[string]any{"error": map[string]any{"code": "1002", "message": "account identity required"}})
		return
	}
	device := s.deviceIdentity(r)
	title := s.shop.listed(tid)
	if title == nil {
		writeJSON(w, 404, map[string]any{"error": map[string]any{"code": "2001", "message": "no such title"}})
		return
	}
	e, created, err := s.shop.acquire(account, baasUser, tid, device, title.Version)
	if err != nil {
		writeJSON(w, 404, map[string]any{"error": map[string]any{"code": "2001", "message": "no such title"}})
		return
	}
	log.Printf("[shop] acquire: account %s title %s -> elicense %s (device %s, new=%v)", account, tid, e.ELicenseID, device, created)
	writeJSON(w, 200, map[string]any{
		"title_id": e.TitleID, "elicense_id": e.ELicenseID, "rights_id": e.RightsID,
		"version": e.Version, "status": e.Status, "already_owned": !created,
	})
}

// screenURLs lists a title's screenshots as the page loads them: hosted files by slot under
// /ashigaru/screen/, anything else (an operator's URL) as given.
func screenURLs(t *ShopTitle) []string {
	out := []string{}
	for i, p := range t.Screenshots {
		switch {
		case p == "":
		case strings.HasPrefix(p, "screens/"):
			out = append(out, fmt.Sprintf("/ashigaru/screen/%s/%d", t.TitleID, i))
		default:
			out = append(out, p)
		}
	}
	return out
}

// shopScreen serves a listed title's hosted screenshot: /ashigaru/screen/<tid>/<slot>.
func (s *server) shopScreen(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/ashigaru/screen/"), "/")
	if len(parts) != 2 || !validTitleID(parts[0]) {
		http.NotFound(w, r)
		return
	}
	i, err := strconv.Atoi(parts[1])
	t := s.shop.listed(parts[0])
	if err != nil || t == nil || i < 0 || i >= len(t.Screenshots) || !strings.HasPrefix(t.Screenshots[i], "screens/") {
		http.NotFound(w, r)
		return
	}
	b, err := os.ReadFile(s.shop.dir + "/" + t.Screenshots[i])
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(b))
	w.Header().Set("Cache-Control", "max-age=86400")
	w.Write(b)
}

// iconURL carries the title's update time so a new icon is a new URL, and the icon itself can
// be cached for a week (a 450-title grid fetched every icon on every visit before).
func iconURL(t *ShopTitle) string {
	return fmt.Sprintf("/ashigaru/icon/%s?v=%d", t.TitleID, t.UpdatedAt)
}

// shopIcon serves a title's icon from the operator's shop directory.
func (s *server) shopIcon(w http.ResponseWriter, r *http.Request) {
	tid := strings.TrimPrefix(r.URL.Path, "/ashigaru/icon/")
	if !validTitleID(tid) {
		http.NotFound(w, r)
		return
	}
	t := s.shop.listed(tid)
	if t == nil || t.IconPath == "" {
		// A neutral placeholder keeps grids usable when an icon is missing; never a
		// third-party image, just the OpenPak mark the link pages already carry.
		w.Header().Set("Content-Type", "image/svg+xml")
		fmt.Fprint(w, shopPlaceholderIcon)
		return
	}
	b, err := os.ReadFile(s.shop.dir + "/" + t.IconPath)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(b))
	w.Header().Set("Cache-Control", "public, max-age=604800")
	w.Write(b)
}

// ---------- diagnostics (SHP-01) ----------

// shopDiagReport records one storefront diagnostic report. No auth: the report describes
// the requesting console session itself, is bounded in memory, and stays out of the
// store's normal UI.
func (s *server) shopDiagReport(w http.ResponseWriter, r *http.Request, body []byte) {
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		writeJSON(w, 400, map[string]any{"error": "not json"})
		return
	}
	payload["ua"] = r.UserAgent()
	payload["at"] = timeNowUnix()
	if b, err := json.Marshal(payload); err == nil {
		log.Printf("[shop] diag: %s", b)
	}
	d := s.shopDiag()
	d.mu.Lock()
	d.diag = append(d.diag, [2]any{timeNowUnix(), payload})
	if len(d.diag) > 32 {
		d.diag = d.diag[len(d.diag)-32:]
	}
	d.mu.Unlock()
	writeJSON(w, 200, map[string]any{"ok": true})
}

// ---------- pages ----------
//
// The shop pages reuse the link pages' stylesheet (pageCSS: light/dark tokens, console
// sizing, visible focus) and add a tile grid. Controller usability is CSS first: every
// interactive element is a real button or link, focus is always visible, and hit targets
// are large. No protocol diagnostics appear on the storefront; they live on /ashigaru/diag.

func (s *server) shopEntryPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, storePage())
}

func (s *server) shopUnavailablePage(w http.ResponseWriter, r *http.Request, reason string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, unavailablePage(reason))
}

func (s *server) shopDiagPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, shopPage("OpenPak Shop — Diagnostics", shopDiagJS))
}

func shopPage(title, js string) string {
	return `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8">` +
		`<meta name="viewport" content="width=device-width,initial-scale=1"><title>` + title + `</title>` +
		`<style>` + pageCSS + shopCSS + `</style></head>` +
		`<body class="console"><main><div class="brand"><img src="` + logoDataURI + `" alt=""> OpenPak Shop` +
		`<button class="small close" id="close" type="button">Close</button></div>` +
		`<div id="banner" class="banner" hidden></div>` +
		`<div id="app"><div class="row"><span class="name">Loading…</span></div></div>` +
		`</main><script>` + shopBridgeJS + js + `</script></body></html>`
}

const shopCSS = `
.brand .close{margin-left:auto;margin-top:0}
.banner{background:var(--bad-weak);border:1px solid var(--bad-line);color:var(--bad);
border-radius:12px;padding:14px 18px;margin:0 0 16px;display:none}
.grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(220px,1fr));gap:22px}
.tile{display:flex;gap:14px;align-items:center;text-align:left;color:var(--ink);background:var(--raised);
border:1px solid var(--line);border-radius:var(--r);padding:16px;cursor:pointer;min-height:96px;width:100%;box-shadow:var(--shadow-sm)}
.tile:hover,.tile:focus{outline:none;box-shadow:0 0 0 3px var(--paper),0 0 0 7px var(--cursor)}
@media (prefers-reduced-motion:no-preference){.tile:hover,.tile:focus{animation:breathe 1.6s ease-in-out infinite}}
@media (prefers-color-scheme:dark){.tile{border-color:transparent}}
.tile img{width:72px;height:72px;border-radius:10px;background:var(--paper-2)}
.tile .t-name{font-weight:650;font-size:1.05rem}
.tile .t-sub{color:var(--muted);font-size:.9rem}
.tile .own{color:var(--ok);font-size:.9rem;font-weight:600}
.detail img.icon{width:160px;height:160px;border-radius:14px;background:var(--paper-2)}
.kv{display:grid;grid-template-columns:auto 1fr;gap:4px 18px;color:var(--ink-2);margin:14px 0}
.kv b{color:var(--ink)}
.back{margin-bottom:14px;display:inline-block}
button.small{width:auto;min-height:48px;padding:0.6rem 1.4rem;margin-top:8px}
.note{color:var(--muted);font-size:.95rem}
`

// shopBridgeJS is shared by every shop page. The 22.5.0 systemWeb binary names the bridge
// functions but not the object carrying each one, nor how results come back, so a call
// looks the name up across the candidate objects and accepts a callback, a promise or a
// plain return value — whichever the console uses is what the diagnostics then record.
// Leaving the shop navigates to eshop://success, the callback URL qlaunch checks.
const shopBridgeJS = `
var NX_SPACES=['shop','ec','account','lhub'];
function nxFind(name){
 var nx=window.nx; if(!nx){return null;}
 for(var i=0;i<NX_SPACES.length;i++){var o=nx[NX_SPACES[i]];
  if(o&&typeof(o[name])==='function'){return {fn:o[name],self:o,where:'nx.'+NX_SPACES[i]+'.'+name};}}
 if(typeof(nx[name])==='function'){return {fn:nx[name],self:nx,where:'nx.'+name};}
 return null;
}
function nxCall(name,args,cb){
 var f=nxFind(name);
 if(!f){if(cb){cb({absent:true,name:name});}return false;}
 function got(v){if(cb){cb({where:f.where,value:v});}}
 try{
  var r=f.fn.apply(f.self,cb?(args||[]).concat([got]):(args||[]));
  if(r&&typeof(r.then)==='function'){r.then(got,function(e){got({error:String(e)});});}
  else if(r!==undefined){got(r);}
 }catch(e){got({error:String(e)});}
 return true;
}
function nxToken(v){
 if(!v){return null;}
 if(typeof(v)==='string'){return v.split('.').length===3?v:null;}
 return nxToken(v.idToken||v.id_token||v.naIdToken||v.nsaIdToken||v.token||null);
}
function brief(v){try{return String(JSON.stringify(v)).slice(0,400);}catch(e){return String(v).slice(0,400);}}
function report(o){try{fetch('/ashigaru/api/v1/diag',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(o)});}catch(e){}}
// Leave the way Nintendo's shop does: the applet's own endApplet, which ends it at once; the
// eshop:// scheme (a navigation the applet then acts on) only when the bridge lacks it.
function closeShop(){report({event:'close'});
 if(nxCall('endApplet',[],null)){setTimeout(function(){location.href='eshop://success';},300);return;}
 location.href='eshop://success';}
(function(){var c=document.getElementById('close');if(c){c.addEventListener('click',closeShop);}})();
`

// shopBridgeNames is what the diagnostic page probes: every bridge name the 22.5.0 systemWeb
// binary carries for the shop and its tokens (native-news-eshop-nso-gap-22.5.0 report,
// "window.nx bridge in 22.5.0"), plus the general nx helpers the same binary names. Names
// that appeared in older research but are absent from 22.5.0 (requestNaAuthToken and its
// cancel/cache/callback siblings, the device-account registration calls) are gone.
var shopBridgeNames = []string{
	// shop
	"prepareSpaceSizes", "getTotalSizeNand", "getTotalSizeSd", "getTotalSizeUsb",
	"getFreeSizeNand", "getFreeSizeSd", "getFreeSizeUsb", "requestDownloadTaskListOnEnd",
	"getApplicationContentMetaStatusArray", "requestCleanupAllPreInstalledApplications",
	"requestCleanupPreInstalledApplication", "cleanupDigitalBundles", "canJumpToLhubApplet",
	"requestUpdateNsaIdTokenCache", "getAdditionalQueryParameters", "setAdditionalQueryParameters",
	"setLanguage", "isInitialLaunchFinished", "notifyFinishInitialLaunch",
	"setInitialLaunchFinishedForCurrentAccount", "getAccountIdentificationTiming",
	"setAccountIdentificationTiming", "isPinCodeSetForAccountIdentification",
	"showIdentificationPinOnly", "showPinRegistrationForIdentificationIfNotSet",
	// rights
	"requestSyncRights", "cancelSyncRights", "requestLinkDevice", "requestUnlinkDevice",
	// tokens
	"requestNaIdToken", "ensureNaIdToken", "loadCachedNaIdToken", "requestEdgeToken",
	"setNsaIdTokenAvailableCallback", "requestNaTokenForProfile", "getNintendoAccountIdsOnDevice",
	"requestSignedDeviceIdentifierForNintendoAccount",
	// general
	"canHistoryBack", "footer", "isKeyboardShown", "open1ButtonDialog", "open2ButtonDialog",
	"playSystemSe", "dispatchEvent", "isUserOperationLocked", "lockUserOperation",
	"startCpuBoost", "cancelCpuBoost", "saveScreenshot", "sendMessage", "endApplet",
}

// shopDiagJS probes the bridge names and reports where each one lives and what the safe
// ones return. It never calls anything with side effects beyond identity: the point is a
// reproducible record of what this console's systemWeb provides (SHP-01).
var shopDiagJS = `
(function(){
var NAMES=` + mustJSON(shopBridgeNames) + `;
var probe={bridge:!!window.nx, href:String(location.href), found:{}, missing:[], namespaces:[], calls:{}, errors:[]};
try{
 if(window.nx){
  for(var k in window.nx){try{if(window.nx[k]&&typeof(window.nx[k])==='object'){probe.namespaces.push('nx.'+k);}}catch(e){}}
  for(var i=0;i<NAMES.length;i++){var f=nxFind(NAMES[i]);if(f){probe.found[NAMES[i]]=f.where;}else{probe.missing.push(NAMES[i]);}}
  if(window.nx.addEventListener){window.nx.addEventListener('message',function(e){
   probe.calls['event:message']=brief(e&&e.data);report(probe);});}
 } else {probe.errors.push('window.nx is undefined (standalone browser: the applet bridge is absent)');}
}catch(e){probe.errors.push(String(e));}
report(probe);
['requestNaIdToken','canJumpToLhubApplet','getAdditionalQueryParameters'].forEach(function(n){
 nxCall(n,[],function(r){if(r.absent){return;}
  var v=r.value;if(n==='requestNaIdToken'){v=nxToken(v)?'<token '+nxToken(v).length+' chars>':v;}
  probe.calls[n]=brief(v);report(probe);render();});
});
function esc(s){return String(s).replace(/[&<>"]/g,function(c){return {'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;'}[c];});}
function render(){
 var rows='';
 for(var i=0;i<NAMES.length;i++){var w=probe.found[NAMES[i]];
  rows+='<div class="row '+(w?'ok':'')+'"><span class="name">'+esc(NAMES[i])+'</span><span class="pill">'+esc(w||'absent')+'</span></div>';}
 if(!probe.bridge){rows='<div class="row bad"><span class="name">window.nx is undefined</span><span class="pill">standalone</span></div>'+rows;}
 var calls='';for(var c in probe.calls){calls+='<li>'+esc(c)+': '+esc(probe.calls[c])+'</li>';}
 var er=probe.errors.map(function(e){return '<li>'+esc(e)+'</li>';}).join('');
 document.getElementById('app').innerHTML='<h1>Bridge diagnostics</h1>'+
  '<p class="note">Probes reported to the server. Page: '+esc(probe.href)+'<br>Console: '+esc(navigator.userAgent)+'</p>'+
  '<p class="note">Objects on window.nx: '+esc(probe.namespaces.join(', ')||'none')+'</p>'+
  '<h2>Bridge functions</h2>'+rows+
  (calls?'<h2>Calls</h2><ul class="steps">'+calls+'</ul>':'')+
  (er?'<h2>Errors</h2><ul class="steps">'+er+'</ul>':'')+
  '<p class="note">Every request this applet makes lands in the nx-baas log.</p>';
}
render();
})();
`

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// storePage is the storefront's own shell, laid out like the console eShop: a sidebar with
// the brand block and sections, a two-column card grid, and a footer with the button hints.
// OpenPak's purple and blue replace Nintendo's red. Sized for the 1280x720 applet.
// shopCategories are the sidebar's catalog views, in order: the view key (a title's
// category, or "all"), the label, and a 24×24 stroke icon drawn in the text colour (inline
// SVG, so the console's fonts need no symbol glyphs). A category the named ones do not
// cover shows under Misc.
var shopCategories = []struct{ key, label, icon string }{
	{"all", "All Apps", `<rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/><rect x="14" y="14" width="7" height="7" rx="1.5"/>`},
	{"game", "Games", `<rect x="2" y="7" width="20" height="11" rx="5"/><path d="M7 10.5v4M5 12.5h4"/><circle cx="16" cy="11.5" r="1"/><circle cx="18.5" cy="14" r="1"/>`},
	{"emulator", "Emulators", `<rect x="3" y="4" width="18" height="12" rx="2"/><path d="M8 20h8M12 16v4"/><path d="M8 10h3M9.5 8.5v3"/><circle cx="15.5" cy="10" r="1"/>`},
	{"tool", "Tools", `<path d="M14.7 6.3a4 4 0 0 0-5.4 5.2L3.5 17.3a1.8 1.8 0 0 0 2.5 2.5l5.8-5.8a4 4 0 0 0 5.2-5.4l-2.6 2.6-2.3-.5-.5-2.3z"/>`},
	{"advanced", "Advanced", `<circle cx="12" cy="12" r="3"/><path d="M12 2.5v3M12 18.5v3M2.5 12h3M18.5 12h3M5.3 5.3l2.1 2.1M16.6 16.6l2.1 2.1M5.3 18.7l2.1-2.1M16.6 7.4l2.1-2.1"/>`},
	{"theme", "Themes", `<path d="M12 3a9 9 0 1 0 0 18c1.2 0 1.8-.9 1.8-1.8 0-1.3-1-1.6-1-2.7 0-1 .8-1.6 1.8-1.6H17a4 4 0 0 0 4-4C21 6.5 17 3 12 3z"/><circle cx="7.5" cy="11" r="1"/><circle cx="10" cy="7" r="1"/><circle cx="15" cy="7.5" r="1"/>`},
	{"misc", "Misc", `<circle cx="5" cy="12" r="1.6"/><circle cx="12" cy="12" r="1.6"/><circle cx="19" cy="12" r="1.6"/>`},
}

// shopCatsJS hands the category list to the page: Browse's chip row is built from it.
func shopCatsJS() string {
	var cs []map[string]string
	for _, c := range shopCategories {
		cs = append(cs, map[string]string{"key": c.key, "label": c.label})
	}
	return "var CATS=" + mustJSON(cs) + ";"
}

// navButton is one sidebar entry with its inline SVG icon.
func navButton(view, label, icon string) string {
	return `<button class="nav" data-view="` + view + `"><span class="ic"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` + icon + `</svg></span>` + label + `</button>`
}

func storePage() string {
	return `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8">` +
		`<meta name="viewport" content="width=1280,initial-scale=1,maximum-scale=1,user-scalable=no"><title>OpenPak Shop</title>` +
		`<style>` + storeCSS + `</style></head><body>` +
		`<header id="top"><div class="acct"><img id="who" class="who" alt="" hidden><span class="ph" id="whoph"></span><span class="bal" id="bal" hidden></span></div>` +
		`<div class="store"><img src="` + logoDataURI + `" alt="">OpenPak Shop</div><button class="backbtn" id="backbtn" type="button" hidden>‹ Back</button></header>` +
		`<nav id="side">` +
		navButton("highlights", "Home", `<path d="M4 11l8-7 8 7v9h-5v-6H9v6H4z"/>`) +
		navButton("search", "Search", `<circle cx="10.5" cy="10.5" r="6.5"/><path d="M15.5 15.5L21 21"/>`) +
		navButton("cat:all", "Browse", `<rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/><rect x="14" y="14" width="7" height="7" rx="1.5"/>`) +
		strings.Replace(navButton("items", "Game Items", `<path d="M20 12v8H4v-8M2 7h20v5H2zM12 22V7M12 7H7.5a2.5 2.5 0 1 1 0-5C11 2 12 7 12 7zM12 7h4.5a2.5 2.5 0 1 0 0-5C13 2 12 7 12 7z"/>`), `class="nav"`, `class="nav" id="nav-items" hidden`, 1) +
		navButton("owned", "Your Titles", `<path d="M12 20s-7.5-4.6-7.5-10A4.5 4.5 0 0 1 12 7.4 4.5 4.5 0 0 1 19.5 10c0 5.4-7.5 10-7.5 10z"/>`) +
		`<button class="leave" id="close" type="button"><span class="ic"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M6 6l12 12M18 6L6 18"/></svg></span>Close</button>` +
		`</nav><section id="main"><div id="banner" class="banner"></div><div id="app"><p class="empty">Loading…</p></div></section>` +
		`<script>` + shopBridgeJS + footerJS + shopCatsJS() + shopGamesJS() + shopAppJS + `</script></body></html>`
}

// unavailablePage renders the dedicated console notice shown when a game opens the eShop
// for DLC, add-ons, or commercial software that OpenPak does not distribute. It avoids
// loading the storefront catalog and gives the player a focused Return to game button
// (plus B-button support) that exits the shop applet cleanly back to the game.
func unavailablePage(reason string) string {
	return `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8">` +
		`<meta name="viewport" content="width=1280,initial-scale=1,maximum-scale=1,user-scalable=no"><title>OpenPak Shop — Not Supported</title>` +
		`<style>` + unavailableCSS + `</style></head><body>` +
		`<header id="top"><div class="store"><img src="` + logoDataURI + `" alt="">OpenPak Shop</div></header>` +
		`<main id="wrap"><section class="notice" role="status">` +
		`<div class="badge-ic" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 8v4M12 16h.01"/></svg></div>` +
		`<h1>DLC purchases are not supported</h1>` +
		`<p class="lead">OpenPak does not support purchasing or downloading commercial games, DLC, or in-game Nintendo eShop add-ons.</p>` +
		`<p class="sub">The OpenPak eShop only distributes free homebrew software and its updates, which you can open anytime from the HOME Menu.</p>` +
		`<div class="acts"><button class="act" id="exit" type="button">Return to game</button></div>` +
		`<p class="hint">Press B or select Return to game to leave the eShop.</p>` +
		`</section></main><script>` + shopBridgeJS + footerJS +
		`(function(){var b=document.getElementById('exit');if(b){b.addEventListener('click',closeShop);b.focus();}` +
		`nxFooterSetup({B:closeShop},report);` +
		`document.addEventListener('keydown',function(e){var k=e.key||e.keyCode;if(k==='Escape'||k==='Backspace'||k===27||k===8){e.preventDefault();closeShop();}});` +
		`report({event:'page',path:location.pathname,query:location.search,bridge:typeof(window.nx)!=='undefined',unavailable:` + mustJSON(reason) + `});})();` +
		`</script></body></html>`
}

const unavailableCSS = `
:root{color-scheme:light dark;--paper:#f5f7f9;--paper-2:#e7ecf3;--raised:#ffffff;--ink:#142938;--ink-2:#334155;--muted:#506374;
--line:#dce3ed;--line-2:#c2ccdb;--cursor:#007d79;--cursor-2:#53d3c4;
--accent:#006e6a;--accent-weak:#e0f5f1;--accent-line:#a6dcd5;--on-accent:#fff;
--shadow:0 1px 2px rgba(15,23,42,.05),0 10px 26px -10px rgba(15,23,42,.18)}
@media (prefers-color-scheme:dark){:root{--paper:#0b1c29;--paper-2:#151c28;--raised:#142938;--ink:#f1f5f9;--ink-2:#cbd5e1;--muted:#8b9bb2;
--line:#243044;--line-2:#33435d;--cursor:#53d3c4;--cursor-2:#92ebdc;
--accent:#53d3c4;--accent-weak:#103635;--accent-line:#24635f;--on-accent:#0b1c29;
--shadow:0 2px 4px rgba(0,0,0,.35),0 12px 28px -10px rgba(0,0,0,.65)}}
*{box-sizing:border-box;-webkit-tap-highlight-color:transparent}
html,body{margin:0;height:100%;background:var(--paper);color:var(--ink);overflow:hidden;
font:2.9vh/1.55 "Inter",ui-sans-serif,system-ui,-apple-system,"Segoe UI",Roboto,sans-serif;-webkit-font-smoothing:antialiased}
#top{position:fixed;left:0;right:0;top:0;height:9.4vh;display:flex;align-items:center;padding:0 2.4vw;border-bottom:1px solid var(--line);background:var(--paper)}
.store{display:flex;align-items:center;gap:1.1vh;font-weight:750;letter-spacing:-.02em;font-size:3.1vh;color:var(--ink)}
.store img{width:5.2vh;height:5.2vh}
#wrap{position:fixed;left:0;right:0;top:9.4vh;bottom:0;display:flex;align-items:center;justify-content:center;padding:4vh 6vw}
.notice{--ring-gap:var(--raised);width:100%;max-width:60vw;background:var(--raised);border:1px solid var(--line);border-radius:2.4vh;padding:5vh 4.4vw;box-shadow:var(--shadow)}
.badge-ic{width:7.2vh;height:7.2vh;border-radius:2vh;display:inline-flex;align-items:center;justify-content:center;background:var(--accent-weak);border:1px solid var(--accent-line);color:var(--accent);margin-bottom:2.4vh}
.badge-ic svg{width:4.2vh;height:4.2vh}
h1{font-size:4.6vh;font-weight:750;letter-spacing:-.03em;line-height:1.15;margin:0 0 2vh;color:var(--ink)}
.lead{font-size:2.9vh;line-height:1.5;color:var(--ink-2);margin:0 0 1.6vh}
.sub{font-size:2.5vh;line-height:1.5;color:var(--muted);margin:0 0 3.6vh}
.acts{display:flex;align-items:center;gap:1.4vw}
.act{display:inline-flex;align-items:center;justify-content:center;min-height:9.4vh;padding:0 3.2vw;border-radius:1.4vh;font:inherit;font-weight:650;font-size:3.1vh;
color:var(--on-accent);border:1px solid var(--accent);background:var(--accent);cursor:pointer;touch-action:manipulation}
.act:hover,.act:focus{outline:none;box-shadow:0 0 0 3px var(--ring-gap,var(--paper)),0 0 0 7px var(--cursor)}
@keyframes breathe{50%{box-shadow:0 0 0 3px var(--ring-gap,var(--paper)),0 0 0 7px var(--cursor-2)}}
@media (prefers-reduced-motion:no-preference){.act:hover,.act:focus{animation:breathe 1.6s ease-in-out infinite}}
.act:active{opacity:.9}
.hint{font-size:2.2vh;color:var(--muted);margin:2.2vh 0 0}
`

// storeCSS is built for two hands at once: a D-pad that moves focus between neighbours, and a
// thumb on the handheld's screen. So every target is at least 8vh (about 58px of the 720), the
// rows and columns line up so a D-pad press lands where the eye expects, there is always a
// visible Back and Close (touch has no B button), and the one bold element is the selection
// cursor, which also grows the focused tile a little so it reads from across a room.
const storeCSS = `
/* Relay tokens shared with the website. Viewport units adapt to the console browser. */
:root{color-scheme:light dark;--paper:#f5f7f9;--paper-2:#e7ecf3;--raised:#ffffff;--sunk:#dde4ee;--ink:#142938;--ink-2:#334155;--muted:#506374;--faint:#8c99ad;
--line:#dce3ed;--line-2:#c2ccdb;--cursor:#007d79;--cursor-2:#53d3c4;
--accent:#006e6a;--accent-2:#007d79;--accent-weak:#e0f5f1;--accent-line:#a6dcd5;--on-accent:#fff;
--ok:#0d8a4b;--ok-weak:#e3f7ec;--ok-line:#a7e3c3;--bad:#dc2626;--bad-weak:#feecec;--bad-line:#f7bcbc;
--warn:#b45309;--warn-weak:#fef5e1;--warn-line:#f5d694;
--shadow-sm:0 1px 2px rgba(15,23,42,.05);--shadow:0 1px 2px rgba(15,23,42,.05),0 8px 20px -10px rgba(15,23,42,.18)}
@media (prefers-color-scheme:dark){:root{--paper:#0b1c29;--paper-2:#151c28;--raised:#142938;--sunk:#0a0e15;--ink:#f1f5f9;--ink-2:#cbd5e1;--muted:#8b9bb2;--faint:#5f6f86;
--line:#243044;--line-2:#33435d;--cursor:#53d3c4;--cursor-2:#92ebdc;
--accent:#53d3c4;--accent-2:#92ebdc;--accent-weak:#103635;--accent-line:#24635f;--on-accent:#0b1c29;
--ok:#34d399;--ok-weak:#0f2c23;--ok-line:#1d5744;--bad:#fb7185;--bad-weak:#331620;--bad-line:#6b2638;
--warn:#fbbf24;--warn-weak:#33260f;--warn-line:#694c1a;
--shadow-sm:0 1px 2px rgba(0,0,0,.35);--shadow:0 2px 4px rgba(0,0,0,.32),0 10px 24px -10px rgba(0,0,0,.65)}}
*{box-sizing:border-box;-webkit-tap-highlight-color:transparent}
[hidden]{display:none!important}
html,body{margin:0;height:100%;background:var(--paper);color:var(--ink);overflow:hidden;
font:2.9vh/1.55 "Inter",ui-sans-serif,system-ui,-apple-system,"Segoe UI",Roboto,sans-serif;-webkit-font-smoothing:antialiased}
button{font:inherit;color:inherit;cursor:pointer;touch-action:manipulation}
/* Faithful layout (2026-11-06): the console eShop's frame. A top bar with the account and the
   balance (points here) and the store name; a flat left menu; a content pane of square tiles
   with the name and the price under each, no card frames. */
#top{position:fixed;left:0;right:0;top:0;height:9.4vh;display:flex;align-items:center;padding:0 2vw 0 1.4vw;border-bottom:1px solid var(--line);background:var(--paper)}
.acct{display:flex;align-items:center;gap:1vw;width:20vw}
.who,.ph{flex:none;width:6.4vh;height:6.4vh;border-radius:50%;border:2px solid var(--raised);box-shadow:0 0 0 1px var(--line-2);object-fit:cover;background:var(--accent-weak)}
.ph{display:inline-block}
.who:not([hidden])+.ph{display:none}
.bal{font-size:2.5vh;font-weight:700;color:var(--ink);white-space:nowrap}
.bal small{font-weight:500;color:var(--muted);font-size:2.1vh}
.store{display:flex;align-items:center;gap:1vh;margin-left:3.6vw;font-weight:750;letter-spacing:-.02em;font-size:3.1vh;color:var(--ink)}
.store img{width:5.2vh;height:5.2vh}
#top .backbtn{margin-left:auto;min-height:6.6vh;border-radius:1.4vh;background:var(--raised)}
.hero .s{line-height:1.3;display:block}
.backbtn{display:inline-flex;align-items:center;padding:0 1.6vw;font-weight:650;font-size:2.7vh;color:var(--ink);border:1px solid var(--line-2);box-shadow:var(--shadow-sm)}
.act{border-radius:1.4vh}
.detail .acts{display:block}
#side{position:fixed;left:0;top:9.4vh;bottom:0;width:22vw;display:flex;flex-direction:column;padding:2.4vh 1.2vw 2.4vh;border-right:1px solid var(--line)}
.nav,.leave{display:flex;align-items:center;gap:1.1vw;width:100%;min-height:8.6vh;margin:.4vh 0;padding:0 1.1vw;background:none;
border:1px solid transparent;border-radius:1.4vh;text-align:left;font-weight:650;font-size:2.9vh;color:var(--ink-2)}
.nav .ic,.leave .ic{flex:none;display:inline-flex;align-items:center;justify-content:center;width:4.2vh;height:4.2vh}
.nav .ic svg,.leave .ic svg{width:3.6vh;height:3.6vh}
.nav.on{background:var(--raised);border-color:var(--line);box-shadow:inset .7vh 0 0 var(--accent),var(--shadow-sm);color:var(--ink)}
.nav.on .ic{color:var(--accent)}
.leave{margin-top:auto;color:var(--muted)}
#main{position:fixed;left:22vw;right:0;top:9.4vh;bottom:0;overflow-y:auto;padding:2.6vh 2.4vw 5vh}
.note{color:var(--muted);font-size:2.3vh;font-weight:700}
.banner{display:none;background:var(--bad-weak);border:1px solid var(--bad-line);color:var(--bad);border-radius:16px;padding:1.6vh 1.6vw;margin-bottom:2vh;font-size:2.4vh}
h1{font-size:5vh;font-weight:750;letter-spacing:-.03em;line-height:1.1;margin:0}
.head{display:flex;align-items:center;justify-content:space-between;gap:2vw;margin:0 0 2.2vh;min-height:8vh}
.chips{display:flex;flex-wrap:wrap;gap:1vh .8vw;margin:0 0 2.6vh}
.chip,.sort{display:inline-flex;align-items:center;gap:.7vw;min-height:7.4vh;padding:0 1.6vw;border-radius:1.4vh;font-size:2.5vh;font-weight:600;
border:1px solid var(--line-2);background:var(--raised);color:var(--ink-2);white-space:nowrap}
.chip.on{background:var(--accent-weak);border-color:var(--accent-line);color:var(--ink);box-shadow:inset 0 -.5vh 0 var(--cursor)}
.sort{flex:none}
.sort b{font-weight:500;color:var(--muted)}
/* The home carousel: one wide slide, dots under it. */
.hero{position:relative;display:flex;align-items:center;justify-content:space-between;width:100%;height:27vh;padding:0 2.4vw;overflow:hidden;text-align:left;
background:var(--accent);color:var(--on-accent);border:1px solid var(--accent);border-radius:2vh}
.hero .t{max-width:50%}
.hero .k{font-size:2.2vh;font-weight:650;opacity:.85;text-transform:uppercase;letter-spacing:.08em}
.hero .h{font-size:4.6vh;font-weight:750;letter-spacing:-.03em;line-height:1.1;margin:.6vh 0 1vh}
.hero .s{font-size:2.5vh;opacity:.92}
.hero .pics{display:flex;gap:1.2vw;align-items:center}
.hero .pics img{width:18vh;height:18vh;border-radius:2vh;object-fit:cover;background:var(--raised);box-shadow:0 .6vh 1.6vh rgba(0,0,0,.25)}
.hero .pics img:first-child{width:12vh;height:12vh;border-radius:22%}
.dots{display:flex;justify-content:center;gap:1vh;margin:1.4vh 0 .6vh}
.dots i{width:1.2vh;height:1.2vh;border-radius:50%;background:var(--line-2)}.dots i.on{background:var(--accent)}
.rowh{display:flex;align-items:baseline;justify-content:space-between;margin:2.2vh 0 1.4vh}
.rowh h2{margin:0;font-size:3.2vh}
.rowh .more{font-size:2.3vh;font-weight:650;color:var(--accent)}
/* Tiles: the art is the tile; name and price sit under it, like the console's own shelves. */
.grid{display:grid;grid-template-columns:repeat(5,1fr);gap:2.6vh 1.1vw;align-items:start}
.card{position:relative;display:flex;flex-direction:column;align-items:stretch;width:100%;padding:0;background:none;border:0;border-radius:2vh;text-align:left;box-shadow:none;overflow:visible}
.card img,.card .gift{display:block;width:100%;height:auto;aspect-ratio:1/1;object-fit:cover;border-radius:1.8vh;background:var(--paper-2);border:1px solid var(--line)}
.card .n{margin-top:1vh;padding:0 .3vw;font-size:2.4vh;font-weight:650;letter-spacing:-.01em;line-height:1.25;
overflow:hidden;display:-webkit-box;-webkit-line-clamp:2;-webkit-box-orient:vertical}
.card .g{display:block;margin-top:.2vh;padding:0 .3vw;font-size:1.9vh;color:var(--muted);overflow:hidden;white-space:nowrap;text-overflow:ellipsis}
.card .c,.card .pts{display:block;margin-top:.3vh;padding:0 .3vw;font-size:2.1vh;font-weight:650;color:var(--ink-2)}
.pager{display:flex;align-items:center;gap:1vw;flex-wrap:wrap}
.pager.foot{justify-content:center;margin-top:3.2vh}
.pager .pinfo{font-size:2.3vh;font-weight:600;color:var(--muted);padding:0 .6vw}
.pager .sort:disabled{opacity:.4;cursor:default}
.card .pts{color:var(--accent)}
.card .c{font-weight:500;color:var(--muted)}
.badge{position:absolute;top:1vh;left:1vh;display:inline-flex;align-items:center;gap:.4vw;padding:.3vh .9vw;border-radius:.9vh;font-size:1.9vh;font-weight:700;
background:var(--accent);border:1px solid var(--accent);color:var(--on-accent)}
.badge.own{background:var(--ok);border-color:var(--ok)}
.badge.upd{background:var(--ink-2);border-color:var(--ink-2)}
.badge.lock{background:var(--ink);border-color:var(--ink);color:var(--paper)}
.card.locked img.pic{opacity:.55}
/* Detail: art on the left, the name, the price and the one button on the right. */
.detail{--ring-gap:var(--paper);display:grid;grid-template-columns:36vh 1fr;gap:3vw;align-items:start;padding:0}
.detail .art{display:block;height:auto}
.detail .art img,.detail .art img.pic.big,.detail .art .gift{display:block;width:36vh;height:36vh;border-radius:2.4vh;object-fit:cover;background:var(--paper-2);border:1px solid var(--line)}
.price{font-size:4vh;font-weight:750;color:var(--accent);margin:1vh 0 2vh}
.price small{font-size:2.3vh;font-weight:500;color:var(--muted);margin-left:1vw}
.act.off{background:var(--sunk);border-color:var(--line-2);color:var(--ink-2)}
.sub{font-size:2.3vh;color:var(--muted);margin:1.4vh 0 0}
.srow{display:flex;gap:1vw;margin-bottom:1.6vh}.srow .search{flex:1;margin:0}
.srow .act{min-height:9.4vh}
.fl{display:flex;gap:1vw;margin:0 0 2.4vh;flex-wrap:wrap}
/* Detail: the whole decision fits above the fold -- icon, name, three facts, the button. The
   rest (about, what's new, screenshots, details) scrolls underneath. */
.pub{color:var(--muted);margin:.6vh 0 1.8vh}
.facts{display:flex;flex-wrap:wrap;gap:1vh .7vw;margin:0 0 2.8vh}
.facts span{padding:.6vh 1.2vw;border-radius:999px;font-size:2.3vh;font-weight:600;background:var(--paper-2);border:1px solid var(--line);color:var(--ink-2)}
.acts{display:flex;flex-wrap:wrap;gap:1.4vh 1vw}
.act{display:inline-flex;align-items:center;justify-content:center;min-height:9.4vh;padding:0 3vw;border-radius:1.4vh;font-weight:650;font-size:3.1vh;
color:var(--on-accent);border:1px solid var(--accent);background:var(--accent)}
.act.plain{background:var(--raised);color:var(--ink);border-color:var(--line-2);box-shadow:var(--shadow-sm)}
.desc{margin:0 0 2.4vh;font-size:2.6vh;color:var(--ink-2);white-space:pre-line;max-width:60em}
h2{font-size:3.2vh;font-weight:700;margin:4vh 0 1.4vh}
.notes{background:var(--raised);border:1px solid var(--line);border-radius:14px;padding:2vh 1.6vw;font-size:2.4vh}
.shots{display:flex;gap:1.2vw;overflow-x:auto;margin-top:3vh;padding:.6vh .6vh 1.4vh}
.shots img{height:32vh;border-radius:12px;border:1px solid var(--line);box-shadow:var(--shadow-sm);flex:none}
.src{overflow-wrap:anywhere}
.kv{display:grid;grid-template-columns:auto 1fr;gap:1vh 2vw;font-size:2.4vh;margin:0}
.kv b{color:var(--muted);font-weight:500}
.msg{color:var(--ink-2);font-size:2.6vh;margin:0}
.empty{color:var(--muted);font-size:2.8vh;padding:4vh 0}
.search{width:100%;font:inherit;font-size:3vh;min-height:9.4vh;padding:0 1.8vw;border:1px solid var(--line-2);border-radius:999px;margin-bottom:2.6vh;
background:var(--raised);color:var(--ink)}
/* The selection cursor: a gap in the page's own colour, then the cyan ring. A D-pad moves focus,
   so :focus is what the player sees as the cursor; hover selects for a pointer. Inside the detail
   tile the gap is the tile's colour (--ring-gap). It breathes between two cyans where motion is
   welcome, and is a static ring where the browser cannot say. A tile also grows a touch, so it
   reads from across the room. */
.nav:hover,.nav:focus,.leave:hover,.leave:focus,.card:hover,.card:focus,.act:hover,.act:focus,.search:focus,.sort:hover,.sort:focus,
.chip:hover,.chip:focus,.backbtn:hover,.backbtn:focus{outline:none;box-shadow:0 0 0 3px var(--ring-gap,var(--paper)),0 0 0 7px var(--cursor)}
.nav:focus,.leave:focus,.sort:focus,.chip:focus,.backbtn:focus,.act:focus{position:relative;z-index:1}
.search:focus{border-color:var(--cursor)}
.card .gift{display:flex!important;align-items:center;justify-content:center;background:var(--accent-weak)!important;color:var(--accent);border-color:var(--accent-line)!important}
.card .gift svg{width:40%;height:40%}
.lead{margin:0 0 2.4vh!important}
.gh{display:flex;align-items:center;gap:1.4vh}.gicon{width:5vh;height:5vh;border-radius:22%;object-fit:cover}
.detail .art .gift{display:flex;align-items:center;justify-content:center;background:var(--accent-weak);color:var(--accent)}.detail .art .gift svg{width:40%;height:40%}
.card:focus{z-index:1}
.card:hover img,.card:focus img,.card:hover .gift,.card:focus .gift,.hero:hover,.hero:focus{outline:none;box-shadow:0 0 0 3px var(--paper),0 0 0 7px var(--cursor)}
.card:hover,.card:focus{box-shadow:none!important;animation:none!important}
@keyframes breathe{50%{box-shadow:0 0 0 3px var(--ring-gap,var(--paper)),0 0 0 7px var(--cursor-2)}}
@media (prefers-reduced-motion:no-preference){.nav:hover,.nav:focus,.leave:hover,.leave:focus,.card:hover,.card:focus,.act:hover,.act:focus,.sort:hover,.sort:focus,
.chip:hover,.chip:focus,.backbtn:hover,.backbtn:focus{animation:breathe 1.6s ease-in-out infinite}}
.nav:active,.leave:active,.card:active,.act:active,.sort:active,.chip:active,.backbtn:active{background:var(--accent-weak)}
@media (prefers-color-scheme:dark){.card,.detail,.notes{border-color:transparent}}
`

// shopAppJS is the storefront (SHP-02): sections, catalog cards, details, acquisition,
// downloads, and the scene views systemWeb opens on savanna. The catalog renders at once;
// the account is asked for in the background and the view refreshes when it arrives, so a
// slow or unanswered bridge never holds the shop closed. Bridge calls are guarded: without
// window.nx (a plain browser) acquisition is refused rather than faked (SHP-04).
const shopAppJS = `
(function(){
function esc(s){return String(s).replace(/[&<>"]/g,function(c){return {'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;'}[c];});}
function $(id){return document.getElementById(id);}
var app=$('app'), banner=$('banner');
var token=null, lang=(navigator.language||'en-US'), catalog=null, view=null, back=null, blocked=false;
function show(m){banner.style.display='block';banner.textContent=m;}
function hide(){banner.style.display='none';}
function api(path,opts){opts=opts||{};opts.headers=opts.headers||{};if(token)opts.headers['Authorization']='Bearer '+token;
 return fetch('/ashigaru/api/v1'+path,opts).then(function(r){return r.json().then(function(b){return {status:r.status,body:b};});});}
function query(){var o={},s=location.search.replace(/^\?/,'').split('&');
 for(var i=0;i<s.length;i++){if(!s[i])continue;var kv=s[i].split('=');o[decodeURIComponent(kv[0])]=decodeURIComponent((kv[1]||'').replace(/\+/g,' '));}
 return o;}
var Q=query();
var bridge={present:typeof(window.nx)!=='undefined'};

// Account handoff. On 22.5.0 the console carries nx.shop.requestNaIdToken, and calling it
// with only a callback throws "Not enough arguments" (hardware, 2026-09-23). Its parameters
// are not recovered, so the likely shapes are tried in turn; the first that does not throw,
// the function's declared length and what came back are reported, so the next console run
// names the real signature. The shop does not wait for any of it.
function identify(done){
 if(!bridge.present){return;}
 function take(r){
  var t=nxToken(r&&r.value);
  report({event:'identify',where:r&&r.where,absent:!!(r&&r.absent),token:!!t,shape:t?'':brief(r&&r.value)});
  if(t&&!token){token=t;done();}
 }
 nxCall('setNsaIdTokenAvailableCallback',[],take);
 var f=nxFind('requestNaIdToken')||nxFind('ensureNaIdToken');
 if(!f){return;}
 var CB={};
 var tries=[[CB],[false,CB],[true,CB],[CB,CB],['',CB],[{},CB]];
 // One shape at a time: a throw, a rejection or an answer without a token moves on to the
 // next (23.0.1 rejects [false,CB] with an object; every field of it is reported).
 function attempt(i){
  if(token||i>=tries.length){return;}
  var next=function(){attempt(i+1);};
  var args=tries[i].map(function(a){return a===CB?function(v){take({where:f.where,value:v});}:a;});
  var r;
  try{r=f.fn.apply(f.self,args);}
  catch(e){report({event:'identify_call',where:f.where,declared:f.fn.length,tried:i,error:errInfo(e)});next();return;}
  report({event:'identify_call',where:f.where,declared:f.fn.length,tried:i,returned:brief(r)});
  if(r&&typeof(r.then)==='function'){
   r.then(function(v){take({where:f.where,value:v});if(!token){next();}},
          function(e){report({event:'identify_reject',where:f.where,tried:i,error:errInfo(e)});next();});
  }else{
   if(r!==undefined){take({where:f.where,value:r});}
   if(!token){setTimeout(next,1500);}  // a callback-style answer may still be on its way
  }
 }
 attempt(0);
}
function errInfo(e){
 var o={str:String(e),json:brief(e),type:typeof(e)};
 if(e&&typeof(e)==='object'){
  try{o.keys=Object.keys(e);o.own=Object.getOwnPropertyNames(e);}catch(x){}
  ['code','result','errorCode','error_code','message','name','description','module','description_code','resultCode'].forEach(function(k){
   try{if(e[k]!==undefined){o[k]=brief(e[k]);}}catch(x){}});
  try{var pr=Object.getPrototypeOf(e);o.proto=pr&&pr.constructor&&pr.constructor.name;}catch(x){}
 }
 return o;
}

// The user's own picture, top right, once the account is known.
function avatar(){
 fetch('/ashigaru/api/v1/me/avatar',{headers:{'Authorization':'Bearer '+token}}).then(function(r){return r.ok?r.blob():null;}).then(function(b){
  if(!b){return;}var i=$('who');i.src=URL.createObjectURL(b);i.hidden=false;}).catch(function(){});
}
function human(n){if(n>1073741824)return (n/1073741824).toFixed(2)+' GB';if(n>1048576)return (n/1048576).toFixed(1)+' MB';if(n>1024)return (n/1024).toFixed(0)+' KB';return n+' B';}
var DAY=86400;
// Badges follow the software's own dates (released_at / revised_at), not when the catalog
// entry was uploaded; an entry without them falls back to the catalog time.
function within(s){return s&&(Date.now()/1000-s)<30*DAY;}
function changed(t){return t.revised_at||t.updated_at||0;}
function isNew(t){return within(t.released_at||t.updated_at);}
// An update is waiting when the account owns the title at an older version than the catalog's.
function isUpdated(t){return !isNew(t)&&within(t.revised_at);}
function load(){
 if(catalog){return Promise.resolve(catalog);}
 return api('/catalog?lang='+encodeURIComponent(lang)).then(function(r){
  if(r.status!==200){throw new Error(String(r.status));}
  catalog=r.body.titles||[];return catalog;});
}
// The top bar: Back where a step can be undone (touch has no B button), the note otherwise.
function chrome(){$('backbtn').hidden=!back;}
function select(v){
 if(v.indexOf('cat:')===0){v='cat:all';}
 var b=document.querySelectorAll('.nav');
 for(var i=0;i<b.length;i++){b[i].className=b[i].className.replace(/ on/g,'')+(b[i].getAttribute('data-view')===v?' on':'');}
}
function art(t){return '<div class="art"><img src="'+esc(t.icon)+'" alt="" loading="lazy" decoding="async"></div>';}
var CATNAME={game:'Games',emulator:'Emulators',tool:'Tools',advanced:'Advanced',theme:'Themes',misc:'Misc'};
function card(t){
 var badge=t.ownership==='owned'?'<span class="badge own">Owned</span>':isNew(t)?'<span class="badge">New</span>':isUpdated(t)?'<span class="badge upd">Updated</span>':'';
 return '<button class="card" data-tid="'+esc(t.title_id)+'">'+badge+'<img src="'+esc(t.icon)+'" alt="" loading="lazy" decoding="async">'+
  '<span class="n">'+esc(t.name)+'</span><span class="c">Free</span></button>';
}
function wire(root){
 var b=(root||app).querySelectorAll('.card:not([data-w])');
 for(var j=0;j<b.length;j++){b[j].setAttribute('data-w','1');b[j].addEventListener('click',function(){detail(this.getAttribute('data-tid'));});}
}
// Grids render a page of cards and add the next as focus or scrolling nears the end: a few
// hundred cards and their images at once made every view slow on the console.
var PAGE=24;
function pager(el,ts){
 var shown=0;
 function more(){
  if(shown>=ts.length){return;}
  var d=document.createElement('div');d.innerHTML=ts.slice(shown,shown+PAGE).map(card).join('');
  while(d.firstChild){el.appendChild(d.firstChild);}
  shown=Math.min(ts.length,shown+PAGE); wire(el);
 }
 more();
 el.addEventListener('focus',function(e){var c=el.children;if(c.length-Array.prototype.indexOf.call(c,e.target)<=6){more();}},true);
 var main=document.getElementById('main');
 function near(){if(el.isConnected&&main.scrollTop+main.clientHeight>main.scrollHeight-main.clientHeight){more();}}
 main.addEventListener('scroll',near);
}
// The sort button: one press steps to the next order (a grid's order lasts until another view
// starts; each view passes its default). One button is one stop for the D-pad and one tap.
var sortBy=null;
var sorts={name:['Name',function(a,b){return (a.name||'').localeCompare(b.name||'');}],
 updated:['Recently updated',function(a,b){return changed(b)-changed(a);}],
 size:['Largest',function(a,b){return (b.size_bytes||0)-(a.size_bytes||0);}]};
function chips(v){
 return '<div class="chips">'+CATS.map(function(c){var k='cat:'+c.key;
  return '<button class="chip'+(k===v?' on':'')+'" data-view="'+k+'">'+esc(c.label)+'</button>';}).join('')+'</div>';
}
function grid(ts,title,empty,def,v){
 var by=sortBy||def||'name'; ts=ts.slice().sort(sorts[by][1]);
 var bar=ts.length>1?'<button class="sort" id="sort" type="button"><b>Sort</b> '+sorts[by][0]+'</button>':'';
 app.innerHTML='<div class="head"><h1>'+title+'</h1>'+bar+'</div>'+(v?chips(v):'')+(ts.length?'<div class="grid"></div>':'<p class="empty">'+empty+'</p>');
 if(ts.length){pager(app.querySelector('.grid'),ts);}
 var s=$('sort');
 if(s){s.addEventListener('click',function(){var k=Object.keys(sorts);sortBy=k[(k.indexOf(by)+1)%k.length];view();$('sort').focus();});}
 var c=app.querySelectorAll('.chip');
 for(var i=0;i<c.length;i++){c[i].addEventListener('click',function(){var k=this.getAttribute('data-view');section(k,false);var f=app.querySelector('.chip[data-view="'+k+'"]');if(f){f.focus();}});}
}
function section(v,focusFirst){
 if(blocked){return;}
 if(!view||view.v!==v){sortBy=null;}
 view=function(){section(v,false);}; view.v=v; back=null; select(v); hide(); chrome();
 if(v==='nso'){return info('Nintendo Switch Online','Memberships are not sold on OpenPak: online play and every other Nintendo Switch Online feature are already included with your OpenPak account.');}
 if(v==='redeem'){return info('Redeem Code','Codes are not needed on OpenPak: every title in this shop is free to get.');}
 if(v==='search'){return search();}
 if(v==='items'){return itemsView();}
 load().then(function(ts){
  if(blocked){return;}
  ts=ts.slice();
  if(v==='owned'){
   if(!token){return info('Your Titles','Sign-in has not reached the shop yet, so it cannot tell which titles are yours.');}
   return grid(ts.filter(function(t){return t.ownership==='owned';}),'Your Titles','You have no titles from this shop yet.','name');
  }
  if(v.indexOf('cat:')===0){
   // The sidebar's categories (shopCategories); a category none of them names is Misc.
   var c=v.slice(4), named={game:'Games',emulator:'Emulators',tool:'Tools',advanced:'Advanced',theme:'Themes',misc:'Misc'};
   if(c==='all'){return grid(ts,'All Apps','The shop is empty for now.','name',v);}
   return grid(ts.filter(function(t){return c==='misc'?(!named[t.category]||t.category==='misc'):t.category===c;}),named[c],'No titles in this category yet.','name',v);
  }
  home();
 }).catch(function(e){show('The shop could not be reached ('+e.message+').');app.innerHTML='';});
}

// Game items, unlocked for Rewards points (card #148): the same points and ledger as the OpenPak website
// and the games' own shops. Points only. The section appears only when the shop is configured for it.
// Items are paged server-side (25 cards per page = 5 rows of 5) so the Switch WebApplet stays well
// within its memory budget regardless of how large the Rewards catalog grows.
var GI_PAGE=25, giSummary=null, giSummaryReq=null, giPageCache={}, giGames=[], giLinked=false, pointsNow=0;
var giGame='all', giPage=0, giSeq=0, searchSeq=0;
var GIFT='<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M20 12v8H4v-8M2 7h20v5H2zM12 22V7M12 7H7.5a2.5 2.5 0 1 1 0-5C11 2 12 7 12 7zM12 7h4.5a2.5 2.5 0 1 0 0-5C13 2 12 7 12 7z"/></svg>';
var GIFTBOX='<span class="gift">'+GIFT+'</span>';
var NEEDS={wanda_none:'Wanda',wormwood_none:'Wormwood',wortox_none:'Wortox',wurt_none:'Wurt'};
app.addEventListener('error',function(e){
 var t=e.target;
 if(!t||t.tagName!=='IMG'){return;}
 if(t.classList.contains('pic')){t.outerHTML=GIFTBOX;}
 else if(t.classList.contains('gicon')){t.remove();}
},true);
function needs(it){return (it.locked||[]).map(function(k){return NEEDS[k]||k;}).join(', ');}
function gname(g){
 if(GAMES&&GAMES[g]){return GAMES[g];}
 return String(g||'').replace(/[-_]+/g,' ').replace(/\b\w/g,function(c){return c.toUpperCase();});
}
function gicon(g){
 if(!GAMEICONS||!GAMEICONS[g]){return '';}
 return '<img class="gicon" src="/ashigaru/api/v1/game-items/icon?game='+encodeURIComponent(g)+'" alt="">';
}
function updateBal(){
 var b=$('bal');
 if(giSummary&&giSummary.enabled&&giLinked){b.innerHTML=pointsNow+' <small>points</small>';b.hidden=false;}
 else{b.hidden=true;}
}
function syncItemsMeta(d){
 if(!d){return;}
 if(typeof(d.linked)==='boolean'){giLinked=d.linked;}
 if(typeof(d.balance)==='number'){pointsNow=d.balance;}
 if(d.enabled){$('nav-items').hidden=false;}
 updateBal();
}
function invalidateItems(){giSummary=null;giSummaryReq=null;giPageCache={};}
function loadItemsSummary(force){
 if(!force&&giSummary){return Promise.resolve(giSummary);}
 if(!force&&giSummaryReq){return giSummaryReq;}
 var p=api('/game-items?limit=5&has_art=1').then(function(r){
  var d=r.status===200?r.body:{enabled:false,items:[],games:[],total:0};
  giSummary=d;
  giGames=d.games||[];
  $('nav-items').hidden=!d.enabled;
  syncItemsMeta(d);
  if(giSummaryReq===p){giSummaryReq=null;}
  return d;
 },function(e){
  if(giSummaryReq===p){giSummaryReq=null;}
  throw e;
 });
 giSummaryReq=p;
 return p;
}
function loadItemsPage(game,page,force){
 var key=game+':'+page;
 if(!force&&giPageCache[key]){return Promise.resolve(giPageCache[key]);}
 var qs='?offset='+(page*GI_PAGE)+'&limit='+GI_PAGE;
 if(game&&game!=='all'){qs+='&game='+encodeURIComponent(game);}
 return api('/game-items'+qs).then(function(r){
  if(r.status!==200){throw new Error(String(r.status));}
  var d=r.body||{enabled:false,items:[],total:0};
  syncItemsMeta(d);
  if((!game||game==='all')&&d.games&&d.games.length){giGames=d.games;}
  giPageCache[key]=d;
  return d;
 });
}
function itemArt(it,big){
 if(it.art&&it.item){return '<img class="pic'+(big?' big':'')+'" src="/ashigaru/api/v1/game-items/'+encodeURIComponent(it.item)+'/art" alt="" loading="lazy" decoding="async">';}
 return GIFTBOX;
}
function itemCard(it,i,showGame){
 var lk=!it.owned&&it.locked&&it.locked.length;
 var badge=it.owned?'<span class="badge own">Owned</span>':(it.locked&&it.locked.length?'<span class="badge lock">Needs '+(it.locked.length>1?it.locked.length+' characters':esc(needs(it)))+'</span>':'');
 return '<button class="card item'+(lk?' locked':'')+'" data-i="'+i+'">'+badge+itemArt(it)+'<span class="n">'+esc(it.name)+'</span>'+
  (showGame?'<span class="g">'+esc(gname(it.game))+'</span>':'')+
  '<span class="pts">'+(it.owned?'&nbsp;':it.price+' points')+'</span></button>';
}
function gameChips(){
 if(!giGames.length){return '';}
 var total=0;
 for(var i=0;i<giGames.length;i++){total+=(giGames[i].count||0);}
 var out='<div class="chips" id="gi-chips"><button class="chip'+(giGame==='all'?' on':'')+'" data-game="all">All ('+total+')</button>';
 for(var j=0;j<giGames.length;j++){
  var g=giGames[j];
  out+='<button class="chip'+(giGame===g.game?' on':'')+'" data-game="'+esc(g.game)+'">'+esc(g.name||gname(g.game))+' ('+(g.count||0)+')</button>';
 }
 return out+'</div>';
}
function pagerBar(page,total,idPrefix){
 var pages=Math.max(1,Math.ceil(total/GI_PAGE));
 if(pages<=1){return '';}
 var start=page*GI_PAGE+1, end=Math.min(total,(page+1)*GI_PAGE);
 return '<div class="pager foot"><button class="sort" id="'+idPrefix+'prev" type="button"'+(page<=0?' disabled':'')+'>‹ Previous</button>'+
  '<span class="pinfo">Page '+(page+1)+' of '+pages+' · '+start+'–'+end+' of '+total+'</span>'+
  '<button class="sort" id="'+idPrefix+'next" type="button"'+(page+1>=pages?' disabled':'')+'>Next ›</button></div>';
}
function itemsView(){
 var seq=++giSeq;
 app.innerHTML='<div class="head"><h1>Game Items</h1></div><p class="empty">Loading…</p>';
 loadItemsSummary().then(function(sum){
  if(blocked||seq!==giSeq||!view||view.v!=='items'){return;}
  if(!sum.enabled){return info('Game Items','Game items are not available right now.');}
  if(giGame!=='all'&&!giGames.some(function(g){return g.game===giGame;})){giGame='all';giPage=0;}
  var note=token?(giLinked?'You have '+pointsNow+' points.':'Link this console to your OpenPak account to use points.'):'Sign-in has not reached the shop yet.';
  app.innerHTML='<div class="head"><h1>Game Items</h1></div><p class="msg lead">Unlock extras for your games with Rewards points. '+esc(note)+'</p>'+
   gameChips()+'<div id="gi-body"><p class="empty">Loading…</p></div>';
  var chipsEl=$('gi-chips');
  if(chipsEl){
   var cb=chipsEl.querySelectorAll('.chip');
   for(var k=0;k<cb.length;k++){
    cb[k].addEventListener('click',function(){
     var g=this.getAttribute('data-game');
     if(g===giGame&&giPage===0){return;}
     giGame=g; giPage=0;
     var all=chipsEl.querySelectorAll('.chip');
     for(var m=0;m<all.length;m++){all[m].className='chip'+(all[m].getAttribute('data-game')===giGame?' on':'');}
     renderPage(false);
    });
   }
  }
  function renderPage(focusFirst){
   var pseq=++giSeq;
   var body=$('gi-body');
   if(!body){return;}
   body.innerHTML='<p class="empty">Loading…</p>';
   loadItemsPage(giGame,giPage).then(function(d){
    if(blocked||pseq!==giSeq||!view||view.v!=='items'){return;}
    var list=d.items||[], total=typeof(d.total)==='number'?d.total:list.length;
    if(giPage>0&&!list.length&&total>0){giPage=Math.max(0,Math.ceil(total/GI_PAGE)-1);return renderPage(focusFirst);}
    var hdr=giGame!=='all'?'<h2 class="gh">'+gicon(giGame)+esc(gname(giGame))+'</h2>':'';
    if(!list.length){body.innerHTML=hdr+'<p class="empty">No game items are on offer yet.</p>';return;}
    var showG=giGame==='all';
    body.innerHTML=hdr+'<div class="grid" id="gi-grid">'+list.map(function(it,idx){return itemCard(it,idx,showG);}).join('')+'</div>'+pagerBar(giPage,total,'gi-');
    var c=body.querySelectorAll('.card.item');
    for(var j=0;j<c.length;j++){c[j].addEventListener('click',function(){itemDetail(list[+this.getAttribute('data-i')],function(){section('items',true);});});}
    var prev=$('gi-prev'), next=$('gi-next');
    if(prev){prev.addEventListener('click',function(){if(giPage>0){giPage--;$('main').scrollTop=0;renderPage(true);}});}
    if(next){next.addEventListener('click',function(){if((giPage+1)*GI_PAGE<total){giPage++;$('main').scrollTop=0;renderPage(true);}});}
    if(focusFirst&&c.length){c[0].focus();}
   }).catch(function(e){if(pseq===giSeq){show('The shop could not be reached ('+e.message+').');}});
  }
  renderPage(false);
 }).catch(function(e){if(seq===giSeq){show('The shop could not be reached ('+e.message+').');}});
}
function itemDetail(it,fromFn){
 if(!it){return section('items',true);}
 hide();
 var backTo=fromFn||function(){section('items',true);};
 view=function(){itemDetail(it,backTo);}; view.gi=1; back=backTo; chrome();
 var lockedNow=!it.owned&&it.locked&&it.locked.length;
 var act=it.owned?'<p class="msg">You already have this item.</p>':
  (!giLinked?'<p class="msg">Link this console to your OpenPak account to use points.</p>':
  lockedNow?'<button class="act off" id="needs" type="button">Needs '+esc(needs(it))+'</button><p class="sub">The game needs you to unlock '+esc(needs(it))+' first. Get that character\'s chest, then come back.</p>':
  '<button class="act" id="unlock">Unlock for '+it.price+' points</button><p class="sub">You have '+pointsNow+' points.</p>');
 app.innerHTML='<div class="detail"><div class="art">'+itemArt(it,1)+'</div><div><h1>'+esc(it.name)+'</h1><p class="pub">'+esc(gname(it.game))+'</p>'+
  '<div class="price">'+(it.owned?'Owned':it.price+' points')+'</div><div class="acts">'+act+'</div>'+
  '<h2>Details</h2><div class="kv"><b>Game</b><span>'+esc(gname(it.game))+'</span><b>Type</b><span>'+esc(it.slot||'item')+'</span><b>Cost</b><span>'+it.price+' points</span></div></div></div>';
 var nd=$('needs'); if(nd){nd.focus();}
 var u=$('unlock'); if(u){u.focus();u.addEventListener('click',function(){unlock(it,backTo);});}
}
function unlock(it,fromFn){
 hide(); app.innerHTML='<p class="empty">Unlocking '+esc(it.name)+'…</p>';
 api('/game-items/redeem',{method:'POST',headers:{'Content-Type':'application/json'},
  body:JSON.stringify({game:it.game,game_ref:it.game_ref,expected_price:it.price,trans_id:'nx'+Date.now()+Math.random().toString(36).slice(2,8)})}).then(function(r){
  if(r.status===200){report({event:'game_item_unlocked',game:it.game,game_ref:it.game_ref});
   it.owned=true;
   if(r.body&&typeof(r.body.balance)==='number'){pointsNow=r.body.balance;updateBal();}
   invalidateItems();
   loadItemsSummary(true).catch(function(){});
   itemDetail(it,fromFn);
   app.insertAdjacentHTML('afterbegin','<p class="msg ok">Unlocked. It will show up in the game.</p>');
   return;}
  var c=r.body&&r.body.code;
  if(r.body&&typeof(r.body.balance)==='number'){pointsNow=r.body.balance;updateBal();}
  if(c==='owned'){it.owned=true;}
  var m=r.status===402?'You need '+(it.price-(r.body.balance||0))+' more points for this item.':c==='owned'?'You already have this item.':c==='requires'?'The game needs you to unlock a character first.':c==='price_mismatch'?'The points cost changed. Open the list again.':r.status===404?'Link this console to your OpenPak account to use points.':'This item could not be unlocked right now.';
  invalidateItems();
  loadItemsSummary(true).catch(function(){});
  itemDetail(it,fromFn);show(m);
 }).catch(function(){itemDetail(it,fromFn);show('The points ledger could not be reached.');});
}
var SEARCHQ='', SEARCHCAT='all', SEARCHPRICE='any';
var PRICES={any:'Any',free:'Free',points:'Points'};
function search(){
 app.innerHTML='<div class="srow"><input class="search" id="q" type="text" placeholder="Enter keyword" autocomplete="off"><button class="act" id="go" type="button">Search</button></div>'+
  '<div class="fl"><button class="sort" id="fcat" type="button"><b>Category</b> <span id="fcatv"></span></button><button class="sort" id="fpts" type="button"><b>Price</b> <span id="fptsv"></span></button></div><div id="res"></div>';
 var q=$('q'); q.value=SEARCHQ;
 function lab(){var c=CATS.filter(function(x){return x.key===SEARCHCAT;})[0];$('fcatv').textContent=c?c.label:'All';}
 lab();
 function plab(){$('fptsv').textContent=PRICES[SEARCHPRICE];}
 plab();
 function run(){
  SEARCHQ=q.value;
  var seq=++searchSeq;
  var s=q.value.trim().toLowerCase();
  if(!s){$('res').innerHTML='';return;}
  var wantItems=SEARCHCAT==='all'&&SEARCHPRICE!=='free';
  var ip=wantItems?api('/game-items?q='+encodeURIComponent(s)+'&limit=10').then(function(r){return r.status===200&&r.body.enabled?(r.body.items||[]):[];}).catch(function(){return [];}):Promise.resolve([]);
  Promise.all([load(),ip]).then(function(r){
   if(blocked||seq!==searchSeq||!view||view.v!=='search'){return;}
   var ts=r[0], ih=r[1];
   var hit=SEARCHPRICE!=='points'?ts.filter(function(t){return (t.name+' '+(t.publisher||'')).toLowerCase().indexOf(s)>=0&&(SEARCHCAT==='all'||t.category===SEARCHCAT);}):[];
   $('res').innerHTML=(hit.length?'<div class="rowh"><h2>Titles</h2></div><div class="grid" id="tg"></div>':'')+(ih.length?'<div class="rowh"><h2>Game Items</h2></div><div class="grid" id="ig">'+ih.map(function(it,idx){return itemCard(it,idx,true);}).join('')+'</div>':'')+(hit.length||ih.length?'':'<p class="empty">No titles match “'+esc(q.value)+'”.</p>');
   if(hit.length){pager($('tg'),hit);}
   var c=$('res').querySelectorAll('.card.item');for(var j=0;j<c.length;j++){c[j].addEventListener('click',function(){itemDetail(ih[+this.getAttribute('data-i')],function(){section('search',false);});});}
  });
 }
 var stimer=null;
 q.addEventListener('input',function(){clearTimeout(stimer);stimer=setTimeout(run,180);});
 q.addEventListener('change',function(){clearTimeout(stimer);run();});
 $('go').addEventListener('click',function(){clearTimeout(stimer);run();});
 $('fpts').addEventListener('click',function(){var k=Object.keys(PRICES);SEARCHPRICE=k[(k.indexOf(SEARCHPRICE)+1)%k.length];plab();run();$('fpts').focus();});
 $('fcat').addEventListener('click',function(){var k=CATS.map(function(c){return c.key;});SEARCHCAT=k[(k.indexOf(SEARCHCAT)+1)%k.length];lab();run();$('fcat').focus();});
 // Leave A and Enter to the console browser's native input activation so swkbd opens when
 // the player selects the search box (do not preventDefault or blur/refocus on a timer).
 if(SEARCHQ){run();}
}
// Home: the carousel, then rows of tiles (the console eShop's Discover page).
var slide=0, slideTimer=null;
function home(){
 Promise.all([load(),loadItemsSummary().catch(function(){return {enabled:false,items:[]};})]).then(function(r){
  if(blocked||!view||view.v!=='highlights'){return;}
  var ts=r[0].slice(),d=r[1],its=d.enabled?(d.items||[]):[];
  ts.sort(sorts.updated[1]);
  var slides=[];
  if(its.length){var pics=its.slice(0,3);
   slides.push({k:'Game Items',h:'Unlock extras with Rewards points',s:'Chests and cosmetics for '+esc(gname(its[0].game))+' and more.',go:'items',
    pics:gicon(its[0].game)+pics.map(function(x){return '<img src="/ashigaru/api/v1/game-items/'+encodeURIComponent(x.item)+'/art" alt="">';}).join('')});}
  if(ts.length){slides.push({k:'New and updated',h:esc(ts[0].name),s:esc(ts[0].publisher||'Free homebrew'),tid:ts[0].title_id,pics:'<img src="'+esc(ts[0].icon)+'" alt="">'});}
  if(ts.length>1){slides.push({k:'Free to get',h:esc(ts[1].name),s:esc(ts[1].publisher||'Free homebrew'),tid:ts[1].title_id,pics:'<img src="'+esc(ts[1].icon)+'" alt="">'});}
  function hero(){var s=slides[slide%slides.length];
   return '<button class="hero" id="hero"><span class="t"><span class="k">'+s.k+'</span><div class="h">'+s.h+'</div><span class="s">'+s.s+'</span></span><span class="pics">'+s.pics+'</span></button>'+
    '<div class="dots">'+slides.map(function(_,i){return '<i class="'+(i===slide%slides.length?'on':'')+'"></i>';}).join('')+'</div>';}
  var h=slides.length?'<div id="car">'+hero()+'</div>':'';
  var row1='<div class="rowh"><h2>New and updated</h2><span class="more">Browse all</span></div><div class="grid" id="hg"></div>';
  var rowItems=its.slice(0,5);
  var row2=rowItems.length?'<div class="rowh"><h2>Game Items</h2><span class="more">See all</span></div><div class="grid" id="hi">'+rowItems.map(function(x,idx){return itemCard(x,idx,true);}).join('')+'</div>':'';
  app.innerHTML=h+row1+row2;
  var g=$('hg');if(g){g.innerHTML=ts.slice(0,5).map(card).join('');wire(g);}
  var c=app.querySelectorAll('#hi .card.item');for(var j=0;j<c.length;j++){c[j].addEventListener('click',function(){itemDetail(rowItems[+this.getAttribute('data-i')],function(){section('highlights',true);});});}
  function bind(){var b=$('hero');if(!b){return;}b.addEventListener('click',function(){var s=slides[slide%slides.length];if(s.go){section(s.go,true);}else{detail(s.tid);}});}
  bind();
  if(slideTimer){clearInterval(slideTimer);}
  if(slides.length>1){slideTimer=setInterval(function(){if(!$('car')){clearInterval(slideTimer);return;}slide++;$('car').innerHTML=hero();bind();},6000);}
 }).catch(function(e){show('The shop could not be reached ('+e.message+').');app.innerHTML='';});
}
function info(h,body){
 app.innerHTML='<div class="head"><h1>'+esc(h)+'</h1></div><p class="msg">'+esc(body)+'</p>';
}
function showUnavailable(){
 blocked=true; view=null; back=null; hide(); chrome();
 if(slideTimer){clearInterval(slideTimer);slideTimer=null;}
 var side=$('side'); if(side){side.hidden=true;}
 var main=$('main'); if(main){main.style.left='0';}
 app.innerHTML='<div class="head"><h1>DLC purchases are not supported</h1></div>'+
  '<p class="msg">OpenPak does not support purchasing or downloading commercial games, DLC, or in-game Nintendo eShop add-ons. The OpenPak eShop only distributes free homebrew software and its updates.</p>'+
  '<div class="acts" style="margin-top:3vh"><button class="act" id="exit" type="button">Return to game</button></div>';
 var b=$('exit'); if(b){b.addEventListener('click',closeShop);b.focus();}
}
function detail(tid,direct){
 var from=view; hide();
 view=function(){detail(tid,direct);}; back=function(){from();}; chrome();
 app.innerHTML='<p class="empty">Loading…</p>';
 api('/catalog/'+encodeURIComponent(tid)+'?lang='+encodeURIComponent(lang)).then(function(r){
  if(blocked){return;}
  var t=r.body;
  if(r.status!==200||!t){if(direct){return showUnavailable();}show('This title is not in the OpenPak shop.');return section('highlights',true);}
  var own=t.ownership, act='';
  if(own==='owned'){act='<button class="act" id="dl">'+'Download'+'</button>';}
  else if(own==='revoked'){act='<p class="msg">This title is no longer licensed on this account.</p>';}
  else if(!bridge.present){act='<p class="msg">Getting titles needs the console. This page is open in a plain browser.</p>';}
  else{act='<button class="act" id="acq">Free download</button>';}
  var dist=t.distribution||{};
  var shots=(t.screenshots||[]).map(function(u){return '<img src="'+esc(u)+'" alt="">';}).join('');
  var facts='<span>'+esc(CATNAME[t.category]||'Misc')+'</span><span>Version '+esc(t.version_label||t.version)+'</span><span>'+human(t.size_bytes||0)+'</span>';
  app.innerHTML='<div class="detail">'+art(t)+'<div><h1>'+esc(t.name)+'</h1><p class="pub">'+esc(t.publisher||'')+'</p>'+
   '<div class="price">Free</div><div class="facts">'+facts+'</div><div class="acts">'+act+'</div></div></div>'+
   (t.description?'<h2>About</h2><p class="desc">'+esc(t.description)+'</p>':'')+
   (t.changelog?'<h2>What\'s new</h2><p class="desc notes">'+esc(t.changelog)+'</p>':'')+
   (shots?'<div class="shots">'+shots+'</div>':'')+
   '<h2>Details</h2><div class="kv">'+
   (t.released_at?'<b>Released</b><span>'+esc(new Date(t.released_at*1000).toLocaleDateString())+'</span>':'')+
   (changed(t)?'<b>Updated</b><span>'+esc(new Date(changed(t)*1000).toLocaleDateString())+'</span>':'')+
   '<b>Play modes</b><span>'+esc((t.compatibility||[]).join(', ')||'—')+'</span>'+
   (dist.permission?'<b>License</b><span>'+esc(dist.permission)+'</span>':'')+
   (dist.source?'<b>Source</b><span class="src">'+esc(dist.source)+'</span>':'')+'</div>';
  var a=$('acq')||$('dl');
  if($('acq')){$('acq').addEventListener('click',function(){acquire(t);});}
  if($('dl')){$('dl').addEventListener('click',function(){startDownload(t);});}
  if(a){a.focus();}
 }).catch(function(){show('This title could not be reached.');});
}

function acquire(t){
 hide(); app.innerHTML='<p class="empty">Getting '+esc(t.name)+'…</p>';
 api('/catalog/'+t.title_id+'/acquire',{method:'POST'}).then(function(r){
  if(r.status===200){
   report({event:'acquired',title_id:t.title_id,elicense_id:r.body.elicense_id,already_owned:r.body.already_owned});
   catalog=null; startDownload(t);
  }else{
   show('Could not get it: '+((r.body.error&&r.body.error.message)||r.status));
   detail(t.title_id);
  }
 });
}

// The native chain after an acquisition: requestSyncRights makes NIM fetch the account's
// rights from dragons, then requestDownloadTaskListOnEnd makes it fetch its download list
// from pushmo, which lists the task created here. The page only hands over; the download
// itself is NIM's.
function syncRights(next){
 var moved=false; function go(){if(!moved){moved=true;next();}}
 if(!nxCall('requestSyncRights',[],function(r){report({event:'sync_rights',where:r.where,absent:!!r.absent,result:brief(r.value)});go();})){go();return;}
 setTimeout(go,8000);
}
function handOff(t){
 if(!nxCall('requestDownloadTaskListOnEnd',[],function(r){report({event:'download_task_list',where:r.where,absent:!!r.absent,result:brief(r.value)});})){
  report({event:'download_task_list',absent:true});
 }
}
function startDownload(t){
 hide(); app.innerHTML='<p class="empty">Preparing download…</p>';
 api('/tasks',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({title_id:t.title_id})}).then(function(r){
  if(r.status!==200){show('Download refused: '+((r.body.error&&r.body.error.message)||r.status));detail(t.title_id);return;}
  var id=r.body.id;
  syncRights(function(){
   handOff(t);
   app.innerHTML='<div class="detail">'+art(t)+'<div><h1>'+esc(t.name)+'</h1>'+
    '<p class="pub">The download has started. Returning to the HOME Menu…</p>'+
    '<div class="acts"><button class="act" id="done">Close the shop</button><button class="act plain" id="cancel">Cancel download</button></div></div></div>';
   $('done').addEventListener('click',closeShop);
   $('cancel').addEventListener('click',function(){api('/tasks/'+id+'/cancel',{method:'POST'}).then(function(){handOff(t);detail(t.title_id);});});
   $('done').focus();
   // Like Nintendo's shop: leave at once when the list is handed over (the bridge call only
   // sets a flag, and NIM fetches the download list when the shop ends). The buttons stay
   // for a refused exit.
   closeShop();
  });
 });
}

// The controller: B goes back one step, and from a section it leaves the shop.
document.addEventListener('keydown',function(e){
 var k=e.key||e.keyCode;
 if(e.target&&e.target.id==='q'&&(k==='Backspace'||k===8)){return;}
 if(k==='Escape'||k==='Backspace'||k===27||k===8){e.preventDefault();if(back){back();}else{closeShop();}}
});
nxFooterSetup({B:function(){if(back){back();}else{closeShop();}}},report);
$('backbtn').addEventListener('click',function(){if(back){back();}});
var navs=document.querySelectorAll('.nav');
for(var i=0;i<navs.length;i++){navs[i].addEventListener('click',function(){section(this.getAttribute('data-view'),true);});}

// The scene systemWeb opened, from the savanna path (bugyo's /ashigaru/ lands on the top).
// OpenPak's shop carries homebrew and its updates only: add-on content, tickets,
// subscriptions, memberships and codes are Nintendo's commerce, and their scenes say so.
function isSysID(id){
 id=String(id||'').trim().toLowerCase().replace(/^0x/,'');
 return !id||/^0+$/.test(id)||(id.length===16&&id.indexOf('010000000000')===0);
}
function parseParams(v){
 if(!v){return null;}
 if(typeof(v)==='object'){return v;}
 if(typeof(v)!=='string'){return null;}
 var o={},s=v.replace(/^\?/,'').split('&');
 for(var i=0;i<s.length;i++){if(!s[i])continue;var kv=s[i].split('=');o[decodeURIComponent(kv[0])]=decodeURIComponent((kv[1]||'').replace(/\+/g,' '));}
 return o;
}
function checkExtraParams(){
 if(!bridge.present){return;}
 nxCall('getAdditionalQueryParameters',[],function(r){
  if(blocked||!r||r.absent||!r.value||r.value.error){return;}
  var o=parseParams(r.value.query||r.value);
  if(!o||!Object.keys(o).length){return;}
  report({event:'additional_query',value:brief(r.value)});
  var sc=String(o.scene||'').toLowerCase();
  if(/^(add_on_content|dlc|consumable|subscription|manage_subscriptions|ticket_item_groups|catalog_ticket)/.test(sc)||
     String(o.mode||'').toLowerCase()==='mini'||o.dst_nsuid||o.nsuid){
   showUnavailable();return;
  }
  var dst=o.dst_app_id||o.app_id||o.application_id;
  if(dst){select('highlights');view=function(){section('highlights',false);};detail(String(dst).toLowerCase(),true);return;}
  if(o.src_app_id&&!isSysID(o.src_app_id)){showUnavailable();}
 });
}
function route(){
 var p=location.pathname.replace(/\/$/,''), m;
 if(/^\/detail\/application_items\//.test(p)||/^\/catalog_tickets\//.test(p)||Q.dst_nsuid||Q.nsuid){return showUnavailable();}
 if((m=p.match(/^\/detail\/([^\/]+)/))){select('highlights');view=function(){section('highlights',false);};return detail(decodeURIComponent(m[1]).toLowerCase(),true);}
 if(Q.dst_app_id){select('highlights');view=function(){section('highlights',false);};return detail(Q.dst_app_id.toLowerCase(),true);}
 if(p==='/my'||p==='/shelf'){return section('owned',true);}
 if(p==='/membership'||Q.landing_page==='nso'){return section('nso');}
 if(p==='/redeem/input'){return section('redeem');}
 section('highlights');
 var h=document.querySelector('.nav');if(h){h.focus();}
 checkExtraParams();
}

if(!bridge.present){show('This is the console shop opened in a plain browser: browsing works, getting titles does not.');}
report({event:'page',path:location.pathname,query:location.search,bridge:bridge.present});
route();
loadItemsSummary().catch(function(){});
identify(function(){catalog=null;invalidateItems();loadItemsSummary(true).catch(function(){});avatar();report({event:'identified'});if(!blocked&&view){view();}});
})();
`
