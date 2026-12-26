// Copyright 2026 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package preview

import (
	"strings"
	"testing"

	"github.com/spf13/pflag"
)

func parseOptionsForTest(t *testing.T, args []string) *Options {
	t.Helper()
	opts := NewOptions()
	fs := pflag.NewFlagSet("preview", pflag.ContinueOnError)
	opts.AddFlags(fs)
	if err := fs.Parse(args); err != nil {
		t.Fatalf("fs.Parse(%v) failed: %v", args, err)
	}
	opts.ReadFlags(fs)
	return opts
}

func TestOptions_DefaultsAndModeDetection(t *testing.T) {
	t.Parallel()

	opts := parseOptionsForTest(t, nil)
	if opts.IsLocalMode() {
		t.Errorf("expected IsLocalMode() == false by default")
	}
	if opts.Timeout != 15 {
		t.Errorf("Timeout = %d, want 15", opts.Timeout)
	}
	if opts.ReportNamePrefix != "preview-report" {
		t.Errorf("ReportNamePrefix = %q, want preview-report", opts.ReportNamePrefix)
	}
	if opts.Format != "text" {
		t.Errorf("Format = %q, want text", opts.Format)
	}
	if err := opts.Validate(); err != nil {
		t.Errorf("default cluster options should validate cleanly, got: %v", err)
	}

	// Local mode triggers on --file / -i, --dir / -d, or --stdin.
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"-i file", []string{"-i", "bucket.yaml"}},
		{"repeatable --file", []string{"--file", "a.yaml", "--file", "b.yaml"}},
		{"-d dir", []string{"-d", "./manifests"}},
		{"--stdin", []string{"--stdin"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := parseOptionsForTest(t, tc.args)
			if !o.IsLocalMode() {
				t.Errorf("IsLocalMode() = false for args %v, want true", tc.args)
			}
			if err := o.Validate(); err != nil {
				t.Errorf("Validate() failed for args %v: %v", tc.args, err)
			}
		})
	}
}

func TestOptions_ValidateMutualExclusivityAndErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		args        []string
		wantErrText string
	}{
		// Local mode rejecting cluster-only flags
		{
			name:        "local mode rejects --kubeconfig",
			args:        []string{"-i", "bucket.yaml", "--kubeconfig", "/tmp/kube"},
			wantErrText: "--kubeconfig",
		},
		{
			name:        "local mode rejects --in-cluster",
			args:        []string{"-i", "bucket.yaml", "--in-cluster"},
			wantErrText: "--in-cluster",
		},
		{
			name:        "local mode rejects explicit --report-prefix even when set to default",
			args:        []string{"-i", "bucket.yaml", "--report-prefix", "preview-report"},
			wantErrText: "--report-prefix",
		},
		{
			name:        "local mode rejects -f / --full-report",
			args:        []string{"-i", "bucket.yaml", "-f"},
			wantErrText: "--full-report",
		},
		{
			name:        "local mode rejects both --stdin and -i -",
			args:        []string{"--stdin", "-i", "-"},
			wantErrText: "both --stdin and '-'",
		},
		{
			name:        "local mode rejects invalid --format",
			args:        []string{"-i", "bucket.yaml", "--format", "xml"},
			wantErrText: "invalid --format",
		},
		{
			name:        "local mode rejects invalid --cai-name",
			args:        []string{"-i", "bucket.yaml", "--cai-name", "storage.googleapis.com/my-bucket"},
			wantErrText: "invalid --cai-name",
		},

		// Cluster mode rejecting local-only flags
		{
			name:        "cluster mode rejects --project",
			args:        []string{"--project", "my-project"},
			wantErrText: "--project",
		},
		{
			name:        "cluster mode rejects --cai-name",
			args:        []string{"--cai-name", "//storage.googleapis.com/my-bucket"},
			wantErrText: "--cai-name",
		},
		{
			name:        "cluster mode rejects explicit --format even when set to text",
			args:        []string{"--format", "text"},
			wantErrText: "--format",
		},
		{
			name:        "cluster mode rejects --oauth2-token",
			args:        []string{"--oauth2-token", "sample-token"},
			wantErrText: "--oauth2-token",
		},

		// Numeric validation errors
		{
			name:        "rejects non-positive --timeout",
			args:        []string{"-i", "bucket.yaml", "--timeout", "0"},
			wantErrText: "--timeout",
		},
		{
			name:        "rejects negative --gcp-qps",
			args:        []string{"-i", "bucket.yaml", "-q", "-1"},
			wantErrText: "--gcp-qps",
		},
		{
			name:        "rejects negative --gcp-burst",
			args:        []string{"-i", "bucket.yaml", "-b", "-2"},
			wantErrText: "--gcp-burst",
		},
		{
			name:        "rejects negative --verbose",
			args:        []string{"-i", "bucket.yaml", "-v", "-1"},
			wantErrText: "--verbose",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			opts := parseOptionsForTest(t, tc.args)
			err := opts.Validate()
			if err == nil {
				t.Fatalf("Validate(%v) = nil, want error containing %q", tc.args, tc.wantErrText)
			}
			if !strings.Contains(err.Error(), tc.wantErrText) {
				t.Errorf("Validate(%v) error = %q, want substring %q", tc.args, err.Error(), tc.wantErrText)
			}
		})
	}
}

func TestOptions_ValidLocalModeCombinations(t *testing.T) {
	t.Parallel()

	tests := [][]string{
		{"-i", "bucket.yaml", "--project", "my-project", "--format", "JSON"},
		{"-i", "a.yaml", "-i", "b.yaml", "-n", "team-ns", "--format", "yaml", "-q", "0", "-b", "0"},
		{"-d", "./manifests", "--oauth2-token", "sample-token", "--timeout", "5"},
		{"--stdin", "--cai-name", "//storage.googleapis.com/my-bucket", "--format", "text"},
	}
	for _, args := range tests {
		opts := parseOptionsForTest(t, args)
		if !opts.IsLocalMode() {
			t.Errorf("expected IsLocalMode() == true for %v", args)
		}
		if err := opts.Validate(); err != nil {
			t.Errorf("Validate(%v) unexpected error: %v", args, err)
		}
	}
}
