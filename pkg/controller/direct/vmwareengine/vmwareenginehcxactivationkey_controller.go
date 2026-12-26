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
// krm.kind: VMwareEngineHCXActivationKey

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
	registry.RegisterModel(krm.VMwareEngineHCXActivationKeyGVK, NewHcxActivationKeyModel)
}

func NewHcxActivationKeyModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelHcxActivationKey{config: *config}, nil
}

var _ directbase.Model = &modelHcxActivationKey{}

type modelHcxActivationKey struct {
	config config.ControllerConfig
}

func (m *modelHcxActivationKey) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.VMwareEngineHCXActivationKey{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}
	i, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	id := i.(*krm.VMwareEngineHCXActivationKeyIdentity)

	if err := common.NormalizeGreenfieldReferences(ctx, reader, obj, nil); err != nil {
		return nil, fmt.Errorf("normalizing references: %w", err)
	}

	// Get vmwareengine GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &HcxActivationKeyAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelHcxActivationKey) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//vmwareengine.googleapis.com/") {
		return nil, nil
	}
	id := &krm.VMwareEngineHCXActivationKeyIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &HcxActivationKeyAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelHcxActivationKey) client(ctx context.Context) (*gcp.Client, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building HcxActivationKey client: %w", err)
	}
	return gcpClient, err
}

type HcxActivationKeyAdapter struct {
	id        *krm.VMwareEngineHCXActivationKeyIdentity
	gcpClient *gcp.Client
	desired   *krm.VMwareEngineHCXActivationKey
	actual    *vmwareenginepb.HcxActivationKey
}

var _ directbase.Adapter = &HcxActivationKeyAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *HcxActivationKeyAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting HcxActivationKey", "name", a.id)

	req := &vmwareenginepb.GetHcxActivationKeyRequest{
		Name: a.id.String(),
	}
	hcxactivationkeypb, err := a.gcpClient.GetHcxActivationKey(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting HcxActivationKey %q: %w", a.id, err)
	}

	a.actual = hcxactivationkeypb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *HcxActivationKeyAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating HcxActivationKey", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := VMwareEngineHCXActivationKeySpec_v1alpha1_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	req := &vmwareenginepb.CreateHcxActivationKeyRequest{
		Parent:             a.id.ParentString(),
		HcxActivationKeyId: a.id.HcxActivationKey,
		HcxActivationKey:   resource,
	}
	op, err := a.gcpClient.CreateHcxActivationKey(ctx, req)
	if err != nil {
		return fmt.Errorf("creating HcxActivationKey %s: %w", a.id, err)
	}
	created, err := op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("HcxActivationKey %s waiting creation: %w", a.id, err)
	}
	log.V(2).Info("successfully created HcxActivationKey", "name", a.id)

	status := &krm.VMwareEngineHCXActivationKeyStatus{}
	status.ObservedState = VMwareEngineHCXActivationKeyObservedState_v1alpha1_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *HcxActivationKeyAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating HcxActivationKey", "name", a.id)

	diffRes, err := common.CompareSpecifiedSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		VMwareEngineHCXActivationKeySpec_v1alpha1_FromProto,
		VMwareEngineHCXActivationKeySpec_v1alpha1_ToProto,
		nil,
	)
	if err != nil {
		return err
	}
	if !diffRes.Empty() {
		diffRes.Diff.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, diffRes.Diff)
		return fmt.Errorf("updating VMwareEngineHCXActivationKey is not supported, fields modified: %v", diffRes.FieldMask.Paths)
	}

	status := &krm.VMwareEngineHCXActivationKeyStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = VMwareEngineHCXActivationKeyObservedState_v1alpha1_FromProto(mapCtx, a.actual)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *HcxActivationKeyAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.VMwareEngineHCXActivationKey{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(VMwareEngineHCXActivationKeySpec_v1alpha1_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.VMwareEngineHCXActivationKeyGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *HcxActivationKeyAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deletion not supported for HcxActivationKey, removing finalizer without deleting GCP resource", "name", a.id)
	return true, nil
}
