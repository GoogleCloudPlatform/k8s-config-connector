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

// +tool:controller
// proto.service: google.pubsub.v1.Subscriber
// proto.message: google.pubsub.v1.Subscription
// crd.type: PubSubSubscription
// crd.version: v1beta1

package pubsub

import (
	"context"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	api "cloud.google.com/go/pubsub/v2/apiv1"
	pb "cloud.google.com/go/pubsub/v2/apiv1/pubsubpb"

	"google.golang.org/api/option"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"

	bigqueryv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/bigquery/v1beta1"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/pubsub/v1beta1"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	storagev1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/storage/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/label"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
)

func init() {
	registry.RegisterModel(krm.PubSubSubscriptionGVK, NewSubscriptionModel)
}

func NewSubscriptionModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &SubscriptionModel{config: *config}, nil
}

var _ directbase.Model = &SubscriptionModel{}

type SubscriptionModel struct {
	config config.ControllerConfig
}

func (m *SubscriptionModel) client(ctx context.Context, projectID string) (*api.SubscriptionAdminClient, error) {
	var opts []option.ClientOption

	config := m.config

	opts, err := config.RESTClientOptions()
	if err != nil {
		return nil, err
	}

	gcpClient, err := api.NewSubscriptionAdminRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building pubsub subscriber client: %w", err)
	}

	return gcpClient, err
}

func (m *SubscriptionModel) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.PubSubSubscription{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}

	projectID, err := refs.ResolveProjectID(ctx, reader, obj)
	if err != nil {
		return nil, err
	}

	if err := normalizeSubscriptionReferences(ctx, reader, obj, projectID); err != nil {
		return nil, err
	}

	id, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	subscriptionId := id.(*krm.PubSubSubscriptionIdentity)

	gcpClient, err := m.client(ctx, subscriptionId.Project)
	if err != nil {
		return nil, err
	}

	mapCtx := &direct.MapContext{}
	desired := PubSubSubscriptionSpec_ToProto(mapCtx, &obj.Spec)
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}

	desired.Labels = label.GCPLabels(obj)

	return &pubSubSubscriptionAdapter{
		gcpClient:  gcpClient,
		id:         subscriptionId,
		desired:    desired,
		desiredKRM: &obj.Spec,
	}, nil
}

func (m *SubscriptionModel) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	// TODO: Support URLs
	return nil, nil
}

type pubSubSubscriptionAdapter struct {
	gcpClient  *api.SubscriptionAdminClient
	id         *krm.PubSubSubscriptionIdentity
	desired    *pb.Subscription
	desiredKRM *krm.PubSubSubscriptionSpec
	actual     *pb.Subscription
}

var _ directbase.Adapter = &pubSubSubscriptionAdapter{}

func (a *pubSubSubscriptionAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.Info("getting pubsub subscription", "name", a.id)

	req := &pb.GetSubscriptionRequest{Subscription: a.id.String()}
	actual, err := a.gcpClient.GetSubscription(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting pubsub subscription %q from gcp: %w", a.id.String(), err)
	}

	a.actual = actual
	return true, nil
}

func (a *pubSubSubscriptionAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.Info("creating pubsub subscription", "name", a.id)

	desired := proto.CloneOf(a.desired)
	desired.Name = a.id.String()

	created, err := a.gcpClient.CreateSubscription(ctx, desired)
	if err != nil {
		return fmt.Errorf("creating pubsub subscription %s: %w", a.id.String(), err)
	}
	log.Info("successfully created pubsub subscription in gcp", "name", a.id)

	// CreateSubscription is eventually consistent. Poll GetSubscription for a sensible amount of time
	// (up to 2 minutes total, with backoff starting at 1 second and growing linearly by 1 second up to 10 seconds).
	pollCtx, pollCancel := context.WithTimeout(ctx, 2*time.Minute)
	defer pollCancel()

	backoff := 1 * time.Second
	for {
		req := &pb.GetSubscriptionRequest{Subscription: a.id.String()}
		_, err := a.gcpClient.GetSubscription(pollCtx, req)
		if err == nil {
			break
		}
		if direct.IsNotFound(err) {
			log.V(2).Info("subscription not found yet during eventual consistency check, retrying", "name", a.id, "backoff", backoff)
		} else {
			log.V(2).Info("error getting subscription during eventual consistency check, retrying", "name", a.id, "error", err, "backoff", backoff)
		}

		select {
		case <-pollCtx.Done():
			return fmt.Errorf("subscription %s created but timed out waiting for it to become visible: %w", a.id.String(), pollCtx.Err())
		case <-time.After(backoff):
		}

		backoff += 1 * time.Second
		if backoff > 10*time.Second {
			backoff = 10 * time.Second
		}
	}

	return a.updateStatus(ctx, createOp, created)
}

func (a *pubSubSubscriptionAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating pubsub subscription", "name", a.id)

	desired := proto.CloneOf(a.desired)
	desired.Name = a.id.String()

	diffs, updateMask, err := compareSubscription(ctx, a.desiredKRM, desired.Labels, a.actual)
	if err != nil {
		return err
	}

	if !diffs.HasDiff() {
		log.V(2).Info("no diff detected for pubsub subscription", "name", a.id)
		return a.updateStatus(ctx, updateOp, a.actual)
	}

	diffs.Object = updateOp.GetUnstructured()
	structuredreporting.ReportDiff(ctx, diffs)

	req := &pb.UpdateSubscriptionRequest{
		Subscription: desired,
		UpdateMask:   updateMask,
	}

	updatedSubscription, err := a.gcpClient.UpdateSubscription(ctx, req)
	if err != nil {
		return fmt.Errorf("updating pubsub subscription %s: %w", a.id, err)
	}
	log.V(2).Info("successfully updated pubsub subscription", "name", a.id)

	return a.updateStatus(ctx, updateOp, updatedSubscription)
}

func (a *pubSubSubscriptionAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.Info("deleting pubsub subscription", "name", a.id)

	req := &pb.DeleteSubscriptionRequest{Subscription: a.id.String()}
	err := a.gcpClient.DeleteSubscription(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("deleting pubsub subscription %s: %w", a.id, err)
	}
	log.Info("successfully deleted pubsub subscription", "name", a.id)

	return true, nil
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *pubSubSubscriptionAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.PubSubSubscription{}
	mapCtx := &direct.MapContext{}
	obj.Spec = *PubSubSubscriptionSpec_FromProto(mapCtx, a.actual)
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}

	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.Subscription)
	u.SetGroupVersionKind(krm.PubSubSubscriptionGVK)

	return u, nil
}

func compareSubscription(ctx context.Context, desiredKRM *krm.PubSubSubscriptionSpec, desiredLabels map[string]string, actual *pb.Subscription) (*structuredreporting.Diff, *fieldmaskpb.FieldMask, error) {
	diffRes, err := common.CompareSpecifiedSpec(
		ctx,
		desiredKRM,
		actual,
		PubSubSubscriptionSpec_FromProto,
		PubSubSubscriptionSpec_ToProto,
		func(ctx context.Context, obj *pb.Subscription) error {
			// Pub/Sub clamps ack_deadline_seconds up to cloud_storage_config.max_duration
			// when both are set and ack_deadline_seconds < max_duration.
			if obj.CloudStorageConfig != nil && obj.CloudStorageConfig.MaxDuration != nil {
				if secs := obj.CloudStorageConfig.MaxDuration.Seconds; secs > 0 && secs <= math.MaxInt32 && int64(obj.AckDeadlineSeconds) < secs {
					obj.AckDeadlineSeconds = int32(secs)
				}
			}
			return nil
		},
		common.WithSortAllListFields(), // update masks are per top-level field (omit WithFineGrained)
	)
	if err != nil {
		return nil, nil, err
	}

	diffs := diffRes.Diff
	updateMask := diffRes.FieldMask
	if !maps.Equal(actual.GetLabels(), desiredLabels) {
		if updateMask == nil {
			updateMask = &fieldmaskpb.FieldMask{}
		}
		updateMask.Paths = append(updateMask.Paths, "labels")
		if diffs == nil {
			diffs = &structuredreporting.Diff{
				Controller: k8s.ReconcilerTypeDirect,
			}
		}
		diffs.AddField("labels", actual.GetLabels(), desiredLabels)
		slices.SortFunc(diffs.Fields, func(a, b structuredreporting.DiffField) int {
			return strings.Compare(a.ID, b.ID)
		})
	}
	if updateMask != nil {
		slices.Sort(updateMask.Paths)
	}
	return diffs, updateMask, nil
}

func normalizeSubscriptionReferences(ctx context.Context, reader client.Reader, obj *krm.PubSubSubscription, projectID string) error {
	// Support backward compatibility for legacy short-form topic external references.
	// We dynamically qualify the short name with the subscription's own project context
	// before invoking standard reference normalization.
	if obj.Spec.TopicRef != nil && obj.Spec.TopicRef.External != "" && !strings.Contains(obj.Spec.TopicRef.External, "/") {
		obj.Spec.TopicRef.External = "projects/" + projectID + "/topics/" + obj.Spec.TopicRef.External
	}

	// Support backward compatibility for legacy short-form dead letter topic external references.
	// We dynamically qualify the short name with the subscription's own project context
	// before invoking standard reference normalization.
	if obj.Spec.DeadLetterPolicy != nil && obj.Spec.DeadLetterPolicy.DeadLetterTopicRef != nil && obj.Spec.DeadLetterPolicy.DeadLetterTopicRef.External != "" && !strings.Contains(obj.Spec.DeadLetterPolicy.DeadLetterTopicRef.External, "/") {
		obj.Spec.DeadLetterPolicy.DeadLetterTopicRef.External = "projects/" + projectID + "/topics/" + obj.Spec.DeadLetterPolicy.DeadLetterTopicRef.External
	}

	// Support backward compatibility for legacy bare bucket name external references.
	if obj.Spec.CloudStorageConfig != nil && obj.Spec.CloudStorageConfig.BucketRef != nil && obj.Spec.CloudStorageConfig.BucketRef.External != "" && !strings.Contains(obj.Spec.CloudStorageConfig.BucketRef.External, "/") {
		obj.Spec.CloudStorageConfig.BucketRef.External = "projects/" + projectID + "/buckets/" + obj.Spec.CloudStorageConfig.BucketRef.External
	}

	// Support backward compatibility for legacy BigQuery table external references
	// in "{projectId}.{datasetId}.{tableId}" or "{projectId}:{datasetId}.{tableId}" format.
	if obj.Spec.BigqueryConfig != nil && obj.Spec.BigqueryConfig.TableRef != nil && obj.Spec.BigqueryConfig.TableRef.External != "" && !strings.Contains(obj.Spec.BigqueryConfig.TableRef.External, "/") {
		normalized := strings.Replace(obj.Spec.BigqueryConfig.TableRef.External, ":", ".", 1)
		if parts := strings.Split(normalized, "."); len(parts) == 3 && parts[0] != "" && parts[1] != "" && parts[2] != "" {
			obj.Spec.BigqueryConfig.TableRef.External = fmt.Sprintf("projects/%s/datasets/%s/tables/%s", parts[0], parts[1], parts[2])
		}
	}

	// Always call common.NormalizeReferences to resolve any resource references:
	if err := common.NormalizeReferences(ctx, reader, obj, nil); err != nil {
		return fmt.Errorf("normalizing references: %w", err)
	}

	// Pub/Sub CloudStorageConfig.bucket expects the bare bucket name without any
	// "projects/{project}/buckets/" or "gs://" prefix.
	if obj.Spec.CloudStorageConfig != nil && obj.Spec.CloudStorageConfig.BucketRef != nil && obj.Spec.CloudStorageConfig.BucketRef.External != "" {
		bucketID := &storagev1beta1.StorageBucketIdentity{}
		if err := bucketID.FromExternal(obj.Spec.CloudStorageConfig.BucketRef.External); err != nil {
			return fmt.Errorf("parsing cloudStorageConfig.bucketRef: %w", err)
		}
		obj.Spec.CloudStorageConfig.BucketRef.External = bucketID.Bucket
	}

	// Pub/Sub BigQueryConfig.table expects the "{projectId}.{datasetId}.{tableId}" format.
	if obj.Spec.BigqueryConfig != nil && obj.Spec.BigqueryConfig.TableRef != nil && obj.Spec.BigqueryConfig.TableRef.External != "" {
		tableID := &bigqueryv1beta1.BigQueryTableIdentity{}
		if err := tableID.FromExternal(obj.Spec.BigqueryConfig.TableRef.External); err != nil {
			return fmt.Errorf("parsing bigqueryConfig.tableRef: %w", err)
		}
		obj.Spec.BigqueryConfig.TableRef.External = fmt.Sprintf("%s.%s.%s", tableID.Project, tableID.Dataset, tableID.Table)
	}

	return nil
}

func (a *pubSubSubscriptionAdapter) updateStatus(ctx context.Context, op directbase.Operation, latest *pb.Subscription) error {
	status := &krm.PubSubSubscriptionStatus{}
	return op.UpdateStatus(ctx, status, nil)
}
