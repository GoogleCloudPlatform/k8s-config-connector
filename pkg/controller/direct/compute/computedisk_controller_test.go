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

package compute

import (
	"context"
	"net/http"
	"strings"
	"testing"

	computepb "cloud.google.com/go/compute/apiv1/computepb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1/secret"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/lifecyclehandler"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/testing/protocmp"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

const (
	testRawKey        = "SGVsbG8gZnJvbSBHb29nbGUgQ2xvdWQgUGxhdGZvcm0="
	testRsaWrappedKey = "cnNhLXdyYXBwZWQta2V5"
)

func TestComputeDiskAdapterForObjectResolvesDiskEncryptionKeySecret(t *testing.T) {
	obj := newTestComputeDisk(&krm.DiskDiskEncryptionKey{
		RawKey: secretKeyRef("csek", "rawKey"),
	})
	obj.SetAnnotations(map[string]string{k8s.ProjectIDAnnotation: "test-project"})
	u := toUnstructured(t, obj)
	wantObject := u.DeepCopy()
	wantKey := &computepb.CustomerEncryptionKey{RawKey: direct.PtrTo(testRawKey)}
	model := &computeDiskModel{config: &config.ControllerConfig{HTTPClient: &http.Client{}}}
	op := &directbase.AdapterForObjectOperation{Reader: newTestSecretReader(t), Object: u}

	adapter, err := model.AdapterForObject(context.Background(), op)

	if err != nil {
		t.Fatalf("AdapterForObject() unexpected error: %v", err)
	}
	got, ok := adapter.(*ComputeDiskAdapter)
	if !ok {
		t.Fatalf("AdapterForObject() returned %T, want *ComputeDiskAdapter", adapter)
	}
	if diff := cmp.Diff(wantKey, got.desired.GetDiskEncryptionKey(), protocmp.Transform()); diff != "" {
		t.Errorf("desired DiskEncryptionKey mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(wantObject, u); diff != "" {
		t.Errorf("AdapterForObject() changed the Kubernetes object (-want +got):\n%s", diff)
	}
}

func TestResolveDiskEncryptionKeySecrets(t *testing.T) {
	tests := []struct {
		name    string
		key     *krm.DiskDiskEncryptionKey
		wantKey *computepb.CustomerEncryptionKey
	}{
		{
			name:    "no diskEncryptionKey",
			key:     nil,
			wantKey: nil,
		},
		{
			name: "rawKey value is kept",
			key: &krm.DiskDiskEncryptionKey{
				RawKey: &secret.Legacy{Value: direct.PtrTo(testRawKey)},
			},
			wantKey: &computepb.CustomerEncryptionKey{RawKey: direct.PtrTo(testRawKey)},
		},
		{
			name: "rawKey valueFrom secretKeyRef is resolved",
			key: &krm.DiskDiskEncryptionKey{
				RawKey: secretKeyRef("csek", "rawKey"),
			},
			wantKey: &computepb.CustomerEncryptionKey{RawKey: direct.PtrTo(testRawKey)},
		},
		{
			name: "rsaEncryptedKey valueFrom secretKeyRef is resolved",
			key: &krm.DiskDiskEncryptionKey{
				RsaEncryptedKey: secretKeyRef("csek", "rsaEncryptedKey"),
			},
			wantKey: &computepb.CustomerEncryptionKey{RsaEncryptedKey: direct.PtrTo(testRsaWrappedKey)},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			obj := newTestComputeDisk(tc.key)
			reader := newTestSecretReader(t)
			mapCtx := &direct.MapContext{}

			err := resolveDiskEncryptionKeySecrets(context.Background(), reader, obj)
			got := ComputeDiskSpec_v1beta1_ToProto(mapCtx, &obj.Spec)

			if err != nil {
				t.Fatalf("resolveDiskEncryptionKeySecrets() unexpected error: %v", err)
			}
			if err := mapCtx.Err(); err != nil {
				t.Fatalf("ComputeDiskSpec_v1beta1_ToProto() unexpected error: %v", err)
			}
			if diff := cmp.Diff(tc.wantKey, got.GetDiskEncryptionKey(), protocmp.Transform()); diff != "" {
				t.Errorf("DiskEncryptionKey mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestResolveDiskEncryptionKeySecretsErrors(t *testing.T) {
	tests := []struct {
		name          string
		key           *krm.DiskDiskEncryptionKey
		wantErrPrefix string
	}{
		{
			name: "missing Secret for rawKey",
			key: &krm.DiskDiskEncryptionKey{
				RawKey: secretKeyRef("missing", "rawKey"),
			},
			wantErrPrefix: "resolving spec.diskEncryptionKey.rawKey: ",
		},
		{
			name: "missing key in Secret for rsaEncryptedKey",
			key: &krm.DiskDiskEncryptionKey{
				RsaEncryptedKey: secretKeyRef("csek", "missing"),
			},
			wantErrPrefix: "resolving spec.diskEncryptionKey.rsaEncryptedKey: ",
		},
		{
			name: "rawKey without value or valueFrom",
			key: &krm.DiskDiskEncryptionKey{
				RawKey: &secret.Legacy{},
			},
			wantErrPrefix: "resolving spec.diskEncryptionKey.rawKey: ",
		},
		{
			name: "rawKey with both value and valueFrom",
			key: &krm.DiskDiskEncryptionKey{
				RawKey: &secret.Legacy{
					Value:     direct.PtrTo(testRawKey),
					ValueFrom: secretKeyRef("csek", "rawKey").ValueFrom,
				},
			},
			wantErrPrefix: "resolving spec.diskEncryptionKey.rawKey: ",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			obj := newTestComputeDisk(tc.key)
			reader := newTestSecretReader(t)

			err := resolveDiskEncryptionKeySecrets(context.Background(), reader, obj)

			if err == nil {
				t.Fatalf("resolveDiskEncryptionKeySecrets() error = nil, want prefix %q", tc.wantErrPrefix)
			}
			if !strings.HasPrefix(err.Error(), tc.wantErrPrefix) {
				t.Errorf("resolveDiskEncryptionKeySecrets() error = %q, want prefix %q", err, tc.wantErrPrefix)
			}
		})
	}
}

func TestResolveDiskEncryptionKeySecretsMissingSecretIsUnresolvableDependency(t *testing.T) {
	obj := newTestComputeDisk(&krm.DiskDiskEncryptionKey{
		RawKey: secretKeyRef("missing", "rawKey"),
	})
	reader := newTestSecretReader(t)

	err := resolveDiskEncryptionKeySecrets(context.Background(), reader, obj)

	if err == nil {
		t.Fatal("resolveDiskEncryptionKeySecrets() error = nil, want missing Secret error")
	}
	if _, ok := lifecyclehandler.CausedByUnresolvableDeps(err); !ok {
		t.Errorf("lifecyclehandler.CausedByUnresolvableDeps(%v) = false, want true", err)
	}
}

func TestResolveDiskEncryptionKeySecretsSkipsDeletingObject(t *testing.T) {
	obj := newTestComputeDisk(&krm.DiskDiskEncryptionKey{
		RawKey: secretKeyRef("deleted-secret", "rawKey"),
	})
	now := metav1.Now()
	obj.DeletionTimestamp = &now
	reader := fake.NewClientBuilder().WithInterceptorFuncs(interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, o client.Object, opts ...client.GetOption) error {
			t.Errorf("unexpected Get of %v while the object is being deleted", key)
			return c.Get(ctx, key, o, opts...)
		},
	}).Build()

	err := resolveDiskEncryptionKeySecrets(context.Background(), reader, obj)

	if err != nil {
		t.Fatalf("resolveDiskEncryptionKeySecrets() unexpected error: %v", err)
	}
	if diff := cmp.Diff(secretKeyRef("deleted-secret", "rawKey"), obj.Spec.DiskEncryptionKey.RawKey); diff != "" {
		t.Errorf("spec.diskEncryptionKey.rawKey changed (-want +got):\n%s", diff)
	}
}

func newTestComputeDisk(key *krm.DiskDiskEncryptionKey) *krm.ComputeDisk {
	return &krm.ComputeDisk{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-disk",
			Namespace: "test-ns",
		},
		Spec: krm.ComputeDiskSpec{
			Location:          "us-west1-c",
			DiskEncryptionKey: key,
		},
	}
}

func toUnstructured(t *testing.T, obj *krm.ComputeDisk) *unstructured.Unstructured {
	t.Helper()
	m, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		t.Fatalf("ToUnstructured() unexpected error: %v", err)
	}
	u := &unstructured.Unstructured{Object: m}
	u.SetGroupVersionKind(krm.ComputeDiskGVK)
	return u
}

func secretKeyRef(name, key string) *secret.Legacy {
	return &secret.Legacy{
		ValueFrom: &secret.LegacyValueFrom{
			SecretKeyRef: &secret.LegacyValueFromSecretKeyRef{Name: name, Key: key},
		},
	}
}

func newTestSecretReader(t *testing.T) client.Reader {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatalf("corev1.AddToScheme() unexpected error: %v", err)
	}
	csek := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "csek",
			Namespace: "test-ns",
		},
		Data: map[string][]byte{
			"rawKey":          []byte(testRawKey),
			"rsaEncryptedKey": []byte(testRsaWrappedKey),
		},
	}
	return fake.NewClientBuilder().WithScheme(scheme).WithObjects(csek).Build()
}
