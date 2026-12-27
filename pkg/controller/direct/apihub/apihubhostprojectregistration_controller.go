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
// krm.kind: APIHubHostProjectRegistration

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
	registry.RegisterModel(krm.APIHubHostProjectRegistrationGVK, NewHostProjectRegistrationModel, registry.CannotBeDeleted())
}

func NewHostProjectRegistrationModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelHostProjectRegistration{config: *config}, nil
}

var _ directbase.Model = &modelHostProjectRegistration{}

type modelHostProjectRegistration struct {
	config config.ControllerConfig
}

func (m *modelHostProjectRegistration) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.APIHubHostProjectRegistration{}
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
	id := i.(*krm.APIHubHostProjectRegistrationIdentity)

	// Get apihub GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &HostProjectRegistrationAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelHostProjectRegistration) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//apihub.googleapis.com/") {
		return nil, nil
	}
	id := &krm.APIHubHostProjectRegistrationIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &HostProjectRegistrationAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelHostProjectRegistration) client(ctx context.Context) (*gcp.HostProjectRegistrationClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewHostProjectRegistrationRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building HostProjectRegistration client: %w", err)
	}
	return gcpClient, err
}

type HostProjectRegistrationAdapter struct {
	id        *krm.APIHubHostProjectRegistrationIdentity
	gcpClient *gcp.HostProjectRegistrationClient
	desired   *krm.APIHubHostProjectRegistration
	actual    *apihubpb.HostProjectRegistration
}

var _ directbase.Adapter = &HostProjectRegistrationAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *HostProjectRegistrationAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting HostProjectRegistration", "name", a.id)

	req := &apihubpb.GetHostProjectRegistrationRequest{
		Name: a.id.String(),
	}
	hostprojectregistrationpb, err := a.gcpClient.GetHostProjectRegistration(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting HostProjectRegistration %q: %w", a.id, err)
	}

	a.actual = hostprojectregistrationpb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *HostProjectRegistrationAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating HostProjectRegistration", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := APIHubHostProjectRegistrationSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	req := &apihubpb.CreateHostProjectRegistrationRequest{
		Parent:                    a.id.ParentString(),
		HostProjectRegistrationId: a.id.HostProjectRegistration,
		HostProjectRegistration:   resource,
	}
	created, err := a.gcpClient.CreateHostProjectRegistration(ctx, req)
	if err != nil {
		return fmt.Errorf("creating HostProjectRegistration %s: %w", a.id, err)
	}
	log.V(2).Info("successfully created HostProjectRegistration", "name", a.id)

	status := &krm.APIHubHostProjectRegistrationStatus{}
	status.ObservedState = APIHubHostProjectRegistrationObservedState_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *HostProjectRegistrationAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating HostProjectRegistration", "name", a.id)

	normalize := func(ctx context.Context, p *apihubpb.HostProjectRegistration) error {
		if a.actual != nil && a.actual.GetGcpProject() != "" {
			if p.GetGcpProject() == "projects/"+a.id.HostProjectRegistration || p.GetGcpProject() == a.id.HostProjectRegistration {
				p.GcpProject = a.actual.GetGcpProject()
			}
		}
		return nil
	}

	diffRes, err := common.CompareSpecifiedSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		APIHubHostProjectRegistrationSpec_FromProto,
		APIHubHostProjectRegistrationSpec_ToProto,
		normalize,
	)
	if err != nil {
		return err
	}
	if !diffRes.Empty() {
		diffRes.Diff.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, diffRes.Diff)
		return fmt.Errorf("updating APIHubHostProjectRegistration is not supported, fields modified: %v", diffRes.FieldMask.Paths)
	}

	status := &krm.APIHubHostProjectRegistrationStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = APIHubHostProjectRegistrationObservedState_FromProto(mapCtx, a.actual)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *HostProjectRegistrationAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.APIHubHostProjectRegistration{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(APIHubHostProjectRegistrationSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.APIHubHostProjectRegistrationGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *HostProjectRegistrationAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deletion not supported for HostProjectRegistration, removing finalizer without deleting GCP resource", "name", a.id)
	return true, nil
}
