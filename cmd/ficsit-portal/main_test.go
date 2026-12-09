package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/binaryn3xus/satisfactory/internal/mods"
)

func writeTestSave(t *testing.T, dir, filename, sessionName string, playtimeSec int32) {
	t.Helper()
	writeFStr := func(buf *bytes.Buffer, s string) {
		if s == "" {
			_ = binary.Write(buf, binary.LittleEndian, int32(0))
			return
		}
		b := append([]byte(s), 0)
		_ = binary.Write(buf, binary.LittleEndian, int32(len(b)))
		buf.Write(b)
	}
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, int32(14))
	_ = binary.Write(&buf, binary.LittleEndian, int32(60))
	_ = binary.Write(&buf, binary.LittleEndian, int32(517554))
	writeFStr(&buf, strings.TrimSuffix(filename, ".sav"))
	writeFStr(&buf, "Persistent_Level")
	writeFStr(&buf, "")
	writeFStr(&buf, sessionName)
	_ = binary.Write(&buf, binary.LittleEndian, playtimeSec)

	if err := os.WriteFile(filepath.Join(dir, filename), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPortalEndpoints(t *testing.T) {
	tmp := t.TempDir()
	savesDir := filepath.Join(tmp, "saved", "server")
	bpDir := filepath.Join(tmp, "saved", "blueprints", "UNSC-Section-III")
	modsDir := filepath.Join(tmp, "gamefiles", "FactoryGame", "Mods")
	logDir := filepath.Join(tmp, "gamefiles", "FactoryGame", "Saved", "Logs")

	for _, d := range []string{savesDir, bpDir, filepath.Join(modsDir, "NoFuel"), logDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	writeTestSave(t, savesDir, "UNSC-Section-III_autosave_0.sav", "UNSC-Section-III", 7200)
	_ = os.WriteFile(filepath.Join(bpDir, "MotorFactory.sbp"), []byte("sbp-data"), 0o644)
	_ = os.WriteFile(filepath.Join(modsDir, "NoFuel", "NoFuel.uplugin"), []byte(`{"FriendlyName":"No Fuel","SemVersion":"1.2.0"}`), 0o644)
	_ = os.WriteFile(filepath.Join(modsDir, "unsc-section-iii-lock.json"), []byte(`{"mods":{"NoFuel":{"version":"1.2.0"}}}`), 0o644)
	_ = os.WriteFile(filepath.Join(logDir, "FactoryGame.log"), []byte("[2026.10.10-18.00.02:200][125]LogNet: Join succeeded: BinaryNexus\n"), 0o644)

	srv := NewPortalServer(PortalConfig{
		Port:           "8080",
		ServerName:     "UNSC-Section-III",
		ProfileName:    "UNSC-Section-III",
		SavesDir:       savesDir,
		BlueprintsDir:  filepath.Join(tmp, "saved", "blueprints"),
		GamefilesDir:   filepath.Join(tmp, "gamefiles"),
		LogFile:        filepath.Join(logDir, "FactoryGame.log"),
		MaxPlayers:     8,
		ClientOnlyMods: []mods.ModSpec{{Ref: "EfficiencyCheckerMod", Version: ">=0.0.0", Enabled: true}},
	})
	handler := srv.Routes()

	// 1. /healthz
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "OK\n" {
		t.Fatalf("unexpected /healthz response: %d %q", rec.Code, rec.Body.String())
	}

	// 2. /mods.json
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/mods.json", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /mods.json, got %d", rec.Code)
	}
	var modsPayload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &modsPayload); err != nil {
		t.Fatal(err)
	}
	if modsPayload["profile_name"] != "UNSC-Section-III" {
		t.Errorf("unexpected profile_name: %v", modsPayload["profile_name"])
	}

	// 3. /UNSC-Section-III.smmprofile
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/UNSC-Section-III.smmprofile", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "EfficiencyCheckerMod") {
		t.Fatalf("expected client-only mod in .smmprofile, got: %s", rec.Body.String())
	}

	// 4. /blueprints.zip
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/blueprints.zip", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/zip" {
		t.Fatalf("expected 200 zip on /blueprints.zip, got %d", rec.Code)
	}

	// 5. /metrics
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "satisfactory_saves_total 1") {
		t.Fatalf("unexpected /metrics output: %s", rec.Body.String())
	}

	// 6. Dashboard / (defaults to private mode when OnlinePioneersMode is unset: hides player names publicly)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "MotorFactory") || !strings.Contains(body, "2h 00m") {
		t.Fatalf("dashboard missing expected blueprint or playtime content")
	}
	if strings.Contains(body, "BinaryNexus") {
		t.Fatalf("dashboard should hide pioneer names by default (private mode)")
	}
	if !strings.Contains(body, `<link rel="icon" type="image/svg+xml" href="/favicon.svg">`) {
		t.Fatalf("dashboard missing favicon link tag")
	}
	if !strings.Contains(body, `/inspector-v4.js`) || !strings.Contains(body, `openSaveInspector`) {
		t.Fatalf("dashboard missing save inspector script or button")
	}

	// 7. /favicon.svg & /favicon.ico
	for _, p := range []string{"/favicon.svg", "/favicon.ico"} {
		frec := httptest.NewRecorder()
		handler.ServeHTTP(frec, httptest.NewRequest(http.MethodGet, p, nil))
		if frec.Code != http.StatusOK {
			t.Fatalf("expected 200 on %s, got %d", p, frec.Code)
		}
		if frec.Header().Get("Content-Type") != "image/svg+xml" {
			t.Fatalf("expected image/svg+xml on %s, got %s", p, frec.Header().Get("Content-Type"))
		}
		if !strings.Contains(frec.Body.String(), "<svg") {
			t.Fatalf("expected svg content on %s", p)
		}
	}

	// 8. /inspector-v4.js
	irec := httptest.NewRecorder()
	handler.ServeHTTP(irec, httptest.NewRequest(http.MethodGet, "/inspector-v4.js", nil))
	if irec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /inspector-v4.js, got %d", irec.Code)
	}
	if !strings.HasPrefix(irec.Header().Get("Content-Type"), "application/javascript") {
		t.Fatalf("expected application/javascript on /inspector-v4.js, got %s", irec.Header().Get("Content-Type"))
	}
	if !strings.Contains(irec.Body.String(), "FicsitInspector") {
		t.Fatalf("expected FicsitInspector in /inspector-v4.js bundle")
	}

	// 9. /admin route in open mode (no password) — shows online pioneers in default private mode
	arec := httptest.NewRecorder()
	handler.ServeHTTP(arec, httptest.NewRequest(http.MethodGet, "/admin", nil))
	if arec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /admin in open mode, got %d", arec.Code)
	}
	if !strings.Contains(arec.Body.String(), "Admin Control Center") || !strings.Contains(arec.Body.String(), "BinaryNexus") {
		t.Fatalf("expected Admin Control Center and online pioneer BinaryNexus in /admin body")
	}

	// 10. HEAD /admin returns 200 with Content-Length and empty body
	headAdminRec := httptest.NewRecorder()
	handler.ServeHTTP(headAdminRec, httptest.NewRequest(http.MethodHead, "/admin", nil))
	if headAdminRec.Code != http.StatusOK || headAdminRec.Body.Len() != 0 || headAdminRec.Header().Get("Content-Length") == "" {
		t.Fatalf("expected HEAD /admin 200 with Content-Length and empty body, got code=%d bodyLen=%d cl=%q",
			headAdminRec.Code, headAdminRec.Body.Len(), headAdminRec.Header().Get("Content-Length"))
	}
}

func TestAdminAuthAndUpload(t *testing.T) {
	tmp := t.TempDir()
	savesDir := filepath.Join(tmp, "saved", "server")
	_ = os.MkdirAll(savesDir, 0o755)

	cfg := PortalConfig{
		Port:          "8081",
		SavesDir:      savesDir,
		AdminPassword: "supersecretadmin",
	}
	server := NewPortalServer(cfg)
	handler := server.Routes()

	// 1. Unauthorized access to /admin redirects or shows login (and HEAD /admin writes no body)
	rec1 := httptest.NewRecorder()
	handler.ServeHTTP(rec1, httptest.NewRequest(http.MethodGet, "/admin", nil))
	if rec1.Code != http.StatusOK || !strings.Contains(rec1.Body.String(), "Admin Password") {
		t.Fatalf("expected login screen on unauthenticated /admin, got %d", rec1.Code)
	}
	recHeadLogin := httptest.NewRecorder()
	handler.ServeHTTP(recHeadLogin, httptest.NewRequest(http.MethodHead, "/admin", nil))
	if recHeadLogin.Code != http.StatusOK || recHeadLogin.Body.Len() != 0 {
		t.Fatalf("expected HEAD /admin (login view) to write empty body, got code=%d len=%d", recHeadLogin.Code, recHeadLogin.Body.Len())
	}

	// 1b. Unauthorized /admin/api/upload-save and /admin/api/load-game return JSON 401 with no wildcard CORS
	for _, ep := range []string{"/admin/api/upload-save", "/admin/api/load-game"} {
		recUnauth := httptest.NewRecorder()
		handler.ServeHTTP(recUnauth, httptest.NewRequest(http.MethodPost, ep, nil))
		if recUnauth.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 on %s, got %d", ep, recUnauth.Code)
		}
		if gotCORS := recUnauth.Header().Get("Access-Control-Allow-Origin"); gotCORS != "" {
			t.Fatalf("expected no Access-Control-Allow-Origin on %s, got %q", ep, gotCORS)
		}
		if !strings.HasPrefix(recUnauth.Header().Get("Content-Type"), "application/json") {
			t.Fatalf("expected application/json Content-Type on %s 401, got %q", ep, recUnauth.Header().Get("Content-Type"))
		}
	}

	// 2. Failed login
	recFail := httptest.NewRecorder()
	reqFail := httptest.NewRequest(http.MethodPost, "/admin/login", strings.NewReader("password=wrongpass"))
	reqFail.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	handler.ServeHTTP(recFail, reqFail)
	if !strings.Contains(recFail.Body.String(), "Access denied") {
		t.Fatalf("expected access denied on wrong password")
	}

	// 3. Successful login
	recLogin := httptest.NewRecorder()
	reqLogin := httptest.NewRequest(http.MethodPost, "/admin/login", strings.NewReader("password=supersecretadmin"))
	reqLogin.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	handler.ServeHTTP(recLogin, reqLogin)
	if recLogin.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 redirect on successful login, got %d", recLogin.Code)
	}
	cookie := recLogin.Result().Cookies()[0]
	if cookie.Name != "ficsit_admin_session" || cookie.Value == "" {
		t.Fatalf("expected valid ficsit_admin_session cookie")
	}

	// 4. Authorized access with cookie
	recAuth := httptest.NewRecorder()
	reqAuth := httptest.NewRequest(http.MethodGet, "/admin", nil)
	reqAuth.AddCookie(cookie)
	handler.ServeHTTP(recAuth, reqAuth)
	if recAuth.Code != http.StatusOK || !strings.Contains(recAuth.Body.String(), "Admin Control Center") {
		t.Fatalf("expected Admin Control Center with valid cookie, got %d", recAuth.Code)
	}

	// 5. Upload save file via /admin/api/upload-save
	testSavContent := make([]byte, 1024)
	copy(testSavContent, []byte("GVAS-TEST-SAVE-CONTENT"))
	recUp := httptest.NewRecorder()
	reqUp := httptest.NewRequest(http.MethodPost, "/admin/api/upload-save?filename=test_world.sav", bytes.NewReader(testSavContent))
	reqUp.AddCookie(cookie)
	handler.ServeHTTP(recUp, reqUp)
	if recUp.Code != http.StatusOK {
		t.Fatalf("expected 200 on upload save, got %d: %s", recUp.Code, recUp.Body.String())
	}
	if _, err := os.Stat(filepath.Join(savesDir, "test_world.sav")); err != nil {
		t.Fatalf("expected uploaded save file to exist on disk: %v", err)
	}

	// 6. Overwrite save file and verify backup is a valid .sav file (not .bak)
	testSavContent2 := make([]byte, 1024)
	copy(testSavContent2, []byte("GVAS-TEST-SAVE-CONTENT-V2"))
	recUp2 := httptest.NewRecorder()
	reqUp2 := httptest.NewRequest(http.MethodPost, "/admin/api/upload-save?filename=test_world.sav", bytes.NewReader(testSavContent2))
	reqUp2.AddCookie(cookie)
	handler.ServeHTTP(recUp2, reqUp2)
	if recUp2.Code != http.StatusOK {
		t.Fatalf("expected 200 on second upload save, got %d: %s", recUp2.Code, recUp2.Body.String())
	}
	var resObj map[string]any
	if err := json.Unmarshal(recUp2.Body.Bytes(), &resObj); err != nil {
		t.Fatalf("expected valid JSON response: %v", err)
	}
	backupName, _ := resObj["backup"].(string)
	if !strings.HasSuffix(backupName, "-backup.sav") {
		t.Fatalf("expected backup to end with -backup.sav, got: %s", backupName)
	}
	if strings.Contains(backupName, ".bak") {
		t.Fatalf("expected backup NOT to contain .bak, got: %s", backupName)
	}
	if _, err := os.Stat(filepath.Join(savesDir, backupName)); err != nil {
		t.Fatalf("expected backup file %s to exist on disk: %v", backupName, err)
	}

	// 7. Test /admin/api/load-game without SERVER_API_TOKEN configured returns informative error
	recLoadNoToken := httptest.NewRecorder()
	reqLoadNoToken := httptest.NewRequest(http.MethodPost, "/admin/api/load-game?filename=test_world.sav", nil)
	reqLoadNoToken.AddCookie(cookie)
	handler.ServeHTTP(recLoadNoToken, reqLoadNoToken)
	if recLoadNoToken.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when SERVER_API_TOKEN is not configured, got %d: %s", recLoadNoToken.Code, recLoadNoToken.Body.String())
	}
	if !strings.Contains(recLoadNoToken.Body.String(), "SERVER_API_TOKEN") {
		t.Fatalf("expected error message to mention SERVER_API_TOKEN, got: %s", recLoadNoToken.Body.String())
	}
}

func TestCustomMapSCIMWarning(t *testing.T) {
	if isCustomMap("Persistent_Level") {
		t.Fatalf("expected Persistent_Level to be standard map")
	}
	if isCustomMap("/Game/FactoryGame/Map/GameLevel01/Persistent_Level") {
		t.Fatalf("expected GameLevel01 to be standard map")
	}
	if !isCustomMap("SkyblockLevel") {
		t.Fatalf("expected SkyblockLevel to be custom map")
	}

	btn := scimButtonHTML("https://example.com/scim", "SkyblockLevel", "SCIM Map ↗")
	if !strings.Contains(btn, "btn-map-warn") || !strings.Contains(btn, "⚠️") {
		t.Fatalf("expected warning class and icon on custom map SCIM button, got: %s", btn)
	}
}

func TestLoadConfigFromEnv(t *testing.T) {
	// 1. Defaults
	os.Clearenv()
	cfg := loadConfigFromEnv()
	if cfg.Port != "8081" {
		t.Fatalf("expected default port 8081, got %s", cfg.Port)
	}
	if cfg.ProfileName != "default" {
		t.Fatalf("expected default profile 'default', got %s", cfg.ProfileName)
	}

	// 2. PORTAL_PORT overrides PORT
	t.Setenv("PORT", "8080")
	t.Setenv("PORTAL_PORT", "9090")
	t.Setenv("PORTAL_TITLE", "Custom Portal Title")
	t.Setenv("MODS_PROFILE", "my-profile")
	cfg2 := loadConfigFromEnv()
	if cfg2.Port != "9090" {
		t.Fatalf("expected PORTAL_PORT 9090, got %s", cfg2.Port)
	}
	if cfg2.ServerName != "Custom Portal Title" {
		t.Fatalf("expected PORTAL_TITLE 'Custom Portal Title', got %s", cfg2.ServerName)
	}
	if cfg2.ProfileName != "my-profile" {
		t.Fatalf("expected profile 'my-profile', got %s", cfg2.ProfileName)
	}
	if cfg2.OnlinePioneersMode != PioneersModePrivate {
		t.Fatalf("expected default online pioneers mode 'private', got %s", cfg2.OnlinePioneersMode)
	}

	t.Setenv("PORTAL_ONLINE_PIONEERS", "public")
	cfg3 := loadConfigFromEnv()
	if cfg3.OnlinePioneersMode != PioneersModePublic {
		t.Fatalf("expected online pioneers mode 'public', got %s", cfg3.OnlinePioneersMode)
	}

	// Invalid value warns and falls back to private
	t.Setenv("PORTAL_ONLINE_PIONEERS", "not-a-valid-mode")
	cfgInvalid := loadConfigFromEnv()
	if cfgInvalid.OnlinePioneersMode != PioneersModePrivate {
		t.Fatalf("expected invalid PORTAL_ONLINE_PIONEERS to fall back to 'private', got %s", cfgInvalid.OnlinePioneersMode)
	}
}

func TestOnlinePioneersModesAndPersistence(t *testing.T) {
	tmp := t.TempDir()
	savesDir := filepath.Join(tmp, "saved", "server")
	logDir := filepath.Join(tmp, "gamefiles", "FactoryGame", "Saved", "Logs")
	for _, d := range []string{savesDir, logDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	writeTestSave(t, savesDir, "UNSC-Foundry_autosave_0.sav", "UNSC-Foundry", 3600)
	logPath := filepath.Join(logDir, "FactoryGame.log")
	logContent := `[2026.10.10-18.00.01:100][120]LogNet: Login request: ?Name=MasterChief userId: Steam:1 (Steam:76561198000000001)
[2026.10.10-18.00.02:200][125]LogNet: Join succeeded: MasterChief
[2026.10.10-18.05.00:100][300]LogNet: Login request: ?Name=Cortana userId: Steam:2 (Steam:76561198000000002)
[2026.10.10-18.05.01:200][305]LogNet: Join succeeded: Cortana
[2026.10.10-18.30.00:500][900]LogNet: UNetConnection::Close: [UNetConnection] RemoteAddr: 100.64.36.12:54321, Driver: GameNetDriver, UniqueId: Steam:2, Channels: 15
`
	if err := os.WriteFile(logPath, []byte(logContent), 0o644); err != nil {
		t.Fatal(err)
	}

	settingsFile := filepath.Join(tmp, "saved", "portal-settings.json")
	newCfg := func() PortalConfig {
		return PortalConfig{
			Port:               "8081",
			ServerName:         "UNSC-Foundry",
			ProfileName:        "UNSC-Foundry",
			SavesDir:           savesDir,
			BlueprintsDir:      filepath.Join(tmp, "saved", "blueprints"),
			GamefilesDir:       filepath.Join(tmp, "gamefiles"),
			LogFile:            logPath,
			MaxPlayers:         8,
			AdminPassword:      "adminpass",
			OnlinePioneersMode: PioneersModePublic,
			SettingsFile:       settingsFile,
		}
	}

	srv := NewPortalServer(newCfg())
	handler := srv.Routes()

	// Unauthorized /admin/api/settings & /admin/api/status must return 401 without wildcard CORS
	for _, ep := range []string{"/admin/api/settings", "/admin/api/status"} {
		recUnauth := httptest.NewRecorder()
		handler.ServeHTTP(recUnauth, httptest.NewRequest(http.MethodGet, ep, nil))
		if recUnauth.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 on unauthenticated %s, got %d", ep, recUnauth.Code)
		}
		if gotCORS := recUnauth.Header().Get("Access-Control-Allow-Origin"); gotCORS != "" {
			t.Fatalf("expected no Access-Control-Allow-Origin header on %s, got %q", ep, gotCORS)
		}
	}

	authReq := func(method, path, body string) *http.Request {
		var r *http.Request
		if body != "" {
			r = httptest.NewRequest(method, path, strings.NewReader(body))
			r.Header.Set("Content-Type", "application/json")
		} else {
			r = httptest.NewRequest(method, path, nil)
		}
		r.Header.Set("Authorization", "Bearer adminpass")
		return r
	}

	// Cross-origin simple form POST (application/x-www-form-urlencoded) must be rejected with 415
	recFormPost := httptest.NewRecorder()
	reqFormPost := httptest.NewRequest(http.MethodPost, "/admin/api/settings", strings.NewReader("online_pioneers_mode=disabled"))
	reqFormPost.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqFormPost.Header.Set("Authorization", "Bearer adminpass")
	handler.ServeHTTP(recFormPost, reqFormPost)
	if recFormPost.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("expected 415 on form-encoded POST /admin/api/settings, got %d", recFormPost.Code)
	}

	// 1. PUBLIC MODE (initial default): public portal, /status.json, /admin, and /metrics all show player data
	recDashPub := httptest.NewRecorder()
	handler.ServeHTTP(recDashPub, httptest.NewRequest(http.MethodGet, "/", nil))
	if !strings.Contains(recDashPub.Body.String(), "Online Pioneers:") ||
		!strings.Contains(recDashPub.Body.String(), "MasterChief") ||
		!strings.Contains(recDashPub.Body.String(), "Cortana") ||
		!strings.Contains(recDashPub.Body.String(), "/ 8 Pioneers") {
		t.Fatalf("expected public dashboard to display online/recent pioneers and count badge in public mode")
	}

	recStatusPub := httptest.NewRecorder()
	handler.ServeHTTP(recStatusPub, httptest.NewRequest(http.MethodGet, "/status.json", nil))
	if !strings.Contains(recStatusPub.Body.String(), "MasterChief") || !strings.Contains(recStatusPub.Body.String(), "online_pioneers") {
		t.Fatalf("expected /status.json to expose online_pioneers in public mode: %s", recStatusPub.Body.String())
	}

	recMetricsPub := httptest.NewRecorder()
	handler.ServeHTTP(recMetricsPub, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if !strings.Contains(recMetricsPub.Body.String(), "satisfactory_players_online") || !strings.Contains(recMetricsPub.Body.String(), "satisfactory_player_limit 8") {
		t.Fatalf("expected Prometheus player metrics in public mode: %s", recMetricsPub.Body.String())
	}

	// 2. Switch to PRIVATE via POST /admin/api/settings
	recSetPriv := httptest.NewRecorder()
	handler.ServeHTTP(recSetPriv, authReq(http.MethodPost, "/admin/api/settings", `{"online_pioneers_mode":"private"}`))
	if recSetPriv.Code != http.StatusOK {
		t.Fatalf("expected 200 switching to private, got %d: %s", recSetPriv.Code, recSetPriv.Body.String())
	}

	// Public dashboard must NOT contain ANY player data (no Online Pioneers, no Recently Seen, no X / Y Pioneers badge)
	recDashPriv := httptest.NewRecorder()
	handler.ServeHTTP(recDashPriv, httptest.NewRequest(http.MethodGet, "/", nil))
	dashPrivBody := recDashPriv.Body.String()
	for _, forbidden := range []string{"Online Pioneers:", "Recently Seen:", "MasterChief", "Cortana", "/ 8 Pioneers"} {
		if strings.Contains(dashPrivBody, forbidden) {
			t.Fatalf("expected public dashboard in private mode NOT to contain %q", forbidden)
		}
	}

	// Public /status.json must omit all player fields
	recStatusPriv := httptest.NewRecorder()
	handler.ServeHTTP(recStatusPriv, httptest.NewRequest(http.MethodGet, "/status.json", nil))
	statusPrivBody := recStatusPriv.Body.String()
	for _, forbidden := range []string{"online_pioneers", "recent_pioneers", "num_connected_players", "player_limit", "MasterChief", "Cortana"} {
		if strings.Contains(statusPrivBody, forbidden) {
			t.Fatalf("expected public /status.json in private mode NOT to contain %q: %s", forbidden, statusPrivBody)
		}
	}

	// Admin screen & /admin/api/status MUST show online & recent pioneers in private mode
	recAdminPriv := httptest.NewRecorder()
	handler.ServeHTTP(recAdminPriv, authReq(http.MethodGet, "/admin", ""))
	adminPrivBody := recAdminPriv.Body.String()
	if !strings.Contains(adminPrivBody, "MasterChief") || !strings.Contains(adminPrivBody, "Cortana") || !strings.Contains(adminPrivBody, "/ 8 Pioneers") {
		t.Fatalf("expected /admin in private mode to display online/recent pioneers and count badge")
	}

	// Prometheus /metrics MUST still include player metrics in private mode
	recMetricsPriv := httptest.NewRecorder()
	handler.ServeHTTP(recMetricsPriv, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if !strings.Contains(recMetricsPriv.Body.String(), "satisfactory_players_online") || !strings.Contains(recMetricsPriv.Body.String(), "satisfactory_player_limit 8") {
		t.Fatalf("expected Prometheus player metrics to remain active in private mode: %s", recMetricsPriv.Body.String())
	}

	// 3. Switch to DISABLED via POST /admin/api/settings
	recSetDis := httptest.NewRecorder()
	handler.ServeHTTP(recSetDis, authReq(http.MethodPost, "/admin/api/settings", `{"online_pioneers_mode":"disabled"}`))
	if recSetDis.Code != http.StatusOK {
		t.Fatalf("expected 200 switching to disabled, got %d: %s", recSetDis.Code, recSetDis.Body.String())
	}

	// Public dashboard & /status.json still show zero player data
	recDashDis := httptest.NewRecorder()
	handler.ServeHTTP(recDashDis, httptest.NewRequest(http.MethodGet, "/", nil))
	if strings.Contains(recDashDis.Body.String(), "MasterChief") || strings.Contains(recDashDis.Body.String(), "/ 8 Pioneers") {
		t.Fatalf("expected public dashboard in disabled mode to hide all player data")
	}

	// Admin screen shows tracking disabled and NO player names
	recAdminDis := httptest.NewRecorder()
	handler.ServeHTTP(recAdminDis, authReq(http.MethodGet, "/admin", ""))
	adminDisBody := recAdminDis.Body.String()
	if strings.Contains(adminDisBody, "MasterChief") || strings.Contains(adminDisBody, "Cortana") {
		t.Fatalf("expected /admin in disabled mode NOT to track or show pioneer names")
	}
	if !strings.Contains(adminDisBody, "Pioneer tracking is disabled") {
		t.Fatalf("expected /admin in disabled mode to indicate tracking is disabled")
	}

	// Prometheus /metrics omits player metrics when disabled, while keeping server/save metrics
	recMetricsDis := httptest.NewRecorder()
	handler.ServeHTTP(recMetricsDis, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	metricsDisBody := recMetricsDis.Body.String()
	if strings.Contains(metricsDisBody, "satisfactory_players_online") || strings.Contains(metricsDisBody, "satisfactory_player_limit") {
		t.Fatalf("expected /metrics in disabled mode to omit player metrics, got: %s", metricsDisBody)
	}
	if !strings.Contains(metricsDisBody, "satisfactory_saves_total 1") {
		t.Fatalf("expected non-player metrics to remain present in disabled mode")
	}

	// 4. Verify persistence across server restart (persisted setting overrides default config)
	restartedSrv := NewPortalServer(newCfg())
	if restartedSrv.onlinePioneersMode() != PioneersModeDisabled {
		t.Fatalf("expected restarted server to load persisted 'disabled' mode, got %s", restartedSrv.onlinePioneersMode())
	}
}

func TestConcurrentOnlinePioneersSettingsWrites(t *testing.T) {
	tmp := t.TempDir()
	savesDir := filepath.Join(tmp, "saved", "server")
	if err := os.MkdirAll(savesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	settingsFile := filepath.Join(tmp, "saved", "portal-settings.json")

	srv := NewPortalServer(PortalConfig{
		Port:               "8081",
		SavesDir:           savesDir,
		SettingsFile:       settingsFile,
		OnlinePioneersMode: PioneersModePrivate,
		AdminPassword:      "secret",
	})
	handler := srv.Routes()

	modes := []string{PioneersModePublic, PioneersModePrivate, PioneersModeDisabled}
	var wg sync.WaitGroup
	for i := 0; i < 24; i++ {
		mode := modes[i%len(modes)]
		wg.Add(2)
		go func(m string) {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodPost, "/admin/api/settings", strings.NewReader(`{"online_pioneers_mode":"`+m+`"}`))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer secret")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Errorf("unexpected status %d: %s", rec.Code, rec.Body.String())
			}
		}(mode)
		go func() {
			defer wg.Done()
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/status.json", nil))
			if rec.Code != http.StatusOK {
				t.Errorf("unexpected /status.json status %d", rec.Code)
			}
		}()
	}
	wg.Wait()

	// Ensure final in-memory state matches final persisted disk state
	reloaded := NewPortalServer(PortalConfig{
		Port:               "8081",
		SavesDir:           savesDir,
		SettingsFile:       settingsFile,
		OnlinePioneersMode: PioneersModePrivate,
	})
	if srv.onlinePioneersMode() != reloaded.onlinePioneersMode() {
		t.Fatalf("memory/disk mismatch after concurrent writes: memory=%s disk=%s", srv.onlinePioneersMode(), reloaded.onlinePioneersMode())
	}
}

func TestDeclarativeBaselineDriftAndReset(t *testing.T) {
	tmp := t.TempDir()
	savesDir := filepath.Join(tmp, "saved", "server")
	if err := os.MkdirAll(savesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	settingsFile := filepath.Join(tmp, "saved", "portal-settings.json")

	// 1. Boot with declarative default = "private", then override in /admin to "public"
	srv1 := NewPortalServer(PortalConfig{
		Port:               "8081",
		SavesDir:           savesDir,
		SettingsFile:       settingsFile,
		OnlinePioneersMode: PioneersModePrivate,
		AdminPassword:      "secret",
	})
	h1 := srv1.Routes()

	postSettings := func(h http.Handler, payload string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/admin/api/settings", strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer secret")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	recOverride := postSettings(h1, `{"online_pioneers_mode":"public"}`)
	if recOverride.Code != http.StatusOK {
		t.Fatalf("expected 200 setting override, got %d: %s", recOverride.Code, recOverride.Body.String())
	}

	// Verify /admin renders the "UI override active" & "Reset to Default" banner
	reqAdmin := httptest.NewRequest(http.MethodGet, "/admin", nil)
	reqAdmin.Header.Set("Authorization", "Bearer secret")
	recAdmin := httptest.NewRecorder()
	h1.ServeHTTP(recAdmin, reqAdmin)
	if !strings.Contains(recAdmin.Body.String(), "UI override active") || !strings.Contains(recAdmin.Body.String(), "Reset to Default") {
		t.Fatalf("expected /admin to display UI override active banner and Reset to Default button")
	}

	// 2. Normal pod restart (declarative default STILL "private") -> keeps UI override ("public")
	srvSameBaseline := NewPortalServer(PortalConfig{
		Port:               "8081",
		SavesDir:           savesDir,
		SettingsFile:       settingsFile,
		OnlinePioneersMode: PioneersModePrivate,
		AdminPassword:      "secret",
	})
	if got := srvSameBaseline.onlinePioneersMode(); got != PioneersModePublic {
		t.Fatalf("expected override 'public' to survive restart when declarative default is unchanged, got %s", got)
	}

	// 3. GitOps update: declarative default changes from "private" -> "disabled"
	//    Stale UI override must be cleared and new declarative value ("disabled") adopted!
	srvNewGitOps := NewPortalServer(PortalConfig{
		Port:               "8081",
		SavesDir:           savesDir,
		SettingsFile:       settingsFile,
		OnlinePioneersMode: PioneersModeDisabled,
		AdminPassword:      "secret",
	})
	active, def, persisted := srvNewGitOps.onlinePioneersSettingsInfo()
	if active != PioneersModeDisabled || def != PioneersModeDisabled || persisted {
		t.Fatalf("expected GitOps change to supersede stale UI override: active=%s default=%s persisted=%v", active, def, persisted)
	}
	if _, err := os.Stat(settingsFile); !os.IsNotExist(err) {
		t.Fatalf("expected stale portal-settings.json to be removed after declarative change")
	}

	// 4. Set an override on srvNewGitOps ("public"), then test explicit Reset {"reset": true}
	h3 := srvNewGitOps.Routes()
	if rec := postSettings(h3, `{"online_pioneers_mode":"public"}`); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 setting override, got %d", rec.Code)
	}
	if srvNewGitOps.onlinePioneersMode() != PioneersModePublic {
		t.Fatalf("expected active mode 'public'")
	}

	recReset := postSettings(h3, `{"reset":true}`)
	if recReset.Code != http.StatusOK {
		t.Fatalf("expected 200 on reset, got %d: %s", recReset.Code, recReset.Body.String())
	}
	active, def, persisted = srvNewGitOps.onlinePioneersSettingsInfo()
	if active != PioneersModeDisabled || def != PioneersModeDisabled || persisted {
		t.Fatalf("expected reset to restore declarative default 'disabled' with persisted=false: active=%s default=%s persisted=%v", active, def, persisted)
	}
	if _, err := os.Stat(settingsFile); !os.IsNotExist(err) {
		t.Fatalf("expected portal-settings.json to be deleted after reset")
	}
}
