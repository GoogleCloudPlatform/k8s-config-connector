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

package leaser_test

import (
	"maps"
	"strconv"
	"testing"
	"time"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/label"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/lease/leaser"
)

func TestSoftObtain_NilResourceLabelsDoesNotLeakExternalLabels(t *testing.T) {
	l := &leaser.Leaser{}
	resource := &k8s.Resource{}
	liveLabels := map[string]string{
		"finops":          "team-a",
		"managed-by-cnrm": "true",
	}
	origLiveLabels := maps.Clone(liveLabels)

	if err := l.SoftObtain(resource, liveLabels, "owner-1", 40*time.Minute, 20*time.Minute); err != nil {
		t.Fatalf("SoftObtain unexpected error: %v", err)
	}

	// Verify caller's liveLabels map was not mutated.
	if !maps.Equal(liveLabels, origLiveLabels) {
		t.Errorf("SoftObtain mutated liveLabels: got %v, want %v", liveLabels, origLiveLabels)
	}

	// Verify resource.Labels only received lease keys, never external GCP labels.
	if resource.Labels == nil {
		t.Fatalf("expected resource.Labels to be initialized")
	}
	if _, leaked := resource.Labels["finops"]; leaked {
		t.Errorf("external label 'finops' leaked into resource.Labels: %v", resource.Labels)
	}
	if _, leaked := resource.Labels[label.CnrmManagedKey]; leaked {
		t.Errorf("label %q leaked into resource.Labels: %v", label.CnrmManagedKey, resource.Labels)
	}
	if got := resource.Labels[label.LeaseHolderKey]; got != "owner-1" {
		t.Errorf("resource.Labels[%q] = %q, want %q", label.LeaseHolderKey, got, "owner-1")
	}
	if resource.Labels[label.LeaseExpirationKey] == "" {
		t.Errorf("expected %q to be set in resource.Labels", label.LeaseExpirationKey)
	}
	if len(resource.Labels) != 2 {
		t.Errorf("expected exactly 2 lease keys in resource.Labels, got %v", resource.Labels)
	}
}

func TestSoftObtain_PreservesExistingResourceLabelsAndHandlesNilLiveLabels(t *testing.T) {
	l := &leaser.Leaser{}
	resource := &k8s.Resource{}
	resource.Labels = map[string]string{"app": "web"}

	if err := l.SoftObtain(resource, nil, "owner-1", 40*time.Minute, 20*time.Minute); err != nil {
		t.Fatalf("SoftObtain with nil liveLabels unexpected error: %v", err)
	}
	if resource.Labels["app"] != "web" {
		t.Errorf("existing resource label 'app' lost: %v", resource.Labels)
	}
	if resource.Labels[label.LeaseHolderKey] != "owner-1" {
		t.Errorf("lease holder = %q, want %q", resource.Labels[label.LeaseHolderKey], "owner-1")
	}
	if resource.Labels[label.LeaseExpirationKey] == "" {
		t.Errorf("expected lease expiration to be set")
	}
}

func TestSoftObtain_ContentionAndActiveLeaseRetention(t *testing.T) {
	l := &leaser.Leaser{}
	futureExp := strconv.FormatInt(time.Now().Add(35*time.Minute).Unix(), 10)
	liveLabels := map[string]string{
		"finops":                 "team-a",
		label.LeaseHolderKey:     "owner-1",
		label.LeaseExpirationKey: futureExp,
	}

	// Same owner within renewal window retains existing lease keys without leaking finops.
	sameOwnerRes := &k8s.Resource{}
	if err := l.SoftObtain(sameOwnerRes, liveLabels, "owner-1", 40*time.Minute, 20*time.Minute); err != nil {
		t.Fatalf("SoftObtain for same owner failed: %v", err)
	}
	if _, leaked := sameOwnerRes.Labels["finops"]; leaked {
		t.Errorf("external label leaked on active lease retention: %v", sameOwnerRes.Labels)
	}
	if sameOwnerRes.Labels[label.LeaseHolderKey] != "owner-1" || sameOwnerRes.Labels[label.LeaseExpirationKey] != futureExp {
		t.Errorf("expected retained lease keys, got %v", sameOwnerRes.Labels)
	}

	// Different owner fails while lease is active.
	otherOwnerRes := &k8s.Resource{}
	if err := l.SoftObtain(otherOwnerRes, liveLabels, "owner-2", 40*time.Minute, 20*time.Minute); err == nil {
		t.Fatalf("expected error when acquiring active lease held by another owner")
	}
}
