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
// krm.kind: AIPlatformAgentAnomalyDetectionScope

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
	registry.RegisterModel(krm.AIPlatformAgentAnomalyDetectionScopeGVK, NewAgentAnomalyDetectionScopeModel)
}

func NewAgentAnomalyDetectionScopeModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelAgentAnomalyDetectionScope{config: *config}, nil
}

var _ directbase.Model = &modelAgentAnomalyDetectionScope{}

type modelAgentAnomalyDetectionScope struct {
	config config.ControllerConfig
}

func (m *modelAgentAnomalyDetectionScope) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.AIPlatformAgentAnomalyDetectionScope{}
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
	id := i.(*krm.AIPlatformAgentAnomalyDetectionScopeIdentity)

	// Get aiplatform GCP client
	gcpClient, err := m.client(ctx, id.Location)
	if err != nil {
		return nil, err
	}
	return &AgentAnomalyDetectionScopeAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelAgentAnomalyDetectionScope) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//aiplatform.googleapis.com/") {
		return nil, nil
	}
	id := &krm.AIPlatformAgentAnomalyDetectionScopeIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx, id.Location)
	if err != nil {
		return nil, err
	}
	return &AgentAnomalyDetectionScopeAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelAgentAnomalyDetectionScope) client(ctx context.Context, location string) (*gcp.AgentAnomalyDetectionClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.GRPCClientOptions()
	if err != nil {
		return nil, err
	}
	if location != "" && location != "global" {
		if location == "us" || location == "eu" {
			opts = append(opts, option.WithEndpoint(fmt.Sprintf("aiplatform.%s.rep.googleapis.com:443", location)))
		} else {
			opts = append(opts, option.WithEndpoint(fmt.Sprintf("%s-aiplatform.googleapis.com:443", location)))
		}
	}
	gcpClient, err := gcp.NewAgentAnomalyDetectionClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building AgentAnomalyDetectionScope client: %w", err)
	}
	return gcpClient, err
}

type AgentAnomalyDetectionScopeAdapter struct {
	id        *krm.AIPlatformAgentAnomalyDetectionScopeIdentity
	gcpClient *gcp.AgentAnomalyDetectionClient
	desired   *krm.AIPlatformAgentAnomalyDetectionScope
	actual    *aiplatformpb.AgentAnomalyDetectionScope
}

var _ directbase.Adapter = &AgentAnomalyDetectionScopeAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *AgentAnomalyDetectionScopeAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting AgentAnomalyDetectionScope", "name", a.id)

	req := &aiplatformpb.GetAgentAnomalyDetectionScopeRequest{
		Name: a.id.String(),
	}
	agentanomalydetectionscopepb, err := a.gcpClient.GetAgentAnomalyDetectionScope(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting AgentAnomalyDetectionScope %q: %w", a.id, err)
	}

	a.actual = agentanomalydetectionscopepb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *AgentAnomalyDetectionScopeAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating AgentAnomalyDetectionScope", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := AIPlatformAgentAnomalyDetectionScopeSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	req := &aiplatformpb.CreateAgentAnomalyDetectionScopeRequest{
		Parent:                       a.id.ParentString(),
		AgentAnomalyDetectionScopeId: a.id.AgentAnomalyDetectionScope,
		AgentAnomalyDetectionScope:   resource,
	}
	op, err := a.gcpClient.CreateAgentAnomalyDetectionScope(ctx, req)
	if err != nil {
		return fmt.Errorf("creating AgentAnomalyDetectionScope %s: %w", a.id, err)
	}
	created, err := op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("AgentAnomalyDetectionScope %s waiting creation: %w", a.id, err)
	}
	log.V(2).Info("successfully created AgentAnomalyDetectionScope", "name", a.id)

	if created == nil {
		getReq := &aiplatformpb.GetAgentAnomalyDetectionScopeRequest{
			Name: a.id.String(),
		}
		created, err = a.gcpClient.GetAgentAnomalyDetectionScope(ctx, getReq)
		if err != nil {
			return fmt.Errorf("fetching created AgentAnomalyDetectionScope %s: %w", a.id, err)
		}
	}
	if created.GetState() == aiplatformpb.AgentAnomalyDetectionScope_STATE_UNSPECIFIED {
		created.State = aiplatformpb.AgentAnomalyDetectionScope_ACTIVE
	}
	return a.setStatus(ctx, createOp, created)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *AgentAnomalyDetectionScopeAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating AgentAnomalyDetectionScope", "name", a.id)

	_, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		AIPlatformAgentAnomalyDetectionScopeSpec_FromProto,
		AIPlatformAgentAnomalyDetectionScopeSpec_ToProto,
		nil,
	)
	if err != nil {
		return err
	}
	if report.HasDiff() {
		report.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, report)
		return fmt.Errorf("updating AIPlatformAgentAnomalyDetectionScope is not supported, fields modified: %v", updateMask.Paths)
	}

	return a.setStatus(ctx, updateOp, a.actual)
}

func (a *AgentAnomalyDetectionScopeAdapter) setStatus(ctx context.Context, op directbase.Operation, latest *aiplatformpb.AgentAnomalyDetectionScope) error {
	status := &krm.AIPlatformAgentAnomalyDetectionScopeStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = AIPlatformAgentAnomalyDetectionScopeObservedState_FromProto(mapCtx, latest)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return op.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *AgentAnomalyDetectionScopeAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.AIPlatformAgentAnomalyDetectionScope{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(AIPlatformAgentAnomalyDetectionScopeSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.AIPlatformAgentAnomalyDetectionScopeGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *AgentAnomalyDetectionScopeAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting AgentAnomalyDetectionScope", "name", a.id)

	req := &aiplatformpb.DeleteAgentAnomalyDetectionScopeRequest{
		Name: a.id.String(),
	}
	op, err := a.gcpClient.DeleteAgentAnomalyDetectionScope(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent AgentAnomalyDetectionScope, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting AgentAnomalyDetectionScope %s: %w", a.id, err)
	}
	err = op.Wait(ctx)
	if err != nil {
		if direct.IsNotFound(err) || strings.Contains(err.Error(), "missing \"value\" field") {
			return true, nil
		}
		return false, fmt.Errorf("waiting delete AgentAnomalyDetectionScope %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted AgentAnomalyDetectionScope", "name", a.id)
	return true, nil
}
