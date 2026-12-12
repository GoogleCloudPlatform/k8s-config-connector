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
// krm.kind: ComputeNamedSet

package compute

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/v1alpha1"
	computev1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/compute/apiv1"
	computepb "cloud.google.com/go/compute/apiv1/computepb"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.ComputeNamedSetGVK, NewNamedSetModel)
}

func NewNamedSetModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelNamedSet{config: *config}, nil
}

var _ directbase.Model = &modelNamedSet{}

type modelNamedSet struct {
	config config.ControllerConfig
}

func (m *modelNamedSet) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.ComputeNamedSet{}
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
	id := i.(*krm.ComputeNamedSetIdentity)

	// Get compute GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &NamedSetAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelNamedSet) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//compute.googleapis.com/") {
		return nil, nil
	}
	id := &krm.ComputeNamedSetIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &NamedSetAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}

func (m *modelNamedSet) client(ctx context.Context) (*gcp.RoutersClient, error) {
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewRoutersRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building NamedSet client: %w", err)
	}
	return gcpClient, nil
}

type NamedSetAdapter struct {
	id        *krm.ComputeNamedSetIdentity
	gcpClient *gcp.RoutersClient
	desired   *krm.ComputeNamedSet
	actual    *computepb.NamedSet
}

var _ directbase.Adapter = &NamedSetAdapter{}

func (a *NamedSetAdapter) get(ctx context.Context) (*computepb.NamedSet, error) {
	req := &computepb.GetNamedSetRouterRequest{
		Project:  a.id.Project,
		Region:   a.id.Region,
		Router:   a.id.Router,
		NamedSet: direct.LazyPtr(a.id.NamedSet),
	}
	resp, err := a.gcpClient.GetNamedSet(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.GetResource(), nil
}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *NamedSetAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting NamedSet", "name", a.id)

	actual, err := a.get(ctx)
	if err != nil {
		if isNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting NamedSet %q: %w", a.id, err)
	}

	a.actual = actual
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *NamedSetAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating ComputeNamedSet", "name", a.id)

	mapCtx := &direct.MapContext{}
	resource := ComputeNamedSetSpec_v1alpha1_ToProto(mapCtx, &a.desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	resource.Name = direct.LazyPtr(a.id.NamedSet)

	req := &computepb.UpdateNamedSetRouterRequest{
		Project:          a.id.Project,
		Region:           a.id.Region,
		Router:           a.id.Router,
		NamedSetResource: resource,
	}
	op, err := a.gcpClient.UpdateNamedSet(ctx, req)
	if err != nil {
		return fmt.Errorf("creating ComputeNamedSet %s: %w", a.id, err)
	}
	if !op.Done() {
		if err := op.Wait(ctx); err != nil {
			return fmt.Errorf("waiting for ComputeNamedSet %s creation: %w", a.id, err)
		}
	}
	log.V(2).Info("successfully created ComputeNamedSet", "name", a.id)

	created, err := a.get(ctx)
	if err != nil {
		return fmt.Errorf("getting ComputeNamedSet %s after creation: %w", a.id, err)
	}

	return a.setStatus(ctx, createOp, created)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *NamedSetAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating NamedSet", "name", a.id)

	resource, report, _, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		ComputeNamedSetSpec_v1alpha1_FromProto,
		ComputeNamedSetSpec_v1alpha1_ToProto,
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

	resource.Fingerprint = a.actual.Fingerprint
	resource.Name = direct.LazyPtr(a.id.NamedSet)
	req := &computepb.UpdateNamedSetRouterRequest{
		Project:          a.id.Project,
		Region:           a.id.Region,
		Router:           a.id.Router,
		NamedSetResource: resource,
	}
	op, err := a.gcpClient.UpdateNamedSet(ctx, req)
	if err != nil {
		return fmt.Errorf("updating NamedSet %s: %w", a.id, err)
	}
	if !op.Done() {
		if err := op.Wait(ctx); err != nil {
			return fmt.Errorf("waiting for update of NamedSet %s: %w", a.id, err)
		}
	}
	log.V(2).Info("successfully updated NamedSet", "name", a.id)

	updated, err := a.get(ctx)
	if err != nil {
		return fmt.Errorf("getting NamedSet %s after update: %w", a.id, err)
	}

	return a.setStatus(ctx, updateOp, updated)
}

func (a *NamedSetAdapter) setStatus(ctx context.Context, op directbase.Operation, actual *computepb.NamedSet) error {
	status := &krm.ComputeNamedSetStatus{}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return op.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *NamedSetAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.ComputeNamedSet{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(ComputeNamedSetSpec_v1alpha1_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}

	obj.Spec.ParentRef = &computev1beta1.ComputeRouterRef{External: a.id.ParentString()}

	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.NamedSet)
	u.SetGroupVersionKind(krm.ComputeNamedSetGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *NamedSetAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting NamedSet", "name", a.id)

	req := &computepb.DeleteNamedSetRouterRequest{
		Project:  a.id.Project,
		Region:   a.id.Region,
		Router:   a.id.Router,
		NamedSet: direct.LazyPtr(a.id.NamedSet),
	}
	op, err := a.gcpClient.DeleteNamedSet(ctx, req)
	if err != nil {
		if isNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent NamedSet, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting NamedSet %s: %w", a.id, err)
	}
	if !op.Done() {
		if err := op.Wait(ctx); err != nil {
			if isNotFound(err) {
				return true, nil
			}
			return false, fmt.Errorf("waiting for NamedSet %s deletion: %w", a.id, err)
		}
	}
	log.V(2).Info("successfully deleted NamedSet", "name", a.id)
	return true, nil
}
