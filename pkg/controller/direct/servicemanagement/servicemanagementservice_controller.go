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
// krm.group: servicemanagement.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: ServiceManagementService

package servicemanagement

import (
	"context"
	"fmt"
	"strings"

	gcp "cloud.google.com/go/servicemanagement/apiv1"
	servicemanagementpb "cloud.google.com/go/servicemanagement/apiv1/servicemanagementpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/servicemanagement/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	"google.golang.org/api/option"
	serviceconfig "google.golang.org/genproto/googleapis/api/serviceconfig"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.ServiceManagementServiceGVK, NewServiceModel)
}

func NewServiceModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelService{config: *config}, nil
}

var _ directbase.Model = &modelService{}

type modelService struct {
	config config.ControllerConfig
}

func (m *modelService) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.ServiceManagementService{}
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
	id := i.(*krm.ServiceManagementServiceIdentity)

	// Get servicemanagement GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &ServiceAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelService) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//servicemanagement.googleapis.com/") {
		return nil, nil
	}
	id := &krm.ServiceManagementServiceIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &ServiceAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}

func (m *modelService) client(ctx context.Context) (*gcp.ServiceManagerClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewServiceManagerRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building Service client: %w", err)
	}
	return gcpClient, err
}

type ServiceAdapter struct {
	id        *krm.ServiceManagementServiceIdentity
	gcpClient *gcp.ServiceManagerClient
	desired   *krm.ServiceManagementService
	actual    *serviceconfig.Service
}

var _ directbase.Adapter = &ServiceAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *ServiceAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting Service", "name", a.id)

	req := &servicemanagementpb.GetServiceConfigRequest{
		ServiceName: a.id.Service,
		ConfigId:    a.id.Config,
		View:        servicemanagementpb.GetServiceConfigRequest_FULL,
	}
	actual, err := a.gcpClient.GetServiceConfig(ctx, req)
	if err != nil {
		if isNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting Service %q: %w", a.id, err)
	}
	a.actual = actual
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *ServiceAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating Service", "name", a.id)

	mapCtx := &direct.MapContext{}
	desiredProto := ServiceManagementServiceSpec_ToProto(mapCtx, &a.desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	if desiredProto == nil {
		desiredProto = &serviceconfig.Service{}
	}
	desiredProto.Name = a.id.Service
	desiredProto.Id = a.id.Config

	req := &servicemanagementpb.CreateServiceConfigRequest{
		ServiceName:   a.id.Service,
		ServiceConfig: desiredProto,
	}
	created, err := a.gcpClient.CreateServiceConfig(ctx, req)
	if err != nil {
		return fmt.Errorf("creating Service %q: %w", a.id, err)
	}
	log.V(2).Info("successfully created Service", "name", a.id)

	return a.setStatus(ctx, createOp, created)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *ServiceAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating Service", "name", a.id)

	_, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		ServiceManagementServiceSpec_FromProto,
		ServiceManagementServiceSpec_ToProto,
		nil,
	)
	if err != nil {
		return err
	}
	if report.HasDiff() {
		report.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, report)
		return fmt.Errorf("updating ServiceManagementService is not supported, fields modified: %v", updateMask.Paths)
	}

	return a.setStatus(ctx, updateOp, a.actual)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *ServiceAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.ServiceManagementService{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(ServiceManagementServiceSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.ParentRef = &krm.ServiceManagementManagedServiceRef{
		External: a.id.ParentString(),
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.Config)
	u.SetGroupVersionKind(krm.ServiceManagementServiceGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *ServiceAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deletion not supported for Service, removing finalizer without deleting GCP resource", "name", a.id)
	return true, nil
}

func (a *ServiceAdapter) setStatus(ctx context.Context, op directbase.Operation, actual *serviceconfig.Service) error {
	status := &krm.ServiceManagementServiceStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = ServiceManagementServiceObservedState_FromProto(mapCtx, actual)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return op.UpdateStatus(ctx, status, nil)
}
