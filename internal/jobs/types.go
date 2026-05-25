package jobs

import "time"

type JobRequest struct {
	ID         string         `json:"id"`
	ChannelID  string         `json:"channelId,omitempty"`
	InputURL   string         `json:"inputUrl"`
	Output     OutputConfig   `json:"output"`
	Video      VideoConfig    `json:"video"`
	Audio      AudioConfig    `json:"audio"`
	LowLatency bool           `json:"lowLatency,omitempty"`
	Metadata   map[string]any `json:"metadata,omitempty"`
	Restart    *RestartConfig `json:"restart,omitempty"`
}

type OutputConfig struct {
	Protocol   string `json:"protocol"`
	URL        string `json:"url"`
	StreamID   string `json:"streamId,omitempty"`
	Passphrase string `json:"passphrase,omitempty"`
	Secret     string `json:"secret,omitempty"`
}

type VideoConfig struct {
	Codec            string        `json:"codec"`
	Bitrate          string        `json:"bitrate,omitempty"`
	Maxrate          string        `json:"maxrate,omitempty"`
	Bufsize          string        `json:"bufsize,omitempty"`
	Resolution       string        `json:"resolution,omitempty"`
	AspectRatio      string        `json:"aspectRatio,omitempty"`
	FrameRate        string        `json:"frameRate,omitempty"`
	BitrateMode      string        `json:"bitrateMode,omitempty"`
	Preset           string        `json:"preset,omitempty"`
	Profile          string        `json:"profile,omitempty"`
	Level            string        `json:"level,omitempty"`
	CRF              string        `json:"crf,omitempty"`
	Deinterlace      string        `json:"deinterlace,omitempty"`
	ScaleFilter      string        `json:"scaleFilter,omitempty"`
	KeyframeInterval string        `json:"keyframeInterval,omitempty"`
	LogoOverlay      OverlayConfig `json:"logoOverlay,omitempty"`
}

type OverlayConfig struct {
	Enabled  bool    `json:"enabled,omitempty"`
	Path     string  `json:"path,omitempty"`
	Position string  `json:"position,omitempty"`
	X        int     `json:"x,omitempty"`
	Y        int     `json:"y,omitempty"`
	Size     int     `json:"size,omitempty"`
	Opacity  float64 `json:"opacity,omitempty"`
}

type AudioConfig struct {
	Codec          string `json:"codec"`
	Bitrate        string `json:"bitrate,omitempty"`
	SampleRate     string `json:"sampleRate,omitempty"`
	Channels       string `json:"channels,omitempty"`
	Loudnorm       bool   `json:"loudnorm,omitempty"`
	LoudnormTarget string `json:"loudnormTarget,omitempty"`
}

type RestartConfig struct {
	Enabled        bool `json:"enabled"`
	MaxRetries     int  `json:"maxRetries"`
	InitialBackoff int  `json:"initialBackoffMs"`
	MaxBackoff     int  `json:"maxBackoffMs"`
}

type JobStatus struct {
	ID             string         `json:"id"`
	ChannelID      string         `json:"channelId,omitempty"`
	State          string         `json:"state"`
	InputURL       string         `json:"inputUrl"`
	OutputProtocol string         `json:"outputProtocol"`
	OutputURL      string         `json:"outputUrl"`
	StartedAt      *time.Time     `json:"startedAt,omitempty"`
	StoppedAt      *time.Time     `json:"stoppedAt,omitempty"`
	LastSeenAt     *time.Time     `json:"lastSeenAt,omitempty"`
	RetryCount     int            `json:"retryCount"`
	ExitCode       *int           `json:"exitCode,omitempty"`
	LastError      string         `json:"lastError,omitempty"`
	Stats          ProgressStats  `json:"stats"`
	Metadata       map[string]any `json:"metadata,omitempty"`
}

type ProgressStats struct {
	Frame       string  `json:"frame,omitempty"`
	FPS         string  `json:"fps,omitempty"`
	Bitrate     string  `json:"bitrate,omitempty"`
	Speed       string  `json:"speed,omitempty"`
	OutTime     string  `json:"outTime,omitempty"`
	CurrentKbps float64 `json:"currentKbps,omitempty"`
}
