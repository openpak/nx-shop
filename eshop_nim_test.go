package main

// The 22.5.0 eShop surface: the savanna storefront, the NIM download/update hosts (pushmo,
// tagaya, superfly, veer), the d4c metadata hosts that must not reach atum, and the rights
// arrays NIM reads. Shapes are the firmware facts recorded in eshop_nim.go and shop.go.

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"github.com/openpak/nx-common/nxtls"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func hostReq(s *server, host, method, path, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "https://"+host+path, strings.NewReader(body))
	req.Host = host
	req.Header.Set("User-Agent", consoleUA())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

const savannaHost = "hac.lp1.savanna.srv.nintendo.net"

// Every scene path systemWeb builds answers 200 with a working exit path: storefront
// scenes load the OpenPak storefront, while Nintendo DLC/ticket scenes render the
// dedicated unavailable notice. The page API and icons answer on savanna too.
func TestSavannaServesEverySceneAndTheSharedAPI(t *testing.T) {
	s := shopServerFor(t)
	for _, path := range []string{
		"/top", "/top?landing_page=sale&mode=full", "/detail/" + testTitleID + "?dst_app_id=x&news_id=1&edition=2",
		"/search/result/conditions?q=a", "/my?tab=owned", "/membership?pwl_reason=1&pwl_app_id=2",
		"/redeem/input", "/shelf", "/",
	} {
		rec := hostReq(s, savannaHost, "GET", path, "", "")
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "requestNaIdToken") {
			t.Errorf("savanna %s = %d, want the storefront", path, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "eshop://success") {
			t.Errorf("savanna %s: no way to close the shop", path)
		}
	}
	for _, path := range []string{
		"/detail/application_items/0100000000010000/dlc_items", "/catalog_tickets/123",
	} {
		rec := hostReq(s, savannaHost, "GET", path, "", "")
		body := rec.Body.String()
		if rec.Code != 200 || !strings.Contains(body, "DLC purchases are not supported") || !strings.Contains(body, "Return to game") {
			t.Errorf("savanna %s = %d, want the DLC unavailable notice", path, rec.Code)
		}
		if !strings.Contains(body, "eshop://success") || !strings.Contains(body, "endApplet") {
			t.Errorf("savanna %s: unavailable notice lacks exit path", path)
		}
	}
	if rec := hostReq(s, savannaHost, "GET", "/ashigaru/api/v1/catalog", "", ""); rec.Code != 200 {
		t.Errorf("page API on savanna = %d", rec.Code)
	}
	if rec := hostReq(s, savannaHost, "GET", "/favicon.ico", "", ""); rec.Code != 404 {
		t.Errorf("unknown savanna path = %d, want a recorded 404", rec.Code)
	}
	// bugyo stays an alias.
	if rec := shopReq(s, "GET", "/ashigaru/", "", ""); rec.Code != 200 {
		t.Errorf("bugyo alias = %d", rec.Code)
	}
}

// The browser has no client certificate: no shop name may be asked for one. nx-baas asks
// only on its dauth names; this listener never asks at all.
func TestSavannaIsNotAskedForAClientCertificate(t *testing.T) {
	conf := nxtls.ServerConfig(logPrefix, fixedNames, t.TempDir(), false)
	if conf.ClientAuth != tls.NoClientCert || conf.GetConfigForClient != nil {
		t.Fatalf("the shop listener requests client certificates (ClientAuth %v)", conf.ClientAuth)
	}
}

// The diagnostic page probes the 22.5.0 names and no longer the ones absent from it.
func TestDiagPageProbesThe2250BridgeNames(t *testing.T) {
	s := shopServerFor(t)
	body := shopReq(s, "GET", "/ashigaru/diag", "", "").Body.String()
	for _, want := range []string{"requestNaIdToken", "setNsaIdTokenAvailableCallback", "requestSyncRights",
		"requestDownloadTaskListOnEnd", "getFreeSizeUsb", "requestSignedDeviceIdentifierForNintendoAccount"} {
		if !strings.Contains(body, want) {
			t.Errorf("diag page does not probe %s", want)
		}
	}
	for _, gone := range []string{"requestNaAuthToken", "setNaAuthTokenAvailableCallback", "requestRegisterDeviceAccount",
		"getDeviceAccountInfo", "clearNaAuthTokenCache"} {
		if strings.Contains(body, gone) {
			t.Errorf("diag page still probes %s, which 22.5.0 does not have", gone)
		}
	}
}

// The page may identify with the NSA id token our BAAS issues; it names the account the
// user carries.
func TestShopPrincipalAcceptsOurNsaIDToken(t *testing.T) {
	s := shopServerFor(t)
	u := testCore(s).userByPID(7)
	testCore(s).setNaID(u.ID, testNAID)
	tok := nsaIDTokenFor(s, u.ID)
	rec := shopReq(s, "GET", "/ashigaru/api/v1/ownership", tok, "")
	if rec.Code != 200 {
		t.Fatalf("ownership with an NSA id token = %d: %s", rec.Code, rec.Body.String())
	}
}

// ---------- updates: catalog with a patch ----------

const testPatchID = "0f9f0c0ffee00800"

// withPatch publishes an update for the test title, as an operator editing catalog.json.
func withPatch(t *testing.T, s *server, version uint32) {
	t.Helper()
	dir := s.shop.dir
	if err := os.WriteFile(filepath.Join(dir, "patch.nca"), []byte("patch-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	entries := []*ShopTitle{{
		TitleID: testTitleID, Publisher: "OpenPak", Version: 0, VersionLabel: "1.0.0",
		Distribution: ShopDistribution{Source: "test", Permission: "test"},
		Localized:    map[string]ShopText{"en-US": {Name: "Patched"}},
		UpdatedAt:    int64(version),
		Patch: &ShopPatch{Version: version, VersionLabel: "1.0.1", Content: []ShopContent{{
			ContentID: "aa00000000000000000000000000000a", File: "patch.nca", Size: 11,
		}}},
	}}
	b, _ := json.Marshal(entries)
	path := filepath.Join(dir, "catalog.json")
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	// A distinct mtime per publish, as a real edit has.
	mt := time.Unix(1_700_000_000+int64(version), 0)
	os.Chtimes(path, mt, mt)
}

// The version list carries every title's newest version, with an ETag that holds until a
// version is published and then changes.
func TestTagayaVersionListFollowsPublishedUpdates(t *testing.T) {
	s := shopServerFor(t)
	const host = "tagaya.hac.lp1.eshop.nintendo.net"
	rec := hostReq(s, host, "GET", "/tagaya/hac_versionlist", "", "")
	if rec.Code != 200 {
		t.Fatalf("versionlist = %d", rec.Code)
	}
	var doc struct {
		LastModified int64 `json:"last_modified"`
		Titles       []struct {
			ID              string `json:"id"`
			Version         uint32 `json:"version"`
			RequiredVersion uint32 `json:"required_version"`
		} `json:"titles"`
	}
	json.Unmarshal(rec.Body.Bytes(), &doc)
	if len(doc.Titles) != 1 || doc.Titles[0].ID != testTitleID || doc.Titles[0].Version != 65536 {
		t.Fatalf("versionlist = %s", rec.Body.String())
	}
	etag := rec.Header().Get("ETag")
	req := httptest.NewRequest("GET", "https://"+host+"/tagaya/hac_versionlist", nil)
	req.Host = host
	req.Header.Set("If-None-Match", etag)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	if w.Code != http.StatusNotModified {
		t.Errorf("unchanged list with If-None-Match = %d, want 304", w.Code)
	}

	withPatch(t, s, 131072)
	rec = hostReq(s, host, "GET", "/tagaya/hac_versionlist", "", "")
	json.Unmarshal(rec.Body.Bytes(), &doc)
	if doc.Titles[0].Version != 131072 {
		t.Errorf("published update not in the list: %s", rec.Body.String())
	}
	if rec.Header().Get("ETag") == etag {
		t.Errorf("ETag did not change when a version was published")
	}
}

// superfly's dv answers the recovered array shape: the application and its patch.
func TestSuperflyVersionLookupAnswersFromTheCatalog(t *testing.T) {
	s := shopServerFor(t)
	withPatch(t, s, 131072)
	rec := hostReq(s, "superfly.hac.lp1.d4c.nintendo.net", "GET", "/v1/a/"+testTitleID+"/dv", "", "")
	if rec.Code != 200 {
		t.Fatalf("dv = %d: %s", rec.Code, rec.Body.String())
	}
	var got []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("dv is not a JSON array: %s", rec.Body.String())
	}
	if len(got) != 2 || got[0]["title_type"] != "Application" || got[1]["title_type"] != "Patch" ||
		got[1]["title_id"] != testPatchID || got[1]["version"] != float64(131072) {
		t.Errorf("dv = %v", got)
	}
	if rec := hostReq(s, "superfly.hac.lp1.d4c.nintendo.net", "GET", "/v1/a/0100000000010000/dv", "", ""); rec.Code != 404 {
		t.Errorf("dv for a title we do not carry = %d, want 404", rec.Code)
	}
}

// pushmo lists the account's open download tasks — the application and its update — with
// a stable ETag and 304 on a repeat.
func TestPushmoListsOpenTasksWithETags(t *testing.T) {
	s := shopServerFor(t)
	withPatch(t, s, 131072)
	tok := naIDTokenFor(s)
	linkConsole(t, s)
	shopReq(s, "POST", "/ashigaru/api/v1/catalog/"+testTitleID+"/acquire", tok, "")
	if rec := shopReq(s, "POST", "/ashigaru/api/v1/tasks", tok, `{"title_id":"`+testTitleID+`"}`); rec.Code != 200 {
		t.Fatalf("task = %d: %s", rec.Code, rec.Body.String())
	}
	const host = "pushmo.hac.lp1.eshop.nintendo.net"
	rec := hostReq(s, host, "GET", "/pushmo/d/"+testDevice+".json", "", "")
	if rec.Code != 200 {
		t.Fatalf("pushmo d = %d", rec.Code)
	}
	var doc struct {
		Tasks []struct {
			ID     string `json:"id"`
			Owner  string `json:"owner_application"`
			Titles []struct {
				ID      string `json:"id"`
				Version uint32 `json:"version"`
				Type    string `json:"type"`
			} `json:"titles"`
		} `json:"tasks"`
	}
	json.Unmarshal(rec.Body.Bytes(), &doc)
	if len(doc.Tasks) != 1 || len(doc.Tasks[0].ID) != 36 || doc.Tasks[0].Owner != testTitleID ||
		len(doc.Tasks[0].Titles) != 2 || doc.Tasks[0].Titles[1].Type != "Patch" || doc.Tasks[0].Titles[1].ID != testPatchID {
		t.Fatalf("pushmo d = %s", rec.Body.String())
	}
	etag := rec.Header().Get("ETag")
	if etag == "" || hostReq(s, host, "GET", "/pushmo/d/"+testDevice+".json", "", "").Header().Get("ETag") != etag {
		t.Errorf("ETag missing or unstable")
	}
	req := httptest.NewRequest("GET", "https://"+host+"/pushmo/d/"+testDevice+".json", nil)
	req.Host = host
	req.Header.Set("If-None-Match", etag)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	if w.Code != http.StatusNotModified {
		t.Errorf("If-None-Match = %d, want 304", w.Code)
	}
	if rec := hostReq(s, host, "GET", "/pushmo/p/"+testDevice+".json", "", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"tasks":[]`) {
		t.Errorf("pushmo p (unknown id) = %d %s", rec.Code, rec.Body.String())
	}
}

// NIM asks /pushmo/p/<penne id>: the registration's BAAS user leads to the Nintendo
// Account the tasks belong to.
func TestPushmoPListsTheTasksOfThePenneRegistrationsAccount(t *testing.T) {
	s := shopServerFor(t)
	tok := naIDTokenFor(s)
	shopReq(s, "POST", "/ashigaru/api/v1/catalog/"+testTitleID+"/acquire", tok, "")
	if rec := shopReq(s, "POST", "/ashigaru/api/v1/tasks", tok, `{"title_id":"`+testTitleID+`"}`); rec.Code != 200 {
		t.Fatalf("task = %d: %s", rec.Code, rec.Body.String())
	}
	u := testCore(s).userByPID(7)
	testCore(s).setNaID(u.ID, testNAID)
	penneID := testPenne(s).register(u.ID)
	rec := hostReq(s, "pushmo.hac.lp1.eshop.nintendo.net", "GET", "/pushmo/p/"+penneID+".json", "", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"owner_application":"`+testTitleID+`"`) {
		t.Fatalf("pushmo p = %d %s", rec.Code, rec.Body.String())
	}
}

// Regression (openpak/prds#636): on a multi-profile console or shared Penne registration,
// an older open task for the same title on an earlier account must never shadow a newer
// download request from a later account — otherwise pushmo returns 304 and NIM never starts
// the install.
func TestPushmoMultiAccountPicksNewestTaskPerTitle(t *testing.T) {
	s := shopServerFor(t)
	const na2 = "2233445566778899"
	u1 := testCore(s).userByPID(7)
	testCore(s).setNaID(u1.ID, testNAID)
	testCore(s).addUser("fedcba9876543210", 8, "tester2")
	u2 := testCore(s).userByPID(8)
	testCore(s).rememberNA(na2, u2.ID)
	testCore(s).setNaID(u2.ID, na2)

	tok1 := naIDTokenForNA(s, testNAID)
	tok2 := naIDTokenForNA(s, na2)
	shopReq(s, "POST", "/ashigaru/api/v1/catalog/"+testTitleID+"/acquire", tok1, "")
	shopReq(s, "POST", "/ashigaru/api/v1/catalog/"+testTitleID+"/acquire", tok2, "")

	r1 := shopReq(s, "POST", "/ashigaru/api/v1/tasks", tok1, `{"title_id":"`+testTitleID+`"}`)
	if r1.Code != 200 {
		t.Fatalf("task1 = %d: %s", r1.Code, r1.Body.String())
	}
	id1 := decodeBody(t, r1)["id"].(string)
	// Age u1's task so u2's task is clearly newer.
	s.shop.mu.Lock()
	for _, tk := range s.shop.Tasks {
		if tk.ID == id1 {
			tk.CreatedAt -= 3600
			tk.UpdatedAt -= 3600
		}
	}
	s.shop.mu.Unlock()

	penneID := testPenne(s).register(u1.ID)
	testPenne(s).mu.Lock()
	testPenne(s).regs[penneID].Users = []string{u2.ID}
	testPenne(s).mu.Unlock()

	const host = "pushmo.hac.lp1.eshop.nintendo.net"
	rec1 := hostReq(s, host, "GET", "/pushmo/p/"+penneID+".json", "", "")
	if rec1.Code != 200 || !strings.Contains(rec1.Body.String(), taskUUID(id1)) {
		t.Fatalf("pushmo before u2 = %d %s", rec1.Code, rec1.Body.String())
	}
	etag1 := rec1.Header().Get("ETag")

	// Now u2 (later in the Penne registration's account list) downloads the same title.
	r2 := shopReq(s, "POST", "/ashigaru/api/v1/tasks", tok2, `{"title_id":"`+testTitleID+`"}`)
	if r2.Code != 200 {
		t.Fatalf("task2 = %d: %s", r2.Code, r2.Body.String())
	}
	id2 := decodeBody(t, r2)["id"].(string)

	req := httptest.NewRequest("GET", "https://"+host+"/pushmo/p/"+penneID+".json", nil)
	req.Host = host
	req.Header.Set("User-Agent", consoleUA())
	req.Header.Set("If-None-Match", etag1)
	rec2 := httptest.NewRecorder()
	s.ServeHTTP(rec2, req)
	if rec2.Code != 200 {
		t.Fatalf("expected 200 after newer task on second account, got %d (ETag stuck on stale task)", rec2.Code)
	}
	if !strings.Contains(rec2.Body.String(), taskUUID(id2)) || strings.Contains(rec2.Body.String(), taskUUID(id1)) {
		t.Fatalf("pushmo should return u2's newer task %s, not u1's older %s; got %s", taskUUID(id2), taskUUID(id1), rec2.Body.String())
	}
	if rec2.Header().Get("ETag") == etag1 {
		t.Fatalf("expected new ETag after newer task on second account, still %s", etag1)
	}

	// Same-second tie-break: a later-appended task on u1 with identical CreatedAt/UpdatedAt still wins.
	s.shop.mu.Lock()
	var ts int64
	for _, tk := range s.shop.Tasks {
		if tk.ID == id2 {
			ts = tk.CreatedAt
		}
	}
	id3 := "33333333333333333333333333333333"
	s.shop.Tasks = append(s.shop.Tasks, &ShopTask{
		ID: id3, AccountID: testNAID, TitleID: testTitleID, State: "queued", CreatedAt: ts, UpdatedAt: ts,
	})
	s.shop.mu.Unlock()
	rec3 := hostReq(s, host, "GET", "/pushmo/p/"+penneID+".json", "", "")
	if rec3.Code != 200 || !strings.Contains(rec3.Body.String(), taskUUID(id3)) {
		t.Fatalf("same-second later task did not win: %d %s", rec3.Code, rec3.Body.String())
	}
}

// An update's content is served under its application's token.
func TestAtumServesPatchContentUnderTheApplicationToken(t *testing.T) {
	s := shopServerFor(t)
	withPatch(t, s, 131072)
	tok := naIDTokenFor(s)
	linkConsole(t, s)
	shopReq(s, "POST", "/ashigaru/api/v1/catalog/"+testTitleID+"/acquire", tok, "")
	rec := dragonsReq(s, "dragonst.hac.lp1.dragons.nintendo.net", "POST", "/v2/edge_token/issue",
		`{"title_ids":["`+testTitleID+`","`+testPatchID+`"]}`)
	edge := decodeBody(t, rec)["dragons_edge_token"].(string)
	req := httptest.NewRequest("GET", "https://atum.hac.lp1.d4c.nintendo.net/c2/"+testPatchID+"/c/c/aa00000000000000000000000000000a", nil)
	req.Host = "atum.hac.lp1.d4c.nintendo.net"
	req.Header.Set("User-Agent", consoleUA())
	req.Header.Set("X-Nintendo-DenebEdgeToken", "Bearer "+edge)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	if w.Code != 200 || w.Body.String() != "patch-bytes" {
		t.Errorf("patch content = %d %q", w.Code, w.Body.String())
	}
}

// veer picks atum, in the recovered {ttl, weights[{vendor, weight}]} shape. The vendor is
// NIM's CDN name for atum ("akamai"); "atum" itself is not in either firmware's table.
// 22.x asks /v5, 23.x /v6.
func TestVeerPolicyChoosesAtum(t *testing.T) {
	s := shopServerFor(t)
	for _, path := range []string{"/v5/policy.json?context=0", "/v6/policy.json?context=0&last_vendor=akamai"} {
		rec := hostReq(s, "veer.hac.lp1.d4c.nintendo.net", "GET", path, "", "")
		d := decodeBody(t, rec)
		ws, _ := d["weights"].([]any)
		if rec.Code != 200 || d["ttl"] == nil || len(ws) != 1 || ws[0].(map[string]any)["vendor"] != "akamai" {
			t.Errorf("veer %s = %d %s", path, rec.Code, rec.Body.String())
		}
	}
}

const pegasusHost = "pegasus.hac.lp1.pegasus.srv.nintendo.net"

// 23.x's version list: pegasus /v1/versionlist in ns's {formatVersion 2, lastModified,
// cnmts[{id, version, requiredVersion}]} shape, with the same ETag behaviour as tagaya.
// NIM sends the kept tag back quoted, weak or not.
func TestPegasusVersionListIsTheVersion2Document(t *testing.T) {
	s := shopServerFor(t)
	rec := hostReq(s, pegasusHost, "GET", "/v1/versionlist", "", "")
	if rec.Code != 200 {
		t.Fatalf("versionlist = %d", rec.Code)
	}
	var doc struct {
		FormatVersion *int   `json:"formatVersion"`
		LastModified  *int64 `json:"lastModified"`
		Cnmts         []struct {
			ID              string  `json:"id"`
			Version         *uint32 `json:"version"`
			RequiredVersion *uint32 `json:"requiredVersion"`
		} `json:"cnmts"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.FormatVersion == nil || *doc.FormatVersion != 2 || doc.LastModified == nil || len(doc.Cnmts) != 1 {
		t.Fatalf("versionlist = %s", rec.Body.String())
	}
	c := doc.Cnmts[0]
	// requiredVersion must be present: 23.x reads a missing one as the version (a forced update).
	if c.ID != testTitleID || c.Version == nil || *c.Version != 65536 || c.RequiredVersion == nil || *c.RequiredVersion != 0 {
		t.Fatalf("versionlist entry = %s", rec.Body.String())
	}
	etag := rec.Header().Get("ETag")
	if len(etag) < 3 || etag[0] != '"' || etag[len(etag)-1] != '"' || len(etag)-2 > 0x45 {
		t.Fatalf("ETag %q is not one NIM keeps (quoted, at most 69 characters)", etag)
	}
	for _, inm := range []string{etag, "W/" + etag} {
		req := httptest.NewRequest("GET", "https://"+pegasusHost+"/v1/versionlist", nil)
		req.Host = pegasusHost
		req.Header.Set("If-None-Match", inm)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		if w.Code != http.StatusNotModified {
			t.Errorf("If-None-Match %s = %d, want 304", inm, w.Code)
		}
	}
	withPatch(t, s, 131072)
	rec = hostReq(s, pegasusHost, "GET", "/v1/versionlist", "", "")
	if !strings.Contains(rec.Body.String(), `"version":131072`) || rec.Header().Get("ETag") == etag {
		t.Errorf("published update not in the list or ETag unchanged: %s", rec.Body.String())
	}
	// 22.x keeps its own document on tagaya.
	if rec := hostReq(s, "tagaya.hac.lp1.eshop.nintendo.net", "GET", "/tagaya/hac_versionlist", "", ""); !strings.Contains(rec.Body.String(), `"titles":[`) {
		t.Errorf("tagaya lost the 22.x shape: %s", rec.Body.String())
	}
}

// 23.x's superfly: pegasus /v1/apps/<id>/recommend-versions, the application and its patch.
func TestPegasusRecommendVersionsAnswersFromTheCatalog(t *testing.T) {
	s := shopServerFor(t)
	withPatch(t, s, 131072)
	rec := hostReq(s, pegasusHost, "GET", "/v1/apps/"+testTitleID+"/recommend-versions", "", "")
	var doc struct {
		RecommendVersions []struct {
			CnmtID           string `json:"cnmtId"`
			CnmtType         string `json:"cnmtType"`
			RecommendVersion uint32 `json:"recommendVersion"`
		} `json:"recommendVersions"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil || rec.Code != 200 {
		t.Fatalf("recommend-versions = %d %s", rec.Code, rec.Body.String())
	}
	rv := doc.RecommendVersions
	if len(rv) != 2 || rv[0].CnmtType != "Application" || rv[0].CnmtID != testTitleID ||
		rv[1].CnmtType != "Patch" || rv[1].CnmtID != testPatchID || rv[1].RecommendVersion != 131072 {
		t.Errorf("recommend-versions = %s", rec.Body.String())
	}
	// A title we do not carry: 404, which NIM takes as "no record".
	if rec := hostReq(s, pegasusHost, "GET", "/v1/apps/0100000000010000/recommend-versions", "", ""); rec.Code != 404 {
		t.Errorf("recommend-versions for a title we do not carry = %d, want 404", rec.Code)
	}
	// olsc's platform check: the id back, release 0, NX.
	if rec := hostReq(s, pegasusHost, "GET", "/v1/apps/0100000000010000/latest/platforms", "", ""); rec.Code != 200 ||
		strings.TrimSpace(rec.Body.String()) != `{"applicationId":"0100000000010000","platforms":["NX"],"releaseVersion":0}` {
		t.Errorf("platforms = %d %s", rec.Code, rec.Body.String())
	}
	// The rating list's body is not recovered: refused, not guessed.
	if rec := hostReq(s, pegasusHost, "GET", "/v1/ratinglist", "", ""); rec.Code != 404 {
		t.Errorf("ratinglist = %d, want a recorded 404", rec.Code)
	}
}

// 23.x asks whether an account may be unregistered; isUnregisterable is the required key.
func TestUnregisterableAnswersYes(t *testing.T) {
	s := shopServerFor(t)
	rec := hostReq(s, "superfly.hac.lp1.d4c.nintendo.net", "GET", "/v1/accounts/unregisterable", "", "")
	if d := decodeBody(t, rec); rec.Code != 200 || d["isUnregisterable"] != true {
		t.Errorf("unregisterable = %d %s", rec.Code, rec.Body.String())
	}
}

// sun, aqua and superfly share atum's domain and used to be answered by it with a 404.
func TestNimMetadataHostsDoNotReachAtum(t *testing.T) {
	s := shopServerFor(t)
	rec := hostReq(s, "sun.hac.lp1.d4c.nintendo.net", "GET", "/v1/system_update_meta?device_id="+testDevice, "", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"system_update_metas":[]`) {
		t.Errorf("sun = %d %s", rec.Code, rec.Body.String())
	}
	// aqua gates NIM's download-list, version-list and latest-version tasks: it must
	// be a 200 carrying both keys, naming the SystemUpdate title at version 0.
	rec = hostReq(s, "aqua.hac.lp1.d4c.nintendo.net", "GET", "/required_system_update_meta?device_id="+testDevice, "", "")
	d := decodeBody(t, rec)
	if rec.Code != 200 || d["contents_delivery_required_title_id"] != "0100000000000816" ||
		d["contents_delivery_required_title_version"] != float64(0) {
		t.Errorf("aqua = %d %s", rec.Code, rec.Body.String())
	}
	rec = hostReq(s, "atumn.hac.lp1.d4c.nintendo.net", "GET", "/whatever", "", "")
	if strings.Contains(rec.Body.String(), "content route") {
		t.Errorf("atumn reached atum: %s", rec.Body.String())
	}
}

// Beach's device questions that NIM asks there, answered in beach rather than its 404.
// With no bundle anywhere: both flags false (nothing redeemed), an empty collection.
func TestBeachAnswersRedeemTargetAndBundleRoutes(t *testing.T) {
	s := shopServerFor(t)
	const host = "beach.hac.lp1.eshop.nintendo.net"
	// NIM requires both booleans in redeemed_status; missing either fails the call.
	rec := hostReq(s, host, "GET", "/v1/devices/redeemed_status", "", "")
	var st map[string]any
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &st) != nil || st["digital_bundle"] != false || st["pre_install"] != false {
		t.Errorf("redeemed_status = %d %s", rec.Code, rec.Body.String())
	}
	// target/set is an account act: without an account it is refused, not faked.
	if rec := hostReq(s, host, "POST", "/v1/devices/target/set", "", ""); rec.Code != 401 {
		t.Errorf("target/set without an account = %d, want 401", rec.Code)
	}
	for _, p := range []string{"/v1/devices/target/set", "/v1/devices/target/clear"} {
		if rec := hostReq(s, host, "POST", p, naIDTokenFor(s), ""); rec.Code != 200 {
			t.Errorf("%s = %d %s", p, rec.Code, rec.Body.String())
		}
	}
	// The bundle lookup is an empty collection: $.contents [] and $.redeemed false.
	rec = hostReq(s, host, "GET", "/v1/devices/digital_bundle/contents?shop_id=4", "", "")
	var b struct {
		Contents []any `json:"contents"`
		Redeemed *bool `json:"redeemed"`
	}
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &b) != nil || b.Contents == nil || len(b.Contents) != 0 || b.Redeemed == nil || *b.Redeemed {
		t.Errorf("digital_bundle = %d %s", rec.Code, rec.Body.String())
	}
}

const (
	testBundledID  = "0f9f0c0ffee10000"
	testUpgradeID  = "0f9f0c0ffee20000"
	testUnlistedID = "0f9f0c0ffee30000"
)

// withBundle gives the test title a bundle of two published titles and one that is not
// in the catalog.
func withBundle(t *testing.T, s *server) {
	t.Helper()
	s.shop.mu.Lock()
	defer s.shop.mu.Unlock()
	for _, id := range []string{testBundledID, testUpgradeID} {
		s.shop.Catalog[id] = &ShopTitle{TitleID: id, Publisher: "OpenPak",
			Distribution: ShopDistribution{Source: "test", Permission: "test"},
			Localized:    map[string]ShopText{"en-US": {Name: "Bundled " + id}}}
	}
	parent := *s.shop.Catalog[testTitleID]
	parent.Bundle = []ShopBundleItem{{ApplicationID: testBundledID}, {ApplicationID: testUpgradeID, IsUpgradeEdition: true},
		{ApplicationID: testUnlistedID}}
	s.shop.Catalog[testTitleID] = &parent
}

type bundleReply struct {
	Contents []struct {
		ApplicationID    string `json:"application_id"`
		IsUpgradeEdition bool   `json:"is_upgrade_edition"`
		Redeemed         bool   `json:"redeemed"`
	} `json:"contents"`
	Redeemed bool `json:"redeemed"`
}

func bundleState(t *testing.T, s *server) (redeemedStatus bool, b bundleReply) {
	t.Helper()
	const host = "beach.hac.lp1.eshop.nintendo.net"
	var st struct {
		DigitalBundle *bool `json:"digital_bundle"`
		PreInstall    *bool `json:"pre_install"`
	}
	rec := hostReq(s, host, "GET", "/v1/devices/redeemed_status", "", "")
	if json.Unmarshal(rec.Body.Bytes(), &st) != nil || st.DigitalBundle == nil || st.PreInstall == nil {
		t.Fatalf("redeemed_status = %d %s", rec.Code, rec.Body.String())
	}
	rec = hostReq(s, host, "GET", "/v1/devices/digital_bundle/contents?shop_id=4", "", "")
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &b) != nil {
		t.Fatalf("contents = %d %s", rec.Code, rec.Body.String())
	}
	return *st.DigitalBundle, b
}

// A title's bundle reaches the device that owns it; target/set redeems it into real
// rights (edge tokens follow), and target/clear takes back only what it granted.
func TestDigitalBundleRedemptionGrantsRights(t *testing.T) {
	s := shopServerFor(t)
	withBundle(t, s)
	const host = "beach.hac.lp1.eshop.nintendo.net"

	// Not owned yet: no bundle.
	linkConsole(t, s)
	if st, b := bundleState(t, s); st || len(b.Contents) != 0 {
		t.Fatalf("bundle before owning the title: %v %+v", st, b)
	}

	// Owning the title brings its published bundled titles, unredeemed.
	if _, _, err := s.shop.acquire(testNAID, "", testTitleID, testDevice, 0); err != nil {
		t.Fatal(err)
	}
	st, b := bundleState(t, s)
	if st || b.Redeemed || len(b.Contents) != 2 {
		t.Fatalf("owned, unredeemed: status %v, %+v", st, b)
	}
	if b.Contents[0].ApplicationID != testBundledID || b.Contents[0].IsUpgradeEdition || b.Contents[0].Redeemed ||
		b.Contents[1].ApplicationID != testUpgradeID || !b.Contents[1].IsUpgradeEdition {
		t.Errorf("contents = %+v", b.Contents)
	}
	edge := func() string {
		return dragonsReq(s, "dragonst.hac.lp1.dragons.nintendo.net", "POST", "/v2/edge_token/issue",
			`{"title_ids":["`+testBundledID+`","`+testUpgradeID+`"]}`).Body.String()
	}
	if strings.Contains(edge(), testBundledID) {
		t.Fatal("a bundled title was tokenized before redemption")
	}

	// Redeem.
	if rec := hostReq(s, host, "POST", "/v1/devices/target/set", naIDTokenFor(s), ""); rec.Code != 200 {
		t.Fatalf("target/set = %d %s", rec.Code, rec.Body.String())
	}
	st, b = bundleState(t, s)
	if !st || !b.Redeemed || len(b.Contents) != 2 || !b.Contents[0].Redeemed || !b.Contents[1].Redeemed {
		t.Fatalf("after redemption: status %v, %+v", st, b)
	}
	if e := s.shop.entitlementFor(testNAID, testBundledID); e == nil || e.Status != "active" || e.Source != "bundle:"+testTitleID {
		t.Fatalf("bundled entitlement = %+v", e)
	}
	if out := edge(); !strings.Contains(out, testBundledID) || !strings.Contains(out, testUpgradeID) {
		t.Errorf("edge token after redemption = %s", out)
	}
	// Redeeming again changes nothing and grants nothing twice.
	hostReq(s, host, "POST", "/v1/devices/target/set", naIDTokenFor(s), "")
	if n := len(s.shop.Redemptions); n != 2 {
		t.Errorf("redemptions after a second set = %d, want 2", n)
	}

	// A restart keeps the redemption.
	s2 := &server{key: s.key, idKid: s.idKid, core: s.core, penne: s.penne, shop: newShopStateWith(s.shop.dir, s.shop.store)}
	withBundle(t, s2)
	if st, _ := bundleState(t, s2); !st {
		t.Error("the redemption did not survive a restart")
	}

	// Clear revokes what the redemption granted and makes the bundle redeemable again.
	if rec := hostReq(s, host, "POST", "/v1/devices/target/clear", naIDTokenFor(s), ""); rec.Code != 200 {
		t.Fatalf("target/clear = %d", rec.Code)
	}
	if e := s.shop.entitlementFor(testNAID, testBundledID); e == nil || e.Status != "revoked" {
		t.Errorf("after clear the bundled entitlement = %+v", e)
	}
	if st, b := bundleState(t, s); st || b.Redeemed || b.Contents[0].Redeemed {
		t.Errorf("after clear: status %v, %+v", st, b)
	}
}

// A bundled title the account already bought is recorded as redeemed but never revoked by
// a clear: the purchase is not the bundle's to take back.
func TestDigitalBundleClearKeepsPurchases(t *testing.T) {
	s := shopServerFor(t)
	withBundle(t, s)
	linkConsole(t, s)
	s.shop.acquire(testNAID, "", testTitleID, testDevice, 0)
	s.shop.acquire(testNAID, "", testBundledID, testDevice, 0)
	const host = "beach.hac.lp1.eshop.nintendo.net"
	hostReq(s, host, "POST", "/v1/devices/target/set", naIDTokenFor(s), "")
	hostReq(s, host, "POST", "/v1/devices/target/clear", naIDTokenFor(s), "")
	if e := s.shop.entitlementFor(testNAID, testBundledID); e == nil || e.Status != "active" || e.Source != "" {
		t.Errorf("purchased title after clear = %+v", e)
	}
	if e := s.shop.entitlementFor(testNAID, testUpgradeID); e == nil || e.Status != "revoked" {
		t.Errorf("granted title after clear = %+v", e)
	}
}

// idbe relays Nintendo's own 3DS / Wii U files, checked the way cabinet checks them, and
// caches them; a Switch id and an upstream miss are 404s.
func TestIdbeRelaysNintendoFiles(t *testing.T) {
	t.Setenv("NX_DATA", t.TempDir())
	s := shopServerFor(t)
	good := map[string][]byte{"ctr": make([]byte, 0x36d2), "wup": make([]byte, 0x12082)}
	good["ctr"][1], good["wup"][1] = 1, 2
	fetches := 0
	defer func(f func(string, string) ([]byte, time.Time, error)) { idbeFetch = f }(idbeFetch)
	idbeFetch = func(platform, name string) ([]byte, time.Time, error) {
		fetches++
		switch name {
		case "0004000000030800", "0005000010101E00", "0005000010101E00-80":
			return good[platform], time.Date(2014, 12, 15, 22, 37, 5, 0, time.UTC), nil
		case "0004000000099900":
			return make([]byte, 100), time.Time{}, nil // wrong size: never cached or served
		}
		return nil, time.Time{}, errIdbeMiss
	}
	const host = "idbe-hac.cdn.nintendo.net"
	for _, tc := range []struct {
		path string
		want int
		size int
	}{
		{"/icondata/08/0004000000030800.idbe", 200, 0x36d2},
		{"/icondata/1e/0005000010101E00.idbe", 200, 0x12082},
		{"/icondata/1e/0005000010101E00-80.idbe", 200, 0x12082},
		{"/icondata/99/0004000000099900.idbe", 404, 0},
		{"/icondata/00/0004000000011100.idbe", 404, 0},
		{"/icondata/00/" + strings.ToUpper(testTitleID) + ".idbe", 404, 0},
		{"/icondata/10/0100000000011000.idbe", 404, 0},
		{"/other", 404, 0},
	} {
		rec := hostReq(s, host, "GET", tc.path, "", "")
		if rec.Code != tc.want || (tc.want == 200 && rec.Body.Len() != tc.size) {
			t.Errorf("idbe %s = %d (%d bytes), want %d", tc.path, rec.Code, rec.Body.Len(), tc.want)
		}
		if tc.want == 200 {
			if et := rec.Header().Get("ETag"); len(et) != 34 || et[0] != '"' || len(et) > 39 {
				t.Errorf("idbe %s ETag = %q", tc.path, et)
			}
		}
	}
	// Served from the cache the second time, and If-None-Match is honoured.
	n := fetches
	rec := hostReq(s, host, "GET", "/icondata/08/0004000000030800.idbe", "", "")
	req := httptest.NewRequest("GET", "https://"+host+"/icondata/08/0004000000030800.idbe", nil)
	req.Host = host
	req.Header.Set("If-None-Match", rec.Header().Get("ETag"))
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	if w.Code != 304 {
		t.Errorf("If-None-Match = %d, want 304", w.Code)
	}
	hostReq(s, host, "GET", "/icondata/99/0004000000099900.idbe", "", "") // a remembered miss
	if fetches != n {
		t.Errorf("cached files and misses were fetched again (%d -> %d)", n, fetches)
	}
}

// Live check against Nintendo's CDN (NX_IDBE_LIVE=1): the pinned root, the path, and
// cabinet's checks on a real file.
func TestIdbeLiveFetch(t *testing.T) {
	if os.Getenv("NX_IDBE_LIVE") == "" {
		t.Skip("set NX_IDBE_LIVE=1 to fetch from Nintendo's CDN")
	}
	for platform, name := range map[string]string{"ctr": "0004000000030800", "wup": "0005000010101E00"} {
		b, _, err := idbeFetch(platform, name)
		if err == nil {
			err = validIdbe(platform, b)
		}
		if err != nil {
			t.Errorf("%s %s: %v", platform, name, err)
		}
	}
}

// bvc: NIM treats a 200 as "this firmware is refused" and a 404 as "not listed". Only
// what the operator listed is refused, and both answers look like Akamai's.
func TestBvcServesTheOperatorBlocklist(t *testing.T) {
	s := shopServerFor(t)
	const host = "bvc-hac-lp1.cdn.nintendo.net"
	for _, p := range []string{"/22-5-0", "/0-0-0", "/"} {
		rec := hostReq(s, host, "GET", p, "", "")
		if rec.Code != 404 || rec.Body.String() != "Not found\n" || rec.Header().Get("Server") != "AkamaiNetStorage" ||
			rec.Header().Get("Content-Type") != "" {
			t.Errorf("bvc %s = %d %q %v, want Akamai's 10-byte 404", p, rec.Code, rec.Body.String(), rec.Header())
		}
	}
	s.shop.BlockedFirmware = []BlockedFirmware{{Version: "13-0-0", AddedAt: 1714521760}}
	rec := hostReq(s, host, "GET", "/13-0-0", "", "")
	if rec.Code != 200 || rec.Body.Len() != 0 || rec.Header().Get("Content-Type") != "text/plain" ||
		rec.Header().Get("ETag") != `"d41d8cd98f00b204e9800998ecf8427e:1714521760.000000"` {
		t.Errorf("listed bvc = %d %q %v", rec.Code, rec.Body.String(), rec.Header())
	}
	if rec := hostReq(s, host, "GET", "/13-0-1", "", ""); rec.Code != 404 {
		t.Errorf("unlisted 13-0-1 = %d", rec.Code)
	}
}

// pearljam accepts any suffix and verb under /civil and /sugar, checks the headers each
// endpoint sends, keeps the full request, and answers the smallest success.
func TestPearljamAnswersWithAuthAndKeepsRequests(t *testing.T) {
	data := t.TempDir()
	t.Setenv("NX_DATA", data)
	s := shopServerFor(t)
	const host = "pearljam.hac.lp1.eshop.nintendo.net"
	dev := "Bearer " + deviceTokenFor(s, testDevice)
	u := testCore(s).userByPID(7)
	nsa := "Bearer " + nsaIDTokenFor(s, u.ID)
	send := func(method, path string, hdr map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "https://"+host+path, strings.NewReader(`{"k":1}`))
		req.Host = host
		req.Header.Set("Content-Type", "application/json")
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		return w
	}
	sugar := map[string]string{"X-DeviceAuthorization": dev, "X-NINTENDO-NSA-ID-TOKEN": nsa, "X-Nintendo-Application-Id": "0100000000010000"}
	civil := map[string]string{"X-DeviceAuthorization": dev, "Authorization": nsa}
	for _, tc := range []struct {
		method, path string
		hdr          map[string]string
		want         int
	}{
		{"POST", "/sugar", sugar, 200},
		{"PUT", "/sugar/v1/applications/0100000000010000/jp", sugar, 200},
		{"DELETE", "/civil/v1/x", civil, 200},
		{"POST", "/civil", sugar, 401}, // civil wants Authorization, not the NSA header
		{"POST", "/sugar", civil, 401}, // and sugar the other way round
		{"POST", "/sugar", nil, 401},
		{"POST", "/other", sugar, 404},
	} {
		w := send(tc.method, tc.path, tc.hdr)
		if w.Code != tc.want {
			t.Errorf("%s %s = %d %s, want %d", tc.method, tc.path, w.Code, w.Body.String(), tc.want)
			continue
		}
		var m map[string]any
		json.Unmarshal(w.Body.Bytes(), &m)
		switch {
		case tc.want == 200 && len(m) != 0:
			t.Errorf("%s success body = %s, want {}", tc.path, w.Body.String())
		case tc.want != 200 && m["error"] == nil:
			t.Errorf("%s error body = %s, want $.error.code", tc.path, w.Body.String())
		}
	}
	kept, _ := os.ReadDir(filepath.Join(data, "pearljam"))
	if len(kept) != 6 {
		t.Errorf("kept %d request dumps, want 6", len(kept))
	}
}

// NIM reads accepted/skipped rights arrays off the rights replies; every id lands in one.
func TestDragonsRightsRepliesCarryAcceptedAndSkipped(t *testing.T) {
	s := shopServerFor(t)
	tok := naIDTokenFor(s)
	linkConsole(t, s)
	shopReq(s, "POST", "/ashigaru/api/v1/catalog/"+testTitleID+"/acquire", tok, "")
	owned, other := rightsIDFor(testTitleID), "0100000000010003"
	for _, path := range []string{"/v2/rights/publish_elicenses", "/v2/rights/available_elicenses"} {
		d := decodeBody(t, dragonsReq(s, "dragons.hac.lp1.dragons.nintendo.net", "POST", path,
			`{"rights_ids":["`+owned+`","`+other+`"]}`))
		acc, _ := d["accepted_rights_ids"].([]any)
		sk, _ := d["skipped_rights_ids"].([]any)
		if len(acc) != 1 || acc[0] != owned || len(sk) != 1 || sk[0] != other {
			t.Errorf("%s: accepted %v skipped %v", path, d["accepted_rights_ids"], d["skipped_rights_ids"])
		}
	}
}

// The edge token is issued on dragons. and tigers. as well as dragonst.
func TestEdgeTokenIssuedOnEveryRightsHost(t *testing.T) {
	s := shopServerFor(t)
	tok := naIDTokenFor(s)
	linkConsole(t, s)
	shopReq(s, "POST", "/ashigaru/api/v1/catalog/"+testTitleID+"/acquire", tok, "")
	for _, host := range []string{"dragonst.hac.lp1.dragons.nintendo.net", "dragons.hac.lp1.dragons.nintendo.net", "tigers.hac.lp1.dragons.nintendo.net"} {
		rec := dragonsReq(s, host, "POST", "/v2/edge_token/issue", `{"title_ids":["`+testTitleID+`"]}`)
		if rec.Code != 200 || decodeBody(t, rec)["dragons_edge_token"] == nil {
			t.Errorf("%s edge_token/issue = %d %s", host, rec.Code, rec.Body.String())
		}
	}
}

// A game's list of consumables for sale on the eShop (Don't Starve Together asks at its main menu) is empty and
// well-formed: OpenPak sells nothing for money, and without consumable_items the game's Shop stays on "Loading...".
// The request is kept without its credentials.
func TestPearljamConsumableListIsEmptyAndKeepsNoTokens(t *testing.T) {
	data := t.TempDir()
	t.Setenv("NX_DATA", data)
	s := shopServerFor(t)
	const host = "pearljam.hac.lp1.eshop.nintendo.net"
	dev := "Bearer " + deviceTokenFor(s, testDevice)
	nsa := "Bearer " + nsaIDTokenFor(s, testCore(s).userByPID(7).ID)
	req := httptest.NewRequest("GET", "https://"+host+"/civil/v1/consumables/BOLTPACKS0000001/items?country=IE&lang=en-GB", nil)
	req.Host = host
	req.Header.Set("X-DeviceAuthorization", dev)
	req.Header.Set("Authorization", nsa)
	req.Header.Set("X-Nintendo-Application-Id", "010090100e334000")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	var m map[string]any
	json.Unmarshal(w.Body.Bytes(), &m)
	items, ok := m["consumable_items"].([]any)
	if w.Code != 200 || !ok || len(items) != 0 || m["total"] != float64(0) || m["length"] != float64(0) {
		t.Fatalf("consumables = %d %s", w.Code, w.Body.String())
	}
	kept, _ := os.ReadDir(filepath.Join(data, "pearljam"))
	if len(kept) != 1 {
		t.Fatalf("kept %d dumps", len(kept))
	}
	b, _ := os.ReadFile(filepath.Join(data, "pearljam", kept[0].Name()))
	if strings.Contains(string(b), nsa) || strings.Contains(string(b), dev) {
		t.Error("a token was written to the request dump")
	}
	if !strings.Contains(string(b), "X-Nintendo-Application-Id: 010090100e334000") {
		t.Errorf("the application id is missing from the dump:\n%s", b)
	}
}

func TestPearljamApplicationConsumables(t *testing.T) {
	t.Setenv("NX_DATA", t.TempDir())
	s := shopServerFor(t)
	const prefix = "https://pearljam.hac.lp1.eshop.nintendo.net/civil/v1/applications/"
	for _, tc := range []struct {
		id           string
		auth, listed bool
	}{
		{"0100c3c015738000", true, true}, {"0100C3C015738000", true, true}, {"0100c3c015738000", false, false}, {"invalid", true, false},
	} {
		req := httptest.NewRequest("GET", prefix+tc.id+"/consumables?country=IE&lang=en-GB", nil)
		req.Header.Set("X-DeviceAuthorization", "Bearer "+deviceTokenFor(s, testDevice))
		if tc.auth {
			req.Header.Set("Authorization", "Bearer "+nsaIDTokenFor(s, testCore(s).userByPID(7).ID))
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		if !tc.auth {
			if w.Code != 401 {
				t.Fatal(w.Code)
			}
			continue
		}
		var body map[string]any
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &body) != nil {
			t.Fatal(w.Code)
		}
		groups, ok := body["consumables"].([]any)
		if ok != tc.listed || len(groups) != 0 || ok && (body["total"] != float64(0) || body["length"] != float64(0)) {
			t.Fatalf("invalid groups for %s", tc.id)
		}
	}
}

// Regression (openpak/prds#707): completing a c2 program NCA fetch on atum transitions the
// console's open task to completed so pushmo stops serving it on future ETag changes.
// Partial ranges, HEAD, c1, control icon fetches, and base-only fetches when a patch exists
// must not complete the task prematurely.
func TestAtumCompletesOpenTaskAndRemovesFromPushmo(t *testing.T) {
	s, content := contentServerFor(t)
	tok := naIDTokenFor(s)
	linkConsole(t, s)
	shopReq(s, "POST", "/ashigaru/api/v1/catalog/"+testTitleID+"/acquire", tok, "")
	rec := shopReq(s, "POST", "/ashigaru/api/v1/tasks", tok, `{"title_id":"`+testTitleID+`"}`)
	if rec.Code != 200 {
		t.Fatalf("task = %d: %s", rec.Code, rec.Body.String())
	}
	taskID := decodeBody(t, rec)["id"].(string)

	const pushmoHost = "pushmo.hac.lp1.eshop.nintendo.net"
	const atumHost = "atum.hac.lp1.d4c.nintendo.net"
	cid := "aa" + strings.Repeat("0", 30)
	c2Path := "/c2/" + testTitleID + "/c/c/" + cid
	edge := s.dragonsEdgeToken(testDevice, []string{testTitleID})

	// Non-completing fetches: HEAD, control icon, c1, and partial Range.
	if r := atumReq(s, "HEAD", atumHost, c2Path, edge); r.Code != 200 {
		t.Fatalf("HEAD = %d", r.Code)
	}
	if r := atumReq(s, "GET", atumHost, "/c2/a/d/"+testTitleID, edge); r.Code != 200 {
		t.Fatalf("control = %d", r.Code)
	}
	if r := atumReq(s, "GET", atumHost, "/c1/"+testTitleID+"/c/c/"+cid, edgeDToken(timeNowUnix()+3600, testDevice)); r.Code != 200 {
		t.Fatalf("c1 = %d", r.Code)
	}
	req := httptest.NewRequest("GET", "https://"+atumHost+c2Path, nil)
	req.Host = atumHost
	req.Header.Set("User-Agent", consoleUA())
	req.Header.Set("X-Nintendo-DenebEdgeToken", edge)
	req.Header.Set("Range", "bytes=0-99")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	if w.Code != 206 {
		t.Fatalf("partial range = %d", w.Code)
	}
	if got := s.shop.task(taskID, testNAID).State; got != "queued" {
		t.Fatalf("task state after non-final fetches = %q, want queued", got)
	}

	// Final Range reaching EOF completes the task and removes it from pushmo.
	req = httptest.NewRequest("GET", "https://"+atumHost+c2Path, nil)
	req.Host = atumHost
	req.Header.Set("User-Agent", consoleUA())
	req.Header.Set("X-Nintendo-DenebEdgeToken", edge)
	req.Header.Set("Range", fmt.Sprintf("bytes=100-%d", len(content)-1))
	w = httptest.NewRecorder()
	s.ServeHTTP(w, req)
	if w.Code != 206 {
		t.Fatalf("final range = %d", w.Code)
	}
	if got := s.shop.task(taskID, testNAID).State; got != "completed" {
		t.Fatalf("task state after final c2 range = %q, want completed", got)
	}
	if pm := hostReq(s, pushmoHost, "GET", "/pushmo/d/"+testDevice+".json", "", ""); pm.Code != 200 || !strings.Contains(pm.Body.String(), `"tasks":[]`) {
		t.Fatalf("pushmo after completion = %d %s, want empty tasks", pm.Code, pm.Body.String())
	}

	// With a published patch, base NCA completion leaves the task open until the patch NCA finishes.
	withPatch(t, s, 131072)
	s.shop.reloadCatalog()
	s.shop.mu.Lock()
	s.shop.Catalog[testTitleID].Content = []ShopContent{{
		ContentID: cid, File: "content/test.bin", Size: int64(len(content)), SHA256: sha256Hex(content), ContentType: "program",
	}}
	s.shop.mu.Unlock()
	rec2 := shopReq(s, "POST", "/ashigaru/api/v1/tasks", tok, `{"title_id":"`+testTitleID+`"}`)
	if rec2.Code != 200 {
		t.Fatalf("task2 = %d: %s", rec2.Code, rec2.Body.String())
	}
	task2ID := decodeBody(t, rec2)["id"].(string)
	if r := atumReq(s, "GET", atumHost, c2Path, edge); r.Code != 200 {
		t.Fatalf("base GET = %d", r.Code)
	}
	if got := s.shop.task(task2ID, testNAID).State; got != "queued" {
		t.Fatalf("task2 completed on base fetch while patch exists: state=%q", got)
	}
	patchEdge := s.dragonsEdgeToken(testDevice, []string{testTitleID, testPatchID})
	if r := atumReq(s, "GET", atumHost, "/c2/"+testPatchID+"/c/c/aa00000000000000000000000000000a", patchEdge); r.Code != 200 {
		t.Fatalf("patch GET = %d", r.Code)
	}
	if got := s.shop.task(task2ID, testNAID).State; got != "completed" {
		t.Fatalf("task2 state after patch GET = %q, want completed", got)
	}
	if ent := s.shop.entitlementFor(testNAID, testTitleID); ent.Version != 131072 {
		t.Fatalf("entitlement version = %d, want 131072", ent.Version)
	}
}

// Regression (openpak/prds#707): open tasks older than pushmoTaskMaxAge expire out of
// pushmo so abandoned, console-canceled, or legacy tasks never replay on future updates.
func TestPushmoExpiresStaleOpenTasks(t *testing.T) {
	s := shopServerFor(t)
	tok := naIDTokenFor(s)
	linkConsole(t, s)
	shopReq(s, "POST", "/ashigaru/api/v1/catalog/"+testTitleID+"/acquire", tok, "")
	rec := shopReq(s, "POST", "/ashigaru/api/v1/tasks", tok, `{"title_id":"`+testTitleID+`"}`)
	if rec.Code != 200 {
		t.Fatalf("task = %d: %s", rec.Code, rec.Body.String())
	}
	taskID := decodeBody(t, rec)["id"].(string)

	// Age past pushmoTaskMaxAge.
	stale := int64(pushmoTaskMaxAge.Seconds()) + 60
	s.shop.mu.Lock()
	for _, tk := range s.shop.Tasks {
		if tk.ID == taskID {
			tk.CreatedAt -= stale
			tk.UpdatedAt -= stale
		}
	}
	s.shop.mu.Unlock()

	pm := hostReq(s, "pushmo.hac.lp1.eshop.nintendo.net", "GET", "/pushmo/d/"+testDevice+".json", "", "")
	if pm.Code != 200 || !strings.Contains(pm.Body.String(), `"tasks":[]`) {
		t.Fatalf("stale task still returned by pushmo: %d %s", pm.Code, pm.Body.String())
	}
}

// Regression (openpak/prds#707): shared sentinel device IDs ("openpak-device" and all-zero
// blanked-PRODINFO dids) must never be linked on beach, resolved by pushmo, or survive reload.
func TestSharedSentinelDeviceIDsRejectedAndPruned(t *testing.T) {
	s := shopServerFor(t)
	tok := naIDTokenFor(s)
	shopReq(s, "POST", "/ashigaru/api/v1/catalog/"+testTitleID+"/acquire", tok, "")
	shopReq(s, "POST", "/ashigaru/api/v1/tasks", tok, `{"title_id":"`+testTitleID+`"}`)

	for _, tc := range []struct {
		name string
		ua   string
		dev  string
	}{
		{"all-zero UA did", "NintendoSDK Firmware/23.0.1 (platform:NX; did:0000000000000000; eid:lp1)", ""},
		{"openpak-device token", "NintendoSDK Firmware/23.0.1 (platform:NX; did:0000000000000000; eid:lp1)", "openpak-device"},
	} {
		req := httptest.NewRequest("POST", "https://beach.hac.lp1.eshop.nintendo.net/v1/my/devices/hac/link", nil)
		req.Host = "beach.hac.lp1.eshop.nintendo.net"
		req.Header.Set("User-Agent", tc.ua)
		req.Header.Set("Authorization", "Bearer "+tok)
		if tc.dev != "" {
			req.Header.Set("DeviceAuthorization", "Bearer "+deviceTokenFor(s, tc.dev))
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		if w.Code != 401 {
			t.Errorf("%s: beach link = %d, want 401", tc.name, w.Code)
		}
	}

	// Even if legacy Postgres state contained poisoned sentinel links, pushmo refuses them
	// and startup reload prunes them while keeping real device links intact.
	s.shop.mu.Lock()
	s.shop.Links.Links = append(s.shop.Links.Links,
		&beachDeviceLink{DeviceID: "openpak-device", AccountID: testNAID},
		&beachDeviceLink{DeviceID: "0000000000000000", AccountID: testNAID},
		&beachDeviceLink{DeviceID: testDevice, AccountID: testNAID},
	)
	s.shop.Redemptions = append(s.shop.Redemptions,
		&BundleRedemption{DeviceID: "openpak-device", AccountID: testNAID, ApplicationID: testTitleID},
	)
	s.shop.save()
	s.shop.mu.Unlock()

	for _, sentinel := range []string{"openpak-device", "0000000000000000"} {
		req := httptest.NewRequest("GET", "https://pushmo.hac.lp1.eshop.nintendo.net/pushmo/d/"+sentinel+".json", nil)
		req.Host = "pushmo.hac.lp1.eshop.nintendo.net"
		req.Header.Set("User-Agent", "NintendoSDK Firmware/23.0.1 (platform:NX; did:0000000000000000; eid:lp1)")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"tasks":[]`) {
			t.Errorf("pushmo /d/%s = %d %s, want empty tasks", sentinel, w.Code, w.Body.String())
		}
	}

	reloaded := newShopStateWith(s.shop.dir, s.shop.store)
	if len(reloaded.Links.Links) != 1 || reloaded.Links.Links[0].DeviceID != testDevice {
		t.Fatalf("reloaded links = %+v, want only %s", reloaded.Links.Links, testDevice)
	}
	if len(reloaded.Redemptions) != 0 {
		t.Fatalf("reloaded redemptions = %+v, want sentinel pruned", reloaded.Redemptions)
	}
}
