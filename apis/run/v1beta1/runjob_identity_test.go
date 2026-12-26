// Copyright 2025 Google LLC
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
	"fmt"
	"testing"

	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
)

func TestJobIdentity_FromExternal(t *testing.T) {
	tests := []struct {
		name         string
		ref          string
		wantProject  string
		wantLocation string
		wantID       string
		wantErr      bool
	}{
		{
			name:         "valid external ref",
			ref:          "projects/my-project/locations/us-central1/jobs/my-job",
			wantProject:  "my-project",
			wantLocation: "us-central1",
			wantID:       "my-job",
			wantErr:      false,
		},
		{
			name:    "invalid external ref",
			ref:     "projects/my-project/jobs/my-job",
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i := &JobIdentity{}
			if err := i.FromExternal(tt.ref); (err != nil) != tt.wantErr {
				t.Errorf("JobIdentity.FromExternal() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				if i.ProjectID != tt.wantProject {
					t.Errorf("JobIdentity.FromExternal() ProjectID = %v, want %v", i.ProjectID, tt.wantProject)
				}
				if i.Location != tt.wantLocation {
					t.Errorf("JobIdentity.FromExternal() Location = %v, want %v", i.Location, tt.wantLocation)
				}
				if i.JobID != tt.wantID {
					t.Errorf("JobIdentity.FromExternal() ID = %v, want %v", i.JobID, tt.wantID)
				}
				if got := i.String(); got != tt.ref {
					t.Errorf("JobIdentity.String() = %v, want %v", got, tt.ref)
				}
			}
		})
	}
}

func TestNewJobIdentity(t *testing.T) {
	tests := []struct {
		name        string
		spec        RunJobSpec
		externalRef *string
		want        *JobIdentity
	}{
		{
			name: "new job",
			spec: RunJobSpec{
				ProjectRef: &refsv1beta1.ProjectRef{External: "my-project"},
				Location:   ptr.To("us-central1"),
			},
			want: &JobIdentity{ProjectID: "my-project", Location: "us-central1", JobID: "my-job"},
		},
		{
			name: "existing job with matching externalRef",
			spec: RunJobSpec{
				ProjectRef: &refsv1beta1.ProjectRef{External: "my-project"},
				Location:   ptr.To("us-central1"),
			},
			externalRef: ptr.To("projects/my-project/locations/us-central1/jobs/my-job"),
			want:        &JobIdentity{ProjectID: "my-project", Location: "us-central1", JobID: "my-job"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			obj := &RunJob{
				ObjectMeta: metav1.ObjectMeta{Name: "my-job", Namespace: "default"},
				Spec:       tc.spec,
			}
			obj.Status.ExternalRef = tc.externalRef

			got, err := NewJobIdentity(context.Background(), nil, obj)

			if err != nil {
				t.Fatalf("NewJobIdentity() unexpected error: %v", err)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("NewJobIdentity() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestNewJobIdentity_InvalidSpec(t *testing.T) {
	tests := []struct {
		name        string
		spec        RunJobSpec
		externalRef *string
		wantErr     string
	}{
		{
			name:    "missing location",
			spec:    RunJobSpec{ProjectRef: &refsv1beta1.ProjectRef{External: "my-project"}},
			wantErr: "spec.location is required",
		},
		{
			name: "empty location",
			spec: RunJobSpec{
				ProjectRef: &refsv1beta1.ProjectRef{External: "my-project"},
				Location:   ptr.To(""),
			},
			wantErr: "spec.location is required",
		},
		{
			name:        "location removed after creation",
			spec:        RunJobSpec{ProjectRef: &refsv1beta1.ProjectRef{External: "my-project"}},
			externalRef: ptr.To("projects/my-project/locations/us-central1/jobs/my-job"),
			wantErr:     "spec.location is required",
		},
		{
			name: "location changed after creation",
			spec: RunJobSpec{
				ProjectRef: &refsv1beta1.ProjectRef{External: "my-project"},
				Location:   ptr.To("us-east1"),
			},
			externalRef: ptr.To("projects/my-project/locations/us-central1/jobs/my-job"),
			wantErr:     "spec.location changed, expect us-central1, got us-east1",
		},
		{
			name:    "missing projectRef",
			spec:    RunJobSpec{Location: ptr.To("us-central1")},
			wantErr: "spec.projectRef is required",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			obj := &RunJob{
				ObjectMeta: metav1.ObjectMeta{Name: "my-job", Namespace: "default"},
				Spec:       tc.spec,
			}
			obj.Status.ExternalRef = tc.externalRef

			_, err := NewJobIdentity(context.Background(), nil, obj)

			if got := fmt.Sprint(err); got != tc.wantErr {
				t.Errorf("NewJobIdentity() error = %q, want %q", got, tc.wantErr)
			}
		})
	}
}
