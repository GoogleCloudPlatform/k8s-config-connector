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
// krm.kind: ComputeGlobalFrontendSetting

package compute

import (
	"context"
	"fmt"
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
	registry.RegisterModel(krm.ComputeGlobalFrontendSettingGVK, NewGlobalFrontendSettingsModel)
}

func NewGlobalFrontendSettingsModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelGlobalFrontendSettings{config: *config}, nil
}

var _ directbase.Model = &modelGlobalFrontendSettings{}

type modelGlobalFrontendSettings struct {
	config config.ControllerConfig
}

func (m *modelGlobalFrontendSettings) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.ComputeGlobalFrontendSetting{}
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
	id := i.(*krm.ComputeGlobalFrontendSettingIdentity)

	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	operationsClient, err := m.operationsClient(ctx)
	if err != nil {
		return nil, err
	}
	return &GlobalFrontendSettingsAdapter{
		id:                     id,
		gcpClient:              gcpClient,
		globalOperationsClient: operationsClient,
		desired:                obj,
	}, nil
}

func (m *modelGlobalFrontendSettings) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	id := &krm.ComputeGlobalFrontendSettingIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	operationsClient, err := m.operationsClient(ctx)
	if err != nil {
		return nil, err
	}
	return &GlobalFrontendSettingsAdapter{
		id:                     id,
		gcpClient:              gcpClient,
		globalOperationsClient: operationsClient,
	}, nil
}

func (m *modelGlobalFrontendSettings) client(ctx context.Context) (*gcp.GlobalFrontendSettingsClient, error) {
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewGlobalFrontendSettingsRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building GlobalFrontendSettings client: %w", err)
	}
	return gcpClient, nil
}

func (m *modelGlobalFrontendSettings) operationsClient(ctx context.Context) (*gcp.GlobalOperationsClient, error) {
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	opClient, err := gcp.NewGlobalOperationsRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building GlobalOperations client: %w", err)
	}
	return opClient, nil
}

type GlobalFrontendSettingsAdapter struct {
	id                     *krm.ComputeGlobalFrontendSettingIdentity
	gcpClient              *gcp.GlobalFrontendSettingsClient
	globalOperationsClient *gcp.GlobalOperationsClient
	desired                *krm.ComputeGlobalFrontendSetting
	actual                 *computepb.GlobalFrontendSettings
}

var _ directbase.Adapter = &GlobalFrontendSettingsAdapter{}

func (a *GlobalFrontendSettingsAdapter) get(ctx context.Context) (*computepb.GlobalFrontendSettings, error) {
	req := &computepb.GetGlobalFrontendSettingRequest{
		Project: a.id.Project,
	}
	return a.gcpClient.Get(ctx, req)
}

func (a *GlobalFrontendSettingsAdapter) waitOperation(ctx context.Context, op *computepb.Operation) error {
	if op == nil || op.GetStatus() == computepb.Operation_DONE {
		if op != nil {
			if err := operationError(op); err != nil {
				return err
			}
		}
		return nil
	}
	if op.GetName() == "" {
		return nil
	}
	waitReq := &computepb.WaitGlobalOperationRequest{
		Project:   a.id.Project,
		Operation: op.GetName(),
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		waitedOp, err := a.globalOperationsClient.Wait(ctx, waitReq)
		if err != nil {
			return err
		}
		if waitedOp.GetStatus() == computepb.Operation_DONE {
			return operationError(waitedOp)
		}
	}
}

func operationError(op *computepb.Operation) error {
	if op == nil {
		return nil
	}
	if op.GetHttpErrorStatusCode() >= 400 {
		return fmt.Errorf("operation %s failed with status code %d: %s", op.GetName(), op.GetHttpErrorStatusCode(), op.GetHttpErrorMessage())
	}
	if opErr := op.GetError(); opErr != nil {
		if len(opErr.GetErrors()) > 0 {
			var msgs []string
			for _, e := range opErr.GetErrors() {
				msgs = append(msgs, fmt.Sprintf("[%s] %s", e.GetCode(), e.GetMessage()))
			}
			return fmt.Errorf("operation %s failed: %s", op.GetName(), strings.Join(msgs, "; "))
		}
		return fmt.Errorf("operation %s failed with error", op.GetName())
	}
	return nil
}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *GlobalFrontendSettingsAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting ComputeGlobalFrontendSetting", "name", a.id)

	actual, err := a.get(ctx)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting ComputeGlobalFrontendSetting %q: %w", a.id, err)
	}
	a.actual = actual
	return true, nil
}

// Create creates or acquires the resource in GCP based on `spec` and updates status.
// For singleton ComputeGlobalFrontendSetting, Create patches the existing resource.
func (a *GlobalFrontendSettingsAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating (patching singleton) ComputeGlobalFrontendSetting", "name", a.id)

	if a.actual == nil {
		actual, err := a.get(ctx)
		if err != nil {
			return fmt.Errorf("getting ComputeGlobalFrontendSetting %q before create: %w", a.id, err)
		}
		a.actual = actual
	}

	mergedDesiredProto, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		ComputeGlobalFrontendSettingSpec_v1alpha1_FromProto,
		ComputeGlobalFrontendSettingSpec_v1alpha1_ToProto,
		nil,
	)
	if err != nil {
		return err
	}

	if report.HasDiff() {
		report.Object = createOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, report)

		var mask string
		if updateMask != nil && len(updateMask.Paths) > 0 {
			mask = strings.Join(updateMask.Paths, ",")
		}
		if mask == "" {
			mask = "bundleType"
		}

		req := &computepb.PatchGlobalFrontendSettingRequest{
			Project:                        a.id.Project,
			GlobalFrontendSettingsResource: mergedDesiredProto,
			UpdateMask:                     direct.LazyPtr(mask),
		}
		resp, err := a.gcpClient.Patch(ctx, req)
		if err != nil {
			return fmt.Errorf("patching ComputeGlobalFrontendSetting %s: %w", a.id, err)
		}
		if op := resp.GetOperation(); op != nil {
			if err := a.waitOperation(ctx, op); err != nil {
				return fmt.Errorf("waiting for ComputeGlobalFrontendSetting %s patch: %w", a.id, err)
			}
		}
		log.V(2).Info("successfully patched ComputeGlobalFrontendSetting", "name", a.id)
	}

	latest, err := a.get(ctx)
	if err != nil {
		return fmt.Errorf("getting ComputeGlobalFrontendSetting %s after create: %w", a.id, err)
	}
	return a.setStatus(ctx, createOp, latest)
}

// Update updates the resource in GCP based on `spec` and updates status based on the GCP response.
func (a *GlobalFrontendSettingsAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating ComputeGlobalFrontendSetting", "name", a.id)

	mergedDesiredProto, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		ComputeGlobalFrontendSettingSpec_v1alpha1_FromProto,
		ComputeGlobalFrontendSettingSpec_v1alpha1_ToProto,
		nil,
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

	var mask string
	if updateMask != nil && len(updateMask.Paths) > 0 {
		mask = strings.Join(updateMask.Paths, ",")
	}
	if mask == "" {
		mask = "bundleType"
	}

	req := &computepb.PatchGlobalFrontendSettingRequest{
		Project:                        a.id.Project,
		GlobalFrontendSettingsResource: mergedDesiredProto,
		UpdateMask:                     direct.LazyPtr(mask),
	}
	resp, err := a.gcpClient.Patch(ctx, req)
	if err != nil {
		return fmt.Errorf("updating ComputeGlobalFrontendSetting %s: %w", a.id.String(), err)
	}
	if op := resp.GetOperation(); op != nil {
		if err := a.waitOperation(ctx, op); err != nil {
			return fmt.Errorf("waiting ComputeGlobalFrontendSetting %s update: %w", a.id, err)
		}
	}
	log.V(2).Info("successfully updated ComputeGlobalFrontendSetting", "name", a.id.String())

	latest, err := a.get(ctx)
	if err != nil {
		return fmt.Errorf("getting ComputeGlobalFrontendSetting %s after update: %w", a.id, err)
	}
	return a.setStatus(ctx, updateOp, latest)
}

func (a *GlobalFrontendSettingsAdapter) setStatus(ctx context.Context, op directbase.Operation, actual *computepb.GlobalFrontendSettings) error {
	status := &krm.ComputeGlobalFrontendSettingStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = ComputeGlobalFrontendSettingObservedState_v1alpha1_FromProto(mapCtx, actual)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return op.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *GlobalFrontendSettingsAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.ComputeGlobalFrontendSetting{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(ComputeGlobalFrontendSettingSpec_v1alpha1_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.ProjectRef = &refsv1beta1.ProjectRef{External: a.id.Project}

	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.Project)
	u.SetGroupVersionKind(krm.ComputeGlobalFrontendSettingGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *GlobalFrontendSettingsAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deletion not supported for ComputeGlobalFrontendSetting, removing finalizer without deleting GCP resource", "name", a.id)
	return true, nil
}
