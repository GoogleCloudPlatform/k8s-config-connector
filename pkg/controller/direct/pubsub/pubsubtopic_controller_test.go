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

package pubsub

import (
	"context"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	api "cloud.google.com/go/pubsub/v2/apiv1"
	pb "cloud.google.com/go/pubsub/v2/apiv1/pubsubpb"
	kmsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/kms/v1beta1"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/pubsub/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/lifecyclehandler"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/label"
	"google.golang.org/api/option"
	"google.golang.org/protobuf/encoding/protojson"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestPubSubTopic_NormalizeReferences(t *testing.T) {
	ctx := context.Background()

	readyKey := &unstructured.Unstructured{}
	readyKey.SetGroupVersionKind(kmsv1beta1.KMSCryptoKeyGVK)
	readyKey.SetName("test-key")
	readyKey.SetNamespace("test-ns")
	if err := unstructured.SetNestedField(readyKey.Object, "projects/test-project/locations/us/keyRings/test-keyring/cryptoKeys/test-key", "status", "selfLink"); err != nil {
		t.Fatalf("failed to set status.selfLink: %v", err)
	}

	scheme := runtime.NewScheme()
	reader := fake.NewClientBuilder().WithScheme(scheme).WithObjects(readyKey).Build()

	t.Run("resolves KmsKeyRef by name", func(t *testing.T) {
		obj := &krm.PubSubTopic{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-topic",
				Namespace: "test-ns",
			},
			Spec: krm.PubSubTopicSpec{
				KmsKeyRef: &kmsv1beta1.KMSCryptoKeyRef{
					Name: "test-key",
				},
			},
		}

		if err := common.NormalizeReferences(ctx, reader, obj, nil); err != nil {
			t.Fatalf("NormalizeReferences() unexpected error: %v", err)
		}

		want := "projects/test-project/locations/us/keyRings/test-keyring/cryptoKeys/test-key"
		if obj.Spec.KmsKeyRef.External != want {
			t.Errorf("NormalizeReferences() External = %q, want %q", obj.Spec.KmsKeyRef.External, want)
		}

		mapCtx := &direct.MapContext{}
		proto := PubSubTopicSpec_ToProto(mapCtx, &obj.Spec)
		if mapCtx.Err() != nil {
			t.Fatalf("PubSubTopicSpec_ToProto unexpected error: %v", mapCtx.Err())
		}
		if proto.GetKmsKeyName() != want {
			t.Errorf("proto KmsKeyName = %q, want %q", proto.GetKmsKeyName(), want)
		}
	})

	t.Run("handles external KmsKeyRef directly", func(t *testing.T) {
		externalKey := "projects/test-project/locations/us/keyRings/test-keyring/cryptoKeys/external-key"
		obj := &krm.PubSubTopic{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-topic",
				Namespace: "test-ns",
			},
			Spec: krm.PubSubTopicSpec{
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
		proto := PubSubTopicSpec_ToProto(mapCtx, &obj.Spec)
		if mapCtx.Err() != nil {
			t.Fatalf("PubSubTopicSpec_ToProto unexpected error: %v", mapCtx.Err())
		}
		if proto.GetKmsKeyName() != externalKey {
			t.Errorf("proto KmsKeyName = %q, want %q", proto.GetKmsKeyName(), externalKey)
		}
	})
}

func TestPubSubTopicAdapter_LabelPreservation(t *testing.T) {
	tests := []struct {
		name           string
		krmLabels      map[string]string
		annotations    map[string]string
		actualLabels   map[string]string
		wantPatchCalls int
		wantLabels     map[string]string
		wantErrSub     string
	}{
		{
			name:           "merge mode with external label only is zero-diff no-op",
			krmLabels:      map[string]string{"app": "events"},
			annotations:    map[string]string{k8s.LabelModeAnnotation: k8s.LabelModeMerge},
			actualLabels:   map[string]string{"app": "events", "finops": "team-a", "managed-by-cnrm": "true"},
			wantPatchCalls: 0,
		},
		{
			name:           "merge mode preserves external label on update",
			krmLabels:      map[string]string{"app": "events-v2"},
			annotations:    map[string]string{k8s.LabelModeAnnotation: k8s.LabelModeMerge},
			actualLabels:   map[string]string{"app": "events-v1", "finops": "team-a", "managed-by-cnrm": "true"},
			wantPatchCalls: 1,
			wantLabels:     map[string]string{"app": "events-v2", "finops": "team-a", "managed-by-cnrm": "true"},
		},
		{
			name:           "owned-labels deletes removed owned key and preserves non-owned external key",
			krmLabels:      map[string]string{"app-svc": "ingest"},
			annotations:    map[string]string{k8s.OwnedLabelsAnnotation: "app-*"},
			actualLabels:   map[string]string{"app-svc": "ingest", "app-old": "gone", "finops": "team-a", "managed-by-cnrm": "true"},
			wantPatchCalls: 1,
			wantLabels:     map[string]string{"app-svc": "ingest", "finops": "team-a", "managed-by-cnrm": "true"},
		},
		{
			name:           "ignored-labels preserves ignored external key and deletes stale non-ignored key",
			krmLabels:      map[string]string{"app": "events"},
			annotations:    map[string]string{k8s.IgnoredLabelsAnnotation: "finops-*"},
			actualLabels:   map[string]string{"app": "events", "stale": "gone", "finops-cost": "eng", "managed-by-cnrm": "true"},
			wantPatchCalls: 1,
			wantLabels:     map[string]string{"app": "events", "finops-cost": "eng", "managed-by-cnrm": "true"},
		},
		{
			name:           "owned-labels rejects unowned label without calling GCP",
			krmLabels:      map[string]string{"other": "bad"},
			annotations:    map[string]string{k8s.OwnedLabelsAnnotation: "app-*"},
			actualLabels:   map[string]string{"finops": "team-a", "managed-by-cnrm": "true"},
			wantPatchCalls: 0,
			wantErrSub:     `label "other" is not matched by`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			var mu sync.Mutex
			patchCalls := 0
			var sentLabels map[string]string

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				raw, err := io.ReadAll(r.Body)
				if err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				req := &pb.UpdateTopicRequest{}
				if err := protojson.Unmarshal(raw, req); err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				mu.Lock()
				patchCalls++
				sentLabels = maps.Clone(req.GetTopic().GetLabels())
				mu.Unlock()

				respBytes, err := protojson.Marshal(req.GetTopic())
				if err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(respBytes)
			}))
			defer srv.Close()

			gcpClient, err := api.NewTopicAdminRESTClient(ctx,
				option.WithEndpoint(srv.URL),
				option.WithoutAuthentication(),
				option.WithHTTPClient(srv.Client()),
			)
			if err != nil {
				t.Fatalf("NewTopicAdminRESTClient failed: %v", err)
			}
			defer gcpClient.Close()

			u := &unstructured.Unstructured{
				Object: map[string]any{
					"apiVersion": "pubsub.cnrm.cloud.google.com/v1beta1",
					"kind":       "PubSubTopic",
				},
			}
			u.SetName("test-topic")
			u.SetNamespace("test-ns")
			u.SetLabels(tc.krmLabels)
			u.SetAnnotations(tc.annotations)

			k8sClient := fake.NewClientBuilder().WithScheme(runtime.NewScheme()).WithObjects(u).WithStatusSubresource(u).Build()
			lh := lifecyclehandler.NewLifecycleHandler(k8sClient, record.NewFakeRecorder(10))
			updateOp := directbase.NewUpdateOperation(lh, k8sClient, u)

			topicID := &krm.PubSubTopicIdentity{Project: "test-proj", Topic: "test-topic"}
			adapter := &pubSubTopicAdapter{
				gcpClient: gcpClient,
				id:        topicID,
				desired: &pb.Topic{
					Name:   topicID.String(),
					Labels: label.GCPLabels(u),
				},
				actual: &pb.Topic{
					Name:   topicID.String(),
					Labels: tc.actualLabels,
				},
			}

			err = adapter.Update(ctx, updateOp)
			mu.Lock()
			gotCalls := patchCalls
			gotLabels := maps.Clone(sentLabels)
			mu.Unlock()

			if tc.wantErrSub != "" {
				if err == nil {
					t.Fatalf("Update() succeeded, want error containing %q", tc.wantErrSub)
				}
				if !strings.Contains(err.Error(), tc.wantErrSub) {
					t.Fatalf("Update() error = %q, want substring %q", err.Error(), tc.wantErrSub)
				}
				if gotCalls != 0 {
					t.Errorf("expected 0 PATCH calls on error, got %d", gotCalls)
				}
				return
			}
			if err != nil {
				t.Fatalf("Update() unexpected error: %v", err)
			}
			if gotCalls != tc.wantPatchCalls {
				t.Fatalf("PATCH calls = %d, want %d", gotCalls, tc.wantPatchCalls)
			}
			if tc.wantPatchCalls > 0 && !maps.Equal(gotLabels, tc.wantLabels) {
				t.Errorf("PATCH labels = %v, want %v", gotLabels, tc.wantLabels)
			}
		})
	}
}

func TestPubSubSubscriptionAdapter_LabelPreservation(t *testing.T) {
	tests := []struct {
		name           string
		krmLabels      map[string]string
		annotations    map[string]string
		actualLabels   map[string]string
		wantPatchCalls int
		wantLabels     map[string]string
		wantErrSub     string
	}{
		{
			name:           "merge mode with external label only is zero-diff no-op",
			krmLabels:      map[string]string{"app": "consumer"},
			annotations:    map[string]string{k8s.LabelModeAnnotation: k8s.LabelModeMerge},
			actualLabels:   map[string]string{"app": "consumer", "finops": "team-a", "managed-by-cnrm": "true"},
			wantPatchCalls: 0,
		},
		{
			name:           "merge mode preserves external label on update",
			krmLabels:      map[string]string{"app": "consumer-v2"},
			annotations:    map[string]string{k8s.LabelModeAnnotation: k8s.LabelModeMerge},
			actualLabels:   map[string]string{"app": "consumer-v1", "finops": "team-a", "managed-by-cnrm": "true"},
			wantPatchCalls: 1,
			wantLabels:     map[string]string{"app": "consumer-v2", "finops": "team-a", "managed-by-cnrm": "true"},
		},
		{
			name:           "ignored-labels preserves ignored external key and deletes stale non-ignored key",
			krmLabels:      map[string]string{"app": "consumer"},
			annotations:    map[string]string{k8s.IgnoredLabelsAnnotation: "finops-*"},
			actualLabels:   map[string]string{"app": "consumer", "old-kcc": "drop", "finops-cost": "eng", "managed-by-cnrm": "true"},
			wantPatchCalls: 1,
			wantLabels:     map[string]string{"app": "consumer", "finops-cost": "eng", "managed-by-cnrm": "true"},
		},
		{
			name:           "ignored-labels rejects conflicting KRM label",
			krmLabels:      map[string]string{"finops-cost": "override"},
			annotations:    map[string]string{k8s.IgnoredLabelsAnnotation: "finops-*"},
			actualLabels:   map[string]string{"finops-cost": "eng", "managed-by-cnrm": "true"},
			wantPatchCalls: 0,
			wantErrSub:     `label "finops-cost" conflicts with`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			var mu sync.Mutex
			patchCalls := 0
			var sentLabels map[string]string

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				raw, err := io.ReadAll(r.Body)
				if err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				req := &pb.UpdateSubscriptionRequest{}
				if err := protojson.Unmarshal(raw, req); err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				mu.Lock()
				patchCalls++
				sentLabels = maps.Clone(req.GetSubscription().GetLabels())
				mu.Unlock()

				respBytes, err := protojson.Marshal(req.GetSubscription())
				if err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(respBytes)
			}))
			defer srv.Close()

			gcpClient, err := api.NewSubscriptionAdminRESTClient(ctx,
				option.WithEndpoint(srv.URL),
				option.WithoutAuthentication(),
				option.WithHTTPClient(srv.Client()),
			)
			if err != nil {
				t.Fatalf("NewSubscriptionAdminRESTClient failed: %v", err)
			}
			defer gcpClient.Close()

			u := &unstructured.Unstructured{
				Object: map[string]any{
					"apiVersion": "pubsub.cnrm.cloud.google.com/v1beta1",
					"kind":       "PubSubSubscription",
				},
			}
			u.SetName("test-sub")
			u.SetNamespace("test-ns")
			u.SetLabels(tc.krmLabels)
			u.SetAnnotations(tc.annotations)

			k8sClient := fake.NewClientBuilder().WithScheme(runtime.NewScheme()).WithObjects(u).WithStatusSubresource(u).Build()
			lh := lifecyclehandler.NewLifecycleHandler(k8sClient, record.NewFakeRecorder(10))
			updateOp := directbase.NewUpdateOperation(lh, k8sClient, u)

			subID := &krm.PubSubSubscriptionIdentity{Project: "test-proj", Subscription: "test-sub"}
			adapter := &pubSubSubscriptionAdapter{
				gcpClient: gcpClient,
				id:        subID,
				desired: &pb.Subscription{
					Name:   subID.String(),
					Topic:  "projects/test-proj/topics/test-topic",
					Labels: label.GCPLabels(u),
				},
				actual: &pb.Subscription{
					Name:   subID.String(),
					Topic:  "projects/test-proj/topics/test-topic",
					Labels: tc.actualLabels,
				},
			}

			err = adapter.Update(ctx, updateOp)
			mu.Lock()
			gotCalls := patchCalls
			gotLabels := maps.Clone(sentLabels)
			mu.Unlock()

			if tc.wantErrSub != "" {
				if err == nil {
					t.Fatalf("Update() succeeded, want error containing %q", tc.wantErrSub)
				}
				if !strings.Contains(err.Error(), tc.wantErrSub) {
					t.Fatalf("Update() error = %q, want substring %q", err.Error(), tc.wantErrSub)
				}
				if gotCalls != 0 {
					t.Errorf("expected 0 PATCH calls on error, got %d", gotCalls)
				}
				return
			}
			if err != nil {
				t.Fatalf("Update() unexpected error: %v", err)
			}
			if gotCalls != tc.wantPatchCalls {
				t.Fatalf("PATCH calls = %d, want %d", gotCalls, tc.wantPatchCalls)
			}
			if tc.wantPatchCalls > 0 && !maps.Equal(gotLabels, tc.wantLabels) {
				t.Errorf("PATCH labels = %v, want %v", gotLabels, tc.wantLabels)
			}
		})
	}
}
