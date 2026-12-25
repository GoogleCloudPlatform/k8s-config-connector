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
// krm.group: billing.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: BillingProjectBillingInfo

package billing

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/billing/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/billing/apiv1"
	billingpb "cloud.google.com/go/billing/apiv1/billingpb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.BillingProjectBillingInfoGVK, NewProjectBillingInfoModel)
}

func NewProjectBillingInfoModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelProjectBillingInfo{config: *config}, nil
}

var _ directbase.Model = &modelProjectBillingInfo{}

type modelProjectBillingInfo struct {
	config config.ControllerConfig
}

func (m *modelProjectBillingInfo) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.BillingProjectBillingInfo{}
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
	id := i.(*krm.BillingProjectBillingInfoIdentity)

	// Get billing GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &ProjectBillingInfoAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelProjectBillingInfo) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//cloudbilling.googleapis.com/") {
		return nil, nil
	}
	id := &krm.BillingProjectBillingInfoIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &ProjectBillingInfoAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelProjectBillingInfo) client(ctx context.Context) (*gcp.CloudBillingClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewCloudBillingRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building ProjectBillingInfo client: %w", err)
	}
	return gcpClient, err
}

type ProjectBillingInfoAdapter struct {
	id        *krm.BillingProjectBillingInfoIdentity
	gcpClient *gcp.CloudBillingClient
	desired   *krm.BillingProjectBillingInfo
	actual    *billingpb.ProjectBillingInfo
}

var _ directbase.Adapter = &ProjectBillingInfoAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *ProjectBillingInfoAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting ProjectBillingInfo", "name", a.id)

	req := &billingpb.GetProjectBillingInfoRequest{
		Name: a.id.ParentString(),
	}
	projectbillinginfopb, err := a.gcpClient.GetProjectBillingInfo(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting ProjectBillingInfo %q: %w", a.id, err)
	}

	a.actual = projectbillinginfopb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *ProjectBillingInfoAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating (updating singleton) ProjectBillingInfo", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := BillingProjectBillingInfoSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	resource.Name = a.id.String()

	req := &billingpb.UpdateProjectBillingInfoRequest{
		Name:               a.id.ParentString(),
		ProjectBillingInfo: resource,
	}
	created, err := a.gcpClient.UpdateProjectBillingInfo(ctx, req)
	if err != nil {
		return fmt.Errorf("creating ProjectBillingInfo %s: %w", a.id, err)
	}
	log.V(2).Info("successfully created ProjectBillingInfo", "name", a.id)

	status := &krm.BillingProjectBillingInfoStatus{}
	status.ObservedState = BillingProjectBillingInfoObservedState_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *ProjectBillingInfoAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating ProjectBillingInfo", "name", a.id)

	diffRes, err := common.CompareSpecifiedSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		BillingProjectBillingInfoSpec_FromProto,
		BillingProjectBillingInfoSpec_ToProto,
		nil,
	)
	if err != nil {
		return err
	}
	updated := a.actual
	if diffRes.Empty() {
		log.V(2).Info("no field needs update", "name", a.id)
	} else {
		diffRes.Diff.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, diffRes.Diff)
		diffRes.MergedDesired.Name = a.id.String()
		req := &billingpb.UpdateProjectBillingInfoRequest{
			Name:               a.id.ParentString(),
			ProjectBillingInfo: diffRes.MergedDesired,
		}
		updated, err = a.gcpClient.UpdateProjectBillingInfo(ctx, req)
		if err != nil {
			return fmt.Errorf("updating ProjectBillingInfo %s: %w", a.id, err)
		}
		log.V(2).Info("successfully updated ProjectBillingInfo", "name", a.id)
	}

	status := &krm.BillingProjectBillingInfoStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = BillingProjectBillingInfoObservedState_FromProto(mapCtx, updated)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *ProjectBillingInfoAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.BillingProjectBillingInfo{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(BillingProjectBillingInfoSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.BillingProjectBillingInfoGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *ProjectBillingInfoAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deletion not supported for ProjectBillingInfo, removing finalizer without deleting GCP resource", "name", a.id)
	return true, nil
}
