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
// krm.group: apihub.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: APIHubRuntimeProjectAttachment

package apihub

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/apihub/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/apihub/apiv1"
	apihubpb "cloud.google.com/go/apihub/apiv1/apihubpb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.APIHubRuntimeProjectAttachmentGVK, NewRuntimeProjectAttachmentModel)
}

func NewRuntimeProjectAttachmentModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelRuntimeProjectAttachment{config: *config}, nil
}

var _ directbase.Model = &modelRuntimeProjectAttachment{}

type modelRuntimeProjectAttachment struct {
	config config.ControllerConfig
}

func (m *modelRuntimeProjectAttachment) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.APIHubRuntimeProjectAttachment{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}
	i, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	id := i.(*krm.APIHubRuntimeProjectAttachmentIdentity)

	if err := common.NormalizeGreenfieldReferences(ctx, reader, obj, nil); err != nil {
		return nil, fmt.Errorf("normalizing references: %w", err)
	}

	// Get apihub GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &RuntimeProjectAttachmentAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelRuntimeProjectAttachment) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//apihub.googleapis.com/") {
		return nil, nil
	}
	id := &krm.APIHubRuntimeProjectAttachmentIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &RuntimeProjectAttachmentAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelRuntimeProjectAttachment) client(ctx context.Context) (*gcp.RuntimeProjectAttachmentClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewRuntimeProjectAttachmentRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building RuntimeProjectAttachment client: %w", err)
	}
	return gcpClient, err
}

type RuntimeProjectAttachmentAdapter struct {
	id        *krm.APIHubRuntimeProjectAttachmentIdentity
	gcpClient *gcp.RuntimeProjectAttachmentClient
	desired   *krm.APIHubRuntimeProjectAttachment
	actual    *apihubpb.RuntimeProjectAttachment
}

var _ directbase.Adapter = &RuntimeProjectAttachmentAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *RuntimeProjectAttachmentAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting RuntimeProjectAttachment", "name", a.id)

	req := &apihubpb.GetRuntimeProjectAttachmentRequest{
		Name: a.id.String(),
	}
	runtimeprojectattachmentpb, err := a.gcpClient.GetRuntimeProjectAttachment(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting RuntimeProjectAttachment %q: %w", a.id, err)
	}

	a.actual = runtimeprojectattachmentpb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *RuntimeProjectAttachmentAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating RuntimeProjectAttachment", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := APIHubRuntimeProjectAttachmentSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	req := &apihubpb.CreateRuntimeProjectAttachmentRequest{
		Parent:                     a.id.ParentString(),
		RuntimeProjectAttachmentId: a.id.Runtime_project_attachment,
		RuntimeProjectAttachment:   resource,
	}
	created, err := a.gcpClient.CreateRuntimeProjectAttachment(ctx, req)
	if err != nil {
		return fmt.Errorf("creating RuntimeProjectAttachment %s: %w", a.id, err)
	}
	log.V(2).Info("successfully created RuntimeProjectAttachment", "name", a.id)

	status := &krm.APIHubRuntimeProjectAttachmentStatus{}
	status.ObservedState = APIHubRuntimeProjectAttachmentObservedState_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *RuntimeProjectAttachmentAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating RuntimeProjectAttachment", "name", a.id)

	normalize := func(ctx context.Context, pb *apihubpb.RuntimeProjectAttachment) error {
		if a.actual != nil && a.actual.GetRuntimeProject() != "" {
			if pb.GetRuntimeProject() == "projects/"+a.id.Runtime_project_attachment || pb.GetRuntimeProject() == a.id.Runtime_project_attachment {
				pb.RuntimeProject = a.actual.GetRuntimeProject()
			}
		}
		return nil
	}

	_, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		APIHubRuntimeProjectAttachmentSpec_FromProto,
		APIHubRuntimeProjectAttachmentSpec_ToProto,
		normalize,
	)
	if err != nil {
		return err
	}
	if report.HasDiff() {
		report.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, report)
		return fmt.Errorf("updating APIHubRuntimeProjectAttachment is not supported, fields modified: %v", updateMask.Paths)
	}

	status := &krm.APIHubRuntimeProjectAttachmentStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = APIHubRuntimeProjectAttachmentObservedState_FromProto(mapCtx, a.actual)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *RuntimeProjectAttachmentAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.APIHubRuntimeProjectAttachment{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(APIHubRuntimeProjectAttachmentSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.APIHubRuntimeProjectAttachmentGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *RuntimeProjectAttachmentAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting RuntimeProjectAttachment", "name", a.id)

	req := &apihubpb.DeleteRuntimeProjectAttachmentRequest{
		Name: a.id.String(),
	}
	err := a.gcpClient.DeleteRuntimeProjectAttachment(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent RuntimeProjectAttachment, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting RuntimeProjectAttachment %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted RuntimeProjectAttachment", "name", a.id)
	return true, nil
}
