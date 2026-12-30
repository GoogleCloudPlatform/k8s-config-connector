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

import (
	"strings"
	"testing"

	kccversion "github.com/GoogleCloudPlatform/k8s-config-connector/version"
)

func TestResolveVersion(t *testing.T) {
	embedded := kccversion.GetVersion()
	if embedded == "" {
		t.Fatal("expected embedded version/VERSION to be non-empty")
	}

	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "dev falls back to embedded VERSION", in: "dev", want: embedded},
		{name: "empty falls back to embedded VERSION", in: "", want: embedded},
		{name: "explicit ldflags override is preserved", in: "1.999.0-custom", want: "1.999.0-custom"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := resolveVersion(tc.in); got != tc.want {
				t.Errorf("resolveVersion(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestRootCmdVersionInitialized(t *testing.T) {
	if version == "" || version == "dev" {
		t.Fatalf("expected package version to fall back from %q, got %q", "dev", version)
	}
	if !strings.Contains(rootCmd.Short, version) {
		t.Errorf("rootCmd.Short = %q, expected it to contain %q", rootCmd.Short, version)
	}
	if rootCmd.Long != rootCmd.Short {
		t.Errorf("rootCmd.Long = %q, want %q", rootCmd.Long, rootCmd.Short)
	}
}
