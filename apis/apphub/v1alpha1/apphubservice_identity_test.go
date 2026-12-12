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

package v1alpha1

import (
	"context"
	"testing"

	apphubv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/apphub/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestAppHubServiceIdentity_FromExternal(t *testing.T) {
	tests := []struct {
		name       string
		ref        string
		want       *AppHubServiceIdentity
		wantParent string
		wantErr    bool
	}{
		{
			name: "valid full URL",
			ref:  "//apphub.googleapis.com/projects/my-project/locations/us-central1/applications/my-app/services/my-service",
			want: &AppHubServiceIdentity{
				Project:     "my-project",
				Location:    "us-central1",
				Application: "my-app",
				Service:     "my-service",
			},
			wantParent: "projects/my-project/locations/us-central1/applications/my-app",
		},
		{
			name: "valid relative path",
			ref:  "projects/my-project/locations/us-central1/applications/my-app/services/my-service",
			want: &AppHubServiceIdentity{
				Project:     "my-project",
				Location:    "us-central1",
				Application: "my-app",
				Service:     "my-service",
			},
			wantParent: "projects/my-project/locations/us-central1/applications/my-app",
		},
		{
			name:    "invalid empty",
			ref:     "",
			wantErr: true,
		},
		{
			name:    "invalid format - wrong collection",
			ref:     "projects/my-project/locations/us-central1/applications/my-app/workloads/my-service",
			wantErr: true,
		},
		{
			name:    "invalid format - extra segments",
			ref:     "projects/my-project/locations/us-central1/applications/my-app/services/my-service/extra",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i := &AppHubServiceIdentity{}
			err := i.FromExternal(tt.ref)
			if (err != nil) != tt.wantErr {
				t.Fatalf("FromExternal(%q) error = %v, wantErr %v", tt.ref, err, tt.wantErr)
			}
			if !tt.wantErr {
				if diff := cmp.Diff(tt.want, i); diff != "" {
					t.Errorf("(-want +got):\n%s", diff)
				}
				if gotParent := i.ParentString(); gotParent != tt.wantParent {
					t.Errorf("ParentString() = %v, want %v", gotParent, tt.wantParent)
				}
				if i.Host() != "apphub.googleapis.com" {
					t.Errorf("Host() = %v, want %v", i.Host(), "apphub.googleapis.com")
				}
			}
		})
	}
}

func TestAppHubService_GetIdentity(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name    string
		obj     *AppHubService
		want    *AppHubServiceIdentity
		wantErr bool
	}{
		{
			name: "spec with parentRef and resourceID",
			obj: &AppHubService{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-service",
					Namespace: "test-ns",
				},
				Spec: AppHubServiceSpec{
					ParentRef: &apphubv1beta1.ApplicationRef{
						External: "projects/my-project/locations/us-central1/applications/my-app",
					},
					ResourceID: direct.LazyPtr("custom-service-id"),
				},
			},
			want: &AppHubServiceIdentity{
				Project:     "my-project",
				Location:    "us-central1",
				Application: "my-app",
				Service:     "custom-service-id",
			},
		},
		{
			name: "spec with parentRef and fallback to metadata.name",
			obj: &AppHubService{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "k8s-service-name",
					Namespace: "test-ns",
				},
				Spec: AppHubServiceSpec{
					ParentRef: &apphubv1beta1.ApplicationRef{
						External: "projects/my-project/locations/us-central1/applications/my-app",
					},
				},
			},
			want: &AppHubServiceIdentity{
				Project:     "my-project",
				Location:    "us-central1",
				Application: "my-app",
				Service:     "k8s-service-name",
			},
		},
		{
			name: "status.externalRef matches spec",
			obj: &AppHubService{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "my-service",
					Namespace: "test-ns",
				},
				Spec: AppHubServiceSpec{
					ParentRef: &apphubv1beta1.ApplicationRef{
						External: "projects/my-project/locations/us-central1/applications/my-app",
					},
				},
				Status: AppHubServiceStatus{
					ExternalRef: direct.LazyPtr("projects/my-project/locations/us-central1/applications/my-app/services/my-service"),
				},
			},
			want: &AppHubServiceIdentity{
				Project:     "my-project",
				Location:    "us-central1",
				Application: "my-app",
				Service:     "my-service",
			},
		},
		{
			name: "status.externalRef drift error",
			obj: &AppHubService{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "my-service",
					Namespace: "test-ns",
				},
				Spec: AppHubServiceSpec{
					ParentRef: &apphubv1beta1.ApplicationRef{
						External: "projects/my-project/locations/us-central1/applications/my-app",
					},
				},
				Status: AppHubServiceStatus{
					ExternalRef: direct.LazyPtr("projects/my-project/locations/us-central1/applications/other-app/services/my-service"),
				},
			},
			wantErr: true,
		},
		{
			name: "missing parentRef",
			obj: &AppHubService{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "my-service",
					Namespace: "test-ns",
				},
				Spec: AppHubServiceSpec{},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.obj.GetIdentity(ctx, nil)
			if (err != nil) != tt.wantErr {
				t.Fatalf("GetIdentity() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				gotIdentity, ok := got.(*AppHubServiceIdentity)
				if !ok {
					t.Fatalf("GetIdentity() returned unexpected type %T", got)
				}
				if diff := cmp.Diff(tt.want, gotIdentity); diff != "" {
					t.Errorf("(-want +got):\n%s", diff)
				}
			}
		})
	}
}
