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
// krm.group: iam.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: IAMPolicyBinding

package iam

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/iam/v1alpha1"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/iam/apiv3"
	iampb "cloud.google.com/go/iam/apiv3/iampb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.IAMPolicyBindingGVK, NewPolicyBindingModel)
}

func NewPolicyBindingModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelPolicyBinding{config: *config}, nil
}

var _ directbase.Model = &modelPolicyBinding{}

type modelPolicyBinding struct {
	config config.ControllerConfig
}

func (m *modelPolicyBinding) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.IAMPolicyBinding{}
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
	id := i.(*krm.IAMPolicyBindingIdentity)

	// Get iam GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &PolicyBindingAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelPolicyBinding) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//iam.googleapis.com/") {
		return nil, nil
	}
	id := &krm.IAMPolicyBindingIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &PolicyBindingAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelPolicyBinding) client(ctx context.Context) (*gcp.PolicyBindingsClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewPolicyBindingsRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building PolicyBinding client: %w", err)
	}
	return gcpClient, err
}

type PolicyBindingAdapter struct {
	id        *krm.IAMPolicyBindingIdentity
	gcpClient *gcp.PolicyBindingsClient
	desired   *krm.IAMPolicyBinding
	actual    *iampb.PolicyBinding
}

var _ directbase.Adapter = &PolicyBindingAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *PolicyBindingAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting PolicyBinding", "name", a.id)

	req := &iampb.GetPolicyBindingRequest{
		Name: a.id.String(),
	}
	policybindingpb, err := a.gcpClient.GetPolicyBinding(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting PolicyBinding %q: %w", a.id, err)
	}

	a.actual = policybindingpb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *PolicyBindingAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating PolicyBinding", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := IAMPolicyBindingSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	req := &iampb.CreatePolicyBindingRequest{
		Parent:          a.id.ParentString(),
		PolicyBindingId: a.id.PolicyBinding,
		PolicyBinding:   resource,
	}
	op, err := a.gcpClient.CreatePolicyBinding(ctx, req)
	if err != nil {
		return fmt.Errorf("creating PolicyBinding %s: %w", a.id, err)
	}
	created, err := op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("PolicyBinding %s waiting creation: %w", a.id, err)
	}
	log.V(2).Info("successfully created PolicyBinding", "name", a.id)

	status := &krm.IAMPolicyBindingStatus{}
	status.ObservedState = IAMPolicyBindingObservedState_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *PolicyBindingAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating PolicyBinding", "name", a.id)

	resource, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		IAMPolicyBindingSpec_FromProto,
		IAMPolicyBindingSpec_ToProto,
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
		req := &iampb.UpdatePolicyBindingRequest{
			UpdateMask:    updateMask,
			PolicyBinding: resource,
		}
		op, err := a.gcpClient.UpdatePolicyBinding(ctx, req)
		if err != nil {
			return fmt.Errorf("updating PolicyBinding %s: %w", a.id, err)
		}
		updated, err = op.Wait(ctx)
		if err != nil {
			return fmt.Errorf("PolicyBinding %s waiting update: %w", a.id, err)
		}
		log.V(2).Info("successfully updated PolicyBinding", "name", a.id)
	}

	status := &krm.IAMPolicyBindingStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = IAMPolicyBindingObservedState_FromProto(mapCtx, updated)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *PolicyBindingAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.IAMPolicyBinding{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(IAMPolicyBindingSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}

	obj.Spec.Location = &a.id.Location
	if a.id.Project != "" {
		obj.Spec.ProjectRef = &refs.ProjectRef{External: "projects/" + a.id.Project}
	} else if a.id.Folder != "" {
		obj.Spec.FolderRef = &refs.FolderRef{External: "folders/" + a.id.Folder}
	} else if a.id.Organization != "" {
		obj.Spec.OrganizationRef = &refs.OrganizationRef{External: "organizations/" + a.id.Organization}
	}
	if a.id.PolicyBinding != "" {
		obj.Spec.ResourceID = &a.id.PolicyBinding
	}

	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	if a.id.PolicyBinding != "" {
		u.SetName(a.id.PolicyBinding)
	} else {
		u.SetName(a.id.String())
	}
	u.SetGroupVersionKind(krm.IAMPolicyBindingGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *PolicyBindingAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting PolicyBinding", "name", a.id)

	req := &iampb.DeletePolicyBindingRequest{
		Name: a.id.String(),
	}
	op, err := a.gcpClient.DeletePolicyBinding(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent PolicyBinding, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting PolicyBinding %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted PolicyBinding", "name", a.id)
	err = op.Wait(ctx)
	if err != nil {
		if direct.IsNotFound(err) || strings.Contains(err.Error(), "missing \"value\" field") {
			return true, nil
		}
		return false, fmt.Errorf("waiting delete PolicyBinding %s: %w", a.id, err)
	}
	return true, nil
}
