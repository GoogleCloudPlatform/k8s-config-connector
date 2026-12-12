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
	"reflect"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/bigquery/v1beta1"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/label"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	bigquery "cloud.google.com/go/bigquery"
	"google.golang.org/api/option"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	ctrlName      = "bigquery-controller"
	serviceDomain = "//bigquery.googleapis.com"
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

func (m *model) service(ctx context.Context, projectID string) (*bigquery.Client, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpService, err := bigquery.NewClient(ctx, projectID, opts...)
	if err != nil {
		return nil, fmt.Errorf("building Dataset client: %w", err)
	}
	return gcpService, err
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

	// Get bigquery GCP client
	gcpService, err := m.service(ctx, projectID)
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
	gcpService *bigquery.Client
	desired    *krm.BigQueryDataset
	actual     *bigquery.DatasetMetadata
	reader     client.Reader
}

var _ directbase.Adapter = &Adapter{}

func (a *Adapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting BigQueryDataset", "name", a.id.String())

	dsHandler := a.gcpService.DatasetInProject(a.id.Project, a.id.Dataset)
	datasetpb, err := dsHandler.Metadata(ctx)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting BigQueryDataset %q: %w", a.id.String(), err)
	}
	a.actual = datasetpb
	return true, nil
}

func (a *Adapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {

	log := klog.FromContext(ctx)
	log.V(2).Info("creating Dataset", "name", a.id.String())
	mapCtx := &direct.MapContext{}

	desiredDataset := BigQueryDatasetSpec_ToProto(mapCtx, &a.desired.Spec)
	reconciledLabels, err := label.GCPLabelsForUpdate(ctx, createOp.GetUnstructured(), nil)
	if err != nil {
		return fmt.Errorf("reconciling labels for Dataset %s: %w", a.id.Dataset, err)
	}
	desiredDataset.Labels = reconciledLabels

	dsHandler := a.gcpService.DatasetInProject(a.id.Project, a.id.Dataset)

	if err := dsHandler.Create(ctx, desiredDataset); err != nil {
		return fmt.Errorf("Error creating Dataset %s: %w", a.id.Dataset, err)
	}
	log.V(2).Info("successfully created Dataset", "name", a.id.Dataset)

	// The bigquery go client Create() does not return the created dataset.
	// Fetching the dataset metadata
	createdMetadata, err := dsHandler.Metadata(ctx)
	if err != nil {
		if direct.IsNotFound(err) {
			return nil
		}
		return fmt.Errorf("Error getting the created BigQueryDataset %q: %w", a.id.Dataset, err)
	}
	status := &krm.BigQueryDatasetStatus{}
	status = BigQueryDatasetStatus_FromProto(mapCtx, createdMetadata)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	if err := createOp.UpdateStatus(ctx, status, nil); err != nil {
		return err
	}
	// Write resourceID into spec.
	_, resourceID, ok := parseDatasetFullID(createdMetadata.FullID)
	if !ok {
		return fmt.Errorf("Error getting resourceID: %s. The full ID of the created BigQueryDataset is expected to be in the format of projectID:datasetID", createdMetadata.FullID)
	}
	if err := unstructured.SetNestedField(createOp.GetUnstructured().Object, resourceID, "spec", "resourceID"); err != nil {
		return fmt.Errorf("error setting spec.resourceID: %w", err)
	}

	return nil
}

func (a *Adapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	u := updateOp.GetUnstructured()

	log := klog.FromContext(ctx)
	log.V(2).Info("updating Dataset", "name", a.id.String())
	mapCtx := &direct.MapContext{}

	// Convert KRM object to proto message
	desiredKRM := a.desired.DeepCopy()
	desired := BigQueryDatasetSpec_ToProto(mapCtx, &desiredKRM.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	var actualLabels map[string]string
	if a.actual != nil {
		actualLabels = a.actual.Labels
	}
	reconciledLabels, err := label.GCPLabelsForUpdate(ctx, u, actualLabels)
	if err != nil {
		return fmt.Errorf("reconciling labels for Dataset %s: %w", a.id.String(), err)
	}
	desired.Labels = reconciledLabels
	ApplyBigQueryDatasetGCPDefaults(mapCtx, &desiredKRM.Spec, desired, a.actual)

	resource := cloneBigQueryDatasetMetadate(a.actual)

	// Check for immutable fields
	if desiredKRM.Spec.Location != nil && !reflect.DeepEqual(desired.Location, resource.Location) {
		return fmt.Errorf("BigQueryDataset %s/%s location cannot be changed, actual: %s, desired: %s", u.GetNamespace(), u.GetName(), resource.Location, desired.Location)
	}
	// Find diff
	report := &structuredreporting.Diff{Object: updateOp.GetUnstructured()}
	updateMask := &fieldmaskpb.FieldMask{}
	if desired.Description != "" && !reflect.DeepEqual(desired.Description, resource.Description) {
		report.AddField("description", resource.Description, desired.Description)
		resource.Description = desired.Description
		updateMask.Paths = append(updateMask.Paths, "description")
	}
	if desired.Name != "" && !reflect.DeepEqual(desired.Name, resource.Name) {
		report.AddField("friendly_name", resource.Name, desired.Name)
		resource.Name = desired.Name
		updateMask.Paths = append(updateMask.Paths, "friendly_name")
	}
	if desired.DefaultPartitionExpiration != 0 && !reflect.DeepEqual(desired.DefaultPartitionExpiration, resource.DefaultPartitionExpiration) {
		report.AddField("default_partition_expiration", resource.DefaultPartitionExpiration, desired.DefaultPartitionExpiration)
		resource.DefaultPartitionExpiration = desired.DefaultPartitionExpiration
		updateMask.Paths = append(updateMask.Paths, "default_partition_expiration")
	}
	if desired.DefaultTableExpiration != 0 && !reflect.DeepEqual(desired.DefaultTableExpiration, resource.DefaultTableExpiration) {
		report.AddField("default_table_expiration", resource.DefaultTableExpiration, desired.DefaultTableExpiration)
		resource.DefaultTableExpiration = desired.DefaultTableExpiration
		updateMask.Paths = append(updateMask.Paths, "default_table_expiration")
	}
	if desired.DefaultCollation != "" && !reflect.DeepEqual(desired.DefaultCollation, resource.DefaultCollation) {
		report.AddField("default_collation", resource.DefaultCollation, desired.DefaultCollation)
		resource.DefaultCollation = desired.DefaultCollation
		updateMask.Paths = append(updateMask.Paths, "default_collation")
	}
	if desired.DefaultEncryptionConfig != nil && resource.DefaultEncryptionConfig != nil && !reflect.DeepEqual(desired.DefaultEncryptionConfig, resource.DefaultEncryptionConfig) {
		report.AddField("default_encryption_configuration", resource.DefaultEncryptionConfig, desired.DefaultEncryptionConfig)
		resource.DefaultEncryptionConfig.KMSKeyName = desired.DefaultEncryptionConfig.KMSKeyName
		updateMask.Paths = append(updateMask.Paths, "default_encryption_configuration")
	}
	if desiredKRM.Spec.IsCaseInsensitive != nil && !reflect.DeepEqual(desired.IsCaseInsensitive, resource.IsCaseInsensitive) {
		report.AddField("is_case_sensitive", resource.IsCaseInsensitive, desired.IsCaseInsensitive)
		resource.IsCaseInsensitive = desired.IsCaseInsensitive
		updateMask.Paths = append(updateMask.Paths, "is_case_insensitive")
	}
	if desired.StorageBillingModel != "" && !reflect.DeepEqual(desired.StorageBillingModel, resource.StorageBillingModel) {
		report.AddField("storage_billing_model", resource.StorageBillingModel, desired.StorageBillingModel)
		resource.StorageBillingModel = desired.StorageBillingModel
		updateMask.Paths = append(updateMask.Paths, "storage_billing_model")
	}
	// If we do not set a value, the GCP service defaults to 168
	// If the existing value is 168, it means that we did not set this field at creation and it defaults to 168.
	// So if the desired value is 0, it means that we do not intend to update this field.
	if desired.MaxTimeTravel != 0 && !reflect.DeepEqual(desired.MaxTimeTravel, resource.MaxTimeTravel) && (resource.MaxTimeTravel != 168 && desired.MaxTimeTravel != 0) {
		report.AddField("max_time_travel", resource.MaxTimeTravel, desired.MaxTimeTravel)
		resource.MaxTimeTravel = desired.MaxTimeTravel
		updateMask.Paths = append(updateMask.Paths, "max_time_travel")
	}
	if desired.Access != nil && foundDiffDatasetAccessEntry(desired.Access, resource.Access) {
		report.AddField("access", resource.Access, desired.Access)
		resource.Access = desired.Access
		updateMask.Paths = append(updateMask.Paths, "access")
	}
	if desired.Labels != nil && !maps.Equal(desired.Labels, resource.Labels) {
		report.AddField("labels", resource.Labels, desired.Labels)
		// We always send the full map of labels to GCP, so we do not need to specify each label key in the update mask.
		resource.Labels = desired.Labels
		updateMask.Paths = append(updateMask.Paths, "labels")
	}
	updated := a.actual
	if len(updateMask.Paths) > 0 {
		structuredreporting.ReportDiff(ctx, report)

		// Compute the dataset metadate for update request
		datasetMetadataToUpdate := BigQueryDataset_ToMetadataToUpdate(mapCtx, resource, updateMask.Paths)
		// BigQuery's datasets.patch API merges labels rather than replacing the whole map,
		// and DatasetMetadataToUpdate only sets keys via SetLabel. To remove labels that
		// were deleted from metadata.labels, we must explicitly call DeleteLabel(k) so
		// the client serializes {"labels": {"<key>": null}} in the PATCH request.
		if !maps.Equal(desired.Labels, a.actual.Labels) {
			for k := range a.actual.Labels {
				if _, ok := desired.Labels[k]; !ok {
					datasetMetadataToUpdate.DeleteLabel(k)
				}
			}
		}

		// Call update
		dsHandler := a.gcpService.DatasetInProject(a.id.Project, a.id.Dataset)
		var err error
		updated, err = dsHandler.Update(ctx, *datasetMetadataToUpdate, "")
		if err != nil {
			return fmt.Errorf("updating Dataset %s: %w", a.id.String(), err)
		}
		log.V(2).Info("successfully updated Dataset", "name", a.id.String())
	} else {
		log.V(2).Info("no diff found, skipping update call", "name", a.id.String())
	}

	status := &krm.BigQueryDatasetStatus{}
	status = BigQueryDatasetStatus_FromProto(mapCtx, updated)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	if status.ExternalRef == nil {
		status.ExternalRef = direct.LazyPtr(a.id.String())
	}
	return updateOp.UpdateStatus(ctx, status, nil)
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

	dsHandler := a.gcpService.DatasetInProject(a.id.Project, a.id.Dataset)
	annotations := deleteOp.GetUnstructured().GetAnnotations()

	// Support the existing annotation on delete.
	if annotations["cnrm.cloud.google.com/delete-contents-on-destroy"] == "true" {
		if err := dsHandler.DeleteWithContents(ctx); err != nil {
			return false, fmt.Errorf("deleting Dataset %s: %w", a.id.Dataset, err)
		}
	} else {
		if err := dsHandler.Delete(ctx); err != nil {
			return false, fmt.Errorf("deleting Dataset %s: %w", a.id.Dataset, err)
		}
	}
	log.V(2).Info("successfully deleted Dataset", "name", a.id.Dataset)

	return true, nil
}
