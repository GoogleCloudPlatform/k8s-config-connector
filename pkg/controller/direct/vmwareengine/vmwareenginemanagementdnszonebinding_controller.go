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
// krm.group: vmwareengine.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: VMwareEngineManagementDNSZoneBinding

package vmwareengine

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/vmwareengine/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/vmwareengine/apiv1"
	vmwareenginepb "cloud.google.com/go/vmwareengine/apiv1/vmwareenginepb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.VMwareEngineManagementDNSZoneBindingGVK, NewManagementDnsZoneBindingModel)
}

func NewManagementDnsZoneBindingModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelManagementDnsZoneBinding{config: *config}, nil
}

var _ directbase.Model = &modelManagementDnsZoneBinding{}

type modelManagementDnsZoneBinding struct {
	config config.ControllerConfig
}

func (m *modelManagementDnsZoneBinding) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.VMwareEngineManagementDNSZoneBinding{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}
	i, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	id := i.(*krm.VMwareEngineManagementDNSZoneBindingIdentity)

	if err := common.NormalizeGreenfieldReferences(ctx, reader, obj, nil); err != nil {
		return nil, fmt.Errorf("normalizing references: %w", err)
	}

	// Get vmwareengine GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &ManagementDnsZoneBindingAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelManagementDnsZoneBinding) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//vmwareengine.googleapis.com/") {
		return nil, nil
	}
	id := &krm.VMwareEngineManagementDNSZoneBindingIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &ManagementDnsZoneBindingAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelManagementDnsZoneBinding) client(ctx context.Context) (*gcp.Client, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building ManagementDnsZoneBinding client: %w", err)
	}
	return gcpClient, err
}

type ManagementDnsZoneBindingAdapter struct {
	id        *krm.VMwareEngineManagementDNSZoneBindingIdentity
	gcpClient *gcp.Client
	desired   *krm.VMwareEngineManagementDNSZoneBinding
	actual    *vmwareenginepb.ManagementDnsZoneBinding
}

var _ directbase.Adapter = &ManagementDnsZoneBindingAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *ManagementDnsZoneBindingAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting ManagementDnsZoneBinding", "name", a.id)

	req := &vmwareenginepb.GetManagementDnsZoneBindingRequest{
		Name: a.id.String(),
	}
	managementdnszonebindingpb, err := a.gcpClient.GetManagementDnsZoneBinding(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting ManagementDnsZoneBinding %q: %w", a.id, err)
	}

	a.actual = managementdnszonebindingpb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *ManagementDnsZoneBindingAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating ManagementDnsZoneBinding", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := VMwareEngineManagementDNSZoneBindingSpec_v1alpha1_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	req := &vmwareenginepb.CreateManagementDnsZoneBindingRequest{
		Parent:                     a.id.ParentString(),
		ManagementDnsZoneBindingId: a.id.ManagementDnsZoneBinding,
		ManagementDnsZoneBinding:   resource,
	}
	op, err := a.gcpClient.CreateManagementDnsZoneBinding(ctx, req)
	if err != nil {
		return fmt.Errorf("creating ManagementDnsZoneBinding %s: %w", a.id, err)
	}
	created, err := op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("ManagementDnsZoneBinding %s waiting creation: %w", a.id, err)
	}
	log.V(2).Info("successfully created ManagementDnsZoneBinding", "name", a.id)

	status := &krm.VMwareEngineManagementDNSZoneBindingStatus{}
	status.ObservedState = VMwareEngineManagementDNSZoneBindingObservedState_v1alpha1_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *ManagementDnsZoneBindingAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating ManagementDnsZoneBinding", "name", a.id)

	diffRes, err := common.CompareSpecifiedSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		VMwareEngineManagementDNSZoneBindingSpec_v1alpha1_FromProto,
		VMwareEngineManagementDNSZoneBindingSpec_v1alpha1_ToProto,
		nil,
	)
	if err != nil {
		return err
	}
	updated := a.actual
	if diffRes.Empty() {
		log.V(2).Info("no field needs update", "name", a.id)
	} else {
		diffRes.Diff.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, diffRes.Diff)
		diffRes.MergedDesired.Name = a.id.String()
		req := &vmwareenginepb.UpdateManagementDnsZoneBindingRequest{
			UpdateMask:               diffRes.FieldMask,
			ManagementDnsZoneBinding: diffRes.MergedDesired,
		}
		op, err := a.gcpClient.UpdateManagementDnsZoneBinding(ctx, req)
		if err != nil {
			return fmt.Errorf("updating ManagementDnsZoneBinding %s: %w", a.id, err)
		}
		updated, err = op.Wait(ctx)
		if err != nil {
			return fmt.Errorf("ManagementDnsZoneBinding %s waiting update: %w", a.id, err)
		}
		log.V(2).Info("successfully updated ManagementDnsZoneBinding", "name", a.id)
	}

	status := &krm.VMwareEngineManagementDNSZoneBindingStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = VMwareEngineManagementDNSZoneBindingObservedState_v1alpha1_FromProto(mapCtx, updated)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *ManagementDnsZoneBindingAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.VMwareEngineManagementDNSZoneBinding{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(VMwareEngineManagementDNSZoneBindingSpec_v1alpha1_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.VMwareEngineManagementDNSZoneBindingGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *ManagementDnsZoneBindingAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting ManagementDnsZoneBinding", "name", a.id)

	req := &vmwareenginepb.DeleteManagementDnsZoneBindingRequest{
		Name: a.id.String(),
	}
	op, err := a.gcpClient.DeleteManagementDnsZoneBinding(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent ManagementDnsZoneBinding, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting ManagementDnsZoneBinding %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted ManagementDnsZoneBinding", "name", a.id)
	err = op.Wait(ctx)
	if err != nil {
		if direct.IsNotFound(err) || strings.Contains(err.Error(), "missing \"value\" field") {
			return true, nil
		}
		return false, fmt.Errorf("waiting delete ManagementDnsZoneBinding %s: %w", a.id, err)
	}
	return true, nil
}
