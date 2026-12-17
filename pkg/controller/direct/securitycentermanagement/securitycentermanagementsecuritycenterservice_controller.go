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
// krm.group: securitycentermanagement.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: SecurityCenterManagementSecurityCenterService

package securitycentermanagement

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/securitycentermanagement/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/securitycentermanagement/apiv1"
	securitycentermanagementpb "cloud.google.com/go/securitycentermanagement/apiv1/securitycentermanagementpb"
	"google.golang.org/api/option"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.SecurityCenterManagementSecurityCenterServiceGVK, NewSecurityCenterServiceModel)
}

func NewSecurityCenterServiceModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelSecurityCenterService{config: *config}, nil
}

var _ directbase.Model = &modelSecurityCenterService{}

type modelSecurityCenterService struct {
	config config.ControllerConfig
}

func (m *modelSecurityCenterService) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.SecurityCenterManagementSecurityCenterService{}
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
	id := i.(*krm.SecurityCenterManagementSecurityCenterServiceIdentity)

	// Get securitycentermanagement GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &SecurityCenterServiceAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelSecurityCenterService) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//securitycentermanagement.googleapis.com/") {
		return nil, nil
	}
	id := &krm.SecurityCenterManagementSecurityCenterServiceIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &SecurityCenterServiceAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelSecurityCenterService) client(ctx context.Context) (*gcp.Client, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building SecurityCenterService client: %w", err)
	}
	return gcpClient, err
}

type SecurityCenterServiceAdapter struct {
	id        *krm.SecurityCenterManagementSecurityCenterServiceIdentity
	gcpClient *gcp.Client
	desired   *krm.SecurityCenterManagementSecurityCenterService
	actual    *securitycentermanagementpb.SecurityCenterService
}

var _ directbase.Adapter = &SecurityCenterServiceAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *SecurityCenterServiceAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting SecurityCenterService", "name", a.id)

	req := &securitycentermanagementpb.GetSecurityCenterServiceRequest{
		Name: a.id.String(),
	}
	securitycenterservicepb, err := a.gcpClient.GetSecurityCenterService(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting SecurityCenterService %q: %w", a.id, err)
	}

	a.actual = securitycenterservicepb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *SecurityCenterServiceAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating (updating singleton) SecurityCenterService", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := SecurityCenterManagementSecurityCenterServiceSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	resource.Name = a.id.String()

	var paths []string
	if a.desired.Spec.IntendedEnablementState != nil {
		paths = append(paths, "intended_enablement_state")
	}
	if a.desired.Spec.Modules != nil {
		paths = append(paths, "modules")
	}
	var updateMask *fieldmaskpb.FieldMask
	if len(paths) > 0 {
		updateMask = &fieldmaskpb.FieldMask{Paths: paths}
	}

	req := &securitycentermanagementpb.UpdateSecurityCenterServiceRequest{
		UpdateMask:            updateMask,
		SecurityCenterService: resource,
	}
	created, err := a.gcpClient.UpdateSecurityCenterService(ctx, req)
	if err != nil {
		return fmt.Errorf("creating SecurityCenterService %s: %w", a.id, err)
	}
	log.V(2).Info("successfully created SecurityCenterService", "name", a.id)

	status := &krm.SecurityCenterManagementSecurityCenterServiceStatus{}
	status.ObservedState = SecurityCenterManagementSecurityCenterServiceObservedState_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *SecurityCenterServiceAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating SecurityCenterService", "name", a.id)

	normalize := func(ctx context.Context, pb *securitycentermanagementpb.SecurityCenterService) error {
		if pb == nil || pb.Modules == nil {
			return nil
		}
		// GCP returns all built-in service modules. For diff comparison, only compare
		// modules that are explicitly configured in the desired spec.
		for k := range pb.Modules {
			if _, ok := a.desired.Spec.Modules[k]; !ok {
				delete(pb.Modules, k)
			}
		}
		return nil
	}

	resource, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		SecurityCenterManagementSecurityCenterServiceSpec_FromProto,
		SecurityCenterManagementSecurityCenterServiceSpec_ToProto,
		normalize,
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
		req := &securitycentermanagementpb.UpdateSecurityCenterServiceRequest{
			UpdateMask:            updateMask,
			SecurityCenterService: resource,
		}
		updated, err = a.gcpClient.UpdateSecurityCenterService(ctx, req)
		if err != nil {
			return fmt.Errorf("updating SecurityCenterService %s: %w", a.id, err)
		}
		log.V(2).Info("successfully updated SecurityCenterService", "name", a.id)
	}

	status := &krm.SecurityCenterManagementSecurityCenterServiceStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = SecurityCenterManagementSecurityCenterServiceObservedState_FromProto(mapCtx, updated)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *SecurityCenterServiceAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.SecurityCenterManagementSecurityCenterService{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(SecurityCenterManagementSecurityCenterServiceSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.Service)
	u.SetGroupVersionKind(krm.SecurityCenterManagementSecurityCenterServiceGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *SecurityCenterServiceAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deletion not supported for SecurityCenterService, removing finalizer without deleting GCP resource", "name", a.id)
	return true, nil
}
