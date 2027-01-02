// Command check-image verifies, offline, that docker image inspect output
// describes exactly the expected actility-thingpark image for a target platform.
//
// Usage:
//
//	docker image inspect <image> | check-image linux/amd64
//	docker image inspect <image> | check-image linux/arm64
//
// It exits 0 only when stdin holds a single inspect object whose Os and
// Architecture match the argument and whose RepoDigests contain the fixed
// resource-center reference below. It never executes commands, never uses
// the network, and never echoes its input. A match does not prove image
// provenance or compatibility with real hardware.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
)

// expectedRepoDigest is the complete resource-center reference for
// actility-thingpark 0.1.0, fixed here so the check cannot be redirected by input.
const expectedRepoDigest = "ghcr.io/thingspanel/thingspanel-connector-actility-thingpark@sha256:d7ad97a59b7b9f84e55f9ff377c683f4930a3d69bb42ddd8ced945c9861a4365"

// maxInputBytes bounds stdin so a hostile or accidental stream cannot
// exhaust memory. Real inspect output is far smaller.
const maxInputBytes = 4 << 20 // 4 MiB

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stderr))
}

// run returns 0 on an exact match, 2 on bad arguments, and 1 on any
// input that does not match. Error messages are fixed strings; input is
// never included in them.
func run(args []string, stdin io.Reader, stderr io.Writer) int {
	if len(args) != 1 || (args[0] != "linux/amd64" && args[0] != "linux/arm64") {
		fmt.Fprintln(stderr, "check-image: usage: check-image linux/amd64|linux/arm64")
		return 2
	}
	platform := args[0]

	data, err := io.ReadAll(io.LimitReader(stdin, maxInputBytes+1))
	if err != nil {
		fmt.Fprintln(stderr, "check-image: cannot read input")
		return 1
	}
	if len(data) > maxInputBytes {
		fmt.Fprintln(stderr, "check-image: input exceeds 4 MiB")
		return 1
	}
	if err := check(data, platform); err != nil {
		fmt.Fprintln(stderr, "check-image: image does not match "+platform)
		return 1
	}
	return 0
}

var errNoMatch = errors.New("no match")

// check reports whether data is a docker image inspect JSON array holding
// exactly one object for platform with the expected repository digest.
// Unrelated extra fields are allowed, as real inspect output has many.
func check(data []byte, platform string) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	var top json.RawMessage
	if err := dec.Decode(&top); err != nil {
		return errNoMatch
	}
	// Reject any trailing data after the single JSON value; trailing
	// whitespace alone yields io.EOF here.
	var extra json.RawMessage
	if err := dec.Decode(&extra); err != io.EOF {
		return errNoMatch
	}

	trimmed := bytes.TrimSpace(top)
	if len(trimmed) == 0 || trimmed[0] != '[' {
		return errNoMatch
	}
	var items []json.RawMessage
	if err := json.Unmarshal(top, &items); err != nil || len(items) != 1 {
		return errNoMatch
	}
	fields, err := objectFields(items[0])
	if err != nil {
		return errNoMatch
	}

	wantOS, wantArch := "linux", platform[len("linux/"):]
	if osName, ok := stringField(fields, "Os"); !ok || osName != wantOS {
		return errNoMatch
	}
	if arch, ok := stringField(fields, "Architecture"); !ok || arch != wantArch {
		return errNoMatch
	}
	digests, ok := stringSliceField(fields, "RepoDigests")
	if !ok {
		return errNoMatch
	}
	for _, digest := range digests {
		if digest == expectedRepoDigest {
			return nil
		}
	}
	return errNoMatch
}

// objectFields parses one JSON object, keeping raw values by exact key.
// Duplicate keys for the fields we rely on are rejected so a later value
// cannot silently override an earlier one.
func objectFields(raw json.RawMessage) (map[string]json.RawMessage, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, errNoMatch
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if _, err := dec.Token(); err != nil { // consume '{'
		return nil, errNoMatch
	}
	fields := make(map[string]json.RawMessage)
	for dec.More() {
		keyToken, err := dec.Token()
		if err != nil {
			return nil, errNoMatch
		}
		key, ok := keyToken.(string)
		if !ok {
			return nil, errNoMatch
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, errNoMatch
		}
		switch key {
		case "Os", "Architecture", "RepoDigests":
			if _, dup := fields[key]; dup {
				return nil, errNoMatch
			}
			fields[key] = value
		}
	}
	if _, err := dec.Token(); err != nil { // consume '}'
		return nil, errNoMatch
	}
	return fields, nil
}

func stringField(fields map[string]json.RawMessage, key string) (string, bool) {
	raw, ok := fields[key]
	if !ok {
		return "", false
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", false
	}
	return value, true
}

func stringSliceField(fields map[string]json.RawMessage, key string) ([]string, bool) {
	raw, ok := fields[key]
	if !ok {
		return nil, false
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '[' {
		return nil, false
	}
	var elements []json.RawMessage
	if err := json.Unmarshal(raw, &elements); err != nil {
		return nil, false
	}
	values := make([]string, 0, len(elements))
	for _, element := range elements {
		// JSON null unmarshals into a string without error, so require
		// each element to actually be a JSON string.
		trimmed := bytes.TrimSpace(element)
		if len(trimmed) == 0 || trimmed[0] != '"' {
			return nil, false
		}
		var value string
		if err := json.Unmarshal(element, &value); err != nil {
			return nil, false
		}
		values = append(values, value)
	}
	return values, true
}
