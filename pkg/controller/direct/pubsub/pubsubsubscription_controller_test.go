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
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	api "cloud.google.com/go/pubsub/v2/apiv1"
	pb "cloud.google.com/go/pubsub/v2/apiv1/pubsubpb"
	"google.golang.org/api/option"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	bigqueryv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/bigquery/v1beta1"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/pubsub/v1beta1"
	storagev1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/storage/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/lifecyclehandler"
)

func boolPtr(b bool) *bool {
	return &b
}

func stringPtr(s string) *string {
	return &s
}

func int32Ptr(v int32) *int32 {
	return &v
}

func TestCloudStorageConfigAvroConfig_ProtoRoundTripAndJSON(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name               string
		avroConfig         *krm.CloudStorageConfigAvroConfig
		wantAvroOneof      bool
		wantWriteMetadata  bool
		wantJSONHasAvro    bool
		wantRoundTripNonNl bool
	}{
		{
			name:               "empty avroConfig object",
			avroConfig:         &krm.CloudStorageConfigAvroConfig{},
			wantAvroOneof:      true,
			wantWriteMetadata:  false,
			wantJSONHasAvro:    true,
			wantRoundTripNonNl: true,
		},
		{
			name:               "avroConfig with writeMetadata false",
			avroConfig:         &krm.CloudStorageConfigAvroConfig{WriteMetadata: boolPtr(false)},
			wantAvroOneof:      true,
			wantWriteMetadata:  false,
			wantJSONHasAvro:    true,
			wantRoundTripNonNl: true,
		},
		{
			name:               "avroConfig with writeMetadata true",
			avroConfig:         &krm.CloudStorageConfigAvroConfig{WriteMetadata: boolPtr(true)},
			wantAvroOneof:      true,
			wantWriteMetadata:  true,
			wantJSONHasAvro:    true,
			wantRoundTripNonNl: true,
		},
		{
			name:               "omitted avroConfig",
			avroConfig:         nil,
			wantAvroOneof:      false,
			wantWriteMetadata:  false,
			wantJSONHasAvro:    false,
			wantRoundTripNonNl: false,
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			spec := &krm.PubSubSubscriptionSpec{
				TopicRef: &krm.PubSubTopicRef{External: "projects/test-project/topics/test-topic"},
				CloudStorageConfig: &krm.CloudStorageConfig{
					BucketRef:   &storagev1beta1.StorageBucketRef{External: "test-bucket"},
					MaxDuration: stringPtr("300s"),
					AvroConfig:  tc.avroConfig,
				},
			}

			mapCtx := &direct.MapContext{}
			gotProto := PubSubSubscriptionSpec_ToProto(mapCtx, spec)
			if mapCtx.Err() != nil {
				t.Fatalf("PubSubSubscriptionSpec_ToProto error: %v", mapCtx.Err())
			}

			gotAvro := gotProto.GetCloudStorageConfig().GetAvroConfig()
			if (gotAvro != nil) != tc.wantAvroOneof {
				t.Fatalf("proto AvroConfig present = %v, want %v", gotAvro != nil, tc.wantAvroOneof)
			}
			if tc.wantAvroOneof && gotAvro.GetWriteMetadata() != tc.wantWriteMetadata {
				t.Errorf("proto WriteMetadata = %v, want %v", gotAvro.GetWriteMetadata(), tc.wantWriteMetadata)
			}

			// Verify REST client protojson serialization preserves empty "avroConfig": {}.
			marshaled, err := (protojson.MarshalOptions{AllowPartial: true, UseEnumNumbers: true}).Marshal(gotProto)
			if err != nil {
				t.Fatalf("protojson.Marshal error: %v", err)
			}
			var raw map[string]any
			if err := json.Unmarshal(marshaled, &raw); err != nil {
				t.Fatalf("json.Unmarshal error: %v", err)
			}
			rawCSC, _ := raw["cloudStorageConfig"].(map[string]any)
			_, hasAvroKey := rawCSC["avroConfig"]
			if hasAvroKey != tc.wantJSONHasAvro {
				t.Fatalf("JSON has avroConfig = %v, want %v (JSON: %s)", hasAvroKey, tc.wantJSONHasAvro, string(marshaled))
			}

			// Verify FromProto round-trip.
			rtCtx := &direct.MapContext{}
			roundTripped := PubSubSubscriptionSpec_FromProto(rtCtx, gotProto)
			if rtCtx.Err() != nil {
				t.Fatalf("PubSubSubscriptionSpec_FromProto error: %v", rtCtx.Err())
			}
			gotRTAvro := roundTripped.CloudStorageConfig.AvroConfig
			if (gotRTAvro != nil) != tc.wantRoundTripNonNl {
				t.Fatalf("round-trip AvroConfig present = %v, want %v", gotRTAvro != nil, tc.wantRoundTripNonNl)
			}
			if tc.wantWriteMetadata && !direct.ValueOf(gotRTAvro.WriteMetadata) {
				t.Errorf("round-trip WriteMetadata = false, want true")
			}
		})
	}
}

func TestCompareSubscription_CloudStorageConfig(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	baseActual := func(csc *pb.CloudStorageConfig, ackDeadline int32) *pb.Subscription {
		return &pb.Subscription{
			Name:                     "projects/test-project/subscriptions/test-sub",
			Topic:                    "projects/test-project/topics/test-topic",
			AckDeadlineSeconds:       ackDeadline,
			MessageRetentionDuration: durationpb.New(604800 * 1e9),
			ExpirationPolicy:         &pb.ExpirationPolicy{Ttl: durationpb.New(2678400 * 1e9)},
			CloudStorageConfig:       csc,
			PushConfig:               &pb.PushConfig{},
		}
	}

	baseDesiredSpec := func(csc *krm.CloudStorageConfig, ackDeadline *int32) *krm.PubSubSubscriptionSpec {
		return &krm.PubSubSubscriptionSpec{
			TopicRef:           &krm.PubSubTopicRef{External: "projects/test-project/topics/test-topic"},
			AckDeadlineSeconds: ackDeadline,
			CloudStorageConfig: csc,
		}
	}

	cases := []struct {
		name          string
		actual        *pb.Subscription
		desiredSpec   *krm.PubSubSubscriptionSpec
		desiredLabels map[string]string
		wantDiff      bool
		wantPaths     []string
		forbidPaths   []string
	}{
		{
			name: "steady state empty avroConfig with live ACTIVE state and clamped ackDeadline converges",
			actual: baseActual(&pb.CloudStorageConfig{
				Bucket:      "test-bucket",
				MaxDuration: durationpb.New(300 * 1e9),
				State:       pb.CloudStorageConfig_ACTIVE,
				OutputFormat: &pb.CloudStorageConfig_AvroConfig_{
					AvroConfig: &pb.CloudStorageConfig_AvroConfig{},
				},
			}, 300),
			desiredSpec: baseDesiredSpec(&krm.CloudStorageConfig{
				BucketRef:   &storagev1beta1.StorageBucketRef{External: "test-bucket"},
				MaxDuration: stringPtr("300s"),
				AvroConfig:  &krm.CloudStorageConfigAvroConfig{},
			}, nil),
			wantDiff: false,
		},
		{
			name: "steady state empty avroConfig with omitted desired maxDuration converges against server 300s default",
			actual: baseActual(&pb.CloudStorageConfig{
				Bucket:      "test-bucket",
				MaxDuration: durationpb.New(300 * 1e9),
				State:       pb.CloudStorageConfig_ACTIVE,
				OutputFormat: &pb.CloudStorageConfig_AvroConfig_{
					AvroConfig: &pb.CloudStorageConfig_AvroConfig{},
				},
			}, 300),
			desiredSpec: baseDesiredSpec(&krm.CloudStorageConfig{
				BucketRef:  &storagev1beta1.StorageBucketRef{External: "test-bucket"},
				AvroConfig: &krm.CloudStorageConfigAvroConfig{},
			}, nil),
			wantDiff: false,
		},
		{
			name: "steady state explicit ackDeadlineSeconds lower than maxDuration converges against server-clamped ackDeadline",
			actual: baseActual(&pb.CloudStorageConfig{
				Bucket:      "test-bucket",
				MaxDuration: durationpb.New(400 * 1e9),
				State:       pb.CloudStorageConfig_ACTIVE,
				OutputFormat: &pb.CloudStorageConfig_AvroConfig_{
					AvroConfig: &pb.CloudStorageConfig_AvroConfig{},
				},
			}, 400),
			desiredSpec: baseDesiredSpec(&krm.CloudStorageConfig{
				BucketRef:   &storagev1beta1.StorageBucketRef{External: "test-bucket"},
				MaxDuration: stringPtr("400s"),
				AvroConfig:  &krm.CloudStorageConfigAvroConfig{WriteMetadata: boolPtr(false)},
			}, int32Ptr(300)),
			wantDiff: false,
		},
		{
			name: "steady state omitted avroConfig with live TextConfig and ACTIVE state converges",
			actual: baseActual(&pb.CloudStorageConfig{
				Bucket:      "test-bucket",
				MaxDuration: durationpb.New(300 * 1e9),
				State:       pb.CloudStorageConfig_ACTIVE,
				OutputFormat: &pb.CloudStorageConfig_TextConfig_{
					TextConfig: &pb.CloudStorageConfig_TextConfig{},
				},
			}, 300),
			desiredSpec: baseDesiredSpec(&krm.CloudStorageConfig{
				BucketRef:   &storagev1beta1.StorageBucketRef{External: "test-bucket"},
				MaxDuration: stringPtr("300s"),
			}, int32Ptr(300)),
			wantDiff: false,
		},
		{
			name: "omitted avroConfig adopts live AvroConfig without spurious diff",
			actual: baseActual(&pb.CloudStorageConfig{
				Bucket:      "test-bucket",
				MaxDuration: durationpb.New(300 * 1e9),
				State:       pb.CloudStorageConfig_ACTIVE,
				OutputFormat: &pb.CloudStorageConfig_AvroConfig_{
					AvroConfig: &pb.CloudStorageConfig_AvroConfig{},
				},
			}, 300),
			desiredSpec: baseDesiredSpec(&krm.CloudStorageConfig{
				BucketRef:   &storagev1beta1.StorageBucketRef{External: "test-bucket"},
				MaxDuration: stringPtr("300s"),
			}, int32Ptr(300)),
			wantDiff: false,
		},
		{
			name: "out-of-band drift from empty avroConfig to textConfig triggers cloud_storage_config update",
			actual: baseActual(&pb.CloudStorageConfig{
				Bucket:      "test-bucket",
				MaxDuration: durationpb.New(300 * 1e9),
				State:       pb.CloudStorageConfig_ACTIVE,
				OutputFormat: &pb.CloudStorageConfig_TextConfig_{
					TextConfig: &pb.CloudStorageConfig_TextConfig{},
				},
			}, 300),
			desiredSpec: baseDesiredSpec(&krm.CloudStorageConfig{
				BucketRef:   &storagev1beta1.StorageBucketRef{External: "test-bucket"},
				MaxDuration: stringPtr("300s"),
				AvroConfig:  &krm.CloudStorageConfigAvroConfig{},
			}, int32Ptr(300)),
			wantDiff:  true,
			wantPaths: []string{"cloud_storage_config"},
		},
		{
			name: "update writeMetadata true to false triggers cloud_storage_config update",
			actual: baseActual(&pb.CloudStorageConfig{
				Bucket:      "test-bucket",
				MaxDuration: durationpb.New(300 * 1e9),
				State:       pb.CloudStorageConfig_ACTIVE,
				OutputFormat: &pb.CloudStorageConfig_AvroConfig_{
					AvroConfig: &pb.CloudStorageConfig_AvroConfig{WriteMetadata: true},
				},
			}, 300),
			desiredSpec: baseDesiredSpec(&krm.CloudStorageConfig{
				BucketRef:   &storagev1beta1.StorageBucketRef{External: "test-bucket"},
				MaxDuration: stringPtr("300s"),
				AvroConfig:  &krm.CloudStorageConfigAvroConfig{WriteMetadata: boolPtr(false)},
			}, int32Ptr(300)),
			wantDiff:  true,
			wantPaths: []string{"cloud_storage_config"},
		},
		{
			name: "updating ackDeadlineSeconds above maxDuration triggers ack_deadline_seconds update",
			actual: baseActual(&pb.CloudStorageConfig{
				Bucket:      "test-bucket",
				MaxDuration: durationpb.New(400 * 1e9),
				State:       pb.CloudStorageConfig_ACTIVE,
				OutputFormat: &pb.CloudStorageConfig_AvroConfig_{
					AvroConfig: &pb.CloudStorageConfig_AvroConfig{},
				},
			}, 400),
			desiredSpec: baseDesiredSpec(&krm.CloudStorageConfig{
				BucketRef:   &storagev1beta1.StorageBucketRef{External: "test-bucket"},
				MaxDuration: stringPtr("400s"),
				AvroConfig:  &krm.CloudStorageConfigAvroConfig{},
			}, int32Ptr(500)),
			wantDiff:  true,
			wantPaths: []string{"ack_deadline_seconds"},
		},
		{
			name: "reducing ackDeadlineSeconds from 600 to 300 with maxDuration 400s triggers both updates",
			actual: baseActual(&pb.CloudStorageConfig{
				Bucket:      "test-bucket",
				MaxDuration: durationpb.New(600 * 1e9),
				State:       pb.CloudStorageConfig_ACTIVE,
				OutputFormat: &pb.CloudStorageConfig_AvroConfig_{
					AvroConfig: &pb.CloudStorageConfig_AvroConfig{WriteMetadata: true},
				},
			}, 600),
			desiredSpec: baseDesiredSpec(&krm.CloudStorageConfig{
				BucketRef:   &storagev1beta1.StorageBucketRef{External: "test-bucket"},
				MaxDuration: stringPtr("400s"),
				AvroConfig:  &krm.CloudStorageConfigAvroConfig{WriteMetadata: boolPtr(false)},
			}, int32Ptr(300)),
			wantDiff:  true,
			wantPaths: []string{"ack_deadline_seconds", "cloud_storage_config"},
		},
		{
			name: "maxDuration exceeding MaxInt32 does not overflow ackDeadlineSeconds",
			actual: baseActual(&pb.CloudStorageConfig{
				Bucket:      "test-bucket",
				MaxDuration: durationpb.New(300 * 1e9),
				State:       pb.CloudStorageConfig_ACTIVE,
				OutputFormat: &pb.CloudStorageConfig_AvroConfig_{
					AvroConfig: &pb.CloudStorageConfig_AvroConfig{},
				},
			}, 300),
			desiredSpec: baseDesiredSpec(&krm.CloudStorageConfig{
				BucketRef:   &storagev1beta1.StorageBucketRef{External: "test-bucket"},
				MaxDuration: stringPtr(fmt.Sprintf("%ds", int64(math.MaxInt32)+100)),
				AvroConfig:  &krm.CloudStorageConfigAvroConfig{},
			}, int32Ptr(300)),
			wantDiff:    true,
			wantPaths:   []string{"cloud_storage_config"},
			forbidPaths: []string{"ack_deadline_seconds"},
		},
		{
			name: "label change triggers labels update",
			actual: baseActual(&pb.CloudStorageConfig{
				Bucket:      "test-bucket",
				MaxDuration: durationpb.New(300 * 1e9),
				State:       pb.CloudStorageConfig_ACTIVE,
				OutputFormat: &pb.CloudStorageConfig_AvroConfig_{
					AvroConfig: &pb.CloudStorageConfig_AvroConfig{},
				},
			}, 300),
			desiredSpec: baseDesiredSpec(&krm.CloudStorageConfig{
				BucketRef:   &storagev1beta1.StorageBucketRef{External: "test-bucket"},
				MaxDuration: stringPtr("300s"),
				AvroConfig:  &krm.CloudStorageConfigAvroConfig{},
			}, nil),
			desiredLabels: map[string]string{"env": "prod"},
			wantDiff:      true,
			wantPaths:     []string{"labels"},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			diffs, mask, err := compareSubscription(ctx, tc.desiredSpec, tc.desiredLabels, tc.actual)
			if err != nil {
				t.Fatalf("compareSubscription error: %v", err)
			}
			if diffs.HasDiff() != tc.wantDiff {
				t.Fatalf("HasDiff() = %v, want %v (mask paths: %v)", diffs.HasDiff(), tc.wantDiff, mask.GetPaths())
			}
			if tc.wantDiff {
				for _, p := range tc.wantPaths {
					if !slices.Contains(mask.GetPaths(), p) {
						t.Errorf("updateMask paths %v missing %q", mask.GetPaths(), p)
					}
				}
				for _, p := range tc.forbidPaths {
					if slices.Contains(mask.GetPaths(), p) {
						t.Errorf("updateMask paths %v unexpectedly contains %q", mask.GetPaths(), p)
					}
				}
			} else if len(mask.GetPaths()) != 0 {
				t.Errorf("expected empty updateMask paths, got %v", mask.GetPaths())
			}
		})
	}
}

func TestPubSubSubscriptionAdapter_CloudStorageEmptyAvroConfigRESTLifecycle(t *testing.T) {
	ctx := context.Background()

	var (
		mu         sync.Mutex
		stored     *pb.Subscription
		putCount   int
		patchCount int
	)

	applyServerDefaults := func(sub *pb.Subscription) {
		sub.State = pb.Subscription_ACTIVE
		if sub.AckDeadlineSeconds == 0 {
			sub.AckDeadlineSeconds = 10
		}
		if sub.ExpirationPolicy == nil {
			sub.ExpirationPolicy = &pb.ExpirationPolicy{Ttl: durationpb.New(3600 * 24 * 31 * 1e9)}
		}
		if sub.MessageRetentionDuration == nil {
			sub.MessageRetentionDuration = durationpb.New(3600 * 24 * 7 * 1e9)
		}
		if sub.CloudStorageConfig != nil {
			sub.CloudStorageConfig.State = pb.CloudStorageConfig_ACTIVE
			if sub.CloudStorageConfig.OutputFormat == nil {
				sub.CloudStorageConfig.OutputFormat = &pb.CloudStorageConfig_TextConfig_{
					TextConfig: &pb.CloudStorageConfig_TextConfig{},
				}
			}
			if sub.CloudStorageConfig.MaxDuration == nil {
				sub.CloudStorageConfig.MaxDuration = durationpb.New(300 * 1e9)
			}
			if int64(sub.AckDeadlineSeconds) < sub.CloudStorageConfig.MaxDuration.Seconds {
				sub.AckDeadlineSeconds = int32(sub.CloudStorageConfig.MaxDuration.Seconds)
			}
		}
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		body, _ := io.ReadAll(r.Body)
		marshalOpts := protojson.MarshalOptions{UseEnumNumbers: true}
		unmarshalOpts := protojson.UnmarshalOptions{DiscardUnknown: true}

		switch r.Method {
		case http.MethodPut:
			putCount++
			reqSub := &pb.Subscription{}
			if err := unmarshalOpts.Unmarshal(body, reqSub); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			stored = proto.CloneOf(reqSub)
			applyServerDefaults(stored)
			out, _ := marshalOpts.Marshal(stored)
			_, _ = w.Write(out)

		case http.MethodGet:
			if stored == nil {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"error":{"code":404,"message":"not found","status":"NOT_FOUND"}}`))
				return
			}
			out, _ := marshalOpts.Marshal(stored)
			_, _ = w.Write(out)

		case http.MethodPatch:
			patchCount++
			req := &pb.UpdateSubscriptionRequest{}
			if err := unmarshalOpts.Unmarshal(body, req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if stored == nil {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			updated := proto.CloneOf(stored)
			for _, p := range req.GetUpdateMask().GetPaths() {
				switch p {
				case "cloud_storage_config", "cloudStorageConfig":
					updated.CloudStorageConfig = proto.CloneOf(req.GetSubscription().GetCloudStorageConfig())
				case "ack_deadline_seconds", "ackDeadlineSeconds":
					updated.AckDeadlineSeconds = req.GetSubscription().GetAckDeadlineSeconds()
				}
			}
			applyServerDefaults(updated)
			stored = updated
			out, _ := marshalOpts.Marshal(stored)
			_, _ = w.Write(out)

		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()

	gcpClient, err := api.NewSubscriptionAdminRESTClient(
		ctx,
		option.WithEndpoint(srv.URL),
		option.WithHTTPClient(srv.Client()),
		option.WithoutAuthentication(),
	)
	if err != nil {
		t.Fatalf("NewSubscriptionAdminRESTClient failed: %v", err)
	}
	defer gcpClient.Close()

	u := &unstructured.Unstructured{
		Object: map[string]any{
			"apiVersion": "pubsub.cnrm.cloud.google.com/v1beta1",
			"kind":       "PubSubSubscription",
			"metadata": map[string]any{
				"name":      "test-sub",
				"namespace": "default",
			},
		},
	}
	scheme := runtime.NewScheme()
	kubeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(u).WithStatusSubresource(u).Build()
	id := &krm.PubSubSubscriptionIdentity{
		Project:      "test-project",
		Subscription: "test-sub",
	}

	buildDesired := func(avro *krm.CloudStorageConfigAvroConfig) (*krm.PubSubSubscriptionSpec, *pb.Subscription) {
		spec := &krm.PubSubSubscriptionSpec{
			TopicRef: &krm.PubSubTopicRef{External: "projects/test-project/topics/test-topic"},
			CloudStorageConfig: &krm.CloudStorageConfig{
				BucketRef:   &storagev1beta1.StorageBucketRef{External: "test-bucket"},
				MaxDuration: stringPtr("300s"),
				AvroConfig:  avro,
			},
		}
		mapCtx := &direct.MapContext{}
		desired := PubSubSubscriptionSpec_ToProto(mapCtx, spec)
		if mapCtx.Err() != nil {
			t.Fatalf("ToProto error: %v", mapCtx.Err())
		}
		return spec, desired
	}

	initSpec, initDesired := buildDesired(&krm.CloudStorageConfigAvroConfig{})
	adapter := &pubSubSubscriptionAdapter{
		gcpClient:  gcpClient,
		id:         id,
		desired:    initDesired,
		desiredKRM: initSpec,
	}

	// 1. Create with empty avroConfig: {}.
	createOp := directbase.NewCreateOperation(lifecyclehandler.LifecycleHandler{}, kubeClient, u)
	if err := adapter.Create(ctx, createOp); err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	mu.Lock()
	if stored.GetCloudStorageConfig().GetAvroConfig() == nil {
		mu.Unlock()
		t.Fatalf("server lost empty AvroConfig on Create")
	}
	mu.Unlock()

	// 2. Steady-state Find + Update must issue zero PATCH requests.
	found, err := adapter.Find(ctx)
	if err != nil || !found {
		t.Fatalf("Find() = (%v, %v), want (true, nil)", found, err)
	}
	updateOp := directbase.NewUpdateOperation(lifecyclehandler.LifecycleHandler{}, kubeClient, u)
	if err := adapter.Update(ctx, updateOp); err != nil {
		t.Fatalf("steady-state Update failed: %v", err)
	}
	mu.Lock()
	if patchCount != 0 {
		mu.Unlock()
		t.Fatalf("steady-state Update sent %d PATCHes, want 0", patchCount)
	}

	// 3. Simulate out-of-band drift to textConfig: {}.
	stored.CloudStorageConfig.OutputFormat = &pb.CloudStorageConfig_TextConfig_{
		TextConfig: &pb.CloudStorageConfig_TextConfig{},
	}
	mu.Unlock()

	found, err = adapter.Find(ctx)
	if err != nil || !found {
		t.Fatalf("Find after drift = (%v, %v), want (true, nil)", found, err)
	}
	if err := adapter.Update(ctx, updateOp); err != nil {
		t.Fatalf("drift-recovery Update failed: %v", err)
	}
	mu.Lock()
	if patchCount != 1 {
		mu.Unlock()
		t.Fatalf("drift-recovery Update sent %d PATCHes, want 1", patchCount)
	}
	if stored.GetCloudStorageConfig().GetAvroConfig() == nil || stored.GetCloudStorageConfig().GetTextConfig() != nil {
		mu.Unlock()
		t.Fatalf("drift-recovery Update did not restore AvroConfig: %+v", stored.GetCloudStorageConfig())
	}
	mu.Unlock()

	// Verify convergence after drift recovery.
	if _, err := adapter.Find(ctx); err != nil {
		t.Fatalf("Find after drift recovery failed: %v", err)
	}
	if err := adapter.Update(ctx, updateOp); err != nil {
		t.Fatalf("post-recovery Update failed: %v", err)
	}
	mu.Lock()
	if patchCount != 1 {
		mu.Unlock()
		t.Fatalf("post-recovery steady-state Update sent extra PATCH (total %d, want 1)", patchCount)
	}
	mu.Unlock()

	// 4. Update writeMetadata true -> false preserves AvroConfig.
	adapter.desiredKRM, adapter.desired = buildDesired(&krm.CloudStorageConfigAvroConfig{WriteMetadata: boolPtr(true)})
	if _, err := adapter.Find(ctx); err != nil {
		t.Fatalf("Find before true update failed: %v", err)
	}
	if err := adapter.Update(ctx, updateOp); err != nil {
		t.Fatalf("Update to writeMetadata=true failed: %v", err)
	}

	adapter.desiredKRM, adapter.desired = buildDesired(&krm.CloudStorageConfigAvroConfig{WriteMetadata: boolPtr(false)})
	if _, err := adapter.Find(ctx); err != nil {
		t.Fatalf("Find before false update failed: %v", err)
	}
	if err := adapter.Update(ctx, updateOp); err != nil {
		t.Fatalf("Update to writeMetadata=false failed: %v", err)
	}
	mu.Lock()
	if stored.GetCloudStorageConfig().GetAvroConfig() == nil || stored.GetCloudStorageConfig().GetAvroConfig().GetWriteMetadata() {
		mu.Unlock()
		t.Fatalf("Update to writeMetadata=false did not preserve AvroConfig{WriteMetadata:false}: %+v", stored.GetCloudStorageConfig())
	}

	// 5. Simulate out-of-band delete and recreate with empty avroConfig: {}.
	stored = nil
	mu.Unlock()

	adapter.desiredKRM, adapter.desired = buildDesired(&krm.CloudStorageConfigAvroConfig{})
	found, err = adapter.Find(ctx)
	if err != nil || found {
		t.Fatalf("Find after OOB delete = (%v, %v), want (false, nil)", found, err)
	}
	if err := adapter.Create(ctx, createOp); err != nil {
		t.Fatalf("Recreate failed: %v", err)
	}
	mu.Lock()
	if putCount != 2 {
		mu.Unlock()
		t.Fatalf("putCount = %d, want 2", putCount)
	}
	if stored.GetCloudStorageConfig().GetAvroConfig() == nil {
		mu.Unlock()
		t.Fatalf("recreated subscription lost empty AvroConfig: %+v", stored.GetCloudStorageConfig())
	}
	mu.Unlock()
}

func TestNormalizeSubscriptionReferences(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	kubeClient := fake.NewClientBuilder().WithScheme(runtime.NewScheme()).Build()

	t.Run("cloudStorageConfig bucketRef formats normalize to bare bucket name", func(t *testing.T) {
		t.Parallel()
		for _, in := range []string{
			"projects/test-project/buckets/my-bucket",
			"gs://my-bucket",
			"my-bucket",
		} {
			obj := &krm.PubSubSubscription{
				Spec: krm.PubSubSubscriptionSpec{
					TopicRef: &krm.PubSubTopicRef{External: "test-topic"},
					CloudStorageConfig: &krm.CloudStorageConfig{
						BucketRef: &storagev1beta1.StorageBucketRef{External: in},
					},
				},
			}
			if err := normalizeSubscriptionReferences(ctx, kubeClient, obj, "test-project"); err != nil {
				t.Fatalf("normalizeSubscriptionReferences(%q) failed: %v", in, err)
			}
			if got := obj.Spec.CloudStorageConfig.BucketRef.External; got != "my-bucket" {
				t.Errorf("input %q: got bucket %q, want %q", in, got, "my-bucket")
			}
			if got := obj.Spec.TopicRef.External; got != "projects/test-project/topics/test-topic" {
				t.Errorf("input %q: got topic %q, want %q", in, got, "projects/test-project/topics/test-topic")
			}
		}
	})

	t.Run("bigqueryConfig tableRef formats normalize to dot-delimited table path", func(t *testing.T) {
		t.Parallel()
		for _, in := range []string{
			"projects/other-project/datasets/my_dataset/tables/my_table",
			"other-project.my_dataset.my_table",
			"other-project:my_dataset.my_table",
		} {
			obj := &krm.PubSubSubscription{
				Spec: krm.PubSubSubscriptionSpec{
					TopicRef: &krm.PubSubTopicRef{External: "projects/test-project/topics/test-topic"},
					BigqueryConfig: &krm.BigQueryConfig{
						TableRef: &bigqueryv1beta1.BigQueryTableRef{External: in},
					},
				},
			}
			if err := normalizeSubscriptionReferences(ctx, kubeClient, obj, "test-project"); err != nil {
				t.Fatalf("normalizeSubscriptionReferences(%q) failed: %v", in, err)
			}
			if got := obj.Spec.BigqueryConfig.TableRef.External; got != "other-project.my_dataset.my_table" {
				t.Errorf("input %q: got table %q, want %q", in, got, "other-project.my_dataset.my_table")
			}
		}
	})
}
