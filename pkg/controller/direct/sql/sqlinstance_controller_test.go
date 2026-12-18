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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"google.golang.org/api/option"
	api "google.golang.org/api/sqladmin/v1beta4"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/sql/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/lifecyclehandler"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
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

func TestSQLOperationError(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		op      *api.Operation
		wantErr string // empty means no error expected
	}{
		{
			name: "nil operation",
			op:   nil,
		},
		{
			name: "successful operation",
			op:   &api.Operation{Status: "DONE"},
		},
		{
			name: "stockout",
			op: &api.Operation{
				Status: "DONE",
				Error: &api.OperationErrors{
					Errors: []*api.OperationError{
						{Code: "ERROR_STOCKOUT", Message: "The zone or region does not have sufficient resources to handle the request at the moment."},
					},
				},
			},
			wantErr: "ERROR_STOCKOUT: The zone or region does not have sufficient resources",
		},
		{
			name: "multiple errors",
			op: &api.Operation{
				Status: "DONE",
				Error: &api.OperationErrors{
					Errors: []*api.OperationError{
						{Code: "CODE_A", Message: "first"},
						nil,
						{Code: "CODE_B", Message: "second"},
					},
				},
			},
			wantErr: "CODE_A: first; CODE_B: second",
		},
		{
			name: "error without details",
			op: &api.Operation{
				Status: "DONE",
				Error:  &api.OperationErrors{},
			},
			wantErr: "operation reported an error without details",
		},
	}
	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := sqlOperationError(tc.op)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("sqlOperationError() = %v, want nil", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("sqlOperationError() = %v, want error containing %q", err, tc.wantErr)
			}
		})
	}
}

// newFakeSQLOperationsService returns an OperationsService backed by an httptest server
// that serves every request with the given status code and JSON body.
func newFakeSQLOperationsService(t *testing.T, statusCode int, body string) *api.OperationsService {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(statusCode)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	svc, err := api.NewService(context.Background(), option.WithEndpoint(srv.URL+"/"), option.WithHTTPClient(srv.Client()))
	if err != nil {
		t.Fatalf("creating sqladmin service: %v", err)
	}
	return api.NewOperationsService(svc)
}

func TestPollForLROCompletion(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		initialOp  *api.Operation
		statusCode int    // response of the fake operations.get endpoint
		body       string // response of the fake operations.get endpoint
		wantErr    string // empty means no error expected
	}{
		{
			name:      "already done and successful",
			initialOp: &api.Operation{Name: "op-1", Status: "DONE"},
		},
		{
			name: "already done with error",
			initialOp: &api.Operation{Name: "op-1", Status: "DONE", Error: &api.OperationErrors{
				Errors: []*api.OperationError{{Code: "ERROR_STOCKOUT", Message: "no capacity"}},
			}},
			wantErr: "SQLInstance test-instance create operation op-1 failed: ERROR_STOCKOUT: no capacity",
		},
		{
			name:       "polled until done and successful",
			initialOp:  &api.Operation{Name: "op-1", Status: "PENDING"},
			statusCode: http.StatusOK,
			body:       `{"name": "op-1", "status": "DONE"}`,
		},
		{
			name:       "polled until done with error",
			initialOp:  &api.Operation{Name: "op-1", Status: "PENDING"},
			statusCode: http.StatusOK,
			body:       `{"name": "op-1", "status": "DONE", "error": {"kind": "sql#operationErrors", "errors": [{"kind": "sql#operationError", "code": "ERROR_STOCKOUT", "message": "no capacity"}]}}`,
			wantErr:    "SQLInstance test-instance create operation op-1 failed: ERROR_STOCKOUT: no capacity",
		},
		{
			// Previously this dereferenced the nil operation returned by Do() and panicked.
			name:       "getting the operation fails",
			initialOp:  &api.Operation{Name: "op-1", Status: "PENDING"},
			statusCode: http.StatusNotFound,
			body:       `{"error": {"code": 404, "message": "operation not found"}}`,
			wantErr:    "getting SQLInstance test-instance create operation op-1 failed",
		},
	}
	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a := &sqlInstanceAdapter{projectID: "test-project", resourceID: "test-instance"}
			if tc.statusCode != 0 {
				a.sqlOperationsClient = newFakeSQLOperationsService(t, tc.statusCode, tc.body)
			}

			err := a.pollForLROCompletion(context.Background(), tc.initialOp, "create")
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("pollForLROCompletion() = %v, want nil", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("pollForLROCompletion() = %v, want error containing %q", err, tc.wantErr)
			}
		})
	}
}

func TestCheckInstanceCanBeReconciled(t *testing.T) {
	t.Parallel()
	for _, state := range []string{"", "RUNNABLE", "PENDING_CREATE", "MAINTENANCE", "SUSPENDED"} {
		if err := checkInstanceCanBeReconciled("test-project", &api.DatabaseInstance{Name: "test-instance", State: state}); err != nil {
			t.Errorf("checkInstanceCanBeReconciled(state=%q) = %v, want nil", state, err)
		}
	}
	if err := checkInstanceCanBeReconciled("test-project", nil); err != nil {
		t.Errorf("checkInstanceCanBeReconciled(nil) = %v, want nil", err)
	}

	err := checkInstanceCanBeReconciled("test-project", &api.DatabaseInstance{Name: "test-instance", State: "FAILED"})
	if err == nil {
		t.Fatalf("checkInstanceCanBeReconciled(state=FAILED) = nil, want error")
	}
	for _, want := range []string{`instance "test-instance" is in state FAILED`, "--instance=test-instance --project=test-project"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("checkInstanceCanBeReconciled(state=FAILED) = %q, want it to contain %q", err, want)
		}
	}
}

// statusRecordingClient is a client.Client that only supports status updates and
// counts them. Any other call panics, because the embedded client.Client is nil.
type statusRecordingClient struct {
	client.Client
	statusUpdates int
}

func (c *statusRecordingClient) Status() client.SubResourceWriter {
	return &statusRecordingWriter{c: c}
}

type statusRecordingWriter struct {
	client.SubResourceWriter
	c *statusRecordingClient
}

func (w *statusRecordingWriter) Update(_ context.Context, _ client.Object, _ ...client.SubResourceUpdateOption) error {
	w.c.statusUpdates++
	return nil
}

// TestUpdate_FailedInstanceIsNotReported asserts that an instance in FAILED state is
// reported as Ready=False (UpdateFailed) without returning an error, so that it is not
// retried with exponential backoff, and that no GCP call (e.g. instances.update) is
// attempted. The GCP clients are nil, so any attempted call would panic.
func TestUpdate_FailedInstanceIsNotReported(t *testing.T) {
	t.Parallel()
	a := &sqlInstanceAdapter{
		projectID:  "test-project",
		resourceID: "test-instance",
		desired:    &krm.SQLInstance{},
		actual: &api.DatabaseInstance{
			Name:           "test-instance",
			State:          "FAILED",
			ConnectionName: "test-project:us-central1:test-instance",
		},
		fieldMeta: map[string]*FieldMetadata{},
	}
	u := &unstructured.Unstructured{Object: map[string]any{}}
	u.SetGeneration(2)
	kube := &statusRecordingClient{}

	updateOp := directbase.NewUpdateOperation(lifecyclehandler.LifecycleHandler{}, kube, u)
	if err := a.Update(context.Background(), updateOp); err != nil {
		t.Fatalf("Update() = %v, want nil", err)
	}
	if !updateOp.HasSetReadyCondition {
		t.Errorf("Update() did not set the Ready condition; the reconciler would overwrite it with UpToDate")
	}
	if kube.statusUpdates != 1 {
		t.Errorf("Update() wrote status %d times, want 1", kube.statusUpdates)
	}

	resource, err := k8s.NewResource(u)
	if err != nil {
		t.Fatalf("converting object to resource: %v", err)
	}
	ready, found := k8s.GetReadyCondition(resource)
	if !found {
		t.Fatalf("Update() did not set a Ready condition, status = %v", u.Object["status"])
	}
	if ready.Status != corev1.ConditionFalse || ready.Reason != k8s.UpdateFailed {
		t.Errorf("Ready condition = {Status: %s, Reason: %s}, want {Status: False, Reason: %s}", ready.Status, ready.Reason, k8s.UpdateFailed)
	}
	for _, want := range []string{`instance "test-instance" is in state FAILED`, "--instance=test-instance --project=test-project"} {
		if !strings.Contains(ready.Message, want) {
			t.Errorf("Ready condition message = %q, want it to contain %q", ready.Message, want)
		}
	}
	if got, _, _ := unstructured.NestedString(u.Object, "status", "connectionName"); got != "test-project:us-central1:test-instance" {
		t.Errorf("status.connectionName = %q, want it to be populated from the instance", got)
	}
	if got, _, _ := unstructured.NestedInt64(u.Object, "status", "observedGeneration"); got != 2 {
		t.Errorf("status.observedGeneration = %d, want 2", got)
	}

	// Reconciling again with an unchanged instance must not write the same status again.
	updateOp = directbase.NewUpdateOperation(lifecyclehandler.LifecycleHandler{}, kube, u)
	if err := a.Update(context.Background(), updateOp); err != nil {
		t.Fatalf("second Update() = %v, want nil", err)
	}
	if kube.statusUpdates != 1 {
		t.Errorf("second Update() wrote status again (%d writes in total), want no redundant write", kube.statusUpdates)
	}
}
