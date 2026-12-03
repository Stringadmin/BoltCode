package workbench

import "testing"

func TestLiveCommandOutputRedactsPartialAndCompleteKey(t *testing.T) {
	const key = "demo-key-secret"
	for _, fixture := range []struct{ input, want string }{
		{"checking\ndemo-key-", "checking"},
		{"checking\n\x1b[31mdemo-key-secret\x1b[0m done", "checking\n[已隐藏] done"},
		{"checking\ndemo logs", "checking\ndemo logs"},
	} {
		if got := liveCommandOutput(fixture.input, key); got != fixture.want {
			t.Errorf("liveCommandOutput(%q) = %q, want %q", fixture.input, got, fixture.want)
		}
	}
}
