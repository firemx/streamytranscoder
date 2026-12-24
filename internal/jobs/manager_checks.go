//go:build streamychecks

package jobs

import (
	"os"
	"strings"
	"testing"
)

func TestValidateNetworkURLRejectsLocalFileSchemes(t *testing.T) {
	allowed := map[string]bool{"rtsp": true, "srt": true}
	for _, raw := range []string{"file:///etc/passwd", "concat:http://a|http://b", "pipe:0", "/tmp/output.ts"} {
		if err := validateNetworkURL(raw, allowed, true); err == nil {
			t.Fatalf("expected %q to be rejected", raw)
		}
	}
	if err := validateNetworkURL("rtsp://127.0.0.1:8554/live/test", allowed, true); err != nil {
		t.Fatalf("expected RTSP URL to be accepted: %v", err)
	}
	for _, raw := range []string{"srt://127.0.0.1:9000", "rtmp://10.0.0.2/live", "rist://[::1]:9000", "rtmp://localhost/live"} {
		if err := validateNetworkURL(raw, map[string]bool{"srt": true, "rtmp": true, "rist": true}, false); err == nil {
			t.Fatalf("expected private destination %q to be rejected", raw)
		}
	}
}

func TestProgressRecordsConnectionStartAndTransportCounters(t *testing.T) {
	manager := NewManager(Config{})
	manager.jobs["output-1"] = &job{state: JobState{ID: "output-1", State: "connecting", Stats: map[string]any{}}}

	manager.consumeProgress("output-1", "frame=1")
	manager.consumeProgress("output-1", "packetsReceivedLoss=4")
	state, ok := manager.Get("output-1")
	if !ok || state.State != "running" || state.ConnectedAt == "" {
		t.Fatalf("connection start was not recorded: %#v", state)
	}
	if state.Stats["packetsReceivedLoss"] != "4" {
		t.Fatalf("transport counter was not retained: %#v", state.Stats)
	}
	connectedAt := state.ConnectedAt
	manager.consumeProgress("output-1", "frame=2")
	state, _ = manager.Get("output-1")
	if state.ConnectedAt != connectedAt {
		t.Fatalf("connection start changed during the same session: %q -> %q", connectedAt, state.ConnectedAt)
	}
}

func RegressionChecks() []testing.InternalTest {
	return []testing.InternalTest{
		{Name: "TestAdMarkersWrapTheMediaTool", F: TestAdMarkersWrapTheMediaTool},
		{Name: "TestValidateNetworkURLRejectsLocalFileSchemes", F: TestValidateNetworkURLRejectsLocalFileSchemes},
		{Name: "TestProgressRecordsConnectionStartAndTransportCounters", F: TestProgressRecordsConnectionStartAndTransportCounters},
	}
}

func TestAdMarkersWrapTheMediaTool(t *testing.T) {
	executable, _ := os.Executable()
	req := JobRequest{ID: "9", ChannelID: "7", Output: OutputConfig{Protocol: "srt", SCTE35: true}}
	t.Setenv("STREAMY_SCTE35_BIN", executable)
	bin, args := markedCommand(req, "tool", []string{"-i", "x", "srt://y"})
	if bin != executable || strings.Join(args, " ") != "wrap --channel 7 --output 9 -- tool -i x srt://y" {
		t.Fatalf("%s %v", bin, args)
	}
	t.Setenv("STREAMY_SCTE35_BIN", "/not/installed")
	if bin, _ := markedCommand(req, "tool", nil); bin != "tool" {
		t.Fatal("without the marker program the programme must still go out")
	}
	req.Output.Protocol = "rtmp"
	t.Setenv("STREAMY_SCTE35_BIN", executable)
	if bin, _ := markedCommand(req, "tool", nil); bin != "tool" {
		t.Fatal("RTMP carries no markers")
	}
}
