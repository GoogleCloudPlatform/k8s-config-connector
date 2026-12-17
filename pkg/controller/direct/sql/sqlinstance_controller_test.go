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

package sql

import (
	"testing"
	"time"

	api "google.golang.org/api/sqladmin/v1beta4"
)

func TestStripExpiredAuthorizedNetworks(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	pastTime := "2026-05-31T12:00:00Z"
	futureTime := "2026-06-02T12:00:00Z"

	t.Run("Mixed expired, valid, and nil entries", func(t *testing.T) {
		t.Parallel()

		instance := &api.DatabaseInstance{
			Settings: &api.Settings{
				IpConfiguration: &api.IpConfiguration{
					AuthorizedNetworks: []*api.AclEntry{
						nil,
						{Name: "expired1", Value: "1.1.1.1", ExpirationTime: pastTime},
						{Name: "valid1", Value: "2.2.2.2", ExpirationTime: futureTime},
						{Name: "valid2", Value: "3.3.3.3"},
					},
				},
			},
		}

		stripped := stripExpiredAuthorizedNetworks(instance, now)

		if len(stripped) != 1 {
			t.Fatalf("expected 1 stripped entry, got %d (%v)", len(stripped), stripped)
		}
		expectedStripped := "expired1 (1.1.1.1)"
		if stripped[0] != expectedStripped {
			t.Errorf("expected stripped entry %q, got %q", expectedStripped, stripped[0])
		}

		remaining := instance.Settings.IpConfiguration.AuthorizedNetworks
		if len(remaining) != 2 {
			t.Fatalf("expected 2 remaining entries, got %d", len(remaining))
		}
		if remaining[0].Name != "valid1" || remaining[1].Name != "valid2" {
			t.Errorf("unexpected remaining entries: %v", remaining)
		}
	})

	t.Run("Malformed ExpirationTime is kept", func(t *testing.T) {
		t.Parallel()

		instance := &api.DatabaseInstance{
			Settings: &api.Settings{
				IpConfiguration: &api.IpConfiguration{
					AuthorizedNetworks: []*api.AclEntry{
						{Name: "malformed", Value: "1.2.3.4", ExpirationTime: "not-a-timestamp"},
					},
				},
			},
		}

		stripped := stripExpiredAuthorizedNetworks(instance, now)

		if len(stripped) != 0 {
			t.Errorf("expected 0 stripped entries for malformed ExpirationTime, got %d (%v)", len(stripped), stripped)
		}
		if len(instance.Settings.IpConfiguration.AuthorizedNetworks) != 1 {
			t.Errorf("expected malformed entry to be kept, but it was stripped")
		}
	})

	t.Run("No entries expired", func(t *testing.T) {
		t.Parallel()

		originalNetworks := []*api.AclEntry{
			{Name: "valid1", Value: "1.1.1.1", ExpirationTime: futureTime},
		}
		instance := &api.DatabaseInstance{
			Settings: &api.Settings{
				IpConfiguration: &api.IpConfiguration{
					AuthorizedNetworks: originalNetworks,
				},
			},
		}

		stripped := stripExpiredAuthorizedNetworks(instance, now)

		if len(stripped) != 0 {
			t.Errorf("expected 0 stripped entries, got %d", len(stripped))
		}
		if len(instance.Settings.IpConfiguration.AuthorizedNetworks) != 1 {
			t.Errorf("expected authorized networks slice to remain intact")
		}
	})

	t.Run("All entries expired", func(t *testing.T) {
		t.Parallel()

		instance := &api.DatabaseInstance{
			Settings: &api.Settings{
				IpConfiguration: &api.IpConfiguration{
					AuthorizedNetworks: []*api.AclEntry{
						{Name: "exp1", Value: "1.1.1.1", ExpirationTime: pastTime},
						{Name: "exp2", Value: "2.2.2.2", ExpirationTime: pastTime},
					},
				},
			},
		}

		stripped := stripExpiredAuthorizedNetworks(instance, now)

		if len(stripped) != 2 {
			t.Errorf("expected 2 stripped entries, got %d", len(stripped))
		}
		if len(instance.Settings.IpConfiguration.AuthorizedNetworks) != 0 {
			t.Errorf("expected remaining authorized networks to be empty, got %d", len(instance.Settings.IpConfiguration.AuthorizedNetworks))
		}
	})

	t.Run("Summary formatting branches", func(t *testing.T) {
		t.Parallel()

		instance := &api.DatabaseInstance{
			Settings: &api.Settings{
				IpConfiguration: &api.IpConfiguration{
					AuthorizedNetworks: []*api.AclEntry{
						{Name: "nameOnly", Value: "", ExpirationTime: pastTime},
						{Name: "", Value: "10.0.0.1", ExpirationTime: pastTime},
						{Name: "", Value: "", ExpirationTime: pastTime},
					},
				},
			},
		}

		stripped := stripExpiredAuthorizedNetworks(instance, now)

		expected := []string{"nameOnly", "10.0.0.1", pastTime}
		if len(stripped) != len(expected) {
			t.Fatalf("expected %d stripped summaries, got %d (%v)", len(expected), len(stripped), stripped)
		}
		for i, exp := range expected {
			if stripped[i] != exp {
				t.Errorf("summary index %d: expected %q, got %q", i, exp, stripped[i])
			}
		}
	})

	t.Run("Nil guards", func(t *testing.T) {
		t.Parallel()

		if stripped := stripExpiredAuthorizedNetworks(nil, now); stripped != nil {
			t.Errorf("expected nil for nil instance")
		}

		instNoSettings := &api.DatabaseInstance{}
		if stripped := stripExpiredAuthorizedNetworks(instNoSettings, now); stripped != nil {
			t.Errorf("expected nil for nil Settings")
		}

		instNoIpConfig := &api.DatabaseInstance{Settings: &api.Settings{}}
		if stripped := stripExpiredAuthorizedNetworks(instNoIpConfig, now); stripped != nil {
			t.Errorf("expected nil for nil IpConfiguration")
		}
	})

	t.Run("Shallow-copies Settings and IpConfiguration to avoid mutating shared pointers when stripping", func(t *testing.T) {
		t.Parallel()

		sharedIpConfig := &api.IpConfiguration{
			AuthorizedNetworks: []*api.AclEntry{
				{Name: "expired", Value: "1.1.1.1", ExpirationTime: pastTime},
			},
		}
		sharedSettings := &api.Settings{
			IpConfiguration: sharedIpConfig,
		}
		actualInstance := &api.DatabaseInstance{
			Settings: sharedSettings,
		}

		desiredInstance := &api.DatabaseInstance{
			Settings: sharedSettings,
		}

		stripped := stripExpiredAuthorizedNetworks(desiredInstance, now)

		if len(stripped) != 1 {
			t.Fatalf("expected 1 stripped entry, got %d", len(stripped))
		}
		if len(sharedIpConfig.AuthorizedNetworks) != 1 {
			t.Errorf("expected shared actual IpConfiguration.AuthorizedNetworks not to be mutated, but length was %d", len(sharedIpConfig.AuthorizedNetworks))
		}
		if desiredInstance.Settings == actualInstance.Settings {
			t.Errorf("expected desiredInstance.Settings to be a new copy, but pointers are equal")
		}
		if desiredInstance.Settings.IpConfiguration == actualInstance.Settings.IpConfiguration {
			t.Errorf("expected desiredInstance.Settings.IpConfiguration to be a new copy, but pointers are equal")
		}
	})
}

func TestIsAuthorizedNetworksUnmanaged(t *testing.T) {
	t.Parallel()

	t.Run("Managed authorizedNetworks", func(t *testing.T) {
		t.Parallel()

		adapter := &sqlInstanceAdapter{
			fieldMeta: map[string]*FieldMetadata{},
		}
		if adapter.isAuthorizedNetworksUnmanaged() {
			t.Errorf("expected isAuthorizedNetworksUnmanaged() to be false when fields are managed")
		}
	})

	t.Run("Unmanaged spec.settings", func(t *testing.T) {
		t.Parallel()

		adapter := &sqlInstanceAdapter{
			fieldMeta: map[string]*FieldMetadata{
				"spec.settings": {isUnmanaged: true},
			},
		}
		if !adapter.isAuthorizedNetworksUnmanaged() {
			t.Errorf("expected isAuthorizedNetworksUnmanaged() to be true when spec.settings is unmanaged")
		}
	})

	t.Run("Unmanaged spec.settings.ipConfiguration", func(t *testing.T) {
		t.Parallel()

		adapter := &sqlInstanceAdapter{
			fieldMeta: map[string]*FieldMetadata{
				"spec.settings.ipConfiguration": {isUnmanaged: true},
			},
		}
		if !adapter.isAuthorizedNetworksUnmanaged() {
			t.Errorf("expected isAuthorizedNetworksUnmanaged() to be true when spec.settings.ipConfiguration is unmanaged")
		}
	})
}
