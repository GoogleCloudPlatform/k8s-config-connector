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
// krm.kind: AgentRegistrySkill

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
	registry.RegisterModel(krm.AgentRegistrySkillGVK, NewSkillModel)
}

func NewSkillModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelSkill{config: *config}, nil
}

var _ directbase.Model = &modelSkill{}

type modelSkill struct {
	config config.ControllerConfig
}

func (m *modelSkill) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.AgentRegistrySkill{}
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
	id := i.(*krm.AgentRegistrySkillIdentity)

	// Get agentregistry GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &SkillAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelSkill) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//agentregistry.googleapis.com/") {
		return nil, nil
	}
	id := &krm.AgentRegistrySkillIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &SkillAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelSkill) client(ctx context.Context) (*gcp.Client, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building Skill client: %w", err)
	}
	return gcpClient, err
}

type SkillAdapter struct {
	id        *krm.AgentRegistrySkillIdentity
	gcpClient *gcp.Client
	desired   *krm.AgentRegistrySkill
	actual    *agentregistrypb.Skill
}

var _ directbase.Adapter = &SkillAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *SkillAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting Skill", "name", a.id)

	req := &agentregistrypb.GetSkillRequest{
		Name: a.id.String(),
	}
	skillpb, err := a.gcpClient.GetSkill(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting Skill %q: %w", a.id, err)
	}

	a.actual = skillpb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *SkillAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating Skill", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := AgentRegistrySkillSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	req := &agentregistrypb.CreateSkillRequest{
		Parent:  a.id.ParentString(),
		SkillId: a.id.Skill,
		Skill:   resource,
	}
	op, err := a.gcpClient.CreateSkill(ctx, req)
	if err != nil {
		return fmt.Errorf("creating Skill %s: %w", a.id, err)
	}
	created, err := op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("Skill %s waiting creation: %w", a.id, err)
	}
	if err := a.id.FromExternal(created.GetName()); err != nil {
		return fmt.Errorf("parsing external ID from created Skill: %w", err)
	}
	log.V(2).Info("successfully created Skill", "name", a.id)

	status := &krm.AgentRegistrySkillStatus{}
	status.ObservedState = AgentRegistrySkillObservedState_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *SkillAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating Skill", "name", a.id)

	resource, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		AgentRegistrySkillSpec_FromProto,
		AgentRegistrySkillSpec_ToProto,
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
		req := &agentregistrypb.UpdateSkillRequest{
			UpdateMask: updateMask,
			Skill:      resource,
		}
		op, err := a.gcpClient.UpdateSkill(ctx, req)
		if err != nil {
			return fmt.Errorf("updating Skill %s: %w", a.id, err)
		}
		updated, err = op.Wait(ctx)
		if err != nil {
			return fmt.Errorf("Skill %s waiting update: %w", a.id, err)
		}
		log.V(2).Info("successfully updated Skill", "name", a.id)
	}

	status := &krm.AgentRegistrySkillStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = AgentRegistrySkillObservedState_FromProto(mapCtx, updated)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *SkillAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.AgentRegistrySkill{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(AgentRegistrySkillSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.AgentRegistrySkillGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *SkillAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting Skill", "name", a.id)

	req := &agentregistrypb.DeleteSkillRequest{
		Name: a.id.String(),
	}
	op, err := a.gcpClient.DeleteSkill(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent Skill, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting Skill %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted Skill", "name", a.id)
	err = op.Wait(ctx)
	if err != nil {
		if direct.IsNotFound(err) || strings.Contains(err.Error(), "missing \"value\" field") {
			return true, nil
		}
		return false, fmt.Errorf("waiting delete Skill %s: %w", a.id, err)
	}
	return true, nil
}
