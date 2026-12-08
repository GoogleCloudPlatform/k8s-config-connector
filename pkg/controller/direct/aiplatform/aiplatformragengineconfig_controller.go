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
// krm.group: aiplatform.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: AIPlatformRAGEngineConfig

package aiplatform

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/aiplatform/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/aiplatform/apiv1"
	aiplatformpb "cloud.google.com/go/aiplatform/apiv1/aiplatformpb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.AIPlatformRAGEngineConfigGVK, NewRagEngineConfigModel)
}

func NewRagEngineConfigModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelRagEngineConfig{config: *config}, nil
}

var _ directbase.Model = &modelRagEngineConfig{}

type modelRagEngineConfig struct {
	config config.ControllerConfig
}

func (m *modelRagEngineConfig) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.AIPlatformRAGEngineConfig{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}
	if err := common.NormalizeGreenfieldReferences(ctx, reader, obj, nil); err != nil {
		return nil, err
	}
	i, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	id := i.(*krm.AIPlatformRAGEngineConfigIdentity)

	// Get aiplatform GCP client
	gcpClient, err := m.client(ctx, id.Location)
	if err != nil {
		return nil, err
	}
	return &RagEngineConfigAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelRagEngineConfig) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//aiplatform.googleapis.com/") {
		return nil, nil
	}
	id := &krm.AIPlatformRAGEngineConfigIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx, id.Location)
	if err != nil {
		return nil, err
	}
	return &RagEngineConfigAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelRagEngineConfig) client(ctx context.Context, location string) (*gcp.VertexRagDataClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.GRPCClientOptions()
	if err != nil {
		return nil, err
	}
	if location != "" && location != "global" {
		opts = append(opts, option.WithEndpoint(fmt.Sprintf("%s-aiplatform.googleapis.com:443", location)))
	}
	gcpClient, err := gcp.NewVertexRagDataClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building RagEngineConfig client: %w", err)
	}
	return gcpClient, err
}

type RagEngineConfigAdapter struct {
	id        *krm.AIPlatformRAGEngineConfigIdentity
	gcpClient *gcp.VertexRagDataClient
	desired   *krm.AIPlatformRAGEngineConfig
	actual    *aiplatformpb.RagEngineConfig
}

var _ directbase.Adapter = &RagEngineConfigAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *RagEngineConfigAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting RagEngineConfig", "name", a.id)

	req := &aiplatformpb.GetRagEngineConfigRequest{
		Name: a.id.String(),
	}
	ragengineconfigpb, err := a.gcpClient.GetRagEngineConfig(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting RagEngineConfig %q: %w", a.id, err)
	}

	a.actual = ragengineconfigpb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *RagEngineConfigAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating (updating singleton) RagEngineConfig", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := AIPlatformRAGEngineConfigSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	resource.Name = a.id.String()

	req := &aiplatformpb.UpdateRagEngineConfigRequest{
		RagEngineConfig: resource,
	}
	op, err := a.gcpClient.UpdateRagEngineConfig(ctx, req)
	if err != nil {
		return fmt.Errorf("creating RagEngineConfig %s: %w", a.id, err)
	}
	created, err := op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("RagEngineConfig %s waiting creation: %w", a.id, err)
	}
	log.V(2).Info("successfully created RagEngineConfig", "name", a.id)

	return a.setStatus(ctx, createOp, created)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *RagEngineConfigAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating RagEngineConfig", "name", a.id)

	resource, report, _, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		AIPlatformRAGEngineConfigSpec_FromProto,
		AIPlatformRAGEngineConfigSpec_ToProto,
		nil,
	)
	if err != nil {
		return err
	}
	if !report.HasDiff() {
		log.V(2).Info("no field needs update", "name", a.id)
		return a.setStatus(ctx, updateOp, a.actual)
	}
	report.Object = updateOp.GetUnstructured()
	structuredreporting.ReportDiff(ctx, report)
	resource.Name = a.id.String()
	req := &aiplatformpb.UpdateRagEngineConfigRequest{
		RagEngineConfig: resource,
	}
	op, err := a.gcpClient.UpdateRagEngineConfig(ctx, req)
	if err != nil {
		return fmt.Errorf("updating RagEngineConfig %s: %w", a.id, err)
	}
	updated, err := op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("RagEngineConfig %s waiting update: %w", a.id, err)
	}
	log.V(2).Info("successfully updated RagEngineConfig", "name", a.id)

	return a.setStatus(ctx, updateOp, updated)
}

func (a *RagEngineConfigAdapter) setStatus(ctx context.Context, op directbase.Operation, latest *aiplatformpb.RagEngineConfig) error {
	status := &krm.AIPlatformRAGEngineConfigStatus{}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return op.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *RagEngineConfigAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.AIPlatformRAGEngineConfig{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(AIPlatformRAGEngineConfigSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.AIPlatformRAGEngineConfigGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *RagEngineConfigAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deletion not supported for RagEngineConfig, removing finalizer without deleting GCP resource", "name", a.id)
	return true, nil
}
