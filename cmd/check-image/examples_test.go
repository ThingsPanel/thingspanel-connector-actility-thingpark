package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// TestExampleSamples keeps the shipped examples honest: both platform
// samples must pass and the null-element sample must be rejected.
func TestExampleSamples(t *testing.T) {
	cases := []struct {
		file     string
		platform string
		want     int
	}{
		{"inspect-amd64.json", "linux/amd64", 0},
		{"inspect-arm64.json", "linux/arm64", 0},
		{"inspect-invalid-null.json", "linux/amd64", 1},
	}
	for _, tc := range cases {
		data, err := os.ReadFile(filepath.Join("..", "..", "examples", tc.file))
		if err != nil {
			t.Fatal(err)
		}
		var stderr bytes.Buffer
		if got := run([]string{tc.platform}, bytes.NewReader(data), &stderr); got != tc.want {
			t.Errorf("%s: exit = %d, want %d", tc.file, got, tc.want)
		}
	}
}
