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
// krm.kind: ComputePublicDelegatedPrefix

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
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.ComputePublicDelegatedPrefixGVK, NewPublicDelegatedPrefixModel)
}

func NewPublicDelegatedPrefixModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelPublicDelegatedPrefix{config: *config}, nil
}

var _ directbase.Model = &modelPublicDelegatedPrefix{}

type modelPublicDelegatedPrefix struct {
	config config.ControllerConfig
}

func (m *modelPublicDelegatedPrefix) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.ComputePublicDelegatedPrefix{}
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
	id := i.(*krm.ComputePublicDelegatedPrefixIdentity)

	adapter := &PublicDelegatedPrefixAdapter{
		id:      id,
		desired: obj,
	}

	var opts []option.ClientOption
	opts, err = m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}

	if id.IsGlobal() {
		client, err := gcp.NewGlobalPublicDelegatedPrefixesRESTClient(ctx, opts...)
		if err != nil {
			return nil, fmt.Errorf("building GlobalPublicDelegatedPrefixes client: %w", err)
		}
		adapter.globalClient = client
	} else {
		client, err := gcp.NewPublicDelegatedPrefixesRESTClient(ctx, opts...)
		if err != nil {
			return nil, fmt.Errorf("building PublicDelegatedPrefixes client: %w", err)
		}
		adapter.regionalClient = client
	}

	return adapter, nil
}

func (m *modelPublicDelegatedPrefix) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//compute.googleapis.com/") {
		return nil, nil
	}
	id := &krm.ComputePublicDelegatedPrefixIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}

	adapter := &PublicDelegatedPrefixAdapter{
		id: id,
	}

	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}

	if id.IsGlobal() {
		client, err := gcp.NewGlobalPublicDelegatedPrefixesRESTClient(ctx, opts...)
		if err != nil {
			return nil, fmt.Errorf("building GlobalPublicDelegatedPrefixes client: %w", err)
		}
		adapter.globalClient = client
	} else {
		client, err := gcp.NewPublicDelegatedPrefixesRESTClient(ctx, opts...)
		if err != nil {
			return nil, fmt.Errorf("building PublicDelegatedPrefixes client: %w", err)
		}
		adapter.regionalClient = client
	}

	return adapter, nil
}

type PublicDelegatedPrefixAdapter struct {
	id             *krm.ComputePublicDelegatedPrefixIdentity
	globalClient   *gcp.GlobalPublicDelegatedPrefixesClient
	regionalClient *gcp.PublicDelegatedPrefixesClient
	desired        *krm.ComputePublicDelegatedPrefix
	actual         *computepb.PublicDelegatedPrefix
}

var _ directbase.Adapter = &PublicDelegatedPrefixAdapter{}

func (a *PublicDelegatedPrefixAdapter) get(ctx context.Context) (*computepb.PublicDelegatedPrefix, error) {
	if a.id.IsGlobal() {
		req := &computepb.GetGlobalPublicDelegatedPrefixeRequest{
			Project:               a.id.Project,
			PublicDelegatedPrefix: a.id.PublicDelegatedPrefix,
		}
		return a.globalClient.Get(ctx, req)
	}
	req := &computepb.GetPublicDelegatedPrefixeRequest{
		Project:               a.id.Project,
		Region:                a.id.Region,
		PublicDelegatedPrefix: a.id.PublicDelegatedPrefix,
	}
	return a.regionalClient.Get(ctx, req)
}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *PublicDelegatedPrefixAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting ComputePublicDelegatedPrefix", "name", a.id)

	actual, err := a.get(ctx)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting ComputePublicDelegatedPrefix %q: %w", a.id, err)
	}
	a.actual = actual
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *PublicDelegatedPrefixAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating ComputePublicDelegatedPrefix", "name", a.id)

	mapCtx := &direct.MapContext{}
	resource := ComputePublicDelegatedPrefixSpec_v1alpha1_ToProto(mapCtx, &a.desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	resource.Name = direct.LazyPtr(a.id.PublicDelegatedPrefix)

	if a.id.IsGlobal() {
		req := &computepb.InsertGlobalPublicDelegatedPrefixeRequest{
			Project:                       a.id.Project,
			PublicDelegatedPrefixResource: resource,
		}
		op, err := a.globalClient.Insert(ctx, req)
		if err != nil {
			return fmt.Errorf("creating ComputePublicDelegatedPrefix %s: %w", a.id, err)
		}
		if !op.Done() {
			if err := op.Wait(ctx); err != nil {
				return fmt.Errorf("waiting for ComputePublicDelegatedPrefix %s creation: %w", a.id, err)
			}
		}
	} else {
		req := &computepb.InsertPublicDelegatedPrefixeRequest{
			Project:                       a.id.Project,
			Region:                        a.id.Region,
			PublicDelegatedPrefixResource: resource,
		}
		op, err := a.regionalClient.Insert(ctx, req)
		if err != nil {
			return fmt.Errorf("creating ComputePublicDelegatedPrefix %s: %w", a.id, err)
		}
		if !op.Done() {
			if err := op.Wait(ctx); err != nil {
				return fmt.Errorf("waiting for ComputePublicDelegatedPrefix %s creation: %w", a.id, err)
			}
		}
	}

	log.V(2).Info("successfully created ComputePublicDelegatedPrefix", "name", a.id)

	created, err := a.get(ctx)
	if err != nil {
		return fmt.Errorf("getting ComputePublicDelegatedPrefix %s: %w", a.id, err)
	}

	return a.setStatus(ctx, createOp, created)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *PublicDelegatedPrefixAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating ComputePublicDelegatedPrefix", "name", a.id)

	diffRes, err := common.CompareSpecifiedSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		ComputePublicDelegatedPrefixSpec_v1alpha1_FromProto,
		ComputePublicDelegatedPrefixSpec_v1alpha1_ToProto,
		nil,
	)
	if err != nil {
		return err
	}

	if diffRes.Empty() {
		log.V(2).Info("no field needs update", "name", a.id)
		return a.setStatus(ctx, updateOp, a.actual)
	}

	diffRes.Diff.Object = updateOp.GetUnstructured()
	structuredreporting.ReportDiff(ctx, diffRes.Diff)

	resource := diffRes.MergedDesired
	resource.Fingerprint = a.actual.Fingerprint
	resource.Name = direct.LazyPtr(a.id.PublicDelegatedPrefix)

	if a.id.IsGlobal() {
		req := &computepb.PatchGlobalPublicDelegatedPrefixeRequest{
			Project:                       a.id.Project,
			PublicDelegatedPrefix:         a.id.PublicDelegatedPrefix,
			PublicDelegatedPrefixResource: resource,
		}
		op, err := a.globalClient.Patch(ctx, req)
		if err != nil {
			return fmt.Errorf("updating ComputePublicDelegatedPrefix %s: %w", a.id, err)
		}
		if !op.Done() {
			if err := op.Wait(ctx); err != nil {
				return fmt.Errorf("waiting for update of ComputePublicDelegatedPrefix %s: %w", a.id, err)
			}
		}
	} else {
		req := &computepb.PatchPublicDelegatedPrefixeRequest{
			Project:                       a.id.Project,
			Region:                        a.id.Region,
			PublicDelegatedPrefix:         a.id.PublicDelegatedPrefix,
			PublicDelegatedPrefixResource: resource,
		}
		op, err := a.regionalClient.Patch(ctx, req)
		if err != nil {
			return fmt.Errorf("updating ComputePublicDelegatedPrefix %s: %w", a.id, err)
		}
		if !op.Done() {
			if err := op.Wait(ctx); err != nil {
				return fmt.Errorf("waiting for update of ComputePublicDelegatedPrefix %s: %w", a.id, err)
			}
		}
	}

	log.V(2).Info("successfully updated ComputePublicDelegatedPrefix", "name", a.id)

	updated, err := a.get(ctx)
	if err != nil {
		return fmt.Errorf("getting ComputePublicDelegatedPrefix %s: %w", a.id, err)
	}

	return a.setStatus(ctx, updateOp, updated)
}

func (a *PublicDelegatedPrefixAdapter) setStatus(ctx context.Context, op directbase.Operation, actual *computepb.PublicDelegatedPrefix) error {
	status := &krm.ComputePublicDelegatedPrefixStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = ComputePublicDelegatedPrefixObservedState_v1alpha1_FromProto(mapCtx, actual)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return op.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *PublicDelegatedPrefixAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.ComputePublicDelegatedPrefix{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(ComputePublicDelegatedPrefixSpec_v1alpha1_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}

	obj.Spec.ProjectRef = &refsv1beta1.ProjectRef{External: a.id.Project}
	if a.id.IsGlobal() {
		obj.Spec.Location = "global"
	} else {
		obj.Spec.Location = a.id.Region
	}

	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.PublicDelegatedPrefix)
	u.SetGroupVersionKind(krm.ComputePublicDelegatedPrefixGVK)

	if a.desired != nil {
		u.SetNamespace(a.desired.GetNamespace())
	}

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *PublicDelegatedPrefixAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting ComputePublicDelegatedPrefix", "name", a.id)

	if a.id.IsGlobal() {
		req := &computepb.DeleteGlobalPublicDelegatedPrefixeRequest{
			Project:               a.id.Project,
			PublicDelegatedPrefix: a.id.PublicDelegatedPrefix,
		}
		op, err := a.globalClient.Delete(ctx, req)
		if err != nil {
			if direct.IsNotFound(err) {
				return true, nil
			}
			return false, fmt.Errorf("deleting ComputePublicDelegatedPrefix %s: %w", a.id, err)
		}
		if !op.Done() {
			if err := op.Wait(ctx); err != nil {
				if direct.IsNotFound(err) {
					return true, nil
				}
				return false, fmt.Errorf("waiting for ComputePublicDelegatedPrefix %s deletion: %w", a.id, err)
			}
		}
	} else {
		req := &computepb.DeletePublicDelegatedPrefixeRequest{
			Project:               a.id.Project,
			Region:                a.id.Region,
			PublicDelegatedPrefix: a.id.PublicDelegatedPrefix,
		}
		op, err := a.regionalClient.Delete(ctx, req)
		if err != nil {
			if direct.IsNotFound(err) {
				return true, nil
			}
			return false, fmt.Errorf("deleting ComputePublicDelegatedPrefix %s: %w", a.id, err)
		}
		if !op.Done() {
			if err := op.Wait(ctx); err != nil {
				if direct.IsNotFound(err) {
					return true, nil
				}
				return false, fmt.Errorf("waiting for ComputePublicDelegatedPrefix %s deletion: %w", a.id, err)
			}
		}
	}

	log.V(2).Info("successfully deleted ComputePublicDelegatedPrefix", "name", a.id)
	return true, nil
}
