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

// +generated:controller
// krm.group: backupdr.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: BackupDRDataSource

package backupdr

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/backupdr/v1alpha1"
	backupdrv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/backupdr/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/backupdr/apiv1"
	backupdrpb "cloud.google.com/go/backupdr/apiv1/backupdrpb"
	"google.golang.org/api/option"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.BackupDRDataSourceGVK, NewDataSourceModel)
}

func NewDataSourceModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelDataSource{config: *config}, nil
}

var _ directbase.Model = &modelDataSource{}

type modelDataSource struct {
	config config.ControllerConfig
}

func (m *modelDataSource) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.BackupDRDataSource{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}
	if err := common.NormalizeGreenfieldReferences(ctx, reader, obj, nil); err != nil {
		return nil, fmt.Errorf("normalizing references: %w", err)
	}

	i, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	id := i.(*krm.BackupDRDataSourceIdentity)

	// Get backupdr GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &DataSourceAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelDataSource) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//backupdr.googleapis.com/") {
		return nil, nil
	}
	id := &krm.BackupDRDataSourceIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &DataSourceAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelDataSource) client(ctx context.Context) (*gcp.Client, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building DataSource client: %w", err)
	}
	return gcpClient, err
}

type DataSourceAdapter struct {
	id        *krm.BackupDRDataSourceIdentity
	gcpClient *gcp.Client
	desired   *krm.BackupDRDataSource
	actual    *backupdrpb.DataSource
}

var _ directbase.Adapter = &DataSourceAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *DataSourceAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting DataSource", "name", a.id)

	req := &backupdrpb.GetDataSourceRequest{
		Name: a.id.String(),
	}
	datasourcepb, err := a.gcpClient.GetDataSource(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting DataSource %q: %w", a.id, err)
	}

	a.actual = datasourcepb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *DataSourceAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating (updating singleton) DataSource", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := BackupDRDataSourceSpec_v1alpha1_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	resource.Name = a.id.String()

	var paths []string
	if len(resource.Labels) > 0 {
		paths = append(paths, "labels")
	}
	if resource.BackupCount != nil {
		paths = append(paths, "backup_count")
	}
	if resource.TotalStoredBytes != nil {
		paths = append(paths, "total_stored_bytes")
	}
	if resource.SourceResource != nil {
		if resource.GetDataSourceBackupApplianceApplication() != nil {
			paths = append(paths, "data_source_backup_appliance_application")
		}
		if resource.GetDataSourceGcpResource() != nil {
			paths = append(paths, "data_source_gcp_resource")
		}
	}
	if len(paths) == 0 {
		paths = []string{"labels"}
	}

	req := &backupdrpb.UpdateDataSourceRequest{
		DataSource:   resource,
		UpdateMask:   &fieldmaskpb.FieldMask{Paths: paths},
		AllowMissing: true,
	}
	op, err := a.gcpClient.UpdateDataSource(ctx, req)
	if err != nil {
		return fmt.Errorf("creating DataSource %s: %w", a.id, err)
	}
	created, err := op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("DataSource %s waiting creation: %w", a.id, err)
	}
	log.V(2).Info("successfully created DataSource", "name", a.id)

	status := &krm.BackupDRDataSourceStatus{}
	status.ObservedState = BackupDRDataSourceObservedState_v1alpha1_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *DataSourceAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating DataSource", "name", a.id)

	resource, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		BackupDRDataSourceSpec_v1alpha1_FromProto,
		BackupDRDataSourceSpec_v1alpha1_ToProto,
		nil,
	)
	if err != nil {
		return err
	}
	updated := a.actual
	if !report.HasDiff() {
		log.V(2).Info("no field needs update", "name", a.id)
	} else {
		report.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, report)
		resource.Name = a.id.String()
		req := &backupdrpb.UpdateDataSourceRequest{
			UpdateMask: updateMask,
			DataSource: resource,
		}
		op, err := a.gcpClient.UpdateDataSource(ctx, req)
		if err != nil {
			return fmt.Errorf("updating DataSource %s: %w", a.id, err)
		}
		updated, err = op.Wait(ctx)
		if err != nil {
			return fmt.Errorf("DataSource %s waiting update: %w", a.id, err)
		}
		log.V(2).Info("successfully updated DataSource", "name", a.id)
	}

	status := &krm.BackupDRDataSourceStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = BackupDRDataSourceObservedState_v1alpha1_FromProto(mapCtx, updated)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *DataSourceAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.BackupDRDataSource{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(BackupDRDataSourceSpec_v1alpha1_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.ParentRef = &backupdrv1beta1.BackupVaultRef{External: a.id.ParentString()}
	obj.Spec.ResourceID = direct.LazyPtr(a.id.DataSource)

	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.DataSource)
	u.SetGroupVersionKind(krm.BackupDRDataSourceGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *DataSourceAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deletion not supported for DataSource, removing finalizer without deleting GCP resource", "name", a.id)
	return true, nil
}
