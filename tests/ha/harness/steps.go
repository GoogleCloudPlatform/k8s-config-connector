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
	"strings"
	"testing"
)

// Steps runs the steps of one suite in order. Every step is a subtest, so that it gets a row
// of its own on TestGrid. A step that needs an earlier step is skipped when that step did not
// pass, which leaves the first failed row as the cause.
type Steps struct {
	t *testing.T
	// names holds every step that was started, in order.
	names []string
	// passed holds the steps that ran to the end without a failure.
	passed map[string]bool
	// assumed holds the groups of steps that an earlier invocation ran.
	assumed map[string]bool
}

// NewSteps returns a step runner for one suite.
func NewSteps(t *testing.T) *Steps {
	return &Steps{t: t, passed: map[string]bool{}, assumed: map[string]bool{}}
}

// Assume treats the steps of a group as passed. It is for an invocation that continues where
// an earlier one stopped. A group is named by its prefix, such as "bringup/".
func (s *Steps) Assume(group string) {
	s.assumed[group] = true
}

// Run executes fn as the subtest name. needs lists the steps that must have passed before; an
// entry that ends in "/" stands for every earlier step of that group.
func (s *Steps) Run(name string, needs []string, fn func(t *testing.T)) {
	missing := s.missing(needs)
	s.names = append(s.names, name)
	s.t.Run(name, func(t *testing.T) {
		if missing != "" {
			t.Skipf("not run: step %q did not pass", missing)
		}
		fn(t)
		// Not reached when fn stops the step with t.Fatal or t.Skip.
		s.passed[name] = !t.Failed()
	})
}

// missing returns the first needed step that did not pass, or "".
func (s *Steps) missing(needs []string) string {
	for _, need := range needs {
		if !strings.HasSuffix(need, "/") {
			if !s.passed[need] {
				return need
			}
			continue
		}
		if s.assumed[need] {
			continue
		}
		for _, name := range s.names {
			if strings.HasPrefix(name, need) && !s.passed[name] {
				return name
			}
		}
	}
	return ""
}
