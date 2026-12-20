package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	qrcode "github.com/skip2/go-qrcode"
)

const storeAPIBaseURL = "https://ebook-store-api.jeremyhbullard.workers.dev"
const kindleUserAgent = "BilingualEdition-Kindle/1.0"

type AuthUser struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	FullName  string `json:"full_name"`
	AvatarURL string `json:"avatar_url,omitempty"`
}

type AuthSession struct {
	Token      string   `json:"token"`
	User       AuthUser `json:"user"`
	SignedInAt int64    `json:"signed_in_at"`
}

type AICreditInfo struct {
	BalanceUSD      float64 `json:"balance_usd"`
	TotalGrantedUSD float64 `json:"total_granted_usd"`
	UsedUSD         float64 `json:"used_usd"`
	Exhausted       bool    `json:"exhausted"`
	CheckedAt       int64   `json:"checked_at"`
}

type PendingDeviceAuth struct {
	DeviceCode string `json:"device_code"`
	UserCode   string `json:"user_code"`
	VerifyURL  string `json:"verify_url"`
	DeviceName string `json:"device_name"`
	ExpiresAt  int64  `json:"expires_at"`
	Interval   int    `json:"interval"`
}

type AuthManager struct {
	mu          sync.Mutex
	dataDir     string
	session     *AuthSession
	creditCache *AICreditInfo
	pending     *PendingDeviceAuth
}

func NewAuthManager(dataDir string) *AuthManager {
	am := &AuthManager{dataDir: dataDir}
	am.loadFromDisk()
	return am
}

func (am *AuthManager) authFilePath() string {
	return filepath.Join(am.dataDir, "auth.json")
}

func (am *AuthManager) loadFromDisk() {
	b, err := os.ReadFile(am.authFilePath())
	if err != nil {
		return
	}
	var sess AuthSession
	if err := json.Unmarshal(b, &sess); err != nil {
		return
	}
	if strings.TrimSpace(sess.Token) == "" || strings.TrimSpace(sess.User.Email) == "" {
		return
	}
	am.session = &sess
	log.Printf("[Auth] Restored persisted session for %s", sess.User.Email)
}

func (am *AuthManager) GetSession() *AuthSession {
	am.mu.Lock()
	defer am.mu.Unlock()
	if am.session == nil {
		return nil
	}
	cp := *am.session
	return &cp
}

func (am *AuthManager) GetCachedCredit() *AICreditInfo {
	am.mu.Lock()
	defer am.mu.Unlock()
	if am.creditCache == nil {
		return nil
	}
	cp := *am.creditCache
	return &cp
}

func (am *AuthManager) SaveSession(token string, user AuthUser) error {
	am.mu.Lock()
	defer am.mu.Unlock()
	sess := AuthSession{
		Token:      strings.TrimSpace(token),
		User:       user,
		SignedInAt: time.Now().Unix(),
	}
	_ = os.MkdirAll(am.dataDir, 0755)
	b, err := json.MarshalIndent(sess, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(am.authFilePath(), b, 0600); err != nil {
		return err
	}
	am.session = &sess
	am.pending = nil
	am.creditCache = nil
	log.Printf("[Auth] Saved signed-in session for %s", user.Email)
	return nil
}

func (am *AuthManager) ClearSession() error {
	am.mu.Lock()
	defer am.mu.Unlock()
	am.session = nil
	am.creditCache = nil
	am.pending = nil
	err := os.Remove(am.authFilePath())
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	log.Printf("[Auth] Signed out and cleared persisted session")
	return nil
}

func (am *AuthManager) GetPending() *PendingDeviceAuth {
	am.mu.Lock()
	defer am.mu.Unlock()
	if am.pending == nil {
		return nil
	}
	cp := *am.pending
	return &cp
}

func (am *AuthManager) FetchAICredit(force bool) (*AICreditInfo, error) {
	sess := am.GetSession()
	if sess == nil || sess.Token == "" {
		return nil, nil
	}
	if !force {
		if cached := am.GetCachedCredit(); cached != nil && time.Now().Unix()-cached.CheckedAt < 30 {
			return cached, nil
		}
	}

	req, err := http.NewRequest(http.MethodGet, storeAPIBaseURL+"/api/ai/credit", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+sess.Token)
	req.Header.Set("User-Agent", kindleUserAgent)

	client := &http.Client{Timeout: 12 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return am.GetCachedCredit(), err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, fmt.Errorf("AUTH_EXPIRED")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return am.GetCachedCredit(), fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed AICreditInfo
	if err := json.Unmarshal(body, &parsed); err != nil {
		return am.GetCachedCredit(), err
	}
	parsed.CheckedAt = time.Now().Unix()

	am.mu.Lock()
	am.creditCache = &parsed
	am.mu.Unlock()
	return &parsed, nil
}

func (am *AuthManager) StartDeviceAuth(deviceName string) (*PendingDeviceAuth, error) {
	if strings.TrimSpace(deviceName) == "" {
		deviceName = "Kindle E-Reader"
	}
	payload, _ := json.Marshal(map[string]string{"device_name": deviceName})
	req, err := http.NewRequest(http.MethodPost, storeAPIBaseURL+"/api/auth/device/start", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", kindleUserAgent)

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("Wi-Fi connection failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Server error (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var raw struct {
		DeviceCode string `json:"device_code"`
		UserCode   string `json:"user_code"`
		VerifyURL  string `json:"verify_url"`
		DeviceName string `json:"device_name"`
		ExpiresIn  int    `json:"expires_in"`
		Interval   int    `json:"interval"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	if raw.DeviceCode == "" || raw.UserCode == "" {
		return nil, fmt.Errorf("invalid device pairing response from server")
	}
	if raw.Interval <= 0 {
		raw.Interval = 3
	}
	if raw.ExpiresIn <= 0 {
		raw.ExpiresIn = 600
	}

	p := &PendingDeviceAuth{
		DeviceCode: raw.DeviceCode,
		UserCode:   raw.UserCode,
		VerifyURL:  raw.VerifyURL,
		DeviceName: raw.DeviceName,
		ExpiresAt:  time.Now().Unix() + int64(raw.ExpiresIn),
		Interval:   raw.Interval,
	}
	am.mu.Lock()
	am.pending = p
	am.mu.Unlock()
	cp := *p
	return &cp, nil
}

func (am *AuthManager) PollDeviceAuth() (string, *AuthUser, *AICreditInfo, error) {
	p := am.GetPending()
	if p == nil || p.DeviceCode == "" {
		return "expired", nil, nil, nil
	}
	if time.Now().Unix() > p.ExpiresAt {
		am.mu.Lock()
		am.pending = nil
		am.mu.Unlock()
		return "expired", nil, nil, nil
	}

	payload, _ := json.Marshal(map[string]string{"device_code": p.DeviceCode})
	req, err := http.NewRequest(http.MethodPost, storeAPIBaseURL+"/api/auth/device/poll", bytes.NewReader(payload))
	if err != nil {
		return "error", nil, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", kindleUserAgent)

	client := &http.Client{Timeout: 12 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "pending", nil, nil, nil // transient Wi-Fi blip; keep polling
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	var parsed struct {
		Status string   `json:"status"`
		Token  string   `json:"token"`
		User   AuthUser `json:"user"`
		Error  string   `json:"error"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "pending", nil, nil, nil
	}

	if parsed.Status == "approved" && parsed.Token != "" && parsed.User.Email != "" {
		if err := am.SaveSession(parsed.Token, parsed.User); err != nil {
			return "error", nil, nil, err
		}
		credit, _ := am.FetchAICredit(true)
		u := parsed.User
		return "approved", &u, credit, nil
	}
	if parsed.Status == "expired" || parsed.Status == "invalid" {
		am.mu.Lock()
		am.pending = nil
		am.mu.Unlock()
		return "expired", nil, nil, nil
	}
	return "pending", nil, nil, nil
}

func (am *AuthManager) LoginWithEmail(email, password string) (*AuthUser, *AICreditInfo, error) {
	payload, _ := json.Marshal(map[string]string{
		"email":    strings.TrimSpace(email),
		"password": password,
	})
	req, err := http.NewRequest(http.MethodPost, storeAPIBaseURL+"/api/auth/login", bytes.NewReader(payload))
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", kindleUserAgent)

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("Wi-Fi connection failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	var parsed struct {
		Token string   `json:"token"`
		User  AuthUser `json:"user"`
		Error string   `json:"error"`
	}
	_ = json.Unmarshal(body, &parsed)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || parsed.Token == "" {
		msg := parsed.Error
		if msg == "" {
			msg = fmt.Sprintf("Sign-in failed (HTTP %d)", resp.StatusCode)
		}
		return nil, nil, fmt.Errorf("%s", msg)
	}

	if err := am.SaveSession(parsed.Token, parsed.User); err != nil {
		return nil, nil, err
	}
	credit, _ := am.FetchAICredit(true)
	u := parsed.User
	return &u, credit, nil
}

// --- HTTP Handlers ---

func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	sess := s.auth.GetSession()
	cfg := loadAIConfig(s.dataDir)
	refresh := r.URL.Query().Get("refresh") == "1"

	var credit *AICreditInfo
	var creditErr string
	if sess != nil {
		var err error
		credit, err = s.auth.FetchAICredit(refresh)
		if err != nil {
			if err.Error() == "AUTH_EXPIRED" {
				_ = s.auth.ClearSession()
				sess = nil
				credit = nil
			} else {
				creditErr = err.Error()
			}
		}
	}

	aiSource := "none"
	if cfg.FromUserSetting && cfg.APIKey != "" {
		aiSource = "byok"
	} else if sess != nil {
		aiSource = "account"
	} else if cfg.APIKey != "" {
		aiSource = "byok"
	}

	var userObj any = nil
	if sess != nil {
		userObj = sess.User
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated":  sess != nil,
		"user":           userObj,
		"aiCredit":       credit,
		"creditError":    creditErr,
		"byokConfigured": cfg.APIKey != "",
		"byokMasked":     maskAPIKey(cfg.APIKey),
		"aiSource":       aiSource,
		"hasAiAccess":    aiSource != "none",
	})
}

func (s *Server) handleAuthDeviceStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	deviceName := "Kindle E-Reader"
	if host, err := os.Hostname(); err == nil && strings.TrimSpace(host) != "" && host != "localhost" {
		deviceName = "Kindle (" + strings.TrimSpace(host) + ")"
	}
	pending, err := s.auth.StartDeviceAuth(deviceName)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"user_code":  pending.UserCode,
		"verify_url": pending.VerifyURL,
		"qr_url":     fmt.Sprintf("/api/auth/qr.png?code=%s&t=%d", pending.UserCode, time.Now().UnixNano()),
		"expires_in": int(pending.ExpiresAt - time.Now().Unix()),
		"interval":   pending.Interval,
	})
}

func (s *Server) handleAuthDevicePoll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	status, user, credit, err := s.auth.PollDeviceAuth()
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "status": "error", "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"status":   status,
		"user":     user,
		"aiCredit": credit,
	})
}

func (s *Server) handleAuthQRImage(w http.ResponseWriter, r *http.Request) {
	targetURL := strings.TrimSpace(r.URL.Query().Get("url"))
	if targetURL == "" {
		if p := s.auth.GetPending(); p != nil && p.VerifyURL != "" {
			targetURL = p.VerifyURL
		}
	}
	if targetURL == "" {
		targetURL = "https://reader.bilingualedition.com/link"
	}
	pngBytes, err := qrcode.Encode(targetURL, qrcode.Medium, 360)
	if err != nil {
		http.Error(w, "QR generation failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pngBytes)
}

func (s *Server) handleAuthLoginEmail(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Invalid request"})
		return
	}
	user, credit, err := s.auth.LoginWithEmail(req.Email, req.Password)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"user":     user,
		"aiCredit": credit,
	})
}

func (s *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	_ = s.auth.ClearSession()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
