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

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestServiceManagementRollout_GetIdentity(t *testing.T) {
	ctx := context.Background()

	scheme := runtime.NewScheme()
	if err := AddToScheme(scheme); err != nil {
		t.Fatalf("AddToScheme: %v", err)
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()

	strPtr := func(s string) *string { return &s }

	tests := []struct {
		name    string
		obj     *ServiceManagementRollout
		want    *ServiceManagementRolloutIdentity
		wantErr bool
	}{
		{
			name: "spec with parentRef (external) and resourceID",
			obj: &ServiceManagementRollout{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-rollout",
					Namespace: "test-ns",
				},
				Spec: ServiceManagementRolloutSpec{
					ParentRef: &ServiceManagementManagedServiceRef{
						External: "services/endpoints.example.com",
					},
					ResourceID: strPtr("2026-12-12r1"),
				},
			},
			want: &ServiceManagementRolloutIdentity{
				Servicename: "endpoints.example.com",
				Rolloutid:   "2026-12-12r1",
			},
		},
		{
			name: "spec with parentRef and fallback to metadata.name",
			obj: &ServiceManagementRollout{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "2026-12-12r2",
					Namespace: "test-ns",
				},
				Spec: ServiceManagementRolloutSpec{
					ParentRef: &ServiceManagementManagedServiceRef{
						External: "services/endpoints.example.com",
					},
				},
			},
			want: &ServiceManagementRolloutIdentity{
				Servicename: "endpoints.example.com",
				Rolloutid:   "2026-12-12r2",
			},
		},
		{
			name: "status.externalRef matches spec",
			obj: &ServiceManagementRollout{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "2026-12-12r1",
					Namespace: "test-ns",
				},
				Spec: ServiceManagementRolloutSpec{
					ParentRef: &ServiceManagementManagedServiceRef{
						External: "services/endpoints.example.com",
					},
				},
				Status: ServiceManagementRolloutStatus{
					ExternalRef: strPtr("services/endpoints.example.com/rollouts/2026-12-12r1"),
				},
			},
			want: &ServiceManagementRolloutIdentity{
				Servicename: "endpoints.example.com",
				Rolloutid:   "2026-12-12r1",
			},
		},
		{
			name: "status.externalRef conflicts with spec",
			obj: &ServiceManagementRollout{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "2026-12-12r1",
					Namespace: "test-ns",
				},
				Spec: ServiceManagementRolloutSpec{
					ParentRef: &ServiceManagementManagedServiceRef{
						External: "services/endpoints.example.com",
					},
				},
				Status: ServiceManagementRolloutStatus{
					ExternalRef: strPtr("services/endpoints.example.com/rollouts/other-rollout"),
				},
			},
			wantErr: true,
		},
		{
			name: "missing parentRef",
			obj: &ServiceManagementRollout{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-rollout",
					Namespace: "test-ns",
				},
				Spec: ServiceManagementRolloutSpec{},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.obj.GetIdentity(ctx, fakeClient)
			if (err != nil) != tt.wantErr {
				t.Fatalf("GetIdentity() error = %v, wantErr %v", err, tt.wantErr)
			}
			if err != nil {
				return
			}
			gotIdentity, ok := got.(*ServiceManagementRolloutIdentity)
			if !ok {
				t.Fatalf("GetIdentity() returned %T, want *ServiceManagementRolloutIdentity", got)
			}
			if *gotIdentity != *tt.want {
				t.Errorf("GetIdentity() = %+v, want %+v", gotIdentity, tt.want)
			}
		})
	}
}

// Silence unused import of v1alpha1 if any
var _ = v1alpha1.Condition{}
