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
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	computev1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/v1alpha1"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/sql/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/lifecyclehandler"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"google.golang.org/api/option"
	api "google.golang.org/api/sqladmin/v1beta4"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

type recordedSQLRequest struct {
	Method string
	Path   string
	Body   map[string]any
}

type fakeSQLBackend struct {
	t               *testing.T
	failPatch       bool
	requests        []recordedSQLRequest
	currentInstance *api.DatabaseInstance
}

func (f *fakeSQLBackend) roundTrip(req *http.Request) (*http.Response, error) {
	var bodyMap map[string]any
	if req.Body != nil {
		raw, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &bodyMap); err != nil {
				return nil, fmt.Errorf("decoding request body: %w", err)
			}
		}
	}
	f.requests = append(f.requests, recordedSQLRequest{
		Method: req.Method,
		Path:   req.URL.Path,
		Body:   bodyMap,
	})

	writeJSON := func(statusCode int, payload any) (*http.Response, error) {
		b, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		return &http.Response{
			StatusCode: statusCode,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(string(b))),
		}, nil
	}

	switch {
	case req.Method == http.MethodPost && strings.HasSuffix(req.URL.Path, "/instances"):
		// Mirror real Cloud SQL: reject networkAttachmentUri on insert.
		var inst api.DatabaseInstance
		raw, _ := json.Marshal(bodyMap)
		_ = json.Unmarshal(raw, &inst)
		if inst.Settings != nil && inst.Settings.IpConfiguration != nil && inst.Settings.IpConfiguration.PscConfig != nil && inst.Settings.IpConfiguration.PscConfig.NetworkAttachmentUri != "" {
			return writeJSON(http.StatusBadRequest, map[string]any{
				"error": map[string]any{"code": 400, "message": "networkAttachmentUri cannot be set on insert"},
			})
		}
		inst.State = "RUNNABLE"
		inst.ConnectionName = "test-project:europe-north2:" + inst.Name
		inst.PscServiceAttachmentLink = "projects/tenanta-tp/regions/europe-north2/serviceAttachments/sa-1"
		if inst.Settings.BackupConfiguration == nil {
			inst.Settings.BackupConfiguration = &api.BackupConfiguration{}
		}
		inst.Settings.SettingsVersion = 1
		f.currentInstance = &inst
		return writeJSON(http.StatusOK, &api.Operation{Name: "op-create", Status: "DONE"})

	case req.Method == http.MethodPatch && strings.Contains(req.URL.Path, "/instances/"):
		if f.failPatch {
			return writeJSON(http.StatusInternalServerError, map[string]any{
				"error": map[string]any{"code": 500, "message": "injected patch failure"},
			})
		}
		var patch api.DatabaseInstance
		raw, _ := json.Marshal(bodyMap)
		_ = json.Unmarshal(raw, &patch)
		if patch.MaintenanceVersion != "" {
			f.currentInstance.MaintenanceVersion = patch.MaintenanceVersion
		}
		if patch.Settings != nil && patch.Settings.IpConfiguration != nil && patch.Settings.IpConfiguration.PscConfig != nil {
			if f.currentInstance.Settings.IpConfiguration.PscConfig == nil {
				f.currentInstance.Settings.IpConfiguration.PscConfig = &api.PscConfig{}
			}
			if patch.Settings.IpConfiguration.PscConfig.NetworkAttachmentUri != "" {
				f.currentInstance.Settings.IpConfiguration.PscConfig.NetworkAttachmentUri = patch.Settings.IpConfiguration.PscConfig.NetworkAttachmentUri
			}
		}
		f.currentInstance.Settings.SettingsVersion++
		f.currentInstance.DnsName = "post-patch.example.europe-north2.sql.goog."
		return writeJSON(http.StatusOK, &api.Operation{Name: "op-patch", Status: "DONE"})

	case req.Method == http.MethodPut && strings.Contains(req.URL.Path, "/instances/"):
		var updated api.DatabaseInstance
		raw, _ := json.Marshal(bodyMap)
		_ = json.Unmarshal(raw, &updated)
		updated.State = "RUNNABLE"
		updated.ConnectionName = f.currentInstance.ConnectionName
		updated.PscServiceAttachmentLink = f.currentInstance.PscServiceAttachmentLink
		updated.DnsName = "post-update.example.europe-north2.sql.goog."
		if updated.Settings.BackupConfiguration == nil {
			updated.Settings.BackupConfiguration = &api.BackupConfiguration{}
		}
		updated.Settings.SettingsVersion = f.currentInstance.Settings.SettingsVersion + 1
		f.currentInstance = &updated
		return writeJSON(http.StatusOK, &api.Operation{Name: "op-update", Status: "DONE"})

	case req.Method == http.MethodGet && strings.HasSuffix(req.URL.Path, "/users"):
		return writeJSON(http.StatusOK, &api.UsersListResponse{Items: []*api.User{}})

	case req.Method == http.MethodGet && strings.Contains(req.URL.Path, "/instances/"):
		return writeJSON(http.StatusOK, f.currentInstance)

	default:
		f.t.Fatalf("unexpected HTTP request: %s %s", req.Method, req.URL.Path)
		return nil, nil
	}
}

func newFakeSQLAdapter(t *testing.T, desired *krm.SQLInstance, backend *fakeSQLBackend) (*sqlInstanceAdapter, *unstructured.Unstructured, *directbase.CreateOperation, *directbase.UpdateOperation) {
	t.Helper()
	httpClient := &http.Client{Transport: roundTripFunc(backend.roundTrip)}
	svc, err := api.NewService(context.Background(), option.WithHTTPClient(httpClient))
	if err != nil {
		t.Fatalf("api.NewService failed: %v", err)
	}

	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(krm.SQLInstanceGVK)
	u.SetName("test-instance")
	u.SetNamespace("default")

	scheme := runtime.NewScheme()
	k8sClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(u).Build()
	lh := lifecyclehandler.LifecycleHandler{Recorder: record.NewFakeRecorder(10)}
	createOp := directbase.NewCreateOperation(lh, k8sClient, u)
	updateOp := directbase.NewUpdateOperation(lh, k8sClient, u)

	adapter := &sqlInstanceAdapter{
		kube:                k8sClient,
		projectID:           "test-project",
		resourceID:          "test-instance",
		desired:             desired,
		sqlInstancesClient:  svc.Instances,
		sqlOperationsClient: svc.Operations,
		sqlUsersClient:      svc.Users,
		fieldMeta:           map[string]*FieldMetadata{},
	}
	return adapter, u, createOp, updateOp
}

func basePSCDesired(naExternal string) *krm.SQLInstance {
	var naRef *computev1alpha1.ComputeNetworkAttachmentRef
	if naExternal != "" {
		naRef = &computev1alpha1.ComputeNetworkAttachmentRef{External: naExternal}
	}
	return &krm.SQLInstance{
		Spec: krm.SQLInstanceSpec{
			ResourceID:      direct.PtrTo("test-instance"),
			DatabaseVersion: direct.PtrTo("POSTGRES_16"),
			Region:          direct.PtrTo("europe-north2"),
			Settings: krm.InstanceSettings{
				Tier: "db-custom-1-3840",
				IpConfiguration: &krm.InstanceIpConfiguration{
					Ipv4Enabled: direct.PtrTo(false),
					PscConfig: []krm.InstancePscConfig{
						{
							PscEnabled:              direct.PtrTo(true),
							AllowedConsumerProjects: []string{"test-project"},
							NetworkAttachmentRef:    naRef,
						},
					},
				},
			},
		},
	}
}

func TestSQLInstanceCreate_TwoStepNetworkAttachment(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	const naURI = "projects/test-project/regions/europe-north2/networkAttachments/na-1"

	backend := &fakeSQLBackend{t: t}
	desired := basePSCDesired(naURI)
	adapter, u, createOp, updateOp := newFakeSQLAdapter(t, desired, backend)

	if err := adapter.Create(ctx, createOp); err != nil {
		t.Fatalf("Create() failed: %v", err)
	}

	// Verify POST omitted networkAttachmentUri and follow-up minimal PATCH sent only networkAttachmentUri.
	var postReq, patchReq *recordedSQLRequest
	for i := range backend.requests {
		r := &backend.requests[i]
		switch r.Method {
		case http.MethodPost:
			postReq = r
		case http.MethodPatch:
			patchReq = r
		}
	}
	if postReq == nil {
		t.Fatalf("expected POST /instances request")
	}
	postPsc, _, _ := unstructured.NestedMap(postReq.Body, "settings", "ipConfiguration", "pscConfig")
	if _, found := postPsc["networkAttachmentUri"]; found {
		t.Errorf("expected POST /instances to omit networkAttachmentUri, got %v", postPsc)
	}

	if patchReq == nil {
		t.Fatalf("expected follow-up PATCH request for networkAttachmentUri")
	}
	patchPsc, found, _ := unstructured.NestedMap(patchReq.Body, "settings", "ipConfiguration", "pscConfig")
	if !found {
		t.Fatalf("expected settings.ipConfiguration.pscConfig in PATCH body, got %v", patchReq.Body)
	}
	if got := patchPsc["networkAttachmentUri"]; got != naURI {
		t.Errorf("expected PATCH networkAttachmentUri %q, got %v", naURI, got)
	}
	if len(patchPsc) != 1 {
		t.Errorf("expected minimal PATCH containing only networkAttachmentUri, got %v", patchPsc)
	}

	// Verify desired still has NetworkAttachmentRef restored and status reflects post-patch GET.
	if gotRef := adapter.desired.Spec.Settings.IpConfiguration.PscConfig[0].NetworkAttachmentRef; gotRef == nil || gotRef.External != naURI {
		t.Errorf("expected desired NetworkAttachmentRef to be restored to %q, got %+v", naURI, gotRef)
	}
	dnsName, _, _ := unstructured.NestedString(u.Object, "status", "dnsName")
	if dnsName != "post-patch.example.europe-north2.sql.goog." {
		t.Errorf("expected status.dnsName from post-patch GET, got %q", dnsName)
	}
	if u.GetAnnotations()[k8s.LastChangedCookieAnnotation] == "" {
		t.Fatalf("expected last-changed-cookie annotation to be set after Create")
	}

	// Subsequent cookie comparison against the post-patch instance must match (no spurious Update).
	upToDate, err := adapter.CompareLastModifiedCookie(ctx, updateOp, backend.currentInstance)
	if err != nil {
		t.Fatalf("CompareLastModifiedCookie() failed: %v", err)
	}
	if !upToDate {
		t.Errorf("expected CompareLastModifiedCookie() == true after two-step Create, got false")
	}
}

func TestSQLInstanceCreate_MaintenanceVersionAndNetworkAttachment(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	const naURI = "projects/test-project/regions/europe-north2/networkAttachments/na-1"
	const mv = "POSTGRES_16_1.R20250101.01_00"

	backend := &fakeSQLBackend{t: t}
	desired := basePSCDesired(naURI)
	desired.Spec.MaintenanceVersion = direct.PtrTo(mv)
	adapter, _, createOp, updateOp := newFakeSQLAdapter(t, desired, backend)

	if err := adapter.Create(ctx, createOp); err != nil {
		t.Fatalf("Create() failed: %v", err)
	}

	var patches []recordedSQLRequest
	for _, r := range backend.requests {
		if r.Method == http.MethodPatch {
			patches = append(patches, r)
		}
	}
	if len(patches) != 2 {
		t.Fatalf("expected 2 sequential PATCH calls (maintenanceVersion then networkAttachmentUri), got %d", len(patches))
	}
	if patches[0].Body["maintenanceVersion"] != mv {
		t.Errorf("expected first PATCH to set maintenanceVersion %q, got %v", mv, patches[0].Body)
	}
	if _, hasSettings := patches[0].Body["settings"]; hasSettings {
		t.Errorf("expected first PATCH not to combine settings with maintenanceVersion, got %v", patches[0].Body)
	}
	patch2URI, _, _ := unstructured.NestedString(patches[1].Body, "settings", "ipConfiguration", "pscConfig", "networkAttachmentUri")
	if patch2URI != naURI {
		t.Errorf("expected second PATCH to set networkAttachmentUri %q, got %q", naURI, patch2URI)
	}
	if _, hasMV := patches[1].Body["maintenanceVersion"]; hasMV {
		t.Errorf("expected second PATCH not to include maintenanceVersion, got %v", patches[1].Body)
	}
	if adapter.desired.Spec.MaintenanceVersion == nil || *adapter.desired.Spec.MaintenanceVersion != mv {
		t.Errorf("expected desired MaintenanceVersion to be restored, got %v", adapter.desired.Spec.MaintenanceVersion)
	}

	upToDate, err := adapter.CompareLastModifiedCookie(ctx, updateOp, backend.currentInstance)
	if err != nil {
		t.Fatalf("CompareLastModifiedCookie() failed: %v", err)
	}
	if !upToDate {
		t.Errorf("expected CompareLastModifiedCookie() == true after combined Create, got false")
	}
}

func TestSQLInstanceCreate_WithoutNetworkAttachment_NoExtraPatch(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	backend := &fakeSQLBackend{t: t}
	desired := basePSCDesired("")
	adapter, _, createOp, _ := newFakeSQLAdapter(t, desired, backend)

	if err := adapter.Create(ctx, createOp); err != nil {
		t.Fatalf("Create() failed: %v", err)
	}
	for _, r := range backend.requests {
		if r.Method == http.MethodPatch {
			t.Errorf("did not expect PATCH when networkAttachmentRef is unset, got %v", r.Body)
		}
	}
}

func TestSQLInstanceCreate_PatchFailureRecoversOnUpdate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	const naURI = "projects/test-project/regions/europe-north2/networkAttachments/na-1"

	backend := &fakeSQLBackend{t: t, failPatch: true}
	desired := basePSCDesired(naURI)
	adapter, _, createOp, updateOp := newFakeSQLAdapter(t, desired, backend)

	if err := adapter.Create(ctx, createOp); err == nil {
		t.Fatalf("expected Create() to return error when follow-up PATCH fails")
	}
	if backend.currentInstance == nil {
		t.Fatalf("expected instance to exist after insertInstance succeeded")
	}

	// On the next reconcile, Find sets actual (without networkAttachmentUri) and Update must
	// NOT falsely match the cookie written by insertInstance; it must attach via PUT.
	backend.failPatch = false
	adapter.actual = backend.currentInstance
	if err := adapter.Update(ctx, updateOp); err != nil {
		t.Fatalf("recovery Update() failed: %v", err)
	}
	if got := backend.currentInstance.Settings.IpConfiguration.PscConfig.NetworkAttachmentUri; got != naURI {
		t.Errorf("expected recovery Update() to attach %q, got %q", naURI, got)
	}
	upToDate, err := adapter.CompareLastModifiedCookie(ctx, updateOp, backend.currentInstance)
	if err != nil {
		t.Fatalf("CompareLastModifiedCookie() failed: %v", err)
	}
	if !upToDate {
		t.Errorf("expected CompareLastModifiedCookie() == true after recovery Update(), got false")
	}
}

func TestSQLInstanceCreate_FailFastWhenPscDisabled(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	const naURI = "projects/test-project/regions/europe-north2/networkAttachments/na-1"

	for _, tc := range []struct {
		name       string
		pscEnabled *bool
	}{
		{name: "pscEnabled false", pscEnabled: direct.PtrTo(false)},
		{name: "pscEnabled nil", pscEnabled: nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			backend := &fakeSQLBackend{t: t}
			desired := basePSCDesired(naURI)
			desired.Spec.Settings.IpConfiguration.PscConfig[0].PscEnabled = tc.pscEnabled
			adapter, _, createOp, _ := newFakeSQLAdapter(t, desired, backend)

			err := adapter.Create(ctx, createOp)
			if err == nil {
				t.Fatalf("expected Create() to fail fast when %s with networkAttachmentRef set", tc.name)
			}
			if !strings.Contains(err.Error(), "pscEnabled") {
				t.Errorf("expected error mentioning pscEnabled, got: %v", err)
			}
			if len(backend.requests) != 0 {
				t.Errorf("expected zero GCP API calls on fail-fast validation, got %d", len(backend.requests))
			}
		})
	}
}
