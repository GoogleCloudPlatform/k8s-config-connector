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

package v1beta1

import (
	"context"
	"testing"

	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs"
	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestBinaryAuthorizationAttestorIdentity_FromExternal(t *testing.T) {
	tests := []struct {
		name    string
		ref     string
		wantErr bool
		want    *BinaryAuthorizationAttestorIdentity
	}{
		{
			name: "valid reference",
			ref:  "projects/my-project/attestors/my-attestor",
			want: &BinaryAuthorizationAttestorIdentity{
				Project:  "my-project",
				Attestor: "my-attestor",
			},
		},
		{
			name: "full url",
			ref:  "https://binaryauthorization.googleapis.com/projects/my-project/attestors/my-attestor",
			want: &BinaryAuthorizationAttestorIdentity{
				Project:  "my-project",
				Attestor: "my-attestor",
			},
		},
		{
			name: "domain prefix",
			ref:  "//binaryauthorization.googleapis.com/projects/my-project/attestors/my-attestor",
			want: &BinaryAuthorizationAttestorIdentity{
				Project:  "my-project",
				Attestor: "my-attestor",
			},
		},
		{
			name:    "invalid reference format",
			ref:     "invalid/format",
			wantErr: true,
		},
		{
			name:    "wrong resource collection",
			ref:     "projects/my-project/policies/my-policy",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i := &BinaryAuthorizationAttestorIdentity{}
			err := i.FromExternal(tt.ref)
			if (err != nil) != tt.wantErr {
				t.Fatalf("FromExternal() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				if diff := cmp.Diff(tt.want, i); diff != "" {
					t.Errorf("FromExternal() mismatch (-want +got):\n%s", diff)
				}
			}
		})
	}
}

func TestBinaryAuthorizationAttestorIdentity_StringAndParent(t *testing.T) {
	id := &BinaryAuthorizationAttestorIdentity{
		Project:  "my-project",
		Attestor: "my-attestor",
	}

	if got, want := id.String(), "projects/my-project/attestors/my-attestor"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}

	if got, want := id.ParentString(), "projects/my-project"; got != want {
		t.Errorf("ParentString() = %q, want %q", got, want)
	}

	if got, want := id.Host(), "binaryauthorization.googleapis.com"; got != want {
		t.Errorf("Host() = %q, want %q", got, want)
	}
}

func TestBinaryAuthorizationAttestor_GetIdentity(t *testing.T) {
	s := runtime.NewScheme()
	if err := AddToScheme(s); err != nil {
		t.Fatalf("AddToScheme failed: %v", err)
	}
	client := fake.NewClientBuilder().WithScheme(s).Build()
	ctx := context.Background()

	resourceID := "custom-attestor"
	extRef := "projects/my-project/attestors/custom-attestor"
	mismatchedExtRef := "projects/my-project/attestors/other-attestor"

	t.Run("spec identity with resourceID and projectRef external", func(t *testing.T) {
		obj := &BinaryAuthorizationAttestor{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-obj",
				Namespace: "default",
			},
			Spec: BinaryAuthorizationAttestorSpec{
				ResourceID: &resourceID,
				ProjectRef: refs.ProjectRef{
					External: "projects/my-project",
				},
			},
		}

		id, err := obj.GetIdentity(ctx, client)
		if err != nil {
			t.Fatalf("GetIdentity() error = %v", err)
		}
		got, ok := id.(*BinaryAuthorizationAttestorIdentity)
		if !ok {
			t.Fatalf("GetIdentity() returned type %T, want *BinaryAuthorizationAttestorIdentity", id)
		}
		want := &BinaryAuthorizationAttestorIdentity{
			Project:  "my-project",
			Attestor: "custom-attestor",
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("spec identity defaults resourceID to metadata.name", func(t *testing.T) {
		obj := &BinaryAuthorizationAttestor{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "attestor-from-name",
				Namespace: "default",
			},
			Spec: BinaryAuthorizationAttestorSpec{
				ProjectRef: refs.ProjectRef{
					External: "projects/my-project",
				},
			},
		}

		id, err := obj.GetIdentity(ctx, client)
		if err != nil {
			t.Fatalf("GetIdentity() error = %v", err)
		}
		got := id.(*BinaryAuthorizationAttestorIdentity)
		want := &BinaryAuthorizationAttestorIdentity{
			Project:  "my-project",
			Attestor: "attestor-from-name",
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("matching status.externalRef cross-check succeeds", func(t *testing.T) {
		obj := &BinaryAuthorizationAttestor{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-obj",
				Namespace: "default",
			},
			Spec: BinaryAuthorizationAttestorSpec{
				ResourceID: &resourceID,
				ProjectRef: refs.ProjectRef{
					External: "projects/my-project",
				},
			},
			Status: BinaryAuthorizationAttestorStatus{
				ExternalRef: &extRef,
			},
		}

		id, err := obj.GetIdentity(ctx, client)
		if err != nil {
			t.Fatalf("GetIdentity() error = %v", err)
		}
		got := id.(*BinaryAuthorizationAttestorIdentity)
		want := &BinaryAuthorizationAttestorIdentity{
			Project:  "my-project",
			Attestor: "custom-attestor",
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("mismatched status.externalRef returns error", func(t *testing.T) {
		obj := &BinaryAuthorizationAttestor{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-obj",
				Namespace: "default",
			},
			Spec: BinaryAuthorizationAttestorSpec{
				ResourceID: &resourceID,
				ProjectRef: refs.ProjectRef{
					External: "projects/my-project",
				},
			},
			Status: BinaryAuthorizationAttestorStatus{
				ExternalRef: &mismatchedExtRef,
			},
		}

		if _, err := obj.GetIdentity(ctx, client); err == nil {
			t.Fatalf("GetIdentity() expected error on mismatched status.externalRef, got nil")
		}
	})
}

func TestBinaryAuthorizationAttestorRef_Normalize(t *testing.T) {
	ctx := context.Background()
	s := runtime.NewScheme()
	if err := AddToScheme(s); err != nil {
		t.Fatalf("AddToScheme failed: %v", err)
	}

	extRef := "projects/my-project/attestors/my-attestor"
	attestor := &BinaryAuthorizationAttestor{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "my-attestor",
			Namespace: "default",
		},
		Status: BinaryAuthorizationAttestorStatus{
			ExternalRef: &extRef,
		},
	}

	client := fake.NewClientBuilder().WithScheme(s).WithObjects(attestor).Build()

	t.Run("preserves existing external reference", func(t *testing.T) {
		ref := &BinaryAuthorizationAttestorRef{
			External: "projects/other-project/attestors/other-attestor",
		}
		if err := ref.Normalize(ctx, client, "default"); err != nil {
			t.Fatalf("Normalize() error = %v", err)
		}
		if got, want := ref.External, "projects/other-project/attestors/other-attestor"; got != want {
			t.Errorf("External = %q, want %q", got, want)
		}
	})

	t.Run("resolves name/namespace from status.externalRef", func(t *testing.T) {
		ref := &BinaryAuthorizationAttestorRef{
			Name:      "my-attestor",
			Namespace: "default",
		}
		if err := ref.Normalize(ctx, client, "default"); err != nil {
			t.Fatalf("Normalize() error = %v", err)
		}
		if got, want := ref.External, extRef; got != want {
			t.Errorf("External = %q, want %q", got, want)
		}
	})

	t.Run("resolves name using defaultNamespace", func(t *testing.T) {
		ref := &BinaryAuthorizationAttestorRef{
			Name: "my-attestor",
		}
		if err := ref.Normalize(ctx, client, "default"); err != nil {
			t.Fatalf("Normalize() error = %v", err)
		}
		if got, want := ref.External, extRef; got != want {
			t.Errorf("External = %q, want %q", got, want)
		}
	})

	t.Run("returns error when referenced object not found", func(t *testing.T) {
		ref := &BinaryAuthorizationAttestorRef{
			Name: "nonexistent",
		}
		if err := ref.Normalize(ctx, client, "default"); err == nil {
			t.Fatalf("Normalize() expected error for nonexistent object, got nil")
		}
	})
}
