package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"log"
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

type GstCapabilities struct {
	Inspected bool
	Elements  map[string]bool
	Sink      string
}

func inspectGstCapabilities() GstCapabilities {
	caps := GstCapabilities{
		Elements: make(map[string]bool),
	}
	inspectBin, err := exec.LookPath("gst-inspect-1.0")
	if err != nil {
		return caps
	}
	out, err := exec.Command(inspectBin).CombinedOutput()
	if err != nil && len(out) == 0 {
		return caps
	}
	caps.Inspected = true
	for _, line := range strings.Split(string(out), "\n") {
		// Format: "pluginname:  elementname: Description"
		parts := strings.Split(line, ":")
		if len(parts) >= 2 {
			elem := strings.TrimSpace(parts[1])
			if elem != "" {
				caps.Elements[elem] = true
			}
		}
	}
	// Prefer Kindle's native mixersink (routes to audiomgrd -> Bluetooth A2DP)
	for _, sink := range []string{"mixersink", "alsasink", "pulsesink", "autoaudiosink"} {
		if caps.Elements[sink] {
			caps.Sink = sink
			break
		}
	}
	log.Printf("[AUDIO] GStreamer 1.0 inspected: %d elements, chosen sink=%q (playbin=%v, decodebin=%v, qtdemux=%v, aacparse=%v, mpegaudioparse=%v)",
		len(caps.Elements), caps.Sink, caps.Elements["playbin"], caps.Elements["decodebin"],
		caps.Elements["qtdemux"], caps.Elements["aacparse"], caps.Elements["mpegaudioparse"])
	return caps
}

func buildGstPipelineArgs(localPath string, caps GstCapabilities) []string {
	ext := strings.ToLower(filepath.Ext(localPath))
	sink := caps.Sink
	if sink == "" {
		sink = "autoaudiosink"
	}

	// Build tail converter -> sink
	var tail []string
	if caps.Elements["audioconvert"] {
		tail = append(tail, "!", "audioconvert")
	}
	if caps.Elements["audioresample"] {
		tail = append(tail, "!", "audioresample")
	}
	tail = append(tail, "!", sink)

	// 1. Explicit container/decoder pipelines if decodebin/playbin missing or stripped
	if (ext == ".m4a" || ext == ".m4b" || ext == ".mp4" || ext == ".aac") && caps.Elements["qtdemux"] {
		aacDec := ""
		for _, cand := range []string{"avdec_aac", "faad", "fdkaacdec", "voaacdec"} {
			if caps.Elements[cand] {
				aacDec = cand
				break
			}
		}
		if aacDec != "" {
			args := []string{"filesrc", "location=" + localPath, "!", "qtdemux"}
			if caps.Elements["aacparse"] {
				args = append(args, "!", "aacparse")
			}
			args = append(args, "!", aacDec)
			return append(args, tail...)
		}
	}

	if ext == ".mp3" {
		mp3Dec := ""
		for _, cand := range []string{"mpg123audiodec", "avdec_mp3", "mad", "flump3dec"} {
			if caps.Elements[cand] {
				mp3Dec = cand
				break
			}
		}
		if mp3Dec != "" {
			args := []string{"filesrc", "location=" + localPath}
			if caps.Elements["mpegaudioparse"] {
				args = append(args, "!", "mpegaudioparse")
			}
			args = append(args, "!", mp3Dec)
			return append(args, tail...)
		}
	}

	if ext == ".wav" && caps.Elements["wavparse"] {
		args := []string{"filesrc", "location=" + localPath, "!", "wavparse"}
		return append(args, tail...)
	}

	// 2. Generic decodebin -> sink
	if caps.Elements["decodebin"] {
		args := []string{"filesrc", "location=" + localPath, "!", "decodebin"}
		return append(args, tail...)
	}

	// 3. playbin with explicit audio-sink (mixersink / alsasink)
	if caps.Elements["playbin"] {
		return []string{"playbin", "uri=file://" + localPath, "audio-sink=" + sink}
	}

	// 4. Last-resort fallback
	return []string{"filesrc", "location=" + localPath, "!", "decodebin", "!", sink}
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

func runNativeAudioTest(tmpDir string, caps GstCapabilities) NativeAudioProbeResult {
	start := time.Now()
	res := NativeAudioProbeResult{Tried: []string{}}

	if runtime.GOOS == "windows" {
		res.Error = "Native Kindle GStreamer/ALSA test only runs on Kindle Linux."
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

	sink := caps.Sink
	if sink == "" {
		sink = "mixersink"
	}

	type candidate struct {
		name string
		bin  string
		args []string
	}
	candidates := []candidate{
		{
			name: "gst-audiotestsrc-" + sink,
			bin:  "gst-launch-1.0",
			args: []string{"audiotestsrc", "num-buffers=40", "!", "audioconvert", "!", "audioresample", "!", sink},
		},
		{
			name: "gst-wav-" + sink,
			bin:  "gst-launch-1.0",
			args: buildGstPipelineArgs(wavPath, caps),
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
		res.Tried = append(res.Tried, c.name+": "+path+" "+strings.Join(c.args, " "))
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
	res.Error = "Native audio playback failed on all pipelines (see output)."
	res.DurationMs = time.Since(start).Milliseconds()
	return res
}

type NativeAudioController struct {
	mu       sync.Mutex
	caps     GstCapabilities
	cmd      *exec.Cmd
	playing  bool
	source   string
	bookID   string
	trackID  string
	started  time.Time
	lastErr  string
	finished bool
}

func NewNativeAudioController() *NativeAudioController {
	return &NativeAudioController{
		caps: inspectGstCapabilities(),
	}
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
	if !n.caps.Inspected {
		n.caps = inspectGstCapabilities()
	}
	args := buildGstPipelineArgs(localPath, n.caps)
	log.Printf("[AUDIO] Executing: %s %s", gstBin, strings.Join(args, " "))

	var outBuf bytes.Buffer
	cmd := exec.Command(gstBin, args...)
	cmd.Stdout = &outBuf
	cmd.Stderr = &outBuf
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

	go func(c *exec.Cmd, buf *bytes.Buffer) {
		waitErr := c.Wait()
		output := strings.TrimSpace(buf.String())
		if output != "" {
			log.Printf("[AUDIO] gst-launch output: %s", output)
		}
		n.mu.Lock()
		defer n.mu.Unlock()
		if n.cmd == c {
			n.cmd = nil
			n.playing = false
			n.finished = true
			if waitErr != nil {
				detail := waitErr.Error()
				if output != "" {
					// Surface the most informative line to the Kindle UI
					lines := strings.Split(output, "\n")
					for _, ln := range lines {
						low := strings.ToLower(ln)
						if strings.Contains(low, "error") || strings.Contains(low, "no element") || strings.Contains(low, "could not") {
							detail = strings.TrimSpace(ln)
							break
						}
					}
					if len(detail) > 120 {
						detail = detail[:120] + "..."
					}
				}
				n.lastErr = detail
			}
		}
	}(cmd, &outBuf)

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
		"sink":     n.caps.Sink,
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
	res := runNativeAudioTest(s.tmpDir, s.audio.caps)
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
