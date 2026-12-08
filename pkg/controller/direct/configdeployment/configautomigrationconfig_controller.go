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
// krm.group: configdeployment.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: ConfigAutoMigrationConfig

package configdeployment

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/configdeployment/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/config/apiv1"
	configpb "cloud.google.com/go/config/apiv1/configpb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.ConfigAutoMigrationConfigGVK, NewAutoMigrationConfigModel)
}

func NewAutoMigrationConfigModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelAutoMigrationConfig{config: *config}, nil
}

var _ directbase.Model = &modelAutoMigrationConfig{}

type modelAutoMigrationConfig struct {
	config config.ControllerConfig
}

func (m *modelAutoMigrationConfig) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.ConfigAutoMigrationConfig{}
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
	id := i.(*krm.ConfigAutoMigrationConfigIdentity)

	// Get configdeployment GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &AutoMigrationConfigAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelAutoMigrationConfig) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//config.googleapis.com/") {
		return nil, nil
	}
	id := &krm.ConfigAutoMigrationConfigIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &AutoMigrationConfigAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelAutoMigrationConfig) client(ctx context.Context) (*gcp.Client, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building AutoMigrationConfig client: %w", err)
	}
	return gcpClient, err
}

type AutoMigrationConfigAdapter struct {
	id        *krm.ConfigAutoMigrationConfigIdentity
	gcpClient *gcp.Client
	desired   *krm.ConfigAutoMigrationConfig
	actual    *configpb.AutoMigrationConfig
}

var _ directbase.Adapter = &AutoMigrationConfigAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *AutoMigrationConfigAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting AutoMigrationConfig", "name", a.id)

	req := &configpb.GetAutoMigrationConfigRequest{
		Name: a.id.String(),
	}
	automigrationconfigpb, err := a.gcpClient.GetAutoMigrationConfig(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting AutoMigrationConfig %q: %w", a.id, err)
	}

	a.actual = automigrationconfigpb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *AutoMigrationConfigAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating (updating singleton) AutoMigrationConfig", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := ConfigAutoMigrationConfigSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	resource.Name = a.id.String()

	req := &configpb.UpdateAutoMigrationConfigRequest{
		AutoMigrationConfig: resource,
	}
	op, err := a.gcpClient.UpdateAutoMigrationConfig(ctx, req)
	if err != nil {
		return fmt.Errorf("creating AutoMigrationConfig %s: %w", a.id, err)
	}
	created, err := op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("AutoMigrationConfig %s waiting creation: %w", a.id, err)
	}
	log.V(2).Info("successfully created AutoMigrationConfig", "name", a.id)

	status := &krm.ConfigAutoMigrationConfigStatus{}
	status.ObservedState = ConfigAutoMigrationConfigObservedState_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *AutoMigrationConfigAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating AutoMigrationConfig", "name", a.id)

	resource, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		ConfigAutoMigrationConfigSpec_FromProto,
		ConfigAutoMigrationConfigSpec_ToProto,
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
		req := &configpb.UpdateAutoMigrationConfigRequest{
			UpdateMask:          updateMask,
			AutoMigrationConfig: resource,
		}
		op, err := a.gcpClient.UpdateAutoMigrationConfig(ctx, req)
		if err != nil {
			return fmt.Errorf("updating AutoMigrationConfig %s: %w", a.id, err)
		}
		updated, err = op.Wait(ctx)
		if err != nil {
			return fmt.Errorf("AutoMigrationConfig %s waiting update: %w", a.id, err)
		}
		log.V(2).Info("successfully updated AutoMigrationConfig", "name", a.id)
	}

	status := &krm.ConfigAutoMigrationConfigStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = ConfigAutoMigrationConfigObservedState_FromProto(mapCtx, updated)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *AutoMigrationConfigAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.ConfigAutoMigrationConfig{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(ConfigAutoMigrationConfigSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.ConfigAutoMigrationConfigGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *AutoMigrationConfigAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deletion not supported for AutoMigrationConfig, removing finalizer without deleting GCP resource", "name", a.id)
	return true, nil
}
