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
// krm.group: telcoautomation.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: TelcoAutomationEdgeSLM

package telcoautomation

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/telcoautomation/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/telcoautomation/apiv1"
	telcoautomationpb "cloud.google.com/go/telcoautomation/apiv1/telcoautomationpb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.TelcoAutomationEdgeSLMGVK, NewEdgeSlmModel)
}

func NewEdgeSlmModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelEdgeSlm{config: *config}, nil
}

var _ directbase.Model = &modelEdgeSlm{}

type modelEdgeSlm struct {
	config config.ControllerConfig
}

func (m *modelEdgeSlm) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.TelcoAutomationEdgeSLM{}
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
	id := i.(*krm.TelcoAutomationEdgeSLMIdentity)

	// Get telcoautomation GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &EdgeSlmAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelEdgeSlm) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//telcoautomation.googleapis.com/") {
		return nil, nil
	}
	id := &krm.TelcoAutomationEdgeSLMIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &EdgeSlmAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelEdgeSlm) client(ctx context.Context) (*gcp.Client, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building EdgeSlm client: %w", err)
	}
	return gcpClient, err
}

type EdgeSlmAdapter struct {
	id        *krm.TelcoAutomationEdgeSLMIdentity
	gcpClient *gcp.Client
	desired   *krm.TelcoAutomationEdgeSLM
	actual    *telcoautomationpb.EdgeSlm
}

var _ directbase.Adapter = &EdgeSlmAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *EdgeSlmAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting EdgeSlm", "name", a.id)

	req := &telcoautomationpb.GetEdgeSlmRequest{
		Name: a.id.String(),
	}
	edgeslmpb, err := a.gcpClient.GetEdgeSlm(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting EdgeSlm %q: %w", a.id, err)
	}

	a.actual = edgeslmpb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *EdgeSlmAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating EdgeSlm", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := TelcoAutomationEdgeSLMSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	req := &telcoautomationpb.CreateEdgeSlmRequest{
		Parent:    a.id.ParentString(),
		EdgeSlmId: a.id.EdgeSlm,
		EdgeSlm:   resource,
	}
	op, err := a.gcpClient.CreateEdgeSlm(ctx, req)
	if err != nil {
		return fmt.Errorf("creating EdgeSlm %s: %w", a.id, err)
	}
	created, err := op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("EdgeSlm %s waiting creation: %w", a.id, err)
	}
	log.V(2).Info("successfully created EdgeSlm", "name", a.id)

	status := &krm.TelcoAutomationEdgeSLMStatus{}
	status.ObservedState = TelcoAutomationEdgeSLMObservedState_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *EdgeSlmAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating EdgeSlm", "name", a.id)

	_, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		TelcoAutomationEdgeSLMSpec_FromProto,
		TelcoAutomationEdgeSLMSpec_ToProto,
		nil,
	)
	if err != nil {
		return err
	}
	if report.HasDiff() {
		report.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, report)
		return fmt.Errorf("updating TelcoAutomationEdgeSLM is not supported, fields modified: %v", updateMask.Paths)
	}

	status := &krm.TelcoAutomationEdgeSLMStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = TelcoAutomationEdgeSLMObservedState_FromProto(mapCtx, a.actual)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *EdgeSlmAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.TelcoAutomationEdgeSLM{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(TelcoAutomationEdgeSLMSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.TelcoAutomationEdgeSLMGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *EdgeSlmAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting EdgeSlm", "name", a.id)

	req := &telcoautomationpb.DeleteEdgeSlmRequest{
		Name: a.id.String(),
	}
	op, err := a.gcpClient.DeleteEdgeSlm(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent EdgeSlm, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting EdgeSlm %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted EdgeSlm", "name", a.id)
	err = op.Wait(ctx)
	if err != nil {
		if direct.IsNotFound(err) || strings.Contains(err.Error(), "missing \"value\" field") {
			return true, nil
		}
		return false, fmt.Errorf("waiting delete EdgeSlm %s: %w", a.id, err)
	}
	return true, nil
}
