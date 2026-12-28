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

package dataproc

import (
	"context"
	"testing"
	"time"

	pb "cloud.google.com/go/dataproc/v2/apiv1/dataprocpb"
	"google.golang.org/protobuf/types/known/durationpb"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/dataproc/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func TestCompareDataprocSession(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name     string
		obj      *krm.DataprocSession
		actual   *pb.Session
		wantDiff bool
	}{
		{
			name: "no diff when spec matches actual even with server defaults and output-only fields",
			obj: &krm.DataprocSession{
				ObjectMeta: metav1.ObjectMeta{
					Name:   "test-session",
					Labels: map[string]string{"cnrm-test": "true"},
				},
				Spec: krm.DataprocSessionSpec{
					JupyterSession: &krm.JupyterConfig{
						Kernel:      direct.LazyPtr("PYTHON"),
						DisplayName: direct.LazyPtr("test-kernel"),
					},
				},
			},
			actual: &pb.Session{
				Name: "projects/test-project/locations/us-central1/sessions/test-session",
				Uuid: "00000000-0000-0000-0000-000000000001",
				SessionConfig: &pb.Session_JupyterSession{
					JupyterSession: &pb.JupyterConfig{
						Kernel:      pb.JupyterConfig_PYTHON,
						DisplayName: "test-kernel",
					},
				},
				RuntimeConfig: &pb.RuntimeConfig{
					Version: "2.2.0",
					Properties: map[string]string{
						"spark.driver.memory": "9600m",
					},
				},
				EnvironmentConfig: &pb.EnvironmentConfig{
					ExecutionConfig: &pb.ExecutionConfig{
						IdleTtl: durationpb.New(3600 * time.Second),
					},
				},
				Labels: map[string]string{
					"cnrm-test":                "true",
					"managed-by-cnrm":          "true",
					"goog-dataproc-location":   "us-central1",
					"goog-dataproc-drz-uuid":   "session-1",
					"goog-dataproc-session-id": "test-session",
				},
				State:   pb.Session_ACTIVE,
				Creator: "test-user@google.com",
			},
			wantDiff: false,
		},
		{
			name: "diff detected when spec field is changed",
			obj: &krm.DataprocSession{
				ObjectMeta: metav1.ObjectMeta{
					Name: "test-session",
				},
				Spec: krm.DataprocSessionSpec{
					JupyterSession: &krm.JupyterConfig{
						Kernel:      direct.LazyPtr("PYTHON"),
						DisplayName: direct.LazyPtr("new-kernel"),
					},
				},
			},
			actual: &pb.Session{
				Name: "projects/test-project/locations/us-central1/sessions/test-session",
				SessionConfig: &pb.Session_JupyterSession{
					JupyterSession: &pb.JupyterConfig{
						Kernel:      pb.JupyterConfig_PYTHON,
						DisplayName: "old-kernel",
					},
				},
				Labels: map[string]string{
					"managed-by-cnrm": "true",
				},
			},
			wantDiff: true,
		},
		{
			name: "diff detected when spec.labels is changed",
			obj: &krm.DataprocSession{
				ObjectMeta: metav1.ObjectMeta{
					Name: "test-session",
				},
				Spec: krm.DataprocSessionSpec{
					Labels: map[string]string{
						"env": "prod",
					},
				},
			},
			actual: &pb.Session{
				Name: "projects/test-project/locations/us-central1/sessions/test-session",
				Labels: map[string]string{
					"env":             "staging",
					"managed-by-cnrm": "true",
				},
			},
			wantDiff: true,
		},
		{
			name: "no diff when spec.labels and metadata.labels match actual",
			obj: &krm.DataprocSession{
				ObjectMeta: metav1.ObjectMeta{
					Name: "test-session",
					Labels: map[string]string{
						"team": "infra",
					},
				},
				Spec: krm.DataprocSessionSpec{
					Labels: map[string]string{
						"env": "prod",
					},
				},
			},
			actual: &pb.Session{
				Name: "projects/test-project/locations/us-central1/sessions/test-session",
				Labels: map[string]string{
					"env":                      "prod",
					"team":                     "infra",
					"managed-by-cnrm":          "true",
					"goog-dataproc-session-id": "test-session",
				},
			},
			wantDiff: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			diffRes, err := compareSession(ctx, tc.obj, tc.actual)
			if err != nil {
				t.Fatalf("compareSession failed: %v", err)
			}
			hasDiff := !diffRes.Empty()
			if hasDiff != tc.wantDiff {
				t.Errorf("hasDiff = %v, wantDiff = %v; fieldMask: %v", hasDiff, tc.wantDiff, diffRes.FieldMask.GetPaths())
			}
		})
	}
}
