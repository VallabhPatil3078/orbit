package cmd

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// Every configuration shown to users has to be valid.
func TestDocumentedConfigurations(t *testing.T) {
	t.Parallel()
	readme, err := os.ReadFile("../README.md")
	if err != nil {
		t.Fatal(err)
	}
	own, err := os.ReadFile("../orbit.yaml")
	if err != nil {
		t.Fatal(err)
	}
	samples := []string{string(own), configTemplate}
	for _, m := range regexp.MustCompile("(?s)```yaml\n(.*?)```").FindAllStringSubmatch(string(readme), -1) {
		if strings.Contains(m[1], "tasks:") {
			samples = append(samples, m[1])
		}
	}
	if len(samples) < 4 {
		t.Errorf("found only %d samples", len(samples))
	}
	for _, sample := range samples {
		p, err := loadPipeline([]byte(sample))
		if err != nil {
			t.Errorf("%v in:\n%s", err, sample)
		} else if len(p.cfg.Unknown) > 0 {
			t.Errorf("%v in:\n%s", p.cfg.Unknown, sample)
		}
	}
}
