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
// krm.group: dialogflow.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: DialogflowAgent

package dialogflow

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/dialogflow/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/dialogflow/apiv2"
	dialogflowpb "cloud.google.com/go/dialogflow/apiv2/dialogflowpb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.DialogflowAgentGVK, NewAgentModel)
}

func NewAgentModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelAgent{config: *config}, nil
}

var _ directbase.Model = &modelAgent{}

type modelAgent struct {
	config config.ControllerConfig
}

func (m *modelAgent) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.DialogflowAgent{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}

	if err := common.NormalizeReferences(ctx, reader, obj, nil); err != nil {
		return nil, fmt.Errorf("normalizing references: %w", err)
	}

	i, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	id := i.(*krm.DialogflowAgentIdentity)

	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &AgentAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelAgent) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//dialogflow.googleapis.com/") {
		return nil, nil
	}
	id := &krm.DialogflowAgentIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &AgentAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}

func (m *modelAgent) client(ctx context.Context) (*gcp.AgentsClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewAgentsRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building Agents client: %w", err)
	}
	return gcpClient, nil
}

type AgentAdapter struct {
	id        *krm.DialogflowAgentIdentity
	gcpClient *gcp.AgentsClient
	desired   *krm.DialogflowAgent
	actual    *dialogflowpb.Agent
}

var _ directbase.Adapter = &AgentAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *AgentAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting DialogflowAgent", "parent", a.id.ParentString())

	req := &dialogflowpb.GetAgentRequest{
		Parent: a.id.ParentString(),
	}
	agentpb, err := a.gcpClient.GetAgent(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting DialogflowAgent %q: %w", a.id.ParentString(), err)
	}

	a.actual = agentpb
	return true, nil
}

// Create creates the resource in GCP by sending a SetAgent request.
func (a *AgentAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating DialogflowAgent", "parent", a.id.ParentString())

	mapCtx := &direct.MapContext{}
	desiredPb := DialogflowAgentSpec_ToProto(mapCtx, &a.desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	desiredPb.Parent = a.id.ParentString()

	req := &dialogflowpb.SetAgentRequest{
		Agent: desiredPb,
	}

	created, err := a.gcpClient.SetAgent(ctx, req)
	if err != nil {
		return fmt.Errorf("creating DialogflowAgent %q: %w", a.id.ParentString(), err)
	}

	a.actual = created
	return a.updateStatus(ctx, createOp, created)
}

// Update updates the resource in GCP based on `spec` and updates the Config Connector object `status`.
func (a *AgentAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating DialogflowAgent", "parent", a.id.ParentString())

	diffs, updateMask, err := common.CompareBrownfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		DialogflowAgentSpec_FromProto,
		DialogflowAgentSpec_ToProto,
		nil,
	)
	if err != nil {
		return err
	}

	if !diffs.HasDiff() {
		log.V(2).Info("no changes detected for DialogflowAgent", "parent", a.id.ParentString())
		return a.updateStatus(ctx, updateOp, a.actual)
	}

	diffs.Object = updateOp.GetUnstructured()
	structuredreporting.ReportDiff(ctx, diffs)

	mapCtx := &direct.MapContext{}
	desiredPb := DialogflowAgentSpec_ToProto(mapCtx, &a.desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	desiredPb.Parent = a.id.ParentString()

	req := &dialogflowpb.SetAgentRequest{
		Agent:      desiredPb,
		UpdateMask: updateMask,
	}

	updated, err := a.gcpClient.SetAgent(ctx, req)
	if err != nil {
		return fmt.Errorf("updating DialogflowAgent %q: %w", a.id.ParentString(), err)
	}

	a.actual = updated
	return a.updateStatus(ctx, updateOp, updated)
}

func (a *AgentAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting DialogflowAgent", "parent", a.id.ParentString())

	req := &dialogflowpb.DeleteAgentRequest{
		Parent: a.id.ParentString(),
	}
	err := a.gcpClient.DeleteAgent(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return true, nil
		}
		return false, fmt.Errorf("deleting DialogflowAgent %q: %w", a.id.ParentString(), err)
	}

	return true, nil
}

func (a *AgentAdapter) updateStatus(ctx context.Context, op directbase.Operation, latest *dialogflowpb.Agent) error {
	status := &krm.DialogflowAgentStatus{}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	if latest.GetAvatarUri() != "" {
		status.AvatarUriBackend = direct.LazyPtr(latest.GetAvatarUri())
	}
	return op.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *AgentAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.DialogflowAgent{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(DialogflowAgentSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.ResourceID = direct.LazyPtr(a.id.Project)
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, fmt.Errorf("converting to unstructured: %w", err)
	}

	u.Object = uObj
	u.SetName(a.id.Project)
	u.SetGroupVersionKind(krm.DialogflowAgentGVK)
	return u, nil
}
