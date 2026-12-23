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

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/identity"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/google/go-cmp/cmp"
)

func TestAIPlatformModelDeploymentMonitoringJobIdentity_Conformance(t *testing.T) {
	identity.AssertConformance(t, identity.ConformanceCase[AIPlatformModelDeploymentMonitoringJobIdentity]{
		SampleExternal:        "projects/my-project/locations/us-central1/modelDeploymentMonitoringJobs/my-job",
		WantHost:              "aiplatform.googleapis.com",
		WantParent:            "projects/my-project/locations/us-central1",
		ExpectServerGenerated: true,
		WantIdentity: &AIPlatformModelDeploymentMonitoringJobIdentity{
			Project:                      "my-project",
			Location:                     "us-central1",
			ModelDeploymentMonitoringJob: "my-job",
		},
		Ref: &AIPlatformModelDeploymentMonitoringJobRef{},
	})
}

func TestAIPlatformModelDeploymentMonitoringJobIdentity_FromExternal(t *testing.T) {
	tests := []struct {
		name    string
		ref     string
		wantErr bool
		want    *AIPlatformModelDeploymentMonitoringJobIdentity
	}{
		{
			name: "valid reference",
			ref:  "projects/my-project/locations/us-central1/modelDeploymentMonitoringJobs/my-job",
			want: &AIPlatformModelDeploymentMonitoringJobIdentity{
				Project:                      "my-project",
				Location:                     "us-central1",
				ModelDeploymentMonitoringJob: "my-job",
			},
		},
		{
			name:    "invalid reference format",
			ref:     "invalid/format",
			wantErr: true,
		},
		{
			name: "full url",
			ref:  "https://aiplatform.googleapis.com/projects/my-project/locations/us-central1/modelDeploymentMonitoringJobs/my-job",
			want: &AIPlatformModelDeploymentMonitoringJobIdentity{
				Project:                      "my-project",
				Location:                     "us-central1",
				ModelDeploymentMonitoringJob: "my-job",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i := &AIPlatformModelDeploymentMonitoringJobIdentity{}
			err := i.FromExternal(tt.ref)
			if (err != nil) != tt.wantErr {
				t.Errorf("FromExternal() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr {
				if diff := cmp.Diff(tt.want, i); diff != "" {
					t.Errorf("FromExternal() mismatch (-want +got):\n%s", diff)
				}
			}
		})
	}
}

func TestAIPlatformModelDeploymentMonitoringJob_GetIdentity(t *testing.T) {
	ctx := context.Background()

	strPtr := func(s string) *string { return &s }

	tests := []struct {
		name        string
		obj         *AIPlatformModelDeploymentMonitoringJob
		expected    string
		expectError bool
	}{
		{
			name: "resolved identity without externalRef and with resourceID",
			obj: &AIPlatformModelDeploymentMonitoringJob{
				Spec: AIPlatformModelDeploymentMonitoringJobSpec{
					ProjectRef: &refs.ProjectRef{
						External: "my-project",
					},
					Location:   strPtr("us-central1"),
					ResourceID: strPtr("my-job"),
				},
			},
			expected: "projects/my-project/locations/us-central1/modelDeploymentMonitoringJobs/my-job",
		},
		{
			name: "resolved identity without externalRef and without resourceID (service-generated ID)",
			obj: &AIPlatformModelDeploymentMonitoringJob{
				Spec: AIPlatformModelDeploymentMonitoringJobSpec{
					ProjectRef: &refs.ProjectRef{
						External: "my-project",
					},
					Location: strPtr("us-central1"),
				},
			},
			expected: "projects/my-project/locations/us-central1/modelDeploymentMonitoringJobs/",
		},
		{
			name: "resolved identity matching numeric project number in externalRef with alphanumeric project ID in spec (empty resourceID)",
			obj: &AIPlatformModelDeploymentMonitoringJob{
				Spec: AIPlatformModelDeploymentMonitoringJobSpec{
					ProjectRef: &refs.ProjectRef{
						External: "my-project",
					},
					Location: strPtr("us-central1"),
				},
				Status: AIPlatformModelDeploymentMonitoringJobStatus{
					ExternalRef: strPtr("projects/1234567890/locations/us-central1/modelDeploymentMonitoringJobs/3877150412133892096"),
				},
			},
			expected: "projects/1234567890/locations/us-central1/modelDeploymentMonitoringJobs/3877150412133892096",
		},
		{
			name: "resolved identity matching numeric project number in externalRef with alphanumeric project ID in spec (matching resourceID)",
			obj: &AIPlatformModelDeploymentMonitoringJob{
				Spec: AIPlatformModelDeploymentMonitoringJobSpec{
					ProjectRef: &refs.ProjectRef{
						External: "my-project",
					},
					Location:   strPtr("us-central1"),
					ResourceID: strPtr("3877150412133892096"),
				},
				Status: AIPlatformModelDeploymentMonitoringJobStatus{
					ExternalRef: strPtr("projects/1234567890/locations/us-central1/modelDeploymentMonitoringJobs/3877150412133892096"),
				},
			},
			expected: "projects/1234567890/locations/us-central1/modelDeploymentMonitoringJobs/3877150412133892096",
		},
		{
			name: "mismatched spec resourceID and externalRef",
			obj: &AIPlatformModelDeploymentMonitoringJob{
				Spec: AIPlatformModelDeploymentMonitoringJobSpec{
					ProjectRef: &refs.ProjectRef{
						External: "my-project",
					},
					Location:   strPtr("us-central1"),
					ResourceID: strPtr("different-job-id"),
				},
				Status: AIPlatformModelDeploymentMonitoringJobStatus{
					ExternalRef: strPtr("projects/1234567890/locations/us-central1/modelDeploymentMonitoringJobs/3877150412133892096"),
				},
			},
			expectError: true,
		},
		{
			name: "mismatched location between spec and externalRef",
			obj: &AIPlatformModelDeploymentMonitoringJob{
				Spec: AIPlatformModelDeploymentMonitoringJobSpec{
					ProjectRef: &refs.ProjectRef{
						External: "my-project",
					},
					Location: strPtr("us-east1"),
				},
				Status: AIPlatformModelDeploymentMonitoringJobStatus{
					ExternalRef: strPtr("projects/1234567890/locations/us-central1/modelDeploymentMonitoringJobs/3877150412133892096"),
				},
			},
			expectError: true,
		},
		{
			name: "invalid externalRef format",
			obj: &AIPlatformModelDeploymentMonitoringJob{
				Spec: AIPlatformModelDeploymentMonitoringJobSpec{
					ProjectRef: &refs.ProjectRef{
						External: "my-project",
					},
					Location: strPtr("us-central1"),
				},
				Status: AIPlatformModelDeploymentMonitoringJobStatus{
					ExternalRef: strPtr("invalid-ref"),
				},
			},
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.obj.GetIdentity(ctx, nil)
			if (err != nil) != tt.expectError {
				t.Errorf("GetIdentity() error = %v, expectError %v", err, tt.expectError)
				return
			}
			if !tt.expectError {
				if got.String() != tt.expected {
					t.Errorf("GetIdentity() = %q, expected %q", got.String(), tt.expected)
				}
			}
		})
	}
}
