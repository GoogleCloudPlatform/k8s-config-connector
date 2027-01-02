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

package spanner

import (
	"context"
	"errors"
	"fmt"
	"reflect"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/spanner/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/label"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	database "cloud.google.com/go/spanner/admin/database/apiv1"
	"cloud.google.com/go/spanner/admin/database/apiv1/databasepb"
	gcp "cloud.google.com/go/spanner/admin/instance/apiv1"

	spannerpb "cloud.google.com/go/spanner/admin/instance/apiv1/instancepb"
	"google.golang.org/api/iterator"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

const (
	ctrlName = "spanner-controller"
)

func init() {
	registry.RegisterModel(krm.SpannerInstanceGVK, NewSpannerInstanceModel)
}

func NewSpannerInstanceModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelSpannerInstance{config: config}, nil
}

var _ directbase.Model = &modelSpannerInstance{}

type modelSpannerInstance struct {
	config *config.ControllerConfig
}

func (m *modelSpannerInstance) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.SpannerInstance{}
	copied := u.DeepCopy()
	if err := label.ComputeLabels(copied); err != nil {
		return nil, err
	}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(copied.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}

	id, err := krm.NewSpannerInstanceIdentity(ctx, reader, obj, copied)
	if err != nil {
		return nil, err
	}

	// Get spanner GCP client
	gcpClient, err := newGCPClient(ctx, m.config)
	if err != nil {
		return nil, err
	}
	instanceClient, err := gcpClient.newInstanceAdminClient(ctx)
	if err != nil {
		return nil, err
	}

	// Backups are only reachable through the database admin API.
	databaseClient, err := gcpClient.newDatabaseAdminClient(ctx)
	if err != nil {
		return nil, err
	}

	resourceID := direct.ValueOf(obj.Spec.ResourceID)
	if resourceID == "" {
		resourceID = obj.GetName()
	}
	if resourceID == "" {
		return nil, fmt.Errorf("cannot resolve resource ID")
	}
	return &SpannerInstanceAdapter{
		id:             id,
		gcpClient:      instanceClient,
		databaseClient: databaseClient,
		desired:        obj,
	}, nil
}

func (m *modelSpannerInstance) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	// TODO: Support URLs
	return nil, nil
}

type SpannerInstanceAdapter struct {
	id             *krm.SpannerInstanceIdentity
	gcpClient      *gcp.InstanceAdminClient
	databaseClient *database.DatabaseAdminClient
	desired        *krm.SpannerInstance
	actual         *spannerpb.Instance
}

var _ directbase.Adapter = &SpannerInstanceAdapter{}

func (a *SpannerInstanceAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting SpannerInstance", "name", a.id)

	req := &spannerpb.GetInstanceRequest{Name: a.id.String()}
	instancepb, err := a.gcpClient.GetInstance(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting SpannerInstance %q: %w", a.id, err)
	}

	a.actual = instancepb
	return true, nil
}

func (a *SpannerInstanceAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating Instance", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	if err := a.SpecValidation(); err != nil {
		return err
	}
	resource := SpannerInstanceSpec_ToProto(mapCtx, &desired.Spec, a.id.SpannerInstanceConfigPrefix())

	// If node count or processing unit and auto-scaling config is not specify,
	// Default NodeCount to 1 (except for FREE_INSTANCE).
	if resource.NodeCount == 0 && resource.ProcessingUnits == 0 && resource.AutoscalingConfig == nil && resource.InstanceType != spannerpb.Instance_FREE_INSTANCE {
		resource.NodeCount = 1
	}
	resource.Name = a.id.String()
	if resource.Labels == nil {
		resource.Labels = make(map[string]string)
	}
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	req := &spannerpb.CreateInstanceRequest{
		InstanceId: a.id.ID(),
		Instance:   resource,
		Parent:     a.id.Parent(),
	}
	op, err := a.gcpClient.CreateInstance(ctx, req)
	if err != nil {
		return fmt.Errorf("creating Instance %s: %w", a.id, err)
	}

	created, err := op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("Instance %s waiting creation: %w", a.id, err)
	}
	log.V(2).Info("successfully created Instance", "name", a.id)

	status := SpannerInstanceStatus_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

func (a *SpannerInstanceAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating Instance", "name", a.id)
	mapCtx := &direct.MapContext{}
	if err := a.SpecValidation(); err != nil {
		return err
	}
	desired := a.desired.DeepCopy()
	resource := SpannerInstanceSpec_ToProto(mapCtx, &desired.Spec, a.id.SpannerInstanceConfigPrefix())
	resource.Name = a.id.String()
	if resource.Labels == nil {
		resource.Labels = make(map[string]string)
	}
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	report := &structuredreporting.Diff{Object: updateOp.GetUnstructured()}

	updateMask := &fieldmaskpb.FieldMask{}
	if !reflect.DeepEqual(a.desired.Spec.DisplayName, a.actual.DisplayName) {
		report.AddField("display_name", a.actual.DisplayName, desired.Spec.DisplayName)
		updateMask.Paths = append(updateMask.Paths, "display_name")
	}
	// If node count is unset, the field become unmanaged.
	// If autoscaling is set, this field become output-only.
	if a.desired.Spec.AutoscalingConfig == nil && a.desired.Spec.NumNodes != nil && !reflect.DeepEqual(resource.NodeCount, a.actual.NodeCount) {
		report.AddField("node_count", a.actual.NodeCount, desired.Spec.NumNodes)
		updateMask.Paths = append(updateMask.Paths, "node_count")
	}
	// If processing unit is unset, the field become unmanaged.
	// If autoscaling is set, this field become output-only.
	if a.desired.Spec.AutoscalingConfig == nil && a.desired.Spec.ProcessingUnits != nil && !reflect.DeepEqual(resource.ProcessingUnits, a.actual.ProcessingUnits) {
		report.AddField("processing_units", a.actual.ProcessingUnits, desired.Spec.ProcessingUnits)
		updateMask.Paths = append(updateMask.Paths, "processing_units")
	}
	if !reflect.DeepEqual(resource.Labels, a.actual.Labels) {
		report.AddField("labels", a.actual.Labels, desired.Spec.Labels)
		updateMask.Paths = append(updateMask.Paths, "labels")
	}

	// if defaultBackupScheduleType is not set in spec, the field become unmanaged.
	if a.desired.Spec.DefaultBackupScheduleType != nil && !reflect.DeepEqual(resource.DefaultBackupScheduleType, a.actual.DefaultBackupScheduleType) {
		report.AddField("default_backup_schedule_type", a.actual.DefaultBackupScheduleType, desired.Spec.DefaultBackupScheduleType)
		updateMask.Paths = append(updateMask.Paths, "default_backup_schedule_type")
	}

	// if instanceType is not set in spec, the field becomes unmanaged.
	if a.desired.Spec.InstanceType != nil && !reflect.DeepEqual(resource.InstanceType, a.actual.InstanceType) {
		report.AddField("instance_type", a.actual.InstanceType, desired.Spec.InstanceType)
		updateMask.Paths = append(updateMask.Paths, "instance_type")
	}

	autoscaling_path, err := common.CompareProtoMessage(resource.AutoscalingConfig, a.actual.AutoscalingConfig, common.BasicDiff)
	if err != nil {
		return err
	}
	if len(autoscaling_path) > 0 {
		report.AddField("autoscaling_config", a.actual.AutoscalingConfig, desired.Spec.AutoscalingConfig)
		updateMask.Paths = append(updateMask.Paths, "autoscaling_config")
	}

	var editionDowngrade = false
	// If edition field is specified, the field become unmanaged.
	if desired.Spec.Edition != nil && !reflect.DeepEqual(resource.Edition, a.actual.Edition) {
		report.AddField("edition", a.actual.Edition, desired.Spec.Edition)
		// Upgrading Edition to higher tier can be done along with other fields.
		if resource.Edition > a.actual.Edition {
			updateMask.Paths = append(updateMask.Paths, "edition")
		} else {
			editionDowngrade = true
		}
	}

	if len(updateMask.Paths) == 0 && !editionDowngrade {
		log.V(2).Info("no field needs update", "name", a.id)
		status := SpannerInstanceStatus_FromProto(mapCtx, a.actual)
		if mapCtx.Err() != nil {
			return mapCtx.Err()
		}
		status.ExternalRef = direct.LazyPtr(a.id.String())
		return updateOp.UpdateStatus(ctx, status, nil)
	}

	structuredreporting.ReportDiff(ctx, report)

	var updated *spannerpb.Instance
	if len(updateMask.Paths) > 0 {
		req := &spannerpb.UpdateInstanceRequest{
			FieldMask: updateMask,
			Instance:  resource,
		}
		op, err := a.gcpClient.UpdateInstance(ctx, req)
		if err != nil {
			return fmt.Errorf("updating Instance %s: %w", a.id, err)
		}
		updated, err = op.Wait(ctx)
		if err != nil {
			return fmt.Errorf("Instance %s waiting update: %w", a.id, err)
		}
	}

	// The updatet for downgrading Edition separately call with edition is the single item in the fieldmask.
	// This will fail if higher tier's features are not disabled.
	if editionDowngrade {
		log.V(2).Info("Upgrading Edition to lower tier", "name", a.id)
		req := &spannerpb.UpdateInstanceRequest{
			Instance: resource,
		}
		req.FieldMask = &fieldmaskpb.FieldMask{
			Paths: []string{"edition"},
		}
		op, err := a.gcpClient.UpdateInstance(ctx, req)
		if err != nil {
			return fmt.Errorf("updating Instance %s: %w", a.id, err)
		}
		updated, err = op.Wait(ctx)
		if err != nil {
			return fmt.Errorf("Instance %s waiting update: %w", a.id, err)
		}
	}
	log.V(2).Info("successfully updated Instance", "name", a.id)

	status := SpannerInstanceStatus_FromProto(mapCtx, updated)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

func (a *SpannerInstanceAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.SpannerInstance{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(SpannerInstanceSpec_FromProto(mapCtx, a.actual, a.id.SpannerInstanceConfigPrefix()))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.SetName(a.actual.Name)
	u.SetGroupVersionKind(krm.SpannerInstanceGVK)

	u.Object = uObj
	return u, nil
}

// Delete implements the Adapter interface.
func (a *SpannerInstanceAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting Instance", "name", a.id)

	// Spanner refuses to delete an instance that still has backups.
	if a.desired.GetAnnotations()[k8s.FormatAnnotation("force-destroy")] == "true" {
		if err := a.deleteBackups(ctx); err != nil {
			return false, err
		}
	}

	req := &spannerpb.DeleteInstanceRequest{Name: a.id.String()}
	err := a.gcpClient.DeleteInstance(ctx, req)
	if err != nil {
		return false, fmt.Errorf("deleting Instance %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted Instance", "name", a.id)
	return true, nil
}

func (a *SpannerInstanceAdapter) deleteBackups(ctx context.Context) error {
	log := klog.FromContext(ctx)

	it := a.databaseClient.ListBackups(ctx, &databasepb.ListBackupsRequest{Parent: a.id.String()})
	for {
		backup, err := it.Next()
		if errors.Is(err, iterator.Done) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("listing backups of Instance %s: %w", a.id, err)
		}
		log.V(2).Info("deleting backup", "name", backup.Name)
		req := &databasepb.DeleteBackupRequest{Name: backup.Name}
		if err := a.databaseClient.DeleteBackup(ctx, req); err != nil && !direct.IsNotFound(err) {
			return fmt.Errorf("deleting backup %s: %w", backup.Name, err)
		}
	}
}

func (a *SpannerInstanceAdapter) SpecValidation() error {
	if a.desired.Spec.NumNodes != nil && a.desired.Spec.ProcessingUnits != nil {
		return fmt.Errorf("Only one field can be set between numNodes and processingUnits.")
	}
	return nil
}
