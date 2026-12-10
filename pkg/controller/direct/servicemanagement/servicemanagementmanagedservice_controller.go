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
// krm.kind: ServiceManagementManagedService

package servicemanagement

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/servicemanagement/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/servicemanagement/apiv1"
	servicemanagementpb "cloud.google.com/go/servicemanagement/apiv1/servicemanagementpb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.ServiceManagementManagedServiceGVK, NewManagedServiceModel)
}

func NewManagedServiceModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelManagedService{config: *config}, nil
}

var _ directbase.Model = &modelManagedService{}

type modelManagedService struct {
	config config.ControllerConfig
}

func (m *modelManagedService) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.ServiceManagementManagedService{}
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
	id := i.(*krm.ServiceManagementManagedServiceIdentity)

	// Get servicemanagement GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &ManagedServiceAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelManagedService) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//servicemanagement.googleapis.com/") {
		return nil, nil
	}
	id := &krm.ServiceManagementManagedServiceIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &ManagedServiceAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}

func (m *modelManagedService) client(ctx context.Context) (*gcp.ServiceManagerClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewServiceManagerRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building ManagedService client: %w", err)
	}
	return gcpClient, err
}

type ManagedServiceAdapter struct {
	id        *krm.ServiceManagementManagedServiceIdentity
	gcpClient *gcp.ServiceManagerClient
	desired   *krm.ServiceManagementManagedService
	actual    *servicemanagementpb.ManagedService
}

var _ directbase.Adapter = &ManagedServiceAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *ManagedServiceAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting ManagedService", "name", a.id)

	req := &servicemanagementpb.GetServiceRequest{
		ServiceName: a.id.Service,
	}
	actual, err := a.gcpClient.GetService(ctx, req)
	if err != nil {
		if isNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting ManagedService %q: %w", a.id.Service, err)
	}
	a.actual = actual
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *ManagedServiceAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating ManagedService", "name", a.id)

	mapCtx := &direct.MapContext{}
	desiredProto := ServiceManagementManagedServiceSpec_ToProto(mapCtx, &a.desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	if desiredProto == nil {
		desiredProto = &servicemanagementpb.ManagedService{}
	}
	desiredProto.ServiceName = a.id.Service

	req := &servicemanagementpb.CreateServiceRequest{
		Service: desiredProto,
	}
	op, err := a.gcpClient.CreateService(ctx, req)
	if err != nil {
		return fmt.Errorf("creating ManagedService %q: %w", a.id.Service, err)
	}

	_, err = op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("waiting for ManagedService %q creation: %w", a.id.Service, err)
	}
	log.V(2).Info("successfully created ManagedService", "name", a.id)

	getReq := &servicemanagementpb.GetServiceRequest{
		ServiceName: a.id.Service,
	}
	created, err := a.gcpClient.GetService(ctx, getReq)
	if err != nil {
		return fmt.Errorf("getting ManagedService %q after creation: %w", a.id.Service, err)
	}

	return a.setStatus(ctx, createOp, created)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *ManagedServiceAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating ManagedService", "name", a.id)

	_, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		ServiceManagementManagedServiceSpec_FromProto,
		ServiceManagementManagedServiceSpec_ToProto,
		nil,
	)
	if err != nil {
		return err
	}
	if report.HasDiff() {
		report.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, report)
		return fmt.Errorf("updating ServiceManagementManagedService is not supported, fields modified: %v", updateMask.Paths)
	}

	return a.setStatus(ctx, updateOp, a.actual)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *ManagedServiceAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.ServiceManagementManagedService{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(ServiceManagementManagedServiceSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.Service)
	u.SetGroupVersionKind(krm.ServiceManagementManagedServiceGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *ManagedServiceAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting ManagedService", "name", a.id)

	req := &servicemanagementpb.DeleteServiceRequest{
		ServiceName: a.id.Service,
	}
	op, err := a.gcpClient.DeleteService(ctx, req)
	if err != nil {
		if isNotFound(err) {
			return true, nil
		}
		return false, fmt.Errorf("deleting ManagedService %q: %w", a.id.Service, err)
	}
	log.V(2).Info("successfully deleted ManagedService", "name", a.id)

	if err := op.Wait(ctx); err != nil {
		return false, fmt.Errorf("waiting for ManagedService %q deletion: %w", a.id.Service, err)
	}
	return true, nil
}

func (a *ManagedServiceAdapter) setStatus(ctx context.Context, op directbase.Operation, actual *servicemanagementpb.ManagedService) error {
	status := &krm.ServiceManagementManagedServiceStatus{}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return op.UpdateStatus(ctx, status, nil)
}

func isNotFound(err error) bool {
	if err == nil {
		return false
	}
	if direct.IsNotFound(err) {
		return true
	}
	if strings.Contains(err.Error(), "not found or permission denied") {
		return true
	}
	return false
}
