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
// krm.kind: ComputeInstanceSetting

package compute

import (
	"context"
	"fmt"
	"sort"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/v1alpha1"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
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
	registry.RegisterModel(krm.ComputeInstanceSettingGVK, NewInstanceSettingsModel)
}

func NewInstanceSettingsModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelInstanceSettings{config: *config}, nil
}

var _ directbase.Model = &modelInstanceSettings{}

type modelInstanceSettings struct {
	config config.ControllerConfig
}

func (m *modelInstanceSettings) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.ComputeInstanceSetting{}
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
	id := i.(*krm.ComputeInstanceSettingIdentity)

	// Get compute GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &InstanceSettingsAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelInstanceSettings) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//compute.googleapis.com/") {
		return nil, nil
	}
	id := &krm.ComputeInstanceSettingIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &InstanceSettingsAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}

func (m *modelInstanceSettings) client(ctx context.Context) (*gcp.InstanceSettingsClient, error) {
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewInstanceSettingsRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building InstanceSettings client: %w", err)
	}
	return gcpClient, nil
}

type InstanceSettingsAdapter struct {
	id        *krm.ComputeInstanceSettingIdentity
	gcpClient *gcp.InstanceSettingsClient
	desired   *krm.ComputeInstanceSetting
	actual    *computepb.InstanceSettings
}

var _ directbase.Adapter = &InstanceSettingsAdapter{}

func (a *InstanceSettingsAdapter) get(ctx context.Context) (*computepb.InstanceSettings, error) {
	req := &computepb.GetInstanceSettingRequest{
		Project: a.id.Project,
		Zone:    a.id.Zone,
	}
	return a.gcpClient.Get(ctx, req)
}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *InstanceSettingsAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting InstanceSettings", "name", a.id)

	actual, err := a.get(ctx)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting InstanceSettings %q: %w", a.id, err)
	}
	a.actual = actual
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
// For singleton InstanceSettings, Create patches the existing resource.
func (a *InstanceSettingsAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating (updating singleton) InstanceSettings", "name", a.id)

	if a.actual == nil {
		actual, err := a.get(ctx)
		if err != nil {
			return fmt.Errorf("getting InstanceSettings %q before create: %w", a.id, err)
		}
		a.actual = actual
	}

	mapCtx := &direct.MapContext{}
	resource := ComputeInstanceSettingSpec_v1alpha1_ToProto(mapCtx, &a.desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	updateMaskPaths := computeInstanceSettingUpdateMask(a.desired, a.actual)
	if len(updateMaskPaths) > 0 {
		resource.Fingerprint = a.actual.Fingerprint
		maskStr := strings.Join(updateMaskPaths, ",")

		req := &computepb.PatchInstanceSettingRequest{
			Project:                  a.id.Project,
			Zone:                     a.id.Zone,
			InstanceSettingsResource: resource,
			UpdateMask:               direct.LazyPtr(maskStr),
		}
		op, err := a.gcpClient.Patch(ctx, req)
		if err != nil {
			return fmt.Errorf("patching InstanceSettings %s: %w", a.id, err)
		}
		if err := op.Wait(ctx); err != nil {
			return fmt.Errorf("waiting for InstanceSettings %s patch: %w", a.id, err)
		}
		log.V(2).Info("successfully patched InstanceSettings", "name", a.id)
	}

	latest, err := a.get(ctx)
	if err != nil {
		return fmt.Errorf("getting InstanceSettings %s after create: %w", a.id, err)
	}
	return a.setStatus(ctx, createOp, latest)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *InstanceSettingsAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating InstanceSettings", "name", a.id)

	normalize := func(ctx context.Context, pb *computepb.InstanceSettings) error {
		pb.Fingerprint = nil
		return nil
	}

	resource, report, _, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		ComputeInstanceSettingSpec_v1alpha1_FromProto,
		ComputeInstanceSettingSpec_v1alpha1_ToProto,
		normalize,
	)
	if err != nil {
		return err
	}

	if !report.HasDiff() {
		log.V(2).Info("no field needs update", "name", a.id.String())
		return a.setStatus(ctx, updateOp, a.actual)
	}

	report.Object = updateOp.GetUnstructured()
	structuredreporting.ReportDiff(ctx, report)

	updateMaskPaths := computeInstanceSettingUpdateMask(a.desired, a.actual)
	if len(updateMaskPaths) == 0 {
		log.V(2).Info("no field needs update", "name", a.id.String())
		return a.setStatus(ctx, updateOp, a.actual)
	}

	resource.Fingerprint = a.actual.Fingerprint
	maskStr := strings.Join(updateMaskPaths, ",")

	req := &computepb.PatchInstanceSettingRequest{
		Project:                  a.id.Project,
		Zone:                     a.id.Zone,
		InstanceSettingsResource: resource,
		UpdateMask:               direct.LazyPtr(maskStr),
	}
	op, err := a.gcpClient.Patch(ctx, req)
	if err != nil {
		return fmt.Errorf("updating ComputeInstanceSetting %s: %w", a.id, err)
	}
	if err := op.Wait(ctx); err != nil {
		return fmt.Errorf("waiting for ComputeInstanceSetting %s update: %w", a.id, err)
	}
	log.V(2).Info("successfully updated ComputeInstanceSetting", "name", a.id)

	latest, err := a.get(ctx)
	if err != nil {
		return fmt.Errorf("getting ComputeInstanceSetting %s after update: %w", a.id, err)
	}
	return a.setStatus(ctx, updateOp, latest)
}

func computeInstanceSettingUpdateMask(desired *krm.ComputeInstanceSetting, actual *computepb.InstanceSettings) []string {
	keys := make(map[string]bool)
	if desired.Spec.Metadata != nil {
		for k := range desired.Spec.Metadata.Items {
			keys[k] = true
		}
	}
	if actual != nil && actual.Metadata != nil {
		for k := range actual.Metadata.Items {
			keys[k] = true
		}
	}
	var paths []string
	for k := range keys {
		paths = append(paths, "metadata.items."+k)
	}
	sort.Strings(paths)
	return paths
}

func (a *InstanceSettingsAdapter) setStatus(ctx context.Context, op directbase.Operation, actual *computepb.InstanceSettings) error {
	status := &krm.ComputeInstanceSettingStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = ComputeInstanceSettingObservedState_v1alpha1_FromProto(mapCtx, actual)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return op.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *InstanceSettingsAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.ComputeInstanceSetting{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(ComputeInstanceSettingSpec_v1alpha1_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.ProjectRef = &refsv1beta1.ProjectRef{External: a.id.Project}
	obj.Spec.Location = a.id.Zone

	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(fmt.Sprintf("instancesettings-%s", a.id.Zone))
	u.SetGroupVersionKind(krm.ComputeInstanceSettingGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *InstanceSettingsAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deletion not supported for InstanceSettings, removing finalizer without deleting GCP resource", "name", a.id)
	return true, nil
}
