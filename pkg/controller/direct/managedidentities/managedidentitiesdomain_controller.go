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
// krm.group: managedidentities.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: ManagedIdentitiesDomain

package managedidentities

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/managedidentities/v1alpha1"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/managedidentities/apiv1"
	managedidentitiespb "cloud.google.com/go/managedidentities/apiv1/managedidentitiespb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.ManagedIdentitiesDomainGVK, NewDomainModel)
}

func NewDomainModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelDomain{config: *config}, nil
}

var _ directbase.Model = &modelDomain{}

type modelDomain struct {
	config config.ControllerConfig
}

func (m *modelDomain) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.ManagedIdentitiesDomain{}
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
	id := i.(*krm.ManagedIdentitiesDomainIdentity)

	// Get managedidentities GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &DomainAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelDomain) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//managedidentities.googleapis.com/") {
		return nil, nil
	}
	id := &krm.ManagedIdentitiesDomainIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &DomainAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelDomain) client(ctx context.Context) (*gcp.Client, error) {
	var opts []option.ClientOption
	opts, err := m.config.GRPCClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building Domain client: %w", err)
	}
	return gcpClient, err
}

type DomainAdapter struct {
	id        *krm.ManagedIdentitiesDomainIdentity
	gcpClient *gcp.Client
	desired   *krm.ManagedIdentitiesDomain
	actual    *managedidentitiespb.Domain
}

var _ directbase.Adapter = &DomainAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *DomainAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting Domain", "name", a.id)

	req := &managedidentitiespb.GetDomainRequest{
		Name: a.id.String(),
	}
	domainpb, err := a.gcpClient.GetDomain(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting Domain %q: %w", a.id, err)
	}

	a.actual = domainpb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *DomainAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating Domain", "name", a.id)

	mapCtx := &direct.MapContext{}
	desired := a.desired.DeepCopy()

	resource := ManagedIdentitiesDomainSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	resource.Name = a.id.String()

	req := &managedidentitiespb.CreateMicrosoftAdDomainRequest{
		Parent:     a.id.ParentString(),
		DomainName: a.id.Domain,
		Domain:     resource,
	}
	op, err := a.gcpClient.CreateMicrosoftAdDomain(ctx, req)
	if err != nil {
		return fmt.Errorf("creating Domain %s: %w", a.id, err)
	}
	created, err := op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("Domain %s waiting creation: %w", a.id, err)
	}
	log.V(2).Info("successfully created Domain", "name", a.id)

	status := &krm.ManagedIdentitiesDomainStatus{}
	status.ObservedState = ManagedIdentitiesDomainObservedState_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *DomainAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating Domain", "name", a.id)

	resource, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		ManagedIdentitiesDomainSpec_FromProto,
		ManagedIdentitiesDomainSpec_ToProto,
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
		req := &managedidentitiespb.UpdateDomainRequest{
			UpdateMask: updateMask,
			Domain:     resource,
		}
		op, err := a.gcpClient.UpdateDomain(ctx, req)
		if err != nil {
			return fmt.Errorf("updating Domain %s: %w", a.id, err)
		}
		updated, err = op.Wait(ctx)
		if err != nil {
			return fmt.Errorf("Domain %s waiting update: %w", a.id, err)
		}
		log.V(2).Info("successfully updated Domain", "name", a.id)
	}

	status := &krm.ManagedIdentitiesDomainStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = ManagedIdentitiesDomainObservedState_FromProto(mapCtx, updated)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *DomainAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.ManagedIdentitiesDomain{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(ManagedIdentitiesDomainSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.ProjectRef = &refsv1beta1.ProjectRef{External: a.id.Project}
	obj.Spec.ResourceID = direct.LazyPtr(a.id.Domain)
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.Domain)
	u.SetGroupVersionKind(krm.ManagedIdentitiesDomainGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *DomainAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting Domain", "name", a.id)

	req := &managedidentitiespb.DeleteDomainRequest{
		Name: a.id.String(),
	}
	op, err := a.gcpClient.DeleteDomain(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent Domain, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting Domain %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted Domain", "name", a.id)
	err = op.Wait(ctx)
	if err != nil {
		if direct.IsNotFound(err) || strings.Contains(err.Error(), "missing \"value\" field") {
			return true, nil
		}
		return false, fmt.Errorf("waiting delete Domain %s: %w", a.id, err)
	}
	return true, nil
}
