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

package common

import (
	"context"
	"maps"
	"strings"
	"testing"

	pb "cloud.google.com/go/filestore/apiv1/filestorepb"
	monitoringpb "cloud.google.com/go/monitoring/apiv3/v2/monitoringpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/label"
	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/proto"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func TestReconcileProtoLabels(t *testing.T) {
	tests := []struct {
		name        string
		ctx         context.Context
		krmLabels   map[string]string
		annotations map[string]string
		actual      proto.Message
		want        map[string]string
		wantErrSub  string
	}{
		{
			name:      "default authoritative replaces external labels",
			krmLabels: map[string]string{"app": "web", "example.io/krm": "ignored"},
			actual: &pb.Instance{
				Labels: map[string]string{"app": "old", "finops": "team-a", "managed-by-cnrm": "true"},
			},
			want: map[string]string{"app": "web", "managed-by-cnrm": "true"},
		},
		{
			name:        "merge mode preserves external labels on update",
			krmLabels:   map[string]string{"app": "web-v2"},
			annotations: map[string]string{k8s.LabelModeAnnotation: k8s.LabelModeMerge},
			actual: &pb.Instance{
				Labels: map[string]string{"app": "web-v1", "finops": "team-a", "managed-by-cnrm": "true"},
			},
			want: map[string]string{"app": "web-v2", "finops": "team-a", "managed-by-cnrm": "true"},
		},
		{
			name:        "merge mode create with nil actual",
			krmLabels:   map[string]string{"app": "web"},
			annotations: map[string]string{k8s.LabelModeAnnotation: k8s.LabelModeMerge},
			actual:      nil,
			want:        map[string]string{"app": "web", "managed-by-cnrm": "true"},
		},
		{
			name:        "merge mode create with typed nil actual",
			krmLabels:   map[string]string{"app": "web"},
			annotations: map[string]string{k8s.LabelModeAnnotation: k8s.LabelModeMerge},
			actual:      (*pb.Instance)(nil),
			want:        map[string]string{"app": "web", "managed-by-cnrm": "true"},
		},
		{
			name:        "owned-labels deletes removed owned keys and preserves non-owned keys",
			krmLabels:   map[string]string{"app-name": "billing"},
			annotations: map[string]string{k8s.OwnedLabelsAnnotation: "app-*"},
			actual: &pb.Instance{
				Labels: map[string]string{"app-name": "old", "app-removed": "stale", "finops": "team-a", "managed-by-cnrm": "true"},
			},
			want: map[string]string{"app-name": "billing", "finops": "team-a", "managed-by-cnrm": "true"},
		},
		{
			name:        "owned-labels rejects unowned KRM label",
			krmLabels:   map[string]string{"app-name": "billing", "other": "bad"},
			annotations: map[string]string{k8s.OwnedLabelsAnnotation: "app-*"},
			actual:      &pb.Instance{Labels: map[string]string{"finops": "team-a"}},
			wantErrSub:  `label "other" is not matched by`,
		},
		{
			name:        "ignored-labels preserves matching live keys and deletes non-ignored absent keys",
			krmLabels:   map[string]string{"app": "web"},
			annotations: map[string]string{k8s.IgnoredLabelsAnnotation: "finops-*,goog-*"},
			actual: &pb.Instance{
				Labels: map[string]string{"app": "old", "stale": "gone", "finops-owner": "team-a", "goog-managed": "1", "managed-by-cnrm": "true"},
			},
			want: map[string]string{"app": "web", "finops-owner": "team-a", "goog-managed": "1", "managed-by-cnrm": "true"},
		},
		{
			name:        "ignored-labels rejects conflicting KRM label",
			krmLabels:   map[string]string{"finops-owner": "override"},
			annotations: map[string]string{k8s.IgnoredLabelsAnnotation: "finops-*"},
			actual:      &pb.Instance{Labels: map[string]string{"finops-owner": "team-a"}},
			wantErrSub:  `label "finops-owner" conflicts with`,
		},
		{
			name:      "context policy takes precedence over annotations",
			ctx:       label.WithPolicy(context.Background(), label.Policy{Mode: label.ModeMerge}),
			krmLabels: map[string]string{"app": "web"},
			actual: &pb.Instance{
				Labels: map[string]string{"finops": "team-a", "managed-by-cnrm": "true"},
			},
			want: map[string]string{"app": "web", "finops": "team-a", "managed-by-cnrm": "true"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := tc.ctx
			if ctx == nil {
				ctx = context.Background()
			}
			u := &unstructured.Unstructured{}
			u.SetLabels(tc.krmLabels)
			u.SetAnnotations(tc.annotations)

			origKRMLabels := maps.Clone(u.GetLabels())
			var origActualLabels map[string]string
			if inst, ok := tc.actual.(*pb.Instance); ok && inst != nil {
				origActualLabels = maps.Clone(inst.Labels)
			}

			desired := &pb.Instance{
				Labels: map[string]string{"preexisting-stale": "should-be-cleared"},
			}
			err := ReconcileProtoLabels(ctx, u, desired, tc.actual, "labels")
			if tc.wantErrSub != "" {
				if err == nil {
					t.Fatalf("ReconcileProtoLabels() succeeded with %v, want error containing %q", desired.Labels, tc.wantErrSub)
				}
				if !strings.Contains(err.Error(), tc.wantErrSub) {
					t.Fatalf("ReconcileProtoLabels() error = %q, want substring %q", err.Error(), tc.wantErrSub)
				}
				return
			}
			if err != nil {
				t.Fatalf("ReconcileProtoLabels() unexpected error: %v", err)
			}
			if diff := cmp.Diff(tc.want, desired.GetLabels()); diff != "" {
				t.Errorf("desired.Labels mismatch (-want +got):\n%s", diff)
			}
			if !maps.Equal(u.GetLabels(), origKRMLabels) {
				t.Errorf("ReconcileProtoLabels mutated u.GetLabels(): got %v, want %v", u.GetLabels(), origKRMLabels)
			}
			if inst, ok := tc.actual.(*pb.Instance); ok && inst != nil {
				if !maps.Equal(inst.Labels, origActualLabels) {
					t.Errorf("ReconcileProtoLabels mutated actual.Labels: got %v, want %v", inst.Labels, origActualLabels)
				}
			}
		})
	}
}

func TestReconcileProtoLabels_UserLabelsField(t *testing.T) {
	u := &unstructured.Unstructured{}
	u.SetLabels(map[string]string{"app": "alerts"})
	u.SetAnnotations(map[string]string{k8s.LabelModeAnnotation: k8s.LabelModeMerge})

	actual := &monitoringpb.AlertPolicy{
		UserLabels: map[string]string{
			"finops":          "team-a",
			"managed-by-cnrm": "true",
		},
	}
	desired := &monitoringpb.AlertPolicy{}
	if err := ReconcileProtoLabels(context.Background(), u, desired, actual, "user_labels"); err != nil {
		t.Fatalf("ReconcileProtoLabels(user_labels) unexpected error: %v", err)
	}
	want := map[string]string{
		"app":             "alerts",
		"finops":          "team-a",
		"managed-by-cnrm": "true",
	}
	if diff := cmp.Diff(want, desired.GetUserLabels()); diff != "" {
		t.Errorf("desired.UserLabels mismatch (-want +got):\n%s", diff)
	}
}
