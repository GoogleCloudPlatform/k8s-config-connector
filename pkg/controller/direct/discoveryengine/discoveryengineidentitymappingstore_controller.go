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
// krm.group: discoveryengine.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: DiscoveryEngineIdentityMappingStore

package discoveryengine

import (
	"context"
	"fmt"
	"strings"

	parent "github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/parent"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/discoveryengine/v1alpha1"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/discoveryengine/apiv1"
	discoveryenginepb "cloud.google.com/go/discoveryengine/apiv1/discoveryenginepb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.DiscoveryEngineIdentityMappingStoreGVK, NewIdentityMappingStoreModel)
}

func NewIdentityMappingStoreModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelIdentityMappingStore{config: *config}, nil
}

var _ directbase.Model = &modelIdentityMappingStore{}

type modelIdentityMappingStore struct {
	config config.ControllerConfig
}

func (m *modelIdentityMappingStore) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.DiscoveryEngineIdentityMappingStore{}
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
	id := i.(*krm.DiscoveryEngineIdentityMappingStoreIdentity)

	// Get discoveryengine GCP client
	gcpClient, err := m.client(ctx, id.Location)
	if err != nil {
		return nil, err
	}
	return &IdentityMappingStoreAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelIdentityMappingStore) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//discoveryengine.googleapis.com/") {
		return nil, nil
	}
	id := &krm.DiscoveryEngineIdentityMappingStoreIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx, id.Location)
	if err != nil {
		return nil, err
	}
	return &IdentityMappingStoreAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelIdentityMappingStore) client(ctx context.Context, location string) (*gcp.IdentityMappingStoreClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	if location != "" && location != "global" {
		opts = append(opts, option.WithEndpoint(fmt.Sprintf("https://discoveryengine.%s.rep.googleapis.com", location)))
	}
	gcpClient, err := gcp.NewIdentityMappingStoreRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building IdentityMappingStore client: %w", err)
	}
	return gcpClient, err
}

type IdentityMappingStoreAdapter struct {
	id        *krm.DiscoveryEngineIdentityMappingStoreIdentity
	gcpClient *gcp.IdentityMappingStoreClient
	desired   *krm.DiscoveryEngineIdentityMappingStore
	actual    *discoveryenginepb.IdentityMappingStore
}

var _ directbase.Adapter = &IdentityMappingStoreAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *IdentityMappingStoreAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting IdentityMappingStore", "name", a.id)

	req := &discoveryenginepb.GetIdentityMappingStoreRequest{
		Name: a.id.String(),
	}
	identitymappingstorepb, err := a.gcpClient.GetIdentityMappingStore(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting IdentityMappingStore %q: %w", a.id, err)
	}

	a.actual = identitymappingstorepb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *IdentityMappingStoreAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating IdentityMappingStore", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := DiscoveryEngineIdentityMappingStoreSpec_v1alpha1_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	resource.Name = a.id.String()

	req := &discoveryenginepb.CreateIdentityMappingStoreRequest{
		Parent:                 a.id.ParentString(),
		IdentityMappingStoreId: a.id.IdentityMappingStore,
		IdentityMappingStore:   resource,
	}
	created, err := a.gcpClient.CreateIdentityMappingStore(ctx, req)
	if err != nil {
		return fmt.Errorf("creating IdentityMappingStore %s: %w", a.id, err)
	}
	log.V(2).Info("successfully created IdentityMappingStore", "name", a.id)

	status := &krm.DiscoveryEngineIdentityMappingStoreStatus{}
	status.ObservedState = DiscoveryEngineIdentityMappingStoreObservedState_v1alpha1_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *IdentityMappingStoreAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating IdentityMappingStore", "name", a.id)

	_, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		DiscoveryEngineIdentityMappingStoreSpec_v1alpha1_FromProto,
		DiscoveryEngineIdentityMappingStoreSpec_v1alpha1_ToProto,
		nil,
	)
	if err != nil {
		return err
	}
	if report.HasDiff() {
		report.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, report)
		return fmt.Errorf("updating DiscoveryEngineIdentityMappingStore is not supported, fields modified: %v", updateMask.Paths)
	}

	status := &krm.DiscoveryEngineIdentityMappingStoreStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = DiscoveryEngineIdentityMappingStoreObservedState_v1alpha1_FromProto(mapCtx, a.actual)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *IdentityMappingStoreAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.DiscoveryEngineIdentityMappingStore{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(DiscoveryEngineIdentityMappingStoreSpec_v1alpha1_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.ProjectAndLocationRef = &parent.ProjectAndLocationRef{
		ProjectRef: &refsv1beta1.ProjectRef{External: a.id.Project},
		Location:   a.id.Location,
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.IdentityMappingStore)
	u.SetGroupVersionKind(krm.DiscoveryEngineIdentityMappingStoreGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *IdentityMappingStoreAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting IdentityMappingStore", "name", a.id)

	req := &discoveryenginepb.DeleteIdentityMappingStoreRequest{
		Name: a.id.String(),
	}
	op, err := a.gcpClient.DeleteIdentityMappingStore(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent IdentityMappingStore, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting IdentityMappingStore %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted IdentityMappingStore", "name", a.id)
	err = op.Wait(ctx)
	if err != nil {
		if direct.IsNotFound(err) || strings.Contains(err.Error(), "missing \"value\" field") || strings.Contains(err.Error(), "unsupported result type <nil>") {
			return true, nil
		}
		return false, fmt.Errorf("waiting delete IdentityMappingStore %s: %w", a.id, err)
	}
	return true, nil
}
