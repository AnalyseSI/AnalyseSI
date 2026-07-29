package model

import (
	"strings"
	"testing"
	"time"
)

func TestVersionFormat(t *testing.T) {
	if got := computeVersion("20261226"); got != "v20261226-a" {
		t.Errorf("computeVersion = %q, want v20261226-a", got)
	}
	wantPrefix := "v" + time.Now().Format("20060102") + "-"
	if !strings.HasPrefix(Version, wantPrefix) {
		t.Errorf("Version = %q, want prefix %q", Version, wantPrefix)
	}
	if len(Version) != len(wantPrefix)+1 || Version[len(wantPrefix)] < 'a' || Version[len(wantPrefix)] > 'z' {
		t.Errorf("Version = %q, want a revision letter suffix", Version)
	}
}
