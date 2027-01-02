package main

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

const digest = "ghcr.io/thingspanel/thingspanel-connector-actility-thingpark@sha256:d7ad97a59b7b9f84e55f9ff377c683f4930a3d69bb42ddd8ced945c9861a4365"

// Real per-platform child manifest digests of the fixed index above,
// verified against the public GHCR manifest list. A child digest alone
// must not satisfy the check, which requires the index reference.
const (
	amd64ChildDigest = "ghcr.io/thingspanel/thingspanel-connector-actility-thingpark@sha256:649bc65e75c6d237d2913f0c7078322be629c7f3e835f4921fcbacd91e4d26b7"
	arm64ChildDigest = "ghcr.io/thingspanel/thingspanel-connector-actility-thingpark@sha256:853ce64a939e00d49345cb8cf4971b6681b5bcc8bd3427e2e3f426d16d359b09"
)

func inspect(osName, arch, repoDigests string) string {
	return fmt.Sprintf(`[{"Id":"sha256:abc","Os":%q,"Architecture":%q,"RepoDigests":%s,"Config":{"Labels":{"x":"y"}},"Size":123}]`,
		osName, arch, repoDigests)
}

func TestRun(t *testing.T) {
	good := `["` + digest + `"]`
	tests := []struct {
		name  string
		args  []string
		input string
		want  int
	}{
		{"amd64 match", []string{"linux/amd64"}, inspect("linux", "amd64", good), 0},
		{"arm64 match", []string{"linux/arm64"}, inspect("linux", "arm64", good), 0},
		{"digest among others", []string{"linux/amd64"},
			inspect("linux", "amd64", `["example.com/other@sha256:00","`+digest+`"]`), 0},
		{"trailing whitespace", []string{"linux/amd64"}, inspect("linux", "amd64", good) + " \n\t", 0},

		{"no args", nil, inspect("linux", "amd64", good), 2},
		{"two args", []string{"linux/amd64", "linux/arm64"}, inspect("linux", "amd64", good), 2},
		{"windows arg", []string{"windows/amd64"}, inspect("linux", "amd64", good), 2},
		{"arm variant arg", []string{"linux/arm/v7"}, inspect("linux", "amd64", good), 2},
		{"bare arch arg", []string{"amd64"}, inspect("linux", "amd64", good), 2},

		{"empty input", []string{"linux/amd64"}, "", 1},
		{"null", []string{"linux/amd64"}, "null", 1},
		{"object not array", []string{"linux/amd64"}, `{"Os":"linux"}`, 1},
		{"zero items", []string{"linux/amd64"}, "[]", 1},
		{"two items", []string{"linux/amd64"},
			"[" + strings.Trim(inspect("linux", "amd64", good), "[]") + "," +
				strings.Trim(inspect("linux", "amd64", good), "[]") + "]", 1},
		{"null item", []string{"linux/amd64"}, "[null]", 1},
		{"trailing json", []string{"linux/amd64"}, inspect("linux", "amd64", good) + " {}", 1},
		{"trailing garbage", []string{"linux/amd64"}, inspect("linux", "amd64", good) + " x", 1},
		{"malformed", []string{"linux/amd64"}, `[{"Os":]`, 1},

		{"wrong os", []string{"linux/amd64"}, inspect("windows", "amd64", good), 1},
		{"wrong arch", []string{"linux/amd64"}, inspect("linux", "arm64", good), 1},
		{"arch case", []string{"linux/amd64"}, inspect("linux", "AMD64", good), 1},
		{"missing os", []string{"linux/amd64"},
			`[{"Architecture":"amd64","RepoDigests":` + good + `}]`, 1},
		{"lowercase os key only", []string{"linux/amd64"},
			`[{"os":"linux","Architecture":"amd64","RepoDigests":` + good + `}]`, 1},
		{"duplicate os", []string{"linux/amd64"},
			`[{"Os":"windows","Os":"linux","Architecture":"amd64","RepoDigests":` + good + `}]`, 1},
		{"os not string", []string{"linux/amd64"},
			`[{"Os":1,"Architecture":"amd64","RepoDigests":` + good + `}]`, 1},

		{"missing digests", []string{"linux/amd64"},
			`[{"Os":"linux","Architecture":"amd64"}]`, 1},
		{"null digests", []string{"linux/amd64"}, inspect("linux", "amd64", "null"), 1},
		{"empty digests", []string{"linux/amd64"}, inspect("linux", "amd64", "[]"), 1},
		{"null digest element", []string{"linux/amd64"}, inspect("linux", "amd64", `[null,"`+digest+`"]`), 1},
		{"digest not string", []string{"linux/amd64"}, inspect("linux", "amd64", "[1]"), 1},
		{"same digest other repo", []string{"linux/amd64"},
			inspect("linux", "amd64",
				`["ghcr.io/thingspanel/other@sha256:d7ad97a59b7b9f84e55f9ff377c683f4930a3d69bb42ddd8ced945c9861a4365"]`), 1},
		{"wrong plugin digest", []string{"linux/amd64"},
			inspect("linux", "amd64",
				`["ghcr.io/thingspanel/thingspanel-connector-abb-comli@sha256:9f5ff8c648d989d4fb02b46c5d8fc6f76feea7997814bad04f4dcddf2671beaa"]`), 1},
		{"truncated digest", []string{"linux/amd64"},
			inspect("linux", "amd64",
				`["ghcr.io/thingspanel/thingspanel-connector-actility-thingpark@sha256:d7ad97a5"]`), 1},
		{"uppercase digest", []string{"linux/amd64"},
			inspect("linux", "amd64",
				`["ghcr.io/thingspanel/thingspanel-connector-actility-thingpark@sha256:D7AD97A59B7B9F84E55F9FF377C683F4930A3D69BB42DDD8CED945C9861A4365"]`), 1},
		{"tag instead of digest", []string{"linux/amd64"},
			inspect("linux", "amd64",
				`["ghcr.io/thingspanel/thingspanel-connector-actility-thingpark:0.1.0"]`), 1},
		{"amd64 child digest only", []string{"linux/amd64"},
			inspect("linux", "amd64", `["`+amd64ChildDigest+`"]`), 1},
		{"arm64 child digest only", []string{"linux/arm64"},
			inspect("linux", "arm64", `["`+arm64ChildDigest+`"]`), 1},
		{"id equals index digest only", []string{"linux/amd64"},
			`[{"Id":"sha256:d7ad97a59b7b9f84e55f9ff377c683f4930a3d69bb42ddd8ced945c9861a4365","Os":"linux","Architecture":"amd64","RepoDigests":[]}]`, 1},
		{"digest then null element", []string{"linux/amd64"},
			inspect("linux", "amd64", `["`+digest+`",null]`), 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stderr bytes.Buffer
			got := run(tt.args, strings.NewReader(tt.input), &stderr)
			if got != tt.want {
				t.Fatalf("run(%v) = %d, want %d (stderr %q)", tt.args, got, tt.want, stderr.String())
			}
		})
	}
}

func TestInputSizeLimit(t *testing.T) {
	// A valid document padded with an unrelated field to exactly the limit
	// passes; one byte more is rejected before parsing.
	prefix := `[{"Os":"linux","Architecture":"amd64","RepoDigests":["` + digest + `"],"Pad":"`
	suffix := `"}]`
	pad := maxInputBytes - len(prefix) - len(suffix)
	exact := prefix + strings.Repeat("a", pad) + suffix
	if len(exact) != maxInputBytes {
		t.Fatalf("fixture is %d bytes, want %d", len(exact), maxInputBytes)
	}
	var stderr bytes.Buffer
	if got := run([]string{"linux/amd64"}, strings.NewReader(exact), &stderr); got != 0 {
		t.Fatalf("exactly 4 MiB: run = %d, want 0 (stderr %q)", got, stderr.String())
	}
	stderr.Reset()
	if got := run([]string{"linux/amd64"}, strings.NewReader(exact+" "), &stderr); got != 1 {
		t.Fatalf("over 4 MiB: run = %d, want 1", got)
	}
}

func TestErrorsDoNotEchoInput(t *testing.T) {
	const marker = "SECRET-MARKER-12345"
	inputs := []string{
		`[{"Os":"` + marker + `","Architecture":"amd64","RepoDigests":[]}]`,
		`[{"Os":` + marker + `}]`,
		marker,
		strings.Repeat(marker, maxInputBytes/len(marker)+1),
	}
	for _, input := range inputs {
		var stderr bytes.Buffer
		if got := run([]string{"linux/amd64"}, strings.NewReader(input), &stderr); got == 0 {
			t.Fatalf("run unexpectedly succeeded for input starting %.20q", input)
		}
		if strings.Contains(stderr.String(), marker) {
			t.Fatalf("stderr leaked input: %q", stderr.String())
		}
	}
	// Bad arguments are not echoed either.
	var stderr bytes.Buffer
	if got := run([]string{marker}, strings.NewReader("[]"), &stderr); got != 2 {
		t.Fatalf("bad arg: run = %d, want 2", got)
	}
	if strings.Contains(stderr.String(), marker) {
		t.Fatalf("stderr leaked argument: %q", stderr.String())
	}
}
