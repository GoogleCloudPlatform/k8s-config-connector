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
// krm.group: securitycenter.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: SecurityCenterResourceValueConfig

package securitycenter

import (
	"context"
	"fmt"
	"strings"

	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/securitycenter/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/securitycenter/apiv1"
	securitycenterpb "cloud.google.com/go/securitycenter/apiv1/securitycenterpb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.SecurityCenterResourceValueConfigGVK, NewResourceValueConfigModel)
}

func NewResourceValueConfigModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelResourceValueConfig{config: *config}, nil
}

var _ directbase.Model = &modelResourceValueConfig{}

type modelResourceValueConfig struct {
	config config.ControllerConfig
}

func (m *modelResourceValueConfig) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.SecurityCenterResourceValueConfig{}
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
	id := i.(*krm.SecurityCenterResourceValueConfigIdentity)

	// Get securitycenter GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &ResourceValueConfigAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelResourceValueConfig) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//securitycenter.googleapis.com/") {
		return nil, nil
	}
	id := &krm.SecurityCenterResourceValueConfigIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &ResourceValueConfigAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelResourceValueConfig) client(ctx context.Context) (*gcp.Client, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building ResourceValueConfig client: %w", err)
	}
	return gcpClient, err
}

type ResourceValueConfigAdapter struct {
	id        *krm.SecurityCenterResourceValueConfigIdentity
	gcpClient *gcp.Client
	desired   *krm.SecurityCenterResourceValueConfig
	actual    *securitycenterpb.ResourceValueConfig
}

var _ directbase.Adapter = &ResourceValueConfigAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *ResourceValueConfigAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting ResourceValueConfig", "name", a.id)
	if !a.id.HasIdentitySpecified() {
		return false, nil
	}

	req := &securitycenterpb.GetResourceValueConfigRequest{
		Name: a.id.String(),
	}
	resourcevalueconfigpb, err := a.gcpClient.GetResourceValueConfig(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting ResourceValueConfig %q: %w", a.id, err)
	}

	a.actual = resourcevalueconfigpb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *ResourceValueConfigAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating ResourceValueConfig", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := SecurityCenterResourceValueConfigSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	req := &securitycenterpb.BatchCreateResourceValueConfigsRequest{
		Parent: a.id.ParentString(),
		Requests: []*securitycenterpb.CreateResourceValueConfigRequest{
			{
				Parent:              a.id.ParentString(),
				ResourceValueConfig: resource,
			},
		},
	}
	resp, err := a.gcpClient.BatchCreateResourceValueConfigs(ctx, req)
	if err != nil {
		return fmt.Errorf("creating ResourceValueConfig %s: %w", a.id, err)
	}
	if len(resp.GetResourceValueConfigs()) == 0 {
		return fmt.Errorf("creating ResourceValueConfig %s: empty response from BatchCreateResourceValueConfigs", a.id)
	}
	created := resp.GetResourceValueConfigs()[0]
	log.V(2).Info("successfully created ResourceValueConfig", "name", a.id)

	status := &krm.SecurityCenterResourceValueConfigStatus{}
	status.ObservedState = SecurityCenterResourceValueConfigObservedState_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	parsedID := &krm.SecurityCenterResourceValueConfigIdentity{}
	if err := parsedID.FromExternal(created.Name); err != nil {
		return err
	}
	a.id.ResourceValueConfig = parsedID.ResourceValueConfig
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *ResourceValueConfigAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating ResourceValueConfig", "name", a.id)

	resource, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		SecurityCenterResourceValueConfigSpec_FromProto,
		SecurityCenterResourceValueConfigSpec_ToProto,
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
		req := &securitycenterpb.UpdateResourceValueConfigRequest{
			UpdateMask:          updateMask,
			ResourceValueConfig: resource,
		}
		updated, err = a.gcpClient.UpdateResourceValueConfig(ctx, req)
		if err != nil {
			return fmt.Errorf("updating ResourceValueConfig %s: %w", a.id, err)
		}
		log.V(2).Info("successfully updated ResourceValueConfig", "name", a.id)
	}

	status := &krm.SecurityCenterResourceValueConfigStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = SecurityCenterResourceValueConfigObservedState_FromProto(mapCtx, updated)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *ResourceValueConfigAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.SecurityCenterResourceValueConfig{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(SecurityCenterResourceValueConfigSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.OrganizationRef = &refs.OrganizationRef{
		External: "organizations/" + a.id.Organization,
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.ResourceValueConfig)
	u.SetGroupVersionKind(krm.SecurityCenterResourceValueConfigGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *ResourceValueConfigAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting ResourceValueConfig", "name", a.id)

	if !a.id.HasIdentitySpecified() {
		return true, nil
	}

	req := &securitycenterpb.DeleteResourceValueConfigRequest{
		Name: a.id.String(),
	}
	err := a.gcpClient.DeleteResourceValueConfig(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent ResourceValueConfig, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting ResourceValueConfig %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted ResourceValueConfig", "name", a.id)
	return true, nil
}
