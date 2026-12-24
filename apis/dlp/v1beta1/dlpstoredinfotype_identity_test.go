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

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs"
	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestDLPStoredInfoTypeIdentity_FromExternal(t *testing.T) {
	tests := []struct {
		name                  string
		ref                   string
		wantErr               bool
		want                  *DLPStoredInfoTypeIdentity
		wantIdentitySpecified bool
		wantParentString      string
		wantString            string
	}{
		{
			name: "project reference",
			ref:  "projects/my-project/locations/us-central1/storedInfoTypes/my-stored-info-type",
			want: &DLPStoredInfoTypeIdentity{
				Project:        "my-project",
				Location:       "us-central1",
				StoredInfoType: "my-stored-info-type",
			},
			wantIdentitySpecified: true,
			wantParentString:      "projects/my-project/locations/us-central1",
			wantString:            "projects/my-project/locations/us-central1/storedInfoTypes/my-stored-info-type",
		},
		{
			name: "organization reference",
			ref:  "organizations/123456789/locations/us-central1/storedInfoTypes/my-stored-info-type",
			want: &DLPStoredInfoTypeIdentity{
				Organization:   "123456789",
				Location:       "us-central1",
				StoredInfoType: "my-stored-info-type",
			},
			wantIdentitySpecified: true,
			wantParentString:      "organizations/123456789/locations/us-central1",
			wantString:            "organizations/123456789/locations/us-central1/storedInfoTypes/my-stored-info-type",
		},
		{
			name: "full url with host",
			ref:  "//dlp.googleapis.com/projects/my-project/locations/us-central1/storedInfoTypes/my-stored-info-type",
			want: &DLPStoredInfoTypeIdentity{
				Project:        "my-project",
				Location:       "us-central1",
				StoredInfoType: "my-stored-info-type",
			},
			wantIdentitySpecified: true,
			wantParentString:      "projects/my-project/locations/us-central1",
			wantString:            "projects/my-project/locations/us-central1/storedInfoTypes/my-stored-info-type",
		},
		{
			name:    "invalid reference format",
			ref:     "invalid/format",
			wantErr: true,
		},
		{
			name:    "missing storedInfoTypes segment",
			ref:     "projects/my-project/locations/us-central1",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i := &DLPStoredInfoTypeIdentity{}
			err := i.FromExternal(tt.ref)
			if (err != nil) != tt.wantErr {
				t.Fatalf("FromExternal() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				if diff := cmp.Diff(tt.want, i); diff != "" {
					t.Errorf("FromExternal() mismatch (-want +got):\n%s", diff)
				}
				if got := i.HasIdentitySpecified(); got != tt.wantIdentitySpecified {
					t.Errorf("HasIdentitySpecified() = %v, want %v", got, tt.wantIdentitySpecified)
				}
				if got := i.ParentString(); got != tt.wantParentString {
					t.Errorf("ParentString() = %v, want %v", got, tt.wantParentString)
				}
				if got := i.String(); got != tt.wantString {
					t.Errorf("String() = %v, want %v", got, tt.wantString)
				}
			}
		})
	}
}

func TestDLPStoredInfoType_GetIdentity(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	_ = AddToScheme(scheme)
	fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()

	tests := []struct {
		name                  string
		obj                   *DLPStoredInfoType
		wantErr               bool
		want                  *DLPStoredInfoTypeIdentity
		wantIdentitySpecified bool
	}{
		{
			name: "GetIdentity with specified resourceID and projectRef",
			obj: &DLPStoredInfoType{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-item",
					Namespace: "test-ns",
				},
				Spec: DLPStoredInfoTypeSpec{
					Location: common.LazyPtr("us-central1"),
					ProjectRef: &refs.ProjectRef{
						External: "projects/my-project",
					},
					ResourceID: common.LazyPtr("my-stored-info-type"),
				},
			},
			want: &DLPStoredInfoTypeIdentity{
				Project:        "my-project",
				Location:       "us-central1",
				StoredInfoType: "my-stored-info-type",
			},
			wantIdentitySpecified: true,
		},
		{
			name: "GetIdentity with server-generated identity (empty spec resourceID, defaulted from status)",
			obj: &DLPStoredInfoType{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-item",
					Namespace: "test-ns",
				},
				Spec: DLPStoredInfoTypeSpec{
					Location: common.LazyPtr("us-central1"),
					ProjectRef: &refs.ProjectRef{
						External: "projects/my-project",
					},
				},
				Status: DLPStoredInfoTypeStatus{
					ExternalRef: common.LazyPtr("projects/my-project/locations/us-central1/storedInfoTypes/server-generated-id"),
				},
			},
			want: &DLPStoredInfoTypeIdentity{
				Project:        "my-project",
				Location:       "us-central1",
				StoredInfoType: "server-generated-id",
			},
			wantIdentitySpecified: true,
		},
		{
			name: "GetIdentity with no spec resourceID and empty status (not yet created)",
			obj: &DLPStoredInfoType{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-item",
					Namespace: "test-ns",
				},
				Spec: DLPStoredInfoTypeSpec{
					Location: common.LazyPtr("us-central1"),
					ProjectRef: &refs.ProjectRef{
						External: "projects/my-project",
					},
				},
			},
			want: &DLPStoredInfoTypeIdentity{
				Project:        "my-project",
				Location:       "us-central1",
				StoredInfoType: "",
			},
			wantIdentitySpecified: false,
		},
		{
			name: "GetIdentity with organizationRef",
			obj: &DLPStoredInfoType{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-item",
					Namespace: "test-ns",
				},
				Spec: DLPStoredInfoTypeSpec{
					Location: common.LazyPtr("us-central1"),
					OrganizationRef: &refs.OrganizationRef{
						External: "123456789",
					},
					ResourceID: common.LazyPtr("my-org-info-type"),
				},
			},
			want: &DLPStoredInfoTypeIdentity{
				Organization:   "123456789",
				Location:       "us-central1",
				StoredInfoType: "my-org-info-type",
			},
			wantIdentitySpecified: true,
		},
		{
			name: "GetIdentity with organization-id annotation fallback",
			obj: &DLPStoredInfoType{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-item",
					Namespace: "test-ns",
					Annotations: map[string]string{
						"cnrm.cloud.google.com/organization-id": "987654321",
					},
				},
				Spec: DLPStoredInfoTypeSpec{
					Location:   common.LazyPtr("us-central1"),
					ResourceID: common.LazyPtr("annotated-org-info-type"),
				},
			},
			want: &DLPStoredInfoTypeIdentity{
				Organization:   "987654321",
				Location:       "us-central1",
				StoredInfoType: "annotated-org-info-type",
			},
			wantIdentitySpecified: true,
		},
		{
			name: "GetIdentity conflict between spec resourceID and status.externalRef",
			obj: &DLPStoredInfoType{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-item",
					Namespace: "test-ns",
				},
				Spec: DLPStoredInfoTypeSpec{
					Location: common.LazyPtr("us-central1"),
					ProjectRef: &refs.ProjectRef{
						External: "projects/my-project",
					},
					ResourceID: common.LazyPtr("my-custom-id"),
				},
				Status: DLPStoredInfoTypeStatus{
					ExternalRef: common.LazyPtr("projects/my-project/locations/us-central1/storedInfoTypes/different-id"),
				},
			},
			wantErr: true,
		},
		{
			name: "GetIdentity error when both projectRef and organizationRef are set",
			obj: &DLPStoredInfoType{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-item",
					Namespace: "test-ns",
				},
				Spec: DLPStoredInfoTypeSpec{
					Location: common.LazyPtr("us-central1"),
					ProjectRef: &refs.ProjectRef{
						External: "projects/my-project",
					},
					OrganizationRef: &refs.OrganizationRef{
						External: "123456789",
					},
				},
			},
			wantErr: true,
		},
		{
			name: "GetIdentity error when location is missing",
			obj: &DLPStoredInfoType{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-item",
					Namespace: "test-ns",
				},
				Spec: DLPStoredInfoTypeSpec{
					ProjectRef: &refs.ProjectRef{
						External: "projects/my-project",
					},
				},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotIdentity, err := tt.obj.GetIdentity(ctx, fakeClient)
			if (err != nil) != tt.wantErr {
				t.Fatalf("GetIdentity() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				got, ok := gotIdentity.(*DLPStoredInfoTypeIdentity)
				if !ok {
					t.Fatalf("returned identity is not *DLPStoredInfoTypeIdentity, got %T", gotIdentity)
				}
				if diff := cmp.Diff(tt.want, got); diff != "" {
					t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
				}
				if gotSpecified := got.HasIdentitySpecified(); gotSpecified != tt.wantIdentitySpecified {
					t.Errorf("got.HasIdentitySpecified() = %v, want %v", gotSpecified, tt.wantIdentitySpecified)
				}
			}
		})
	}
}

func TestDLPStoredInfoTypeRef(t *testing.T) {
	ref := &DLPStoredInfoTypeRef{
		External: "projects/my-project/locations/us-central1/storedInfoTypes/my-stored-info-type",
	}

	if err := ref.ValidateExternal(ref.External); err != nil {
		t.Fatalf("ValidateExternal() unexpected error: %v", err)
	}

	id, err := ref.ParseExternalToIdentity()
	if err != nil {
		t.Fatalf("ParseExternalToIdentity() unexpected error: %v", err)
	}

	storedInfoTypeID, ok := id.(*DLPStoredInfoTypeIdentity)
	if !ok {
		t.Fatalf("expected *DLPStoredInfoTypeIdentity, got %T", id)
	}

	want := &DLPStoredInfoTypeIdentity{
		Project:        "my-project",
		Location:       "us-central1",
		StoredInfoType: "my-stored-info-type",
	}

	if diff := cmp.Diff(want, storedInfoTypeID); diff != "" {
		t.Errorf("ParseExternalToIdentity() mismatch (-want +got):\n%s", diff)
	}
}
