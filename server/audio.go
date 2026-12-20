package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	mp3 "github.com/hajimehoshi/go-mp3"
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
		parts := strings.Split(line, ":")
		if len(parts) >= 2 {
			elem := strings.TrimSpace(parts[1])
			if elem != "" {
				caps.Elements[elem] = true
			}
		}
	}
	// Prefer Kindle's native mixersink (routes through audiomgrd -> Bluetooth A2DP)
	for _, sink := range []string{"mixersink", "alsasink", "pulsesink", "autoaudiosink"} {
		if caps.Elements[sink] {
			caps.Sink = sink
			break
		}
	}
	log.Printf("[AUDIO] GStreamer 1.0 inspected: %d elements, sink=%q, fdsrc=%v, rawaudioparse=%v",
		len(caps.Elements), caps.Sink, caps.Elements["fdsrc"], caps.Elements["rawaudioparse"])
	return caps
}

func buildRawPcmGstArgs(sampleRate, channels int, caps GstCapabilities) []string {
	sink := caps.Sink
	if sink == "" {
		sink = "mixersink"
	}
	if caps.Elements["rawaudioparse"] {
		args := []string{
			"fdsrc", "!",
			"rawaudioparse",
			"use-sink-caps=false",
			"format=pcm",
			"pcm-format=s16le",
			"sample-rate=" + strconv.Itoa(sampleRate),
			"num-channels=" + strconv.Itoa(channels),
		}
		if caps.Elements["audioconvert"] {
			args = append(args, "!", "audioconvert")
		}
		if caps.Elements["audioresample"] {
			args = append(args, "!", "audioresample")
		}
		return append(args, "!", sink)
	}
	// Fallback using capsfilter
	capsStr := fmt.Sprintf("audio/x-raw,format=S16LE,rate=%d,channels=%d,layout=interleaved", sampleRate, channels)
	args := []string{"fdsrc", "!", capsStr}
	if caps.Elements["audioconvert"] {
		args = append(args, "!", "audioconvert")
	}
	if caps.Elements["audioresample"] {
		args = append(args, "!", "audioresample")
	}
	return append(args, "!", sink)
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

	gstBin, err := exec.LookPath("gst-launch-1.0")
	if err != nil {
		res.Error = "gst-launch-1.0 not found"
		res.DurationMs = time.Since(start).Milliseconds()
		return res
	}

	// Pipe raw 440Hz PCM directly into fdsrc -> rawaudioparse -> mixersink (exact path used for MP3 playback!)
	wav := generateTestToneWAV(440.0, 1.2)
	pcm := wav[44:]
	args := buildRawPcmGstArgs(22050, 1, caps)
	cmdLine := gstBin + " " + strings.Join(args, " ")
	res.Tried = append(res.Tried, cmdLine)

	cmd := exec.Command(gstBin, args...)
	cmd.Stdin = bytes.NewReader(pcm)
	out, runErr := cmd.CombinedOutput()
	trimmed := strings.TrimSpace(string(out))
	res.Command = cmdLine
	res.Output = trimmed
	res.DurationMs = time.Since(start).Milliseconds()
	if runErr == nil {
		res.OK = true
		res.BackendUsed = "raw-pcm-" + caps.Sink
		return res
	}
	res.Error = runErr.Error()
	return res
}

// NativeAudioController decodes MP3/WAV in pure Go and streams raw S16LE PCM into Kindle's
// GStreamer 1.0 mixersink (which routes to audiomgrd -> Bluetooth A2DP headphones).
type NativeAudioController struct {
	bytesWritten atomic.Int64 // 8-byte aligned on 32-bit ARM!
	mu           sync.Mutex
	caps         GstCapabilities
	cmd          *exec.Cmd
	stopCh       chan struct{}
	playing      bool
	source       string
	bookID       string
	trackID      string
	startSec     float64
	sampleRate   int
	channels     int
	started      time.Time
	lastErr      string
	finished     bool
}

func NewNativeAudioController() *NativeAudioController {
	return &NativeAudioController{
		caps: inspectGstCapabilities(),
	}
}

func (n *NativeAudioController) Stop() {
	n.mu.Lock()
	if n.stopCh != nil {
		select {
		case <-n.stopCh:
		default:
			close(n.stopCh)
		}
		n.stopCh = nil
	}
	cmd := n.cmd
	n.cmd = nil
	n.playing = false
	n.finished = false
	n.mu.Unlock()

	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

func openPcmStream(localPath string, startSec float64) (io.ReadCloser, int, int, error) {
	ext := strings.ToLower(filepath.Ext(localPath))
	f, err := os.Open(localPath)
	if err != nil {
		return nil, 0, 0, err
	}

	if ext == ".mp3" {
		dec, err := mp3.NewDecoder(f)
		if err != nil {
			f.Close()
			return nil, 0, 0, fmt.Errorf("mp3 decode failed: %w", err)
		}
		sampleRate := dec.SampleRate()
		channels := 2 // hajimehoshi/go-mp3 always outputs 2-channel 16-bit LE PCM
		if startSec > 0 && sampleRate > 0 {
			byteOff := int64(startSec*float64(sampleRate)) * 4
			byteOff = (byteOff / 4) * 4
			if _, seekErr := dec.Seek(byteOff, io.SeekStart); seekErr != nil {
				log.Printf("[AUDIO] MP3 seek to %.2fs failed (starting at 0): %v", startSec, seekErr)
			}
		}
		return &combinedReadCloser{Reader: dec, Closer: f}, sampleRate, channels, nil
	}

	if ext == ".wav" {
		header := make([]byte, 44)
		if _, err := io.ReadFull(f, header); err != nil {
			f.Close()
			return nil, 0, 0, fmt.Errorf("invalid wav header: %w", err)
		}
		channels := int(binary.LittleEndian.Uint16(header[22:24]))
		sampleRate := int(binary.LittleEndian.Uint32(header[24:28]))
		if channels <= 0 {
			channels = 1
		}
		if sampleRate <= 0 {
			sampleRate = 22050
		}
		if startSec > 0 {
			frameBytes := int64(channels * 2)
			byteOff := int64(startSec*float64(sampleRate)) * frameBytes
			_, _ = f.Seek(44+byteOff, io.SeekStart)
		}
		return f, sampleRate, channels, nil
	}

	f.Close()
	return nil, 0, 0, fmt.Errorf("unsupported Kindle audio codec %q (supported: .mp3, .wav)", ext)
}

type combinedReadCloser struct {
	io.Reader
	io.Closer
}

func (n *NativeAudioController) PlayFile(localPath, bookID, trackID string, startSec float64) error {
	gstBin, err := exec.LookPath("gst-launch-1.0")
	if err != nil {
		return fmt.Errorf("gst-launch-1.0 not available on this OS")
	}

	n.Stop()

	pcmStream, sampleRate, channels, err := openPcmStream(localPath, startSec)
	if err != nil {
		return err
	}

	n.mu.Lock()
	if !n.caps.Inspected {
		n.caps = inspectGstCapabilities()
	}
	args := buildRawPcmGstArgs(sampleRate, channels, n.caps)
	log.Printf("[AUDIO] Pure-Go PCM (%dHz %dch start=%.1fs) -> %s %s",
		sampleRate, channels, startSec, gstBin, strings.Join(args, " "))

	var outBuf bytes.Buffer
	cmd := exec.Command(gstBin, args...)
	stdinPipe, pipeErr := cmd.StdinPipe()
	if pipeErr != nil {
		n.mu.Unlock()
		pcmStream.Close()
		return pipeErr
	}
	cmd.Stdout = &outBuf
	cmd.Stderr = &outBuf

	if err := cmd.Start(); err != nil {
		n.lastErr = err.Error()
		n.mu.Unlock()
		stdinPipe.Close()
		pcmStream.Close()
		return err
	}

	stopCh := make(chan struct{})
	n.cmd = cmd
	n.stopCh = stopCh
	n.playing = true
	n.finished = false
	n.lastErr = ""
	n.source = localPath
	n.bookID = bookID
	n.trackID = trackID
	n.startSec = startSec
	n.sampleRate = sampleRate
	n.channels = channels
	n.bytesWritten.Store(0)
	n.started = time.Now()
	n.mu.Unlock()

	// Pump decoded PCM into GStreamer stdin in background
	go func(c *exec.Cmd, r io.ReadCloser, w io.WriteCloser, stop chan struct{}, buf *bytes.Buffer) {
		defer r.Close()
		chunk := make([]byte, 16384)
		for {
			select {
			case <-stop:
				_ = w.Close()
				return
			default:
			}
			nr, rErr := r.Read(chunk)
			if nr > 0 {
				nw, wErr := w.Write(chunk[:nr])
				if nw > 0 {
					n.bytesWritten.Add(int64(nw))
				}
				if wErr != nil {
					break
				}
			}
			if rErr != nil {
				break
			}
		}
		_ = w.Close()

		waitErr := c.Wait()
		output := strings.TrimSpace(buf.String())
		if output != "" {
			log.Printf("[AUDIO] gst-launch finished (err=%v): %s", waitErr, output)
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
					for _, ln := range strings.Split(output, "\n") {
						low := strings.ToLower(ln)
						if strings.Contains(low, "error") || strings.Contains(low, "missing") || strings.Contains(low, "could not") {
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
	}(cmd, pcmStream, stdinPipe, stopCh, &outBuf)

	return nil
}

func (n *NativeAudioController) Status() map[string]any {
	n.mu.Lock()
	defer n.mu.Unlock()
	elapsed := n.startSec
	if n.playing {
		// Use wall clock anchored at startSec (accurate while GStreamer paces PCM sink)
		elapsed = n.startSec + time.Since(n.started).Seconds()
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
		BookID     string  `json:"bookId"`
		BundlePath string  `json:"bundlePath"`
		TrackID    string  `json:"trackId"`
		StartSec   float64 `json:"startSec"`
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
	if err := s.audio.PlayFile(localFile, req.BookID, req.TrackID, req.StartSec); err != nil {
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
