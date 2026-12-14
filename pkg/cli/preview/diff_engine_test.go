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

package preview

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	mmdcl "github.com/GoogleCloudPlatform/declarative-resource-client-library/dcl"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
	"golang.org/x/oauth2"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	sigsyaml "sigs.k8s.io/yaml"
)

func makeUnstructured(apiVersion, kind, ns, name string) *unstructured.Unstructured {
	u := &unstructured.Unstructured{
		Object: map[string]any{
			"apiVersion": apiVersion,
			"kind":       kind,
			"metadata": map[string]any{
				"namespace": ns,
				"name":      name,
			},
		},
	}
	return u
}

func TestEvaluateAdoption_JSONMergePatchDiff(t *testing.T) {
	u := makeUnstructured("storage.cnrm.cloud.google.com/v1beta1", "StorageBucket", "default", "my-bucket")
	liveJSON := `{
		"name": "my-bucket",
		"location": "US",
		"storageClass": "STANDARD",
		"etag": "CAE=",
		"labels": {
			"env": "dev",
			"legacy": "true",
			"keep": "yes"
		}
	}`
	patchJSON := `{
		"storageClass": "NEARLINE",
		"labels": {
			"env": "prod",
			"legacy": null,
			"managed-by-cnrm": "true",
			"team": "platform"
		}
	}`

	res := EvaluateAdoption(AdoptionEvalInput{
		Object:         u,
		ControllerType: k8s.ReconcilerTypeTerraform,
		Reads: []CapturedGCPRead{
			{Protocol: "http", Method: "GET", URL: "https://storage.googleapis.com/storage/v1/b/my-bucket", StatusCode: http.StatusOK, Body: liveJSON},
		},
		BlockedWrites: []BlockedGCPError{
			{Method: "PATCH", URL: "https://storage.googleapis.com/storage/v1/b/my-bucket", Body: patchJSON},
		},
	})

	if res.Action != AdoptionActionUpdate {
		t.Fatalf("Action = %s, want UPDATE", res.Action)
	}
	if !res.LiveExists {
		t.Errorf("LiveExists = false, want true")
	}

	want := []FieldDiff{
		{Op: DiffOpModify, Path: "labels.env", Old: "dev", New: "prod"},
		{Op: DiffOpRemove, Path: "labels.legacy", Old: "true"},
		{Op: DiffOpAdd, Path: "labels.managed-by-cnrm", New: "true"},
		{Op: DiffOpAdd, Path: "labels.team", New: "platform"},
		{Op: DiffOpModify, Path: "storageClass", Old: "STANDARD", New: "NEARLINE"},
	}
	assertFieldDiffsEqual(t, res.Diffs, want)
}

func TestEvaluateAdoption_FieldMaskPartialUpdateAndWrapperUnwrap(t *testing.T) {
	u := makeUnstructured("pubsub.cnrm.cloud.google.com/v1beta1", "PubSubTopic", "default", "my-topic")
	liveJSON := `{
		"name": "projects/my-project/topics/my-topic",
		"messageRetentionDuration": "3600s",
		"kmsKeyName": "projects/my-project/locations/global/keyRings/r/cryptoKeys/k",
		"labels": {
			"keep": "x",
			"removed": "old"
		}
	}`
	// GAPIC REST/gRPC wrapper payload with updateMask replacing labels atomically & updating retention duration.
	// kmsKeyName is omitted from updateMask and MUST NOT appear as a removal!
	patchJSON := `{
		"topic": {
			"name": "projects/my-project/topics/my-topic",
			"messageRetentionDuration": "7200s",
			"labels": {
				"keep": "x",
				"added": "new",
				"managed-by-cnrm": "true"
			}
		},
		"updateMask": "labels,message_retention_duration"
	}`

	res := EvaluateAdoption(AdoptionEvalInput{
		Object:         u,
		ControllerType: k8s.ReconcilerTypeDirect,
		Reads: []CapturedGCPRead{
			{Protocol: "http", Method: "GET", URL: "https://pubsub.googleapis.com/v1/projects/my-project/topics/my-topic", StatusCode: http.StatusOK, Body: liveJSON},
		},
		BlockedWrites: []BlockedGCPError{
			{Method: "PATCH", URL: "https://pubsub.googleapis.com/v1/projects/my-project/topics/my-topic", Body: patchJSON},
		},
	})

	if res.Action != AdoptionActionUpdate {
		t.Fatalf("Action = %s, want UPDATE", res.Action)
	}
	want := []FieldDiff{
		{Op: DiffOpAdd, Path: "labels.added", New: "new"},
		{Op: DiffOpAdd, Path: "labels.managed-by-cnrm", New: "true"},
		{Op: DiffOpRemove, Path: "labels.removed", Old: "old"},
		{Op: DiffOpModify, Path: "messageRetentionDuration", Old: "3600s", New: "7200s"},
	}
	assertFieldDiffsEqual(t, res.Diffs, want)
}

func TestEvaluateAdoption_FullPUTReplacementIgnoresServerFields(t *testing.T) {
	u := makeUnstructured("bigquery.cnrm.cloud.google.com/v1beta1", "BigQueryDataset", "default", "my-ds")
	liveJSON := `{
		"id": "my-project:my_ds",
		"kind": "bigquery#dataset",
		"etag": "abc123",
		"selfLink": "https://bigquery.googleapis.com/bigquery/v2/projects/my-project/datasets/my_ds",
		"creationTime": "1700000000",
		"lastModifiedTime": "1700000100",
		"friendlyName": "Old Name",
		"description": "Removed description",
		"location": "US"
	}`
	putJSON := `{
		"friendlyName": "New Name",
		"location": "US",
		"defaultTableExpirationMs": "86400000"
	}`

	res := EvaluateAdoption(AdoptionEvalInput{
		Object:         u,
		ControllerType: k8s.ReconcilerTypeTerraform,
		Reads: []CapturedGCPRead{
			{Protocol: "http", Method: "GET", URL: "https://bigquery.googleapis.com/bigquery/v2/projects/my-project/datasets/my_ds", StatusCode: http.StatusOK, Body: liveJSON},
		},
		BlockedWrites: []BlockedGCPError{
			{Method: "PUT", URL: "https://bigquery.googleapis.com/bigquery/v2/projects/my-project/datasets/my_ds", Body: putJSON},
		},
	})

	if res.Action != AdoptionActionUpdate {
		t.Fatalf("Action = %s, want UPDATE", res.Action)
	}
	want := []FieldDiff{
		{Op: DiffOpAdd, Path: "defaultTableExpirationMs", New: "86400000"},
		{Op: DiffOpRemove, Path: "description", Old: "Removed description"},
		{Op: DiffOpModify, Path: "friendlyName", Old: "Old Name", New: "New Name"},
	}
	assertFieldDiffsEqual(t, res.Diffs, want)
}

func TestEvaluateAdoption_DualSignalMergeAndDedup(t *testing.T) {
	u := makeUnstructured("storage.cnrm.cloud.google.com/v1beta1", "StorageBucket", "default", "my-bucket")
	liveJSON := `{"name":"my-bucket","location":"US","versioning":{"enabled":false}}`
	// Emulates StorageBucket TF behavior: PATCH omits location (sends {}), while structured diff has location + TF meta keys.
	patchJSON := `{"versioning":{"enabled":true}}`
	sd := &structuredreporting.Diff{
		Controller: k8s.ReconcilerTypeTerraform,
		Fields: []structuredreporting.DiffField{
			{ID: "location", Old: "US", New: "EU"},
			{ID: "versioning.0.enabled", Old: "false", New: "true"}, // must dedup against wire versioning.enabled!
			{ID: "labels.%", Old: "1", New: "2"},                    // TF meta count key must be skipped!
			{ID: "cors.#", Old: "0", New: "1"},                      // TF meta count key must be skipped!
		},
	}

	res := EvaluateAdoption(AdoptionEvalInput{
		Object:          u,
		ControllerType:  k8s.ReconcilerTypeTerraform,
		Reads:           []CapturedGCPRead{{Protocol: "http", Method: "GET", URL: "https://storage.googleapis.com/storage/v1/b/my-bucket", StatusCode: http.StatusOK, Body: liveJSON}},
		BlockedWrites:   []BlockedGCPError{{Method: "PATCH", URL: "https://storage.googleapis.com/storage/v1/b/my-bucket", Body: patchJSON}},
		StructuredDiffs: []*structuredreporting.Diff{sd},
	})

	if res.Action != AdoptionActionUpdate {
		t.Fatalf("Action = %s, want UPDATE", res.Action)
	}
	want := []FieldDiff{
		{Op: DiffOpModify, Path: "location", Old: "US", New: "EU"},
		{Op: DiffOpModify, Path: "versioning.enabled", Old: false, New: true},
	}
	assertFieldDiffsEqual(t, res.Diffs, want)
}

func TestEvaluateAdoption_OnlyManagedByCNRMWarning(t *testing.T) {
	u := makeUnstructured("storage.cnrm.cloud.google.com/v1beta1", "StorageBucket", "default", "my-bucket")
	res := EvaluateAdoption(AdoptionEvalInput{
		Object:         u,
		ControllerType: k8s.ReconcilerTypeTerraform,
		Reads:          []CapturedGCPRead{{Protocol: "http", Method: "GET", URL: "https://storage.googleapis.com/storage/v1/b/my-bucket", StatusCode: http.StatusOK, Body: `{"name":"my-bucket"}`}},
		BlockedWrites:  []BlockedGCPError{{Method: "PATCH", URL: "https://storage.googleapis.com/storage/v1/b/my-bucket", Body: `{"labels":{"managed-by-cnrm":"true"}}`}},
	})
	if res.Action != AdoptionActionUpdate {
		t.Fatalf("Action = %s, want UPDATE", res.Action)
	}
	if len(res.Warnings) == 0 || !strings.Contains(res.Warnings[0], "managed-by-cnrm") {
		t.Errorf("expected managed-by-cnrm informational note in warnings, got: %v", res.Warnings)
	}
}

func TestEvaluateAdoption_ExactUserMapKeyPreservation(t *testing.T) {
	t.Run("PUT full replacement distinguishes underscore vs underscore-less label keys and omits false managed-by-cnrm-only warning", func(t *testing.T) {
		u := makeUnstructured("storage.cnrm.cloud.google.com/v1beta1", "StorageBucket", "default", "my-bucket")
		liveJSON := `{"name":"my-bucket","labels":{"foo_bar":"v1"}}`
		putJSON := `{"name":"my-bucket","labels":{"foobar":"v1","managed-by-cnrm":"true"}}`

		res := EvaluateAdoption(AdoptionEvalInput{
			Object:         u,
			ControllerType: k8s.ReconcilerTypeTerraform,
			Reads: []CapturedGCPRead{
				{Protocol: "http", Method: "GET", URL: "https://storage.googleapis.com/storage/v1/b/my-bucket", StatusCode: http.StatusOK, Body: liveJSON},
			},
			BlockedWrites: []BlockedGCPError{
				{Method: http.MethodPut, URL: "https://storage.googleapis.com/storage/v1/b/my-bucket", Body: putJSON},
			},
		})
		if res.Action != AdoptionActionUpdate {
			t.Fatalf("Action = %s, want UPDATE", res.Action)
		}
		want := []FieldDiff{
			{Op: DiffOpRemove, Path: "labels.foo_bar", Old: "v1"},
			{Op: DiffOpAdd, Path: "labels.foobar", New: "v1"},
			{Op: DiffOpAdd, Path: "labels.managed-by-cnrm", New: "true"},
		}
		assertFieldDiffsEqual(t, res.Diffs, want)
		for _, w := range res.Warnings {
			if strings.Contains(w, "managed-by-cnrm") {
				t.Errorf("unexpected false managed-by-cnrm-only warning: %q", w)
			}
		}
	})

	t.Run("PATCH JSON Merge Patch without updateMask preserves both removal and addition of colliding label keys", func(t *testing.T) {
		u := makeUnstructured("storage.cnrm.cloud.google.com/v1beta1", "StorageBucket", "default", "my-bucket")
		liveJSON := `{"name":"my-bucket","labels":{"foo_bar":"v1","managed-by-cnrm":"true"}}`
		patchJSON := `{"labels":{"foo_bar":null,"foobar":"v1","managed-by-cnrm":"true"}}`

		res := EvaluateAdoption(AdoptionEvalInput{
			Object:         u,
			ControllerType: k8s.ReconcilerTypeTerraform,
			Reads: []CapturedGCPRead{
				{Protocol: "http", Method: "GET", URL: "https://storage.googleapis.com/storage/v1/b/my-bucket", StatusCode: http.StatusOK, Body: liveJSON},
			},
			BlockedWrites: []BlockedGCPError{
				{Method: http.MethodPatch, URL: "https://storage.googleapis.com/storage/v1/b/my-bucket", Body: patchJSON},
			},
		})
		if res.Action != AdoptionActionUpdate {
			t.Fatalf("Action = %s, want UPDATE", res.Action)
		}
		want := []FieldDiff{
			{Op: DiffOpRemove, Path: "labels.foo_bar", Old: "v1"},
			{Op: DiffOpAdd, Path: "labels.foobar", New: "v1"},
		}
		assertFieldDiffsEqual(t, res.Diffs, want)
	})

	t.Run("FieldMask targeted label entry paths preserve exact keys without underscore collision", func(t *testing.T) {
		u := makeUnstructured("pubsub.cnrm.cloud.google.com/v1beta1", "PubSubTopic", "default", "my-topic")
		liveJSON := `{"name":"projects/p/topics/t","labels":{"foo_bar":"v1"}}`
		patchJSON := `{"topic":{"name":"projects/p/topics/t","labels":{"foobar":"v1"}},"updateMask":"labels.foo_bar,labels.foobar"}`

		res := EvaluateAdoption(AdoptionEvalInput{
			Object:         u,
			ControllerType: k8s.ReconcilerTypeDirect,
			Reads: []CapturedGCPRead{
				{Protocol: "http", Method: "GET", URL: "https://pubsub.googleapis.com/v1/projects/p/topics/t", StatusCode: http.StatusOK, Body: liveJSON},
			},
			BlockedWrites: []BlockedGCPError{
				{Method: http.MethodPatch, URL: "https://pubsub.googleapis.com/v1/projects/p/topics/t", Body: patchJSON},
			},
		})
		if res.Action != AdoptionActionUpdate {
			t.Fatalf("Action = %s, want UPDATE", res.Action)
		}
		want := []FieldDiff{
			{Op: DiffOpRemove, Path: "labels.foo_bar", Old: "v1"},
			{Op: DiffOpAdd, Path: "labels.foobar", New: "v1"},
		}
		assertFieldDiffsEqual(t, res.Diffs, want)
	})

	t.Run("nested exact-key maps preserve case, underscores, dotted annotation keys, and structured diff dedup", func(t *testing.T) {
		svcObj := makeUnstructured("run.cnrm.cloud.google.com/v1beta1", "RunService", "default", "my-svc")
		liveJSON := `{
			"name": "projects/p/locations/us-central1/services/my-svc",
			"metadata": {
				"labels": {"cost_center": "eng"},
				"annotations": {"Foo_Bar": "v1", "run.googleapis.com/ingress_mode": "all"}
			},
			"userLabels": {"team_id": "core"}
		}`
		putJSON := `{
			"name": "projects/p/locations/us-central1/services/my-svc",
			"metadata": {
				"labels": {"costcenter": "eng"},
				"annotations": {"foo_bar": "v1", "run.googleapis.com/ingress_mode": "internal"}
			},
			"userLabels": {"teamid": "core"}
		}`
		// Structured diffs with snake_case parent segments and TF ".0." prefix must dedup against wire diffs
		// while preserving exact map key names verbatim (without camelCasing or collapsing underscores/case).
		sd := &structuredreporting.Diff{
			Controller: k8s.ReconcilerTypeTerraform,
			Fields: []structuredreporting.DiffField{
				{ID: "metadata.0.labels.cost_center", Old: "eng", New: ""},
				{ID: "user_labels.team_id", Old: "core", New: ""},
				{ID: "user_labels.extra_key", Old: "", New: "added"},
				{ID: "resource_labels.owner_team", Old: "", New: "sre"},
			},
		}

		res := EvaluateAdoption(AdoptionEvalInput{
			Object:         svcObj,
			ControllerType: k8s.ReconcilerTypeTerraform,
			Reads: []CapturedGCPRead{
				{Protocol: "http", Method: "GET", URL: "https://run.googleapis.com/v2/projects/p/locations/us-central1/services/my-svc", StatusCode: http.StatusOK, Body: liveJSON},
			},
			BlockedWrites: []BlockedGCPError{
				{Method: http.MethodPut, URL: "https://run.googleapis.com/v2/projects/p/locations/us-central1/services/my-svc", Body: putJSON},
			},
			StructuredDiffs: []*structuredreporting.Diff{sd},
		})
		if res.Action != AdoptionActionUpdate {
			t.Fatalf("Action = %s, want UPDATE", res.Action)
		}
		want := []FieldDiff{
			{Op: DiffOpRemove, Path: "metadata.annotations.Foo_Bar", Old: "v1"},
			{Op: DiffOpAdd, Path: "metadata.annotations.foo_bar", New: "v1"},
			{Op: DiffOpModify, Path: "metadata.annotations.run.googleapis.com/ingress_mode", Old: "all", New: "internal"},
			{Op: DiffOpRemove, Path: "metadata.labels.cost_center", Old: "eng"},
			{Op: DiffOpAdd, Path: "metadata.labels.costcenter", New: "eng"},
			{Op: DiffOpAdd, Path: "resourceLabels.owner_team", New: "sre"},
			{Op: DiffOpAdd, Path: "userLabels.extra_key", New: "added"},
			{Op: DiffOpRemove, Path: "userLabels.team_id", Old: "core"},
			{Op: DiffOpAdd, Path: "userLabels.teamid", New: "core"},
		}
		assertFieldDiffsEqual(t, res.Diffs, want)
	})
}

func TestEvaluateAdoption_ClassifierOutcomes(t *testing.T) {
	u := makeUnstructured("bigquery.cnrm.cloud.google.com/v1beta1", "BigQueryDataset", "default", "my-ds")
	liveRead := CapturedGCPRead{
		Protocol:   "http",
		Method:     "GET",
		URL:        "https://bigquery.googleapis.com/bigquery/v2/projects/my-project/datasets/my_ds",
		StatusCode: http.StatusOK,
		Body:       `{"location":"US"}`,
	}
	notFoundRead := CapturedGCPRead{
		Protocol:   "http",
		Method:     "GET",
		URL:        "https://bigquery.googleapis.com/bigquery/v2/projects/my-project/datasets/my_ds",
		StatusCode: http.StatusNotFound,
		Body:       `{"error":{"code":404}}`,
	}

	t.Run("IMMUTABLE_CONFLICT from TF ImmutableFieldsMutationError", func(t *testing.T) {
		immErr := k8s.NewImmutableFieldsMutationError([]string{"Field Name: location, Got: EU, Wanted: US"})
		res := EvaluateAdoption(AdoptionEvalInput{
			Object:         u,
			ControllerType: k8s.ReconcilerTypeTerraform,
			Reads:          []CapturedGCPRead{liveRead},
			ReconcileErr:   fmt.Errorf("Update call failed: %w", immErr),
		})
		if res.Action != AdoptionActionImmutableConflict {
			t.Fatalf("Action = %s, want IMMUTABLE_CONFLICT", res.Action)
		}
		if len(res.ImmutableFields) != 1 || res.ImmutableFields[0] != "location" {
			t.Errorf("ImmutableFields = %v, want [location]", res.ImmutableFields)
		}
	})

	t.Run("IMMUTABLE_CONFLICT from DCL ApplyInfeasibleError", func(t *testing.T) {
		dclErr := mmdcl.ApplyInfeasibleError{Message: "infeasible update: (Field Name: location, Old: US, New: EU) would require recreation"}
		res := EvaluateAdoption(AdoptionEvalInput{
			Object:         u,
			ControllerType: k8s.ReconcilerTypeDCL,
			Reads:          []CapturedGCPRead{liveRead},
			ReconcileErr:   fmt.Errorf("Update call failed: %w", dclErr),
		})
		if res.Action != AdoptionActionImmutableConflict {
			t.Fatalf("Action = %s, want IMMUTABLE_CONFLICT", res.Action)
		}
		if len(res.ImmutableFields) != 1 || res.ImmutableFields[0] != "location" {
			t.Errorf("ImmutableFields = %v, want [location]", res.ImmutableFields)
		}
	})

	t.Run("IMMUTABLE_CONFLICT from Direct immutable error message", func(t *testing.T) {
		res := EvaluateAdoption(AdoptionEvalInput{
			Object:         u,
			ControllerType: k8s.ReconcilerTypeDirect,
			Reads:          []CapturedGCPRead{liveRead},
			ReconcileErr:   errors.New("Update call failed: BigQueryDataset default/my-ds location cannot be changed, actual: US, desired: EU"),
		})
		if res.Action != AdoptionActionImmutableConflict {
			t.Fatalf("Action = %s, want IMMUTABLE_CONFLICT", res.Action)
		}
		if len(res.ImmutableFields) != 1 || res.ImmutableFields[0] != "location" {
			t.Errorf("ImmutableFields = %v, want [location]", res.ImmutableFields)
		}
	})

	t.Run("IMMUTABLE_CONFLICT from blocked DELETE on existing live resource", func(t *testing.T) {
		res := EvaluateAdoption(AdoptionEvalInput{
			Object:         u,
			ControllerType: k8s.ReconcilerTypeDirect,
			Reads:          []CapturedGCPRead{liveRead},
			BlockedWrites:  []BlockedGCPError{{Method: "DELETE", URL: liveRead.URL}},
		})
		if res.Action != AdoptionActionImmutableConflict {
			t.Fatalf("Action = %s, want IMMUTABLE_CONFLICT", res.Action)
		}
		if len(res.ImmutableFields) == 0 {
			t.Errorf("expected non-empty ImmutableFields on blocked DELETE")
		}
	})

	t.Run("CREATE on 404 + POST with escalated --cai-name warning", func(t *testing.T) {
		res := EvaluateAdoption(AdoptionEvalInput{
			Object:         u,
			ControllerType: k8s.ReconcilerTypeDirect,
			CAIName:        "//bigquery.googleapis.com/projects/my-project/datasets/my_ds",
			Reads:          []CapturedGCPRead{notFoundRead},
			BlockedWrites: []BlockedGCPError{
				{Method: "POST", URL: "https://bigquery.googleapis.com/bigquery/v2/projects/my-project/datasets", Body: `{"location":"US","friendlyName":"New DS"}`},
			},
			StructuredDiffs: []*structuredreporting.Diff{{IsNewObject: true}},
		})
		if res.Action != AdoptionActionCreate {
			t.Fatalf("Action = %s, want CREATE", res.Action)
		}
		if res.LiveExists {
			t.Errorf("LiveExists = true, want false")
		}
		if len(res.Warnings) < 2 || !strings.Contains(res.Warnings[1], "--cai-name") {
			t.Errorf("expected escalated --cai-name 404 warning, got: %v", res.Warnings)
		}
		if len(res.Diffs) != 2 || res.Diffs[0].Op != DiffOpAdd {
			t.Errorf("expected 2 planned '+' create diffs, got: %+v", res.Diffs)
		}
	})

	t.Run("NO_OP on live 200 with zero mutations and zero errors", func(t *testing.T) {
		res := EvaluateAdoption(AdoptionEvalInput{
			Object:         u,
			ControllerType: k8s.ReconcilerTypeDirect,
			Reads:          []CapturedGCPRead{liveRead},
		})
		if res.Action != AdoptionActionNoOp {
			t.Fatalf("Action = %s, want NO_OP", res.Action)
		}
		if !res.LiveExists || len(res.Diffs) != 0 || len(res.Errors) != 0 {
			t.Errorf("unexpected NO_OP result: %+v", res)
		}
	})

	t.Run("ERROR on non-blocked error and on DependencyNotFound status condition", func(t *testing.T) {
		res := EvaluateAdoption(AdoptionEvalInput{
			Object:         u,
			ControllerType: k8s.ReconcilerTypeDirect,
			ReconcileErr:   errors.New("googleapi: Error 403: Permission denied"),
		})
		if res.Action != AdoptionActionError {
			t.Fatalf("Action = %s, want ERROR", res.Action)
		}

		stored := u.DeepCopy()
		stored.Object["status"] = map[string]any{
			"conditions": []any{
				map[string]any{
					"type":    "Ready",
					"status":  "False",
					"reason":  k8s.DependencyNotFound,
					"message": "reference Project default/missing-proj is not found",
				},
			},
		}
		resDep := EvaluateAdoption(AdoptionEvalInput{
			Object:            u,
			ControllerType:    k8s.ReconcilerTypeTerraform,
			FinalStoredObject: stored,
		})
		if resDep.Action != AdoptionActionError {
			t.Fatalf("Action for DependencyNotFound = %s, want ERROR", resDep.Action)
		}
		if len(resDep.Errors) == 0 || !strings.Contains(resDep.Errors[0], k8s.DependencyNotFound) {
			t.Errorf("expected DependencyNotFound error message, got: %v", resDep.Errors)
		}
	})

	t.Run("non-Create blocked write on !liveExists classifies as CREATE (never NO_OP)", func(t *testing.T) {
		t.Run("gRPC EnableService", func(t *testing.T) {
			svcObj := makeUnstructured("serviceusage.cnrm.cloud.google.com/v1beta1", "Service", "default", "compute.googleapis.com")
			res := EvaluateAdoption(AdoptionEvalInput{
				Object:         svcObj,
				ControllerType: k8s.ReconcilerTypeDirect,
				Reads:          []CapturedGCPRead{notFoundRead},
				BlockedWrites: []BlockedGCPError{
					{Method: "GRPC", URL: "/google.api.serviceusage.v1.ServiceUsage/EnableService", Body: `{"name":"projects/my-project/services/compute.googleapis.com"}`},
				},
			})
			if res.Action != AdoptionActionCreate {
				t.Fatalf("Action = %s, want CREATE", res.Action)
			}
		})

		t.Run("HTTP PATCH", func(t *testing.T) {
			res := EvaluateAdoption(AdoptionEvalInput{
				Object:         u,
				ControllerType: k8s.ReconcilerTypeDirect,
				Reads:          []CapturedGCPRead{notFoundRead},
				BlockedWrites: []BlockedGCPError{
					{Method: http.MethodPatch, URL: notFoundRead.URL, Body: `{"friendlyName":"Created via PATCH"}`},
				},
			})
			if res.Action != AdoptionActionCreate {
				t.Fatalf("Action = %s, want CREATE", res.Action)
			}
		})
	})

	t.Run("blocked DELETE on !liveExists classifies as ERROR (never NO_OP)", func(t *testing.T) {
		t.Run("404 read + HTTP DELETE", func(t *testing.T) {
			res := EvaluateAdoption(AdoptionEvalInput{
				Object:         u,
				ControllerType: k8s.ReconcilerTypeDirect,
				Reads:          []CapturedGCPRead{notFoundRead},
				BlockedWrites: []BlockedGCPError{
					{Method: http.MethodDelete, URL: notFoundRead.URL},
				},
			})
			if res.Action != AdoptionActionError {
				t.Fatalf("Action = %s, want ERROR", res.Action)
			}
			if len(res.Errors) == 0 || len(res.PlannedCalls) == 0 {
				t.Errorf("expected non-empty Errors and PlannedCalls, got errors=%v planned=%v", res.Errors, res.PlannedCalls)
			}
		})

		t.Run("nil read + gRPC DeleteCluster", func(t *testing.T) {
			clObj := makeUnstructured("bigtable.cnrm.cloud.google.com/v1alpha1", "BigtableCluster", "default", "c1")
			res := EvaluateAdoption(AdoptionEvalInput{
				Object:         clObj,
				ControllerType: k8s.ReconcilerTypeDirect,
				BlockedWrites: []BlockedGCPError{
					{Method: "GRPC", URL: "/google.bigtable.admin.v2.BigtableInstanceAdmin/DeleteCluster"},
				},
			})
			if res.Action != AdoptionActionError {
				t.Fatalf("Action = %s, want ERROR", res.Action)
			}
			if len(res.Errors) == 0 {
				t.Errorf("expected non-empty Errors on blocked gRPC DELETE with nil read")
			}
		})
	})

	t.Run("NO_OP with !LiveExists distinguishes nil read vs 404 read and uses non-contradictory report text", func(t *testing.T) {
		resNil := EvaluateAdoption(AdoptionEvalInput{
			Object:         u,
			ControllerType: k8s.ReconcilerTypeDirect,
		})
		if resNil.Action != AdoptionActionNoOp || resNil.LiveExists {
			t.Fatalf("nil read: Action=%s LiveExists=%v, want NO_OP / false", resNil.Action, resNil.LiveExists)
		}
		if len(resNil.Warnings) == 0 || !strings.Contains(resNil.Warnings[0], "No live GCP read was performed") {
			t.Errorf("nil read warnings = %v, want 'No live GCP read was performed'", resNil.Warnings)
		}
		repNil := &AdoptionReport{Resources: []ResourceAdoptionResult{resNil}}
		repNil.ComputeSummary()
		textNil, err := FormatAdoptionReport(repNil, "text")
		if err != nil {
			t.Fatalf("FormatAdoptionReport: %v", err)
		}
		if strings.Contains(textNil, "matches live GCP state and is safe to adopt") {
			t.Errorf("contradictory safe-to-adopt text emitted when LiveExists=false:\n%s", textNil)
		}
		if !strings.Contains(textNil, "live GCP state was not verified") {
			t.Errorf("expected unverified live-state notice in report text:\n%s", textNil)
		}

		res404 := EvaluateAdoption(AdoptionEvalInput{
			Object:         u,
			ControllerType: k8s.ReconcilerTypeDirect,
			Reads:          []CapturedGCPRead{notFoundRead},
		})
		if res404.Action != AdoptionActionNoOp || res404.LiveExists {
			t.Fatalf("404 read: Action=%s LiveExists=%v, want NO_OP / false", res404.Action, res404.LiveExists)
		}
		if len(res404.Warnings) == 0 || !strings.Contains(res404.Warnings[0], "Resource was not found in GCP and no mutation was attempted.") {
			t.Errorf("404 read warnings = %v, want NotFound no-mutation warning", res404.Warnings)
		}
		rep404 := &AdoptionReport{Resources: []ResourceAdoptionResult{res404}}
		rep404.ComputeSummary()
		text404, err := FormatAdoptionReport(rep404, "text")
		if err != nil {
			t.Fatalf("FormatAdoptionReport: %v", err)
		}
		if strings.Contains(text404, "matches live GCP state and is safe to adopt") {
			t.Errorf("contradictory safe-to-adopt text emitted on 404 NO_OP:\n%s", text404)
		}
	})

	t.Run("findPrimaryRead does not spoof LiveExists on auxiliary CRM or IAM reads", func(t *testing.T) {
		bucketObj := makeUnstructured("storage.cnrm.cloud.google.com/v1beta1", "StorageBucket", "default", "my-bucket")
		resCRM := EvaluateAdoption(AdoptionEvalInput{
			Object:         bucketObj,
			ControllerType: k8s.ReconcilerTypeTerraform,
			Reads: []CapturedGCPRead{
				{Protocol: "http", Method: "GET", URL: "https://cloudresourcemanager.googleapis.com/v1/projects/my-project", StatusCode: http.StatusOK, Body: `{"projectId":"my-project"}`},
			},
		})
		if resCRM.LiveExists || resCRM.TargetResource != "" || resCRM.Action != AdoptionActionNoOp {
			t.Fatalf("auxiliary CRM read spoofed result: LiveExists=%v TargetResource=%q Action=%s", resCRM.LiveExists, resCRM.TargetResource, resCRM.Action)
		}
		if len(resCRM.Warnings) == 0 || !strings.Contains(resCRM.Warnings[0], "No live GCP read was performed") {
			t.Errorf("expected no-live-read warning, got: %v", resCRM.Warnings)
		}

		resIAMAux := EvaluateAdoption(AdoptionEvalInput{
			Object:         bucketObj,
			ControllerType: k8s.ReconcilerTypeTerraform,
			Reads: []CapturedGCPRead{
				{Protocol: "http", Method: "POST", URL: "https://storage.googleapis.com/storage/v1/b/my-bucket:testIamPermissions", StatusCode: http.StatusOK, Body: `{"permissions":[]}`},
			},
		})
		if resIAMAux.LiveExists || resIAMAux.TargetResource != "" {
			t.Fatalf("auxiliary :testIamPermissions spoofed result: LiveExists=%v TargetResource=%q", resIAMAux.LiveExists, resIAMAux.TargetResource)
		}

		// Positive guard: IAMPolicy targeting a project via CRM :getIamPolicy MUST still resolve LiveExists=true.
		iamObj := makeUnstructured("iam.cnrm.cloud.google.com/v1beta1", "IAMPolicy", "default", "proj-iam")
		resIAMPolicy := EvaluateAdoption(AdoptionEvalInput{
			Object:         iamObj,
			ControllerType: k8s.ReconcilerTypeIAMPolicy,
			Reads: []CapturedGCPRead{
				{Protocol: "http", Method: "POST", URL: "https://cloudresourcemanager.googleapis.com/v1/projects/my-project:getIamPolicy", StatusCode: http.StatusOK, Body: `{"bindings":[]}`},
			},
		})
		if !resIAMPolicy.LiveExists {
			t.Errorf("IAMPolicy targeting project via CRM :getIamPolicy should resolve LiveExists=true")
		}
	})

	t.Run("IMMUTABLE_CONFLICT parses sensitive [redacted] multi-field ImmutableFieldsMutationError", func(t *testing.T) {
		immErr := k8s.NewImmutableFieldsMutationError([]string{
			"Field Name: masterAuth.password, Got: [redacted], Wanted: [redacted]",
			"Field Name: location, Got: EU, Wanted: US",
		})
		res := EvaluateAdoption(AdoptionEvalInput{
			Object:         u,
			ControllerType: k8s.ReconcilerTypeTerraform,
			Reads:          []CapturedGCPRead{liveRead},
			ReconcileErr:   fmt.Errorf("Update call failed: %w", immErr),
		})
		if res.Action != AdoptionActionImmutableConflict {
			t.Fatalf("Action = %s, want IMMUTABLE_CONFLICT", res.Action)
		}
		if len(res.ImmutableFields) != 2 || res.ImmutableFields[0] != "location" || res.ImmutableFields[1] != "masterAuth.password" {
			t.Errorf("ImmutableFields = %v, want [location masterAuth.password]", res.ImmutableFields)
		}

		immTwoSensitive := k8s.NewImmutableFieldsMutationError([]string{
			"Field Name: secretA, Got: [redacted], Wanted: [redacted]",
			"Field Name: secretB, Got: [redacted], Wanted: [redacted]",
		})
		res2 := EvaluateAdoption(AdoptionEvalInput{
			Object:         u,
			ControllerType: k8s.ReconcilerTypeTerraform,
			Reads:          []CapturedGCPRead{liveRead},
			ReconcileErr:   fmt.Errorf("Update call failed: %w", immTwoSensitive),
		})
		if res2.Action != AdoptionActionImmutableConflict {
			t.Fatalf("Action = %s, want IMMUTABLE_CONFLICT", res2.Action)
		}
		if len(res2.ImmutableFields) != 2 || res2.ImmutableFields[0] != "secretA" || res2.ImmutableFields[1] != "secretB" {
			t.Errorf("ImmutableFields = %v, want [secretA secretB]", res2.ImmutableFields)
		}
	})
}

func TestEvaluateAdoption_UnwrapPayloadLiveMapGuardAndWildcardMask(t *testing.T) {
	t.Run("single-field nested JSON Merge Patch is not falsely unwrapped when key exists in liveMap", func(t *testing.T) {
		svcObj := makeUnstructured("run.cnrm.cloud.google.com/v1beta1", "RunService", "default", "my-svc")
		liveJSON := `{"name":"svc","labels":{"a":"1"},"template":{"labels":{"env":"dev"}}}`
		patchJSON := `{"template":{"labels":{"env":"prod"}}}`
		res := EvaluateAdoption(AdoptionEvalInput{
			Object:         svcObj,
			ControllerType: k8s.ReconcilerTypeDirect,
			Reads: []CapturedGCPRead{
				{Protocol: "http", Method: "GET", URL: "https://run.googleapis.com/v2/projects/p/locations/us-central1/services/svc", StatusCode: http.StatusOK, Body: liveJSON},
			},
			BlockedWrites: []BlockedGCPError{
				{Method: http.MethodPatch, URL: "https://run.googleapis.com/v2/projects/p/locations/us-central1/services/svc", Body: patchJSON},
			},
		})
		if res.Action != AdoptionActionUpdate {
			t.Fatalf("Action = %s, want UPDATE", res.Action)
		}
		want := []FieldDiff{
			{Op: DiffOpModify, Path: "template.labels.env", Old: "dev", New: "prod"},
		}
		assertFieldDiffsEqual(t, res.Diffs, want)
	})

	t.Run("gRPC/GAPIC wrapper with parent envelope key still unwraps cleanly when liveMap has parent", func(t *testing.T) {
		folderObj := makeUnstructured("resourcemanager.cnrm.cloud.google.com/v1beta1", "Folder", "default", "my-folder")
		liveJSON := `{"name":"folders/1","parent":"organizations/9","displayName":"old"}`
		patchJSON := `{"folder":{"name":"folders/1","displayName":"new"},"parent":"organizations/9","updateMask":"display_name"}`
		res := EvaluateAdoption(AdoptionEvalInput{
			Object:         folderObj,
			ControllerType: k8s.ReconcilerTypeDirect,
			Reads: []CapturedGCPRead{
				{Protocol: "http", Method: "GET", URL: "https://cloudresourcemanager.googleapis.com/v3/folders/1", StatusCode: http.StatusOK, Body: liveJSON},
			},
			BlockedWrites: []BlockedGCPError{
				{Method: "GRPC", URL: "/google.cloud.resourcemanager.v3.Folders/UpdateFolder", Body: patchJSON},
			},
		})
		if res.Action != AdoptionActionUpdate {
			t.Fatalf("Action = %s, want UPDATE", res.Action)
		}
		want := []FieldDiff{
			{Op: DiffOpModify, Path: "displayName", Old: "old", New: "new"},
		}
		assertFieldDiffsEqual(t, res.Diffs, want)
	})

	t.Run("wildcard FieldMask '*' delegates to full replacement (wrapped and unwrapped)", func(t *testing.T) {
		topicObj := makeUnstructured("pubsub.cnrm.cloud.google.com/v1beta1", "PubSubTopic", "default", "t")
		liveJSON := `{
			"name": "projects/p/topics/t",
			"etag": "server-etag",
			"kmsKeyName": "projects/p/locations/global/keyRings/r/cryptoKeys/k",
			"messageRetentionDuration": "3600s",
			"labels": {"keep": "x", "removed": "old"}
		}`
		want := []FieldDiff{
			{Op: DiffOpRemove, Path: "kmsKeyName", Old: "projects/p/locations/global/keyRings/r/cryptoKeys/k"},
			{Op: DiffOpAdd, Path: "labels.added", New: "new"},
			{Op: DiffOpRemove, Path: "labels.removed", Old: "old"},
			{Op: DiffOpModify, Path: "messageRetentionDuration", Old: "3600s", New: "7200s"},
		}

		wrappedBody := `{
			"topic": {
				"name": "projects/p/topics/t",
				"messageRetentionDuration": "7200s",
				"labels": {"keep": "x", "added": "new"}
			},
			"updateMask": "*"
		}`
		resWrapped := EvaluateAdoption(AdoptionEvalInput{
			Object:         topicObj,
			ControllerType: k8s.ReconcilerTypeDirect,
			Reads:          []CapturedGCPRead{{Protocol: "http", Method: "GET", URL: "https://pubsub.googleapis.com/v1/projects/p/topics/t", StatusCode: http.StatusOK, Body: liveJSON}},
			BlockedWrites:  []BlockedGCPError{{Method: "PATCH", URL: "https://pubsub.googleapis.com/v1/projects/p/topics/t", Body: wrappedBody}},
		})
		if resWrapped.Action != AdoptionActionUpdate {
			t.Fatalf("wrapped wildcard Action = %s, want UPDATE", resWrapped.Action)
		}
		assertFieldDiffsEqual(t, resWrapped.Diffs, want)

		unwrappedBody := `{
			"name": "projects/p/topics/t",
			"messageRetentionDuration": "7200s",
			"labels": {"keep": "x", "added": "new"}
		}`
		resUnwrapped := EvaluateAdoption(AdoptionEvalInput{
			Object:         topicObj,
			ControllerType: k8s.ReconcilerTypeDirect,
			Reads:          []CapturedGCPRead{{Protocol: "http", Method: "GET", URL: "https://pubsub.googleapis.com/v1/projects/p/topics/t", StatusCode: http.StatusOK, Body: liveJSON}},
			BlockedWrites:  []BlockedGCPError{{Method: "PATCH", URL: "https://pubsub.googleapis.com/v1/projects/p/topics/t", Body: unwrappedBody, UpdateMask: []string{"*"}}},
		})
		if resUnwrapped.Action != AdoptionActionUpdate {
			t.Fatalf("unwrapped wildcard Action = %s, want UPDATE", resUnwrapped.Action)
		}
		assertFieldDiffsEqual(t, resUnwrapped.Diffs, want)
	})
}

func TestEvaluateAdoption_UnlabeledLabelsMergePatchAndCreateUnwrapGuards(t *testing.T) {
	t.Run("unlabeled StorageBucket PATCH adding labels matching live top-level keys (wire-only and with structured diffs)", func(t *testing.T) {
		bucketObj := makeUnstructured("storage.cnrm.cloud.google.com/v1beta1", "StorageBucket", "default", "unlabeled-bucket")
		liveJSON := `{"name":"unlabeled-bucket","location":"US","storageClass":"STANDARD","etag":"CAE=","id":"unlabeled-bucket"}`
		patchJSON := `{"labels":{"id":"team42","location":"us-east","name":"data-lake","managed-by-cnrm":"true"}}`
		want := []FieldDiff{
			{Op: DiffOpAdd, Path: "labels.id", New: "team42"},
			{Op: DiffOpAdd, Path: "labels.location", New: "us-east"},
			{Op: DiffOpAdd, Path: "labels.managed-by-cnrm", New: "true"},
			{Op: DiffOpAdd, Path: "labels.name", New: "data-lake"},
		}

		resWireOnly := EvaluateAdoption(AdoptionEvalInput{
			Object:         bucketObj,
			ControllerType: k8s.ReconcilerTypeTerraform,
			Reads: []CapturedGCPRead{
				{Protocol: "http", Method: http.MethodGet, URL: "https://storage.googleapis.com/storage/v1/b/unlabeled-bucket", StatusCode: http.StatusOK, Body: liveJSON},
			},
			BlockedWrites: []BlockedGCPError{
				{Method: http.MethodPatch, URL: "https://storage.googleapis.com/storage/v1/b/unlabeled-bucket", Body: patchJSON},
			},
		})
		if resWireOnly.Action != AdoptionActionUpdate {
			t.Fatalf("wire-only Action = %s, want UPDATE", resWireOnly.Action)
		}
		assertFieldDiffsEqual(t, resWireOnly.Diffs, want)

		sd := &structuredreporting.Diff{
			Controller: k8s.ReconcilerTypeTerraform,
			Fields: []structuredreporting.DiffField{
				{ID: "labels.%", Old: "0", New: "4"},
				{ID: "labels.id", Old: "", New: "team42"},
				{ID: "labels.location", Old: "", New: "us-east"},
				{ID: "labels.name", Old: "", New: "data-lake"},
				{ID: "labels.managed-by-cnrm", Old: "", New: "true"},
			},
		}
		resCombined := EvaluateAdoption(AdoptionEvalInput{
			Object:         bucketObj,
			ControllerType: k8s.ReconcilerTypeTerraform,
			Reads: []CapturedGCPRead{
				{Protocol: "http", Method: http.MethodGet, URL: "https://storage.googleapis.com/storage/v1/b/unlabeled-bucket", StatusCode: http.StatusOK, Body: liveJSON},
			},
			BlockedWrites: []BlockedGCPError{
				{Method: http.MethodPatch, URL: "https://storage.googleapis.com/storage/v1/b/unlabeled-bucket", Body: patchJSON},
			},
			StructuredDiffs: []*structuredreporting.Diff{sd},
		})
		if resCombined.Action != AdoptionActionUpdate {
			t.Fatalf("combined Action = %s, want UPDATE", resCombined.Action)
		}
		assertFieldDiffsEqual(t, resCombined.Diffs, want)
	})

	t.Run("unlabeled StorageBucket PATCH with ignored-server-field label key preserves labels.id and avoids false managed-by-cnrm-only warning", func(t *testing.T) {
		bucketObj := makeUnstructured("storage.cnrm.cloud.google.com/v1beta1", "StorageBucket", "default", "unlabeled-bucket")
		liveJSON := `{"name":"unlabeled-bucket","location":"US","id":"unlabeled-bucket","etag":"CAE="}`
		patchJSON := `{"labels":{"id":"team42","managed-by-cnrm":"true"}}`

		res := EvaluateAdoption(AdoptionEvalInput{
			Object:         bucketObj,
			ControllerType: k8s.ReconcilerTypeTerraform,
			Reads: []CapturedGCPRead{
				{Protocol: "http", Method: http.MethodGet, URL: "https://storage.googleapis.com/storage/v1/b/unlabeled-bucket", StatusCode: http.StatusOK, Body: liveJSON},
			},
			BlockedWrites: []BlockedGCPError{
				{Method: http.MethodPatch, URL: "https://storage.googleapis.com/storage/v1/b/unlabeled-bucket", Body: patchJSON},
			},
		})
		if res.Action != AdoptionActionUpdate {
			t.Fatalf("Action = %s, want UPDATE", res.Action)
		}
		want := []FieldDiff{
			{Op: DiffOpAdd, Path: "labels.id", New: "team42"},
			{Op: DiffOpAdd, Path: "labels.managed-by-cnrm", New: "true"},
		}
		assertFieldDiffsEqual(t, res.Diffs, want)
		for _, w := range res.Warnings {
			if strings.Contains(w, "managed-by-cnrm") {
				t.Errorf("unexpected false managed-by-cnrm-only warning: %q", w)
			}
		}
	})

	t.Run("unlabeled BigQueryDataset PATCH preserves label matching live location value (wire-only and with Direct structured diff)", func(t *testing.T) {
		dsObj := makeUnstructured("bigquery.cnrm.cloud.google.com/v1beta1", "BigQueryDataset", "default", "unlabeled-ds")
		liveJSON := `{"datasetReference":{"projectId":"my-proj","datasetId":"unlabeled_ds"},"location":"US","description":"existing"}`
		patchJSON := `{"labels":{"location":"US","managed-by-cnrm":"true"}}`
		want := []FieldDiff{
			{Op: DiffOpAdd, Path: "labels.location", New: "US"},
			{Op: DiffOpAdd, Path: "labels.managed-by-cnrm", New: "true"},
		}

		resWireOnly := EvaluateAdoption(AdoptionEvalInput{
			Object:         dsObj,
			ControllerType: k8s.ReconcilerTypeDirect,
			Reads: []CapturedGCPRead{
				{Protocol: "http", Method: http.MethodGet, URL: "https://bigquery.googleapis.com/bigquery/v2/projects/my-proj/datasets/unlabeled_ds", StatusCode: http.StatusOK, Body: liveJSON},
			},
			BlockedWrites: []BlockedGCPError{
				{Method: http.MethodPatch, URL: "https://bigquery.googleapis.com/bigquery/v2/projects/my-proj/datasets/unlabeled_ds", Body: patchJSON},
			},
		})
		if resWireOnly.Action != AdoptionActionUpdate {
			t.Fatalf("wire-only Action = %s, want UPDATE", resWireOnly.Action)
		}
		assertFieldDiffsEqual(t, resWireOnly.Diffs, want)

		sd := &structuredreporting.Diff{
			Controller: k8s.ReconcilerTypeDirect,
			Fields: []structuredreporting.DiffField{
				{ID: "labels", Old: nil, New: map[string]string{"location": "US", "managed-by-cnrm": "true"}},
			},
		}
		resCombined := EvaluateAdoption(AdoptionEvalInput{
			Object:         dsObj,
			ControllerType: k8s.ReconcilerTypeDirect,
			Reads: []CapturedGCPRead{
				{Protocol: "http", Method: http.MethodGet, URL: "https://bigquery.googleapis.com/bigquery/v2/projects/my-proj/datasets/unlabeled_ds", StatusCode: http.StatusOK, Body: liveJSON},
			},
			BlockedWrites: []BlockedGCPError{
				{Method: http.MethodPatch, URL: "https://bigquery.googleapis.com/bigquery/v2/projects/my-proj/datasets/unlabeled_ds", Body: patchJSON},
			},
			StructuredDiffs: []*structuredreporting.Diff{sd},
		})
		if resCombined.Action != AdoptionActionUpdate {
			t.Fatalf("combined Action = %s, want UPDATE", resCombined.Action)
		}
		assertFieldDiffsEqual(t, resCombined.Diffs, want)
	})

	t.Run("REST PATCH adding newly-created nested struct is not falsely unwrapped when liveMap lacks that key", func(t *testing.T) {
		svcObj := makeUnstructured("run.cnrm.cloud.google.com/v1beta1", "RunService", "default", "my-svc")
		liveJSON := `{"name":"svc","labels":{"a":"1"}}`
		patchJSON := `{"template":{"labels":{"env":"prod"}}}`

		res := EvaluateAdoption(AdoptionEvalInput{
			Object:         svcObj,
			ControllerType: k8s.ReconcilerTypeDirect,
			Reads: []CapturedGCPRead{
				{Protocol: "http", Method: http.MethodGet, URL: "https://run.googleapis.com/v2/projects/p/locations/us-central1/services/svc", StatusCode: http.StatusOK, Body: liveJSON},
			},
			BlockedWrites: []BlockedGCPError{
				{Method: http.MethodPatch, URL: "https://run.googleapis.com/v2/projects/p/locations/us-central1/services/svc", Body: patchJSON},
			},
		})
		if res.Action != AdoptionActionUpdate {
			t.Fatalf("Action = %s, want UPDATE", res.Action)
		}
		want := []FieldDiff{
			{Op: DiffOpAdd, Path: "template.labels.env", New: "prod"},
		}
		assertFieldDiffsEqual(t, res.Diffs, want)

		// Also verify REST PATCH with wildcard query updateMask=* does not unwrap a newly-created nested struct.
		resWildcard := EvaluateAdoption(AdoptionEvalInput{
			Object:         svcObj,
			ControllerType: k8s.ReconcilerTypeDirect,
			Reads: []CapturedGCPRead{
				{Protocol: "http", Method: http.MethodGet, URL: "https://run.googleapis.com/v2/projects/p/locations/us-central1/services/svc", StatusCode: http.StatusOK, Body: liveJSON},
			},
			BlockedWrites: []BlockedGCPError{
				{Method: http.MethodPatch, URL: "https://run.googleapis.com/v2/projects/p/locations/us-central1/services/svc?updateMask=*", Body: patchJSON, UpdateMask: []string{"*"}},
			},
		})
		if resWildcard.Action != AdoptionActionUpdate {
			t.Fatalf("wildcard Action = %s, want UPDATE", resWildcard.Action)
		}
		wantWildcard := []FieldDiff{
			{Op: DiffOpRemove, Path: "labels.a", Old: "1"},
			{Op: DiffOpRemove, Path: "name", Old: "svc"},
			{Op: DiffOpAdd, Path: "template.labels.env", New: "prod"},
		}
		assertFieldDiffsEqual(t, resWildcard.Diffs, wantWildcard)
	})

	t.Run("unwrapMutationPayload guards exact-key maps and non-envelope fields while preserving valid gRPC/POST wrappers", func(t *testing.T) {
		// Exact-key user maps are never unwrapped even on GRPC/POST when absent from liveMap.
		liveUnlabeled := map[string]any{"name": "res-1", "location": "US"}
		for _, mapKey := range []string{"labels", "userLabels", "user_labels", "resourceLabels", "annotations", "resourceTags", "tags"} {
			body := map[string]any{mapKey: map[string]any{"location": "us-east"}}
			got := unwrapMutationPayload(body, liveUnlabeled, nil, true)
			if _, ok := got[mapKey]; !ok {
				t.Errorf("unwrapMutationPayload unexpectedly unwrapped %q: got %+v", mapKey, got)
			}
		}

		// Non-envelope scalar field alongside parent + newly added nested struct prevents unwrapping.
		bodyWithScalar := map[string]any{
			"parent":      "organizations/9",
			"description": "new-desc",
			"template":    map[string]any{"location": "us-east"},
		}
		gotWithScalar := unwrapMutationPayload(bodyWithScalar, liveUnlabeled, nil, true)
		if _, ok := gotWithScalar["description"]; !ok {
			t.Errorf("unwrapMutationPayload unexpectedly unwrapped payload containing non-envelope scalar key: got %+v", gotWithScalar)
		}

		// Legitimate gRPC Update*Request with allowMissing/force/requestId/validateOnly/parent/updateMask unwraps cleanly.
		grpcObj := makeUnstructured("pubsub.cnrm.cloud.google.com/v1beta1", "PubSubTopic", "default", "t")
		resGRPC := EvaluateAdoption(AdoptionEvalInput{
			Object:         grpcObj,
			ControllerType: k8s.ReconcilerTypeDirect,
			Reads: []CapturedGCPRead{
				{Protocol: "grpc", Method: "GRPC", URL: "/google.pubsub.v1.Publisher/GetTopic", StatusCode: http.StatusOK, Body: `{"name":"projects/p/topics/t","messageRetentionDuration":"3600s"}`},
			},
			BlockedWrites: []BlockedGCPError{
				{
					Method: "GRPC",
					URL:    "/google.pubsub.v1.Publisher/UpdateTopic",
					Body:   `{"topic":{"name":"projects/p/topics/t","messageRetentionDuration":"7200s"},"updateMask":"message_retention_duration","allowMissing":true,"force":true,"requestId":"req-1","validateOnly":false}`,
				},
			},
		})
		if resGRPC.Action != AdoptionActionUpdate {
			t.Fatalf("gRPC wrapper Action = %s, want UPDATE", resGRPC.Action)
		}
		assertFieldDiffsEqual(t, resGRPC.Diffs, []FieldDiff{
			{Op: DiffOpModify, Path: "messageRetentionDuration", Old: "3600s", New: "7200s"},
		})

		// Legitimate gRPC Update*Request clearing a field with an empty inner resource message unwraps cleanly.
		resGRPCClear := EvaluateAdoption(AdoptionEvalInput{
			Object:         grpcObj,
			ControllerType: k8s.ReconcilerTypeDirect,
			Reads: []CapturedGCPRead{
				{Protocol: "grpc", Method: "GRPC", URL: "/google.pubsub.v1.Publisher/GetTopic", StatusCode: http.StatusOK, Body: `{"name":"projects/p/topics/t","kmsKeyName":"projects/p/locations/global/keyRings/r/cryptoKeys/k"}`},
			},
			BlockedWrites: []BlockedGCPError{
				{
					Method: "GRPC",
					URL:    "/google.pubsub.v1.Publisher/UpdateTopic",
					Body:   `{"topic":{},"updateMask":"kms_key_name"}`,
				},
			},
		})
		if resGRPCClear.Action != AdoptionActionUpdate {
			t.Fatalf("gRPC clear Action = %s, want UPDATE", resGRPCClear.Action)
		}
		assertFieldDiffsEqual(t, resGRPCClear.Diffs, []FieldDiff{
			{Op: DiffOpRemove, Path: "kmsKeyName", Old: "projects/p/locations/global/keyRings/r/cryptoKeys/k"},
		})

		// Bare gRPC UpdateSettings (no updateMask) and POST :setIamPolicy (no updateMask) still unwrap cleanly.
		iamObj := makeUnstructured("iam.cnrm.cloud.google.com/v1beta1", "IAMPolicy", "default", "proj-iam")
		resIAM := EvaluateAdoption(AdoptionEvalInput{
			Object:         iamObj,
			ControllerType: k8s.ReconcilerTypeIAMPolicy,
			Reads: []CapturedGCPRead{
				{Protocol: "http", Method: http.MethodPost, URL: "https://cloudresourcemanager.googleapis.com/v1/projects/p:getIamPolicy", StatusCode: http.StatusOK, Body: `{"bindings":[{"role":"roles/viewer","members":["user:a@example.com"]}],"version":1}`},
			},
			BlockedWrites: []BlockedGCPError{
				{
					Method: http.MethodPost,
					URL:    "https://cloudresourcemanager.googleapis.com/v1/projects/p:setIamPolicy",
					Body:   `{"policy":{"bindings":[{"role":"roles/editor","members":["user:a@example.com"]}],"version":3}}`,
				},
			},
		})
		if resIAM.Action != AdoptionActionUpdate {
			t.Fatalf("IAM setIamPolicy Action = %s, want UPDATE", resIAM.Action)
		}
		assertFieldDiffsEqual(t, resIAM.Diffs, []FieldDiff{
			{
				Op:   DiffOpModify,
				Path: "bindings",
				Old:  []any{map[string]any{"role": "roles/viewer", "members": []any{"user:a@example.com"}}},
				New:  []any{map[string]any{"role": "roles/editor", "members": []any{"user:a@example.com"}}},
			},
			{Op: DiffOpModify, Path: "version", Old: float64(1), New: float64(3)},
		})
	})

	t.Run("POST create preserves top-level fields and labels while real gRPC Create*Request still unwraps", func(t *testing.T) {
		bucketObj := makeUnstructured("storage.cnrm.cloud.google.com/v1beta1", "StorageBucket", "default", "new-bucket")
		notFoundRead := CapturedGCPRead{
			Protocol:   "http",
			Method:     http.MethodGet,
			URL:        "https://storage.googleapis.com/storage/v1/b/new-bucket",
			StatusCode: http.StatusNotFound,
			Body:       `{"error":{"code":404}}`,
		}

		// POST create with projectId + top-level scalar fields + labels must NOT unwrap labels.
		resPost := EvaluateAdoption(AdoptionEvalInput{
			Object:         bucketObj,
			ControllerType: k8s.ReconcilerTypeTerraform,
			Reads:          []CapturedGCPRead{notFoundRead},
			BlockedWrites: []BlockedGCPError{
				{
					Method: http.MethodPost,
					URL:    "https://storage.googleapis.com/storage/v1/b?project=my-proj",
					Body:   `{"projectId":"my-proj","name":"new-bucket","location":"US","labels":{"env":"prod","id":"team42"}}`,
				},
			},
		})
		if resPost.Action != AdoptionActionCreate {
			t.Fatalf("POST create Action = %s, want CREATE", resPost.Action)
		}
		assertFieldDiffsEqual(t, resPost.Diffs, []FieldDiff{
			{Op: DiffOpAdd, Path: "labels.env", New: "prod"},
			{Op: DiffOpAdd, Path: "labels.id", New: "team42"},
			{Op: DiffOpAdd, Path: "location", New: "US"},
			{Op: DiffOpAdd, Path: "name", New: "new-bucket"},
			{Op: DiffOpAdd, Path: "projectId", New: "my-proj"},
		})

		// Even with only projectId + labels (no other scalar fields), labels must NOT be unwrapped.
		resPostOnlyLabels := EvaluateAdoption(AdoptionEvalInput{
			Object:         bucketObj,
			ControllerType: k8s.ReconcilerTypeTerraform,
			Reads:          []CapturedGCPRead{notFoundRead},
			BlockedWrites: []BlockedGCPError{
				{
					Method: http.MethodPost,
					URL:    "https://storage.googleapis.com/storage/v1/b?project=my-proj",
					Body:   `{"projectId":"my-proj","labels":{"env":"prod"}}`,
				},
			},
		})
		if resPostOnlyLabels.Action != AdoptionActionCreate {
			t.Fatalf("POST labels-only create Action = %s, want CREATE", resPostOnlyLabels.Action)
		}
		assertFieldDiffsEqual(t, resPostOnlyLabels.Diffs, []FieldDiff{
			{Op: DiffOpAdd, Path: "labels.env", New: "prod"},
			{Op: DiffOpAdd, Path: "projectId", New: "my-proj"},
		})

		// Real gRPC Create*Request (parent + instanceId + instance) still unwraps cleanly.
		instObj := makeUnstructured("spanner.cnrm.cloud.google.com/v1beta1", "SpannerInstance", "default", "my-inst")
		resGRPCCreate := EvaluateAdoption(AdoptionEvalInput{
			Object:         instObj,
			ControllerType: k8s.ReconcilerTypeDirect,
			Reads: []CapturedGCPRead{
				{Protocol: "grpc", Method: "GRPC", URL: "/google.spanner.admin.instance.v1.InstanceAdmin/GetInstance", StatusCode: http.StatusNotFound},
			},
			BlockedWrites: []BlockedGCPError{
				{
					Method: "GRPC",
					URL:    "/google.spanner.admin.instance.v1.InstanceAdmin/CreateInstance",
					Body:   `{"parent":"projects/my-proj","instanceId":"my-inst","instance":{"displayName":"Prod Spanner","nodeCount":1,"labels":{"env":"prod"}}}`,
				},
			},
		})
		if resGRPCCreate.Action != AdoptionActionCreate {
			t.Fatalf("gRPC create Action = %s, want CREATE", resGRPCCreate.Action)
		}
		assertFieldDiffsEqual(t, resGRPCCreate.Diffs, []FieldDiff{
			{Op: DiffOpAdd, Path: "displayName", New: "Prod Spanner"},
			{Op: DiffOpAdd, Path: "labels.env", New: "prod"},
			{Op: DiffOpAdd, Path: "nodeCount", New: float64(1)},
		})

		// Create*Request with requestId + dataset also unwraps cleanly.
		dsObj := makeUnstructured("bigquery.cnrm.cloud.google.com/v1beta1", "BigQueryDataset", "default", "new-ds")
		resReqIDCreate := EvaluateAdoption(AdoptionEvalInput{
			Object:         dsObj,
			ControllerType: k8s.ReconcilerTypeDirect,
			Reads:          []CapturedGCPRead{notFoundRead},
			BlockedWrites: []BlockedGCPError{
				{
					Method: http.MethodPost,
					URL:    "https://bigquery.googleapis.com/bigquery/v2/projects/my-proj/datasets",
					Body:   `{"requestId":"req-123","dataset":{"location":"US","friendlyName":"Analytics"}}`,
				},
			},
		})
		if resReqIDCreate.Action != AdoptionActionCreate {
			t.Fatalf("requestId create Action = %s, want CREATE", resReqIDCreate.Action)
		}
		assertFieldDiffsEqual(t, resReqIDCreate.Diffs, []FieldDiff{
			{Op: DiffOpAdd, Path: "friendlyName", New: "Analytics"},
			{Op: DiffOpAdd, Path: "location", New: "US"},
		})
	})
}

type fakeUnlabeledGCPRoundTripper struct {
	mu       sync.Mutex
	mutating []string
	fixtures map[string]string
}

func (f *fakeUnlabeledGCPRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodGet {
		f.mu.Lock()
		f.mutating = append(f.mutating, req.Method+" "+req.URL.String())
		f.mu.Unlock()
		return &http.Response{
			StatusCode: http.StatusForbidden,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"error":{"code":403,"message":"unexpected mutating call"}}`)),
			Request:    req,
		}, nil
	}
	for pathPrefix, body := range f.fixtures {
		if strings.HasPrefix(req.URL.Path, pathPrefix) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(body)),
				Request:    req,
			}, nil
		}
	}
	return &http.Response{
		StatusCode: http.StatusNotFound,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(`{"error":{"code":404,"message":"not found"}}`)),
		Request:    req,
	}, nil
}

func (f *fakeUnlabeledGCPRoundTripper) MutatingCalls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, len(f.mutating))
	copy(out, f.mutating)
	return out
}

func TestAdoption_UnlabeledLiveResourcesPreservesLabelDiffs(t *testing.T) {
	fakeRT := &fakeUnlabeledGCPRoundTripper{
		fixtures: map[string]string{
			"/storage/v1/b/unlabeled-bucket": `{
				"kind": "storage#bucket",
				"id": "unlabeled-bucket",
				"selfLink": "https://www.googleapis.com/storage/v1/b/unlabeled-bucket",
				"projectNumber": "123456789",
				"name": "unlabeled-bucket",
				"location": "US",
				"storageClass": "STANDARD",
				"locationType": "multi-region",
				"metageneration": "1",
				"etag": "CAE="
			}`,
			"/bigquery/v2/projects/my-proj/datasets/unlabeled_ds": `{
				"kind": "bigquery#dataset",
				"id": "my-proj:unlabeled_ds",
				"selfLink": "https://bigquery.googleapis.com/bigquery/v2/projects/my-proj/datasets/unlabeled_ds",
				"datasetReference": {
					"datasetId": "unlabeled_ds",
					"projectId": "my-proj"
				},
				"location": "US",
				"description": "existing analytics dataset",
				"maxTimeTravelHours": "168",
				"etag": "abc123"
			}`,
		},
	}

	manifests := `apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: unlabeled-bucket
  labels:
    location: us-east
    id: team42
spec:
  location: US
  storageClass: STANDARD
---
apiVersion: bigquery.cnrm.cloud.google.com/v1beta1
kind: BigQueryDataset
metadata:
  name: unlabeled-ds
  annotations:
    cnrm.cloud.google.com/reconciler: direct
  labels:
    location: us-east
    id: team42
spec:
  resourceID: unlabeled_ds
  location: US
  description: existing analytics dataset
  maxTimeTravelHours: "168"
`

	report, err := RunLocalAdoption(context.Background(), LocalAdoptionOptions{
		UseStdin:                 true,
		Stdin:                    strings.NewReader(manifests),
		Project:                  "my-proj",
		UpstreamGCPAuthorization: oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "fake-token"}),
		UpstreamGCPHTTPClient:    &http.Client{Transport: fakeRT},
	})
	if err != nil {
		t.Fatalf("RunLocalAdoption failed: %v", err)
	}
	if mut := fakeRT.MutatingCalls(); len(mut) != 0 {
		t.Fatalf("read-only violation: mutating HTTP requests reached upstream: %v", mut)
	}
	if len(report.Resources) != 2 {
		t.Fatalf("expected 2 resource results, got %d: %+v", len(report.Resources), report.Resources)
	}

	wantDiffs := []FieldDiff{
		{Op: DiffOpAdd, Path: "labels.id", New: "team42"},
		{Op: DiffOpAdd, Path: "labels.location", New: "us-east"},
		{Op: DiffOpAdd, Path: "labels.managed-by-cnrm", New: "true"},
	}

	for _, tc := range []struct {
		idx            int
		wantKind       string
		wantController string
	}{
		{idx: 0, wantKind: "StorageBucket", wantController: "tf"},
		{idx: 1, wantKind: "BigQueryDataset", wantController: "direct"},
	} {
		res := report.Resources[tc.idx]
		if res.Kind != tc.wantKind {
			t.Errorf("resource[%d].Kind = %q, want %q", tc.idx, res.Kind, tc.wantKind)
		}
		if res.ControllerType != tc.wantController {
			t.Errorf("%s ControllerType = %q, want %q", tc.wantKind, res.ControllerType, tc.wantController)
		}
		if !res.LiveExists {
			t.Errorf("%s LiveExists = false, want true", tc.wantKind)
		}
		if res.Action != AdoptionActionUpdate {
			t.Fatalf("%s Action = %s, want UPDATE (errors=%v, diffs=%+v)", tc.wantKind, res.Action, res.Errors, res.Diffs)
		}
		if len(res.PlannedCalls) == 0 || res.PlannedCalls[0].Method != http.MethodPatch {
			t.Errorf("%s PlannedCalls = %+v, want blocked PATCH call", tc.wantKind, res.PlannedCalls)
		}
		if len(res.Warnings) != 0 {
			t.Errorf("%s unexpected warnings: %v", tc.wantKind, res.Warnings)
		}
		assertFieldDiffsEqual(t, res.Diffs, wantDiffs)
	}
}

func TestFormatAdoptionReport_TextJSONYAML(t *testing.T) {
	report := &AdoptionReport{
		Resources: []ResourceAdoptionResult{
			{
				APIVersion:     "storage.cnrm.cloud.google.com/v1beta1",
				Kind:           "StorageBucket",
				Namespace:      "default",
				Name:           "my-bucket",
				ControllerType: "tf",
				Action:         AdoptionActionUpdate,
				LiveExists:     true,
				TargetResource: "https://storage.googleapis.com/storage/v1/b/my-bucket",
				Diffs: []FieldDiff{
					{Op: DiffOpAdd, Path: "labels.env", New: "prod"},
					{Op: DiffOpModify, Path: "storageClass", Old: "STANDARD", New: "NEARLINE"},
				},
				PlannedCalls: []PlannedGCPCall{
					{Method: "PATCH", URL: "https://storage.googleapis.com/storage/v1/b/my-bucket"},
				},
			},
			{
				APIVersion:     "pubsub.cnrm.cloud.google.com/v1beta1",
				Kind:           "PubSubTopic",
				Namespace:      "default",
				Name:           "my-topic",
				ControllerType: "direct",
				Action:         AdoptionActionNoOp,
				LiveExists:     true,
				TargetResource: "https://pubsub.googleapis.com/v1/projects/my-project/topics/my-topic",
			},
		},
	}
	report.ComputeSummary()

	textOut, err := FormatAdoptionReport(report, "text")
	if err != nil {
		t.Fatalf("FormatAdoptionReport(text): %v", err)
	}
	for _, want := range []string{
		"Config Connector Adoption Preview",
		"~ StorageBucket default/my-bucket [UPDATE] (controller: tf)",
		`+ labels.env: "prod"`,
		`! storageClass: "STANDARD" -> "NEARLINE"`,
		"planned GCP calls (blocked):",
		"= PubSubTopic default/my-topic [NO_OP] (controller: direct)",
		"No changes. Resource matches live GCP state and is safe to adopt.",
		"Plan: 1 no-op, 1 to update, 0 to create, 0 immutable conflict, 0 errors.",
	} {
		if !strings.Contains(textOut, want) {
			t.Errorf("text report missing %q:\n%s", want, textOut)
		}
	}

	jsonOut, err := FormatAdoptionReport(report, "json")
	if err != nil {
		t.Fatalf("FormatAdoptionReport(json): %v", err)
	}
	var decodedJSON AdoptionReport
	if err := json.Unmarshal([]byte(jsonOut), &decodedJSON); err != nil {
		t.Fatalf("invalid JSON output: %v\n%s", err, jsonOut)
	}
	if decodedJSON.Summary.Total != 2 || decodedJSON.Summary.NoOp != 1 || decodedJSON.Summary.Update != 1 {
		t.Errorf("unexpected JSON summary: %+v", decodedJSON.Summary)
	}

	yamlOut, err := FormatAdoptionReport(report, "yaml")
	if err != nil {
		t.Fatalf("FormatAdoptionReport(yaml): %v", err)
	}
	var decodedYAML AdoptionReport
	if err := sigsyaml.Unmarshal([]byte(yamlOut), &decodedYAML); err != nil {
		t.Fatalf("invalid YAML output: %v\n%s", err, yamlOut)
	}
	if decodedYAML.Summary.Total != 2 || decodedYAML.Resources[0].Kind != "StorageBucket" {
		t.Errorf("unexpected YAML report: %+v", decodedYAML)
	}

	if _, err := FormatAdoptionReport(report, "csv"); err == nil {
		t.Errorf("expected error for unsupported format csv")
	}
}

func assertFieldDiffsEqual(t *testing.T, got, want []FieldDiff) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("diff count = %d, want %d\ngot:  %+v\nwant: %+v", len(got), len(want), got, want)
	}
	for i := range want {
		if got[i].Op != want[i].Op || got[i].Path != want[i].Path || !semanticEqual(got[i].Old, want[i].Old) || !semanticEqual(got[i].New, want[i].New) {
			t.Errorf("diff[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}
