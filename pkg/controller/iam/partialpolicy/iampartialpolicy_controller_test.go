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

package partialpolicy

import (
	"context"
	"testing"

	iamv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/iam/v1beta1"
	operatorv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/apis/core/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/lifecyclehandler"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestDoReconcile_PausedPersistsFinalizers(t *testing.T) {
	ctx := context.TODO()
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	_ = operatorv1beta1.AddToScheme(scheme)
	_ = iamv1beta1.AddToScheme(scheme)

	pp := &iamv1beta1.IAMPartialPolicy{
		TypeMeta: metav1.TypeMeta{
			APIVersion: iamv1beta1.IAMPartialPolicyGVK.GroupVersion().String(),
			Kind:       iamv1beta1.IAMPartialPolicyGVK.Kind,
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-partialpolicy",
			Namespace: "test-ns",
			Annotations: map[string]string{
				k8s.ActuationModeAnnotation: "Paused",
			},
		},
	}

	fakeClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(pp).
		WithRuntimeObjects(pp).
		Build()

	reconciler := &ReconcileIAMPartialPolicy{
		LifecycleHandler: lifecyclehandler.NewLifecycleHandler(fakeClient, record.NewFakeRecorder(100)),
		Client:           fakeClient,
	}
	rContext := &reconcileContext{
		Reconciler:     reconciler,
		Ctx:            ctx,
		NamespacedName: types.NamespacedName{Namespace: "test-ns", Name: "test-partialpolicy"},
	}

	requeue, err := rContext.doReconcile(pp)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if requeue {
		t.Errorf("expected requeue=false, got true")
	}

	saved := &iamv1beta1.IAMPartialPolicy{}
	if err := fakeClient.Get(ctx, rContext.NamespacedName, saved); err != nil {
		t.Fatalf("error getting partial policy from fakeClient: %v", err)
	}
	if !k8s.HasFinalizer(saved, k8s.ControllerFinalizerName) {
		t.Errorf("expected controller finalizer %v to be persisted, got %v",
			k8s.ControllerFinalizerName, saved.GetFinalizers())
	}
	if !k8s.HasFinalizer(saved, k8s.DeletionDefenderFinalizerName) {
		t.Errorf("expected deletion defender finalizer %v to be persisted, got %v",
			k8s.DeletionDefenderFinalizerName, saved.GetFinalizers())
	}
	if len(saved.Status.Conditions) == 0 {
		t.Fatalf("expected conditions to be set")
	}
	if saved.Status.Conditions[0].Status != corev1.ConditionFalse || saved.Status.Conditions[0].Reason != k8s.Paused {
		t.Errorf("expected condition Ready=False, Reason=Paused, got %+v", saved.Status.Conditions[0])
	}
}
