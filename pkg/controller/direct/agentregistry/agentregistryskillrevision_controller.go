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
// krm.group: agentregistry.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: AgentRegistrySkillRevision

package agentregistry

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/agentregistry/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/agentregistry/apiv1"
	agentregistrypb "cloud.google.com/go/agentregistry/apiv1/agentregistrypb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.AgentRegistrySkillRevisionGVK, NewSkillRevisionModel)
}

func NewSkillRevisionModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelSkillRevision{config: *config}, nil
}

var _ directbase.Model = &modelSkillRevision{}

type modelSkillRevision struct {
	config config.ControllerConfig
}

func (m *modelSkillRevision) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.AgentRegistrySkillRevision{}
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
	id := i.(*krm.AgentRegistrySkillRevisionIdentity)

	// Get agentregistry GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &SkillRevisionAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelSkillRevision) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//agentregistry.googleapis.com/") {
		return nil, nil
	}
	id := &krm.AgentRegistrySkillRevisionIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &SkillRevisionAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelSkillRevision) client(ctx context.Context) (*gcp.Client, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building SkillRevision client: %w", err)
	}
	return gcpClient, err
}

type SkillRevisionAdapter struct {
	id        *krm.AgentRegistrySkillRevisionIdentity
	gcpClient *gcp.Client
	desired   *krm.AgentRegistrySkillRevision
	actual    *agentregistrypb.SkillRevision
}

var _ directbase.Adapter = &SkillRevisionAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *SkillRevisionAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting SkillRevision", "name", a.id)

	req := &agentregistrypb.GetSkillRevisionRequest{
		Name: a.id.String(),
	}
	skillrevisionpb, err := a.gcpClient.GetSkillRevision(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting SkillRevision %q: %w", a.id, err)
	}

	a.actual = skillrevisionpb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *SkillRevisionAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating SkillRevision", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := AgentRegistrySkillRevisionSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	req := &agentregistrypb.CreateSkillRevisionRequest{
		Parent:          a.id.ParentString(),
		SkillRevisionId: a.id.Revision,
		SkillRevision:   resource,
	}
	op, err := a.gcpClient.CreateSkillRevision(ctx, req)
	if err != nil {
		return fmt.Errorf("creating SkillRevision %s: %w", a.id, err)
	}
	created, err := op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("SkillRevision %s waiting creation: %w", a.id, err)
	}
	if err := a.id.FromExternal(created.GetName()); err != nil {
		return fmt.Errorf("parsing external ID from created SkillRevision: %w", err)
	}
	log.V(2).Info("successfully created SkillRevision", "name", a.id)

	status := &krm.AgentRegistrySkillRevisionStatus{}
	status.ObservedState = AgentRegistrySkillRevisionObservedState_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *SkillRevisionAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating SkillRevision", "name", a.id)

	_, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		AgentRegistrySkillRevisionSpec_FromProto,
		AgentRegistrySkillRevisionSpec_ToProto,
		nil,
	)
	if err != nil {
		return err
	}
	if report.HasDiff() {
		report.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, report)
		return fmt.Errorf("updating AgentRegistrySkillRevision is not supported, fields modified: %v", updateMask.Paths)
	}

	status := &krm.AgentRegistrySkillRevisionStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = AgentRegistrySkillRevisionObservedState_FromProto(mapCtx, a.actual)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *SkillRevisionAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.AgentRegistrySkillRevision{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(AgentRegistrySkillRevisionSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.ParentRef = &krm.AgentRegistrySkillRef{External: a.id.ParentString()}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.Revision)
	u.SetGroupVersionKind(krm.AgentRegistrySkillRevisionGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *SkillRevisionAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting SkillRevision", "name", a.id)

	req := &agentregistrypb.DeleteSkillRevisionRequest{
		Name: a.id.String(),
	}
	op, err := a.gcpClient.DeleteSkillRevision(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent SkillRevision, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting SkillRevision %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted SkillRevision", "name", a.id)
	err = op.Wait(ctx)
	if err != nil {
		if direct.IsNotFound(err) || strings.Contains(err.Error(), "missing \"value\" field") {
			return true, nil
		}
		return false, fmt.Errorf("waiting delete SkillRevision %s: %w", a.id, err)
	}
	return true, nil
}
