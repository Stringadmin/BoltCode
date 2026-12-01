package subprocess

import "testing"

func TestCommandText(t *testing.T) {
	for _, text := range []string{"", "already UTF-8 中文", "ordinary stdout"} {
		if got := CommandText([]byte(text)); got != text {
			t.Errorf("UTF-8 changed: %q", got)
		}
	}
	if got := decodeCommandText([]byte{0xd6, 0xd0, 0xce, 0xc4}, 936); got != "中文" {
		t.Errorf("CP936 output: %q", got)
	}
}
