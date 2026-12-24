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

package e2e

type ScenarioOptions struct {
	TestPause   bool
	TestAcquire bool

	// FallbackToOldController indicates whether to fallback to the old (terraform or DCL) controller during the test.
	// We will t.Skip if there is no old controller.
	FallbackToOldController bool

	// ForceDirectController indicates whether to force the direct controller during the test.
	// If there is no direct controller for the resource, we will simply run with the controller we have.
	// TODO: Ideally we would always set this.
	ForceDirectController bool
}
