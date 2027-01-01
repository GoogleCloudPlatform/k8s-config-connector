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

package dialogflowcx

import (
	"context"
	"reflect"
	"testing"

	cxpb "cloud.google.com/go/dialogflow/cx/apiv3/cxpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/dialogflowcx/v1alpha1"
)

func TestIntentAdapter_Export(t *testing.T) {
	ctx := context.Background()

	id := &krm.DialogflowCXIntentIdentity{
		Project:  "test-project",
		Location: "global",
		Agent:    "test-agent",
		Intent:   "test-intent",
	}

	actual := &cxpb.Intent{
		Name:        "projects/test-project/locations/global/agents/test-agent/intents/test-intent",
		DisplayName: "test-display-name",
		Labels: map[string]string{
			"env":  "production",
			"tier": "frontend",
		},
	}

	adapter := &IntentAdapter{
		id:     id,
		actual: actual,
	}

	u, err := adapter.Export(ctx)
	if err != nil {
		t.Fatalf("Export() failed: %v", err)
	}
	if u == nil {
		t.Fatal("Export() returned nil unstructured object")
	}

	if got, want := u.GetName(), id.String(); got != want {
		t.Errorf("GetName() = %q, want %q", got, want)
	}

	if got, want := u.GroupVersionKind(), krm.DialogflowCXIntentGVK; got != want {
		t.Errorf("GroupVersionKind() = %v, want %v", got, want)
	}

	wantLabels := map[string]string{
		"env":  "production",
		"tier": "frontend",
	}
	if got := u.GetLabels(); !reflect.DeepEqual(got, wantLabels) {
		t.Errorf("GetLabels() = %v, want %v", got, wantLabels)
	}
}

func TestIntentAdapter_Export_FindNotCalled(t *testing.T) {
	ctx := context.Background()

	adapter := &IntentAdapter{}
	if _, err := adapter.Export(ctx); err == nil {
		t.Fatal("Export() expected error when Find() not called, got nil")
	}
}
