package jobs

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/url"
	"os/exec"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Manager struct {
	cfg       Config
	lifecycle sync.Mutex
	mu        sync.Mutex
	jobs      map[string]*job
}

type job struct {
	req    JobRequest
	cancel context.CancelFunc
	state  JobState
	done   chan struct{}
}

func NewManager(cfg Config) *Manager {
	if cfg.Mode == "" {
		cfg.Mode = ModePusher
	}
	return &Manager{cfg: cfg, jobs: make(map[string]*job)}
}

func (m *Manager) Start(req JobRequest) (JobState, error) {
	req.normalize()
	if req.ID == "" {
		return JobState{}, errors.New("id is required")
	}
	if req.InputURL == "" {
		return JobState{}, errors.New("inputUrl/sourceUrl is required")
	}
	if req.Output.Protocol == "" || req.Output.URL == "" {
		return JobState{}, errors.New("output protocol and url are required")
	}
	if err := validateNetworkURL(req.InputURL, map[string]bool{"rtsp": true, "rtmp": true, "rtmps": true, "srt": true, "rist": true, "http": true, "https": true}, true); err != nil {
		return JobState{}, fmt.Errorf("invalid input URL: %w", err)
	}
	protocol := strings.ToLower(req.Output.Protocol)
	if err := validateNetworkURL(req.Output.URL, map[string]bool{protocol: true, "rtmps": protocol == "rtmp"}, false); err != nil {
		return JobState{}, fmt.Errorf("invalid output URL: %w", err)
	}

	if _, err := m.buildArgs(req); err != nil {
		return JobState{}, err
	}
	m.lifecycle.Lock()
	defer m.lifecycle.Unlock()
	m.mu.Lock()
	existing := m.jobs[req.ID]
	if existing != nil && reflect.DeepEqual(existing.req, req) {
		state := copyState(existing.state)
		m.mu.Unlock()
		return state, nil
	}
	m.mu.Unlock()
	m.stop(req.ID)

	ctx, cancel := context.WithCancel(context.Background())
	j := &job{
		req:    req,
		cancel: cancel,
		done:   make(chan struct{}),
		state: JobState{
			ID:        req.ID,
			State:     "connecting",
			Stats:     map[string]any{},
			StartedAt: nowString(),
			UpdatedAt: nowString(),
		},
	}

	m.mu.Lock()
	m.jobs[req.ID] = j
	m.mu.Unlock()

	state := copyState(j.state)
	go m.run(ctx, j)
	return state, nil
}

func validateNetworkURL(raw string, allowed map[string]bool, allowPrivate bool) error {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !parsed.IsAbs() || parsed.Host == "" {
		return errors.New("a complete network URL is required")
	}
	if !allowed[strings.ToLower(parsed.Scheme)] {
		return fmt.Errorf("scheme %q is not allowed", parsed.Scheme)
	}
	host := strings.TrimSuffix(strings.ToLower(parsed.Hostname()), ".")
	if !allowPrivate && (host == "localhost" || strings.HasSuffix(host, ".localhost")) {
		return errors.New("local destination hosts are not allowed")
	}
	if !allowPrivate {
		addresses := []net.IP{}
		if ip := net.ParseIP(host); ip != nil {
			addresses = append(addresses, ip)
		} else {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			resolved, resolveErr := net.DefaultResolver.LookupIP(ctx, "ip", host)
			if resolveErr != nil || len(resolved) == 0 {
				return errors.New("destination host could not be resolved")
			}
			addresses = resolved
		}
		for _, ip := range addresses {
			if ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() ||
				ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() {
				return errors.New("private destination addresses are not allowed")
			}
		}
	}
	return nil
}

func (m *Manager) Get(id string) (JobState, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[id]
	if !ok {
		return JobState{}, false
	}
	return copyState(j.state), true
}

func (m *Manager) List() []JobState {
	m.mu.Lock()
	defer m.mu.Unlock()
	states := make([]JobState, 0, len(m.jobs))
	for _, current := range m.jobs {
		states = append(states, copyState(current.state))
	}
	return states
}

func (m *Manager) Stop(id string) (JobState, bool) {
	m.lifecycle.Lock()
	defer m.lifecycle.Unlock()
	return m.stop(id)
}

func (m *Manager) stop(id string) (JobState, bool) {
	m.mu.Lock()
	j, ok := m.jobs[id]
	if !ok {
		m.mu.Unlock()
		return JobState{}, false
	}
	j.cancel()
	j.state.State = "stopped"
	j.state.ConnectedAt = ""
	j.state.LastSeenAt = ""
	j.state.Stats = map[string]any{}
	j.state.UpdatedAt = nowString()
	state := copyState(j.state)
	delete(m.jobs, id)
	m.mu.Unlock()
	<-j.done
	return state, true
}

func copyState(state JobState) JobState {
	copy := state
	if state.Stats != nil {
		copy.Stats = make(map[string]any, len(state.Stats))
		for key, value := range state.Stats {
			copy.Stats[key] = value
		}
	}
	return copy
}

var diagnosticURL = regexp.MustCompile(`(?i)\b(?:rtsp|rtmps?|srt|rist|https?)://\S+`)

func redactDiagnostic(req JobRequest, line string) string {
	line = diagnosticURL.ReplaceAllString(line, "[stream URL redacted]")
	for _, secret := range []string{req.Output.Passphrase, req.Output.Secret, req.Output.StreamID} {
		if secret != "" {
			line = strings.ReplaceAll(line, secret, "[redacted]")
		}
	}
	if len(line) > 1000 {
		line = line[:1000]
	}
	return line
}

func (m *Manager) run(ctx context.Context, j *job) {
	defer close(j.done)
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		bin := m.binaryFor(j.req.Output.Protocol)
		args, err := m.buildArgs(j.req)
		if err != nil {
			m.update(j.req.ID, func(s *JobState) {
				s.State = "failed"
				s.LastError = err.Error()
			})
			return
		}

		bin, args = markedCommand(j.req, bin, args)
		cmd := exec.CommandContext(ctx, bin, args...)
		stderr, err := cmd.StderrPipe()
		if err != nil {
			if !m.markRetry(ctx, j, err) {
				return
			}
			continue
		}
		cmd.Stdout = nil

		m.update(j.req.ID, func(s *JobState) {
			s.State = "connecting"
			s.ConnectedAt = ""
			s.LastSeenAt = ""
			s.LastError = ""
			s.Stats = map[string]any{}
			s.Attempts++
			s.UpdatedAt = nowString()
		})
		log.Printf("starting job %s with configured %s worker", j.req.ID, strings.ToLower(j.req.Output.Protocol))

		if err := cmd.Start(); err != nil {
			if !m.markRetry(ctx, j, err) {
				return
			}
			continue
		}

		scanner := bufio.NewScanner(stderr)
		scanner.Buffer(make([]byte, 4096), 256*1024)
		for scanner.Scan() {
			m.consumeProgress(j.req.ID, scanner.Text())
		}
		if scanner.Err() != nil {
			_ = cmd.Process.Kill()
		}
		err = cmd.Wait()
		if ctx.Err() != nil {
			return
		}
		if scanner.Err() != nil {
			err = fmt.Errorf("read worker progress: %w", scanner.Err())
		}
		if err == nil {
			err = errors.New("live input/output ended (EOF)")
		}
		if !m.markRetry(ctx, j, err) {
			return
		}
	}
}

func (m *Manager) update(id string, fn func(*JobState)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if j, ok := m.jobs[id]; ok {
		fn(&j.state)
		j.state.UpdatedAt = nowString()
	}
}

func (m *Manager) consumeProgress(id string, line string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	parts := strings.SplitN(line, "=", 2)
	if len(parts) != 2 {
		if strings.Contains(strings.ToLower(line), "error") || strings.Contains(strings.ToLower(line), "failed") {
			m.mu.Lock()
			if current := m.jobs[id]; current != nil {
				current.state.LastError = redactDiagnostic(current.req, line)
				current.state.UpdatedAt = nowString()
			}
			m.mu.Unlock()
		}
		return
	}
	key, value := parts[0], parts[1]
	m.update(id, func(s *JobState) {
		if s.Stats == nil {
			s.Stats = map[string]any{}
		}
		s.Stats[key] = value
		if key == "bitrate" {
			s.Stats["currentKbps"] = bitrateToKbps(value)
		}
		if key == "bitrate" || key == "frame" || key == "total_size" || key == "out_time_ms" {
			if s.State != "running" || s.ConnectedAt == "" {
				s.ConnectedAt = nowString()
			}
			s.State = "running"
			s.LastSeenAt = nowString()
		}
	})
}

func (m *Manager) markRetry(ctx context.Context, j *job, err error) bool {
	m.update(j.req.ID, func(s *JobState) {
		s.State = "retrying"
		s.ConnectedAt = ""
		s.LastSeenAt = ""
		s.Stats = map[string]any{}
		if s.LastError == "" {
			s.LastError = redactDiagnostic(j.req, err.Error())
		}
	})
	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}

func (m *Manager) binaryFor(protocol string) string {
	switch strings.ToLower(protocol) {
	case "srt":
		if m.cfg.SRTBin != "" {
			return m.cfg.SRTBin
		}
	case "rist":
		if m.cfg.RISTBin != "" {
			return m.cfg.RISTBin
		}
	case "rtmp":
		if m.cfg.RTMPBin != "" {
			return m.cfg.RTMPBin
		}
	}
	return m.cfg.DefaultBin
}

func (m *Manager) buildArgs(req JobRequest) ([]string, error) {
	args := []string{"-hide_banner", "-nostdin", "-v", "info", "-nostats", "-progress", "pipe:2", "-rtsp_transport", "tcp", "-i", req.InputURL}
	if m.cfg.Mode == ModeTranscoder && req.Video.LogoOverlay.Enabled && req.Video.LogoOverlay.Path != "" && req.Video.Codec != "copy" {
		args = append(args, "-i", req.Video.LogoOverlay.Path)
	}
	if m.cfg.Mode == ModePusher {
		args = append(args, "-c:v", "copy", "-c:a", "copy")
	} else {
		args = append(args, buildTranscodeArgs(req)...)
	}
	args = append(args, "-flags", "low_delay", "-flush_packets", "1")
	format, dest, err := outputTarget(req)
	if err != nil {
		return nil, err
	}
	if strings.EqualFold(req.Output.Protocol, "rtmp") {
		args = append(args, "-rtmp_buffer", "1000")
	}
	args = append(args, "-f", format, dest)
	return args, nil
}

func buildTranscodeArgs(req JobRequest) []string {
	videoCodec := valueOr(req.Video.Codec, "copy")
	audioCodec := valueOr(req.Audio.Codec, "copy")
	args := []string{"-c:v", videoCodec}
	if videoCodec != "copy" {
		if req.Video.Preset != "" {
			args = append(args, "-preset", req.Video.Preset)
		} else if videoCodec == "libx264" || videoCodec == "libx265" {
			args = append(args, "-preset", "medium")
		}
		if videoCodec == "libx264" || videoCodec == "libx265" {
			args = append(args, "-tune", "zerolatency")
		}
		if req.Video.Profile != "" && videoCodec == "libx264" {
			args = append(args, "-profile:v", req.Video.Profile)
		}
		if req.Video.Level != "" && videoCodec == "libx264" {
			args = append(args, "-level", req.Video.Level)
		}
		if req.Video.Bitrate != "" {
			args = append(args, "-b:v", req.Video.Bitrate)
		}
		if req.Video.Maxrate != "" {
			args = append(args, "-maxrate", req.Video.Maxrate)
		}
		if req.Video.FrameRate != "" && req.Video.FrameRate != "copy" {
			args = append(args, "-r", req.Video.FrameRate)
		}
		args = append(args, buildVideoFilters(req)...)
	}
	args = append(args, "-c:a", audioCodec)
	if audioCodec != "copy" {
		if req.Audio.Bitrate != "" {
			args = append(args, "-b:a", req.Audio.Bitrate)
		}
		if req.Audio.SampleRate != "" {
			args = append(args, "-ar", req.Audio.SampleRate)
		}
		if req.Audio.Channels != "" {
			args = append(args, "-ac", req.Audio.Channels)
		}
	}
	return args
}

func buildVideoFilters(req JobRequest) []string {
	filters := make([]string, 0, 2)
	if boolish(req.Video.Deinterlace) {
		filters = append(filters, "yadif")
	}
	if req.Video.Resolution != "" && req.Video.Resolution != "copy" {
		height := strings.TrimSuffix(req.Video.Resolution, "p")
		filters = append(filters, "scale=-2:"+height)
	}

	logo := req.Video.LogoOverlay
	if logo.Enabled && logo.Path != "" {
		size := logo.Size
		if size <= 0 {
			size = 140
		}
		opacity := logo.Opacity
		if opacity <= 0 || opacity > 1 {
			opacity = 1
		}
		base := "[0:v]"
		filterPrefix := ""
		if len(filters) > 0 {
			filterPrefix = fmt.Sprintf("[0:v]%s[base];", strings.Join(filters, ","))
			base = "[base]"
		}
		filter := fmt.Sprintf(
			"%s[1:v]format=rgba,colorchannelmixer=aa=%.3f,scale=%d:%d[logo];%s[logo]overlay=%d:%d[v]",
			filterPrefix,
			opacity,
			size,
			size,
			base,
			logo.X,
			logo.Y,
		)
		return []string{"-filter_complex", filter, "-map", "[v]", "-map", "0:a?"}
	}

	if len(filters) == 0 {
		return nil
	}
	return []string{"-vf", strings.Join(filters, ",")}
}

func outputTarget(req JobRequest) (string, string, error) {
	protocol := strings.ToLower(req.Output.Protocol)
	dest := req.Output.URL
	switch protocol {
	case "rtmp":
		return "flv", dest, nil
	case "srt":
		dest = addQuery(dest, "latency", "750")
		dest = addQuery(dest, "lossmaxttl", "25")
		dest = addQuery(dest, "oheadbw", "50")
		dest = addQuery(dest, "streamid", req.Output.StreamID)
		dest = addQuery(dest, "passphrase", req.Output.Passphrase)
		return "mpegts", dest, nil
	case "rist":
		dest = addQuery(dest, "buffer_size", "1500")
		dest = addQuery(dest, "rist_profile", "main")
		dest = addQuery(dest, "pkt_size", "1316")
		dest = addQuery(dest, "fifo_size", "16384")
		dest = addQuery(dest, "overrun_nonfatal", "1")
		dest = addQuery(dest, "loglevel", "debug")
		dest = addQuery(dest, "secret", req.Output.Secret)
		return "mpegts", dest, nil
	default:
		return "", "", fmt.Errorf("unsupported protocol %q", protocol)
	}
}

func addQuery(raw, key, value string) string {
	if value == "" || raw == "" {
		return raw
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	query := parsed.Query()
	if query.Get(key) == "" {
		query.Set(key, value)
	}
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

func valueOr(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func boolish(value any) bool {
	switch v := value.(type) {
	case bool:
		return v
	case string:
		return v == "true" || v == "1" || v == "on"
	default:
		return false
	}
}

func bitrateToKbps(value string) float64 {
	value = strings.TrimSpace(strings.ToLower(value))
	value = strings.TrimSuffix(value, "kbits/s")
	value = strings.TrimSpace(value)
	num, _ := strconv.ParseFloat(value, 64)
	return num
}

func (r *JobRequest) normalize() {
	if r.InputURL == "" {
		r.InputURL = r.SourceURL
	}
	if r.Output.Protocol == "" {
		r.Output.Protocol = r.Protocol
	}
	if r.Output.URL == "" {
		r.Output.URL = r.Destination
	}
	if r.Output.StreamID == "" {
		r.Output.StreamID = r.StreamID
	}
	if r.Output.Passphrase == "" {
		r.Output.Passphrase = r.Passphrase
	}
	if r.Output.Secret == "" {
		r.Output.Secret = r.Secret
	}
}
