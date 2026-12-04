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

	gcp "cloud.google.com/go/discoveryengine/apiv1"
	discoveryenginepb "cloud.google.com/go/discoveryengine/apiv1/discoveryenginepb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/discoveryengine/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"google.golang.org/api/option"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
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

	dcClient, ccClient, err := m.clients(ctx, id.Location)
	if err != nil {
		return nil, err
	}
	return &DataConnectorAdapter{
		id:                  id,
		dataConnectorClient: dcClient,
		collectionClient:    ccClient,
		desired:             obj,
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
	dcClient, ccClient, err := m.clients(ctx, id.Location)
	if err != nil {
		return nil, err
	}
	return &DataConnectorAdapter{
		id:                  id,
		dataConnectorClient: dcClient,
		collectionClient:    ccClient,
	}, nil
}

func (m *modelDataConnector) clients(ctx context.Context, location string) (*gcp.DataConnectorClient, *gcp.CollectionClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, nil, err
	}
	if location != "" && location != "global" {
		opts = append(opts, option.WithEndpoint(fmt.Sprintf("https://discoveryengine.%s.rep.googleapis.com", location)))
	}
	dcClient, err := gcp.NewDataConnectorRESTClient(ctx, opts...)
	if err != nil {
		return nil, nil, fmt.Errorf("building DataConnector client: %w", err)
	}
	ccClient, err := gcp.NewCollectionRESTClient(ctx, opts...)
	if err != nil {
		return nil, nil, fmt.Errorf("building Collection client: %w", err)
	}
	return dcClient, ccClient, nil
}

type DataConnectorAdapter struct {
	id                  *krm.DiscoveryEngineDataConnectorIdentity
	dataConnectorClient *gcp.DataConnectorClient
	collectionClient    *gcp.CollectionClient
	desired             *krm.DiscoveryEngineDataConnector
	actual              *discoveryenginepb.DataConnector
}

var _ directbase.Adapter = &DataConnectorAdapter{}

func (a *DataConnectorAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting DataConnector", "name", a.id)

	req := &discoveryenginepb.GetDataConnectorRequest{
		Name: a.id.String(),
	}
	actual, err := a.dataConnectorClient.GetDataConnector(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting DataConnector %s: %w", a.id, err)
	}

	a.actual = actual
	return true, nil
}

func (a *DataConnectorAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating DataConnector", "name", a.id)

	if a.desired.Spec.DataConnector == nil {
		return fmt.Errorf("spec.dataConnector is required")
	}

	mapCtx := &direct.MapContext{}
	dc := DataConnectorSpec_ToProto(mapCtx, a.desired.Spec.DataConnector)
	if err := mapCtx.Err(); err != nil {
		return err
	}

	req := &discoveryenginepb.SetUpDataConnectorRequest{
		Parent:                a.id.LocationParentString(),
		CollectionId:          a.id.Collection,
		CollectionDisplayName: direct.ValueOf(a.desired.Spec.CollectionDisplayName),
		DataConnector:         dc,
	}

	op, err := a.dataConnectorClient.SetUpDataConnector(ctx, req)
	if err != nil {
		return fmt.Errorf("setting up DataConnector %s: %w", a.id, err)
	}

	if _, err := op.Wait(ctx); err != nil {
		if !strings.Contains(err.Error(), "unable to resolve") && !strings.Contains(err.Error(), "v1main") {
			return fmt.Errorf("waiting for SetUpDataConnector %s: %w", a.id, err)
		}
	}

	actual, err := a.dataConnectorClient.GetDataConnector(ctx, &discoveryenginepb.GetDataConnectorRequest{
		Name: a.id.String(),
	})
	if err != nil {
		return fmt.Errorf("fetching DataConnector after SetUpDataConnector: %w", err)
	}

	log.V(2).Info("successfully created DataConnector", "name", a.id)
	return a.setStatus(ctx, createOp, actual)
}

func (a *DataConnectorAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating DataConnector", "name", a.id)

	if a.desired.Spec.DataConnector == nil {
		return fmt.Errorf("spec.dataConnector is required")
	}

	mapCtx := &direct.MapContext{}
	desiredProto := DataConnectorSpec_ToProto(mapCtx, a.desired.Spec.DataConnector)
	if err := mapCtx.Err(); err != nil {
		return err
	}
	desiredProto.Name = a.id.String()

	paths := []string{}
	if desiredProto.GetRefreshInterval().GetSeconds() != a.actual.GetRefreshInterval().GetSeconds() {
		paths = append(paths, "refresh_interval")
	}
	if desiredProto.GetJsonParams() != a.actual.GetJsonParams() {
		paths = append(paths, "json_params")
	}
	if desiredProto.GetParams() != nil && !proto.Equal(desiredProto.GetParams(), a.actual.GetParams()) {
		paths = append(paths, "params")
	}
	if len(desiredProto.GetRemoveParamKeys()) > 0 {
		paths = append(paths, "remove_param_keys")
	}

	actual := a.actual
	if len(paths) > 0 {
		req := &discoveryenginepb.UpdateDataConnectorRequest{
			DataConnector: desiredProto,
			UpdateMask:    &fieldmaskpb.FieldMask{Paths: paths},
		}
		updated, err := a.dataConnectorClient.UpdateDataConnector(ctx, req)
		if err != nil {
			return fmt.Errorf("updating DataConnector %s: %w", a.id, err)
		}
		actual = updated
		log.V(2).Info("successfully updated DataConnector", "name", a.id)
	} else {
		log.V(2).Info("no field needs update", "name", a.id)
	}

	return a.setStatus(ctx, updateOp, actual)
}

func (a *DataConnectorAdapter) setStatus(ctx context.Context, op directbase.Operation, actual *discoveryenginepb.DataConnector) error {
	status := &krm.DiscoveryEngineDataConnectorStatus{}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	mapCtx := &direct.MapContext{}
	status.ObservedState = DiscoveryEngineDataConnectorObservedState_FromProto(mapCtx, actual)
	if err := mapCtx.Err(); err != nil {
		return err
	}
	return op.UpdateStatus(ctx, status, nil)
}

func (a *DataConnectorAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	return nil, nil
}

func (a *DataConnectorAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting Collection for DataConnector", "name", a.id.ParentString())

	req := &discoveryenginepb.DeleteCollectionRequest{
		Name: a.id.ParentString(),
	}
	op, err := a.collectionClient.DeleteCollection(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return true, nil
		}
		return false, fmt.Errorf("deleting collection %s: %w", a.id.ParentString(), err)
	}

	if err := op.Wait(ctx); err != nil {
		if direct.IsNotFound(err) || strings.Contains(err.Error(), "unsupported result type") {
			return true, nil
		}
		return false, fmt.Errorf("waiting for collection deletion %s: %w", a.id.ParentString(), err)
	}

	log.V(2).Info("successfully deleted Collection for DataConnector", "name", a.id.ParentString())
	return true, nil
}
