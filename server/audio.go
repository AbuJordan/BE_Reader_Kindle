package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

func generateTestToneWAV(freqHz float64, durationSec float64) []byte {
	const sampleRate = 22050
	const numChannels = 1
	const bitsPerSample = 16

	numSamples := int(float64(sampleRate) * durationSec)
	dataSize := numSamples * numChannels * (bitsPerSample / 8)
	buf := bytes.NewBuffer(make([]byte, 0, 44+dataSize))

	buf.WriteString("RIFF")
	_ = binary.Write(buf, binary.LittleEndian, uint32(36+dataSize))
	buf.WriteString("WAVE")

	buf.WriteString("fmt ")
	_ = binary.Write(buf, binary.LittleEndian, uint32(16))
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(buf, binary.LittleEndian, uint16(numChannels))
	_ = binary.Write(buf, binary.LittleEndian, uint32(sampleRate))
	_ = binary.Write(buf, binary.LittleEndian, uint32(sampleRate*numChannels*(bitsPerSample/8)))
	_ = binary.Write(buf, binary.LittleEndian, uint16(numChannels*(bitsPerSample/8)))
	_ = binary.Write(buf, binary.LittleEndian, uint16(bitsPerSample))

	buf.WriteString("data")
	_ = binary.Write(buf, binary.LittleEndian, uint32(dataSize))

	fadeSamples := sampleRate / 20
	for i := 0; i < numSamples; i++ {
		env := 0.35
		if i < fadeSamples {
			env *= float64(i) / float64(fadeSamples)
		} else if i > numSamples-fadeSamples {
			env *= float64(numSamples-i) / float64(fadeSamples)
		}
		sample := int16(math.Sin(2.0*math.Pi*freqHz*float64(i)/float64(sampleRate)) * 32767.0 * env)
		_ = binary.Write(buf, binary.LittleEndian, sample)
	}
	return buf.Bytes()
}

type NativeAudioProbeResult struct {
	OK          bool     `json:"ok"`
	BackendUsed string   `json:"backendUsed"`
	Command     string   `json:"command"`
	Output      string   `json:"output"`
	Error       string   `json:"error,omitempty"`
	Tried       []string `json:"tried"`
	DurationMs  int64    `json:"durationMs"`
}

func runNativeAudioTest(tmpDir string) NativeAudioProbeResult {
	start := time.Now()
	res := NativeAudioProbeResult{Tried: []string{}}

	if runtime.GOOS == "windows" {
		res.Error = "Native Kindle GStreamer/ALSA test only runs on Kindle Linux (use HTML5 <audio> on Windows)."
		res.DurationMs = time.Since(start).Milliseconds()
		return res
	}

	_ = os.MkdirAll(tmpDir, 0755)
	wavPath := filepath.Join(tmpDir, "be_probe_tone.wav")
	if err := os.WriteFile(wavPath, generateTestToneWAV(440.0, 1.2), 0644); err != nil {
		res.Error = "Failed to write test wav: " + err.Error()
		res.DurationMs = time.Since(start).Milliseconds()
		return res
	}

	type candidate struct {
		name string
		bin  string
		args []string
	}
	candidates := []candidate{
		{
			name: "gst-launch-1.0",
			bin:  "gst-launch-1.0",
			args: []string{"playbin", "uri=file://" + wavPath},
		},
		{
			name: "aplay",
			bin:  "aplay",
			args: []string{wavPath},
		},
	}

	var outputs []string
	for _, c := range candidates {
		path, err := exec.LookPath(c.bin)
		if err != nil {
			res.Tried = append(res.Tried, c.name+": not found")
			continue
		}
		res.Tried = append(res.Tried, c.name+": "+path)
		cmd := exec.Command(path, c.args...)
		out, runErr := cmd.CombinedOutput()
		trimmed := strings.TrimSpace(string(out))
		if runErr == nil {
			res.OK = true
			res.BackendUsed = c.name
			res.Command = path + " " + strings.Join(c.args, " ")
			res.Output = trimmed
			res.DurationMs = time.Since(start).Milliseconds()
			return res
		}
		outputs = append(outputs, fmt.Sprintf("[%s failed: %v] %s", c.name, runErr, trimmed))
	}

	res.Output = strings.Join(outputs, "\n")
	if res.Output == "" {
		res.Error = "No native audio player binary (gst-launch-1.0 / aplay) found in PATH."
	} else {
		res.Error = "Native audio playback failed (connect Bluetooth headphones in Kindle Settings first)."
	}
	res.DurationMs = time.Since(start).Milliseconds()
	return res
}

// NativeAudioController runs a single GStreamer 1.0 background playback process on Kindle Linux.
type NativeAudioController struct {
	mu       sync.Mutex
	cmd      *exec.Cmd
	playing  bool
	source   string
	bookID   string
	trackID  string
	started  time.Time
	lastErr  string
	finished bool
}

func (n *NativeAudioController) Stop() {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.cmd != nil && n.cmd.Process != nil {
		_ = n.cmd.Process.Kill()
	}
	n.cmd = nil
	n.playing = false
	n.finished = false
}

func (n *NativeAudioController) PlayFile(localPath, bookID, trackID string) error {
	gstBin, err := exec.LookPath("gst-launch-1.0")
	if err != nil {
		return fmt.Errorf("gst-launch-1.0 not available on this OS")
	}

	n.Stop()

	n.mu.Lock()
	cmd := exec.Command(gstBin, "playbin", "uri=file://"+localPath)
	if err := cmd.Start(); err != nil {
		n.lastErr = err.Error()
		n.mu.Unlock()
		return err
	}
	n.cmd = cmd
	n.playing = true
	n.finished = false
	n.lastErr = ""
	n.source = localPath
	n.bookID = bookID
	n.trackID = trackID
	n.started = time.Now()
	n.mu.Unlock()

	go func(c *exec.Cmd) {
		waitErr := c.Wait()
		n.mu.Lock()
		defer n.mu.Unlock()
		if n.cmd == c {
			n.cmd = nil
			n.playing = false
			n.finished = true
			if waitErr != nil {
				n.lastErr = waitErr.Error()
			}
		}
	}(cmd)

	return nil
}

func (n *NativeAudioController) Status() map[string]any {
	n.mu.Lock()
	defer n.mu.Unlock()
	elapsed := 0.0
	if n.playing {
		elapsed = time.Since(n.started).Seconds()
	}
	return map[string]any{
		"playing":  n.playing,
		"finished": n.finished,
		"bookId":   n.bookID,
		"trackId":  n.trackID,
		"elapsed":  elapsed,
		"error":    n.lastErr,
	}
}

func (s *Server) handleProbeToneWAV(w http.ResponseWriter, r *http.Request) {
	wav := generateTestToneWAV(440.0, 1.2)
	w.Header().Set("Content-Type", "audio/wav")
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, "be_probe_tone.wav", time.Now(), bytes.NewReader(wav))
}

func (s *Server) handleProbeAudioNative(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	res := runNativeAudioTest(s.tmpDir)
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleAudioStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.audio.Status())
}

func (s *Server) handleAudioPlay(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		BookID     string `json:"bookId"`
		BundlePath string `json:"bundlePath"`
		TrackID    string `json:"trackId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	book, ok := s.library.Get(req.BookID)
	if !ok {
		_, _ = s.library.Scan()
		book, ok = s.library.Get(req.BookID)
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "book not found"})
			return
		}
	}
	localFile, err := s.library.ExtractBundleFile(book, req.BundlePath)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if err := s.audio.PlayFile(localFile, req.BookID, req.TrackID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": s.audio.Status()})
}

func (s *Server) handleAudioStop(w http.ResponseWriter, r *http.Request) {
	s.audio.Stop()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
