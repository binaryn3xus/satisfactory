package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/binaryn3xus/satisfactory/internal/players"
	"github.com/binaryn3xus/satisfactory/internal/saves"
)

func (s *PortalServer) adminToken() string {
	if s.cfg.AdminPassword == "" {
		return ""
	}
	h := sha256.Sum256([]byte("ficsit-admin-salt:" + s.cfg.AdminPassword))
	return fmt.Sprintf("%x", h)
}

func (s *PortalServer) isAdminAuthenticated(r *http.Request) bool {
	if s.cfg.AdminPassword == "" {
		return true // Open admin mode when no password configured
	}

	// Check session cookie
	cookie, err := r.Cookie("ficsit_admin_session")
	if err == nil && cookie.Value == s.adminToken() {
		return true
	}

	// Check Authorization header
	authHeader := r.Header.Get("Authorization")
	if authHeader != "" {
		token := strings.TrimPrefix(authHeader, "Bearer ")
		if token == s.cfg.AdminPassword || token == s.adminToken() {
			return true
		}
	}

	return false
}

func (s *PortalServer) handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		pwd := r.FormValue("password")
		if pwd == s.cfg.AdminPassword {
			http.SetCookie(w, &http.Cookie{
				Name:     "ficsit_admin_session",
				Value:    s.adminToken(),
				Path:     "/",
				HttpOnly: true,
				MaxAge:   86400 * 7,
				SameSite: http.SameSiteLaxMode,
			})
			http.Redirect(w, r, "/admin", http.StatusSeeOther)
			return
		}

		s.renderAdminLoginPage(w, "Invalid administrator password. Access denied.", true)
		return
	}

	if s.isAdminAuthenticated(r) {
		http.Redirect(w, r, "/admin", http.StatusSeeOther)
		return
	}

	s.renderAdminLoginPage(w, "", r.Method != http.MethodHead)
}

func (s *PortalServer) handleAdminLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     "ficsit_admin_session",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		MaxAge:   -1,
	})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *PortalServer) renderAdminLoginPage(w http.ResponseWriter, errorMsg string, sendBody bool) {
	errBanner := ""
	if errorMsg != "" {
		errBanner = fmt.Sprintf(`<div class="login-error">⚠️ %s</div>`, html.EscapeString(errorMsg))
	}

	pageHTML := fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
	<meta charset="UTF-8">
	<meta name="viewport" content="width=device-width, initial-scale=1.0">
	<title>Admin Login - %s Portal</title>
	<link rel="icon" type="image/svg+xml" href="/favicon.svg">
	<style>
		:root {
			--bg-main: #0b0f16;
			--bg-surface: #131a24;
			--accent-primary: #fa8029;
			--border: rgba(255, 255, 255, 0.1);
			--text-main: #e2e8f0;
			--text-muted: #94a3b8;
		}
		* { box-sizing: border-box; }
		body {
			background-color: var(--bg-main);
			color: var(--text-main);
			font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
			display: flex;
			align-items: center;
			justify-content: center;
			min-height: 100vh;
			margin: 0;
			padding: 1rem;
		}
		.login-card {
			background: var(--bg-surface);
			border: 1px solid var(--border);
			border-radius: 12px;
			padding: 2.5rem 2rem;
			width: 100%%;
			max-width: 420px;
			box-shadow: 0 10px 25px rgba(0,0,0,0.5);
			text-align: center;
		}
		.logo { font-size: 3rem; margin-bottom: 0.5rem; }
		h1 { margin: 0 0 0.5rem 0; font-size: 1.4rem; color: #fff; }
		p { color: var(--text-muted); font-size: 0.88rem; margin: 0 0 1.5rem 0; }
		.login-error {
			background: rgba(239, 68, 68, 0.15);
			border: 1px solid rgba(239, 68, 68, 0.4);
			color: #f87171;
			padding: 0.75rem;
			border-radius: 6px;
			font-size: 0.85rem;
			margin-bottom: 1.25rem;
			text-align: left;
		}
		input[type="password"] {
			width: 100%%;
			padding: 0.75rem 1rem;
			background: #0f141c;
			border: 1px solid var(--border);
			border-radius: 6px;
			color: #fff;
			font-size: 1rem;
			margin-bottom: 1.25rem;
		}
		input[type="password"]:focus {
			border-color: var(--accent-primary);
			outline: none;
		}
		.btn-submit {
			width: 100%%;
			padding: 0.75rem;
			background: var(--accent-primary);
			border: none;
			border-radius: 6px;
			color: #fff;
			font-size: 1rem;
			font-weight: 600;
			cursor: pointer;
			transition: background 0.15s;
		}
		.btn-submit:hover { background: #e06c19; }
		.back-link {
			display: inline-block;
			margin-top: 1.5rem;
			color: var(--text-muted);
			text-decoration: none;
			font-size: 0.85rem;
		}
		.back-link:hover { color: #fff; }
	</style>
</head>
<body>
	<div class="login-card">
		<div class="logo">⚙️</div>
		<h1>FICSIT Admin Access</h1>
		<p>Enter the administrator password to unlock save repairs and privileged world operations.</p>
		%s
		<form method="POST" action="/admin/login">
			<input type="password" name="password" placeholder="Admin Password" autofocus required autocomplete="current-password">
			<button type="submit" class="btn-submit">🔒 Unlock Admin Center</button>
		</form>
		<a href="/" class="back-link">⬅ Return to Public Portal</a>
	</div>
</body>
</html>`, html.EscapeString(s.cfg.ServerName), errBanner)
	s.writeBytes(w, http.StatusOK, "text/html; charset=utf-8", []byte(pageHTML), sendBody)
}

func (s *PortalServer) handleAdminUploadSave(w http.ResponseWriter, r *http.Request) {
	if !s.isAdminAuthenticated(r) {
		s.writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "Unauthorized"}, r.Method != http.MethodHead)
		return
	}

	if r.Method != http.MethodPost {
		s.writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"}, r.Method != http.MethodHead)
		return
	}

	filename := r.URL.Query().Get("filename")
	if filename == "" {
		s.writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Missing filename parameter"}, true)
		return
	}

	filename = filepath.Base(filename)
	if !strings.HasSuffix(strings.ToLower(filename), ".sav") {
		s.writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Invalid filename. Must end in .sav"}, true)
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 500*1024*1024))
	if err != nil || len(body) < 100 {
		s.writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Failed to read save body"}, true)
		return
	}

	targetPath := filepath.Join(s.cfg.SavesDir, filename)
	baseName := strings.TrimSuffix(filename, filepath.Ext(filename))
	// Satisfactory in-game date format: DDMMYY-HHmmss (e.g. 161126-154236)
	backupName := fmt.Sprintf("%s-%s-backup.sav", baseName, time.Now().Format("020106-150405"))
	backupPath := filepath.Join(s.cfg.SavesDir, backupName)

	// Create backup of existing file if present (saved as loadable .sav instead of unreadable .bak)
	var backupCreated string
	if _, err := os.Stat(targetPath); err == nil {
		origBytes, err := os.ReadFile(targetPath)
		if err == nil {
			if err := os.WriteFile(backupPath, origBytes, 0644); err == nil {
				backupCreated = backupName
			}
		}
	}

	// Write updated file
	if err := os.WriteFile(targetPath, body, 0644); err != nil {
		s.writeJSON(w, http.StatusInternalServerError, map[string]any{
			"error": fmt.Sprintf("Failed to write save file: %v", err),
		}, true)
		return
	}

	s.writeJSON(w, http.StatusOK, map[string]any{
		"success":  true,
		"filename": filename,
		"message":  fmt.Sprintf("Successfully applied %s to server!", filename),
		"backup":   backupCreated,
		"size":     len(body),
	}, true)
}

func (s *PortalServer) handleAdminLoadGame(w http.ResponseWriter, r *http.Request) {
	if !s.isAdminAuthenticated(r) {
		s.writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "Unauthorized"}, r.Method != http.MethodHead)
		return
	}

	if r.Method != http.MethodPost {
		s.writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"}, r.Method != http.MethodHead)
		return
	}

	if s.apiClient == nil || s.cfg.ServerAPIToken == "" {
		s.writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": "Dedicated Server API token (SERVER_API_TOKEN) is not configured on the portal. To load this save, use the in-game Server Manager (Esc -> Server Manager -> Manage Saves -> Load Save).",
		}, true)
		return
	}

	filename := r.URL.Query().Get("filename")
	if filename == "" {
		s.writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Missing filename parameter"}, true)
		return
	}

	filename = filepath.Base(filename)
	if !strings.HasSuffix(strings.ToLower(filename), ".sav") {
		s.writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Invalid filename. Must end in .sav"}, true)
		return
	}

	targetPath := filepath.Join(s.cfg.SavesDir, filename)
	if _, err := os.Stat(targetPath); os.IsNotExist(err) {
		s.writeJSON(w, http.StatusNotFound, map[string]any{
			"error": fmt.Sprintf("Save file %s not found in server saves directory", filename),
		}, true)
		return
	}

	// Safety: Attempt to create a live in-memory save before reloading, preserving running state
	_ = s.apiClient.SaveGame(r.Context(), fmt.Sprintf("pre-load-%s", time.Now().Format("020106-150405")))

	// Request dedicated server to load the save file
	saveName := strings.TrimSuffix(filename, filepath.Ext(filename))
	if err := s.apiClient.LoadGame(r.Context(), saveName, false); err != nil {
		s.writeJSON(w, http.StatusInternalServerError, map[string]any{
			"error": fmt.Sprintf("Dedicated server rejected LoadGame request: %v", err),
		}, true)
		return
	}

	s.writeJSON(w, http.StatusOK, map[string]any{
		"success":  true,
		"filename": filename,
		"message":  fmt.Sprintf("Dedicated server is now loading %s into memory!", filename),
	}, true)
}

type adminStatusResponse struct {
	Success                   bool             `json:"success,omitempty"`
	OnlinePioneersMode        string           `json:"online_pioneers_mode"`
	DefaultOnlinePioneersMode string           `json:"default_online_pioneers_mode"`
	Persisted                 bool             `json:"persisted"`
	Snapshot                  players.Snapshot `json:"snapshot"`
}

func (s *PortalServer) collectAdminStatus(ctx context.Context) adminStatusResponse {
	activeMode, defaultMode, persisted := s.onlinePioneersSettingsInfo()
	trackPlayers := activeMode != PioneersModeDisabled
	snap := players.CollectSnapshotWithOptions(ctx, s.apiClient, s.cfg.LogFile, s.cfg.FRMAPIURL, s.cfg.MaxPlayers, trackPlayers)
	return adminStatusResponse{
		OnlinePioneersMode:        activeMode,
		DefaultOnlinePioneersMode: defaultMode,
		Persisted:                 persisted,
		Snapshot:                  snap,
	}
}

func (s *PortalServer) handleAdminStatus(w http.ResponseWriter, r *http.Request, sendBody bool) {
	if !s.isAdminAuthenticated(r) {
		s.writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "Unauthorized"}, r.Method != http.MethodHead)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		s.writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"}, r.Method != http.MethodHead)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	s.writeJSON(w, http.StatusOK, s.collectAdminStatus(ctx), sendBody)
}

func (s *PortalServer) handleAdminSettings(w http.ResponseWriter, r *http.Request) {
	if !s.isAdminAuthenticated(r) {
		s.writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "Unauthorized"}, r.Method != http.MethodHead)
		return
	}

	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		activeMode, defaultMode, persisted := s.onlinePioneersSettingsInfo()
		s.writeJSON(w, http.StatusOK, map[string]any{
			"online_pioneers_mode":         activeMode,
			"default_online_pioneers_mode": defaultMode,
			"persisted":                    persisted,
		}, r.Method == http.MethodGet)
		return
	}

	if r.Method != http.MethodPost {
		s.writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"}, true)
		return
	}

	contentType := strings.ToLower(r.Header.Get("Content-Type"))
	if !strings.Contains(contentType, "application/json") {
		s.writeJSON(w, http.StatusUnsupportedMediaType, map[string]any{
			"error": "Content-Type must be application/json",
		}, true)
		return
	}

	var reqBody struct {
		OnlinePioneersMode string `json:"online_pioneers_mode"`
		Reset              bool   `json:"reset"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&reqBody); err != nil {
		s.writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Invalid JSON request body"}, true)
		return
	}

	trimmedMode := strings.TrimSpace(reqBody.OnlinePioneersMode)
	var saveErr error
	if reqBody.Reset || strings.EqualFold(trimmedMode, "reset") || strings.EqualFold(trimmedMode, "default") {
		_, saveErr = s.resetOnlinePioneersMode()
	} else {
		_, saveErr = s.setOnlinePioneersMode(trimmedMode)
	}

	if saveErr != nil {
		status := http.StatusInternalServerError
		if strings.Contains(saveErr.Error(), "invalid online_pioneers_mode") {
			status = http.StatusBadRequest
		}
		s.writeJSON(w, status, map[string]any{"error": saveErr.Error()}, true)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	resp := s.collectAdminStatus(ctx)
	resp.Success = true
	s.writeJSON(w, http.StatusOK, resp, true)
}

func renderAdminPioneersContentHTML(mode string, snap players.Snapshot) (countBadgeHTML string, onlineRowHTML string, recentRowHTML string, modeHint string) {
	switch mode {
	case PioneersModeDisabled:
		modeHint = "Player tracking is completely disabled (skips FactoryGame.log & FRM player queries and omits Prometheus player metrics)."
		onlineRowHTML = `<span class="admin-muted">🚫 Pioneer tracking is disabled</span>`
		return "", onlineRowHTML, "", modeHint
	case PioneersModePrivate:
		modeHint = "Hidden from the public portal & /status.json. Visible here in Admin and exported to Prometheus /metrics."
	case PioneersModePublic:
		modeHint = "Visible on both the public portal and Admin, and exported to Prometheus /metrics."
	default:
		modeHint = "Hidden from the public portal & /status.json. Visible here in Admin and exported to Prometheus /metrics."
	}

	countBadgeHTML = fmt.Sprintf(`<span class="admin-badge">%d / %d Pioneers</span>`, snap.NumConnectedPlayers, snap.PlayerLimit)

	if len(snap.OnlinePioneers) > 0 {
		var b strings.Builder
		for _, p := range snap.OnlinePioneers {
			extra := ""
			if p.Ping > 0 {
				extra = fmt.Sprintf(" • %dms", p.Ping)
			}
			fmt.Fprintf(&b, `<span class="admin-pioneer-pill online">🟢 %s%s</span>`, html.EscapeString(p.Name), extra)
		}
		onlineRowHTML = b.String()
	} else {
		onlineRowHTML = `<span class="admin-muted">No pioneers currently connected</span>`
	}

	if len(snap.RecentPioneers) > 0 {
		var r strings.Builder
		for _, p := range snap.RecentPioneers {
			when := ""
			if p.LastEvent != "" {
				when = fmt.Sprintf(" (%s)", html.EscapeString(p.LastEvent))
			}
			fmt.Fprintf(&r, `<span class="admin-pioneer-pill recent">⚪ %s%s</span>`, html.EscapeString(p.Name), when)
		}
		recentRowHTML = r.String()
	}

	return countBadgeHTML, onlineRowHTML, recentRowHTML, modeHint
}

func renderAdminOverrideStatusHTML(activeMode, defaultMode string, persisted bool) string {
	if persisted && activeMode != defaultMode {
		return fmt.Sprintf(
			`<span class="override-pill">⚡ UI override active (declarative default: <strong>%s</strong>) &bull; <button type="button" class="override-reset-btn" onclick="resetOnlinePioneersMode()">Reset to Default</button></span>`,
			html.EscapeString(defaultMode),
		)
	}
	return fmt.Sprintf(
		`<span class="admin-muted" style="font-size:0.76rem;">Matches declarative default (<strong>%s</strong>)</span>`,
		html.EscapeString(defaultMode),
	)
}

func (s *PortalServer) handleAdmin(w http.ResponseWriter, r *http.Request, sendBody bool) {
	if !s.isAdminAuthenticated(r) {
		s.handleAdminLogin(w, r)
		return
	}

	saveList, _ := saves.ListSaves(s.cfg.SavesDir)
	latestName := ""
	if len(saveList) > 0 {
		latestName = saveList[0].Name
	}

	var saveOptions strings.Builder
	for _, sv := range saveList {
		selected := ""
		if sv.Name == latestName {
			selected = "selected"
		}
		fmt.Fprintf(&saveOptions, `<option value="/%s" data-name="%s" %s>%s (%s, %s)</option>`,
			html.EscapeString(sv.Name),
			html.EscapeString(sv.Name),
			selected,
			html.EscapeString(sv.Name),
			html.EscapeString(sv.SessionName),
			html.EscapeString(sv.FormattedPlaytime),
		)
	}

	logoutBtn := ""
	if s.cfg.AdminPassword != "" {
		logoutBtn = `<a href="/admin/logout" class="btn btn-secondary" style="font-size:0.82rem; padding:0.35rem 0.75rem; text-decoration:none;">Logout</a>`
	}

	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	adminStatus := s.collectAdminStatus(ctx)
	countBadgeHTML, onlineRowHTML, recentRowHTML, modeHint := renderAdminPioneersContentHTML(adminStatus.OnlinePioneersMode, adminStatus.Snapshot)
	overrideStatusHTML := renderAdminOverrideStatusHTML(adminStatus.OnlinePioneersMode, adminStatus.DefaultOnlinePioneersMode, adminStatus.Persisted)

	btnClass := func(target string) string {
		if adminStatus.OnlinePioneersMode == target {
			return "mode-segment-btn active"
		}
		return "mode-segment-btn"
	}
	recentDisplayStyle := "display:none;"
	if recentRowHTML != "" {
		recentDisplayStyle = "display:flex;"
	}

	pageHTML := fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
	<meta charset="UTF-8">
	<meta name="viewport" content="width=device-width, initial-scale=1.0">
	<title>Admin Control Center - %s</title>
	<link rel="icon" type="image/svg+xml" href="/favicon.svg">
	<script src="/inspector-v4.js"></script>
	<style>
		:root {
			--bg-main: #0b0f16;
			--bg-surface: #131a24;
			--bg-card: #0f141c;
			--border: rgba(255, 255, 255, 0.1);
			--text-main: #e2e8f0;
			--text-muted: #94a3b8;
			--accent-primary: #fa8029;
			--accent-hover: #e06c19;
			--accent-blue: #38bdf8;
		}
		* { box-sizing: border-box; }
		body {
			background-color: var(--bg-main);
			color: var(--text-main);
			font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
			margin: 0;
			padding: 0;
			min-height: 100vh;
		}
		.admin-header {
			background: #111722;
			border-bottom: 1px solid var(--border);
			padding: 0.85rem 1.5rem;
			display: flex;
			justify-content: space-between;
			align-items: center;
			flex-wrap: wrap;
			gap: 1rem;
		}
		.admin-title {
			display: flex;
			align-items: center;
			gap: 0.6rem;
			font-size: 1.15rem;
			font-weight: 700;
			color: #fff;
		}
		.admin-nav {
			display: flex;
			align-items: center;
			gap: 0.75rem;
		}
		.btn {
			display: inline-flex;
			align-items: center;
			gap: 0.35rem;
			padding: 0.45rem 0.85rem;
			border-radius: 6px;
			text-decoration: none;
			font-weight: 500;
			font-size: 0.85rem;
			cursor: pointer;
			border: none;
			transition: background 0.15s;
		}
		.btn-primary { background: var(--accent-primary); color: #fff; }
		.btn-primary:hover { background: var(--accent-hover); }
		.btn-secondary { background: #374151; color: #fff; }
		.btn-secondary:hover { background: #4b5563; }
		
		.admin-container {
			max-width: 1400px;
			margin: 1.5rem auto;
			padding: 0 1.25rem;
		}
		.admin-pioneers-bar {
			background: var(--bg-surface);
			border: 1px solid var(--border);
			border-radius: 8px;
			padding: 1rem 1.25rem;
			margin-bottom: 1rem;
			display: flex;
			justify-content: space-between;
			align-items: flex-start;
			flex-wrap: wrap;
			gap: 1rem;
		}
		.admin-pioneers-left {
			display: flex;
			flex-direction: column;
			gap: 0.55rem;
			flex: 1;
			min-width: 280px;
		}
		.admin-pioneers-row {
			display: flex;
			align-items: center;
			gap: 0.5rem;
			flex-wrap: wrap;
			font-size: 0.88rem;
		}
		.admin-pioneer-pill {
			padding: 0.2rem 0.6rem;
			border-radius: 9999px;
			font-size: 0.82rem;
			background: var(--bg-card);
			border: 1px solid var(--border);
		}
		.admin-pioneer-pill.online { border-color: rgba(46, 204, 113, 0.5); color: #e5e7eb; }
		.admin-pioneer-pill.recent { color: var(--text-muted); }
		.admin-badge {
			background: #374151;
			font-size: 0.78rem;
			padding: 0.2rem 0.55rem;
			border-radius: 4px;
			color: var(--text-main);
			font-weight: 600;
		}
		.admin-muted { color: var(--text-muted); font-size: 0.85rem; }
		.admin-pioneers-right {
			display: flex;
			flex-direction: column;
			align-items: flex-end;
			gap: 0.4rem;
		}
		.mode-segment-group {
			display: inline-flex;
			background: var(--bg-card);
			border: 1px solid var(--border);
			border-radius: 7px;
			padding: 3px;
			gap: 3px;
		}
		.mode-segment-btn {
			background: transparent;
			border: 1px solid transparent;
			color: var(--text-muted);
			font-size: 0.82rem;
			font-weight: 600;
			padding: 0.35rem 0.75rem;
			border-radius: 5px;
			cursor: pointer;
			transition: all 0.15s;
			white-space: nowrap;
		}
		.mode-segment-btn:hover { color: #fff; background: rgba(255, 255, 255, 0.05); }
		.mode-segment-btn.active {
			background: rgba(250, 128, 41, 0.18);
			border-color: rgba(250, 128, 41, 0.55);
			color: var(--accent-primary);
		}
		.override-pill {
			display: inline-flex;
			align-items: center;
			gap: 0.35rem;
			font-size: 0.76rem;
			color: #fbbf24;
			background: rgba(245, 158, 11, 0.12);
			border: 1px solid rgba(245, 158, 11, 0.35);
			padding: 0.2rem 0.55rem;
			border-radius: 6px;
		}
		.override-reset-btn {
			background: none;
			border: none;
			color: var(--accent-blue);
			font-size: 0.76rem;
			font-weight: 600;
			cursor: pointer;
			padding: 0;
			text-decoration: underline;
		}
		.override-reset-btn:hover { color: #7dd3fc; }
		.save-picker-bar {
			background: var(--bg-surface);
			border: 1px solid var(--border);
			border-radius: 8px;
			padding: 1rem 1.25rem;
			margin-bottom: 1.5rem;
			display: flex;
			justify-content: space-between;
			align-items: center;
			flex-wrap: wrap;
			gap: 1rem;
		}
		.save-select {
			padding: 0.5rem 0.75rem;
			background: var(--bg-card);
			color: #fff;
			border: 1px solid var(--border);
			border-radius: 6px;
			font-size: 0.9rem;
			min-width: 320px;
		}
		#admin-workspace {
			min-height: 400px;
		}
	</style>
</head>
<body>
	<header class="admin-header">
		<div class="admin-title">
			<span>🛠️ FICSIT Admin Control Center</span>
			<span style="font-size:0.78rem; background:rgba(250,128,41,0.2); color:var(--accent-primary); border:1px solid rgba(250,128,41,0.4); padding:2px 8px; border-radius:12px;">Privileged</span>
		</div>
		<div class="admin-nav">
			<span id="admin-changes-badge" style="display:none; background:var(--accent-primary); color:#fff; font-size:0.75rem; font-weight:700; padding:3px 9px; border-radius:12px;"></span>
			<button class="btn btn-primary" onclick="FicsitAdmin.saveToServer()" id="admin-save-btn">💾 Save to Server</button>
			<label class="btn btn-secondary" style="cursor:pointer; margin:0;" title="Import and upload a local .sav file directly to server">
				⬆️ Import .sav
				<input type="file" accept=".sav" style="display:none;" id="admin-import-input" onchange="if(this.files.length){FicsitAdmin.importSave(this.files[0]); this.value='';}">
			</label>
			<button class="btn btn-secondary" onclick="FicsitAdmin.downloadSave()">⬇️ Export .sav</button>
			<a href="/" class="btn btn-secondary">⬅ View Public Portal</a>
			%s
		</div>
	</header>

	<div class="admin-container">
		<div class="admin-pioneers-bar">
			<div class="admin-pioneers-left">
				<div class="admin-pioneers-row">
					<strong>👷 Online Pioneers:</strong>
					<span id="admin-pioneers-count">%s</span>
					<div id="admin-online-pioneers-list" style="display:inline-flex; align-items:center; gap:0.45rem; flex-wrap:wrap;">%s</div>
					<button type="button" class="btn btn-secondary" style="padding:0.2rem 0.5rem; font-size:0.76rem;" onclick="refreshAdminPioneerStatus()" title="Refresh live pioneer status">🔄</button>
				</div>
				<div class="admin-pioneers-row" id="admin-recent-pioneers-row" style="%s">
					<span class="admin-muted">Recently Seen:</span>
					<div id="admin-recent-pioneers-list" style="display:inline-flex; align-items:center; gap:0.45rem; flex-wrap:wrap;">%s</div>
				</div>
				<div class="admin-muted" id="admin-pioneers-hint" style="font-size:0.79rem;">%s</div>
			</div>
			<div class="admin-pioneers-right">
				<div style="display:flex; align-items:center; gap:0.55rem; flex-wrap:wrap;">
					<span style="font-size:0.82rem; font-weight:600; color:var(--text-muted);">Visibility &amp; Tracking:</span>
					<div class="mode-segment-group" role="group" aria-label="Online Pioneers Visibility">
						<button type="button" class="%s" data-pioneer-mode="public" onclick="setOnlinePioneersMode('public')" title="Show Online Pioneers on the public portal and Admin, and export Prometheus metrics">🌐 Public</button>
						<button type="button" class="%s" data-pioneer-mode="private" onclick="setOnlinePioneersMode('private')" title="Hide all player data from the public portal; show only in Admin and export Prometheus metrics">🔒 Private</button>
						<button type="button" class="%s" data-pioneer-mode="disabled" onclick="setOnlinePioneersMode('disabled')" title="Disable player tracking completely (skips log/FRM player parsing and player metrics)">🚫 Disabled</button>
					</div>
				</div>
				<div id="admin-override-status">%s</div>
				<div id="admin-mode-feedback" style="font-size:0.78rem; min-height:1.05rem; color:#4ade80;"></div>
			</div>
		</div>

		<div class="save-picker-bar">
			<div style="display:flex; align-items:center; gap:0.75rem; flex-wrap:wrap;">
				<strong>Active Save File:</strong>
				<select id="admin-save-select" class="save-select" onchange="loadSelectedSave()">
					%s
				</select>
				<button class="btn btn-secondary" onclick="loadSelectedSave()">🔄 Reload Save</button>
				<button class="btn" style="background:#dc2626; color:#fff;" onclick="FicsitAdmin.promptLoadLiveServer()" title="Instruct the dedicated server process to load this save into live memory">⚡ Load on Live Server</button>
			</div>
			<div style="font-size:0.85rem; color:var(--text-muted);">
				Visual Inventory Manager &bull; Save Doctor &bull; Direct Server Commit
			</div>
		</div>

		<div id="admin-workspace">
			<div style="text-align:center; padding:4rem; color:var(--text-muted);">
				<div class="inspector-spinner"></div>
				<p style="margin-top:1rem;">Initializing FICSIT Save Inspector &amp; Admin Suite...</p>
			</div>
		</div>
	</div>

	<script>
		function escapeAdminHtml(str) {
			return String(str || '')
				.replace(/&/g, '&amp;')
				.replace(/</g, '&lt;')
				.replace(/>/g, '&gt;')
				.replace(/"/g, '&quot;')
				.replace(/'/g, '&#39;');
		}

		function applyAdminPioneerStatus(data) {
			if (!data) return;
			const mode = data.online_pioneers_mode || 'private';
			const defaultMode = data.default_online_pioneers_mode || 'private';
			const persisted = Boolean(data.persisted);
			const snap = data.snapshot || {};

			document.querySelectorAll('[data-pioneer-mode]').forEach((btn) => {
				if (btn.getAttribute('data-pioneer-mode') === mode) {
					btn.classList.add('active');
				} else {
					btn.classList.remove('active');
				}
			});

			const overrideEl = document.getElementById('admin-override-status');
			if (overrideEl) {
				if (persisted && mode !== defaultMode) {
					overrideEl.innerHTML = '<span class="override-pill">⚡ UI override active (declarative default: <strong>' +
						escapeAdminHtml(defaultMode) +
						'</strong>) &bull; <button type="button" class="override-reset-btn" onclick="resetOnlinePioneersMode()">Reset to Default</button></span>';
				} else {
					overrideEl.innerHTML = '<span class="admin-muted" style="font-size:0.76rem;">Matches declarative default (<strong>' +
						escapeAdminHtml(defaultMode) +
						'</strong>)</span>';
				}
			}

			const countEl = document.getElementById('admin-pioneers-count');
			const onlineEl = document.getElementById('admin-online-pioneers-list');
			const recentRowEl = document.getElementById('admin-recent-pioneers-row');
			const recentListEl = document.getElementById('admin-recent-pioneers-list');
			const hintEl = document.getElementById('admin-pioneers-hint');

			if (mode === 'disabled') {
				if (countEl) countEl.innerHTML = '';
				if (onlineEl) onlineEl.innerHTML = '<span class="admin-muted">🚫 Pioneer tracking is disabled</span>';
				if (recentRowEl) recentRowEl.style.display = 'none';
				if (recentListEl) recentListEl.innerHTML = '';
				if (hintEl) hintEl.textContent = 'Player tracking is completely disabled (skips FactoryGame.log & FRM player queries and omits Prometheus player metrics).';
				return;
			}

			if (hintEl) {
				hintEl.textContent = mode === 'private'
					? 'Hidden from the public portal & /status.json. Visible here in Admin and exported to Prometheus /metrics.'
					: 'Visible on both the public portal and Admin, and exported to Prometheus /metrics.';
			}

			const connected = Number(snap.num_connected_players || 0);
			const limit = Number(snap.player_limit || 0);
			if (countEl) {
				countEl.innerHTML = '<span class="admin-badge">' + connected + ' / ' + limit + ' Pioneers</span>';
			}

			const online = Array.isArray(snap.online_pioneers) ? snap.online_pioneers : [];
			if (onlineEl) {
				if (online.length > 0) {
					onlineEl.innerHTML = online.map((p) => {
						const ping = p.ping > 0 ? ' • ' + Number(p.ping) + 'ms' : '';
						return '<span class="admin-pioneer-pill online">🟢 ' + escapeAdminHtml(p.name) + ping + '</span>';
					}).join('');
				} else {
					onlineEl.innerHTML = '<span class="admin-muted">No pioneers currently connected</span>';
				}
			}

			const recent = Array.isArray(snap.recent_pioneers) ? snap.recent_pioneers : [];
			if (recentRowEl && recentListEl) {
				if (recent.length > 0) {
					recentRowEl.style.display = 'flex';
					recentListEl.innerHTML = recent.map((p) => {
						const when = p.last_event ? ' (' + escapeAdminHtml(p.last_event) + ')' : '';
						return '<span class="admin-pioneer-pill recent">⚪ ' + escapeAdminHtml(p.name) + when + '</span>';
					}).join('');
				} else {
					recentRowEl.style.display = 'none';
					recentListEl.innerHTML = '';
				}
			}
		}

		async function refreshAdminPioneerStatus() {
			try {
				const res = await fetch('/admin/api/status', { credentials: 'same-origin' });
				if (!res.ok) return;
				const data = await res.json();
				applyAdminPioneerStatus(data);
			} catch (_) {}
		}

		async function setOnlinePioneersMode(mode) {
			const feedbackEl = document.getElementById('admin-mode-feedback');
			if (feedbackEl) {
				feedbackEl.style.color = 'var(--text-muted)';
				feedbackEl.textContent = 'Saving...';
			}
			try {
				const res = await fetch('/admin/api/settings', {
					method: 'POST',
					credentials: 'same-origin',
					headers: { 'Content-Type': 'application/json' },
					body: JSON.stringify({ online_pioneers_mode: mode })
				});
				const data = await res.json();
				if (!res.ok) {
					throw new Error(data.error || ('HTTP ' + res.status));
				}
				applyAdminPioneerStatus(data);
				if (feedbackEl) {
					feedbackEl.style.color = '#4ade80';
					feedbackEl.textContent = '✓ Saved (' + mode.charAt(0).toUpperCase() + mode.slice(1) + ')';
					setTimeout(() => {
						if (feedbackEl.textContent.startsWith('✓')) feedbackEl.textContent = '';
					}, 3000);
				}
			} catch (err) {
				if (feedbackEl) {
					feedbackEl.style.color = '#f87171';
					feedbackEl.textContent = '⚠️ ' + (err.message || 'Failed to save setting');
				}
			}
		}

		async function resetOnlinePioneersMode() {
			const feedbackEl = document.getElementById('admin-mode-feedback');
			if (feedbackEl) {
				feedbackEl.style.color = 'var(--text-muted)';
				feedbackEl.textContent = 'Resetting...';
			}
			try {
				const res = await fetch('/admin/api/settings', {
					method: 'POST',
					credentials: 'same-origin',
					headers: { 'Content-Type': 'application/json' },
					body: JSON.stringify({ reset: true })
				});
				const data = await res.json();
				if (!res.ok) {
					throw new Error(data.error || ('HTTP ' + res.status));
				}
				applyAdminPioneerStatus(data);
				if (feedbackEl) {
					feedbackEl.style.color = '#4ade80';
					feedbackEl.textContent = '✓ Reset to declarative default (' + (data.online_pioneers_mode || 'private') + ')';
					setTimeout(() => {
						if (feedbackEl.textContent.startsWith('✓')) feedbackEl.textContent = '';
					}, 3000);
				}
			} catch (err) {
				if (feedbackEl) {
					feedbackEl.style.color = '#f87171';
					feedbackEl.textContent = '⚠️ ' + (err.message || 'Failed to reset setting');
				}
			}
		}

		function loadSelectedSave() {
			const sel = document.getElementById('admin-save-select');
			if (!sel || !sel.options.length) return;
			const opt = sel.options[sel.selectedIndex];
			const url = opt.value;
			const name = opt.getAttribute('data-name');
			if (window.FicsitAdmin && window.FicsitAdmin.init) {
				window.FicsitAdmin.init(url, name, 'admin-workspace');
			}
		}

		window.addEventListener('DOMContentLoaded', () => {
			loadSelectedSave();
			setInterval(() => {
				if (!document.hidden) refreshAdminPioneerStatus();
			}, 15000);
		});
	</script>

	<!-- High-Impact Live Server Load Confirmation Modal -->
	<div id="admin-load-modal" style="display:none; position:fixed; inset:0; background:rgba(0,0,0,0.8); z-index:9999; align-items:center; justify-content:center; padding:1.5rem;">
		<div style="background:#1e293b; border:1px solid #ef4444; border-radius:8px; max-width:540px; width:100%%; padding:1.75rem; box-shadow:0 20px 25px -5px rgba(0,0,0,0.5);">
			<h3 style="color:#ef4444; margin:0 0 0.5rem 0; display:flex; align-items:center; gap:0.5rem; font-size:1.2rem;">
				⚠️ High-Impact Server Action
			</h3>
			<p style="color:#e2e8f0; font-size:0.92rem; margin:0.5rem 0;">
				You are about to load <strong id="load-modal-filename" style="color:#fa8029;"></strong> directly into the running Satisfactory dedicated server process.
			</p>
			<div style="background:rgba(239,68,68,0.12); border:1px solid rgba(239,68,68,0.4); border-radius:6px; padding:0.85rem 1rem; margin:1rem 0; font-size:0.85rem; line-height:1.5; color:#fca5a5;">
				<div style="font-weight:700; margin-bottom:0.35rem;">Critical Effects:</div>
				<ul style="margin:0 0 0 1.25rem; padding:0;">
					<li><strong>Disconnects Active Pioneers:</strong> Any players currently connected to the server will be immediately disconnected while the world reloads.</li>
					<li><strong>Replaces Server Memory:</strong> The dedicated server will replace its current running simulation in RAM with this save file.</li>
					<li><strong>Automatic Live Backup:</strong> An automated snapshot of the currently running world will be taken before loading.</li>
					<li><strong>Reload Downtime:</strong> The server will be temporarily busy for 15-30 seconds while the world loads.</li>
				</ul>
			</div>
			<p style="font-size:0.85rem; color:var(--text-muted); margin-bottom:0.5rem;">
				To confirm, type <strong style="color:#fff;">LOAD</strong> in the box below:
			</p>
			<input type="text" id="load-modal-input" placeholder="Type LOAD to confirm" autocomplete="off" style="background:#0f172a; border:1px solid #475569; color:#fff; padding:0.6rem; border-radius:6px; width:100%%; box-sizing:border-box; margin-bottom:1.25rem; font-size:0.95rem;" oninput="const btn = document.getElementById('load-modal-confirm-btn'); const match = this.value.trim().toUpperCase() === 'LOAD'; btn.disabled = !match; btn.style.opacity = match ? '1' : '0.4'; btn.style.cursor = match ? 'pointer' : 'not-allowed';">
			<div id="load-modal-status" style="display:none; text-align:center; margin-bottom:1rem; color:var(--accent-primary); font-size:0.88rem; font-weight:600;">
				<div class="inspector-spinner" style="margin:0 auto 0.5rem auto;"></div>
				Instructing dedicated server to load world...
			</div>
			<div style="display:flex; justify-content:flex-end; gap:0.75rem;">
				<button class="btn btn-secondary" id="load-modal-cancel-btn" onclick="FicsitAdmin.closeLoadModal()">Cancel</button>
				<button class="btn" id="load-modal-confirm-btn" disabled style="background:#dc2626; color:#fff; opacity:0.4; cursor:not-allowed;" onclick="FicsitAdmin.confirmLoadLiveServer()">⚡ Yes, Load World on Server</button>
			</div>
		</div>
	</div>
</body>
</html>`,
		html.EscapeString(s.cfg.ServerName),
		logoutBtn,
		countBadgeHTML,
		onlineRowHTML,
		recentDisplayStyle,
		recentRowHTML,
		html.EscapeString(modeHint),
		btnClass(PioneersModePublic),
		btnClass(PioneersModePrivate),
		btnClass(PioneersModeDisabled),
		overrideStatusHTML,
		saveOptions.String(),
	)
	s.writeBytes(w, http.StatusOK, "text/html; charset=utf-8", []byte(pageHTML), sendBody)
}
