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
	"time"
)

type AIConfig struct {
	APIKey string
	Model  string
}

// loadAIConfig reads OPENROUTER_API_KEY and OPENROUTER_MODEL from environment variables
// or a local .env file (checked in dataDir/.env, ./.env, and ../.env — never committed to git).
func loadAIConfig(dataDir string) AIConfig {
	cfg := AIConfig{
		APIKey: strings.TrimSpace(os.Getenv("OPENROUTER_API_KEY")),
		Model:  strings.TrimSpace(os.Getenv("OPENROUTER_MODEL")),
	}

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
	log.Printf("[AI] OpenRouter configured=%v model=%s", cfg.APIKey != "", cfg.Model)
	return cfg
}

func (s *Server) callOpenRouter(systemPrompt, userPrompt string, maxTokens int) (string, error) {
	cfg := loadAIConfig(s.dataDir)
	if cfg.APIKey == "" {
		return "", fmt.Errorf("OpenRouter API key not configured (.env missing)")
	}
	if maxTokens <= 0 {
		maxTokens = 350
	}

	payload := map[string]any{
		"model": cfg.Model,
		"messages": []map[string]string{
			{"role": "system", "content": systemPrompt},
			{"role": "user", "content": userPrompt},
		},
		"max_tokens":  maxTokens,
		"temperature": 0.2,
	}
	bodyBytes, _ := json.Marshal(payload)

	req, err := http.NewRequest(http.MethodPost, "https://openrouter.ai/api/v1/chat/completions", bytes.NewReader(bodyBytes))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("HTTP-Referer", "https://bilingualedition.com")
	req.Header.Set("X-Title", "Bilingual Edition Reader (Kindle)")

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("network/Wi-Fi error calling OpenRouter: %w", err)
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("OpenRouter HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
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
	return strings.TrimSpace(parsed.Choices[0].Message.Content), nil
}

func (s *Server) handleAIStatus(w http.ResponseWriter, r *http.Request) {
	cfg := loadAIConfig(s.dataDir)
	writeJSON(w, http.StatusOK, map[string]any{
		"configured": cfg.APIKey != "",
		"model":      cfg.Model,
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
