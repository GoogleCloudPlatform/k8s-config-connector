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

package tags

import (
	"context"
	"testing"

	"cloud.google.com/go/resourcemanager/apiv3/resourcemanagerpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/tags/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/lifecyclehandler"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
)

func TestTagsLocationTagBindingUpdateReportsOnlyChangedFields(t *testing.T) {
	tests := []struct {
		name             string
		desiredTagValue  string
		wantError        bool
		wantReportedDiff int
	}{
		{
			name: "identical desired and actual do not report a diff",
		},
		{
			name:             "changed field is reported",
			desiredTagValue:  "tagValues/123",
			wantError:        true,
			wantReportedDiff: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			listener := &diffRecordingListener{}
			ctx := structuredreporting.ContextWithListener(context.Background(), listener)
			actual := &resourcemanagerpb.TagBinding{}
			desired := &resourcemanagerpb.TagBinding{TagValue: tt.desiredTagValue}
			adapter := &TagsLocationTagBindingAdapter{
				id:      &krm.TagsLocationTagBindingIdentity{Parent: "projects/test", TagValue: "tagValues/123"},
				desired: desired,
				actual:  actual,
			}

			scheme := runtime.NewScheme()
			if err := krm.AddToScheme(scheme); err != nil {
				t.Fatalf("adding TagsLocationTagBinding scheme: %v", err)
			}
			obj := &unstructured.Unstructured{Object: map[string]interface{}{
				"apiVersion": krm.TagsLocationTagBindingGVK.GroupVersion().String(),
				"kind":       krm.TagsLocationTagBindingGVK.Kind,
				"metadata": map[string]interface{}{
					"name":       "test-binding",
					"namespace":  "default",
					"generation": int64(1),
				},
				"status": map[string]interface{}{
					"externalRef":        "",
					"name":               "",
					"observedGeneration": int64(1),
				},
			}}
			k8sClient := fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(obj).Build()
			updateOp := directbase.NewUpdateOperation(
				lifecyclehandler.LifecycleHandler{Recorder: record.NewFakeRecorder(10)},
				k8sClient,
				obj,
			)

			err := adapter.Update(ctx, updateOp)
			if (err != nil) != tt.wantError {
				t.Fatalf("Update() error = %v, wantError %t", err, tt.wantError)
			}
			if len(listener.diffs) != tt.wantReportedDiff {
				t.Fatalf("ReportDiff calls = %d, want %d", len(listener.diffs), tt.wantReportedDiff)
			}
			if tt.wantReportedDiff != 0 && !listener.diffs[0].HasDiff() {
				t.Fatalf("reported diff has no changed fields: %#v", listener.diffs[0])
			}
		})
	}
}

type diffRecordingListener struct {
	diffs []*structuredreporting.Diff
}

func (*diffRecordingListener) OnError(context.Context, error, ...any) {}

func (l *diffRecordingListener) OnDiff(_ context.Context, diff *structuredreporting.Diff) {
	l.diffs = append(l.diffs, diff)
}

func (*diffRecordingListener) OnReconcileStart(context.Context, *unstructured.Unstructured, k8s.ReconcilerType) {
}

func (*diffRecordingListener) OnReconcileEnd(context.Context, *unstructured.Unstructured, reconcile.Result, error, k8s.ReconcilerType) {
}
