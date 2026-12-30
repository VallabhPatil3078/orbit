package suggest

import "testing"

func TestClosest(t *testing.T) {
	known := []string{"command", "depends_on", "trigger_paths", "id"}
	for in, want := range map[string]string{
		"comand":       "command",
		"depend_on":    "depends_on",
		"trigger_path": "trigger_paths",
		"x":            "",
		"environment":  "",
	} {
		if got := Closest(in, known); got != want {
			t.Errorf("Closest(%q) = %q, want %q", in, got, want)
		}
	}
}
