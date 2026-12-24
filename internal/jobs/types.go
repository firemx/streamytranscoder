package jobs

import "time"

const (
	ModePusher     = "pusher"
	ModeTranscoder = "transcoder"
)

type Config struct {
	Mode       string
	DefaultBin string
	SRTBin     string
	RISTBin    string
	RTMPBin    string
}

type JobRequest struct {
	ID          string       `json:"id"`
	ChannelID   string       `json:"channelId,omitempty"`
	InputURL    string       `json:"inputUrl,omitempty"`
	SourceURL   string       `json:"sourceUrl,omitempty"`
	Output      OutputConfig `json:"output,omitempty"`
	Protocol    string       `json:"protocol,omitempty"`
	Destination string       `json:"destination,omitempty"`
	StreamID    string       `json:"streamId,omitempty"`
	Passphrase  string       `json:"passphrase,omitempty"`
	Secret      string       `json:"secret,omitempty"`
	Video       MediaConfig  `json:"video,omitempty"`
	Audio       MediaConfig  `json:"audio,omitempty"`
	LowLatency  bool         `json:"lowLatency,omitempty"`
	Metadata    Metadata     `json:"metadata,omitempty"`
}

type OutputConfig struct {
	Protocol   string `json:"protocol,omitempty"`
	URL        string `json:"url,omitempty"`
	StreamID   string `json:"streamId,omitempty"`
	Passphrase string `json:"passphrase,omitempty"`
	Secret     string `json:"secret,omitempty"`
	// SCTE35: the receiver wants ad markers in the stream (SRT and RIST).
	SCTE35 bool `json:"scte35,omitempty"`
}

type MediaConfig struct {
	Codec            string     `json:"codec,omitempty"`
	Bitrate          string     `json:"bitrate,omitempty"`
	Maxrate          string     `json:"maxrate,omitempty"`
	Resolution       string     `json:"resolution,omitempty"`
	AspectRatio      string     `json:"aspectRatio,omitempty"`
	FrameRate        string     `json:"frameRate,omitempty"`
	KeyframeInterval string     `json:"keyframeInterval,omitempty"`
	BitrateMode      string     `json:"bitrateMode,omitempty"`
	Preset           string     `json:"preset,omitempty"`
	Profile          string     `json:"profile,omitempty"`
	Level            string     `json:"level,omitempty"`
	CRF              string     `json:"crf,omitempty"`
	Deinterlace      any        `json:"deinterlace,omitempty"`
	ScaleFilter      string     `json:"scaleFilter,omitempty"`
	SampleRate       string     `json:"sampleRate,omitempty"`
	Channels         string     `json:"channels,omitempty"`
	Loudnorm         bool       `json:"loudnorm,omitempty"`
	LoudnormTarget   string     `json:"loudnormTarget,omitempty"`
	LogoOverlay      LogoConfig `json:"logoOverlay,omitempty"`
}

type LogoConfig struct {
	Enabled  bool    `json:"enabled,omitempty"`
	Path     string  `json:"path,omitempty"`
	X        int     `json:"x,omitempty"`
	Y        int     `json:"y,omitempty"`
	Size     int     `json:"size,omitempty"`
	Opacity  float64 `json:"opacity,omitempty"`
	Position string  `json:"position,omitempty"`
}

type Metadata struct {
	ChannelID           any    `json:"channelId,omitempty"`
	OutputID            any    `json:"outputId,omitempty"`
	PlatformDistributor string `json:"platformDistributor,omitempty"`
}

type JobState struct {
	ID          string         `json:"id"`
	State       string         `json:"state"`
	Stats       map[string]any `json:"stats"`
	LastError   string         `json:"lastError,omitempty"`
	LastSeenAt  string         `json:"lastSeenAt,omitempty"`
	StartedAt   string         `json:"startedAt,omitempty"`
	ConnectedAt string         `json:"connectedAt,omitempty"`
	UpdatedAt   string         `json:"updatedAt,omitempty"`
	Attempts    int            `json:"attempts"`
}

func nowString() string {
	return time.Now().UTC().Format(time.RFC3339)
}
