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
// krm.kind: AgentRegistrySkillEncryptionSpec

package agentregistry

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/agentregistry/v1alpha1"
	parent "github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/parent"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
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
	registry.RegisterModel(krm.AgentRegistrySkillEncryptionSpecGVK, NewSkillEncryptionSpecModel)
}

func NewSkillEncryptionSpecModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelSkillEncryptionSpec{config: *config}, nil
}

var _ directbase.Model = &modelSkillEncryptionSpec{}

type modelSkillEncryptionSpec struct {
	config config.ControllerConfig
}

func (m *modelSkillEncryptionSpec) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.AgentRegistrySkillEncryptionSpec{}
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
	id := i.(*krm.AgentRegistrySkillEncryptionSpecIdentity)

	// Get agentregistry GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &SkillEncryptionSpecAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelSkillEncryptionSpec) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//agentregistry.googleapis.com/") {
		return nil, nil
	}
	id := &krm.AgentRegistrySkillEncryptionSpecIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &SkillEncryptionSpecAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelSkillEncryptionSpec) client(ctx context.Context) (*gcp.Client, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building SkillEncryptionSpec client: %w", err)
	}
	return gcpClient, err
}

type SkillEncryptionSpecAdapter struct {
	id        *krm.AgentRegistrySkillEncryptionSpecIdentity
	gcpClient *gcp.Client
	desired   *krm.AgentRegistrySkillEncryptionSpec
	actual    *agentregistrypb.SkillEncryptionSpec
}

var _ directbase.Adapter = &SkillEncryptionSpecAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *SkillEncryptionSpecAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting SkillEncryptionSpec", "name", a.id)

	req := &agentregistrypb.GetSkillEncryptionSpecRequest{
		Name: a.id.String(),
	}
	skillencryptionspecpb, err := a.gcpClient.GetSkillEncryptionSpec(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting SkillEncryptionSpec %q: %w", a.id, err)
	}

	a.actual = skillencryptionspecpb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *SkillEncryptionSpecAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating (updating singleton) SkillEncryptionSpec", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := AgentRegistrySkillEncryptionSpecSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	resource.Name = a.id.String()

	req := &agentregistrypb.UpdateSkillEncryptionSpecRequest{
		SkillEncryptionSpec: resource,
	}
	op, err := a.gcpClient.UpdateSkillEncryptionSpec(ctx, req)
	if err != nil {
		return fmt.Errorf("creating SkillEncryptionSpec %s: %w", a.id, err)
	}
	created, err := op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("SkillEncryptionSpec %s waiting creation: %w", a.id, err)
	}
	log.V(2).Info("successfully created SkillEncryptionSpec", "name", a.id)

	status := &krm.AgentRegistrySkillEncryptionSpecStatus{}
	status.ObservedState = AgentRegistrySkillEncryptionSpecObservedState_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *SkillEncryptionSpecAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating SkillEncryptionSpec", "name", a.id)

	resource, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		AgentRegistrySkillEncryptionSpecSpec_FromProto,
		AgentRegistrySkillEncryptionSpecSpec_ToProto,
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
		req := &agentregistrypb.UpdateSkillEncryptionSpecRequest{
			UpdateMask:          updateMask,
			SkillEncryptionSpec: resource,
		}
		op, err := a.gcpClient.UpdateSkillEncryptionSpec(ctx, req)
		if err != nil {
			return fmt.Errorf("updating SkillEncryptionSpec %s: %w", a.id, err)
		}
		updated, err = op.Wait(ctx)
		if err != nil {
			return fmt.Errorf("SkillEncryptionSpec %s waiting update: %w", a.id, err)
		}
		log.V(2).Info("successfully updated SkillEncryptionSpec", "name", a.id)
	}

	status := &krm.AgentRegistrySkillEncryptionSpecStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = AgentRegistrySkillEncryptionSpecObservedState_FromProto(mapCtx, updated)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *SkillEncryptionSpecAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.AgentRegistrySkillEncryptionSpec{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(AgentRegistrySkillEncryptionSpecSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.ProjectAndLocationRef = &parent.ProjectAndLocationRef{
		ProjectRef: &refsv1beta1.ProjectRef{External: a.id.Project},
		Location:   a.id.Location,
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.Location)
	u.SetGroupVersionKind(krm.AgentRegistrySkillEncryptionSpecGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *SkillEncryptionSpecAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deletion not supported for SkillEncryptionSpec, removing finalizer without deleting GCP resource", "name", a.id)
	return true, nil
}
