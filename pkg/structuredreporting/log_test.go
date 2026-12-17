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

package structuredreporting

import (
	"context"
	"strings"
	"testing"

	"github.com/go-logr/logr/funcr"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

func TestLogFieldUpdatesOnDiff(t *testing.T) {
	tests := []struct {
		name       string
		diff       *Diff
		wantLog    bool
		wantFields string
	}{
		{
			name: "nil diff",
		},
		{
			name: "new object",
			diff: &Diff{IsNewObject: true},
		},
		{
			name: "empty diff",
			diff: &Diff{},
		},
		{
			name:       "non-empty diff",
			diff:       &Diff{Fields: []DiffField{{ID: "description"}}},
			wantLog:    true,
			wantFields: `"changedFields"=["description"]`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var logs []string
			logger := funcr.New(func(prefix, args string) {
				logs = append(logs, prefix+args)
			}, funcr.Options{})
			ctx := log.IntoContext(context.Background(), logger)

			(&LogFieldUpdates{}).OnDiff(ctx, tt.diff)

			if gotLog := len(logs) != 0; gotLog != tt.wantLog {
				t.Fatalf("got log=%t (%v), want %t", gotLog, logs, tt.wantLog)
			}
			if tt.wantLog {
				if !strings.Contains(logs[0], "detected changes to fields; triggering update") {
					t.Errorf("unexpected log message: %q", logs[0])
				}
				if !strings.Contains(logs[0], tt.wantFields) {
					t.Errorf("log %q does not contain %q", logs[0], tt.wantFields)
				}
			}
		})
	}
}
