package jobs

import "testing"

func TestValidateNetworkURLRejectsLocalFileSchemes(t *testing.T) {
	allowed := map[string]bool{"rtsp": true, "srt": true}
	for _, raw := range []string{"file:///etc/passwd", "concat:http://a|http://b", "pipe:0", "/tmp/output.ts"} {
		if err := validateNetworkURL(raw, allowed); err == nil {
			t.Fatalf("expected %q to be rejected", raw)
		}
	}
	if err := validateNetworkURL("rtsp://127.0.0.1:8554/live/test", allowed); err != nil {
		t.Fatalf("expected RTSP URL to be accepted: %v", err)
	}
}
