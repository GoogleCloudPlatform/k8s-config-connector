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
// krm.group: retail.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: RetailAttributesConfig

package retail

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/retail/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/retail/apiv2"
	retailpb "cloud.google.com/go/retail/apiv2/retailpb"
	"google.golang.org/api/option"
	"google.golang.org/protobuf/proto"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.RetailAttributesConfigGVK, NewAttributesConfigModel)
}

func NewAttributesConfigModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelAttributesConfig{config: *config}, nil
}

var _ directbase.Model = &modelAttributesConfig{}

type modelAttributesConfig struct {
	config config.ControllerConfig
}

func (m *modelAttributesConfig) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.RetailAttributesConfig{}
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
	id := i.(*krm.RetailAttributesConfigIdentity)

	// Get retail GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &AttributesConfigAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelAttributesConfig) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//retail.googleapis.com/") {
		return nil, nil
	}
	id := &krm.RetailAttributesConfigIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &AttributesConfigAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelAttributesConfig) client(ctx context.Context) (*gcp.CatalogClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewCatalogRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building AttributesConfig client: %w", err)
	}
	return gcpClient, err
}

type AttributesConfigAdapter struct {
	id        *krm.RetailAttributesConfigIdentity
	gcpClient *gcp.CatalogClient
	desired   *krm.RetailAttributesConfig
	actual    *retailpb.AttributesConfig
}

var _ directbase.Adapter = &AttributesConfigAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *AttributesConfigAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting AttributesConfig", "name", a.id)

	req := &retailpb.GetAttributesConfigRequest{
		Name: a.id.String(),
	}
	attributesconfigpb, err := a.gcpClient.GetAttributesConfig(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting AttributesConfig %q: %w", a.id, err)
	}

	a.actual = attributesconfigpb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *AttributesConfigAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating (updating singleton) AttributesConfig", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := RetailAttributesConfigSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	resource.Name = a.id.String()

	req := &retailpb.UpdateAttributesConfigRequest{
		AttributesConfig: resource,
	}
	created, err := a.gcpClient.UpdateAttributesConfig(ctx, req)
	if err != nil {
		return fmt.Errorf("creating AttributesConfig %s: %w", a.id, err)
	}
	log.V(2).Info("successfully created AttributesConfig", "name", a.id)

	status := &krm.RetailAttributesConfigStatus{}
	status.ObservedState = RetailAttributesConfigObservedState_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *AttributesConfigAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating AttributesConfig", "name", a.id)

	actualCopy := proto.Clone(a.actual).(*retailpb.AttributesConfig)
	if actualCopy.CatalogAttributes != nil && a.desired.Spec.CatalogAttributes != nil {
		for key := range actualCopy.CatalogAttributes {
			if _, ok := a.desired.Spec.CatalogAttributes[key]; !ok {
				delete(actualCopy.CatalogAttributes, key)
			}
		}
	}

	resource, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		actualCopy,
		RetailAttributesConfigSpec_FromProto,
		RetailAttributesConfigSpec_ToProto,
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
		req := &retailpb.UpdateAttributesConfigRequest{
			UpdateMask:       updateMask,
			AttributesConfig: resource,
		}
		updated, err = a.gcpClient.UpdateAttributesConfig(ctx, req)
		if err != nil {
			return fmt.Errorf("updating AttributesConfig %s: %w", a.id, err)
		}
		log.V(2).Info("successfully updated AttributesConfig", "name", a.id)
	}

	status := &krm.RetailAttributesConfigStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = RetailAttributesConfigObservedState_FromProto(mapCtx, updated)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *AttributesConfigAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.RetailAttributesConfig{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(RetailAttributesConfigSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.RetailAttributesConfigGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *AttributesConfigAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deletion not supported for AttributesConfig, removing finalizer without deleting GCP resource", "name", a.id)
	return true, nil
}
