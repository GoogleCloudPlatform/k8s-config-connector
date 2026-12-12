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
// krm.kind: ServiceManagementRollout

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
	registry.RegisterModel(krm.ServiceManagementRolloutGVK, NewRolloutModel)
}

func NewRolloutModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelRollout{config: *config}, nil
}

var _ directbase.Model = &modelRollout{}

type modelRollout struct {
	config config.ControllerConfig
}

func (m *modelRollout) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.ServiceManagementRollout{}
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
	id := i.(*krm.ServiceManagementRolloutIdentity)

	// Get servicemanagement GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &RolloutAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelRollout) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//servicemanagement.googleapis.com/") {
		return nil, nil
	}
	id := &krm.ServiceManagementRolloutIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &RolloutAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}

func (m *modelRollout) client(ctx context.Context) (*gcp.ServiceManagerClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewServiceManagerRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building Rollout client: %w", err)
	}
	return gcpClient, err
}

type RolloutAdapter struct {
	id        *krm.ServiceManagementRolloutIdentity
	gcpClient *gcp.ServiceManagerClient
	desired   *krm.ServiceManagementRollout
	actual    *servicemanagementpb.Rollout
}

var _ directbase.Adapter = &RolloutAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *RolloutAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting Rollout", "name", a.id)

	req := &servicemanagementpb.GetServiceRolloutRequest{
		ServiceName: a.id.Servicename,
		RolloutId:   a.id.Rolloutid,
	}
	actual, err := a.gcpClient.GetServiceRollout(ctx, req)
	if err != nil {
		if isNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting Rollout %q: %w", a.id, err)
	}
	a.actual = actual
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *RolloutAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating Rollout", "name", a.id)

	mapCtx := &direct.MapContext{}
	desired := ServiceManagementRolloutSpec_ToProto(mapCtx, &a.desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	if desired == nil {
		desired = &servicemanagementpb.Rollout{}
	}
	desired.RolloutId = a.id.Rolloutid
	desired.ServiceName = a.id.Servicename

	req := &servicemanagementpb.CreateServiceRolloutRequest{
		ServiceName: a.id.Servicename,
		Rollout:     desired,
	}

	op, err := a.gcpClient.CreateServiceRollout(ctx, req)
	if err != nil {
		return fmt.Errorf("creating Rollout %s: %w", a.id, err)
	}

	created, err := op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("waiting for Rollout %s creation: %w", a.id, err)
	}
	log.V(2).Info("successfully created Rollout", "name", a.id)

	getReq := &servicemanagementpb.GetServiceRolloutRequest{
		ServiceName: a.id.Servicename,
		RolloutId:   a.id.Rolloutid,
	}
	if created != nil && created.GetRolloutId() != "" {
		getReq.RolloutId = created.GetRolloutId()
		a.id.Rolloutid = created.GetRolloutId()
	}
	actual, err := a.gcpClient.GetServiceRollout(ctx, getReq)
	if err != nil {
		return fmt.Errorf("getting Rollout %q after creation: %w", a.id, err)
	}

	return a.setStatus(ctx, createOp, actual)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *RolloutAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating Rollout", "name", a.id)

	_, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		ServiceManagementRolloutSpec_FromProto,
		ServiceManagementRolloutSpec_ToProto,
		nil,
	)
	if err != nil {
		return err
	}
	if report.HasDiff() {
		report.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, report)
		return fmt.Errorf("updating ServiceManagementRollout is not supported, fields modified: %v", updateMask.Paths)
	}

	return a.setStatus(ctx, updateOp, a.actual)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *RolloutAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.ServiceManagementRollout{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(ServiceManagementRolloutSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.ParentRef = &krm.ServiceManagementManagedServiceRef{
		External: "services/" + a.id.Servicename,
	}

	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.Rolloutid)
	u.SetGroupVersionKind(krm.ServiceManagementRolloutGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *RolloutAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deletion not supported for Rollout, removing finalizer without deleting GCP resource", "name", a.id)
	return true, nil
}

func (a *RolloutAdapter) setStatus(ctx context.Context, op directbase.Operation, actual *servicemanagementpb.Rollout) error {
	status := &krm.ServiceManagementRolloutStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = ServiceManagementRolloutObservedState_FromProto(mapCtx, actual)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return op.UpdateStatus(ctx, status, nil)
}
