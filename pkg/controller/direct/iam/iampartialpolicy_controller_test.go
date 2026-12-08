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

package iam

import (
	"context"
	"testing"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/iam/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/lifecyclehandler"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

type countingStatusClient struct {
	client.Client
	updateCount int
}

type countingStatusWriter struct {
	client.SubResourceWriter
	parent *countingStatusClient
}

func (c *countingStatusClient) Status() client.SubResourceWriter {
	return &countingStatusWriter{
		SubResourceWriter: c.Client.Status(),
		parent:            c,
	}
}

func (w *countingStatusWriter) Update(ctx context.Context, obj client.Object, opts ...client.SubResourceUpdateOption) error {
	w.parent.updateCount++
	return w.SubResourceWriter.Update(ctx, obj, opts...)
}

func TestIAMPartialPolicy_SteadyStateNoOpStatusUpdate(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatalf("error adding corev1 to scheme: %v", err)
	}

	desired := &krm.IAMPartialPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name:       "test-policy",
			Namespace:  "test-ns",
			Generation: 1,
		},
		Spec: krm.IAMPartialPolicySpec{
			ResourceReference: krm.ResourceReference{
				Kind: "PubSubTopic",
				Name: "test-topic",
			},
			Bindings: []krm.IAMPartialPolicyBinding{
				{
					Role: "roles/pubsub.publisher",
					Members: []krm.IAMPartialPolicyMember{
						{
							Member: "user:test@example.com",
						},
					},
				},
			},
		},
	}

	actualPolicy := &krm.IAMPolicy{
		Spec: krm.IAMPolicySpec{
			Bindings: []krm.IAMPolicyBinding{
				{
					Role: "roles/pubsub.publisher",
					Members: []krm.Member{
						"user:test@example.com",
					},
				},
			},
		},
	}

	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(krm.IAMPartialPolicyGVK)
	u.SetName("test-policy")
	u.SetNamespace("test-ns")
	u.SetGeneration(1)
	u.Object["status"] = map[string]any{
		"observedGeneration": int64(1),
		"conditions": []any{
			map[string]any{
				"type":               "Ready",
				"status":             "True",
				"reason":             "UpToDate",
				"message":            "The resource is up to date",
				"lastTransitionTime": "2026-01-01T00:00:00Z",
			},
		},
		"lastAppliedBindings": []any{
			map[string]any{
				"role": "roles/pubsub.publisher",
				"members": []any{
					"user:test@example.com",
				},
			},
		},
		"allBindings": []any{
			map[string]any{
				"role": "roles/pubsub.publisher",
				"members": []any{
					"user:test@example.com",
				},
			},
		},
	}

	fakeClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(u).
		WithRuntimeObjects(u).
		Build()

	countingClient := &countingStatusClient{
		Client: fakeClient,
	}

	updateOp := directbase.NewUpdateOperation(lifecyclehandler.LifecycleHandler{}, countingClient, u.DeepCopy())

	adapter := &IAMPartialPolicyAdapter{
		desired:                        desired,
		actualReferencedResourcePolicy: actualPolicy,
	}

	// 1. Steady state: bindings and status match, Update should NOT issue PUT /status
	if err := adapter.Update(ctx, updateOp); err != nil {
		t.Fatalf("adapter.Update failed: %v", err)
	}

	if countingClient.updateCount != 0 {
		t.Fatalf("expected 0 status updates for steady-state reconcile, got %d", countingClient.updateCount)
	}

	// 2. Change generation: should trigger a status update
	desired.SetGeneration(2)
	u.SetGeneration(2)
	updateOpWithNewGen := directbase.NewUpdateOperation(lifecyclehandler.LifecycleHandler{}, countingClient, u.DeepCopy())
	if err := adapter.Update(ctx, updateOpWithNewGen); err != nil {
		t.Fatalf("adapter.Update with new generation failed: %v", err)
	}

	if countingClient.updateCount != 1 {
		t.Fatalf("expected 1 status update when generation changed, got %d", countingClient.updateCount)
	}
}

func TestIAMMemberIdentityResolver_NilIAMClient(t *testing.T) {
	ctx := context.Background()
	resolver := IAMMemberIdentityResolver{
		Ctx:       ctx,
		IAMClient: nil,
	}

	// String member with nil memberFrom should resolve without error
	got, err := resolver.Resolve(krm.Member("user:test@example.com"), nil, "default")
	if err != nil {
		t.Fatalf("expected nil error resolving direct member, got: %v", err)
	}
	if got != "user:test@example.com" {
		t.Fatalf("expected 'user:test@example.com', got: %q", got)
	}

	// Non-nil memberFrom with nil IAMClient should return error instead of panicking
	memberFrom := &krm.MemberSource{
		ServiceAccountRef: &krm.MemberReference{
			Name: "test-sa",
		},
	}
	if _, err := resolver.Resolve("", memberFrom, "default"); err == nil {
		t.Fatalf("expected error when resolving memberFrom with nil IAMClient, got nil")
	}
}
