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

package privilegedaccessmanager

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	gcp "cloud.google.com/go/privilegedaccessmanager/apiv1"
	privilegedaccessmanagerpb "cloud.google.com/go/privilegedaccessmanager/apiv1/privilegedaccessmanagerpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/privilegedaccessmanager/v1beta1"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/lifecyclehandler"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
	"google.golang.org/api/option"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
)

type mockListener struct {
	diffs []*structuredreporting.Diff
}

func (m *mockListener) OnError(ctx context.Context, err error, args ...any) {}
func (m *mockListener) OnDiff(ctx context.Context, diff *structuredreporting.Diff) {
	m.diffs = append(m.diffs, diff)
}
func (m *mockListener) OnReconcileStart(ctx context.Context, u *unstructured.Unstructured, t k8s.ReconcilerType) {
}
func (m *mockListener) OnReconcileEnd(ctx context.Context, u *unstructured.Unstructured, result reconcile.Result, err error, t k8s.ReconcilerType) {
}

type mockTransport struct {
	roundTripFunc func(*http.Request) (*http.Response, error)
}

func (t *mockTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return t.roundTripFunc(req)
}

func jsonHTTPResponse(statusCode int, body string) *http.Response {
	return &http.Response{
		StatusCode: statusCode,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func newTestPAMClient(t *testing.T, fn func(*http.Request) (*http.Response, error)) *gcp.Client {
	t.Helper()
	httpClient := &http.Client{
		Transport: &mockTransport{roundTripFunc: fn},
	}
	client, err := gcp.NewRESTClient(
		context.Background(),
		option.WithHTTPClient(httpClient),
		option.WithoutAuthentication(),
	)
	if err != nil {
		t.Fatalf("gcp.NewRESTClient() error = %v", err)
	}
	t.Cleanup(func() {
		_ = client.Close()
	})
	return client
}

func newTestDesiredAndActual(id *krm.PrivilegedAccessManagerEntitlementIdentity, forceDeletion *bool) (*krm.PrivilegedAccessManagerEntitlement, *privilegedaccessmanagerpb.Entitlement) {
	desired := &krm.PrivilegedAccessManagerEntitlement{
		Spec: krm.PrivilegedAccessManagerEntitlementSpec{
			Location:           direct.PtrTo(id.Location),
			MaxRequestDuration: direct.PtrTo("1800s"),
			EligibleUsers: []krm.AccessControlEntry{
				{
					Principals: []string{"user:alice@example.com"},
				},
			},
			PrivilegedAccess: &krm.PrivilegedAccess{
				GcpIAMAccess: &krm.GcpIamAccess{
					RoleBindings: []krm.RoleBinding{
						{Role: direct.PtrTo("roles/viewer")},
					},
				},
			},
			RequesterJustificationConfig: &krm.RequesterJustificationConfig{
				NotMandatory: &runtime.RawExtension{Raw: []byte("{}")},
			},
			ForceDeletion: forceDeletion,
		},
	}
	if id.Project != "" {
		desired.Spec.ProjectRef = &refs.ProjectRef{External: "projects/" + id.Project}
	} else if id.Folder != "" {
		desired.Spec.FolderRef = &refs.FolderRef{External: "folders/" + id.Folder}
	} else if id.Organization != "" {
		desired.Spec.OrganizationRef = &refs.OrganizationRef{External: "organizations/" + id.Organization}
	}

	now := timestamppb.New(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))
	actual := &privilegedaccessmanagerpb.Entitlement{
		Name:               id.FullyQualifiedName(),
		CreateTime:         now,
		UpdateTime:         now,
		State:              privilegedaccessmanagerpb.Entitlement_AVAILABLE,
		Etag:               "test-etag",
		MaxRequestDuration: durationpb.New(30 * time.Minute),
		EligibleUsers: []*privilegedaccessmanagerpb.AccessControlEntry{
			{
				Principals: []string{"user:alice@example.com"},
			},
		},
		PrivilegedAccess: &privilegedaccessmanagerpb.PrivilegedAccess{
			AccessType: &privilegedaccessmanagerpb.PrivilegedAccess_GcpIamAccess_{
				GcpIamAccess: &privilegedaccessmanagerpb.PrivilegedAccess_GcpIamAccess{
					ResourceType: "cloudresourcemanager.googleapis.com/Project",
					Resource:     "//cloudresourcemanager.googleapis.com/" + id.Container(),
					RoleBindings: []*privilegedaccessmanagerpb.PrivilegedAccess_GcpIamAccess_RoleBinding{
						{Role: "roles/viewer"},
					},
				},
			},
		},
		RequesterJustificationConfig: &privilegedaccessmanagerpb.Entitlement_RequesterJustificationConfig{
			JustificationType: &privilegedaccessmanagerpb.Entitlement_RequesterJustificationConfig_NotMandatory_{
				NotMandatory: &privilegedaccessmanagerpb.Entitlement_RequesterJustificationConfig_NotMandatory{},
			},
		},
	}
	return desired, actual
}

func TestAdapter_Delete_ForceDeletion(t *testing.T) {
	ctx := context.Background()

	projectID := &krm.PrivilegedAccessManagerEntitlementIdentity{
		Project:     "test-project",
		Location:    "global",
		Entitlement: "test-entitlement",
	}
	folderID := &krm.PrivilegedAccessManagerEntitlementIdentity{
		Folder:      "123456",
		Location:    "global",
		Entitlement: "test-entitlement",
	}
	orgID := &krm.PrivilegedAccessManagerEntitlementIdentity{
		Organization: "987654",
		Location:     "global",
		Entitlement:  "test-entitlement",
	}

	tests := []struct {
		name              string
		id                *krm.PrivilegedAccessManagerEntitlementIdentity
		forceDeletion     *bool
		statusCode        int
		responseBody      string
		wantForceParam    bool
		wantForceParamVal string
		wantDeleted       bool
		wantErrContains   string
	}{
		{
			name:           "project scope forceDeletion nil omits force query param",
			id:             projectID,
			forceDeletion:  nil,
			statusCode:     http.StatusOK,
			wantForceParam: false,
			wantDeleted:    true,
		},
		{
			name:           "project scope forceDeletion false omits force query param",
			id:             projectID,
			forceDeletion:  direct.PtrTo(false),
			statusCode:     http.StatusOK,
			wantForceParam: false,
			wantDeleted:    true,
		},
		{
			name:              "project scope forceDeletion true sends force=true",
			id:                projectID,
			forceDeletion:     direct.PtrTo(true),
			statusCode:        http.StatusOK,
			wantForceParam:    true,
			wantForceParamVal: "true",
			wantDeleted:       true,
		},
		{
			name:              "folder scope forceDeletion true sends force=true",
			id:                folderID,
			forceDeletion:     direct.PtrTo(true),
			statusCode:        http.StatusOK,
			wantForceParam:    true,
			wantForceParamVal: "true",
			wantDeleted:       true,
		},
		{
			name:              "organization scope forceDeletion true sends force=true",
			id:                orgID,
			forceDeletion:     direct.PtrTo(true),
			statusCode:        http.StatusOK,
			wantForceParam:    true,
			wantForceParamVal: "true",
			wantDeleted:       true,
		},
		{
			name:           "404 not found with forceDeletion nil returns false nil",
			id:             projectID,
			forceDeletion:  nil,
			statusCode:     http.StatusNotFound,
			responseBody:   `{"error":{"code":404,"message":"not found","status":"NOT_FOUND"}}`,
			wantForceParam: false,
			wantDeleted:    false,
		},
		{
			name:              "404 not found with forceDeletion true returns false nil",
			id:                projectID,
			forceDeletion:     direct.PtrTo(true),
			statusCode:        http.StatusNotFound,
			responseBody:      `{"error":{"code":404,"message":"not found","status":"NOT_FOUND"}}`,
			wantForceParam:    true,
			wantForceParamVal: "true",
			wantDeleted:       false,
		},
		{
			name:            "400 failed precondition without force returns error",
			id:              projectID,
			forceDeletion:   direct.PtrTo(false),
			statusCode:      http.StatusBadRequest,
			responseBody:    `{"error":{"code":400,"message":"Resource '\"projects/test-project/locations/global/entitlements/test-entitlement\"' has nested resources. If the API supports cascading delete, set 'force' to true to delete it and its nested resources.","status":"FAILED_PRECONDITION"}}`,
			wantForceParam:  false,
			wantDeleted:     false,
			wantErrContains: "has nested resources",
		},
		{
			name:              "400 failed precondition with force true and open grants returns error",
			id:                projectID,
			forceDeletion:     direct.PtrTo(true),
			statusCode:        http.StatusBadRequest,
			responseBody:      `{"error":{"code":400,"message":"The Entitlement cannot be deleted when there are open Grants. Make sure there are no open Grants and retry the operation.","status":"FAILED_PRECONDITION"}}`,
			wantForceParam:    true,
			wantForceParamVal: "true",
			wantDeleted:       false,
			wantErrContains:   "open Grants",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var capturedReq *http.Request
			requestCount := 0

			body := tc.responseBody
			if body == "" {
				body = `{"name":"` + tc.id.ParentString() + `/operations/op-1","done":true,"response":{"@type":"type.googleapis.com/google.cloud.privilegedaccessmanager.v1.Entitlement","name":"` + tc.id.FullyQualifiedName() + `","state":5}}`
			}

			gcpClient := newTestPAMClient(t, func(req *http.Request) (*http.Response, error) {
				requestCount++
				capturedReq = req.Clone(req.Context())
				return jsonHTTPResponse(tc.statusCode, body), nil
			})

			desired, actual := newTestDesiredAndActual(tc.id, tc.forceDeletion)
			adapter := &Adapter{
				id:        tc.id,
				gcpClient: gcpClient,
				desired:   desired,
				actual:    actual,
			}

			u := &unstructured.Unstructured{}
			u.SetGroupVersionKind(krm.PrivilegedAccessManagerEntitlementGVK)
			u.SetName("test-entitlement")
			u.SetNamespace("default")
			deleteOp := directbase.NewDeleteOperation(fake.NewClientBuilder().Build(), u)

			deleted, err := adapter.Delete(ctx, deleteOp)
			if tc.wantErrContains != "" {
				if err == nil {
					t.Fatalf("Delete() error = nil, want error containing %q", tc.wantErrContains)
				}
				if !strings.Contains(err.Error(), tc.wantErrContains) {
					t.Fatalf("Delete() error = %q, want substring %q", err.Error(), tc.wantErrContains)
				}
			} else if err != nil {
				t.Fatalf("Delete() unexpected error = %v", err)
			}

			if deleted != tc.wantDeleted {
				t.Errorf("Delete() deleted = %v, want %v", deleted, tc.wantDeleted)
			}
			if requestCount != 1 {
				t.Fatalf("HTTP request count = %d, want 1", requestCount)
			}
			if capturedReq.Method != http.MethodDelete {
				t.Errorf("HTTP method = %q, want %q", capturedReq.Method, http.MethodDelete)
			}
			wantPath := "/v1/" + tc.id.FullyQualifiedName()
			if capturedReq.URL.Path != wantPath {
				t.Errorf("HTTP path = %q, want %q", capturedReq.URL.Path, wantPath)
			}
			q := capturedReq.URL.Query()
			if q.Has("force") != tc.wantForceParam {
				t.Errorf("query has force = %v, want %v (raw query: %s)", q.Has("force"), tc.wantForceParam, capturedReq.URL.RawQuery)
			}
			if tc.wantForceParam && q.Get("force") != tc.wantForceParamVal {
				t.Errorf("query force = %q, want %q", q.Get("force"), tc.wantForceParamVal)
			}
		})
	}
}

func TestAdapter_Update_ForceDeletionToggleEmitsNoPatch(t *testing.T) {
	id := &krm.PrivilegedAccessManagerEntitlementIdentity{
		Project:     "test-project",
		Location:    "global",
		Entitlement: "test-entitlement",
	}

	scheme := runtime.NewScheme()
	_ = krm.AddToScheme(scheme)

	noOpCases := []struct {
		name        string
		transitions []*bool
	}{
		{
			name:        "nil to true to false to nil",
			transitions: []*bool{direct.PtrTo(true), direct.PtrTo(false), nil},
		},
		{
			name:        "nil to false",
			transitions: []*bool{direct.PtrTo(false)},
		},
	}

	for _, tc := range noOpCases {
		t.Run(tc.name, func(t *testing.T) {
			listener := &mockListener{}
			ctx := structuredreporting.ContextWithListener(context.Background(), listener)

			httpCalls := 0
			gcpClient := newTestPAMClient(t, func(req *http.Request) (*http.Response, error) {
				httpCalls++
				t.Fatalf("unexpected HTTP request %s %s", req.Method, req.URL.String())
				return nil, nil
			})

			u := &unstructured.Unstructured{}
			u.SetGroupVersionKind(krm.PrivilegedAccessManagerEntitlementGVK)
			u.SetName("test-entitlement")
			u.SetNamespace("default")
			k8sClient := fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(u).Build()
			lh := lifecyclehandler.LifecycleHandler{Recorder: record.NewFakeRecorder(10)}

			for i, forceDeletion := range tc.transitions {
				desired, actual := newTestDesiredAndActual(id, forceDeletion)
				adapter := &Adapter{
					id:        id,
					gcpClient: gcpClient,
					desired:   desired,
					actual:    actual,
				}
				updateOp := directbase.NewUpdateOperation(lh, k8sClient, u)

				if err := adapter.Update(ctx, updateOp); err != nil {
					t.Fatalf("transition %d Update() unexpected error = %v", i, err)
				}
				if httpCalls != 0 {
					t.Errorf("transition %d HTTP calls = %d, want 0", i, httpCalls)
				}
				if len(listener.diffs) != 0 {
					t.Errorf("transition %d structuredreporting diffs = %d, want 0", i, len(listener.diffs))
				}

				externalRef, found, err := unstructured.NestedString(u.Object, "status", "externalRef")
				if err != nil || !found {
					t.Fatalf("transition %d status.externalRef found=%v err=%v, want populated", i, found, err)
				}
				if externalRef != direct.ValueOf(id.AsExternalRef()) {
					t.Errorf("transition %d status.externalRef = %q, want %q", i, externalRef, direct.ValueOf(id.AsExternalRef()))
				}

				observedState, found, err := unstructured.NestedMap(u.Object, "status", "observedState")
				if err != nil || !found {
					t.Fatalf("transition %d status.observedState found=%v err=%v, want populated", i, found, err)
				}
				if observedState["state"] != "AVAILABLE" {
					t.Errorf("transition %d status.observedState.state = %v, want AVAILABLE", i, observedState["state"])
				}
				if observedState["etag"] != "test-etag" {
					t.Errorf("transition %d status.observedState.etag = %v, want test-etag", i, observedState["etag"])
				}
			}
		})
	}

	t.Run("combined forceDeletion toggle and maxRequestDuration change patches only maxRequestDuration", func(t *testing.T) {
		listener := &mockListener{}
		ctx := structuredreporting.ContextWithListener(context.Background(), listener)

		var patchMethod string
		var patchUpdateMask string
		var patchBody map[string]any
		httpCalls := 0

		gcpClient := newTestPAMClient(t, func(req *http.Request) (*http.Response, error) {
			httpCalls++
			patchMethod = req.Method
			patchUpdateMask = req.URL.Query().Get("updateMask")
			rawBody, err := io.ReadAll(req.Body)
			if err != nil {
				t.Fatalf("reading PATCH body: %v", err)
			}
			if err := json.Unmarshal(rawBody, &patchBody); err != nil {
				t.Fatalf("unmarshaling PATCH body: %v", err)
			}
			resp := `{"name":"` + id.ParentString() + `/operations/op-update-1","done":true,"response":{"@type":"type.googleapis.com/google.cloud.privilegedaccessmanager.v1.Entitlement","name":"` + id.FullyQualifiedName() + `","state":2,"etag":"updated-etag","maxRequestDuration":"3600s"}}`
			return jsonHTTPResponse(http.StatusOK, resp), nil
		})

		desired, actual := newTestDesiredAndActual(id, direct.PtrTo(true))
		desired.Spec.MaxRequestDuration = direct.PtrTo("3600s")

		adapter := &Adapter{
			id:        id,
			gcpClient: gcpClient,
			desired:   desired,
			actual:    actual,
		}

		u := &unstructured.Unstructured{}
		u.SetGroupVersionKind(krm.PrivilegedAccessManagerEntitlementGVK)
		u.SetName("test-entitlement")
		u.SetNamespace("default")
		k8sClient := fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(u).Build()
		lh := lifecyclehandler.LifecycleHandler{Recorder: record.NewFakeRecorder(10)}
		updateOp := directbase.NewUpdateOperation(lh, k8sClient, u)

		if err := adapter.Update(ctx, updateOp); err != nil {
			t.Fatalf("Update() unexpected error = %v", err)
		}
		if httpCalls != 1 {
			t.Fatalf("HTTP calls = %d, want 1", httpCalls)
		}
		if patchMethod != http.MethodPatch {
			t.Errorf("HTTP method = %q, want %q", patchMethod, http.MethodPatch)
		}
		if patchUpdateMask != "maxRequestDuration" {
			t.Errorf("updateMask = %q, want %q", patchUpdateMask, "maxRequestDuration")
		}
		if _, hasForce := patchBody["forceDeletion"]; hasForce {
			t.Errorf("PATCH body unexpectedly contains forceDeletion: %v", patchBody)
		}
		if _, hasForce := patchBody["force"]; hasForce {
			t.Errorf("PATCH body unexpectedly contains force: %v", patchBody)
		}
		if len(listener.diffs) != 1 {
			t.Fatalf("structuredreporting diffs = %d, want 1", len(listener.diffs))
		}
		diffFields := listener.diffs[0].FieldIDs()
		if len(diffFields) != 1 || diffFields[0] != "max_request_duration.as_duration" {
			t.Errorf("diff fields = %v, want [max_request_duration.as_duration]", diffFields)
		}
		etag, found, err := unstructured.NestedString(u.Object, "status", "observedState", "etag")
		if err != nil || !found || etag != "updated-etag" {
			t.Errorf("status.observedState.etag = %q (found=%v, err=%v), want updated-etag", etag, found, err)
		}
	})
}

func TestAdapter_Export_OmitsForceDeletion(t *testing.T) {
	ctx := context.Background()
	id := &krm.PrivilegedAccessManagerEntitlementIdentity{
		Project:     "test-project",
		Location:    "global",
		Entitlement: "test-entitlement",
	}
	desired, actual := newTestDesiredAndActual(id, direct.PtrTo(true))
	adapter := &Adapter{
		id:      id,
		desired: desired,
		actual:  actual,
	}

	exported, err := adapter.Export(ctx)
	if err != nil {
		t.Fatalf("Export() unexpected error = %v", err)
	}
	if _, found, err := unstructured.NestedFieldNoCopy(exported.Object, "spec", "forceDeletion"); err != nil {
		t.Fatalf("inspecting exported spec.forceDeletion: %v", err)
	} else if found {
		t.Errorf("exported object unexpectedly includes spec.forceDeletion")
	}
	maxDur, found, err := unstructured.NestedString(exported.Object, "spec", "maxRequestDuration")
	if err != nil || !found || maxDur != "30m0s" {
		t.Errorf("exported spec.maxRequestDuration = %q (found=%v, err=%v), want 30m0s", maxDur, found, err)
	}
}
