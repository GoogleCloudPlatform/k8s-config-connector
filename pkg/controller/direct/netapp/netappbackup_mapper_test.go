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

package netapp

import (
	"reflect"
	"testing"

	pb "cloud.google.com/go/netapp/apiv1/netapppb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/netapp/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func TestNetAppBackupSpec_ToProto(t *testing.T) {
	tests := []struct {
		name     string
		in       *krm.NetAppBackupSpec
		expected *pb.Backup
	}{
		{
			name:     "nil input",
			in:       nil,
			expected: nil,
		},
		{
			name: "empty source snapshot ref leaves proto SourceSnapshot nil",
			in: &krm.NetAppBackupSpec{
				Description:       direct.LazyPtr("test description"),
				SourceVolumeRef:   &krm.NetAppVolumeRef{External: "projects/p/locations/l/volumes/v"},
				SourceSnapshotRef: &krm.NetAppSnapshotRef{External: ""},
				Labels:            map[string]string{"env": "test"},
			},
			expected: &pb.Backup{
				Description:    "test description",
				SourceVolume:   "projects/p/locations/l/volumes/v",
				SourceSnapshot: nil,
				Labels:         map[string]string{"env": "test"},
			},
		},
		{
			name: "nil source snapshot ref leaves proto SourceSnapshot nil",
			in: &krm.NetAppBackupSpec{
				Description:       direct.LazyPtr("test description"),
				SourceVolumeRef:   &krm.NetAppVolumeRef{External: "projects/p/locations/l/volumes/v"},
				SourceSnapshotRef: nil,
			},
			expected: &pb.Backup{
				Description:    "test description",
				SourceVolume:   "projects/p/locations/l/volumes/v",
				SourceSnapshot: nil,
			},
		},
		{
			name: "populated source snapshot ref sets proto SourceSnapshot",
			in: &krm.NetAppBackupSpec{
				Description:       direct.LazyPtr("test description"),
				SourceVolumeRef:   &krm.NetAppVolumeRef{External: "projects/p/locations/l/volumes/v"},
				SourceSnapshotRef: &krm.NetAppSnapshotRef{External: "projects/p/locations/l/volumes/v/snapshots/s"},
			},
			expected: &pb.Backup{
				Description:    "test description",
				SourceVolume:   "projects/p/locations/l/volumes/v",
				SourceSnapshot: direct.LazyPtr("projects/p/locations/l/volumes/v/snapshots/s"),
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mapCtx := &direct.MapContext{}
			got := NetAppBackupSpec_ToProto(mapCtx, tc.in)
			if mapCtx.Err() != nil {
				t.Fatalf("unexpected mapping error: %v", mapCtx.Err())
			}
			if !reflect.DeepEqual(got, tc.expected) {
				t.Fatalf("NetAppBackupSpec_ToProto mismatch: got %+v, want %+v", got, tc.expected)
			}
		})
	}
}

func TestNetAppBackupSpec_FromProto(t *testing.T) {
	tests := []struct {
		name     string
		in       *pb.Backup
		expected *krm.NetAppBackupSpec
	}{
		{
			name:     "nil input",
			in:       nil,
			expected: nil,
		},
		{
			name: "unset snapshot and volume",
			in: &pb.Backup{
				Description: "test description",
				Labels:      map[string]string{"env": "test"},
			},
			expected: &krm.NetAppBackupSpec{
				Description: direct.LazyPtr("test description"),
				Labels:      map[string]string{"env": "test"},
			},
		},
		{
			name: "populated fields",
			in: &pb.Backup{
				Description:    "test description",
				SourceVolume:   "projects/p/locations/l/volumes/v",
				SourceSnapshot: direct.LazyPtr("projects/p/locations/l/volumes/v/snapshots/s"),
				Labels:         map[string]string{"env": "test"},
			},
			expected: &krm.NetAppBackupSpec{
				Description:       direct.LazyPtr("test description"),
				SourceVolumeRef:   &krm.NetAppVolumeRef{External: "projects/p/locations/l/volumes/v"},
				SourceSnapshotRef: &krm.NetAppSnapshotRef{External: "projects/p/locations/l/volumes/v/snapshots/s"},
				Labels:            map[string]string{"env": "test"},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mapCtx := &direct.MapContext{}
			got := NetAppBackupSpec_FromProto(mapCtx, tc.in)
			if mapCtx.Err() != nil {
				t.Fatalf("unexpected mapping error: %v", mapCtx.Err())
			}
			if !reflect.DeepEqual(got, tc.expected) {
				t.Fatalf("NetAppBackupSpec_FromProto mismatch: got %+v, want %+v", got, tc.expected)
			}
		})
	}
}
