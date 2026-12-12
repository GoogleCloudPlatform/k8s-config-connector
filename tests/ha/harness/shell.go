// Copyright 2026 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package harness

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"gopkg.in/yaml.v2"
)

const (
	defaultCommandTimeout = 5 * time.Minute

	// maxLoggedOutput is how much of each output stream of a command is kept in commands.log.
	maxLoggedOutput = 256 * 1024
)

// shell runs external commands (gcloud, kubectl, docker and the config-connector binary) and
// records each one, with its output and exit code, in a log under the artifacts directory.
type shell struct {
	// env is the environment of every command.
	env []string

	mu  sync.Mutex
	log io.Writer
}

// command describes one external command.
type command struct {
	name string
	args []string

	// timeout defaults to defaultCommandTimeout.
	timeout time.Duration
	// stdin is passed to the command's standard input.
	stdin string
	// omitOutput keeps the command's output out of the log. It is for output that holds IAM
	// policies or tokens, and for output that is too long to be of use there.
	omitOutput bool
	// env overrides or appends to the environment variables for this command.
	env []string
}

// Result is what a finished command left behind.
type Result struct {
	Stdout   string
	Stderr   string
	ExitCode int
	Duration time.Duration
}

func (c command) String() string {
	return strings.TrimSpace(c.name + " " + strings.Join(c.args, " "))
}

// run executes the command and waits for it. The error is non-nil when the command could not
// run, timed out, or exited with a non-zero code; the result is valid in every case.
func (s *shell) run(ctx context.Context, c command) (Result, error) {
	timeout := c.timeout
	if timeout == 0 {
		timeout = defaultCommandTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, c.name, c.args...)
	cmd.Env = s.env
	if len(c.env) > 0 {
		cmd.Env = append(append([]string{}, s.env...), c.env...)
	}
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.WaitDelay = 10 * time.Second
	if c.stdin != "" {
		cmd.Stdin = strings.NewReader(c.stdin)
	}

	start := time.Now()
	runErr := cmd.Run()
	res := Result{
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
		Duration: time.Since(start).Round(100 * time.Millisecond),
	}

	var err error
	var exitErr *exec.ExitError
	switch {
	case runErr == nil:
	case ctx.Err() != nil:
		res.ExitCode = -1
		err = fmt.Errorf("`%s` did not finish within %s", c, timeout)
	case errors.As(runErr, &exitErr):
		res.ExitCode = exitErr.ExitCode()
		err = fmt.Errorf("`%s` exited with code %d: %s", c, res.ExitCode, lastLines(Redact(res.Stderr), 15))
	default:
		res.ExitCode = -1
		err = fmt.Errorf("`%s` could not run: %w", c, runErr)
	}

	s.record(c, res, start)
	return res, err
}

// record appends the command and what it printed to the log.
func (s *shell) record(c command, res Result, start time.Time) {
	if s.log == nil {
		return
	}
	var b strings.Builder
	cmdStr := Redact(c.String())
	fmt.Fprintf(&b, "=== %s $ %s\n", start.UTC().Format(time.RFC3339), cmdStr)
	fmt.Fprintf(&b, "--- exit %d after %s\n", res.ExitCode, res.Duration)
	if c.omitOutput {
		fmt.Fprintf(&b, "--- output not recorded (%d bytes of stdout, %d bytes of stderr)\n", len(res.Stdout), len(res.Stderr))
	} else {
		for _, stream := range []struct{ name, text string }{{"stdout", res.Stdout}, {"stderr", res.Stderr}} {
			if stream.text == "" {
				continue
			}
			text := Redact(stream.text)
			if len(text) > maxLoggedOutput {
				text = text[:maxLoggedOutput] + "\n[truncated]\n"
			}
			fmt.Fprintf(&b, "--- %s\n%s", stream.name, text)
			if !strings.HasSuffix(text, "\n") {
				b.WriteString("\n")
			}
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	_, _ = io.WriteString(s.log, b.String())
}

var (
	// iamPolicyStart matches the first line of an IAM policy as gcloud prints it.
	iamPolicyStart = regexp.MustCompile(`^(bindings|auditConfigs):\s*$`)
	// iamPolicyLine matches the lines such a policy consists of.
	iamPolicyLine = regexp.MustCompile(`^(\s|- |bindings:|auditConfigs:|etag:|kind:|resourceId:|version:)`)
	iamPolicyEnd  = regexp.MustCompile(`^version:\s*\d+\s*$`)

	// sensitiveFlagEquals matches --shared-secret=... with optional quotes.
	sensitiveFlagEquals = regexp.MustCompile(`(?i)(--(?:shared-secret|ike-key))=(?:"[^"]*"|'[^']*'|\S+)`)
	// sensitiveFlagSpace matches --shared-secret <value> with optional quotes.
	sensitiveFlagSpace = regexp.MustCompile(`(?i)(--(?:shared-secret|ike-key))\s+(?:"[^"]*"|'[^']*'|[^\s\-]\S*)`)
)

func redactSensitiveFlags(input string) string {
	input = sensitiveFlagEquals.ReplaceAllString(input, "${1}=[REDACTED]")
	input = sensitiveFlagSpace.ReplaceAllString(input, "${1} [REDACTED]")
	return input
}

// Redact removes sensitive CLI flags (e.g. Cloud VPN --shared-secret) and IAM policies from command output.
// `gcloud ... add-iam-policy-binding` prints the whole policy of the project, service account or bucket
// that it changed, and `config-connector ha setup` passes that output on. A policy lists every principal
// with access to the project, which does not belong in test logs.
func Redact(output string) string {
	output = redactSensitiveFlags(output)
	if !strings.Contains(output, "bindings:") && !strings.Contains(output, "auditConfigs:") {
		return output
	}
	lines := strings.SplitAfter(output, "\n")
	var b strings.Builder
	removed := 0
	inPolicy := false
	flush := func() {
		if removed > 0 {
			fmt.Fprintf(&b, "[IAM policy removed from the log: %d lines]\n", removed)
		}
		removed = 0
		inPolicy = false
	}
	for _, line := range lines {
		text := strings.TrimRight(line, "\r\n")
		if !inPolicy && iamPolicyStart.MatchString(text) {
			inPolicy = true
		}
		if inPolicy {
			if !iamPolicyLine.MatchString(text) {
				flush()
				b.WriteString(line)
				continue
			}
			removed++
			if iamPolicyEnd.MatchString(text) {
				flush()
			}
			continue
		}
		b.WriteString(line)
	}
	flush()
	return b.String()
}

// NormalizeNetworkURL returns the canonical GCP resource name for a network:
// projects/<project>/global/networks/<name>.
func NormalizeNetworkURL(network, project string) string {
	network = strings.TrimSpace(network)
	if strings.HasPrefix(network, "https://www.googleapis.com/compute/v1/") {
		network = strings.TrimPrefix(network, "https://www.googleapis.com/compute/v1/")
	}
	if strings.HasPrefix(network, "projects/") {
		return network
	}
	return fmt.Sprintf("projects/%s/global/networks/%s", project, network)
}

// NetworksMatch reports whether two network specifications in their respective projects refer to the same network.
func NetworksMatch(netA, projA, netB, projB string) bool {
	if netA == "" || netB == "" {
		return false
	}
	return NormalizeNetworkURL(netA, projA) == NormalizeNetworkURL(netB, projB)
}

// ParseYAMLDocuments parses a multi-document YAML string into a slice of maps.
func ParseYAMLDocuments(yamlText string) ([]map[string]any, error) {
	var docs []map[string]any
	dec := yaml.NewDecoder(strings.NewReader(yamlText))
	for {
		var doc map[string]any
		if err := dec.Decode(&doc); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, err
		}
		if len(doc) > 0 {
			docs = append(docs, doc)
		}
	}
	return docs, nil
}

// CheckGuardrail reports whether output contains the expected guardrail warning or refusal message.
func CheckGuardrail(output, want string) bool {
	return strings.Contains(output, want)
}

// lastLines returns the last n non-empty lines of text, joined by " | ".
func lastLines(text string, n int) string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, " | ")
}

// Poll calls check every interval until it reports done, an error, or the timeout passes.
// check also returns a short description of what it saw; Poll logs it when it changes.
func Poll(ctx context.Context, t *testing.T, what string, timeout, interval time.Duration, check func() (done bool, state string, err error)) error {
	if t != nil {
		t.Helper()
	}
	start := time.Now()
	deadline := start.Add(timeout)
	last := ""
	for {
		done, state, err := check()
		if err != nil {
			return fmt.Errorf("waiting for %s: %w", what, err)
		}
		if state != last {
			if t != nil {
				t.Logf("%s: %s (after %s)", what, state, time.Since(start).Round(time.Second))
			}
			last = state
		}
		if done {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%s: not reached within %s; last seen: %s", what, timeout, last)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("waiting for %s: %w", what, ctx.Err())
		case <-time.After(interval):
		}
	}
}
