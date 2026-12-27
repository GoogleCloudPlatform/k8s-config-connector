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

package colab

import (
	"context"
	"strings"
	"testing"
	"time"

	pb "cloud.google.com/go/aiplatform/apiv1beta1/aiplatformpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/colab/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/projects"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/lifecyclehandler"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestColabRuntime_RejectsInvalidLocation(t *testing.T) {
	ctx := context.Background()
	model := &runtimeModel{config: config.ControllerConfig{}}

	maliciousLocations := []string{
		"127.0.0.1:34567/?",
		"127.0.0.1:34567?",
		"attacker.com/?",
		"attacker.com?",
		"attacker.com#",
		"user@attacker.com?",
		"..",
		"",
	}

	for _, loc := range maliciousLocations {
		t.Run("client/"+loc, func(t *testing.T) {
			if _, err := model.client(ctx, loc); err == nil {
				t.Errorf("runtimeModel.client(ctx, %q) succeeded unexpectedly, want error", loc)
			}
		})

		t.Run("AdapterForObject/"+loc, func(t *testing.T) {
			obj := &krm.ColabRuntime{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-runtime",
					Namespace: "default",
				},
				Spec: krm.ColabRuntimeSpec{
					Runtime_Parent: krm.Runtime_Parent{
						ProjectRef: &refs.ProjectRef{
							External: "test-project",
						},
						Location: loc,
					},
				},
			}
			uMap, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
			if err != nil {
				t.Fatalf("ToUnstructured failed: %v", err)
			}
			u := &unstructured.Unstructured{Object: uMap}
			u.SetGroupVersionKind(krm.ColabRuntimeGVK)

			op := &directbase.AdapterForObjectOperation{
				Object: u,
			}
			if _, err := model.AdapterForObject(ctx, op); err == nil {
				t.Errorf("runtimeModel.AdapterForObject with location=%q succeeded unexpectedly, want error", loc)
			}
		})
	}
}

func TestColabRuntime_Update(t *testing.T) {
	ctx := context.Background()

	scheme := runtime.NewScheme()
	if err := krm.AddToScheme(scheme); err != nil {
		t.Fatalf("AddToScheme failed: %v", err)
	}

	cache := projects.NewProjectCache(nil, time.Hour)
	cache.InsertForTest("my-project", 123456789)
	projectMapper := projects.NewProjectMapper(cache)

	actual := &pb.NotebookRuntime{
		Name:        "projects/123456789/locations/us-central1/notebookRuntimes/my-runtime",
		DisplayName: "my-runtime",
		RuntimeUser: "test@example.com",
		NotebookRuntimeTemplateRef: &pb.NotebookRuntimeTemplateRef{
			NotebookRuntimeTemplate: "projects/123456789/locations/us-central1/notebookRuntimeTemplates/my-template",
		},
		Labels: map[string]string{
			"aiplatform.googleapis.com/colab_enterprise_pool": "false",
		},
		IdleShutdownConfig: &pb.NotebookIdleShutdownConfig{
			IdleTimeout: durationpb.New(3600 * time.Second),
		},
	}

	t.Run("acquire unchanged resource", func(t *testing.T) {
		desired := &krm.ColabRuntime{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "my-runtime",
				Namespace: "default",
			},
			Spec: krm.ColabRuntimeSpec{
				Runtime_Parent: krm.Runtime_Parent{
					ProjectRef: &refs.ProjectRef{
						External: "my-project",
					},
					Location: "us-central1",
				},
				DisplayName: direct.LazyPtr("my-runtime"),
				RuntimeUser: direct.LazyPtr("test@example.com"),
				ColabRuntimeTemplateRef: &krm.NotebookRuntimeTemplateRef{
					External: "projects/my-project/locations/us-central1/notebookRuntimeTemplates/my-template",
				},
			},
		}

		id, err := krm.NewNotebookRuntimeIdentity(ctx, nil, desired)
		if err != nil {
			t.Fatalf("NewNotebookRuntimeIdentity failed: %v", err)
		}

		uMap, err := runtime.DefaultUnstructuredConverter.ToUnstructured(desired)
		if err != nil {
			t.Fatalf("ToUnstructured failed: %v", err)
		}
		u := &unstructured.Unstructured{Object: uMap}
		u.SetGroupVersionKind(krm.ColabRuntimeGVK)

		k8sClient := fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(u).WithStatusSubresource(u).Build()
		lh := lifecyclehandler.LifecycleHandler{Recorder: record.NewFakeRecorder(100)}
		updateOp := directbase.NewUpdateOperation(lh, k8sClient, u)

		adapter := &runtimeAdapter{
			id:            id,
			desired:       desired,
			actual:        actual,
			projectMapper: projectMapper,
		}

		if err := adapter.Update(ctx, updateOp); err != nil {
			t.Fatalf("Update() failed on acquire: %v", err)
		}

		if desired.Status.ExternalRef == nil || *desired.Status.ExternalRef != id.String() {
			t.Errorf("status.externalRef = %v, want %s", desired.Status.ExternalRef, id.String())
		}
	})

	t.Run("already acquired resource without diffs updates observedState and returns nil", func(t *testing.T) {
		desired := &krm.ColabRuntime{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "my-runtime",
				Namespace: "default",
			},
			Spec: krm.ColabRuntimeSpec{
				Runtime_Parent: krm.Runtime_Parent{
					ProjectRef: &refs.ProjectRef{
						External: "my-project",
					},
					Location: "us-central1",
				},
				DisplayName: direct.LazyPtr("my-runtime"),
				RuntimeUser: direct.LazyPtr("test@example.com"),
				ColabRuntimeTemplateRef: &krm.NotebookRuntimeTemplateRef{
					External: "projects/my-project/locations/us-central1/notebookRuntimeTemplates/my-template",
				},
				Labels: map[string]string{
					"user-label": "user-val",
				},
			},
			Status: krm.ColabRuntimeStatus{
				ExternalRef: direct.PtrTo("projects/my-project/locations/us-central1/notebookRuntimes/my-runtime"),
			},
		}

		id, err := krm.NewNotebookRuntimeIdentity(ctx, nil, desired)
		if err != nil {
			t.Fatalf("NewNotebookRuntimeIdentity failed: %v", err)
		}

		uMap, err := runtime.DefaultUnstructuredConverter.ToUnstructured(desired)
		if err != nil {
			t.Fatalf("ToUnstructured failed: %v", err)
		}
		u := &unstructured.Unstructured{Object: uMap}
		u.SetGroupVersionKind(krm.ColabRuntimeGVK)

		k8sClient := fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(u).WithStatusSubresource(u).Build()
		lh := lifecyclehandler.LifecycleHandler{Recorder: record.NewFakeRecorder(100)}
		updateOp := directbase.NewUpdateOperation(lh, k8sClient, u)

		actualWithLabels := proto.Clone(actual).(*pb.NotebookRuntime)
		actualWithLabels.Labels = map[string]string{
			"user-label": "user-val",
			"aiplatform.googleapis.com/colab_enterprise_pool": "false",
		}

		adapter := &runtimeAdapter{
			id:            id,
			desired:       desired,
			actual:        actualWithLabels,
			projectMapper: projectMapper,
		}

		if err := adapter.Update(ctx, updateOp); err != nil {
			t.Fatalf("Update() failed on already-acquired resource: %v", err)
		}

		// Verify desired.Spec.Labels was not mutated in place by system labels
		if _, exists := desired.Spec.Labels["aiplatform.googleapis.com/colab_enterprise_pool"]; exists {
			t.Errorf("desired.Spec.Labels was mutated with system label")
		}
		if desired.Spec.Labels["user-label"] != "user-val" {
			t.Errorf("desired.Spec.Labels['user-label'] = %v, want 'user-val'", desired.Spec.Labels["user-label"])
		}

		// Verify ObservedState was updated
		if desired.Status.ObservedState == nil {
			t.Fatalf("desired.Status.ObservedState is nil, expected updated ObservedState")
		}
	})

	t.Run("reject spec field modification", func(t *testing.T) {
		desired := &krm.ColabRuntime{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "my-runtime",
				Namespace: "default",
			},
			Spec: krm.ColabRuntimeSpec{
				Runtime_Parent: krm.Runtime_Parent{
					ProjectRef: &refs.ProjectRef{
						External: "my-project",
					},
					Location: "us-central1",
				},
				DisplayName: direct.LazyPtr("changed-display-name"),
				RuntimeUser: direct.LazyPtr("test@example.com"),
				ColabRuntimeTemplateRef: &krm.NotebookRuntimeTemplateRef{
					External: "projects/my-project/locations/us-central1/notebookRuntimeTemplates/my-template",
				},
			},
			Status: krm.ColabRuntimeStatus{
				ExternalRef: direct.PtrTo("projects/my-project/locations/us-central1/notebookRuntimes/my-runtime"),
			},
		}

		id, err := krm.NewNotebookRuntimeIdentity(ctx, nil, desired)
		if err != nil {
			t.Fatalf("NewNotebookRuntimeIdentity failed: %v", err)
		}

		uMap, err := runtime.DefaultUnstructuredConverter.ToUnstructured(desired)
		if err != nil {
			t.Fatalf("ToUnstructured failed: %v", err)
		}
		u := &unstructured.Unstructured{Object: uMap}
		u.SetGroupVersionKind(krm.ColabRuntimeGVK)

		k8sClient := fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(u).WithStatusSubresource(u).Build()
		lh := lifecyclehandler.LifecycleHandler{Recorder: record.NewFakeRecorder(100)}
		updateOp := directbase.NewUpdateOperation(lh, k8sClient, u)

		adapter := &runtimeAdapter{
			id:            id,
			desired:       desired,
			actual:        actual,
			projectMapper: projectMapper,
		}

		err = adapter.Update(ctx, updateOp)
		if err == nil {
			t.Fatalf("expected Update() to fail for modified spec field, but got nil")
		}
		if !strings.Contains(err.Error(), "update is not supported") {
			t.Errorf("expected 'update is not supported' error, got: %v", err)
		}
	})
}
