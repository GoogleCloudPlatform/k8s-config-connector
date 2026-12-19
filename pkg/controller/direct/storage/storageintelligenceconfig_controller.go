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
// krm.group: storage.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: StorageIntelligenceConfig

package storage

import (
	"context"
	"fmt"

	gcp "cloud.google.com/go/storage/control/apiv2"
	pb "cloud.google.com/go/storage/control/apiv2/controlpb"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/storage/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.StorageIntelligenceConfigGVK, NewIntelligenceConfigModel)
}

func NewIntelligenceConfigModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelIntelligenceConfig{config: *config}, nil
}

var _ directbase.Model = &modelIntelligenceConfig{}

type modelIntelligenceConfig struct {
	config config.ControllerConfig
}

func (m *modelIntelligenceConfig) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.StorageIntelligenceConfig{}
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
	id := i.(*krm.StorageIntelligenceConfigIdentity)

	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &IntelligenceConfigAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelIntelligenceConfig) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	id := &krm.StorageIntelligenceConfigIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &IntelligenceConfigAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}

func (m *modelIntelligenceConfig) client(ctx context.Context) (*gcp.StorageControlClient, error) {
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewStorageControlRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building IntelligenceConfig client: %w", err)
	}
	return gcpClient, nil
}

type IntelligenceConfigAdapter struct {
	id        *krm.StorageIntelligenceConfigIdentity
	gcpClient *gcp.StorageControlClient
	desired   *krm.StorageIntelligenceConfig
	actual    *pb.IntelligenceConfig
}

var _ directbase.Adapter = &IntelligenceConfigAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *IntelligenceConfigAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting IntelligenceConfig", "name", a.id)

	actual, err := a.getGCP(ctx)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting IntelligenceConfig %q: %w", a.id, err)
	}

	a.actual = actual
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *IntelligenceConfigAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating (updating singleton) IntelligenceConfig", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := StorageIntelligenceConfigSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	resource.Name = a.id.String()

	var paths []string
	if a.desired.Spec.EditionConfig != nil {
		paths = append(paths, "edition_config")
	}
	if a.desired.Spec.Filter != nil {
		paths = append(paths, "filter")
	}
	if len(paths) == 0 {
		paths = append(paths, "edition_config")
	}
	updateMask := &fieldmaskpb.FieldMask{Paths: paths}

	created, err := a.updateGCP(ctx, resource, updateMask)
	if err != nil {
		return fmt.Errorf("creating IntelligenceConfig %s: %w", a.id, err)
	}
	log.V(2).Info("successfully created IntelligenceConfig", "name", a.id)

	return a.setStatus(ctx, createOp, created)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *IntelligenceConfigAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating IntelligenceConfig", "name", a.id)

	resource, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		StorageIntelligenceConfigSpec_FromProto,
		StorageIntelligenceConfigSpec_ToProto,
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
		updated, err = a.updateGCP(ctx, resource, updateMask)
		if err != nil {
			return fmt.Errorf("updating IntelligenceConfig %s: %w", a.id, err)
		}
		log.V(2).Info("successfully updated IntelligenceConfig", "name", a.id)
	}

	return a.setStatus(ctx, updateOp, updated)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *IntelligenceConfigAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.StorageIntelligenceConfig{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(StorageIntelligenceConfigSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.Location = direct.LazyPtr(a.id.Location)
	if a.id.Project != "" {
		obj.Spec.ProjectRef = &refsv1beta1.ProjectRef{External: a.id.Project}
	} else if a.id.Folder != "" {
		obj.Spec.FolderRef = &refsv1beta1.FolderRef{External: a.id.Folder}
	} else if a.id.Org != "" {
		obj.Spec.OrganizationRef = &refsv1beta1.OrganizationRef{External: a.id.Org}
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.StorageIntelligenceConfigGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *IntelligenceConfigAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deletion not supported for IntelligenceConfig, removing finalizer without deleting GCP resource", "name", a.id)
	return true, nil
}

func (a *IntelligenceConfigAdapter) setStatus(ctx context.Context, op directbase.Operation, actual *pb.IntelligenceConfig) error {
	status := &krm.StorageIntelligenceConfigStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = StorageIntelligenceConfigObservedState_FromProto(mapCtx, actual)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return op.UpdateStatus(ctx, status, nil)
}

func (a *IntelligenceConfigAdapter) getGCP(ctx context.Context) (*pb.IntelligenceConfig, error) {
	if a.id.Project != "" {
		req := &pb.GetProjectIntelligenceConfigRequest{
			Name: a.id.String(),
		}
		return a.gcpClient.GetProjectIntelligenceConfig(ctx, req)
	}
	if a.id.Folder != "" {
		req := &pb.GetFolderIntelligenceConfigRequest{
			Name: a.id.String(),
		}
		return a.gcpClient.GetFolderIntelligenceConfig(ctx, req)
	}
	if a.id.Org != "" {
		req := &pb.GetOrganizationIntelligenceConfigRequest{
			Name: a.id.String(),
		}
		return a.gcpClient.GetOrganizationIntelligenceConfig(ctx, req)
	}
	return nil, fmt.Errorf("unknown parent type for IntelligenceConfig %q", a.id)
}

func (a *IntelligenceConfigAdapter) updateGCP(ctx context.Context, resource *pb.IntelligenceConfig, updateMask *fieldmaskpb.FieldMask) (*pb.IntelligenceConfig, error) {
	if a.id.Project != "" {
		req := &pb.UpdateProjectIntelligenceConfigRequest{
			IntelligenceConfig: resource,
			UpdateMask:         updateMask,
		}
		return a.gcpClient.UpdateProjectIntelligenceConfig(ctx, req)
	}
	if a.id.Folder != "" {
		req := &pb.UpdateFolderIntelligenceConfigRequest{
			IntelligenceConfig: resource,
			UpdateMask:         updateMask,
		}
		return a.gcpClient.UpdateFolderIntelligenceConfig(ctx, req)
	}
	if a.id.Org != "" {
		req := &pb.UpdateOrganizationIntelligenceConfigRequest{
			IntelligenceConfig: resource,
			UpdateMask:         updateMask,
		}
		return a.gcpClient.UpdateOrganizationIntelligenceConfig(ctx, req)
	}
	return nil, fmt.Errorf("unknown parent type for IntelligenceConfig %q", a.id)
}
