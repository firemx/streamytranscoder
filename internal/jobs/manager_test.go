package jobs

import "testing"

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
