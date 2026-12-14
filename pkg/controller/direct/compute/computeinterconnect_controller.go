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
// krm.kind: ComputeInterconnect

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
	"google.golang.org/protobuf/proto"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.ComputeInterconnectGVK, NewInterconnectModel)
}

func NewInterconnectModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelInterconnect{config: *config}, nil
}

var _ directbase.Model = &modelInterconnect{}

type modelInterconnect struct {
	config config.ControllerConfig
}

func (m *modelInterconnect) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.ComputeInterconnect{}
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
	id := i.(*krm.ComputeInterconnectIdentity)

	// Get compute GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &InterconnectAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelInterconnect) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//compute.googleapis.com/") {
		return nil, nil
	}
	id := &krm.ComputeInterconnectIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &InterconnectAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}

func (m *modelInterconnect) client(ctx context.Context) (*gcp.InterconnectsClient, error) {
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewInterconnectsRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building Interconnect client: %w", err)
	}
	return gcpClient, nil
}

type InterconnectAdapter struct {
	id        *krm.ComputeInterconnectIdentity
	gcpClient *gcp.InterconnectsClient
	desired   *krm.ComputeInterconnect
	actual    *computepb.Interconnect
}

var _ directbase.Adapter = &InterconnectAdapter{}

func (a *InterconnectAdapter) get(ctx context.Context) (*computepb.Interconnect, error) {
	req := &computepb.GetInterconnectRequest{
		Project:      a.id.Project,
		Interconnect: a.id.Interconnect,
	}
	return a.gcpClient.Get(ctx, req)
}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *InterconnectAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting Interconnect", "name", a.id)

	actual, err := a.get(ctx)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting ComputeInterconnect %q: %w", a.id, err)
	}
	a.actual = actual
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *InterconnectAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating ComputeInterconnect", "name", a.id)

	mapCtx := &direct.MapContext{}
	resource := ComputeInterconnectSpec_v1alpha1_ToProto(mapCtx, &a.desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	resource.Name = direct.LazyPtr(a.id.Interconnect)

	req := &computepb.InsertInterconnectRequest{
		Project:              a.id.Project,
		InterconnectResource: resource,
	}
	op, err := a.gcpClient.Insert(ctx, req)
	if err != nil {
		return fmt.Errorf("creating ComputeInterconnect %s: %w", a.id, err)
	}
	if err := op.Wait(ctx); err != nil {
		return fmt.Errorf("waiting for ComputeInterconnect %s creation: %w", a.id, err)
	}
	log.V(2).Info("successfully created ComputeInterconnect", "name", a.id)

	created, err := a.get(ctx)
	if err != nil {
		return fmt.Errorf("getting ComputeInterconnect %s after creation: %w", a.id, err)
	}

	if len(a.desired.Spec.Labels) > 0 && len(created.Labels) == 0 {
		setLabelsReq := &computepb.SetLabelsInterconnectRequest{
			Project:  a.id.Project,
			Resource: a.id.Interconnect,
			GlobalSetLabelsRequestResource: &computepb.GlobalSetLabelsRequest{
				Labels:           a.desired.Spec.Labels,
				LabelFingerprint: created.LabelFingerprint,
			},
		}
		setOp, err := a.gcpClient.SetLabels(ctx, setLabelsReq)
		if err != nil {
			return fmt.Errorf("setting ComputeInterconnect labels %s: %w", a.id, err)
		}
		if err := setOp.Wait(ctx); err != nil {
			return fmt.Errorf("waiting for ComputeInterconnect %s labels set: %w", a.id, err)
		}
		created, err = a.get(ctx)
		if err != nil {
			return fmt.Errorf("getting ComputeInterconnect %s after setting labels: %w", a.id, err)
		}
	}

	return a.setStatus(ctx, createOp, created)
}

func computeInterconnectSpecFromProto(mapCtx *direct.MapContext, in *computepb.Interconnect) *krm.ComputeInterconnectSpec {
	out := ComputeInterconnectSpec_v1alpha1_FromProto(mapCtx, in)
	if out != nil && direct.ValueOf(out.InterconnectType) == "IT_PRIVATE" {
		out.InterconnectType = direct.LazyPtr("DEDICATED")
	}
	return out
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *InterconnectAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating ComputeInterconnect", "name", a.id)

	normalize := func(ctx context.Context, p *computepb.Interconnect) error {
		if p.GetInterconnectType() == "IT_PRIVATE" {
			p.InterconnectType = direct.LazyPtr("DEDICATED")
		}
		return nil
	}

	resource, report, _, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		computeInterconnectSpecFromProto,
		ComputeInterconnectSpec_v1alpha1_ToProto,
		normalize,
	)
	if err != nil {
		return err
	}
	if !report.HasDiff() {
		log.V(2).Info("no field needs update", "name", a.id.String())
		return a.setStatus(ctx, updateOp, a.actual)
	}

	report.Object = updateOp.GetUnstructured()
	structuredreporting.ReportDiff(ctx, report)

	fields := report.FieldsByID()
	_, labelsChanged := fields["labels"]
	delete(fields, "labels")

	if len(fields) > 0 {
		patchResource := proto.Clone(resource).(*computepb.Interconnect)
		patchResource.Labels = nil

		req := &computepb.PatchInterconnectRequest{
			Project:              a.id.Project,
			Interconnect:         a.id.Interconnect,
			InterconnectResource: patchResource,
		}
		op, err := a.gcpClient.Patch(ctx, req)
		if err != nil {
			return fmt.Errorf("updating ComputeInterconnect %s: %w", a.id, err)
		}
		if err := op.Wait(ctx); err != nil {
			return fmt.Errorf("waiting for ComputeInterconnect %s update: %w", a.id, err)
		}
		log.V(2).Info("successfully updated ComputeInterconnect", "name", a.id)
	}

	if labelsChanged {
		log.V(2).Info("updating ComputeInterconnect labels", "name", a.id)
		fingerprint := a.actual.LabelFingerprint
		if len(fields) > 0 {
			latest, err := a.get(ctx)
			if err != nil {
				return fmt.Errorf("getting ComputeInterconnect %s before setting labels: %w", a.id, err)
			}
			fingerprint = latest.LabelFingerprint
		}

		req := &computepb.SetLabelsInterconnectRequest{
			Project:  a.id.Project,
			Resource: a.id.Interconnect,
			GlobalSetLabelsRequestResource: &computepb.GlobalSetLabelsRequest{
				Labels:           a.desired.Spec.Labels,
				LabelFingerprint: fingerprint,
			},
		}
		op, err := a.gcpClient.SetLabels(ctx, req)
		if err != nil {
			return fmt.Errorf("updating ComputeInterconnect labels %s: %w", a.id, err)
		}
		if err := op.Wait(ctx); err != nil {
			return fmt.Errorf("waiting for ComputeInterconnect %s labels update: %w", a.id, err)
		}
		log.V(2).Info("successfully updated ComputeInterconnect labels", "name", a.id)
	}

	updated, err := a.get(ctx)
	if err != nil {
		return fmt.Errorf("getting ComputeInterconnect %s after update: %w", a.id, err)
	}

	return a.setStatus(ctx, updateOp, updated)
}

func (a *InterconnectAdapter) setStatus(ctx context.Context, op directbase.Operation, actual *computepb.Interconnect) error {
	status := &krm.ComputeInterconnectStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = ComputeInterconnectObservedState_v1alpha1_FromProto(mapCtx, actual)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return op.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *InterconnectAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.ComputeInterconnect{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(computeInterconnectSpecFromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}

	obj.Spec.ProjectRef = &refsv1beta1.ProjectRef{External: a.id.Project}

	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.Interconnect)
	u.SetGroupVersionKind(krm.ComputeInterconnectGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *InterconnectAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting ComputeInterconnect", "name", a.id)

	req := &computepb.DeleteInterconnectRequest{
		Project:      a.id.Project,
		Interconnect: a.id.Interconnect,
	}
	op, err := a.gcpClient.Delete(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return true, nil
		}
		return false, fmt.Errorf("deleting ComputeInterconnect %s: %w", a.id, err)
	}
	if err := op.Wait(ctx); err != nil {
		if direct.IsNotFound(err) {
			return true, nil
		}
		return false, fmt.Errorf("waiting for ComputeInterconnect %s deletion: %w", a.id, err)
	}
	return true, nil
}
