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

// generateTestToneWAV builds a valid 16-bit mono 22050Hz PCM WAV sine wave in memory.
func generateTestToneWAV(freqHz float64, durationSec float64) []byte {
	const sampleRate = 22050
	const numChannels = 1
	const bitsPerSample = 16

	numSamples := int(float64(sampleRate) * durationSec)
	dataSize := numSamples * numChannels * (bitsPerSample / 8)
	buf := bytes.NewBuffer(make([]byte, 0, 44+dataSize))

	// RIFF header
	buf.WriteString("RIFF")
	_ = binary.Write(buf, binary.LittleEndian, uint32(36+dataSize))
	buf.WriteString("WAVE")

	// fmt subchunk
	buf.WriteString("fmt ")
	_ = binary.Write(buf, binary.LittleEndian, uint32(16))
	_ = binary.Write(buf, binary.LittleEndian, uint16(1)) // PCM
	_ = binary.Write(buf, binary.LittleEndian, uint16(numChannels))
	_ = binary.Write(buf, binary.LittleEndian, uint32(sampleRate))
	_ = binary.Write(buf, binary.LittleEndian, uint32(sampleRate*numChannels*(bitsPerSample/8)))
	_ = binary.Write(buf, binary.LittleEndian, uint16(numChannels*(bitsPerSample/8)))
	_ = binary.Write(buf, binary.LittleEndian, uint16(bitsPerSample))

	// data subchunk
	buf.WriteString("data")
	_ = binary.Write(buf, binary.LittleEndian, uint32(dataSize))

	// Gentle fade in/out to avoid headphone pop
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
			name: "gst-launch-0.10",
			bin:  "gst-launch-0.10",
			args: []string{"playbin2", "uri=file://" + wavPath},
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
		res.Error = "No native audio player binary (gst-launch-1.0 / gst-launch-0.10 / aplay) found in PATH."
	} else {
		res.Error = "Native audio playback failed on all available backends."
	}
	res.DurationMs = time.Since(start).Milliseconds()
	return res
}

// NativeAudioController manages a single background native audio playback process (Phase 4).
type NativeAudioController struct {
	mu      sync.Mutex
	cmd     *exec.Cmd
	playing bool
	source  string
	started time.Time
}

func (n *NativeAudioController) Stop() {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.cmd != nil && n.cmd.Process != nil {
		_ = n.cmd.Process.Kill()
		_, _ = n.cmd.Process.Wait()
	}
	n.cmd = nil
	n.playing = false
	n.source = ""
}

func (n *NativeAudioController) Status() map[string]any {
	n.mu.Lock()
	defer n.mu.Unlock()
	elapsed := 0.0
	if n.playing {
		elapsed = time.Since(n.started).Seconds()
	}
	return map[string]any{
		"playing": n.playing,
		"source":  n.source,
		"elapsed": elapsed,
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

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
