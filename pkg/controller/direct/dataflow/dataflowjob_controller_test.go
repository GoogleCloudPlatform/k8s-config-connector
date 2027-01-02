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

package dataflow

import (
	"context"
	"errors"
	"testing"
	"time"

	pb "cloud.google.com/go/dataflow/apiv1beta3/dataflowpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/dataflow/v1beta1"
	kmsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/kms/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/google/go-cmp/cmp"
	gax "github.com/googleapis/gax-go/v2"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestDataflowJob_NormalizeReferences(t *testing.T) {
	ctx := context.Background()

	readyKey := &unstructured.Unstructured{}
	readyKey.SetGroupVersionKind(kmsv1beta1.KMSCryptoKeyGVK)
	readyKey.SetName("test-key")
	readyKey.SetNamespace("test-ns")
	selfLink := "projects/test-project/locations/us-central1/keyRings/test-keyring/cryptoKeys/test-key"
	if err := unstructured.SetNestedField(readyKey.Object, selfLink, "status", "externalRef"); err != nil {
		t.Fatalf("failed to set status.externalRef: %v", err)
	}
	if err := unstructured.SetNestedField(readyKey.Object, selfLink, "status", "selfLink"); err != nil {
		t.Fatalf("failed to set status.selfLink: %v", err)
	}

	scheme := runtime.NewScheme()
	reader := fake.NewClientBuilder().WithScheme(scheme).WithObjects(readyKey).Build()

	t.Run("resolves KmsKeyRef by name", func(t *testing.T) {
		obj := &krm.DataflowJob{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-job",
				Namespace: "test-ns",
			},
			Spec: krm.DataflowJobSpec{
				KmsKeyRef: &kmsv1beta1.KMSCryptoKeyRef{
					Name: "test-key",
				},
			},
		}

		if err := common.NormalizeReferences(ctx, reader, obj, nil); err != nil {
			t.Fatalf("NormalizeReferences() unexpected error: %v", err)
		}

		if obj.Spec.KmsKeyRef.External != selfLink {
			t.Errorf("NormalizeReferences() External = %q, want %q", obj.Spec.KmsKeyRef.External, selfLink)
		}

		mapCtx := &direct.MapContext{}
		protoObj := DataflowJobSpec_ToProto(mapCtx, &obj.Spec)
		if mapCtx.Err() != nil {
			t.Fatalf("DataflowJobSpec_ToProto unexpected error: %v", mapCtx.Err())
		}
		if protoObj.Environment == nil || protoObj.Environment.ServiceKmsKeyName != selfLink {
			t.Errorf("protoObj Environment.ServiceKmsKeyName = %v, want %q", protoObj.Environment, selfLink)
		}

		fromProto := DataflowJobSpec_FromProto(mapCtx, protoObj)
		if mapCtx.Err() != nil {
			t.Fatalf("DataflowJobSpec_FromProto unexpected error: %v", mapCtx.Err())
		}
		if fromProto.KmsKeyRef == nil || fromProto.KmsKeyRef.External != selfLink {
			t.Errorf("fromProto KmsKeyRef.External = %v, want %q", fromProto.KmsKeyRef, selfLink)
		}
	})

	t.Run("handles external KmsKeyRef directly", func(t *testing.T) {
		externalKey := "projects/test-project/locations/us-central1/keyRings/test-keyring/cryptoKeys/external-key"
		obj := &krm.DataflowJob{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-job",
				Namespace: "test-ns",
			},
			Spec: krm.DataflowJobSpec{
				KmsKeyRef: &kmsv1beta1.KMSCryptoKeyRef{
					External: externalKey,
				},
			},
		}

		if err := common.NormalizeReferences(ctx, reader, obj, nil); err != nil {
			t.Fatalf("NormalizeReferences() unexpected error: %v", err)
		}

		if obj.Spec.KmsKeyRef.External != externalKey {
			t.Errorf("NormalizeReferences() External = %q, want %q", obj.Spec.KmsKeyRef.External, externalKey)
		}

		mapCtx := &direct.MapContext{}
		protoObj := DataflowJobSpec_ToProto(mapCtx, &obj.Spec)
		if mapCtx.Err() != nil {
			t.Fatalf("DataflowJobSpec_ToProto unexpected error: %v", mapCtx.Err())
		}
		if protoObj.Environment == nil || protoObj.Environment.ServiceKmsKeyName != externalKey {
			t.Errorf("protoObj Environment.ServiceKmsKeyName = %v, want %q", protoObj.Environment, externalKey)
		}
	})

	t.Run("fuzzer roundtrips successfully", func(t *testing.T) {
		f := dataflowJobFuzzer()
		for seed := int64(0); seed < 20; seed++ {
			f.FuzzSpec(t, seed)
		}
	})
}

func TestDeletePolicyFromAnnotations(t *testing.T) {
	tests := []struct {
		name        string
		annotations map[string]string
		want        deletePolicy
	}{
		{
			name:        "no annotations defaults to drain and wait",
			annotations: nil,
			want:        deletePolicy{requestedState: pb.JobState_JOB_STATE_DRAINING},
		},
		{
			name:        "on-delete drain",
			annotations: map[string]string{onDeleteAnnotation: "drain"},
			want:        deletePolicy{requestedState: pb.JobState_JOB_STATE_DRAINING},
		},
		{
			name:        "on-delete cancel",
			annotations: map[string]string{onDeleteAnnotation: "cancel"},
			want:        deletePolicy{requestedState: pb.JobState_JOB_STATE_CANCELLED},
		},
		{
			name:        "skip-wait-on-job-termination true",
			annotations: map[string]string{skipWaitOnJobTerminationAnnotation: "true"},
			want:        deletePolicy{requestedState: pb.JobState_JOB_STATE_DRAINING, skipWait: true},
		},
		{
			name:        "skip-wait-on-job-termination false",
			annotations: map[string]string{skipWaitOnJobTerminationAnnotation: "false"},
			want:        deletePolicy{requestedState: pb.JobState_JOB_STATE_DRAINING},
		},
		{
			name: "on-delete cancel with skip-wait-on-job-termination",
			annotations: map[string]string{
				onDeleteAnnotation:                 "cancel",
				skipWaitOnJobTerminationAnnotation: "true",
			},
			want: deletePolicy{requestedState: pb.JobState_JOB_STATE_CANCELLED, skipWait: true},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := deletePolicyFromAnnotations(tc.annotations)

			if err != nil {
				t.Fatalf("deletePolicyFromAnnotations(%v) unexpected error: %v", tc.annotations, err)
			}
			if diff := cmp.Diff(&tc.want, got, cmp.AllowUnexported(deletePolicy{})); diff != "" {
				t.Errorf("deletePolicyFromAnnotations(%v) mismatch (-want +got):\n%s", tc.annotations, diff)
			}
		})
	}
}

func TestDeletePolicyFromAnnotations_InvalidValues(t *testing.T) {
	tests := []struct {
		name        string
		annotations map[string]string
	}{
		{
			name:        "unknown on-delete value",
			annotations: map[string]string{onDeleteAnnotation: "abandon"},
		},
		{
			name:        "empty on-delete value",
			annotations: map[string]string{onDeleteAnnotation: ""},
		},
		{
			name:        "on-delete value is case sensitive",
			annotations: map[string]string{onDeleteAnnotation: "Drain"},
		},
		{
			name:        "non-boolean skip-wait-on-job-termination value",
			annotations: map[string]string{skipWaitOnJobTerminationAnnotation: "yes"},
		},
		{
			name:        "empty skip-wait-on-job-termination value",
			annotations: map[string]string{skipWaitOnJobTerminationAnnotation: ""},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := deletePolicyFromAnnotations(tc.annotations)

			if err == nil {
				t.Errorf("deletePolicyFromAnnotations(%v) error = nil, want an error", tc.annotations)
			}
		})
	}
}

func TestDeletePolicy_IsTerminationReached(t *testing.T) {
	const (
		drain  = pb.JobState_JOB_STATE_DRAINING
		cancel = pb.JobState_JOB_STATE_CANCELLED
	)
	tests := []struct {
		name           string
		requestedState pb.JobState
		skipWait       bool
		state          pb.JobState
		want           bool
	}{
		{name: "drain: running job is not terminated", requestedState: drain, state: pb.JobState_JOB_STATE_RUNNING, want: false},
		{name: "drain: draining job is not terminated without skip-wait", requestedState: drain, state: pb.JobState_JOB_STATE_DRAINING, want: false},
		{name: "drain: drained job is terminated", requestedState: drain, state: pb.JobState_JOB_STATE_DRAINED, want: true},
		{name: "drain: queued job is not terminated with skip-wait", requestedState: drain, skipWait: true, state: pb.JobState_JOB_STATE_QUEUED, want: false},
		{name: "drain: draining job is terminated with skip-wait", requestedState: drain, skipWait: true, state: pb.JobState_JOB_STATE_DRAINING, want: true},
		{name: "drain: drained job is terminated with skip-wait", requestedState: drain, skipWait: true, state: pb.JobState_JOB_STATE_DRAINED, want: true},
		{name: "cancel: running job is not terminated", requestedState: cancel, state: pb.JobState_JOB_STATE_RUNNING, want: false},
		{name: "cancel: cancelling job is not terminated without skip-wait", requestedState: cancel, state: pb.JobState_JOB_STATE_CANCELLING, want: false},
		{name: "cancel: cancelled job is terminated", requestedState: cancel, state: pb.JobState_JOB_STATE_CANCELLED, want: true},
		{name: "cancel: running job is not terminated with skip-wait", requestedState: cancel, skipWait: true, state: pb.JobState_JOB_STATE_RUNNING, want: false},
		{name: "cancel: cancelling job is terminated with skip-wait", requestedState: cancel, skipWait: true, state: pb.JobState_JOB_STATE_CANCELLING, want: true},
		{name: "cancel: cancelled job is terminated with skip-wait", requestedState: cancel, skipWait: true, state: pb.JobState_JOB_STATE_CANCELLED, want: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			policy := &deletePolicy{requestedState: tc.requestedState, skipWait: tc.skipWait}

			got := policy.isTerminationReached(tc.state)

			if got != tc.want {
				t.Errorf("isTerminationReached(%v) with requestedState=%v skipWait=%v = %v, want %v", tc.state, tc.requestedState, tc.skipWait, got, tc.want)
			}
		})
	}
}

func TestDataflowJobAdapter_Delete(t *testing.T) {
	tests := []struct {
		name                string
		annotations         map[string]string
		actualState         pb.JobState
		updateJobState      pb.JobState
		getJobStates        []pb.JobState
		wantRequestedStates []pb.JobState
		wantGetJobCalls     int
	}{
		{
			name:                "no annotation drains and waits for drained",
			actualState:         pb.JobState_JOB_STATE_RUNNING,
			getJobStates:        []pb.JobState{pb.JobState_JOB_STATE_DRAINING, pb.JobState_JOB_STATE_DRAINED},
			wantRequestedStates: []pb.JobState{pb.JobState_JOB_STATE_DRAINING},
			wantGetJobCalls:     2,
		},
		{
			name:                "on-delete cancel cancels and waits for cancelled",
			annotations:         map[string]string{onDeleteAnnotation: "cancel"},
			actualState:         pb.JobState_JOB_STATE_RUNNING,
			getJobStates:        []pb.JobState{pb.JobState_JOB_STATE_CANCELLING, pb.JobState_JOB_STATE_CANCELLED},
			wantRequestedStates: []pb.JobState{pb.JobState_JOB_STATE_CANCELLED},
			wantGetJobCalls:     2,
		},
		{
			name: "on-delete cancel with skip-wait stops at cancelling",
			annotations: map[string]string{
				onDeleteAnnotation:                 "cancel",
				skipWaitOnJobTerminationAnnotation: "true",
			},
			actualState:         pb.JobState_JOB_STATE_RUNNING,
			getJobStates:        []pb.JobState{pb.JobState_JOB_STATE_CANCELLING, pb.JobState_JOB_STATE_CANCELLED},
			wantRequestedStates: []pb.JobState{pb.JobState_JOB_STATE_CANCELLED},
			wantGetJobCalls:     1,
		},
		{
			name:                "on-delete drain with skip-wait stops at draining",
			annotations:         map[string]string{skipWaitOnJobTerminationAnnotation: "true"},
			actualState:         pb.JobState_JOB_STATE_RUNNING,
			getJobStates:        []pb.JobState{pb.JobState_JOB_STATE_DRAINING, pb.JobState_JOB_STATE_DRAINED},
			wantRequestedStates: []pb.JobState{pb.JobState_JOB_STATE_DRAINING},
			wantGetJobCalls:     1,
		},
		{
			name: "skip-wait stops at the UpdateJob response state without polling",
			annotations: map[string]string{
				onDeleteAnnotation:                 "cancel",
				skipWaitOnJobTerminationAnnotation: "true",
			},
			actualState:         pb.JobState_JOB_STATE_RUNNING,
			updateJobState:      pb.JobState_JOB_STATE_CANCELLING,
			getJobStates:        []pb.JobState{pb.JobState_JOB_STATE_CANCELLED},
			wantRequestedStates: []pb.JobState{pb.JobState_JOB_STATE_CANCELLED},
			wantGetJobCalls:     0,
		},
		{
			name:                "without skip-wait a cancelling UpdateJob response still polls",
			annotations:         map[string]string{onDeleteAnnotation: "cancel"},
			actualState:         pb.JobState_JOB_STATE_RUNNING,
			updateJobState:      pb.JobState_JOB_STATE_CANCELLING,
			getJobStates:        []pb.JobState{pb.JobState_JOB_STATE_CANCELLED},
			wantRequestedStates: []pb.JobState{pb.JobState_JOB_STATE_CANCELLED},
			wantGetJobCalls:     1,
		},
		{
			name:                "terminal job is released without an update, even with an invalid annotation",
			annotations:         map[string]string{onDeleteAnnotation: "bogus"},
			actualState:         pb.JobState_JOB_STATE_DONE,
			getJobStates:        []pb.JobState{pb.JobState_JOB_STATE_DONE},
			wantRequestedStates: nil,
			wantGetJobCalls:     0,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			jobsClient := &fakeDataflowJobsClient{updateJobState: tc.updateJobState, getJobStates: tc.getJobStates}
			adapter := newTestDataflowJobAdapter(jobsClient, tc.actualState)
			deleteOp := newTestDeleteOperation(tc.annotations)

			deleted, err := adapter.Delete(context.Background(), deleteOp)

			if err != nil {
				t.Fatalf("Delete() with annotations %v unexpected error: %v", tc.annotations, err)
			}
			if !deleted {
				t.Errorf("Delete() with annotations %v = false, want true", tc.annotations)
			}
			if diff := cmp.Diff(tc.wantRequestedStates, jobsClient.requestedStates); diff != "" {
				t.Errorf("Delete() with annotations %v UpdateJob requested states mismatch (-want +got):\n%s", tc.annotations, diff)
			}
			if jobsClient.getJobCalls != tc.wantGetJobCalls {
				t.Errorf("Delete() with annotations %v made %d GetJob calls, want %d", tc.annotations, jobsClient.getJobCalls, tc.wantGetJobCalls)
			}
		})
	}
}

func TestDataflowJobAdapter_Delete_InvalidAnnotation(t *testing.T) {
	jobsClient := &fakeDataflowJobsClient{getJobStates: []pb.JobState{pb.JobState_JOB_STATE_RUNNING}}
	adapter := newTestDataflowJobAdapter(jobsClient, pb.JobState_JOB_STATE_RUNNING)
	deleteOp := newTestDeleteOperation(map[string]string{onDeleteAnnotation: "bogus"})

	deleted, err := adapter.Delete(context.Background(), deleteOp)

	if err == nil {
		t.Errorf("Delete() with on-delete=bogus error = nil, want an error")
	}
	if deleted {
		t.Errorf("Delete() with on-delete=bogus = true, want false")
	}
	if len(jobsClient.requestedStates) != 0 {
		t.Errorf("Delete() with on-delete=bogus sent UpdateJob with requested states %v, want none", jobsClient.requestedStates)
	}
}

func TestDataflowJobAdapter_Delete_ContextCancelled(t *testing.T) {
	jobsClient := &fakeDataflowJobsClient{getJobStates: []pb.JobState{pb.JobState_JOB_STATE_DRAINING}}
	adapter := newTestDataflowJobAdapter(jobsClient, pb.JobState_JOB_STATE_RUNNING)
	adapter.deletePollInterval = time.Hour
	deleteOp := newTestDeleteOperation(nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	deleted, err := adapter.Delete(ctx, deleteOp)

	if !errors.Is(err, context.Canceled) {
		t.Errorf("Delete() with a cancelled context error = %v, want %v", err, context.Canceled)
	}
	if deleted {
		t.Errorf("Delete() with a cancelled context = true, want false")
	}
	if jobsClient.getJobCalls != 0 {
		t.Errorf("Delete() with a cancelled context made %d GetJob calls, want 0", jobsClient.getJobCalls)
	}
}

func newTestDataflowJobAdapter(jobsClient dataflowJobsClient, actualState pb.JobState) *dataflowJobAdapter {
	return &dataflowJobAdapter{
		projectID:  "test-project",
		location:   "us-central1",
		actual:     &pb.Job{Id: "test-job-id", CurrentState: actualState},
		jobsClient: jobsClient,
	}
}

func newTestDeleteOperation(annotations map[string]string) *directbase.DeleteOperation {
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(krm.DataflowJobGVK)
	u.SetName("test-job")
	u.SetNamespace("test-ns")
	u.SetAnnotations(annotations)
	return directbase.NewDeleteOperation(nil, u)
}

// fakeDataflowJobsClient returns getJobStates in order from GetJob (repeating
// the last one) and records the requested state of every UpdateJob call.
// UpdateJob returns updateJobState as the current state; leave it unset to
// match real Dataflow, which omits currentState from the UpdateJob response.
type fakeDataflowJobsClient struct {
	updateJobState  pb.JobState
	getJobStates    []pb.JobState
	getJobCalls     int
	requestedStates []pb.JobState
}

func (f *fakeDataflowJobsClient) GetJob(_ context.Context, req *pb.GetJobRequest, _ ...gax.CallOption) (*pb.Job, error) {
	state := f.getJobStates[min(f.getJobCalls, len(f.getJobStates)-1)]
	f.getJobCalls++
	return &pb.Job{Id: req.GetJobId(), CurrentState: state}, nil
}

func (f *fakeDataflowJobsClient) UpdateJob(_ context.Context, req *pb.UpdateJobRequest, _ ...gax.CallOption) (*pb.Job, error) {
	f.requestedStates = append(f.requestedStates, req.GetJob().GetRequestedState())
	return &pb.Job{Id: req.GetJobId(), CurrentState: f.updateJobState}, nil
}
