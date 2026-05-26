package jobs

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Manager struct {
	ffmpeg string
	mu     sync.RWMutex
	jobs   map[string]*Job
}

type Job struct {
	request  JobRequest
	status   JobStatus
	cmd      *exec.Cmd
	cancel   context.CancelFunc
	done     chan struct{}
	stopping bool
	mu       sync.RWMutex
}

func NewManager(ffmpeg string) *Manager {
	return &Manager{ffmpeg: ffmpeg, jobs: map[string]*Job{}}
}

func (m *Manager) Start(req JobRequest) (JobStatus, error) {
	req.ID = strings.TrimSpace(req.ID)
	if req.ID == "" {
		return JobStatus{}, errors.New("job id is required")
	}
	if strings.TrimSpace(req.InputURL) == "" {
		return JobStatus{}, errors.New("inputUrl is required")
	}
	if strings.TrimSpace(req.Output.URL) == "" {
		return JobStatus{}, errors.New("output.url is required")
	}
	if !isSupportedProtocol(req.Output.Protocol) {
		return JobStatus{}, fmt.Errorf("unsupported output protocol %q", req.Output.Protocol)
	}

	_ = m.Stop(req.ID)

	now := time.Now().UTC()
	job := &Job{
		request: req,
		done:    make(chan struct{}),
		status: JobStatus{
			ID:             req.ID,
			ChannelID:      req.ChannelID,
			State:          "starting",
			InputURL:       req.InputURL,
			OutputProtocol: normalizeProtocol(req.Output.Protocol),
			OutputURL:      req.Output.URL,
			StartedAt:      &now,
			LastSeenAt:     &now,
			Metadata:       req.Metadata,
		},
	}

	m.mu.Lock()
	m.jobs[req.ID] = job
	m.mu.Unlock()

	go m.run(job)
	return job.Status(), nil
}

func (m *Manager) Stop(id string) error {
	m.mu.RLock()
	job := m.jobs[id]
	m.mu.RUnlock()
	if job == nil {
		return nil
	}
	job.stop("stopped")
	m.mu.Lock()
	if m.jobs[id] == job {
		delete(m.jobs, id)
	}
	m.mu.Unlock()
	return nil
}

func (m *Manager) Get(id string) (JobStatus, bool) {
	m.mu.RLock()
	job := m.jobs[id]
	m.mu.RUnlock()
	if job == nil {
		return JobStatus{}, false
	}
	return job.Status(), true
}

func (m *Manager) List() []JobStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]JobStatus, 0, len(m.jobs))
	for _, job := range m.jobs {
		out = append(out, job.Status())
	}
	return out
}

func (m *Manager) run(job *Job) {
	defer close(job.done)

	req := job.request
	args := buildFFmpegArgs(req)
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, m.ffmpeg, args...)
	stderr, err := cmd.StderrPipe()
	if err != nil {
		job.fail(err)
		return
	}
	cmd.Stdout = nil
	job.mu.Lock()
	job.cancel = cancel
	job.cmd = cmd
	if job.stopping {
		job.mu.Unlock()
		cancel()
		return
	}
	job.mu.Unlock()

	log.Printf("starting job %s: %s %s", req.ID, m.ffmpeg, strings.Join(args, " "))
	if err := cmd.Start(); err != nil {
		job.fail(err)
		return
	}
	job.setState("running")

	go scanProgress(stderr, func(stats ProgressStats) {
		job.updateStats(stats)
	})

	err = cmd.Wait()
	if ctx.Err() == context.Canceled {
		return
	}
	exitCode := exitCode(err)
	job.mu.Lock()
	now := time.Now().UTC()
	job.status.StoppedAt = &now
	job.status.LastSeenAt = &now
	job.status.ExitCode = &exitCode
	if err != nil {
		job.status.State = "error"
		job.status.LastError = err.Error()
	} else {
		job.status.State = "complete"
	}
	job.mu.Unlock()
}

func (j *Job) Status() JobStatus {
	j.mu.RLock()
	defer j.mu.RUnlock()
	return j.status
}

func (j *Job) setState(state string) {
	j.mu.Lock()
	now := time.Now().UTC()
	j.status.State = state
	j.status.LastSeenAt = &now
	j.mu.Unlock()
}

func (j *Job) updateStats(stats ProgressStats) {
	j.mu.Lock()
	now := time.Now().UTC()
	j.status.LastSeenAt = &now
	j.status.Stats = stats
	j.mu.Unlock()
}

func (j *Job) fail(err error) {
	j.mu.Lock()
	now := time.Now().UTC()
	j.status.State = "error"
	j.status.LastError = err.Error()
	j.status.StoppedAt = &now
	j.status.LastSeenAt = &now
	j.mu.Unlock()
}

func (j *Job) stop(state string) {
	j.mu.Lock()
	j.stopping = true
	cancel := j.cancel
	cmd := j.cmd
	now := time.Now().UTC()
	j.status.State = state
	j.status.StoppedAt = &now
	j.status.LastSeenAt = &now
	j.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Signal(syscall.SIGTERM)
		select {
		case <-j.done:
			return
		case <-time.After(5 * time.Second):
			if cmd.ProcessState == nil || !cmd.ProcessState.Exited() {
				_ = cmd.Process.Kill()
			}
		}
	}

	select {
	case <-j.done:
	case <-time.After(5 * time.Second):
	}
}

func buildFFmpegArgs(req JobRequest) []string {
	args := []string{"-hide_banner", "-v", "info", "-stats", "-progress", "pipe:2"}
	if strings.HasPrefix(strings.ToLower(req.InputURL), "rtsp://") {
		args = append(args, "-rtsp_transport", "tcp")
	}
	args = append(args, "-i", req.InputURL)
	if req.Video.LogoOverlay.Enabled && strings.TrimSpace(req.Video.LogoOverlay.Path) != "" {
		args = append(args, "-i", req.Video.LogoOverlay.Path)
	}
	args = append(args, videoArgs(req.Video)...)
	args = append(args, audioArgs(req.Audio)...)
	args = append(args, outputArgs(req)...)
	return args
}

func videoArgs(v VideoConfig) []string {
	codec := defaultString(v.Codec, "copy")
	args := []string{"-c:v", codec}
	if codec == "copy" {
		return args
	}

	if v.Preset != "" {
		args = append(args, "-preset", v.Preset)
	} else if codec == "libx264" || codec == "libx265" {
		args = append(args, "-preset", "medium")
	}
	if codec == "libx264" {
		args = append(args, "-tune", "zerolatency")
		if v.Profile != "" {
			args = append(args, "-profile:v", v.Profile)
		} else {
			args = append(args, "-profile:v", "high")
		}
		if v.Level != "" {
			args = append(args, "-level", v.Level)
		}
	} else if codec == "libx265" {
		args = append(args, "-tune", "zerolatency")
	}

	mode := strings.ToLower(defaultString(v.BitrateMode, "cbr"))
	if mode != "copy" && v.Bitrate != "" {
		args = append(args, "-b:v", v.Bitrate)
		if mode == "cbr" {
			args = append(args, "-maxrate", defaultString(v.Maxrate, v.Bitrate))
			if v.Bufsize != "" {
				args = append(args, "-bufsize", v.Bufsize)
			}
		} else if mode == "vbr" && v.Maxrate != "" {
			args = append(args, "-maxrate", v.Maxrate)
		}
	}

	filters := videoFilters(v)
	if v.LogoOverlay.Enabled && strings.TrimSpace(v.LogoOverlay.Path) != "" {
		args = append(args, overlayFilterArgs(v, filters)...)
	} else if len(filters) > 0 {
		args = append(args, "-vf", strings.Join(filters, ","))
	}

	if v.AspectRatio != "" && v.AspectRatio != "copy" {
		args = append(args, "-aspect", strings.ReplaceAll(v.AspectRatio, ":", "/"))
	}
	if v.FrameRate != "" && v.FrameRate != "copy" {
		args = append(args, "-r", v.FrameRate)
	}
	if v.KeyframeInterval != "" && v.KeyframeInterval != "copy" {
		if seconds, err := strconv.Atoi(v.KeyframeInterval); err == nil && seconds > 0 {
			args = append(args, "-g", strconv.Itoa(seconds*frameRateBase(v.FrameRate)))
		}
	}
	return args
}

func videoFilters(v VideoConfig) []string {
	var filters []string
	switch strings.ToLower(v.Deinterlace) {
	case "yadif":
		filters = append(filters, "yadif")
	case "yadif2x":
		filters = append(filters, "yadif=mode=send_field")
	case "bwdif":
		filters = append(filters, "bwdif")
	}

	if v.Resolution != "" && v.Resolution != "copy" {
		scale := ""
		if strings.Contains(v.Resolution, "x") {
			scale = "scale=" + v.Resolution
		} else {
			height := strings.TrimSuffix(v.Resolution, "p")
			scale = "scale=-2:" + height
		}
		if filter := strings.TrimSpace(v.ScaleFilter); filter != "" && filter != "copy" {
			scale += ":flags=" + filter
		}
		filters = append(filters, scale)
	}

	return filters
}

func overlayFilterArgs(v VideoConfig, filters []string) []string {
	overlay := v.LogoOverlay
	size := overlay.Size
	if size <= 0 {
		size = 140
	}
	x := overlay.X
	y := overlay.Y
	if overlay.Position == "top-right" && x == 0 {
		x = 1640
	}
	if overlay.Position != "top-right" && x == 0 {
		x = 140
	}
	if y == 0 {
		y = 140
	}
	opacity := overlay.Opacity
	if opacity < 0 {
		opacity = 0
	}
	if opacity > 1 {
		opacity = 1
	}

	baseFilter := "null"
	if len(filters) > 0 {
		baseFilter = strings.Join(filters, ",")
	}
	graph := fmt.Sprintf(
		"[0:v]%s[base];[1:v]scale=%d:%d,format=rgba,colorchannelmixer=aa=%.3f[logo];[base][logo]overlay=%d:%d:format=auto[vout]",
		baseFilter,
		size,
		size,
		opacity,
		x,
		y,
	)
	return []string{"-filter_complex", graph, "-map", "[vout]", "-map", "0:a?"}
}

func frameRateBase(frameRate string) int {
	if frameRate == "" || frameRate == "copy" {
		return 25
	}
	rate, err := strconv.ParseFloat(strings.ReplaceAll(frameRate, ",", "."), 64)
	if err != nil || rate <= 0 {
		return 25
	}
	return int(rate + 0.5)
}

func audioArgs(a AudioConfig) []string {
	codec := defaultString(a.Codec, "copy")
	args := []string{"-c:a", codec}
	if codec != "copy" && a.Bitrate != "" {
		args = append(args, "-b:a", a.Bitrate)
	}
	if codec != "copy" && a.SampleRate != "" {
		args = append(args, "-ar", a.SampleRate)
	}
	if codec != "copy" && a.Channels != "" {
		args = append(args, "-ac", a.Channels)
	}
	if codec != "copy" && a.Loudnorm {
		target := defaultString(a.LoudnormTarget, "-23")
		args = append(args, "-af", fmt.Sprintf("loudnorm=I=%s:TP=-2:LRA=7", target))
	}
	return args
}

func outputArgs(req JobRequest) []string {
	format := "mpegts"
	if normalizeProtocol(req.Output.Protocol) == "rtmp" {
		format = "flv"
	}
	return append([]string{"-flags", "low_delay", "-flush_packets", "1", "-f", format}, outputURL(req.Output))
}

func outputURL(out OutputConfig) string {
	protocol := normalizeProtocol(out.Protocol)
	if protocol != "srt" && protocol != "rist" {
		return out.URL
	}
	parsed, err := url.Parse(out.URL)
	if err != nil {
		return out.URL
	}
	q := parsed.Query()
	if protocol == "srt" {
		if q.Get("latency") == "" {
			q.Set("latency", "750")
		}
		if out.StreamID != "" {
			q.Set("streamid", out.StreamID)
		}
		if out.Passphrase != "" {
			q.Set("passphrase", out.Passphrase)
		}
	} else {
		if q.Get("buffer_size") == "" {
			q.Set("buffer_size", "1500")
		}
		if q.Get("rist_profile") == "" {
			q.Set("rist_profile", "main")
		}
		if out.Secret != "" {
			q.Set("secret", out.Secret)
		}
	}
	parsed.RawQuery = q.Encode()
	return parsed.String()
}

func scanProgress(pipe any, update func(ProgressStats)) {
	reader, ok := pipe.(interface{ Read([]byte) (int, error) })
	if !ok {
		return
	}
	scanner := bufio.NewScanner(reader)
	stats := ProgressStats{}
	for scanner.Scan() {
		line := scanner.Text()
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch key {
		case "frame":
			stats.Frame = value
		case "fps":
			stats.FPS = value
		case "bitrate":
			stats.Bitrate = value
			stats.CurrentKbps = parseProgressKbps(value)
		case "speed":
			stats.Speed = value
		case "out_time":
			stats.OutTime = value
		}
		update(stats)
	}
}

func parseProgressKbps(raw string) float64 {
	value := strings.TrimSpace(strings.ToLower(raw))
	value = strings.TrimSuffix(value, "bits/s")
	value = strings.TrimSuffix(value, "bit/s")
	value = strings.TrimSpace(value)
	multiplier := 1.0
	if strings.HasSuffix(value, "k") {
		multiplier = 1
		value = strings.TrimSuffix(value, "k")
	} else if strings.HasSuffix(value, "m") {
		multiplier = 1000
		value = strings.TrimSuffix(value, "m")
	}
	parsed, _ := strconv.ParseFloat(strings.TrimSpace(value), 64)
	return parsed * multiplier
}

func isSupportedProtocol(protocol string) bool {
	switch normalizeProtocol(protocol) {
	case "rtmp", "srt", "rist":
		return true
	default:
		return false
	}
}

func normalizeProtocol(protocol string) string {
	return strings.ToLower(strings.TrimSpace(protocol))
}

func defaultString(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return strings.TrimSpace(value)
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return -1
}
