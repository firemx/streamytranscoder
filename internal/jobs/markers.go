package jobs

import (
	"log"
	"os"
	"strings"
)

func scte35Path() string {
	if path := strings.TrimSpace(os.Getenv("STREAMY_SCTE35_BIN")); path != "" {
		return path
	}
	return "/opt/streamy/streamyscte35/streamyscte35"
}

// markedCommand has Streamy SCTE-35 run the media tool of an output whose receiver wants
// ad markers: it adds them after the tool has packed the stream, as its last step, and
// passes the tool's progress and messages on. If it is not installed the programme goes
// out without markers.
func markedCommand(req JobRequest, bin string, args []string) (string, []string) {
	protocol := strings.ToLower(req.Output.Protocol)
	if !req.Output.SCTE35 || protocol != "srt" && protocol != "rist" || req.ChannelID == "" {
		return bin, args
	}
	path := scte35Path()
	if _, err := os.Stat(path); err != nil {
		log.Printf("job %s: ad markers are left out: %v", req.ID, err)
		return bin, args
	}
	return path, append([]string{"wrap", "--channel", req.ChannelID, "--output", req.ID, "--", bin}, args...)
}
