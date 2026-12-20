package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type AIConfig struct {
	APIKey          string
	FromUserSetting bool
	Model           string
}

// loadAIConfig reads OpenRouter settings from user settings.json (BYOK key saved in UI),
// environment variables, or a local .env file (checked in dataDir/.env, ./.env, ../.env).
func loadAIConfig(dataDir string) AIConfig {
	cfg := AIConfig{}

	// 1. Check user-entered BYOK key in persistent dataDir/settings.json
	if b, err := os.ReadFile(filepath.Join(dataDir, "settings.json")); err == nil {
		var saved struct {
			OpenRouterAPIKey string `json:"openRouterApiKey"`
			OpenRouterModel  string `json:"openRouterModel"`
		}
		if json.Unmarshal(b, &saved) == nil {
			if k := strings.TrimSpace(saved.OpenRouterAPIKey); k != "" {
				cfg.APIKey = k
				cfg.FromUserSetting = true
			}
			if m := strings.TrimSpace(saved.OpenRouterModel); m != "" {
				cfg.Model = m
			}
		}
	}

	// 2. Fallback to environment variables
	if cfg.APIKey == "" {
		cfg.APIKey = strings.TrimSpace(os.Getenv("OPENROUTER_API_KEY"))
	}
	if cfg.Model == "" {
		cfg.Model = strings.TrimSpace(os.Getenv("OPENROUTER_MODEL"))
	}

	// 3. Fallback to optional local .env file
	candidates := []string{
		filepath.Join(dataDir, ".env"),
		".env",
		filepath.Join("..", ".env"),
	}
	for _, p := range candidates {
		if cfg.APIKey != "" && cfg.Model != "" {
			break
		}
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(b), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			eq := strings.IndexByte(line, '=')
			if eq <= 0 {
				continue
			}
			k := strings.TrimSpace(line[:eq])
			v := strings.Trim(strings.TrimSpace(line[eq+1:]), `"'`)
			if k == "OPENROUTER_API_KEY" && cfg.APIKey == "" {
				cfg.APIKey = v
			} else if k == "OPENROUTER_MODEL" && cfg.Model == "" {
				cfg.Model = v
			}
		}
	}

	if cfg.Model == "" {
		cfg.Model = "google/gemini-2.5-flash-lite"
	}
	return cfg
}

func maskAPIKey(key string) string {
	k := strings.TrimSpace(key)
	if len(k) == 0 {
		return ""
	}
	if len(k) <= 10 {
		return "••••"
	}
	return k[:6] + "..." + k[len(k)-4:]
}

func (s *Server) callOpenRouterMessages(messages []map[string]string, maxTokens int) (string, error) {
	cfg := loadAIConfig(s.dataDir)
	var sess *AuthSession
	if s.auth != nil {
		sess = s.auth.GetSession()
	}

	if maxTokens <= 0 {
		maxTokens = 350
	}

	payload := map[string]any{
		"model":       cfg.Model,
		"messages":    messages,
		"max_tokens":  maxTokens,
		"temperature": 0.2,
	}
	bodyBytes, _ := json.Marshal(payload)

	var endpoint string
	var authHeader string
	usingAccount := false

	// Matches bilingual-reader AiCreditService.js:
	// User-pasted BYOK key -> direct OpenRouter (0% markup);
	// Else signed-in Bilingual Edition account -> managed AI Credit proxy;
	// Else optional .env key fallback;
	// Else prompt user to sign in or enter a BYOK key.
	if cfg.FromUserSetting && cfg.APIKey != "" {
		endpoint = "https://openrouter.ai/api/v1/chat/completions"
		authHeader = "Bearer " + cfg.APIKey
	} else if sess != nil && sess.Token != "" {
		usingAccount = true
		endpoint = storeAPIBaseURL + "/api/ai/chat/completions"
		authHeader = "Bearer " + sess.Token
	} else if cfg.APIKey != "" {
		endpoint = "https://openrouter.ai/api/v1/chat/completions"
		authHeader = "Bearer " + cfg.APIKey
	} else {
		return "", fmt.Errorf("AUTH_REQUIRED: Sign in with your phone (QR code) to use your Bilingual Edition AI credits, or paste your own OpenRouter API key in Settings.")
	}

	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", authHeader)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", kindleUserAgent)
	req.Header.Set("HTTP-Referer", "https://bilingualedition.com")
	req.Header.Set("X-Title", "Bilingual Edition Reader (Kindle)")

	client := &http.Client{Timeout: 25 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("network/Wi-Fi error calling AI service: %w", err)
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if resp.StatusCode == http.StatusPaymentRequired {
		if usingAccount && s.auth != nil {
			go func() { _, _ = s.auth.FetchAICredit(true) }()
		}
		return "", fmt.Errorf("AI_CREDIT_EXHAUSTED: Your AI Credit balance is $0.00. Top up on your phone at reader.bilingualedition.com")
	}
	if resp.StatusCode == http.StatusUnauthorized && usingAccount {
		return "", fmt.Errorf("AUTH_REQUIRED: Your session expired. Please sign in again via QR code")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("AI HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return "", err
	}
	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("empty AI response")
	}

	if usingAccount && s.auth != nil {
		go func() { _, _ = s.auth.FetchAICredit(true) }()
	}
	return strings.TrimSpace(parsed.Choices[0].Message.Content), nil
}

func (s *Server) callOpenRouter(systemPrompt, userPrompt string, maxTokens int) (string, error) {
	return s.callOpenRouterMessages([]map[string]string{
		{"role": "system", "content": systemPrompt},
		{"role": "user", "content": userPrompt},
	}, maxTokens)
}

func (s *Server) handleAIStatus(w http.ResponseWriter, r *http.Request) {
	cfg := loadAIConfig(s.dataDir)
	authenticated := s.auth != nil && s.auth.GetSession() != nil
	source := "none"
	if authenticated {
		source = "account"
	} else if cfg.APIKey != "" {
		source = "byok"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"configured":    source != "none",
		"authenticated": authenticated,
		"source":        source,
		"model":         cfg.Model,
	})
}

func (s *Server) handleAIExplain(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Word        string `json:"word"`
		Lemma       string `json:"lemma"`
		Sentence    string `json:"sentence"`
		Translation string `json:"translation"`
		SrcLang     string `json:"srcLang"`
		TgtLang     string `json:"tgtLang"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if strings.TrimSpace(req.Word) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "missing word"})
		return
	}
	srcL := req.SrcLang
	if srcL == "" {
		srcL = "source language"
	}
	tgtL := req.TgtLang
	if tgtL == "" {
		tgtL = "English"
	}

	sysPrompt := "You are a concise literary language tutor for an E-Ink bilingual book reader. Use plain text with short bullet points (no markdown tables or long essays)."
	userPrompt := fmt.Sprintf(
		"Analyze the word %q (lemma: %q) in %s, explaining in %s.\nSentence: %q\nTranslation: %q\n\nProvide:\n1) Contextual meaning in this exact sentence (1 short line)\n2) Dictionary base form / root & grammar role (tense, case, gender, prefix/suffix)\n3) One short alternative example sentence.",
		req.Word, req.Lemma, srcL, tgtL, req.Sentence, req.Translation,
	)

	answer, err := s.callOpenRouter(sysPrompt, userPrompt, 320)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "analysis": answer})
}

func (s *Server) handleAITranslate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Sentence string `json:"sentence"`
		Word     string `json:"word"`
		SrcLang  string `json:"srcLang"`
		TgtLang  string `json:"tgtLang"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	tgtL := req.TgtLang
	if tgtL == "" {
		tgtL = "English"
	}

	sysPrompt := "You are a precise literal translator for language learners. Return ONLY the concise literal translation in plain text."
	userPrompt := fmt.Sprintf("Give a faithful, clear literal translation into %s of this sentence (%s): %q", tgtL, req.SrcLang, req.Sentence)
	if req.Word != "" {
		userPrompt += fmt.Sprintf("\nPay special attention to translating the word %q accurately.", req.Word)
	}

	answer, err := s.callOpenRouter(sysPrompt, userPrompt, 240)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "translation": answer})
}

func (s *Server) handleAIForms(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Word     string `json:"word"`
		Lemma    string `json:"lemma"`
		Sentence string `json:"sentence"`
		SrcLang  string `json:"srcLang"`
		TgtLang  string `json:"tgtLang"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	srcL := req.SrcLang
	if srcL == "" {
		srcL = "source language"
	}
	tgtL := req.TgtLang
	if tgtL == "" {
		tgtL = "English"
	}
	cleanLemmas := splitLemmaCandidates(req.Lemma)
	lemmaStr := req.Lemma
	if len(cleanLemmas) > 0 {
		lemmaStr = strings.Join(cleanLemmas, ", ")
	}

	sysPrompt := "You are a concise morphology and inflection reference for an E-Ink language reader. Output clean plain text with short labeled lines (no markdown tables or code blocks)."
	userPrompt := fmt.Sprintf(
		"Show the key grammatical forms / inflections of %q (base lemma: %q) in %s with short %s glosses.\nContext sentence: %q\n\n- If a verb: list base/infinitive (or Arabic Form + root), past, present, imperative, participle, and key conjugated forms.\n- If a noun/adjective: list singular, plural, gender/definite forms, and common derived forms.\nKeep it compact and easy to scan on E-Ink.",
		req.Word, lemmaStr, srcL, tgtL, req.Sentence,
	)

	answer, err := s.callOpenRouter(sysPrompt, userPrompt, 420)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "forms": answer})
}

func (s *Server) handleAIFollowUp(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Word            string `json:"word"`
		Lemma           string `json:"lemma"`
		Sentence        string `json:"sentence"`
		Translation     string `json:"translation"`
		SrcLang         string `json:"srcLang"`
		TgtLang         string `json:"tgtLang"`
		InitialAnalysis string `json:"initialAnalysis"`
		History         []struct {
			Question string `json:"question"`
			Answer   string `json:"answer"`
		} `json:"history"`
		Question string `json:"question"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	q := strings.TrimSpace(req.Question)
	if q == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "empty question"})
		return
	}

	sysPrompt := fmt.Sprintf(
		"You are a concise, helpful literary language tutor for an E-Ink bilingual reader (%s -> %s). Answer the learner's follow-up question clearly in plain text (no markdown tables). Word: %q (lemma: %q). Sentence: %q. Translation: %q.",
		req.SrcLang, req.TgtLang, req.Word, req.Lemma, req.Sentence, req.Translation,
	)
	msgs := []map[string]string{
		{"role": "system", "content": sysPrompt},
	}
	if strings.TrimSpace(req.InitialAnalysis) != "" {
		msgs = append(msgs,
			map[string]string{"role": "user", "content": "Analyze this word in context."},
			map[string]string{"role": "assistant", "content": req.InitialAnalysis},
		)
	}
	for _, turn := range req.History {
		if strings.TrimSpace(turn.Question) != "" && strings.TrimSpace(turn.Answer) != "" {
			msgs = append(msgs,
				map[string]string{"role": "user", "content": turn.Question},
				map[string]string{"role": "assistant", "content": turn.Answer},
			)
		}
	}
	msgs = append(msgs, map[string]string{"role": "user", "content": q})

	answer, err := s.callOpenRouterMessages(msgs, 380)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "answer": answer})
}
