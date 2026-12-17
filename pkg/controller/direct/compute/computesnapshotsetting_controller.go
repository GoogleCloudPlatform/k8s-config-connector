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
// krm.group: compute.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: ComputeSnapshotSetting

package compute

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/compute/apiv1"
	computepb "cloud.google.com/go/compute/apiv1/computepb"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.ComputeSnapshotSettingGVK, NewSnapshotSettingsModel)
}

func NewSnapshotSettingsModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelSnapshotSettings{config: *config}, nil
}

var _ directbase.Model = &modelSnapshotSettings{}

type modelSnapshotSettings struct {
	config config.ControllerConfig
}

func (m *modelSnapshotSettings) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.ComputeSnapshotSetting{}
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
	id := i.(*krm.ComputeSnapshotSettingIdentity)

	// Get compute GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &SnapshotSettingsAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelSnapshotSettings) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	id := &krm.ComputeSnapshotSettingIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &SnapshotSettingsAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelSnapshotSettings) client(ctx context.Context) (*gcp.SnapshotSettingsClient, error) {
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewSnapshotSettingsRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building SnapshotSettings client: %w", err)
	}
	return gcpClient, err
}

type SnapshotSettingsAdapter struct {
	id        *krm.ComputeSnapshotSettingIdentity
	gcpClient *gcp.SnapshotSettingsClient
	desired   *krm.ComputeSnapshotSetting
	actual    *computepb.SnapshotSettings
}

var _ directbase.Adapter = &SnapshotSettingsAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *SnapshotSettingsAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting SnapshotSettings", "name", a.id)

	req := &computepb.GetSnapshotSettingRequest{
		Project: a.id.Project,
	}
	actual, err := a.gcpClient.Get(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting ComputeSnapshotSetting %q: %w", a.id.String(), err)
	}

	a.actual = actual
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *SnapshotSettingsAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	return fmt.Errorf("create not supported for %s (use Update)", krm.ComputeSnapshotSettingGVK)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *SnapshotSettingsAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating SnapshotSettings", "name", a.id)

	mapCtx := &direct.MapContext{}
	desiredProto := ComputeSnapshotSettingSpec_v1alpha1_ToProto(mapCtx, &a.desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	_, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		ComputeSnapshotSettingSpec_v1alpha1_FromProto,
		ComputeSnapshotSettingSpec_v1alpha1_ToProto,
		nil,
	)
	if err != nil {
		return err
	}
	if report.HasDiff() {
		report.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, report)

		var mask string
		if updateMask != nil && len(updateMask.Paths) > 0 {
			mask = strings.Join(updateMask.Paths, ",")
		}
		if mask == "" {
			mask = "storageLocation"
		}

		req := &computepb.PatchSnapshotSettingRequest{
			Project:                  a.id.Project,
			SnapshotSettingsResource: desiredProto,
			UpdateMask:               direct.LazyPtr(mask),
		}
		op, err := a.gcpClient.Patch(ctx, req)
		if err != nil {
			return fmt.Errorf("updating ComputeSnapshotSetting %s: %w", a.id.String(), err)
		}
		if err := op.Wait(ctx); err != nil {
			return fmt.Errorf("waiting ComputeSnapshotSetting %s update: %w", a.id.String(), err)
		}
		log.V(2).Info("successfully updated ComputeSnapshotSetting", "name", a.id.String())
	}

	status := &krm.ComputeSnapshotSettingStatus{}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *SnapshotSettingsAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.ComputeSnapshotSetting{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(ComputeSnapshotSettingSpec_v1alpha1_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.ComputeSnapshotSettingGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *SnapshotSettingsAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deletion not supported for SnapshotSettings, removing finalizer without deleting GCP resource", "name", a.id)
	return true, nil
}
