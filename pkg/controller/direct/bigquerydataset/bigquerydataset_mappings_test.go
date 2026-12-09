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

package bigquerydataset

import (
	"encoding/json"
	"strings"
	"testing"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/bigquery/v1beta1"
	kmsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/kms/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	bigqueryv2 "google.golang.org/api/bigquery/v2"
)

// TestBigQueryDatasetStatus_FromProto_selfLink checks the self-link built from
// FullID, which is where a project ID containing a colon previously caused the
// link to be dropped entirely.
func TestBigQueryDatasetStatus_FromProto_selfLink(t *testing.T) {
	tests := []struct {
		name     string
		fullID   string
		expected string
	}{
		{
			name:     "plainProjectID",
			fullID:   "my-project:my_dataset",
			expected: "https://bigquery.googleapis.com/bigquery/v2/projects/my-project/datasets/my_dataset",
		},
		{
			name:     "universeQualifiedProjectID",
			fullID:   "my-universe:my-project:my_dataset",
			expected: "https://bigquery.googleapis.com/bigquery/v2/projects/my-universe:my-project/datasets/my_dataset",
		},
		{
			name:     "domainScopedProjectID",
			fullID:   "example.com:my-project:my_dataset",
			expected: "https://bigquery.googleapis.com/bigquery/v2/projects/example.com:my-project/datasets/my_dataset",
		},
		{
			name:     "malformedFullID_noSelfLink",
			fullID:   "my_dataset",
			expected: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mapCtx := &direct.MapContext{}
			status := BigQueryDatasetStatus_FromProto(mapCtx, &bigqueryv2.Dataset{Id: tc.fullID})
			if err := mapCtx.Err(); err != nil {
				t.Fatalf("BigQueryDatasetStatus_FromProto returned error: %v", err)
			}

			got := ""
			if status.SelfLink != nil {
				got = *status.SelfLink
			}
			if got != tc.expected {
				t.Errorf("SelfLink = %q, want %q", got, tc.expected)
			}
		})
	}
}

// TestBigQueryDatasetStatus_ToProto_fullID checks the inverse conversion.
func TestBigQueryDatasetStatus_ToProto_fullID(t *testing.T) {
	tests := []struct {
		name     string
		selfLink string
		expected string
	}{
		{
			name:     "plainProjectID",
			selfLink: "https://bigquery.googleapis.com/bigquery/v2/projects/my-project/datasets/my_dataset",
			expected: "my-project:my_dataset",
		},
		{
			name:     "universeQualifiedProjectID",
			selfLink: "https://bigquery.googleapis.com/bigquery/v2/projects/my-universe:my-project/datasets/my_dataset",
			expected: "my-universe:my-project:my_dataset",
		},
		{
			name:     "domainScopedProjectID",
			selfLink: "https://bigquery.googleapis.com/bigquery/v2/projects/example.com:my-project/datasets/my_dataset",
			expected: "example.com:my-project:my_dataset",
		},
		{
			name:     "unexpectedShape_noFullID",
			selfLink: "https://bigquery.googleapis.com/bigquery/v2/projects/my-project",
			expected: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mapCtx := &direct.MapContext{}
			selfLink := tc.selfLink
			out := BigQueryDatasetStatus_ToProto(mapCtx, &krm.BigQueryDatasetStatus{SelfLink: &selfLink})
			if err := mapCtx.Err(); err != nil {
				t.Fatalf("BigQueryDatasetStatus_ToProto returned error: %v", err)
			}
			if out.Id != tc.expected {
				t.Errorf("Id = %q, want %q", out.Id, tc.expected)
			}
		})
	}
}

// TestBigQueryDatasetSpec_FromProto_resourceID checks the resourceID derived
// from Id.
func TestBigQueryDatasetSpec_FromProto_resourceID(t *testing.T) {
	tests := []struct {
		name     string
		fullID   string
		expected string
	}{
		{
			name:     "plainProjectID",
			fullID:   "my-project:my_dataset",
			expected: "my_dataset",
		},
		{
			name:     "universeQualifiedProjectID",
			fullID:   "my-universe:my-project:my_dataset",
			expected: "my_dataset",
		},
		{
			name:     "domainScopedProjectID",
			fullID:   "example.com:my-project:my_dataset",
			expected: "my_dataset",
		},
		{
			name:     "malformedFullID_noResourceID",
			fullID:   "my_dataset",
			expected: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mapCtx := &direct.MapContext{}
			spec := BigQueryDatasetSpec_FromProto(mapCtx, &bigqueryv2.Dataset{Id: tc.fullID})
			if err := mapCtx.Err(); err != nil {
				t.Fatalf("BigQueryDatasetSpec_FromProto returned error: %v", err)
			}

			got := ""
			if spec.ResourceID != nil {
				got = *spec.ResourceID
			}
			if got != tc.expected {
				t.Errorf("ResourceID = %q, want %q", got, tc.expected)
			}
		})
	}
}

func TestBigQueryDataset_ReplicasAndFailoverMapping(t *testing.T) {
	mapCtx := &direct.MapContext{}
	kmsUS := "projects/p/locations/us/keyRings/kr/cryptoKeys/k-us"
	kmsEU := "projects/p/locations/eu/keyRings/kr/cryptoKeys/k-eu"

	spec := &krm.BigQueryDatasetSpec{
		Location:              direct.LazyPtr("US"),
		FailoverReservationID: direct.LazyPtr("admin-proj.my-res"),
		Replicas: []krm.DatasetReplica{
			{
				ID:       direct.LazyPtr("us-replica"),
				Location: direct.LazyPtr("US"),
				ReplicaOptions: &krm.DatasetReplicaOptions{
					DefaultKMSKeyRef: &kmsv1beta1.KMSCryptoKeyRef{External: kmsUS},
				},
			},
			{
				ID:       direct.LazyPtr("eu-replica"),
				Location: direct.LazyPtr("EU"),
				ReplicaOptions: &krm.DatasetReplicaOptions{
					DefaultKMSKeyRef: &kmsv1beta1.KMSCryptoKeyRef{External: kmsEU},
				},
			},
		},
	}

	apiDS := BigQueryDatasetSpec_ToProto(mapCtx, spec)
	if mapCtx.Err() != nil {
		t.Fatalf("BigQueryDatasetSpec_ToProto error: %v", mapCtx.Err())
	}
	if apiDS.FailoverReservationId != "admin-proj.my-res" {
		t.Errorf("FailoverReservationId = %q, want admin-proj.my-res", apiDS.FailoverReservationId)
	}
	if len(apiDS.Replicas) != 2 {
		t.Fatalf("len(Replicas) = %d, want 2", len(apiDS.Replicas))
	}
	if apiDS.Replicas[0].Id != "us-replica" || apiDS.Replicas[0].Location != "US" || apiDS.Replicas[0].ReplicaOptions.DefaultKmsKeyName != kmsUS {
		t.Errorf("unexpected replica[0]: %+v", apiDS.Replicas[0])
	}
	if apiDS.Replicas[1].Id != "eu-replica" || apiDS.Replicas[1].Location != "EU" || apiDS.Replicas[1].ReplicaOptions.DefaultKmsKeyName != kmsEU {
		t.Errorf("unexpected replica[1]: %+v", apiDS.Replicas[1])
	}

	// Non-replicated status must leave PrimaryLocation and ObservedState.Replicas nil.
	nonCRRStatus := BigQueryDatasetStatus_FromProto(mapCtx, &bigqueryv2.Dataset{
		Id:       "p:ds",
		Location: "US",
	})
	if nonCRRStatus.PrimaryLocation != nil {
		t.Errorf("expected nil PrimaryLocation for non-replicated dataset, got %q", *nonCRRStatus.PrimaryLocation)
	}
	if nonCRRStatus.ObservedState == nil || len(nonCRRStatus.ObservedState.Replicas) != 0 {
		t.Errorf("expected empty ObservedState.Replicas for non-replicated dataset, got %+v", nonCRRStatus.ObservedState)
	}

	// Replicated status must populate PrimaryLocation and all 8 observed replica fields.
	crrStatus := BigQueryDatasetStatus_FromProto(mapCtx, &bigqueryv2.Dataset{
		Id:       "p:ds",
		Location: "EU",
		Replicas: []*bigqueryv2.Replica{
			{
				Id:                              "us-replica",
				Location:                        "US",
				ReplicaState:                    "PREVIOUSLY_ASSIGNED_PRIMARY",
				CreationTime:                    "2026-01-01T00:00:00Z",
				BackfillCompletionTime:          "2026-01-01T00:05:00Z",
				PrimaryAssignmentTime:           "2026-01-01T00:00:00Z",
				PrimaryAssignmentCompletionTime: "2026-01-01T00:00:01Z",
				FailoverReservationUri:          "projects/admin-proj/locations/US/reservations/my-res",
			},
			{
				Id:                              "eu-replica",
				Location:                        "EU",
				ReplicaState:                    "ASSIGNED_PRIMARY",
				CreationTime:                    "2026-01-01T00:00:00Z",
				BackfillCompletionTime:          "2026-01-01T00:10:00Z",
				PrimaryAssignmentTime:           "2026-02-01T00:00:00Z",
				PrimaryAssignmentCompletionTime: "2026-02-01T00:01:00Z",
				FailoverReservationUri:          "projects/admin-proj/locations/EU/reservations/my-res",
			},
		},
	})
	if direct.ValueOf(crrStatus.PrimaryLocation) != "EU" {
		t.Errorf("PrimaryLocation = %q, want EU (ASSIGNED_PRIMARY)", direct.ValueOf(crrStatus.PrimaryLocation))
	}
	if len(crrStatus.ObservedState.Replicas) != 2 {
		t.Fatalf("len(ObservedState.Replicas) = %d, want 2", len(crrStatus.ObservedState.Replicas))
	}
	gotR := crrStatus.ObservedState.Replicas[1]
	if direct.ValueOf(gotR.ID) != "eu-replica" ||
		direct.ValueOf(gotR.Location) != "EU" ||
		direct.ValueOf(gotR.ReplicaState) != "ASSIGNED_PRIMARY" ||
		direct.ValueOf(gotR.CreationTime) != "2026-01-01T00:00:00Z" ||
		direct.ValueOf(gotR.BackfillCompletionTime) != "2026-01-01T00:10:00Z" ||
		direct.ValueOf(gotR.PrimaryAssignmentTime) != "2026-02-01T00:00:00Z" ||
		direct.ValueOf(gotR.PrimaryAssignmentCompletionTime) != "2026-02-01T00:01:00Z" ||
		direct.ValueOf(gotR.FailoverReservationURI) != "projects/admin-proj/locations/EU/reservations/my-res" {
		t.Errorf("unexpected ObservedState replica[1]: %+v", gotR)
	}
}

func TestReplicasEqual_OrderCaseAndWriteOnlyKMS(t *testing.T) {
	desired := []*bigqueryv2.Replica{
		{
			Id:             "eu",
			Location:       "eu",
			ReplicaOptions: &bigqueryv2.ReplicaOptions{DefaultKmsKeyName: "projects/p/locations/eu/keyRings/kr/cryptoKeys/k2"},
		},
		{
			Id:             "us",
			Location:       "us",
			ReplicaOptions: &bigqueryv2.ReplicaOptions{DefaultKmsKeyName: "projects/p/locations/us/keyRings/kr/cryptoKeys/k1"},
		},
	}
	actual := []*bigqueryv2.Replica{
		{
			Id:                              "us",
			Location:                        "US",
			ReplicaState:                    "PRIMARY",
			CreationTime:                    "2026-01-01T00:00:00Z",
			PrimaryAssignmentTime:           "2026-01-01T00:00:00Z",
			PrimaryAssignmentCompletionTime: "2026-01-01T00:00:01Z",
			FailoverReservationUri:          "projects/admin/locations/US/reservations/res",
		},
		{
			Id:                     "eu",
			Location:               "EU",
			ReplicaState:           "SECONDARY",
			CreationTime:           "2026-01-01T00:00:00Z",
			BackfillCompletionTime: "2026-01-01T00:05:00Z",
			FailoverReservationUri: "projects/admin/locations/EU/reservations/res",
		},
	}

	if !replicasEqual(desired, actual) {
		t.Errorf("expected replicasEqual to ignore order, location case, output-only fields, and write-only replicaOptions")
	}

	// Adding a replica must be detected as a diff.
	withThird := append(cloneReplicas(desired), &bigqueryv2.Replica{Id: "asia", Location: "asia-northeast1"})
	if replicasEqual(withThird, actual) {
		t.Errorf("expected replicasEqual to detect added replica")
	}

	// Changing replica ID must be detected as a diff.
	renamed := cloneReplicas(desired)
	renamed[0].Id = "eu-v2"
	if replicasEqual(renamed, actual) {
		t.Errorf("expected replicasEqual to detect changed replica ID")
	}
}

func TestBigQueryDataset_ToPatch_ForceSendAndNullFields(t *testing.T) {
	mapCtx := &direct.MapContext{}
	actual := &bigqueryv2.Dataset{
		IsCaseInsensitive: true,
		Labels: map[string]string{
			"keep":   "v1",
			"remove": "v2",
		},
	}
	desired := &bigqueryv2.Dataset{
		IsCaseInsensitive: false,
		Labels: map[string]string{
			"keep": "v1",
		},
	}

	patch := BigQueryDataset_ToPatch(mapCtx, desired, actual, []string{"is_case_insensitive", "labels"})
	raw, err := json.Marshal(patch)
	if err != nil {
		t.Fatalf("json.Marshal(patch) failed: %v", err)
	}
	body := string(raw)
	if !strings.Contains(body, `"isCaseInsensitive":false`) {
		t.Errorf("expected isCaseInsensitive:false in JSON patch, got %s", body)
	}
	if !strings.Contains(body, `"remove":null`) {
		t.Errorf("expected deleted label to serialize as null in JSON patch, got %s", body)
	}

	// Deleting ALL labels must force-send "labels" map with null entries.
	desiredEmptyLabels := &bigqueryv2.Dataset{Labels: map[string]string{}}
	patchEmpty := BigQueryDataset_ToPatch(mapCtx, desiredEmptyLabels, actual, []string{"labels"})
	rawEmpty, err := json.Marshal(patchEmpty)
	if err != nil {
		t.Fatalf("json.Marshal(patchEmpty) failed: %v", err)
	}
	bodyEmpty := string(rawEmpty)
	if !strings.Contains(bodyEmpty, `"keep":null`) || !strings.Contains(bodyEmpty, `"remove":null`) {
		t.Errorf("expected all deleted labels as null in JSON patch, got %s", bodyEmpty)
	}
}

func TestBigQueryDatasetSpec_ExplicitEmptyAccess(t *testing.T) {
	mapCtx := &direct.MapContext{}

	// Nil spec.access maps to nil out.Access (omitted; preserves existing server access).
	outNil := BigQueryDatasetSpec_ToProto(mapCtx, &krm.BigQueryDatasetSpec{
		Access: nil,
	})
	if mapCtx.Err() != nil {
		t.Fatalf("BigQueryDatasetSpec_ToProto(nil access) error: %v", mapCtx.Err())
	}
	if outNil.Access != nil {
		t.Errorf("expected nil out.Access for nil spec.access, got %#v", outNil.Access)
	}

	// Explicit empty spec.access: [] maps to non-nil len-0 out.Access so NullFields can clear access.
	outEmpty := BigQueryDatasetSpec_ToProto(mapCtx, &krm.BigQueryDatasetSpec{
		Access: []krm.Access{},
	})
	if mapCtx.Err() != nil {
		t.Fatalf("BigQueryDatasetSpec_ToProto(empty access) error: %v", mapCtx.Err())
	}
	if outEmpty.Access == nil || len(outEmpty.Access) != 0 {
		t.Fatalf("expected non-nil empty out.Access for empty spec.access, got %#v", outEmpty.Access)
	}

	patch := BigQueryDataset_ToPatch(mapCtx, outEmpty, &bigqueryv2.Dataset{
		Access: []*bigqueryv2.DatasetAccess{{Role: "OWNER", SpecialGroup: "projectOwners"}},
	}, []string{"access"})
	raw, err := json.Marshal(patch)
	if err != nil {
		t.Fatalf("json.Marshal(patch) failed: %v", err)
	}
	if !strings.Contains(string(raw), `"access":null`) {
		t.Errorf("expected explicit empty access patch to serialize \"access\":null, got %s", string(raw))
	}
}
