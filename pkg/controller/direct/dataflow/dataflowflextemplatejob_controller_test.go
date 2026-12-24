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

package dataflow

import (
	"context"
	"testing"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/dataflow/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/iam/iamrefs"
	kmsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/kms/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestDataflowFlexTemplateJob_NormalizeReferences(t *testing.T) {
	ctx := context.Background()

	readyKey := &unstructured.Unstructured{}
	readyKey.SetGroupVersionKind(kmsv1beta1.KMSCryptoKeyGVK)
	readyKey.SetName("test-key")
	readyKey.SetNamespace("test-ns")
	selfLink := "projects/test-project/locations/us-central1/keyRings/test-keyring/cryptoKeys/test-key"
	if err := unstructured.SetNestedField(readyKey.Object, selfLink, "status", "externalRef"); err != nil {
		t.Fatalf("failed to set status.externalRef: %v", err)
	}
	if err := unstructured.SetNestedField(readyKey.Object, selfLink, "status", "selfLink"); err != nil {
		t.Fatalf("failed to set status.selfLink: %v", err)
	}

	readySA := &unstructured.Unstructured{}
	readySA.SetGroupVersionKind(iamrefs.IAMServiceAccountGVK)
	readySA.SetName("test-sa")
	readySA.SetNamespace("test-ns")
	saEmail := "test-sa@test-project.iam.gserviceaccount.com"
	if err := unstructured.SetNestedField(readySA.Object, saEmail, "status", "email"); err != nil {
		t.Fatalf("failed to set status.email: %v", err)
	}

	scheme := runtime.NewScheme()
	reader := fake.NewClientBuilder().WithScheme(scheme).WithObjects(readyKey, readySA).Build()

	t.Run("resolves KMSKeyNameRef and ServiceAccountEmailRef by name", func(t *testing.T) {
		obj := &krm.DataflowFlexTemplateJob{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-flextemplatejob",
				Namespace: "test-ns",
			},
			Spec: krm.DataflowFlexTemplateJobSpec{
				KMSKeyNameRef: &kmsv1beta1.KMSCryptoKeyRef{
					Name: "test-key",
				},
				ServiceAccountEmailRef: &iamrefs.IAMServiceAccountRef{
					Name: "test-sa",
				},
			},
		}

		if err := common.NormalizeReferences(ctx, reader, obj, nil); err != nil {
			t.Fatalf("NormalizeReferences() unexpected error: %v", err)
		}

		if obj.Spec.KMSKeyNameRef.External != selfLink {
			t.Errorf("NormalizeReferences() KMSKeyNameRef.External = %q, want %q", obj.Spec.KMSKeyNameRef.External, selfLink)
		}
		if obj.Spec.ServiceAccountEmailRef.External != saEmail {
			t.Errorf("NormalizeReferences() ServiceAccountEmailRef.External = %q, want %q", obj.Spec.ServiceAccountEmailRef.External, saEmail)
		}

		mapCtx := &direct.MapContext{}
		protoObj := DataflowFlexTemplateJobSpec_ToProto(mapCtx, &obj.Spec)
		if mapCtx.Err() != nil {
			t.Fatalf("DataflowFlexTemplateJobSpec_ToProto unexpected error: %v", mapCtx.Err())
		}
		if protoObj.KmsKeyName != selfLink {
			t.Errorf("protoObj KmsKeyName = %q, want %q", protoObj.KmsKeyName, selfLink)
		}
		if protoObj.ServiceAccountEmail != saEmail {
			t.Errorf("protoObj ServiceAccountEmail = %q, want %q", protoObj.ServiceAccountEmail, saEmail)
		}

		fromProto := DataflowFlexTemplateJobSpec_FromProto(mapCtx, protoObj)
		if mapCtx.Err() != nil {
			t.Fatalf("DataflowFlexTemplateJobSpec_FromProto unexpected error: %v", mapCtx.Err())
		}
		if fromProto.KMSKeyNameRef == nil || fromProto.KMSKeyNameRef.External != selfLink {
			t.Errorf("fromProto KMSKeyNameRef.External = %v, want %q", fromProto.KMSKeyNameRef, selfLink)
		}
		if fromProto.ServiceAccountEmailRef == nil || fromProto.ServiceAccountEmailRef.External != saEmail {
			t.Errorf("fromProto ServiceAccountEmailRef.External = %v, want %q", fromProto.ServiceAccountEmailRef, saEmail)
		}
	})

	t.Run("handles external KMSKeyNameRef and ServiceAccountEmailRef directly", func(t *testing.T) {
		externalKey := "projects/test-project/locations/us-central1/keyRings/test-keyring/cryptoKeys/external-key"
		externalSA := "external-sa@test-project.iam.gserviceaccount.com"
		obj := &krm.DataflowFlexTemplateJob{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-flextemplatejob",
				Namespace: "test-ns",
			},
			Spec: krm.DataflowFlexTemplateJobSpec{
				KMSKeyNameRef: &kmsv1beta1.KMSCryptoKeyRef{
					External: externalKey,
				},
				ServiceAccountEmailRef: &iamrefs.IAMServiceAccountRef{
					External: externalSA,
				},
			},
		}

		if err := common.NormalizeReferences(ctx, reader, obj, nil); err != nil {
			t.Fatalf("NormalizeReferences() unexpected error: %v", err)
		}

		if obj.Spec.KMSKeyNameRef.External != externalKey {
			t.Errorf("NormalizeReferences() KMSKeyNameRef.External = %q, want %q", obj.Spec.KMSKeyNameRef.External, externalKey)
		}
		if obj.Spec.ServiceAccountEmailRef.External != externalSA {
			t.Errorf("NormalizeReferences() ServiceAccountEmailRef.External = %q, want %q", obj.Spec.ServiceAccountEmailRef.External, externalSA)
		}

		mapCtx := &direct.MapContext{}
		protoObj := DataflowFlexTemplateJobSpec_ToProto(mapCtx, &obj.Spec)
		if mapCtx.Err() != nil {
			t.Fatalf("DataflowFlexTemplateJobSpec_ToProto unexpected error: %v", mapCtx.Err())
		}
		if protoObj.KmsKeyName != externalKey {
			t.Errorf("protoObj KmsKeyName = %q, want %q", protoObj.KmsKeyName, externalKey)
		}
		if protoObj.ServiceAccountEmail != externalSA {
			t.Errorf("protoObj ServiceAccountEmail = %q, want %q", protoObj.ServiceAccountEmail, externalSA)
		}
	})

	t.Run("fuzzer roundtrips successfully", func(t *testing.T) {
		f := dataflowFlexTemplateJobFuzzer()
		for seed := int64(0); seed < 20; seed++ {
			f.FuzzSpec(t, seed)
		}
	})
}
