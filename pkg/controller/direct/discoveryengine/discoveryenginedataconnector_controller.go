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
// krm.kind: DiscoveryEngineDataConnector

package discoveryengine

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/parent"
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
	registry.RegisterModel(krm.DiscoveryEngineDataConnectorGVK, NewDataConnectorModel)
}

func NewDataConnectorModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelDataConnector{config: *config}, nil
}

var _ directbase.Model = &modelDataConnector{}

type modelDataConnector struct {
	config config.ControllerConfig
}

func (m *modelDataConnector) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.DiscoveryEngineDataConnector{}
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
	id := i.(*krm.DiscoveryEngineDataConnectorIdentity)

	// Get discoveryengine GCP client
	gcpClient, err := m.client(ctx, id.Location)
	if err != nil {
		return nil, err
	}
	collectionClient, err := m.collectionClient(ctx, id.Location)
	if err != nil {
		return nil, err
	}
	return &DataConnectorAdapter{
		id:               id,
		gcpClient:        gcpClient,
		collectionClient: collectionClient,
		desired:          obj,
	}, nil
}

func (m *modelDataConnector) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//discoveryengine.googleapis.com/") {
		return nil, nil
	}
	id := &krm.DiscoveryEngineDataConnectorIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx, id.Location)
	if err != nil {
		return nil, err
	}
	collectionClient, err := m.collectionClient(ctx, id.Location)
	if err != nil {
		return nil, err
	}
	return &DataConnectorAdapter{
		id:               id,
		gcpClient:        gcpClient,
		collectionClient: collectionClient,
	}, nil
}

func (m *modelDataConnector) client(ctx context.Context, location string) (*gcp.DataConnectorClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	if location != "" && location != "global" {
		opts = append(opts, option.WithEndpoint(fmt.Sprintf("https://discoveryengine.%s.rep.googleapis.com", location)))
	}
	gcpClient, err := gcp.NewDataConnectorRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building DataConnector client: %w", err)
	}
	return gcpClient, err
}

func (m *modelDataConnector) collectionClient(ctx context.Context, location string) (*gcp.CollectionClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	if location != "" && location != "global" {
		opts = append(opts, option.WithEndpoint(fmt.Sprintf("https://discoveryengine.%s.rep.googleapis.com", location)))
	}
	collectionClient, err := gcp.NewCollectionRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building Collection client: %w", err)
	}
	return collectionClient, err
}

type DataConnectorAdapter struct {
	id               *krm.DiscoveryEngineDataConnectorIdentity
	gcpClient        *gcp.DataConnectorClient
	collectionClient *gcp.CollectionClient
	desired          *krm.DiscoveryEngineDataConnector
	actual           *discoveryenginepb.DataConnector
}

var _ directbase.Adapter = &DataConnectorAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *DataConnectorAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting DataConnector", "name", a.id)

	req := &discoveryenginepb.GetDataConnectorRequest{
		Name: a.id.String(),
	}
	dataconnectorpb, err := a.gcpClient.GetDataConnector(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting DataConnector %q: %w", a.id, err)
	}

	a.actual = dataconnectorpb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *DataConnectorAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating DataConnector via SetUpDataConnector", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	req := DiscoveryEngineDataConnectorSetUpRequest_v1alpha1_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	req.Parent = fmt.Sprintf("projects/%s/locations/%s", a.id.Project, a.id.Location)
	if req.CollectionId == "" {
		req.CollectionId = a.id.Collection
	}

	op, err := a.gcpClient.SetUpDataConnector(ctx, req)
	if err != nil {
		return fmt.Errorf("creating DataConnector %s: %w", a.id, err)
	}
	_, err = op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("waiting for DataConnector %s creation: %w", a.id, err)
	}
	log.V(2).Info("successfully created DataConnector", "name", a.id)

	// Wait for DataConnector to leave CREATING state before completing Create,
	// because SetUpDataConnector can return a completed operation while background
	// initialization is still in progress, and subsequent updates would be rejected
	// with FAILED_PRECONDITION (is in INITIALIZING state).
	created, err := a.waitForDataConnectorReady(ctx)
	if err != nil {
		return fmt.Errorf("waiting for DataConnector %s to be ready: %w", a.id, err)
	}

	return a.setStatus(ctx, createOp, created)
}

func (a *DataConnectorAdapter) waitForDataConnectorReady(ctx context.Context) (*discoveryenginepb.DataConnector, error) {
	log := klog.FromContext(ctx)
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	timeout := time.After(2 * time.Minute)
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timeout:
			return nil, fmt.Errorf("timed out waiting for DataConnector %s to leave CREATING state", a.id)
		case <-ticker.C:
			latest, err := a.gcpClient.GetDataConnector(ctx, &discoveryenginepb.GetDataConnectorRequest{
				Name: a.id.String(),
			})
			if err != nil {
				log.V(2).Info("error polling DataConnector state", "name", a.id, "err", err)
				continue
			}
			if latest.GetState() != discoveryenginepb.DataConnector_CREATING && latest.GetActionState() != discoveryenginepb.DataConnector_CREATING {
				log.V(2).Info("DataConnector left CREATING state", "name", a.id, "state", latest.GetState())
				return latest, nil
			}
		}
	}
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *DataConnectorAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating DataConnector", "name", a.id)

	if a.actual.GetState() == discoveryenginepb.DataConnector_CREATING || a.actual.GetActionState() == discoveryenginepb.DataConnector_CREATING {
		latest, err := a.waitForDataConnectorReady(ctx)
		if err != nil {
			return fmt.Errorf("waiting for DataConnector %s to be ready before update: %w", a.id, err)
		}
		a.actual = latest
	}

	normalize := func(ctx context.Context, p *discoveryenginepb.DataConnector) error {
		// GCP sanitizes write-only credentials from params on GET requests.
		// If actual.Params has fields, remove desired keys that were omitted in actual to avoid false diffs.
		if a.actual != nil && a.actual.GetParams() != nil && p.GetParams() != nil {
			for k := range p.GetParams().GetFields() {
				if _, ok := a.actual.GetParams().GetFields()[k]; !ok {
					delete(p.GetParams().GetFields(), k)
				}
			}
		}
		return nil
	}

	resource, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		DiscoveryEngineDataConnectorSpec_v1alpha1_FromProto,
		DiscoveryEngineDataConnectorSpec_v1alpha1_ToProto,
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
		req := &discoveryenginepb.UpdateDataConnectorRequest{
			UpdateMask:    updateMask,
			DataConnector: resource,
		}
		updated, err = a.gcpClient.UpdateDataConnector(ctx, req)
		if err != nil {
			return fmt.Errorf("updating DataConnector %s: %w", a.id, err)
		}
		log.V(2).Info("successfully updated DataConnector", "name", a.id)
	}

	return a.setStatus(ctx, updateOp, updated)
}

func (a *DataConnectorAdapter) setStatus(ctx context.Context, op directbase.Operation, actual *discoveryenginepb.DataConnector) error {
	status := &krm.DiscoveryEngineDataConnectorStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = DiscoveryEngineDataConnectorObservedState_v1alpha1_FromProto(mapCtx, actual)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return op.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *DataConnectorAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.DiscoveryEngineDataConnector{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(DiscoveryEngineDataConnectorSpec_v1alpha1_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.ProjectAndLocationRef = &parent.ProjectAndLocationRef{
		ProjectRef: &refsv1beta1.ProjectRef{External: a.id.Project},
		Location:   a.id.Location,
	}
	obj.Spec.CollectionID = direct.LazyPtr(a.id.Collection)
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.Collection)
	u.SetGroupVersionKind(krm.DiscoveryEngineDataConnectorGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *DataConnectorAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	collectionName := fmt.Sprintf("projects/%s/locations/%s/collections/%s", a.id.Project, a.id.Location, a.id.Collection)
	log.V(2).Info("deleting collection to delete DataConnector", "name", collectionName)

	req := &discoveryenginepb.DeleteCollectionRequest{
		Name: collectionName,
	}
	op, err := a.collectionClient.DeleteCollection(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return true, nil
		}
		return false, fmt.Errorf("deleting collection %s for DataConnector: %w", collectionName, err)
	}
	if err := op.Wait(ctx); err != nil {
		if direct.IsNotFound(err) {
			return true, nil
		}
		if err.Error() != "unsupported result type <nil>: <nil>" {
			return false, fmt.Errorf("waiting for collection deletion %s: %w", collectionName, err)
		}
	}
	log.V(2).Info("successfully deleted collection for DataConnector", "name", collectionName)
	return true, nil
}
