// Copyright 2022 Google LLC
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

package lifecyclehandler

import (
	"context"
	"errors"
	"fmt"
	"testing"

	corekccv1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/core/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test"
	testvariable "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/resourcefixture/variable"

	"google.golang.org/api/googleapi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestIsOrphaned(t *testing.T) {
	tests := []struct {
		name             string
		resource         *k8s.Resource
		parentObjectName string
		parentConfigs    []corekccv1alpha1.TypeConfig
		isOrphaned       bool
	}{
		{
			name: "the parent k8s resource is gone",
			resource: &k8s.Resource{
				Spec: map[string]interface{}{
					"barRef": map[string]interface{}{
						"name": "bar-parent",
					},
				},
			},
			parentConfigs: []corekccv1alpha1.TypeConfig{
				{
					Key: "barRef",
					GVK: schema.GroupVersionKind{
						Group:   "test1.cnrm.cloud.google.com",
						Version: "v1alpha1",
						Kind:    "Test1Bar",
					},
					Parent: true,
				},
			},
			isOrphaned: true,
		},
		{
			name: "the parent k8s resource is around",
			resource: &k8s.Resource{
				Spec: map[string]interface{}{
					"barRef": map[string]interface{}{
						"name": "bar-parent",
					},
				},
			},
			parentConfigs: []corekccv1alpha1.TypeConfig{
				{
					Key: "barRef",
					GVK: schema.GroupVersionKind{
						Group:   "test1.cnrm.cloud.google.com",
						Version: "v1alpha1",
						Kind:    "Test1Bar",
					},
					Parent: true,
				},
			},
			parentObjectName: "bar-parent",
			isOrphaned:       false,
		},
		{
			name: "external parent resource",
			resource: &k8s.Resource{
				Spec: map[string]interface{}{
					"barRef": map[string]interface{}{
						"external": "bar-parent",
					},
				},
			},
			parentConfigs: []corekccv1alpha1.TypeConfig{
				{
					Key: "barRef",
					GVK: schema.GroupVersionKind{
						Group:   "test1.cnrm.cloud.google.com",
						Version: "v1alpha1",
						Kind:    "Test1Bar",
					},
					Parent: true,
				},
			},
			isOrphaned: false,
		},
		{
			name: "some resource can have multiple parent resource types, but only one parent field is specified",
			resource: &k8s.Resource{
				Spec: map[string]interface{}{
					"barRef": map[string]interface{}{
						"name": "bar-parent",
					},
				},
			},
			parentConfigs: []corekccv1alpha1.TypeConfig{
				{
					Key: "fooRef",
					GVK: schema.GroupVersionKind{
						Group:   "test1.cnrm.cloud.google.com",
						Version: "v1alpha1",
						Kind:    "Test1Foo",
					},
					Parent: true,
				},
				{
					Key: "barRef",
					GVK: schema.GroupVersionKind{
						Group:   "test1.cnrm.cloud.google.com",
						Version: "v1alpha1",
						Kind:    "Test1Bar",
					},
					Parent: true,
				},
			},
			parentObjectName: "bar-parent",
			isOrphaned:       false,
		},
		{
			name: "resources have no parent",
			resource: &k8s.Resource{
				Spec: map[string]interface{}{},
			},
			parentConfigs: []corekccv1alpha1.TypeConfig{},
			isOrphaned:    false,
		},
	}
	ctx := context.TODO()
	h := test.NewKubeHarness(ctx, t)
	c := h.GetClient()

	h.CreateDummyCRD(schema.GroupVersionKind{Group: "test1.cnrm.cloud.google.com", Version: "v1alpha1", Kind: "Test1Foo"})
	h.CreateDummyCRD(schema.GroupVersionKind{Group: "test1.cnrm.cloud.google.com", Version: "v1alpha1", Kind: "Test1Bar"})

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			testID := testvariable.NewUniqueID()
			tc.resource.SetNamespace(testID)
			h.EnsureNamespaceExists(testID)
			if tc.parentObjectName != "" {
				references := []*unstructured.Unstructured{
					test.NewBarUnstructured(tc.parentObjectName, testID, corev1.ConditionTrue),
				}
				test.EnsureObjectsExist(t, references, c)
			}
			res, _, err := IsOrphaned(tc.resource, tc.parentConfigs, c)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if res != tc.isOrphaned {
				t.Fatalf("got resource isOrphaned as %v, want %v", res, tc.isOrphaned)
			}
		})
	}
}

func Test_reasonForUnresolvableDeps(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		want    string
		wantErr bool
	}{
		{
			name:    "reference not ready",
			err:     &k8s.ReferenceNotReadyError{},
			want:    k8s.DependencyNotReady,
			wantErr: false,
		},
		{
			name:    "NewReferenceNotReadyErrorForResource gives DependencyNotReady",
			err:     k8s.NewReferenceNotReadyErrorForResource(&k8s.Resource{}),
			want:    k8s.DependencyNotReady,
			wantErr: false,
		},
		{
			name:    "transitive dependency not ready",
			err:     &k8s.TransitiveDependencyNotReadyError{},
			want:    k8s.DependencyNotReady,
			wantErr: false,
		},
		{
			name:    "reference not found",
			err:     &k8s.ReferenceNotFoundError{},
			want:    k8s.DependencyNotFound,
			wantErr: false,
		},
		{
			name:    "secret not found",
			err:     &k8s.SecretNotFoundError{},
			want:    k8s.DependencyNotFound,
			wantErr: false,
		},
		{
			name:    "transitive dependency not found",
			err:     &k8s.TransitiveDependencyNotFoundError{},
			want:    k8s.DependencyNotFound,
			wantErr: false,
		},
		{
			name:    "NewTransitiveDependencyNotFoundError gives DependencyNotFound",
			err:     k8s.NewTransitiveDependencyNotFoundError(schema.GroupVersionKind{}, types.NamespacedName{}),
			want:    k8s.DependencyNotFound,
			wantErr: false,
		},
		{
			name:    "key in secret not found",
			err:     &k8s.KeyInSecretNotFoundError{},
			want:    k8s.DependencyInvalid,
			wantErr: false,
		},
		{
			name:    "unrecognized error",
			err:     errors.New("some error"),
			want:    "",
			wantErr: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := reasonForUnresolvableDeps(test.err)
			if test.wantErr {
				if err == nil {
					t.Errorf("reasonForUnresolvableDeps() error = nil, want err")
				}
				return
			}
			if err != nil {
				t.Errorf("reasonForUnresolvableDeps() error = %v, want nil", err)
				return
			}
			if got != test.want {
				t.Errorf("reasonForUnresolvableDeps() got = %v, want %v", got, test.want)
			}
		})
	}
}

func TestIsNonRetryableError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{
			name: "nil error",
			err:  nil,
			want: false,
		},
		{
			name: "standard go error",
			err:  errors.New("generic error"),
			want: false,
		},
		{
			name: "gRPC InvalidArgument error",
			err:  status.Error(codes.InvalidArgument, "invalid argument"),
			want: true,
		},
		{
			name: "gRPC FailedPrecondition error",
			err:  status.Error(codes.FailedPrecondition, "failed precondition"),
			want: false,
		},
		{
			name: "gRPC OutOfRange error",
			err:  status.Error(codes.OutOfRange, "out of range"),
			want: false,
		},
		{
			name: "gRPC Unavailable error",
			err:  status.Error(codes.Unavailable, "unavailable"),
			want: false,
		},
		{
			name: "wrapped gRPC InvalidArgument error",
			err:  fmt.Errorf("wrapped: %w", status.Error(codes.InvalidArgument, "invalid argument")),
			want: true,
		},
		{
			name: "googleapi.Error 400 Bad Request (no matching body or message)",
			err:  &googleapi.Error{Code: 400, Message: "bad request"},
			want: false,
		},
		{
			name: "googleapi.Error 400 Bad Request with invalid_argument status in body",
			err:  &googleapi.Error{Code: 400, Message: "bad request", Body: `{"error": {"status": "INVALID_ARGUMENT"}}`},
			want: true,
		},
		{
			name: "googleapi.Error 400 Bad Request with invalid XXX field message (unsupported without legacy reason or body status)",
			err:  &googleapi.Error{Code: 400, Message: "invalid location field"},
			want: false,
		},
		{
			name: "googleapi.Error 400 Bad Request with invalid reason in Errors",
			err: &googleapi.Error{
				Code:    400,
				Message: "bad request",
				Errors: []googleapi.ErrorItem{
					{Reason: "invalid"},
				},
			},
			want: true,
		},
		{
			name: "googleapi.Error 400 Bad Request with invalidParameter reason in Errors",
			err: &googleapi.Error{
				Code:    400,
				Message: "bad request",
				Errors: []googleapi.ErrorItem{
					{Reason: "invalidParameter"},
				},
			},
			want: true,
		},
		{
			name: "googleapi.Error 400 Bad Request with required reason in Errors",
			err: &googleapi.Error{
				Code:    400,
				Message: "bad request",
				Errors: []googleapi.ErrorItem{
					{Reason: "required"},
				},
			},
			want: true,
		},
		{
			name: "googleapi.Error 400 Bad Request with badRequest reason in Errors",
			err: &googleapi.Error{
				Code:    400,
				Message: "bad request",
				Errors: []googleapi.ErrorItem{
					{Reason: "badRequest"},
				},
			},
			want: true,
		},
		{
			name: "googleapi.Error 400 Bad Request with non-matching reason in Errors",
			err: &googleapi.Error{
				Code:    400,
				Message: "bad request",
				Errors: []googleapi.ErrorItem{
					{Reason: "someOtherReason"},
				},
			},
			want: false,
		},
		{
			name: "googleapi.Error 403 Forbidden",
			err:  &googleapi.Error{Code: 403, Message: "forbidden"},
			want: false,
		},
		{
			name: "wrapped googleapi.Error 400 Bad Request with required reason in Errors",
			err: fmt.Errorf("failed during reconciliation: %w", &googleapi.Error{
				Code:    400,
				Message: "bad request",
				Errors: []googleapi.ErrorItem{
					{Reason: "required"},
				},
			}),
			want: true,
		},
		{
			name: "grpcStatus with nil status pointer",
			err:  &nilGRPCStatusError{},
			want: false,
		},
		{
			name: "ImmutableFieldsMutationError",
			err:  k8s.NewImmutableFieldsMutationError([]string{"spec.foo"}),
			want: true,
		},
		{
			name: "wrapped ImmutableFieldsMutationError",
			err:  fmt.Errorf("error updating: %w", k8s.NewImmutableFieldsMutationError([]string{"spec.foo"})),
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := IsNonRetryableError(tt.err)
			if got != tt.want {
				t.Errorf("IsNonRetryableError() = %v, want %v", got, tt.want)
			}
		})
	}
}

type nilGRPCStatusError struct{}

func (e *nilGRPCStatusError) Error() string              { return "nil grpc status" }
func (e *nilGRPCStatusError) GRPCStatus() *status.Status { return nil }

func TestHandleUpdateFailed(t *testing.T) {
	ctx := context.TODO()
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)

	tests := []struct {
		name                   string
		err                    error
		expectedReason         string
		expectedObservedGenSet bool
	}{
		{
			name:                   "retryable error sets UpdateFailed",
			err:                    errors.New("transient error"),
			expectedReason:         k8s.UpdateFailed,
			expectedObservedGenSet: true,
		},
		{
			name:                   "non-retryable gRPC error sets UpdateFailedTerminalError",
			err:                    status.Error(codes.InvalidArgument, "invalid field"),
			expectedReason:         k8s.UpdateFailedTerminalError,
			expectedObservedGenSet: true,
		},
		{
			name:                   "immutable field mutation error sets UpdateFailedTerminalError",
			err:                    k8s.NewImmutableFieldsMutationError([]string{"spec.foo"}),
			expectedReason:         k8s.UpdateFailedTerminalError,
			expectedObservedGenSet: true,
		},
		{
			name: "non-retryable HTTP 400 error sets UpdateFailedTerminalError",
			err: &googleapi.Error{
				Code: 400,
				Errors: []googleapi.ErrorItem{
					{Reason: "required"},
				},
			},
			expectedReason:         k8s.UpdateFailedTerminalError,
			expectedObservedGenSet: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			u := &unstructured.Unstructured{}
			u.SetGroupVersionKind(schema.GroupVersionKind{
				Group:   "test.cnrm.cloud.google.com",
				Version: "v1beta1",
				Kind:    "TestKind",
			})
			u.SetName("test-res")
			u.SetNamespace("test-ns")
			u.SetGeneration(5)

			client := fake.NewClientBuilder().
				WithScheme(scheme).
				WithStatusSubresource(u).
				WithRuntimeObjects(u).
				Build()

			lh := NewLifecycleHandler(client, record.NewFakeRecorder(10))

			res := &k8s.Resource{
				TypeMeta: metav1.TypeMeta{
					APIVersion: "test.cnrm.cloud.google.com/v1beta1",
					Kind:       "TestKind",
				},
				ObjectMeta: metav1.ObjectMeta{
					Name:       "test-res",
					Namespace:  "test-ns",
					Generation: 5,
				},
				Status: map[string]interface{}{},
			}

			_ = lh.HandleUpdateFailed(ctx, res, tc.err)

			// Verify in-memory resource status condition
			conditions, ok := res.Status["conditions"].([]interface{})
			if !ok || len(conditions) == 0 {
				t.Fatalf("expected conditions to be populated on resource status")
			}
			cond := conditions[0].(map[string]interface{})
			if cond["reason"] != tc.expectedReason {
				t.Errorf("expected condition reason %q, got %q", tc.expectedReason, cond["reason"])
			}
			if cond["status"] != string(corev1.ConditionFalse) {
				t.Errorf("expected condition status %q, got %q", corev1.ConditionFalse, cond["status"])
			}
			switch gen := res.Status["observedGeneration"].(type) {
			case int64:
				if gen != 5 {
					t.Errorf("expected observedGeneration to be 5, got %v", gen)
				}
			case float64:
				if int64(gen) != 5 {
					t.Errorf("expected observedGeneration to be 5, got %v", gen)
				}
			default:
				t.Errorf("unexpected type for observedGeneration: %T (%v)", res.Status["observedGeneration"], res.Status["observedGeneration"])
			}
		})
	}
}
