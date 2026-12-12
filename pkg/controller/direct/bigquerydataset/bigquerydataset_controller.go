// Copyright 2024 Google LLC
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

package bigquerydataset

import (
	"context"
	"fmt"
	"maps"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/bigquery/v1beta1"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/label"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	bigqueryv2 "google.golang.org/api/bigquery/v2"
	"google.golang.org/api/option"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	ctrlName               = "bigquery-controller"
	serviceDomain          = "//bigquery.googleapis.com"
	replicaMetadataView    = "BASIC_REPLICA_METADATA_VIEW"
	deleteContentsOnDelete = "cnrm.cloud.google.com/delete-contents-on-destroy"
)

func init() {
	registry.RegisterModel(krm.BigQueryDatasetGVK, NewModel)
}

func NewModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &model{config: *config}, nil
}

var _ directbase.Model = &model{}

type model struct {
	config config.ControllerConfig
}

func (m *model) datasetsService(ctx context.Context) (*bigqueryv2.DatasetsService, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpService, err := bigqueryv2.NewService(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building BigQuery Dataset client: %w", err)
	}
	return gcpService.Datasets, nil
}

func (m *model) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.BigQueryDataset{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}

	// Always call common.NormalizeReferences to resolve references
	if err := common.NormalizeReferences(ctx, reader, obj, nil); err != nil {
		return nil, fmt.Errorf("normalizing references: %w", err)
	}

	identity, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	id := identity.(*krm.DatasetIdentity)

	projectID := id.Project
	if projectID == "" {
		return nil, fmt.Errorf("cannot resolve project ID")
	}

	// Get BigQuery REST v2 DatasetsService client
	gcpService, err := m.datasetsService(ctx)
	if err != nil {
		return nil, err
	}
	return &Adapter{
		id:         id,
		gcpService: gcpService,
		desired:    obj,
		reader:     reader,
	}, nil
}

func (m *model) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	// TODO: Support URLs
	return nil, nil
}

type Adapter struct {
	id         *krm.DatasetIdentity
	gcpService *bigqueryv2.DatasetsService
	desired    *krm.BigQueryDataset
	actual     *bigqueryv2.Dataset
	reader     client.Reader
}

var _ directbase.Adapter = &Adapter{}

// needsReplicaMetadata returns true only when cross-region replication or a failover
// reservation is configured in spec or already observed in status. Non-replicated
// datasets skip the datasetView query parameter to preserve wire compatibility.
func needsReplicaMetadata(desired *krm.BigQueryDataset) bool {
	if desired == nil {
		return false
	}
	if len(desired.Spec.Replicas) > 0 {
		return true
	}
	if direct.ValueOf(desired.Spec.FailoverReservationID) != "" {
		return true
	}
	if direct.ValueOf(desired.Status.PrimaryLocation) != "" {
		return true
	}
	if desired.Status.ObservedState != nil && len(desired.Status.ObservedState.Replicas) > 0 {
		return true
	}
	return false
}

func (a *Adapter) getDataset(ctx context.Context) (*bigqueryv2.Dataset, error) {
	getCall := a.gcpService.Get(a.id.Project, a.id.Dataset).Context(ctx)
	if needsReplicaMetadata(a.desired) {
		getCall.DatasetView(replicaMetadataView)
	}
	return getCall.Do()
}

func (a *Adapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting BigQueryDataset", "name", a.id.String())

	dataset, err := a.getDataset(ctx)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting BigQueryDataset %q: %w", a.id.String(), err)
	}
	a.actual = dataset
	return true, nil
}

func (a *Adapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating Dataset", "name", a.id.String())
	mapCtx := &direct.MapContext{}

	desiredDataset := BigQueryDatasetSpec_ToProto(mapCtx, &a.desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	normalizeReplicaIDs(desiredDataset.Replicas)
	if err := validateReplicasForCreate(desiredDataset.Location, desiredDataset.Replicas); err != nil {
		return err
	}
	if len(desiredDataset.Replicas) > 0 {
		effectiveLoc := desiredDataset.Location
		if effectiveLoc == "" {
			effectiveLoc = "US"
		}
		desiredDataset.Replicas = sortReplicasForRequest(desiredDataset.Replicas, effectiveLoc)
	}

	// BigQuery does not allow failoverReservationId during datasets.insert;
	// it must be patched after secondary replicas finish backfilling.
	desiredFailoverResID := desiredDataset.FailoverReservationId
	desiredDataset.FailoverReservationId = ""

	desiredDataset.DatasetReference = &bigqueryv2.DatasetReference{
		DatasetId: a.id.Dataset,
	}
	desiredDataset.Labels = label.GCPLabels(a.desired)

	if _, err := a.gcpService.Insert(a.id.Project, desiredDataset).Context(ctx).Do(); err != nil {
		return fmt.Errorf("creating Dataset %s: %w", a.id.Dataset, err)
	}
	log.V(2).Info("successfully created Dataset", "name", a.id.Dataset)

	// Fetch the created dataset to populate server defaults and replica metadata.
	created, err := a.getDataset(ctx)
	if err != nil {
		if direct.IsNotFound(err) {
			return nil
		}
		return fmt.Errorf("getting the created BigQueryDataset %q: %w", a.id.Dataset, err)
	}

	requeue := false
	if desiredFailoverResID != "" {
		if hasBackfillingReplica(created.Replicas) {
			log.V(2).Info("deferring failoverReservationId association while replica is backfilling", "name", a.id.String())
			requeue = true
		} else {
			failoverPatch := &bigqueryv2.Dataset{
				FailoverReservationId: desiredFailoverResID,
			}
			patched, patchErr := a.gcpService.Patch(a.id.Project, a.id.Dataset, failoverPatch).Context(ctx).Do()
			if patchErr != nil {
				if isBackfillInProgressError(patchErr) {
					log.V(2).Info("deferring failoverReservationId association until replica backfill completes", "name", a.id.String())
					requeue = true
				} else {
					return fmt.Errorf("associating failoverReservationId on Dataset %s: %w", a.id.String(), patchErr)
				}
			} else {
				created = patched
				if needsReplicaMetadata(a.desired) && len(created.Replicas) == 0 {
					refreshed, getErr := a.getDataset(ctx)
					if getErr != nil {
						return fmt.Errorf("getting BigQueryDataset %q after failoverReservationId update: %w", a.id.String(), getErr)
					}
					created = refreshed
				}
			}
		}
	}

	status := BigQueryDatasetStatus_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	if err := createOp.UpdateStatus(ctx, status, nil); err != nil {
		return err
	}
	// Write resourceID into spec.
	_, resourceID, ok := parseDatasetFullID(created.Id)
	if !ok {
		return fmt.Errorf("getting resourceID: %s. The full ID of the created BigQueryDataset is expected to be in the format of projectID:datasetID", created.Id)
	}
	if err := unstructured.SetNestedField(createOp.GetUnstructured().Object, resourceID, "spec", "resourceID"); err != nil {
		return fmt.Errorf("error setting spec.resourceID: %w", err)
	}

	if requeue {
		createOp.RequestRequeue()
	}

	return nil
}

func (a *Adapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	u := updateOp.GetUnstructured()

	log := klog.FromContext(ctx)
	log.V(2).Info("updating Dataset", "name", a.id.String())
	mapCtx := &direct.MapContext{}

	// Convert KRM object to BigQuery v2 Dataset
	desiredKRM := a.desired.DeepCopy()
	desired := BigQueryDatasetSpec_ToProto(mapCtx, &desiredKRM.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	desired.Labels = label.GCPLabels(a.desired)
	ApplyBigQueryDatasetGCPDefaults(mapCtx, &desiredKRM.Spec, desired, a.actual)

	resource := cloneBigQueryDataset(a.actual)

	// Check location immutability with out-of-band failover awareness.
	// If an external failover moved the active primary to another configured replica,
	// preserve the live primary without error, recreation, or fail-back, while keeping
	// Ready: True so dependent resources do not stall during disaster recovery.
	livePrimaryLoc := findPrimaryLocation(a.actual)
	if desiredKRM.Spec.Location != nil && !strings.EqualFold(desired.Location, livePrimaryLoc) {
		isOutOfBandFailover := len(a.actual.Replicas) > 1 &&
			hasReplicaAtLocation(desired.Replicas, livePrimaryLoc) &&
			hasReplicaAtLocation(a.actual.Replicas, desired.Location)
		if isOutOfBandFailover {
			log.V(2).Info("detected out-of-band primary location failover; preserving live primary without fail-back",
				"name", a.id.String(), "specLocation", desired.Location, "livePrimaryLocation", livePrimaryLoc)
		} else {
			return fmt.Errorf("BigQueryDataset %s/%s location cannot be changed, actual: %s, desired: %s", u.GetNamespace(), u.GetName(), livePrimaryLoc, desired.Location)
		}
	}

	if len(desired.Replicas) > 0 {
		if err := validateReplicasForUpdate(desired.Replicas, a.actual); err != nil {
			return err
		}
	}

	// Find diff
	report := &structuredreporting.Diff{Object: updateOp.GetUnstructured()}
	updateMask := &fieldmaskpb.FieldMask{}
	if desired.Description != "" && desired.Description != resource.Description {
		report.AddField("description", resource.Description, desired.Description)
		resource.Description = desired.Description
		updateMask.Paths = append(updateMask.Paths, "description")
	}
	if desired.FriendlyName != "" && desired.FriendlyName != resource.FriendlyName {
		report.AddField("friendly_name", resource.FriendlyName, desired.FriendlyName)
		resource.FriendlyName = desired.FriendlyName
		updateMask.Paths = append(updateMask.Paths, "friendly_name")
	}
	if desired.DefaultPartitionExpirationMs != 0 && desired.DefaultPartitionExpirationMs != resource.DefaultPartitionExpirationMs {
		report.AddField("default_partition_expiration", resource.DefaultPartitionExpirationMs, desired.DefaultPartitionExpirationMs)
		resource.DefaultPartitionExpirationMs = desired.DefaultPartitionExpirationMs
		updateMask.Paths = append(updateMask.Paths, "default_partition_expiration")
	}
	if desired.DefaultTableExpirationMs != 0 && desired.DefaultTableExpirationMs != resource.DefaultTableExpirationMs {
		report.AddField("default_table_expiration", resource.DefaultTableExpirationMs, desired.DefaultTableExpirationMs)
		resource.DefaultTableExpirationMs = desired.DefaultTableExpirationMs
		updateMask.Paths = append(updateMask.Paths, "default_table_expiration")
	}
	if desired.DefaultCollation != "" && desired.DefaultCollation != resource.DefaultCollation {
		report.AddField("default_collation", resource.DefaultCollation, desired.DefaultCollation)
		resource.DefaultCollation = desired.DefaultCollation
		updateMask.Paths = append(updateMask.Paths, "default_collation")
	}
	if desired.DefaultEncryptionConfiguration != nil {
		if resource.DefaultEncryptionConfiguration == nil {
			report.AddField("default_encryption_configuration", resource.DefaultEncryptionConfiguration, desired.DefaultEncryptionConfiguration)
			resource.DefaultEncryptionConfiguration = &bigqueryv2.EncryptionConfiguration{
				KmsKeyName: desired.DefaultEncryptionConfiguration.KmsKeyName,
			}
			updateMask.Paths = append(updateMask.Paths, "default_encryption_configuration")
		} else if desired.DefaultEncryptionConfiguration.KmsKeyName != resource.DefaultEncryptionConfiguration.KmsKeyName {
			report.AddField("default_encryption_configuration", resource.DefaultEncryptionConfiguration, desired.DefaultEncryptionConfiguration)
			resource.DefaultEncryptionConfiguration.KmsKeyName = desired.DefaultEncryptionConfiguration.KmsKeyName
			updateMask.Paths = append(updateMask.Paths, "default_encryption_configuration")
		}
	}
	if desiredKRM.Spec.IsCaseInsensitive != nil && desired.IsCaseInsensitive != resource.IsCaseInsensitive {
		report.AddField("is_case_sensitive", resource.IsCaseInsensitive, desired.IsCaseInsensitive)
		resource.IsCaseInsensitive = desired.IsCaseInsensitive
		updateMask.Paths = append(updateMask.Paths, "is_case_insensitive")
	}
	if desired.StorageBillingModel != "" && desired.StorageBillingModel != resource.StorageBillingModel {
		report.AddField("storage_billing_model", resource.StorageBillingModel, desired.StorageBillingModel)
		resource.StorageBillingModel = desired.StorageBillingModel
		updateMask.Paths = append(updateMask.Paths, "storage_billing_model")
	}
	if desiredKRM.Spec.MaxTimeTravelHours != nil && desired.MaxTimeTravelHours != 0 && desired.MaxTimeTravelHours != resource.MaxTimeTravelHours {
		report.AddField("max_time_travel", resource.MaxTimeTravelHours, desired.MaxTimeTravelHours)
		resource.MaxTimeTravelHours = desired.MaxTimeTravelHours
		updateMask.Paths = append(updateMask.Paths, "max_time_travel")
	}
	if desired.Access != nil && foundDiffDatasetAccessEntry(desired.Access, resource.Access) {
		report.AddField("access", resource.Access, desired.Access)
		resource.Access = desired.Access
		updateMask.Paths = append(updateMask.Paths, "access")
	}
	if desired.Labels != nil && !maps.Equal(desired.Labels, resource.Labels) {
		report.AddField("labels", resource.Labels, desired.Labels)
		resource.Labels = desired.Labels
		updateMask.Paths = append(updateMask.Paths, "labels")
	}

	replicasChanged := len(desired.Replicas) > 0 && !replicasEqual(desired.Replicas, a.actual.Replicas)
	if replicasChanged {
		report.AddField("replicas", a.actual.Replicas, desired.Replicas)
		resource.Replicas = sortReplicasForRequest(desired.Replicas, livePrimaryLoc)
		updateMask.Paths = append(updateMask.Paths, "replicas")
	}

	desiredFailover := desired.FailoverReservationId
	actualFailover := a.actual.FailoverReservationId
	failoverChanged := desiredFailover != actualFailover
	if failoverChanged {
		report.AddField("failover_reservation_id", actualFailover, desiredFailover)
	}

	updated := a.actual
	requeue := false

	if len(updateMask.Paths) > 0 || failoverChanged {
		structuredreporting.ReportDiff(ctx, report)

		failoverClearing := failoverChanged && desiredFailover == ""
		failoverSetting := failoverChanged && desiredFailover != ""
		droppingReplica := replicasChanged && isDroppingReplica(desired.Replicas, a.actual.Replicas)

		detachedFailover := false
		if (failoverClearing && replicasChanged) || (droppingReplica && actualFailover != "") {
			// Disassociate failoverReservationId before modifying or dropping replicas.
			detachPatch := &bigqueryv2.Dataset{
				FailoverReservationId: "",
				ForceSendFields:       []string{"FailoverReservationId"},
			}
			patched, err := a.gcpService.Patch(a.id.Project, a.id.Dataset, detachPatch).Context(ctx).Do()
			if err != nil {
				return fmt.Errorf("disassociating failoverReservationId on Dataset %s: %w", a.id.String(), err)
			}
			updated = patched
			detachedFailover = true
		}

		failoverClearHandled := detachedFailover && failoverClearing
		if len(updateMask.Paths) > 0 || (failoverClearing && !failoverClearHandled) {
			patch := BigQueryDataset_ToPatch(mapCtx, resource, a.actual, updateMask.Paths)
			if failoverClearing && !failoverClearHandled {
				patch.FailoverReservationId = ""
				patch.ForceSendFields = append(patch.ForceSendFields, "FailoverReservationId")
				failoverClearHandled = true
			}
			patched, err := a.gcpService.Patch(a.id.Project, a.id.Dataset, patch).Context(ctx).Do()
			if err != nil {
				return fmt.Errorf("updating Dataset %s: %w", a.id.String(), err)
			}
			updated = patched
		}

		needsAttachFailover := failoverSetting || (detachedFailover && desiredFailover != "")
		if needsAttachFailover {
			if hasBackfillingReplica(updated.Replicas) {
				log.V(2).Info("deferring failoverReservationId association while replica is backfilling", "name", a.id.String())
				requeue = true
			} else {
				attachPatch := &bigqueryv2.Dataset{
					FailoverReservationId: desiredFailover,
				}
				patched, err := a.gcpService.Patch(a.id.Project, a.id.Dataset, attachPatch).Context(ctx).Do()
				if err != nil {
					if isBackfillInProgressError(err) {
						log.V(2).Info("deferring failoverReservationId association until replica backfill completes", "name", a.id.String())
						requeue = true
					} else {
						return fmt.Errorf("associating failoverReservationId on Dataset %s: %w", a.id.String(), err)
					}
				} else {
					updated = patched
				}
			}
		}

		if needsReplicaMetadata(a.desired) && len(updated.Replicas) == 0 {
			refreshed, err := a.getDataset(ctx)
			if err != nil {
				return fmt.Errorf("getting BigQueryDataset %q after update: %w", a.id.String(), err)
			}
			updated = refreshed
		}
		log.V(2).Info("successfully updated Dataset", "name", a.id.String())
	} else {
		log.V(2).Info("no diff found, skipping update call", "name", a.id.String())
	}

	status := BigQueryDatasetStatus_FromProto(mapCtx, updated)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	if status.ExternalRef == nil {
		status.ExternalRef = direct.LazyPtr(a.id.String())
	}
	if err := updateOp.UpdateStatus(ctx, status, nil); err != nil {
		return err
	}
	if requeue {
		updateOp.RequestRequeue()
	}
	return nil
}

func (a *Adapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.BigQueryDataset{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(BigQueryDatasetSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}

	obj.Spec.ProjectRef = &refs.ProjectRef{Name: a.id.Project}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}
	u.Object = uObj
	return u, nil
}

// Delete implements the Adapter interface.
func (a *Adapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting Dataset", "name", a.id.String())

	// BigQuery requires disassociating failoverReservationId and dropping secondary
	// replicas before deleting a replicated dataset.
	if a.actual != nil {
		if a.actual.FailoverReservationId != "" || hasAnyFailoverReservationURI(a.actual.Replicas) {
			detachPatch := &bigqueryv2.Dataset{
				FailoverReservationId: "",
				ForceSendFields:       []string{"FailoverReservationId"},
			}
			if _, err := a.gcpService.Patch(a.id.Project, a.id.Dataset, detachPatch).Context(ctx).Do(); err != nil {
				if !direct.IsNotFound(err) {
					return false, fmt.Errorf("disassociating failoverReservationId before deleting Dataset %s: %w", a.id.Dataset, err)
				}
			}
		}
		if len(a.actual.Replicas) > 1 {
			livePrimary := findPrimaryReplica(a.actual)
			if livePrimary != nil {
				dropSecondariesPatch := &bigqueryv2.Dataset{
					Replicas: []*bigqueryv2.Replica{
						{
							Id:       livePrimary.Id,
							Location: livePrimary.Location,
						},
					},
				}
				if _, err := a.gcpService.Patch(a.id.Project, a.id.Dataset, dropSecondariesPatch).Context(ctx).Do(); err != nil {
					if !direct.IsNotFound(err) {
						return false, fmt.Errorf("dropping secondary replicas before deleting Dataset %s: %w", a.id.Dataset, err)
					}
				}
			}
		}
	}

	annotations := deleteOp.GetUnstructured().GetAnnotations()
	deleteContents := annotations[deleteContentsOnDelete] == "true"

	if err := a.gcpService.Delete(a.id.Project, a.id.Dataset).DeleteContents(deleteContents).Context(ctx).Do(); err != nil {
		if direct.IsNotFound(err) {
			return true, nil
		}
		return false, fmt.Errorf("deleting Dataset %s: %w", a.id.Dataset, err)
	}
	log.V(2).Info("successfully deleted Dataset", "name", a.id.Dataset)

	return true, nil
}
