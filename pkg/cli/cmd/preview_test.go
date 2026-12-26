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

package cmd

import "testing"

func TestPreviewCmdNotRewrittenByBulkExportFallback(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{
			name: "cluster preview default",
			args: []string{"config-connector", "preview"},
		},
		{
			name: "local preview with -i shorthand",
			args: []string{"config-connector", "preview", "-i", "bucket.yaml"},
		},
		{
			name: "local preview with --file and --format json",
			args: []string{"config-connector", "preview", "--file", "bucket.yaml", "--project", "my-project", "--format", "json"},
		},
		{
			name: "local preview with --dir and --cai-name",
			args: []string{"config-connector", "preview", "--dir", "./manifests", "--cai-name", "//storage.googleapis.com/my-bucket"},
		},
		{
			name: "local preview with --stdin",
			args: []string{"config-connector", "preview", "--stdin", "--format", "yaml"},
		},
		{
			name: "cluster preview with existing -f and -n shorthands",
			args: []string{"config-connector", "preview", "-f", "-n", "my-ns"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := isLegacyArgs(tc.args); got {
				t.Fatalf("isLegacyArgs(%v) = true, want false so preview command is not rewritten to bulk-export", tc.args)
			}
		})
	}
}

func TestNewPreviewCmd_FlagRegistrationAndCompatibility(t *testing.T) {
	// Must construct without pflag shorthand collision panics.
	cmd := NewPreviewCmd()
	flags := cmd.Flags()

	// Verify all 9 pre-existing flags and their exact shorthands are preserved.
	existing := []struct {
		name      string
		shorthand string
	}{
		{"kubeconfig", ""},
		{"timeout", ""},
		{"report-prefix", ""},
		{"full-report", "f"},
		{"gcp-qps", "q"},
		{"gcp-burst", "b"},
		{"namespace", "n"},
		{"verbose", "v"},
		{"in-cluster", ""},
	}
	for _, want := range existing {
		f := flags.Lookup(want.name)
		if f == nil {
			t.Fatalf("existing flag --%s missing from preview command", want.name)
		}
		if f.Shorthand != want.shorthand {
			t.Errorf("flag --%s shorthand = %q, want %q", want.name, f.Shorthand, want.shorthand)
		}
	}

	// Verify all new local-manifest adoption flags and shorthands are registered cleanly.
	added := []struct {
		name      string
		shorthand string
	}{
		{"file", "i"},
		{"dir", "d"},
		{"stdin", ""},
		{"project", ""},
		{"cai-name", ""},
		{"format", ""},
		{"oauth2-token", ""},
	}
	for _, want := range added {
		f := flags.Lookup(want.name)
		if f == nil {
			t.Fatalf("new flag --%s missing from preview command", want.name)
		}
		if f.Shorthand != want.shorthand {
			t.Errorf("flag --%s shorthand = %q, want %q", want.name, f.Shorthand, want.shorthand)
		}
	}
}
