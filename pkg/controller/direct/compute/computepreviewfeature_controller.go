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
// krm.kind: ComputePreviewFeature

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

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.ComputePreviewFeatureGVK, NewPreviewFeatureModel)
}

func NewPreviewFeatureModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelPreviewFeature{config: *config}, nil
}

var _ directbase.Model = &modelPreviewFeature{}

type modelPreviewFeature struct {
	config config.ControllerConfig
}

func (m *modelPreviewFeature) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.ComputePreviewFeature{}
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
	id := i.(*krm.ComputePreviewFeatureIdentity)

	// Get compute GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &PreviewFeatureAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelPreviewFeature) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//compute.googleapis.com/") {
		return nil, nil
	}
	id := &krm.ComputePreviewFeatureIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &PreviewFeatureAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}

func (m *modelPreviewFeature) client(ctx context.Context) (*gcp.PreviewFeaturesClient, error) {
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewPreviewFeaturesRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building PreviewFeature client: %w", err)
	}
	return gcpClient, nil
}

type PreviewFeatureAdapter struct {
	id        *krm.ComputePreviewFeatureIdentity
	gcpClient *gcp.PreviewFeaturesClient
	desired   *krm.ComputePreviewFeature
	actual    *computepb.PreviewFeature
}

var _ directbase.Adapter = &PreviewFeatureAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *PreviewFeatureAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting PreviewFeature", "name", a.id)

	req := &computepb.GetPreviewFeatureRequest{
		Project:        a.id.Project,
		PreviewFeature: a.id.PreviewFeature,
	}
	feature, err := a.gcpClient.Get(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting PreviewFeature %q: %w", a.id.String(), err)
	}
	a.actual = feature
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *PreviewFeatureAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	return fmt.Errorf("ComputePreviewFeature %q not found in GCP; preview features are predefined by GCP and cannot be created", a.id.String())
}

func normalizePreviewFeature(ctx context.Context, p *computepb.PreviewFeature) error {
	p.RolloutOperation = nil
	return nil
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *PreviewFeatureAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating PreviewFeature", "name", a.id)

	desiredProto, report, _, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		ComputePreviewFeatureSpec_v1alpha1_FromProto,
		ComputePreviewFeatureSpec_v1alpha1_ToProto,
		normalizePreviewFeature,
	)
	if err != nil {
		return err
	}
	if report.HasDiff() {
		report.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, report)

		if desiredProto.RolloutOperation == nil {
			desiredProto.RolloutOperation = &computepb.PreviewFeatureRolloutOperation{
				RolloutInput: &computepb.PreviewFeatureRolloutOperationRolloutInput{
					PredefinedRolloutPlan: direct.LazyPtr("ROLLOUT_PLAN_FAST_ROLLOUT"),
				},
			}
		}

		req := &computepb.UpdatePreviewFeatureRequest{
			Project:                a.id.Project,
			PreviewFeature:         a.id.PreviewFeature,
			PreviewFeatureResource: desiredProto,
		}
		op, err := a.gcpClient.Update(ctx, req)
		if err != nil {
			return fmt.Errorf("updating PreviewFeature %q: %w", a.id.String(), err)
		}
		if !op.Done() {
			if err := op.Wait(ctx); err != nil {
				return fmt.Errorf("waiting for PreviewFeature %q update: %w", a.id.String(), err)
			}
		}

		// Refresh actual state after update
		getReq := &computepb.GetPreviewFeatureRequest{
			Project:        a.id.Project,
			PreviewFeature: a.id.PreviewFeature,
		}
		updated, err := a.gcpClient.Get(ctx, getReq)
		if err != nil {
			return fmt.Errorf("getting PreviewFeature %q after update: %w", a.id.String(), err)
		}
		a.actual = updated
	}

	return a.setStatus(ctx, updateOp)
}

func (a *PreviewFeatureAdapter) setStatus(ctx context.Context, op directbase.Operation) error {
	status := &krm.ComputePreviewFeatureStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = ComputePreviewFeatureObservedState_v1alpha1_FromProto(mapCtx, a.actual)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return op.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *PreviewFeatureAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.ComputePreviewFeature{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(ComputePreviewFeatureSpec_v1alpha1_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.ProjectRef = &refsv1beta1.ProjectRef{External: a.id.Project}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.PreviewFeature)
	u.SetGroupVersionKind(krm.ComputePreviewFeatureGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *PreviewFeatureAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deletion not supported for PreviewFeature, removing finalizer without deleting GCP resource", "name", a.id)
	return true, nil
}
