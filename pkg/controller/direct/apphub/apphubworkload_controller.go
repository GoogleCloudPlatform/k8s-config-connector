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
// krm.group: apphub.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: AppHubWorkload

package apphub

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/apphub/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/apphub/apiv1"
	apphubpb "cloud.google.com/go/apphub/apiv1/apphubpb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.AppHubWorkloadGVK, NewWorkloadModel)
}

func NewWorkloadModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelWorkload{config: *config}, nil
}

var _ directbase.Model = &modelWorkload{}

type modelWorkload struct {
	config config.ControllerConfig
}

func (m *modelWorkload) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.AppHubWorkload{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}
	i, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	id := i.(*krm.AppHubWorkloadIdentity)

	if err := common.NormalizeGreenfieldReferences(ctx, reader, obj, nil); err != nil {
		return nil, fmt.Errorf("normalizing references: %w", err)
	}

	// Get apphub GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &WorkloadAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelWorkload) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//apphub.googleapis.com/") {
		return nil, nil
	}
	id := &krm.AppHubWorkloadIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &WorkloadAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelWorkload) client(ctx context.Context) (*gcp.Client, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building Workload client: %w", err)
	}
	return gcpClient, err
}

type WorkloadAdapter struct {
	id        *krm.AppHubWorkloadIdentity
	gcpClient *gcp.Client
	desired   *krm.AppHubWorkload
	actual    *apphubpb.Workload
}

var _ directbase.Adapter = &WorkloadAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *WorkloadAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting Workload", "name", a.id)

	req := &apphubpb.GetWorkloadRequest{
		Name: a.id.String(),
	}
	workloadpb, err := a.gcpClient.GetWorkload(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting Workload %q: %w", a.id, err)
	}

	a.actual = workloadpb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *WorkloadAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating Workload", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := AppHubWorkloadSpec_v1alpha1_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	req := &apphubpb.CreateWorkloadRequest{
		Parent:     a.id.ParentString(),
		WorkloadId: a.id.Workload,
		Workload:   resource,
	}
	op, err := a.gcpClient.CreateWorkload(ctx, req)
	if err != nil {
		return fmt.Errorf("creating Workload %s: %w", a.id, err)
	}
	created, err := op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("Workload %s waiting creation: %w", a.id, err)
	}
	log.V(2).Info("successfully created Workload", "name", a.id)

	status := &krm.AppHubWorkloadStatus{}
	status.ObservedState = AppHubWorkloadObservedState_v1alpha1_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *WorkloadAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating Workload", "name", a.id)

	normalize := func(ctx context.Context, p *apphubpb.Workload) error {
		// GCP AppHub returns discoveredWorkload with project number instead of project ID.
		// Normalize discoveredWorkload to match actual if the discovered workload ID and location match.
		if a.actual.GetDiscoveredWorkload() != "" && p.GetDiscoveredWorkload() != "" {
			actualParent, actualID, err1 := krm.ParseDiscoveredWorkloadExternal(a.actual.GetDiscoveredWorkload())
			desiredParent, desiredID, err2 := krm.ParseDiscoveredWorkloadExternal(p.GetDiscoveredWorkload())
			if err1 == nil && err2 == nil && actualID == desiredID && actualParent.Location == desiredParent.Location {
				p.DiscoveredWorkload = a.actual.GetDiscoveredWorkload()
			}
		}
		return nil
	}

	resource, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		AppHubWorkloadSpec_v1alpha1_FromProto,
		AppHubWorkloadSpec_v1alpha1_ToProto,
		normalize,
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
		req := &apphubpb.UpdateWorkloadRequest{
			UpdateMask: updateMask,
			Workload:   resource,
		}
		op, err := a.gcpClient.UpdateWorkload(ctx, req)
		if err != nil {
			return fmt.Errorf("updating Workload %s: %w", a.id, err)
		}
		updated, err = op.Wait(ctx)
		if err != nil {
			return fmt.Errorf("Workload %s waiting update: %w", a.id, err)
		}
		log.V(2).Info("successfully updated Workload", "name", a.id)
	}

	status := &krm.AppHubWorkloadStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = AppHubWorkloadObservedState_v1alpha1_FromProto(mapCtx, updated)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *WorkloadAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.AppHubWorkload{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(AppHubWorkloadSpec_v1alpha1_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.AppHubWorkloadGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *WorkloadAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting Workload", "name", a.id)

	req := &apphubpb.DeleteWorkloadRequest{
		Name: a.id.String(),
	}
	op, err := a.gcpClient.DeleteWorkload(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent Workload, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting Workload %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted Workload", "name", a.id)
	err = op.Wait(ctx)
	if err != nil {
		if direct.IsNotFound(err) || strings.Contains(err.Error(), "missing \"value\" field") {
			return true, nil
		}
		return false, fmt.Errorf("waiting delete Workload %s: %w", a.id, err)
	}
	return true, nil
}
