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

package secretmanager

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	gcp "cloud.google.com/go/secretmanager/apiv1"
	pb "cloud.google.com/go/secretmanager/apiv1/secretmanagerpb"
	refsv1beta1secret "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1/secret"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/secretmanager/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/lifecyclehandler"
	"google.golang.org/api/option"
	"google.golang.org/protobuf/types/known/timestamppb"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func newTestSecretVersionServer(t *testing.T) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		resp := map[string]interface{}{
			"name":       "projects/test-project/secrets/test-secret/versions/1",
			"state":      "ENABLED",
			"createTime": "1970-01-01T00:00:00Z",
		}
		if strings.HasSuffix(r.URL.Path, ":disable") {
			resp["state"] = "DISABLED"
			_ = json.NewEncoder(w).Encode(resp)
			return
		}
		if strings.HasSuffix(r.URL.Path, ":enable") {
			resp["state"] = "ENABLED"
			_ = json.NewEncoder(w).Encode(resp)
			return
		}
		if strings.HasSuffix(r.URL.Path, ":addVersion") {
			_ = json.NewEncoder(w).Encode(resp)
			return
		}
		if strings.Contains(r.URL.Path, "/versions/1") {
			_ = json.NewEncoder(w).Encode(resp)
			return
		}
		http.NotFound(w, r)
	}))
}

func setupTestSecretVersionAdapter(t *testing.T, srv *httptest.Server, desiredEnabled bool, resourceID string) (*SecretVersionAdapter, *unstructured.Unstructured, *directbase.CreateOperation, *directbase.UpdateOperation) {
	ctx := context.Background()

	scheme := runtime.NewScheme()
	if err := krm.AddToScheme(scheme); err != nil {
		t.Fatalf("AddToScheme failed: %v", err)
	}

	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(krm.SecretManagerSecretVersionGVK)
	u.SetName("test-secretversion")
	u.SetNamespace("test-ns")
	u.SetAnnotations(map[string]string{
		"cnrm.cloud.google.com/project-id": "test-project",
	})

	k8sClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(u).
		WithRuntimeObjects(u).
		Build()

	gcpClient, err := gcp.NewRESTClient(ctx,
		option.WithEndpoint(srv.URL),
		option.WithoutAuthentication(),
		option.WithHTTPClient(srv.Client()),
	)
	if err != nil {
		t.Fatalf("NewRESTClient failed: %v", err)
	}

	secretVal := "super-secret"
	desired := &krm.SecretManagerSecretVersion{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-secretversion",
			Namespace: "test-ns",
			Annotations: map[string]string{
				"cnrm.cloud.google.com/project-id": "test-project",
			},
		},
		Spec: krm.SecretManagerSecretVersionSpec{
			Enabled:    &desiredEnabled,
			ResourceID: &resourceID,
			SecretRef: &krm.SecretRef{
				External: "projects/test-project/secrets/test-secret",
			},
			SecretData: &krm.SecretData_OneOf{
				Legacy: &refsv1beta1secret.Legacy{
					Value: &secretVal,
				},
			},
		},
	}

	id, err := krm.NewSecretVersionIdentity(ctx, k8sClient, desired, u)
	if err != nil {
		t.Fatalf("NewSecretVersionIdentity failed: %v", err)
	}

	adapter := &SecretVersionAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   desired,
		reader:    k8sClient,
	}

	createOp := directbase.NewCreateOperation(lifecyclehandler.LifecycleHandler{}, k8sClient, u)
	updateOp := directbase.NewUpdateOperation(lifecyclehandler.LifecycleHandler{}, k8sClient, u)

	return adapter, u, createOp, updateOp
}

func TestSecretManagerSecretVersion_Create_ExternalRef_Success(t *testing.T) {
	ctx := context.Background()
	srv := newTestSecretVersionServer(t)
	defer srv.Close()

	adapter, u, createOp, _ := setupTestSecretVersionAdapter(t, srv, true, "")

	if err := adapter.Create(ctx, createOp); err != nil {
		t.Fatalf("Create() unexpected error: %v", err)
	}

	extRef, found, err := unstructured.NestedString(u.Object, "status", "externalRef")
	if err != nil {
		t.Fatalf("reading status.externalRef: %v", err)
	}
	if !found || extRef == "" {
		t.Fatalf("expected status.externalRef to be populated on Create() success, got found=%v, extRef=%q", found, extRef)
	}
	want := "projects/test-project/secrets/test-secret/versions/1"
	if extRef != want {
		t.Errorf("status.externalRef = %q, want %q", extRef, want)
	}
}

func TestSecretManagerSecretVersion_Create_Disabled_ExternalRef(t *testing.T) {
	ctx := context.Background()
	srv := newTestSecretVersionServer(t)
	defer srv.Close()

	adapter, u, createOp, _ := setupTestSecretVersionAdapter(t, srv, false, "")

	if err := adapter.Create(ctx, createOp); err != nil {
		t.Fatalf("Create() unexpected error: %v", err)
	}

	extRef, found, err := unstructured.NestedString(u.Object, "status", "externalRef")
	if err != nil {
		t.Fatalf("reading status.externalRef: %v", err)
	}
	if !found || extRef == "" {
		t.Fatalf("expected status.externalRef to be populated on Create() disabled, got found=%v, extRef=%q", found, extRef)
	}
	want := "projects/test-project/secrets/test-secret/versions/1"
	if extRef != want {
		t.Errorf("status.externalRef = %q, want %q", extRef, want)
	}
}

func TestSecretManagerSecretVersion_Update_EmptyStatus_Acquisition_NoDiff(t *testing.T) {
	ctx := context.Background()
	srv := newTestSecretVersionServer(t)
	defer srv.Close()

	// Acquired resource starts with empty status, resourceID="1", enabled=true
	adapter, u, _, updateOp := setupTestSecretVersionAdapter(t, srv, true, "1")

	found, err := adapter.Find(ctx)
	if err != nil || !found {
		t.Fatalf("Find() = (%v, %v), want (true, nil)", found, err)
	}

	// Update on no-diff path starting with completely empty status
	if err := adapter.Update(ctx, updateOp); err != nil {
		t.Fatalf("Update() unexpected error: %v", err)
	}

	extRef, found, err := unstructured.NestedString(u.Object, "status", "externalRef")
	if err != nil {
		t.Fatalf("reading status.externalRef: %v", err)
	}
	if !found || extRef == "" {
		t.Fatalf("expected status.externalRef to be populated on Update() with empty status (acquisition), got found=%v, extRef=%q", found, extRef)
	}
	want := "projects/test-project/secrets/test-secret/versions/1"
	if extRef != want {
		t.Errorf("status.externalRef = %q, want %q", extRef, want)
	}

	version, found, err := unstructured.NestedString(u.Object, "status", "version")
	if err != nil || !found || version != "1" {
		t.Errorf("status.version = (%q, found=%v), want %q", version, found, "1")
	}
}

func TestSecretManagerSecretVersion_Update_Disable_ExternalRef(t *testing.T) {
	ctx := context.Background()
	srv := newTestSecretVersionServer(t)
	defer srv.Close()

	adapter, u, _, updateOp := setupTestSecretVersionAdapter(t, srv, false, "1")

	found, err := adapter.Find(ctx)
	if err != nil || !found {
		t.Fatalf("Find() = (%v, %v), want (true, nil)", found, err)
	}

	if err := adapter.Update(ctx, updateOp); err != nil {
		t.Fatalf("Update() unexpected error: %v", err)
	}

	extRef, found, err := unstructured.NestedString(u.Object, "status", "externalRef")
	if err != nil {
		t.Fatalf("reading status.externalRef: %v", err)
	}
	if !found || extRef == "" {
		t.Fatalf("expected status.externalRef to be populated on Update() disable, got found=%v, extRef=%q", found, extRef)
	}
	want := "projects/test-project/secrets/test-secret/versions/1"
	if extRef != want {
		t.Errorf("status.externalRef = %q, want %q", extRef, want)
	}
}

func TestSecretManagerSecretVersion_Update_Enable_ExternalRef(t *testing.T) {
	ctx := context.Background()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		resp := map[string]interface{}{
			"name":       "projects/test-project/secrets/test-secret/versions/1",
			"state":      "DISABLED",
			"createTime": "1970-01-01T00:00:00Z",
		}
		if strings.HasSuffix(r.URL.Path, ":enable") {
			resp["state"] = "ENABLED"
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	adapter, u, _, updateOp := setupTestSecretVersionAdapter(t, srv, true, "1")

	adapter.actual = &pb.SecretVersion{
		Name:       "projects/test-project/secrets/test-secret/versions/1",
		State:      pb.SecretVersion_DISABLED,
		CreateTime: timestamppb.Now(),
	}

	if err := adapter.Update(ctx, updateOp); err != nil {
		t.Fatalf("Update() unexpected error: %v", err)
	}

	extRef, found, err := unstructured.NestedString(u.Object, "status", "externalRef")
	if err != nil {
		t.Fatalf("reading status.externalRef: %v", err)
	}
	if !found || extRef == "" {
		t.Fatalf("expected status.externalRef to be populated on Update() enable, got found=%v, extRef=%q", found, extRef)
	}
	want := "projects/test-project/secrets/test-secret/versions/1"
	if extRef != want {
		t.Errorf("status.externalRef = %q, want %q", extRef, want)
	}
}
