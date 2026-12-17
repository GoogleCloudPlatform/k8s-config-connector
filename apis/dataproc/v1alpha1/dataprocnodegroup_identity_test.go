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
	"testing"
)

func TestDataprocNodeGroupIdentity_FromExternal(t *testing.T) {
	tests := []struct {
		name    string
		ref     string
		want    *DataprocNodeGroupIdentity
		wantErr bool
	}{
		{
			name: "relative unversioned",
			ref:  "projects/p1/regions/r1/clusters/c1/nodeGroups/ng1",
			want: &DataprocNodeGroupIdentity{
				Project:   "p1",
				Region:    "r1",
				Cluster:   "c1",
				NodeGroup: "ng1",
			},
		},
		{
			name: "full URL unversioned",
			ref:  "dataproc.googleapis.com/projects/p1/regions/r1/clusters/c1/nodeGroups/ng1",
			want: &DataprocNodeGroupIdentity{
				Project:   "p1",
				Region:    "r1",
				Cluster:   "c1",
				NodeGroup: "ng1",
			},
		},
		{
			name: "full URL with version (as produced by DataprocCluster)",
			ref:  "dataproc.googleapis.com/v1/projects/p1/regions/r1/clusters/c1/nodeGroups/ng1",
			want: &DataprocNodeGroupIdentity{
				Project:   "p1",
				Region:    "r1",
				Cluster:   "c1",
				NodeGroup: "ng1",
			},
		},
		{
			name: "https with version",
			ref:  "https://dataproc.googleapis.com/v1/projects/p1/regions/r1/clusters/c1/nodeGroups/ng1",
			want: &DataprocNodeGroupIdentity{
				Project:   "p1",
				Region:    "r1",
				Cluster:   "c1",
				NodeGroup: "ng1",
			},
		},
		{
			name:    "invalid format",
			ref:     "projects/p1/regions/r1/clusters/c1",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			id := &DataprocNodeGroupIdentity{}
			err := id.FromExternal(tc.ref)
			if (err != nil) != tc.wantErr {
				t.Fatalf("FromExternal(%q) error = %v, wantErr = %v", tc.ref, err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			if *id != *tc.want {
				t.Errorf("FromExternal(%q) = %+v, want %+v", tc.ref, *id, *tc.want)
			}
		})
	}
}
