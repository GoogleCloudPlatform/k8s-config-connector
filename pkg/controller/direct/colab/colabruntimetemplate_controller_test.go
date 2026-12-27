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

package colab

import (
	"context"
	"testing"

	pb "cloud.google.com/go/aiplatform/apiv1beta1/aiplatformpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/colab/v1alpha1"
	kmsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/kms/v1beta1"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/lifecyclehandler"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestColabRuntimeTemplate_NormalizeReferences(t *testing.T) {
	ctx := context.Background()

	readyKey := &unstructured.Unstructured{}
	readyKey.SetGroupVersionKind(kmsv1beta1.KMSCryptoKeyGVK)
	readyKey.SetName("test-key")
	readyKey.SetNamespace("test-ns")
	selfLink := "projects/test-project/locations/us-central1/keyRings/test-keyring/cryptoKeys/test-key"
	if err := unstructured.SetNestedField(readyKey.Object, selfLink, "status", "selfLink"); err != nil {
		t.Fatalf("failed to set status.selfLink: %v", err)
	}

	scheme := runtime.NewScheme()
	reader := fake.NewClientBuilder().WithScheme(scheme).WithObjects(readyKey).Build()

	t.Run("resolves KMSKeyRef by name", func(t *testing.T) {
		obj := &krm.ColabRuntimeTemplate{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-template",
				Namespace: "test-ns",
			},
			Spec: krm.ColabRuntimeTemplateSpec{
				EncryptionSpec: &krm.EncryptionSpec{
					KMSKeyRef: &kmsv1beta1.KMSCryptoKeyRef{
						Name: "test-key",
					},
				},
			},
		}

		if err := common.NormalizeReferences(ctx, reader, obj, nil); err != nil {
			t.Fatalf("NormalizeReferences() unexpected error: %v", err)
		}

		if obj.Spec.EncryptionSpec.KMSKeyRef.External != selfLink {
			t.Errorf("NormalizeReferences() External = %q, want %q", obj.Spec.EncryptionSpec.KMSKeyRef.External, selfLink)
		}

		mapCtx := &direct.MapContext{}
		protoObj := EncryptionSpec_ToProto(mapCtx, obj.Spec.EncryptionSpec)
		if mapCtx.Err() != nil {
			t.Fatalf("EncryptionSpec_ToProto unexpected error: %v", mapCtx.Err())
		}
		if protoObj.KmsKeyName != selfLink {
			t.Errorf("protoObj KmsKeyName = %q, want %q", protoObj.KmsKeyName, selfLink)
		}

		fromProto := EncryptionSpec_FromProto(mapCtx, protoObj)
		if mapCtx.Err() != nil {
			t.Fatalf("EncryptionSpec_FromProto unexpected error: %v", mapCtx.Err())
		}
		if fromProto.KMSKeyRef == nil || fromProto.KMSKeyRef.External != selfLink {
			t.Errorf("fromProto KMSKeyRef.External = %v, want %q", fromProto.KMSKeyRef, selfLink)
		}
	})

	t.Run("handles external KMSKeyRef directly", func(t *testing.T) {
		externalKey := "projects/test-project/locations/us-central1/keyRings/test-keyring/cryptoKeys/external-key"
		obj := &krm.ColabRuntimeTemplate{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-template",
				Namespace: "test-ns",
			},
			Spec: krm.ColabRuntimeTemplateSpec{
				EncryptionSpec: &krm.EncryptionSpec{
					KMSKeyRef: &kmsv1beta1.KMSCryptoKeyRef{
						External: externalKey,
					},
				},
			},
		}

		if err := common.NormalizeReferences(ctx, reader, obj, nil); err != nil {
			t.Fatalf("NormalizeReferences() unexpected error: %v", err)
		}

		if obj.Spec.EncryptionSpec.KMSKeyRef.External != externalKey {
			t.Errorf("NormalizeReferences() External = %q, want %q", obj.Spec.EncryptionSpec.KMSKeyRef.External, externalKey)
		}

		mapCtx := &direct.MapContext{}
		protoObj := EncryptionSpec_ToProto(mapCtx, obj.Spec.EncryptionSpec)
		if mapCtx.Err() != nil {
			t.Fatalf("EncryptionSpec_ToProto unexpected error: %v", mapCtx.Err())
		}
		if protoObj.KmsKeyName != externalKey {
			t.Errorf("protoObj KmsKeyName = %q, want %q", protoObj.KmsKeyName, externalKey)
		}

		fromProto := EncryptionSpec_FromProto(mapCtx, protoObj)
		if mapCtx.Err() != nil {
			t.Fatalf("EncryptionSpec_FromProto unexpected error: %v", mapCtx.Err())
		}
		if fromProto.KMSKeyRef == nil || fromProto.KMSKeyRef.External != externalKey {
			t.Errorf("fromProto KMSKeyRef.External = %v, want %q", fromProto.KMSKeyRef, externalKey)
		}
	})

	t.Run("handles nil EncryptionSpec", func(t *testing.T) {
		obj := &krm.ColabRuntimeTemplate{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-template",
				Namespace: "test-ns",
			},
			Spec: krm.ColabRuntimeTemplateSpec{},
		}

		if err := common.NormalizeReferences(ctx, reader, obj, nil); err != nil {
			t.Fatalf("NormalizeReferences() unexpected error: %v", err)
		}

		mapCtx := &direct.MapContext{}
		protoObj := EncryptionSpec_ToProto(mapCtx, obj.Spec.EncryptionSpec)
		if mapCtx.Err() != nil {
			t.Fatalf("EncryptionSpec_ToProto unexpected error: %v", mapCtx.Err())
		}
		if protoObj != nil {
			t.Errorf("protoObj = %v, want nil", protoObj)
		}
	})
}

func TestColabRuntimeTemplate_RejectsInvalidLocation(t *testing.T) {
	ctx := context.Background()
	model := &runtimeTemplateModel{config: config.ControllerConfig{}}

	maliciousLocations := []string{
		"127.0.0.1:34567/?",
		"127.0.0.1:34567?",
		"attacker.com/?",
		"attacker.com?",
		"attacker.com#",
		"user@attacker.com?",
		"..",
		"",
	}

	for _, loc := range maliciousLocations {
		t.Run("client/"+loc, func(t *testing.T) {
			if _, err := model.client(ctx, "test-project", loc); err == nil {
				t.Errorf("runtimeTemplateModel.client(ctx, \"test-project\", %q) succeeded unexpectedly, want error", loc)
			}
		})

		t.Run("AdapterForObject/"+loc, func(t *testing.T) {
			obj := &krm.ColabRuntimeTemplate{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-template",
					Namespace: "default",
				},
				Spec: krm.ColabRuntimeTemplateSpec{
					RuntimeTemplate_Parent: krm.RuntimeTemplate_Parent{
						ProjectRef: &refs.ProjectRef{
							External: "test-project",
						},
						Location: loc,
					},
				},
			}
			uMap, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
			if err != nil {
				t.Fatalf("ToUnstructured failed: %v", err)
			}
			u := &unstructured.Unstructured{Object: uMap}
			u.SetGroupVersionKind(krm.ColabRuntimeTemplateGVK)

			op := &directbase.AdapterForObjectOperation{
				Object: u,
			}
			if _, err := model.AdapterForObject(ctx, op); err == nil {
				t.Errorf("runtimeTemplateModel.AdapterForObject with location=%q succeeded unexpectedly, want error", loc)
			}
		})
	}
}

func TestColabRuntimeTemplate_Update_Acquire(t *testing.T) {
	ctx := context.Background()

	scheme := runtime.NewScheme()
	if err := krm.SchemeBuilder.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add scheme: %v", err)
	}

	obj := &krm.ColabRuntimeTemplate{
		TypeMeta: metav1.TypeMeta{
			APIVersion: krm.ColabRuntimeTemplateGVK.GroupVersion().String(),
			Kind:       krm.ColabRuntimeTemplateGVK.Kind,
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-template",
			Namespace: "test-ns",
		},
		Spec: krm.ColabRuntimeTemplateSpec{
			DisplayName: direct.PtrTo("test-template"),
			MachineSpec: &krm.MachineSpec{
				MachineType: direct.PtrTo("e2-standard-2"),
			},
		},
	}
	uMap, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		t.Fatalf("ToUnstructured failed: %v", err)
	}
	u := &unstructured.Unstructured{Object: uMap}

	client := fake.NewClientBuilder().WithScheme(scheme).WithObjects(u).WithStatusSubresource(u).Build()
	updateOp := directbase.NewUpdateOperation(lifecyclehandler.LifecycleHandler{}, client, u)

	id, err := krm.ParseNotebookRuntimeTemplateExternal("projects/test-project/locations/us-central1/notebookRuntimeTemplates/test-template")
	if err != nil {
		t.Fatalf("ParseNotebookRuntimeTemplateExternal failed: %v", err)
	}

	actual := &pb.NotebookRuntimeTemplate{
		Name:        id.String(),
		DisplayName: "test-template",
		MachineSpec: &pb.MachineSpec{
			MachineType: "e2-standard-2",
		},
	}

	adapter := &runtimeTemplateAdapter{
		id:      id,
		desired: obj,
		actual:  actual,
		reader:  client,
	}

	if err := adapter.Update(ctx, updateOp); err != nil {
		t.Fatalf("adapter.Update() failed during acquire: %v", err)
	}

	got := &unstructured.Unstructured{}
	got.SetGroupVersionKind(krm.ColabRuntimeTemplateGVK)
	if err := client.Get(ctx, types.NamespacedName{Namespace: "test-ns", Name: "test-template"}, got); err != nil {
		t.Fatalf("failed to get object: %v", err)
	}

	extRef, found, err := unstructured.NestedString(got.Object, "status", "externalRef")
	if err != nil || !found || extRef != id.String() {
		t.Errorf("status.externalRef = %q, found = %v, want %q", extRef, found, id.String())
	}
}
