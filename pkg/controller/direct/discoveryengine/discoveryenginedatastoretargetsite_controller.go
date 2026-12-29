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
// krm.kind: DiscoveryEngineDataStoreTargetSite

package discoveryengine

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/discoveryengine/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/discoveryengine/apiv1"
	discoveryenginepb "cloud.google.com/go/discoveryengine/apiv1/discoveryenginepb"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.DiscoveryEngineDataStoreTargetSiteGVK, NewTargetSiteModel)
}

func NewTargetSiteModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelTargetSite{config: *config}, nil
}

var _ directbase.Model = &modelTargetSite{}

type modelTargetSite struct {
	config config.ControllerConfig
}

func (m *modelTargetSite) client(ctx context.Context, projectID, location string) (*gcp.SiteSearchEngineClient, error) {
	opts, err := restClientOptions(m.config, projectID, location)
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewSiteSearchEngineRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building TargetSite client: %w", err)
	}
	return gcpClient, err
}

func (m *modelTargetSite) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.DiscoveryEngineDataStoreTargetSite{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}

	if err := common.NormalizeGreenfieldReferences(ctx, reader, obj, nil); err != nil {
		return nil, fmt.Errorf("normalizing references: %w", err)
	}

	id, err := krm.NewTargetSiteIdentity(ctx, reader, obj)
	if err != nil {
		return nil, err
	}

	// Get discoveryengine GCP client
	gcpClient, err := m.client(ctx, id.Project, id.Location)
	if err != nil {
		return nil, err
	}
	return &TargetSiteAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelTargetSite) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	log := klog.FromContext(ctx)
	if strings.HasPrefix(url, "//discoveryengine.googleapis.com/") {
		trimmed := strings.TrimPrefix(url, "//discoveryengine.googleapis.com/")
		id := &krm.DiscoveryEngineDataStoreTargetSiteIdentity{}
		if err := id.FromExternal(trimmed); err != nil {
			log.V(2).Error(err, "url did not match DiscoveryEngineDataStoreTargetSite format", "url", url)
			return nil, nil
		}
		gcpClient, err := m.client(ctx, id.Project, id.Location)
		if err != nil {
			return nil, err
		}
		return &TargetSiteAdapter{
			gcpClient: gcpClient,
			id:        id,
		}, nil
	}
	return nil, nil
}

type TargetSiteAdapter struct {
	id        *krm.TargetSiteIdentity
	gcpClient *gcp.SiteSearchEngineClient
	desired   *krm.DiscoveryEngineDataStoreTargetSite
	actual    *discoveryenginepb.TargetSite
}

var _ directbase.Adapter = &TargetSiteAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *TargetSiteAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting TargetSite", "name", a.id)
	if a.id.TargetSite == "" {
		return false, nil
	}

	req := &discoveryenginepb.GetTargetSiteRequest{
		Name: a.id.String(),
	}
	targetsitepb, err := a.gcpClient.GetTargetSite(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting TargetSite %q: %w", a.id, err)
	}

	a.actual = targetsitepb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *TargetSiteAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating TargetSite", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := DiscoveryEngineDataStoreTargetSiteSpec_v1alpha1_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	resource.Name = ""

	req := &discoveryenginepb.CreateTargetSiteRequest{
		Parent:     a.id.ParentString(),
		TargetSite: resource,
	}
	op, err := a.gcpClient.CreateTargetSite(ctx, req)
	if err != nil && strings.Contains(err.Error(), "Only Advanced Site Search data stores are permitted") {
		log.V(2).Info("enabling advanced site search for data store", "parent", a.id.ParentString())
		enableOp, enableErr := a.gcpClient.EnableAdvancedSiteSearch(ctx, &discoveryenginepb.EnableAdvancedSiteSearchRequest{
			SiteSearchEngine: a.id.ParentString(),
		})
		if enableErr != nil {
			return fmt.Errorf("enabling advanced site search on %s: %w", a.id.ParentString(), enableErr)
		}
		if _, enableErr := enableOp.Wait(ctx); enableErr != nil {
			return fmt.Errorf("waiting for advanced site search enablement on %s: %w", a.id.ParentString(), enableErr)
		}
		op, err = a.gcpClient.CreateTargetSite(ctx, req)
	}
	if err != nil {
		return fmt.Errorf("creating TargetSite %s: %w", a.id, err)
	}
	created, err := op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("TargetSite %s waiting creation: %w", a.id, err)
	}
	log.V(2).Info("successfully created TargetSite", "name", created.GetName())

	createdID := &krm.DiscoveryEngineDataStoreTargetSiteIdentity{}
	if err := createdID.FromExternal(created.GetName()); err != nil {
		return fmt.Errorf("parsing created TargetSite name %q: %w", created.GetName(), err)
	}
	a.id.TargetSite = createdID.TargetSite

	status := &krm.DiscoveryEngineDataStoreTargetSiteStatus{}
	status.ObservedState = DiscoveryEngineDataStoreTargetSiteObservedState_v1alpha1_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(created.GetName())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *TargetSiteAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating TargetSite", "name", a.id)

	if a.actual != nil && a.actual.GetName() != "" {
		if err := a.id.FromExternal(a.actual.GetName()); err != nil {
			return fmt.Errorf("parsing TargetSite name %q: %w", a.actual.GetName(), err)
		}
	}

	resource, report, _, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		DiscoveryEngineDataStoreTargetSiteSpec_v1alpha1_FromProto,
		DiscoveryEngineDataStoreTargetSiteSpec_v1alpha1_ToProto,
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
		req := &discoveryenginepb.UpdateTargetSiteRequest{
			TargetSite: resource,
		}
		op, err := a.gcpClient.UpdateTargetSite(ctx, req)
		if err != nil {
			return fmt.Errorf("updating TargetSite %s: %w", a.id, err)
		}
		updated, err = op.Wait(ctx)
		if err != nil {
			return fmt.Errorf("TargetSite %s waiting update: %w", a.id, err)
		}
		log.V(2).Info("successfully updated TargetSite", "name", a.id)
		if err := a.id.FromExternal(updated.GetName()); err != nil {
			return fmt.Errorf("parsing TargetSite name %q: %w", updated.GetName(), err)
		}
	}

	status := &krm.DiscoveryEngineDataStoreTargetSiteStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = DiscoveryEngineDataStoreTargetSiteObservedState_v1alpha1_FromProto(mapCtx, updated)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *TargetSiteAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.DiscoveryEngineDataStoreTargetSite{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(DiscoveryEngineDataStoreTargetSiteSpec_v1alpha1_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.DataStoreRef = &krm.DiscoveryEngineDataStoreRef{
		External: fmt.Sprintf("projects/%s/locations/%s/collections/%s/dataStores/%s", a.id.Project, a.id.Location, a.id.Collection, a.id.DataStore),
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.TargetSite)
	u.SetGroupVersionKind(krm.DiscoveryEngineDataStoreTargetSiteGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *TargetSiteAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting TargetSite", "name", a.id)

	req := &discoveryenginepb.DeleteTargetSiteRequest{
		Name: a.id.String(),
	}
	op, err := a.gcpClient.DeleteTargetSite(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent TargetSite, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting TargetSite %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted TargetSite", "name", a.id)
	err = op.Wait(ctx)
	if err != nil {
		if direct.IsNotFound(err) || strings.Contains(err.Error(), "missing \"value\" field") || strings.Contains(err.Error(), "unsupported result type <nil>") {
			return true, nil
		}
		return false, fmt.Errorf("waiting delete TargetSite %s: %w", a.id, err)
	}
	return true, nil
}
