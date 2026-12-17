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
// krm.group: observability.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: ObservabilityScope

package observability

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/observability/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/observability/apiv1"
	observabilitypb "cloud.google.com/go/observability/apiv1/observabilitypb"
	"google.golang.org/api/option"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.ObservabilityScopeGVK, NewScopeModel)
}

func NewScopeModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelScope{config: *config}, nil
}

var _ directbase.Model = &modelScope{}

type modelScope struct {
	config config.ControllerConfig
}

func (m *modelScope) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.ObservabilityScope{}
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
	id := i.(*krm.ObservabilityScopeIdentity)

	// Get observability GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &ScopeAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelScope) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//observability.googleapis.com/") {
		return nil, nil
	}
	id := &krm.ObservabilityScopeIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &ScopeAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelScope) client(ctx context.Context) (*gcp.Client, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building Scope client: %w", err)
	}
	return gcpClient, err
}

type ScopeAdapter struct {
	id        *krm.ObservabilityScopeIdentity
	gcpClient *gcp.Client
	desired   *krm.ObservabilityScope
	actual    *observabilitypb.Scope
}

var _ directbase.Adapter = &ScopeAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *ScopeAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting Scope", "name", a.id)

	req := &observabilitypb.GetScopeRequest{
		Name: a.id.String(),
	}
	scopepb, err := a.gcpClient.GetScope(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting Scope %q: %w", a.id, err)
	}

	a.actual = scopepb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *ScopeAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating (updating singleton) Scope", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := ObservabilityScopeSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	resource.Name = a.id.String()

	var paths []string
	if resource.LogScope != "" {
		paths = append(paths, "log_scope")
	}
	if resource.TraceScope != "" {
		paths = append(paths, "trace_scope")
	}
	var updateMask *fieldmaskpb.FieldMask
	if len(paths) > 0 {
		updateMask = &fieldmaskpb.FieldMask{Paths: paths}
	}

	req := &observabilitypb.UpdateScopeRequest{
		UpdateMask: updateMask,
		Scope:      resource,
	}
	created, err := a.gcpClient.UpdateScope(ctx, req)
	if err != nil {
		return fmt.Errorf("creating Scope %s: %w", a.id, err)
	}
	log.V(2).Info("successfully created Scope", "name", a.id)

	status := &krm.ObservabilityScopeStatus{}
	status.ObservedState = ObservabilityScopeObservedState_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *ScopeAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating Scope", "name", a.id)

	resource, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		ObservabilityScopeSpec_FromProto,
		ObservabilityScopeSpec_ToProto,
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
		req := &observabilitypb.UpdateScopeRequest{
			UpdateMask: updateMask,
			Scope:      resource,
		}
		updated, err = a.gcpClient.UpdateScope(ctx, req)
		if err != nil {
			return fmt.Errorf("updating Scope %s: %w", a.id, err)
		}
		log.V(2).Info("successfully updated Scope", "name", a.id)
	}

	status := &krm.ObservabilityScopeStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = ObservabilityScopeObservedState_FromProto(mapCtx, updated)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *ScopeAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.ObservabilityScope{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(ObservabilityScopeSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.ObservabilityScopeGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *ScopeAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deletion not supported for Scope, removing finalizer without deleting GCP resource", "name", a.id)
	return true, nil
}
