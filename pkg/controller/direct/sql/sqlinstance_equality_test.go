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
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	computev1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/changecookies"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	api "google.golang.org/api/sqladmin/v1beta4"
	"google.golang.org/protobuf/proto"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/sql/v1beta1"
)

func TestDiffInstances_StrictPointersMatch(t *testing.T) {
	t.Parallel()
	// desired has all optional struct pointers as nil (typical for a minimal KRM spec)
	desired := &api.DatabaseInstance{
		Settings: &api.Settings{},
	}

	// actual has these fields populated with "empty" defaults by the GCP API
	actual := &api.DatabaseInstance{
		DiskEncryptionConfiguration: &api.DiskEncryptionConfiguration{
			Kind: "sql#diskEncryptionConfiguration",
		},
		ReplicaConfiguration: &api.ReplicaConfiguration{
			Kind: "sql#replicaConfiguration",
		},
		ReplicationCluster: &api.ReplicationCluster{},
		Settings: &api.Settings{
			BackupConfiguration: &api.BackupConfiguration{
				Kind: "sql#backupConfiguration",
			},
			DataCacheConfig: &api.DataCacheConfig{},
			IpConfiguration: &api.IpConfiguration{
				Ipv4Enabled: true,
				SslMode:     "ALLOW_UNENCRYPTED_AND_ENCRYPTED",
			},
			LocationPreference: &api.LocationPreference{
				Kind: "sql#locationPreference",
			},
		},
	}

	diff := DiffInstances(desired, actual)

	// We want HasDiff() to be false because these are semantically equivalent.
	// Nil values in desired (KRM) should match default/empty values in actual (GCP).
	if diff.HasDiff() {
		t.Errorf("DiffInstances() identified unexpected diffs: %v", diff.Fields)
	}
}

func TestDiffInstances_NilSettings(t *testing.T) {
	t.Parallel()
	// desired has Settings as nil
	desired := &api.DatabaseInstance{
		Settings: nil,
	}

	// actual has Settings as an empty object
	actual := &api.DatabaseInstance{
		Settings: &api.Settings{},
	}

	diff := DiffInstances(desired, actual)

	if diff.HasDiff() {
		t.Errorf("DiffInstances() identified unexpected diffs when Settings is nil in desired: %v", diff.Fields)
	}
}

func TestDiffInstances_NilUserLabels(t *testing.T) {
	t.Parallel()
	// desired has nil UserLabels
	desired := &api.DatabaseInstance{
		Settings: &api.Settings{
			UserLabels: nil,
		},
	}

	// actual has an empty UserLabels map
	actual := &api.DatabaseInstance{
		Settings: &api.Settings{
			UserLabels: map[string]string{},
		},
	}

	diff := DiffInstances(desired, actual)

	if diff.HasDiff() {
		t.Errorf("DiffInstances() identified unexpected diffs when UserLabels is nil in desired: %v", diff.Fields)
	}
}

func TestDiffInstances_AuthorizedNetworksSorting(t *testing.T) {
	t.Parallel()
	desired := &api.DatabaseInstance{
		Settings: &api.Settings{
			IpConfiguration: &api.IpConfiguration{
				AuthorizedNetworks: []*api.AclEntry{
					{Name: "b", Value: "2.2.2.2"},
					{Name: "a", Value: "1.1.1.1"},
					{Name: "", Value: "4.4.4.4"},
					{Name: "", Value: "3.3.3.3"},
				},
			},
		},
	}

	actual := &api.DatabaseInstance{
		Settings: &api.Settings{
			IpConfiguration: &api.IpConfiguration{
				AuthorizedNetworks: []*api.AclEntry{
					{Name: "", Value: "3.3.3.3"},
					{Name: "a", Value: "1.1.1.1"},
					{Name: "b", Value: "2.2.2.2"},
					{Name: "", Value: "4.4.4.4"},
				},
			},
		},
	}

	diff := DiffInstances(desired, actual)

	if diff.HasDiff() {
		t.Errorf("DiffInstances() identified unexpected diffs due to AuthorizedNetworks sorting: %v", diff.Fields)
	}
}

func TestDiffInstances_DatabaseFlagsSorting(t *testing.T) {
	t.Parallel()
	desired := &api.DatabaseInstance{
		Settings: &api.Settings{
			DatabaseFlags: []*api.DatabaseFlags{
				{Name: "b", Value: "v2"},
				{Name: "a", Value: "v1"},
			},
		},
	}

	actual := &api.DatabaseInstance{
		Settings: &api.Settings{
			DatabaseFlags: []*api.DatabaseFlags{
				{Name: "a", Value: "v1"},
				{Name: "b", Value: "v2"},
			},
		},
	}

	diff := DiffInstances(desired, actual)

	if diff.HasDiff() {
		t.Errorf("DiffInstances() identified unexpected diffs due to DatabaseFlags sorting: %v", diff.Fields)
	}
}

func TestDiffInstances_UserLabelsDiff(t *testing.T) {
	t.Parallel()
	desired := &api.DatabaseInstance{
		Settings: &api.Settings{
			UserLabels: map[string]string{
				"key1": "val1",
				"key2": "val2-changed",
				"key3": "val3-new",
			},
		},
	}

	actual := &api.DatabaseInstance{
		Settings: &api.Settings{
			UserLabels: map[string]string{
				"key1": "val1",
				"key2": "val2",
				"key4": "val4-removed",
			},
		},
	}

	diff := DiffInstances(desired, actual)

	if !diff.HasDiff() {
		t.Errorf("DiffInstances() expected diffs, but got none")
	}

	expectedDiffs := map[string]struct {
		Old any
		New any
	}{
		".settings.userLabels[*\"key2\"]": {Old: "val2", New: "val2-changed"},
		".settings.userLabels[+\"key3\"]": {Old: nil, New: "val3-new"},
		".settings.userLabels[-\"key4\"]": {Old: "val4-removed", New: nil},
	}

	if len(diff.Fields) != len(expectedDiffs) {
		t.Fatalf("DiffInstances() expected %d diffs, got %d. Fields: %v", len(expectedDiffs), len(diff.Fields), diff.Fields)
	}

	for _, field := range diff.Fields {
		expected, ok := expectedDiffs[field.ID]
		if !ok {
			t.Errorf("Unexpected diff field ID %q", field.ID)
			continue
		}
		if field.Old != expected.Old {
			t.Errorf("For field %q, expected Old=%v, got %v", field.ID, expected.Old, field.Old)
		}
		if field.New != expected.New {
			t.Errorf("For field %q, expected New=%v, got %v", field.ID, expected.New, field.New)
		}
	}
}

func TestDiffInstances_AvailabilityTypeCasing(t *testing.T) {
	desired := &api.DatabaseInstance{
		Settings: &api.Settings{
			AvailabilityType: "Zonal",
		},
	}

	actual := &api.DatabaseInstance{
		Settings: &api.Settings{
			AvailabilityType: "ZONAL",
		},
	}

	diff := DiffInstances(desired, actual)

	if diff.HasDiff() {
		t.Errorf("DiffInstances() expected no diffs, but got: %v", diff.Fields)
	}
}

func TestDiffInstances_ServerCa_NoDiff(t *testing.T) {
	t.Parallel()
	desired := &api.DatabaseInstance{
		Settings: &api.Settings{
			IpConfiguration: &api.IpConfiguration{
				ServerCaMode:                  "CUSTOMER_MANAGED_CAS_CA",
				ServerCaPool:                  "projects/test-project/locations/us-central1/caPools/my-ca-pool",
				CustomSubjectAlternativeNames: []string{"a.example.com", "b.example.com"},
			},
		},
	}

	actual := &api.DatabaseInstance{
		Settings: &api.Settings{
			IpConfiguration: &api.IpConfiguration{
				ServerCaMode:                  "CUSTOMER_MANAGED_CAS_CA",
				ServerCaPool:                  "projects/test-project/locations/us-central1/caPools/my-ca-pool",
				CustomSubjectAlternativeNames: []string{"a.example.com", "b.example.com"},
			},
		},
	}

	diff := DiffInstances(desired, actual)

	if diff.HasDiff() {
		t.Errorf("DiffInstances() expected no diffs for matching Server CA and SANs, but got: %v", diff.Fields)
	}
}

func TestDiffInstances_ServerCa_DefaultNoDiff(t *testing.T) {
	t.Parallel()
	// Unset serverCaMode in KRM should adopt the live value from actual and produce no diff.
	actual := &api.DatabaseInstance{
		Settings: &api.Settings{
			BackupConfiguration: &api.BackupConfiguration{},
			IpConfiguration: &api.IpConfiguration{
				Ipv4Enabled:  true,
				SslMode:      "ALLOW_UNENCRYPTED_AND_ENCRYPTED",
				ServerCaMode: "GOOGLE_MANAGED_INTERNAL_CA",
			},
		},
	}

	krmObj := &krm.SQLInstance{
		Spec: krm.SQLInstanceSpec{
			Settings: krm.InstanceSettings{
				IpConfiguration: &krm.InstanceIpConfiguration{},
			},
		},
	}

	desired, err := SQLInstanceKRMToGCP(krmObj, actual, nil)
	if err != nil {
		t.Fatalf("SQLInstanceKRMToGCP() failed: %v", err)
	}

	diff := DiffIpConfiguration(desired.Settings.IpConfiguration, actual.Settings.IpConfiguration)

	if diff.HasDiff() {
		t.Errorf("DiffInstances() expected no diffs for default GOOGLE_MANAGED_INTERNAL_CA, but got: %v", diff.Fields)
	}
}

func TestDiffInstances_ServerCa_WithDiff(t *testing.T) {
	t.Parallel()
	desired := &api.DatabaseInstance{
		Settings: &api.Settings{
			IpConfiguration: &api.IpConfiguration{
				ServerCaMode:                  "CUSTOMER_MANAGED_CAS_CA",
				ServerCaPool:                  "projects/test-project/locations/us-central1/caPools/pool-2",
				CustomSubjectAlternativeNames: []string{"c.example.com", "a.example.com"},
			},
		},
	}

	actual := &api.DatabaseInstance{
		Settings: &api.Settings{
			IpConfiguration: &api.IpConfiguration{
				ServerCaMode:                  "GOOGLE_MANAGED_CAS_CA",
				ServerCaPool:                  "projects/test-project/locations/us-central1/caPools/pool-1",
				CustomSubjectAlternativeNames: []string{"b.example.com", "a.example.com"},
			},
		},
	}

	diff := DiffInstances(desired, actual)

	if !diff.HasDiff() {
		t.Fatalf("DiffInstances() expected diffs, but got none")
	}

	expectedDiffs := map[string]struct {
		Old any
		New any
	}{
		".settings.ipConfiguration.serverCaMode":                  {Old: "GOOGLE_MANAGED_CAS_CA", New: "CUSTOMER_MANAGED_CAS_CA"},
		".settings.ipConfiguration.serverCaPool":                  {Old: "projects/test-project/locations/us-central1/caPools/pool-1", New: "projects/test-project/locations/us-central1/caPools/pool-2"},
		".settings.ipConfiguration.customSubjectAlternativeNames": {Old: []string{"b.example.com", "a.example.com"}, New: []string{"c.example.com", "a.example.com"}},
	}

	if len(diff.Fields) != len(expectedDiffs) {
		t.Fatalf("DiffInstances() expected %d diffs, got %d. Fields: %v", len(expectedDiffs), len(diff.Fields), diff.Fields)
	}

	for _, field := range diff.Fields {
		expected, ok := expectedDiffs[field.ID]
		if !ok {
			t.Errorf("Unexpected diff field ID %q", field.ID)
			continue
		}
		if !reflect.DeepEqual(field.Old, expected.Old) {
			t.Errorf("For field %q, expected Old=%v, got %v", field.ID, expected.Old, field.Old)
		}
		if !reflect.DeepEqual(field.New, expected.New) {
			t.Errorf("For field %q, expected New=%v, got %v", field.ID, expected.New, field.New)
		}
	}
}

func TestDiffInstances_ServerCa_CustomSANs_OrderIndependent(t *testing.T) {
	t.Parallel()
	desired := &api.DatabaseInstance{
		Settings: &api.Settings{
			IpConfiguration: &api.IpConfiguration{
				CustomSubjectAlternativeNames: []string{"a.example.com", "b.example.com", "c.example.com"},
			},
		},
	}

	actual := &api.DatabaseInstance{
		Settings: &api.Settings{
			IpConfiguration: &api.IpConfiguration{
				CustomSubjectAlternativeNames: []string{"c.example.com", "a.example.com", "b.example.com"},
			},
		},
	}

	diff := DiffInstances(desired, actual)

	if diff.HasDiff() {
		t.Errorf("DiffInstances() expected no diffs for re-ordered SANs, but got: %v", diff.Fields)
	}
}

func TestDiffInstances_ServerCaPool_PrefixNormalization(t *testing.T) {
	t.Parallel()
	desired := &api.DatabaseInstance{
		Settings: &api.Settings{
			IpConfiguration: &api.IpConfiguration{
				ServerCaPool: "projects/test-project/locations/us-central1/caPools/my-ca-pool",
			},
		},
	}

	actual := &api.DatabaseInstance{
		Settings: &api.Settings{
			IpConfiguration: &api.IpConfiguration{
				ServerCaPool: "//privateca.googleapis.com/projects/test-project/locations/us-central1/caPools/my-ca-pool",
			},
		},
	}

	diff := DiffInstances(desired, actual)

	if diff.HasDiff() {
		t.Errorf("DiffInstances() expected no diffs for normalized CA pool prefixes, but got: %v", diff.Fields)
	}
}

func TestToProto_PreservesServerCaFields(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	adapter := &sqlInstanceAdapter{}

	base := &api.DatabaseInstance{
		Name: "my-instance",
		Settings: &api.Settings{
			IpConfiguration: &api.IpConfiguration{
				ServerCaMode:                  "CUSTOMER_MANAGED_CAS_CA",
				ServerCaPool:                  "projects/test-project/locations/us-central1/caPools/pool-1",
				CustomSubjectAlternativeNames: []string{"db.example.com"},
			},
		},
	}
	updated := &api.DatabaseInstance{
		Name: "my-instance",
		Settings: &api.Settings{
			IpConfiguration: &api.IpConfiguration{
				ServerCaMode:                  "CUSTOMER_MANAGED_CAS_CA",
				ServerCaPool:                  "projects/test-project/locations/us-central1/caPools/pool-2",
				CustomSubjectAlternativeNames: []string{"db.example.com", "db-replica.example.com"},
			},
		},
	}

	baseProto, err := adapter.toProto(ctx, base)
	if err != nil {
		t.Fatalf("toProto(base) failed: %v", err)
	}
	updatedProto, err := adapter.toProto(ctx, updated)
	if err != nil {
		t.Fatalf("toProto(updated) failed: %v", err)
	}

	if got := baseProto.GetSettings().GetIpConfiguration().GetServerCaMode(); got != "CUSTOMER_MANAGED_CAS_CA" {
		t.Errorf("expected ServerCaMode CUSTOMER_MANAGED_CAS_CA, got %q", got)
	}
	if got := baseProto.GetSettings().GetIpConfiguration().GetServerCaPool(); got != "projects/test-project/locations/us-central1/caPools/pool-1" {
		t.Errorf("expected ServerCaPool pool-1, got %q", got)
	}
	if got := baseProto.GetSettings().GetIpConfiguration().GetCustomSubjectAlternativeNames(); !reflect.DeepEqual(got, []string{"db.example.com"}) {
		t.Errorf("expected CustomSubjectAlternativeNames [db.example.com], got %v", got)
	}

	cookie1, err := changecookies.ComputeChangeCookie(baseProto, baseProto)
	if err != nil {
		t.Fatalf("ComputeChangeCookie(base) failed: %v", err)
	}
	cookie2, err := changecookies.ComputeChangeCookie(updatedProto, baseProto)
	if err != nil {
		t.Fatalf("ComputeChangeCookie(updated) failed: %v", err)
	}
	if cookie1 == cookie2 {
		t.Errorf("expected change cookie to differ when serverCaPool and customSubjectAlternativeNames change, got identical cookie %q", cookie1)
	}
}

type mockOperation struct {
	cookieResult bool
}

func (m *mockOperation) UpdateStatus(ctx context.Context, typedStatus any, readyCondition *v1alpha1.Condition) error {
	return nil
}
func (m *mockOperation) RequestRequeue() {}
func (m *mockOperation) SetLastModifiedCookie(ctx context.Context, desired, actual proto.Message) error {
	return nil
}
func (m *mockOperation) CompareLastModifiedCookie(desired, actual proto.Message) (bool, error) {
	return m.cookieResult, nil
}
func (m *mockOperation) SetMBUR(ctx context.Context, computeMBUR func() (string, error)) error {
	return nil
}
func (m *mockOperation) CompareMBUR(computeMBUR func() (string, error)) (bool, error) {
	return false, nil
}

func TestCompareLastModifiedCookie_DatabaseVersionUnmodeledEnum(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	// 1. Verify that unmodeled database versions (e.g. POSTGRES_UNKNOWN_1 and POSTGRES_UNKNOWN_2)
	// both unmarshal to SQL_DATABASE_VERSION_UNSPECIFIED (0) in toProto,
	// demonstrating that changecookies proto hashing alone produces colliding cookies.
	adapter := &sqlInstanceAdapter{}
	settings := &api.Settings{
		Tier: "db-custom-2-7680",
		BackupConfiguration: &api.BackupConfiguration{
			Enabled: true,
		},
		IpConfiguration:    &api.IpConfiguration{},
		LocationPreference: &api.LocationPreference{},
	}
	unknown1GCP := &api.DatabaseInstance{
		Name:            "test-instance",
		DatabaseVersion: "POSTGRES_UNKNOWN_1",
		Settings:        settings,
	}
	unknown2GCP := &api.DatabaseInstance{
		Name:            "test-instance",
		DatabaseVersion: "POSTGRES_UNKNOWN_2",
		Settings:        settings,
	}

	unknown1Proto, err := adapter.toProto(ctx, unknown1GCP)
	if err != nil {
		t.Fatalf("toProto(unknown1) failed: %v", err)
	}
	unknown2Proto, err := adapter.toProto(ctx, unknown2GCP)
	if err != nil {
		t.Fatalf("toProto(unknown2) failed: %v", err)
	}

	cookie1, err := changecookies.ComputeChangeCookie(unknown1Proto, unknown1Proto)
	if err != nil {
		t.Fatalf("ComputeChangeCookie(unknown1) failed: %v", err)
	}
	cookie2, err := changecookies.ComputeChangeCookie(unknown2Proto, unknown1Proto)
	if err != nil {
		t.Fatalf("ComputeChangeCookie(unknown2, unknown1) failed: %v", err)
	}
	if cookie1 != cookie2 {
		t.Fatalf("expected colliding cookies due to unmodeled enum, but cookies differed: %q vs %q", cookie1, cookie2)
	}

	// 2. Verify that adapter.CompareLastModifiedCookie detects the version change
	// and returns false even when op.CompareLastModifiedCookie returns true.
	mockOp := &mockOperation{cookieResult: true}

	unknown2Desired := &krm.SQLInstance{
		Spec: krm.SQLInstanceSpec{
			DatabaseVersion: direct.LazyPtr("POSTGRES_UNKNOWN_2"),
			Settings: krm.InstanceSettings{
				Tier: "db-custom-2-7680",
			},
		},
	}
	adapter.desired = unknown2Desired

	// When actual is POSTGRES_UNKNOWN_1 and desired is POSTGRES_UNKNOWN_2, CompareLastModifiedCookie must return false.
	upToDate, err := adapter.CompareLastModifiedCookie(ctx, mockOp, unknown1GCP)
	if err != nil {
		t.Fatalf("CompareLastModifiedCookie failed: %v", err)
	}
	if upToDate {
		t.Errorf("expected CompareLastModifiedCookie to return false when databaseVersion differs (POSTGRES_UNKNOWN_1 vs POSTGRES_UNKNOWN_2), got true")
	}

	// When actual matches desired (POSTGRES_UNKNOWN_2 vs POSTGRES_UNKNOWN_2), CompareLastModifiedCookie must return true.
	upToDate, err = adapter.CompareLastModifiedCookie(ctx, mockOp, unknown2GCP)
	if err != nil {
		t.Fatalf("CompareLastModifiedCookie failed: %v", err)
	}
	if !upToDate {
		t.Errorf("expected CompareLastModifiedCookie to return true when databaseVersion matches, got false")
	}

	// When actual is POSTGRES_17 and desired is POSTGRES_18, CompareLastModifiedCookie must return false.
	pg17GCP := &api.DatabaseInstance{
		Name:            "test-instance",
		DatabaseVersion: "POSTGRES_17",
		Settings:        settings,
	}
	pg18GCP := &api.DatabaseInstance{
		Name:            "test-instance",
		DatabaseVersion: "POSTGRES_18",
		Settings:        settings,
	}
	pg18Desired := &krm.SQLInstance{
		Spec: krm.SQLInstanceSpec{
			DatabaseVersion: direct.LazyPtr("POSTGRES_18"),
			Settings: krm.InstanceSettings{
				Tier: "db-custom-2-7680",
			},
		},
	}
	adapter.desired = pg18Desired
	upToDate, err = adapter.CompareLastModifiedCookie(ctx, mockOp, pg17GCP)
	if err != nil {
		t.Fatalf("CompareLastModifiedCookie failed: %v", err)
	}
	if upToDate {
		t.Errorf("expected CompareLastModifiedCookie to return false when databaseVersion differs (POSTGRES_17 vs POSTGRES_18), got true")
	}
	upToDate, err = adapter.CompareLastModifiedCookie(ctx, mockOp, pg18GCP)
	if err != nil {
		t.Fatalf("CompareLastModifiedCookie failed: %v", err)
	}
	if !upToDate {
		t.Errorf("expected CompareLastModifiedCookie to return true when databaseVersion matches, got false")
	}

	// When actual is POSTGRES_16 (modeled) and desired is POSTGRES_17 (unmodeled), CompareLastModifiedCookie must return false.
	pg16GCP := &api.DatabaseInstance{
		Name:            "test-instance",
		DatabaseVersion: "POSTGRES_16",
		Settings:        settings,
	}
	pg17Desired := &krm.SQLInstance{
		Spec: krm.SQLInstanceSpec{
			DatabaseVersion: direct.LazyPtr("POSTGRES_17"),
			Settings: krm.InstanceSettings{
				Tier: "db-custom-2-7680",
			},
		},
	}
	adapter.desired = pg17Desired
	upToDate, err = adapter.CompareLastModifiedCookie(ctx, mockOp, pg16GCP)
	if err != nil {
		t.Fatalf("CompareLastModifiedCookie failed: %v", err)
	}
	if upToDate {
		t.Errorf("expected CompareLastModifiedCookie to return false when databaseVersion differs (POSTGRES_16 vs POSTGRES_17), got true")
	}

	// When desired.Spec.DatabaseVersion is nil, CompareLastModifiedCookie should defer to cookie comparison.
	nilVersionDesired := &krm.SQLInstance{
		Spec: krm.SQLInstanceSpec{
			Settings: krm.InstanceSettings{
				Tier: "db-custom-2-7680",
			},
		},
	}
	adapter.desired = nilVersionDesired
	upToDate, err = adapter.CompareLastModifiedCookie(ctx, mockOp, pg18GCP)
	if err != nil {
		t.Fatalf("CompareLastModifiedCookie failed: %v", err)
	}
	if !upToDate {
		t.Errorf("expected CompareLastModifiedCookie to return true when databaseVersion is nil and cookie matches, got false")
	}
}

func TestDiffAclEntryListsAt_ExpiredEntries(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	pastTime := "2026-05-31T12:00:00Z"
	nowTimeStr := "2026-06-01T12:00:00Z"
	futureTime1 := "2026-06-02T12:00:00Z"
	futureTime2 := "2026-06-03T12:00:00Z"
	futureTimeOffset := "2026-06-02T14:00:00+02:00"
	futureTimeWithMillis := "2026-06-02T12:00:00.000Z"

	t.Run("Expired entry in desired and omitted in actual", func(t *testing.T) {
		t.Parallel()

		desired := []*api.AclEntry{
			{Name: "expired", Value: "1.2.3.4", ExpirationTime: pastTime},
		}
		var actual []*api.AclEntry

		diff := diffAclEntryListsAt(desired, actual, now)

		if diff.HasDiff() {
			t.Errorf("expected no diff for expired entry in desired, got: %v", diff.Fields)
		}
	})

	t.Run("Expired entry present only in actual and omitted in desired", func(t *testing.T) {
		t.Parallel()

		var desired []*api.AclEntry
		actual := []*api.AclEntry{
			{Name: "expired", Value: "1.2.3.4", ExpirationTime: pastTime},
		}

		diff := diffAclEntryListsAt(desired, actual, now)

		if diff.HasDiff() {
			t.Errorf("expected no diff for expired entry omitted in desired, got: %v", diff.Fields)
		}
	})

	t.Run("Expired entry present in both desired and actual", func(t *testing.T) {
		t.Parallel()

		desired := []*api.AclEntry{
			{Name: "expired", Value: "1.2.3.4", ExpirationTime: pastTime},
		}
		actual := []*api.AclEntry{
			{Name: "expired", Value: "1.2.3.4", ExpirationTime: pastTime},
		}

		diff := diffAclEntryListsAt(desired, actual, now)

		if diff.HasDiff() {
			t.Errorf("expected no diff for expired entry present in both, got: %v", diff.Fields)
		}
	})

	t.Run("Future entry in desired and omitted in actual", func(t *testing.T) {
		t.Parallel()

		desired := []*api.AclEntry{
			{Name: "future", Value: "1.2.3.4", ExpirationTime: futureTime1},
		}
		var actual []*api.AclEntry

		diff := diffAclEntryListsAt(desired, actual, now)

		if !diff.HasDiff() {
			t.Errorf("expected diff for future entry omitted in actual, got no diff")
		}
	})

	t.Run("Mix of expired and non-expired entries with nil elements", func(t *testing.T) {
		t.Parallel()

		desired := []*api.AclEntry{
			nil,
			{Name: "expired", Value: "1.1.1.1", ExpirationTime: pastTime},
			{Name: "validNoExp", Value: "3.3.3.3"},
			{Name: "valid", Value: "2.2.2.2", ExpirationTime: futureTime1},
		}
		actual := []*api.AclEntry{
			{Name: "valid", Value: "2.2.2.2", ExpirationTime: futureTime1},
			nil,
			{Name: "validNoExp", Value: "3.3.3.3"},
		}

		diff := diffAclEntryListsAt(desired, actual, now)

		if diff.HasDiff() {
			t.Errorf("expected no diff for mix of expired, nil, and matching non-expired entries, got: %v", diff.Fields)
		}
	})

	t.Run("Exact boundary expTime == now is active and not expired", func(t *testing.T) {
		t.Parallel()

		desired := []*api.AclEntry{
			{Name: "boundary", Value: "1.2.3.4", ExpirationTime: nowTimeStr},
		}
		var actual []*api.AclEntry

		diff := diffAclEntryListsAt(desired, actual, now)

		if !diff.HasDiff() {
			t.Errorf("expected diff for boundary entry (expTime == now is active), got no diff")
		}
	})

	t.Run("Malformed/unparseable expirationTime in desired", func(t *testing.T) {
		t.Parallel()

		desired := []*api.AclEntry{
			{Name: "invalid", Value: "1.2.3.4", ExpirationTime: "invalid-timestamp"},
		}
		var actual []*api.AclEntry

		diff := diffAclEntryListsAt(desired, actual, now)

		if !diff.HasDiff() {
			t.Errorf("expected diff for malformed expirationTime in desired, got no diff")
		}
	})

	t.Run("Equivalent non-expired RFC 3339 timestamps in different formats", func(t *testing.T) {
		t.Parallel()

		desired := []*api.AclEntry{
			{Name: "valid", Value: "2.2.2.2", ExpirationTime: futureTimeOffset},
		}
		actual := []*api.AclEntry{
			{Name: "valid", Value: "2.2.2.2", ExpirationTime: futureTime1},
		}

		diff := diffAclEntryListsAt(desired, actual, now)

		if diff.HasDiff() {
			t.Errorf("expected no diff for equivalent timestamps in different formats, got: %v", diff.Fields)
		}
	})

	t.Run("Fractional trailing zeros in RFC 3339 timestamps", func(t *testing.T) {
		t.Parallel()

		desired := []*api.AclEntry{
			{Name: "valid", Value: "2.2.2.2", ExpirationTime: futureTimeWithMillis},
		}
		actual := []*api.AclEntry{
			{Name: "valid", Value: "2.2.2.2", ExpirationTime: futureTime1},
		}

		diff := diffAclEntryListsAt(desired, actual, now)

		if diff.HasDiff() {
			t.Errorf("expected no diff for timestamps with fractional trailing zeros, got: %v", diff.Fields)
		}
	})

	t.Run("Non-equal valid future timestamps", func(t *testing.T) {
		t.Parallel()

		desired := []*api.AclEntry{
			{Name: "valid", Value: "2.2.2.2", ExpirationTime: futureTime1},
		}
		actual := []*api.AclEntry{
			{Name: "valid", Value: "2.2.2.2", ExpirationTime: futureTime2},
		}

		diff := diffAclEntryListsAt(desired, actual, now)

		if !diff.HasDiff() {
			t.Errorf("expected diff for non-equal valid future timestamps, got no diff")
		}
	})

	t.Run("Adding or removing expirationTime", func(t *testing.T) {
		t.Parallel()

		desired := []*api.AclEntry{
			{Name: "valid", Value: "2.2.2.2", ExpirationTime: futureTime1},
		}
		actual := []*api.AclEntry{
			{Name: "valid", Value: "2.2.2.2", ExpirationTime: ""},
		}

		diff := diffAclEntryListsAt(desired, actual, now)

		if !diff.HasDiff() {
			t.Errorf("expected diff when adding/removing expirationTime, got no diff")
		}
	})
}

func TestDiffConnectionPoolConfig(t *testing.T) {
	t.Parallel()

	t.Run("nil desired and nil actual", func(t *testing.T) {
		t.Parallel()
		diff := DiffConnectionPoolConfig(nil, nil)
		if diff.HasDiff() {
			t.Errorf("expected no diff, got: %v", diff.Fields)
		}
	})

	t.Run("nil desired and disabled actual", func(t *testing.T) {
		t.Parallel()
		actual := &api.ConnectionPoolConfig{
			ConnectionPoolingEnabled: false,
		}
		diff := DiffConnectionPoolConfig(nil, actual)
		if diff.HasDiff() {
			t.Errorf("expected no diff, got: %v", diff.Fields)
		}
	})

	t.Run("desired enabled vs actual disabled", func(t *testing.T) {
		t.Parallel()
		desired := &api.ConnectionPoolConfig{
			ConnectionPoolingEnabled: true,
		}
		actual := &api.ConnectionPoolConfig{
			ConnectionPoolingEnabled: false,
		}
		diff := DiffConnectionPoolConfig(desired, actual)
		if !diff.HasDiff() {
			t.Errorf("expected diff, got none")
		}
	})

	t.Run("flags order independent", func(t *testing.T) {
		t.Parallel()
		desired := &api.ConnectionPoolConfig{
			ConnectionPoolingEnabled: true,
			Flags: []*api.ConnectionPoolFlags{
				{Name: "b", Value: "2"},
				{Name: "a", Value: "1"},
			},
		}
		actual := &api.ConnectionPoolConfig{
			ConnectionPoolingEnabled: true,
			Flags: []*api.ConnectionPoolFlags{
				{Name: "a", Value: "1"},
				{Name: "b", Value: "2"},
			},
		}
		diff := DiffConnectionPoolConfig(desired, actual)
		if diff.HasDiff() {
			t.Errorf("expected no diff for reordered flags, got: %v", diff.Fields)
		}
	})

	t.Run("flags value changed", func(t *testing.T) {
		t.Parallel()
		desired := &api.ConnectionPoolConfig{
			ConnectionPoolingEnabled: true,
			Flags: []*api.ConnectionPoolFlags{
				{Name: "max_pool_size", Value: "100"},
			},
		}
		actual := &api.ConnectionPoolConfig{
			ConnectionPoolingEnabled: true,
			Flags: []*api.ConnectionPoolFlags{
				{Name: "max_pool_size", Value: "50"},
			},
		}
		diff := DiffConnectionPoolConfig(desired, actual)
		if !diff.HasDiff() {
			t.Errorf("expected diff for changed flag value, got none")
		}
	})
}

func TestDiffInstances_PscConfig_NetworkAttachmentUri_NoDiff(t *testing.T) {
	t.Parallel()
	desired := &api.DatabaseInstance{
		Settings: &api.Settings{
			IpConfiguration: &api.IpConfiguration{
				PscConfig: &api.PscConfig{
					PscEnabled:           true,
					NetworkAttachmentUri: "projects/test-project/regions/us-central1/networkAttachments/my-na",
				},
			},
		},
	}

	actual := &api.DatabaseInstance{
		Settings: &api.Settings{
			IpConfiguration: &api.IpConfiguration{
				PscConfig: &api.PscConfig{
					PscEnabled:           true,
					NetworkAttachmentUri: "https://www.googleapis.com/compute/v1/projects/test-project/regions/us-central1/networkAttachments/my-na",
				},
			},
		},
	}

	diff := DiffInstances(desired, actual)

	if diff.HasDiff() {
		t.Errorf("DiffInstances() expected no diffs for normalized networkAttachmentUri prefixes, but got: %v", diff.Fields)
	}
}

func TestDiffInstances_PscConfig_NetworkAttachmentUri_WithDiff(t *testing.T) {
	t.Parallel()
	desired := &api.DatabaseInstance{
		Settings: &api.Settings{
			IpConfiguration: &api.IpConfiguration{
				PscConfig: &api.PscConfig{
					PscEnabled:           true,
					NetworkAttachmentUri: "projects/test-project/regions/us-central1/networkAttachments/my-na-2",
				},
			},
		},
	}

	actual := &api.DatabaseInstance{
		Settings: &api.Settings{
			IpConfiguration: &api.IpConfiguration{
				PscConfig: &api.PscConfig{
					PscEnabled:           true,
					NetworkAttachmentUri: "projects/test-project/regions/us-central1/networkAttachments/my-na-1",
				},
			},
		},
	}

	diff := DiffInstances(desired, actual)

	if !diff.HasDiff() {
		t.Fatalf("DiffInstances() expected diff when networkAttachmentUri differs, got none")
	}
	if len(diff.Fields) != 1 {
		t.Fatalf("DiffInstances() expected 1 diff, got %d. Fields: %v", len(diff.Fields), diff.Fields)
	}
	if diff.Fields[0].ID != ".settings.ipConfiguration.pscConfig.networkAttachmentUri" {
		t.Errorf("expected diff ID .settings.ipConfiguration.pscConfig.networkAttachmentUri, got %q", diff.Fields[0].ID)
	}
}

func TestToProto_PreservesPscConfigNetworkAttachmentUri(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	adapter := &sqlInstanceAdapter{}

	base := &api.DatabaseInstance{
		Name: "my-instance",
		Settings: &api.Settings{
			IpConfiguration: &api.IpConfiguration{
				PscConfig: &api.PscConfig{
					PscEnabled:           true,
					NetworkAttachmentUri: "projects/test-project/regions/us-central1/networkAttachments/na-1",
				},
			},
		},
	}
	updated := &api.DatabaseInstance{
		Name: "my-instance",
		Settings: &api.Settings{
			IpConfiguration: &api.IpConfiguration{
				PscConfig: &api.PscConfig{
					PscEnabled:           true,
					NetworkAttachmentUri: "projects/test-project/regions/us-central1/networkAttachments/na-2",
				},
			},
		},
	}

	baseProto, err := adapter.toProto(ctx, base)
	if err != nil {
		t.Fatalf("toProto(base) failed: %v", err)
	}
	updatedProto, err := adapter.toProto(ctx, updated)
	if err != nil {
		t.Fatalf("toProto(updated) failed: %v", err)
	}

	if got := baseProto.GetSettings().GetIpConfiguration().GetPscConfig().GetNetworkAttachmentUri(); got != "projects/test-project/regions/us-central1/networkAttachments/na-1" {
		t.Errorf("expected NetworkAttachmentUri na-1, got %q", got)
	}

	cookie1, err := changecookies.ComputeChangeCookie(baseProto, baseProto)
	if err != nil {
		t.Fatalf("ComputeChangeCookie(base) failed: %v", err)
	}
	cookie2, err := changecookies.ComputeChangeCookie(updatedProto, baseProto)
	if err != nil {
		t.Fatalf("ComputeChangeCookie(updated) failed: %v", err)
	}
	if cookie1 == cookie2 {
		t.Errorf("expected change cookie to differ when networkAttachmentUri changes, got identical cookie %q", cookie1)
	}
}

func TestSQLInstanceKRMToGCP_PscConfig_CreateWithoutNetworkAttachment(t *testing.T) {
	t.Parallel()
	krmObj := &krm.SQLInstance{
		Spec: krm.SQLInstanceSpec{
			DatabaseVersion: direct.PtrTo("POSTGRES_16"),
			Region:          direct.PtrTo("us-central1"),
			Settings: krm.InstanceSettings{
				Tier: "db-custom-1-3840",
				IpConfiguration: &krm.InstanceIpConfiguration{
					Ipv4Enabled: direct.PtrTo(false),
					PscConfig: []krm.InstancePscConfig{
						{
							PscEnabled:              direct.PtrTo(true),
							AllowedConsumerProjects: []string{"test-project"},
						},
					},
				},
			},
		},
	}

	desiredGCP, err := SQLInstanceKRMToGCP(krmObj, nil, nil)
	if err != nil {
		t.Fatalf("SQLInstanceKRMToGCP() failed: %v", err)
	}

	psc := desiredGCP.Settings.IpConfiguration.PscConfig
	if psc == nil {
		t.Fatalf("expected non-nil PscConfig")
	}
	if psc.NetworkAttachmentUri != "" {
		t.Errorf("expected empty NetworkAttachmentUri on create without networkAttachmentRef, got %q", psc.NetworkAttachmentUri)
	}
	if len(psc.NullFields) != 0 {
		t.Errorf("expected empty NullFields on create without networkAttachmentRef, got %v", psc.NullFields)
	}
	for _, f := range psc.ForceSendFields {
		if f == "NetworkAttachmentUri" {
			t.Errorf("did not expect NetworkAttachmentUri in ForceSendFields when networkAttachmentRef is nil")
		}
	}

	rawJSON, err := json.Marshal(psc)
	if err != nil {
		t.Fatalf("json.Marshal(psc) failed: %v", err)
	}
	if strings.Contains(string(rawJSON), "networkAttachmentUri") {
		t.Errorf("expected create JSON to omit networkAttachmentUri completely, got %s", string(rawJSON))
	}
}

func TestSQLInstanceKRMToGCP_PscConfig_SetNetworkAttachment_PrefixNormalizationAndForceSend(t *testing.T) {
	t.Parallel()
	wantRelative := "projects/test-project/regions/us-central1/networkAttachments/my-na"
	inputs := []string{
		"projects/test-project/regions/us-central1/networkAttachments/my-na",
		"//compute.googleapis.com/projects/test-project/regions/us-central1/networkAttachments/my-na",
		"https://www.googleapis.com/compute/v1/projects/test-project/regions/us-central1/networkAttachments/my-na",
		"https://compute.googleapis.com/compute/v1/projects/test-project/regions/us-central1/networkAttachments/my-na",
		"https://compute.googleapis.com/v1/projects/test-project/regions/us-central1/networkAttachments/my-na",
		"https://compute.googleapis.com/projects/test-project/regions/us-central1/networkAttachments/my-na",
	}

	for _, external := range inputs {
		krmObj := &krm.SQLInstance{
			Spec: krm.SQLInstanceSpec{
				Settings: krm.InstanceSettings{
					Tier: "db-custom-1-3840",
					IpConfiguration: &krm.InstanceIpConfiguration{
						PscConfig: []krm.InstancePscConfig{
							{
								PscEnabled: direct.PtrTo(true),
								NetworkAttachmentRef: &computev1alpha1.ComputeNetworkAttachmentRef{
									External: external,
								},
							},
						},
					},
				},
			},
		}

		desiredGCP, err := SQLInstanceKRMToGCP(krmObj, nil, nil)
		if err != nil {
			t.Fatalf("SQLInstanceKRMToGCP(%q) failed: %v", external, err)
		}

		psc := desiredGCP.Settings.IpConfiguration.PscConfig
		if psc.NetworkAttachmentUri != wantRelative {
			t.Errorf("for input %q: expected NetworkAttachmentUri %q, got %q", external, wantRelative, psc.NetworkAttachmentUri)
		}
		hasForceSend := false
		for _, f := range psc.ForceSendFields {
			if f == "NetworkAttachmentUri" {
				hasForceSend = true
			}
		}
		if !hasForceSend {
			t.Errorf("for input %q: expected NetworkAttachmentUri in ForceSendFields, got %v", external, psc.ForceSendFields)
		}
	}
}

func TestDiffPscConfig_UnsetDesiredNetworkAttachmentUri_NoDiff(t *testing.T) {
	t.Parallel()
	diff := DiffPscConfig(
		&api.PscConfig{
			PscEnabled:              true,
			AllowedConsumerProjects: []string{"test-project"},
			NetworkAttachmentUri:    "",
		},
		&api.PscConfig{
			PscEnabled:              true,
			AllowedConsumerProjects: []string{"test-project"},
			NetworkAttachmentUri:    "projects/test-project/regions/us-central1/networkAttachments/na-1",
		},
	)
	if diff.HasDiff() {
		t.Errorf("DiffPscConfig() expected no diff when desired.NetworkAttachmentUri is empty, got %v", diff.Fields)
	}
}

func TestSQLInstanceKRMToGCP_PscConfig_UnsetNetworkAttachment_PreservesActual(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	adapter := &sqlInstanceAdapter{}

	const liveURI = "projects/test-project/regions/us-central1/networkAttachments/na-1"

	// User's desired KRM has pscConfig managed, with networkAttachmentRef unset/nil.
	krmWithoutAttachment := &krm.SQLInstance{
		Spec: krm.SQLInstanceSpec{
			DatabaseVersion: direct.PtrTo("POSTGRES_16"),
			Region:          direct.PtrTo("us-central1"),
			Settings: krm.InstanceSettings{
				Tier: "db-custom-1-3840",
				IpConfiguration: &krm.InstanceIpConfiguration{
					Ipv4Enabled: direct.PtrTo(false),
					PscConfig: []krm.InstancePscConfig{
						{
							PscEnabled:              direct.PtrTo(true),
							AllowedConsumerProjects: []string{"test-project"},
							NetworkAttachmentRef:    nil,
						},
					},
				},
			},
		},
	}

	// Live GCP currently has an out-of-band networkAttachmentUri attached.
	actualWithAttachment := &api.DatabaseInstance{
		DatabaseVersion: "POSTGRES_16",
		InstanceType:    "CLOUD_SQL_INSTANCE",
		Region:          "us-central1",
		Settings: &api.Settings{
			ActivationPolicy:          "ALWAYS",
			AuthorizedGaeApplications: []string{},
			AvailabilityType:          "ZONAL",
			BackupConfiguration:       &api.BackupConfiguration{},
			ConnectorEnforcement:      "NOT_REQUIRED",
			DataDiskType:              "PD_SSD",
			Edition:                   "ENTERPRISE",
			PricingPlan:               "PER_USE",
			ReplicationType:           "SYNCHRONOUS",
			StorageAutoResize:         direct.PtrTo(true),
			Tier:                      "db-custom-1-3840",
			UserLabels:                map[string]string{"managed-by-cnrm": "true"},
			IpConfiguration: &api.IpConfiguration{
				Ipv4Enabled: false,
				SslMode:     "ALLOW_UNENCRYPTED_AND_ENCRYPTED",
				PscConfig: &api.PscConfig{
					PscEnabled:              true,
					AllowedConsumerProjects: []string{"test-project"},
					NetworkAttachmentUri:    liveURI,
				},
			},
		},
	}

	// 1. Spec-field-only reconciliation: when networkAttachmentRef is nil, SQLInstanceKRMToGCP
	// preserves live networkAttachmentUri, leaves NullFields empty, serializes live URI on wire JSON
	// (preventing accidental detachment during unrelated PUTs), produces zero diff, and matches cookie.
	desiredPreservedGCP, err := SQLInstanceKRMToGCP(krmWithoutAttachment, actualWithAttachment, nil)
	if err != nil {
		t.Fatalf("SQLInstanceKRMToGCP(preserve) failed: %v", err)
	}

	psc := desiredPreservedGCP.Settings.IpConfiguration.PscConfig
	if psc.NetworkAttachmentUri != liveURI {
		t.Fatalf("expected live NetworkAttachmentUri %q to be preserved, got %q", liveURI, psc.NetworkAttachmentUri)
	}
	if len(psc.NullFields) != 0 {
		t.Fatalf("expected empty NullFields under spec-field-only reconciliation, got %v", psc.NullFields)
	}

	rawJSON, err := json.Marshal(psc)
	if err != nil {
		t.Fatalf("json.Marshal(psc) failed: %v", err)
	}
	if !strings.Contains(string(rawJSON), `"networkAttachmentUri":"`+liveURI+`"`) {
		t.Errorf("expected wire JSON to preserve live networkAttachmentUri, got %s", string(rawJSON))
	}

	diff := DiffInstances(desiredPreservedGCP, actualWithAttachment)
	if diff.HasDiff() {
		t.Fatalf("expected zero diff when networkAttachmentRef is unset, got %v", diff.Fields)
	}

	krmWithExplicitAttachment := krmWithoutAttachment.DeepCopy()
	krmWithExplicitAttachment.Spec.Settings.IpConfiguration.PscConfig[0].NetworkAttachmentRef = &computev1alpha1.ComputeNetworkAttachmentRef{
		External: liveURI,
	}
	desiredExplicitGCP, err := SQLInstanceKRMToGCP(krmWithExplicitAttachment, actualWithAttachment, nil)
	if err != nil {
		t.Fatalf("SQLInstanceKRMToGCP(explicit) failed: %v", err)
	}
	desiredProto, err := adapter.toProto(ctx, desiredPreservedGCP)
	if err != nil {
		t.Fatalf("toProto(desiredPreservedGCP) failed: %v", err)
	}
	explicitProto, err := adapter.toProto(ctx, desiredExplicitGCP)
	if err != nil {
		t.Fatalf("toProto(desiredExplicitGCP) failed: %v", err)
	}
	actualProto, err := adapter.toProto(ctx, actualWithAttachment)
	if err != nil {
		t.Fatalf("toProto(actualWithAttachment) failed: %v", err)
	}
	cookiePreserved, err := changecookies.ComputeChangeCookie(desiredProto, actualProto)
	if err != nil {
		t.Fatalf("ComputeChangeCookie(preserved) failed: %v", err)
	}
	cookieExplicit, err := changecookies.ComputeChangeCookie(explicitProto, actualProto)
	if err != nil {
		t.Fatalf("ComputeChangeCookie(explicit) failed: %v", err)
	}
	if cookiePreserved != cookieExplicit {
		t.Errorf("expected identical change cookie when live networkAttachmentUri is preserved vs explicitly set, got %q vs %q", cookiePreserved, cookieExplicit)
	}

	// 2. When an unrelated field changes (e.g. diskSize), PUT payload still preserves liveURI.
	krmWithDiskChange := krmWithoutAttachment.DeepCopy()
	krmWithDiskChange.Spec.Settings.DiskSize = direct.PtrTo(int64(20))
	desiredDiskChangeGCP, err := SQLInstanceKRMToGCP(krmWithDiskChange, actualWithAttachment, nil)
	if err != nil {
		t.Fatalf("SQLInstanceKRMToGCP(diskChange) failed: %v", err)
	}
	if got := desiredDiskChangeGCP.Settings.IpConfiguration.PscConfig.NetworkAttachmentUri; got != liveURI {
		t.Errorf("expected unrelated PUT to preserve NetworkAttachmentUri %q, got %q", liveURI, got)
	}

	// 3. When desired explicitly disables PSC (pscEnabled: false), do NOT preserve NetworkAttachmentUri
	// because Cloud SQL rejects networkAttachmentUri when pscEnabled is false.
	krmDisablePsc := krmWithoutAttachment.DeepCopy()
	krmDisablePsc.Spec.Settings.IpConfiguration.PscConfig[0].PscEnabled = direct.PtrTo(false)
	desiredDisablePscGCP, err := SQLInstanceKRMToGCP(krmDisablePsc, actualWithAttachment, nil)
	if err != nil {
		t.Fatalf("SQLInstanceKRMToGCP(disablePsc) failed: %v", err)
	}
	if got := desiredDisablePscGCP.Settings.IpConfiguration.PscConfig.NetworkAttachmentUri; got != "" {
		t.Errorf("expected empty NetworkAttachmentUri when pscEnabled is false, got %q", got)
	}
	if len(desiredDisablePscGCP.Settings.IpConfiguration.PscConfig.NullFields) != 0 {
		t.Errorf("expected empty NullFields when pscEnabled is false, got %v", desiredDisablePscGCP.Settings.IpConfiguration.PscConfig.NullFields)
	}

	// 4. When live GCP has no attachment, unset ref stays empty with zero diff.
	actualWithoutAttachment := &api.DatabaseInstance{
		DatabaseVersion: "POSTGRES_16",
		InstanceType:    "CLOUD_SQL_INSTANCE",
		Region:          "us-central1",
		Settings: &api.Settings{
			ActivationPolicy:          "ALWAYS",
			AuthorizedGaeApplications: []string{},
			AvailabilityType:          "ZONAL",
			BackupConfiguration:       &api.BackupConfiguration{},
			ConnectorEnforcement:      "NOT_REQUIRED",
			DataDiskType:              "PD_SSD",
			Edition:                   "ENTERPRISE",
			PricingPlan:               "PER_USE",
			ReplicationType:           "SYNCHRONOUS",
			StorageAutoResize:         direct.PtrTo(true),
			Tier:                      "db-custom-1-3840",
			UserLabels:                map[string]string{"managed-by-cnrm": "true"},
			IpConfiguration: &api.IpConfiguration{
				Ipv4Enabled: false,
				SslMode:     "ALLOW_UNENCRYPTED_AND_ENCRYPTED",
				PscConfig: &api.PscConfig{
					PscEnabled:              true,
					AllowedConsumerProjects: []string{"test-project"},
					NetworkAttachmentUri:    "",
				},
			},
		},
	}

	desiredSteadyGCP, err := SQLInstanceKRMToGCP(krmWithoutAttachment, actualWithoutAttachment, nil)
	if err != nil {
		t.Fatalf("SQLInstanceKRMToGCP(steady) failed: %v", err)
	}
	if desiredSteadyGCP.Settings.IpConfiguration.PscConfig.NetworkAttachmentUri != "" {
		t.Errorf("expected empty NetworkAttachmentUri, got %q", desiredSteadyGCP.Settings.IpConfiguration.PscConfig.NetworkAttachmentUri)
	}
	if len(desiredSteadyGCP.Settings.IpConfiguration.PscConfig.NullFields) != 0 {
		t.Errorf("expected empty NullFields, got %v", desiredSteadyGCP.Settings.IpConfiguration.PscConfig.NullFields)
	}
	if steadyDiff := DiffInstances(desiredSteadyGCP, actualWithoutAttachment); steadyDiff.HasDiff() {
		t.Errorf("expected zero diff, got %v", steadyDiff.Fields)
	}
}

func TestInstancePscConfigGCPToKRM_NetworkAttachmentUri(t *testing.T) {
	t.Parallel()
	uri := "projects/test-project/regions/us-central1/networkAttachments/my-na"
	got := InstancePscConfigGCPToKRM(&api.PscConfig{
		PscEnabled:           true,
		NetworkAttachmentUri: uri,
	})
	if len(got) != 1 || got[0].NetworkAttachmentRef == nil || got[0].NetworkAttachmentRef.External != uri {
		t.Fatalf("expected NetworkAttachmentRef.External = %q, got %+v", uri, got)
	}

	gotEmpty := InstancePscConfigGCPToKRM(&api.PscConfig{
		PscEnabled:           true,
		NetworkAttachmentUri: "",
	})
	if len(gotEmpty) != 1 || gotEmpty[0].NetworkAttachmentRef != nil {
		t.Fatalf("expected nil NetworkAttachmentRef when NetworkAttachmentUri is empty, got %+v", gotEmpty)
	}
}

func TestSQLInstanceKRMToGCP_PscConfig_EdgeCases(t *testing.T) {
	t.Parallel()

	// 1. Empty External on NetworkAttachmentRef must not force-send "".
	pscEmptyExt := InstancePscConfigKRMToGCP([]krm.InstancePscConfig{
		{
			PscEnabled:           direct.PtrTo(true),
			NetworkAttachmentRef: &computev1alpha1.ComputeNetworkAttachmentRef{External: ""},
		},
	})
	if slices.Contains(pscEmptyExt.ForceSendFields, "NetworkAttachmentUri") {
		t.Errorf("expected NetworkAttachmentUri not to be force-sent when External is empty, got ForceSendFields=%v", pscEmptyExt.ForceSendFields)
	}

	// 2. Project-number URIs are preserved verbatim by Cloud SQL and match without diff.
	projNumURI := "projects/123456789012/regions/europe-north2/networkAttachments/my-na"
	diffProjNum := DiffPscConfig(
		&api.PscConfig{PscEnabled: true, NetworkAttachmentUri: "https://www.googleapis.com/compute/v1/" + projNumURI},
		&api.PscConfig{PscEnabled: true, NetworkAttachmentUri: projNumURI},
	)
	if diffProjNum.HasDiff() {
		t.Errorf("expected no diff for project-number networkAttachmentUri with URL prefix, got %v", diffProjNum.Fields)
	}

	// 3. Removing the entire pscConfig block from KRM sets desired PscConfig=nil and reports diffs
	// on pscEnabled and allowedConsumerProjects rather than silently ignoring it.
	krmNoPscBlock := &krm.SQLInstance{
		Spec: krm.SQLInstanceSpec{
			DatabaseVersion: direct.PtrTo("POSTGRES_16"),
			Region:          direct.PtrTo("europe-north2"),
			Settings: krm.InstanceSettings{
				Tier: "db-custom-1-3840",
				IpConfiguration: &krm.InstanceIpConfiguration{
					Ipv4Enabled: direct.PtrTo(false),
				},
			},
		},
	}
	actualWithPsc := &api.DatabaseInstance{
		DatabaseVersion: "POSTGRES_16",
		InstanceType:    "CLOUD_SQL_INSTANCE",
		Region:          "europe-north2",
		Settings: &api.Settings{
			ActivationPolicy:          "ALWAYS",
			AuthorizedGaeApplications: []string{},
			AvailabilityType:          "ZONAL",
			BackupConfiguration:       &api.BackupConfiguration{},
			ConnectorEnforcement:      "NOT_REQUIRED",
			DataDiskType:              "PD_SSD",
			Edition:                   "ENTERPRISE",
			PricingPlan:               "PER_USE",
			ReplicationType:           "SYNCHRONOUS",
			StorageAutoResize:         direct.PtrTo(true),
			Tier:                      "db-custom-1-3840",
			UserLabels:                map[string]string{"managed-by-cnrm": "true"},
			IpConfiguration: &api.IpConfiguration{
				Ipv4Enabled: false,
				SslMode:     "ALLOW_UNENCRYPTED_AND_ENCRYPTED",
				PscConfig: &api.PscConfig{
					PscEnabled:              true,
					AllowedConsumerProjects: []string{"test-project"},
					NetworkAttachmentUri:    "projects/test-project/regions/europe-north2/networkAttachments/my-na",
				},
			},
		},
	}
	desiredNoPsc, err := SQLInstanceKRMToGCP(krmNoPscBlock, actualWithPsc, nil)
	if err != nil {
		t.Fatalf("SQLInstanceKRMToGCP(no pscConfig) failed: %v", err)
	}
	if desiredNoPsc.Settings.IpConfiguration.PscConfig != nil {
		t.Errorf("expected nil PscConfig when pscConfig block is omitted, got %+v", desiredNoPsc.Settings.IpConfiguration.PscConfig)
	}
	diffNoPsc := DiffInstances(desiredNoPsc, actualWithPsc)
	if !diffNoPsc.HasDiff() {
		t.Fatalf("expected diff when pscConfig block is removed from an active PSC instance")
	}
}
