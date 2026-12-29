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
// krm.group: oracledatabase.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: OracleDatabaseODBSubnet

package oracledatabase

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/oracledatabase/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/oracledatabase/apiv1"
	oracledatabasepb "cloud.google.com/go/oracledatabase/apiv1/oracledatabasepb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.OracleDatabaseODBSubnetGVK, NewOdbSubnetModel)
}

func NewOdbSubnetModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelOdbSubnet{config: *config}, nil
}

var _ directbase.Model = &modelOdbSubnet{}

type modelOdbSubnet struct {
	config config.ControllerConfig
}

func (m *modelOdbSubnet) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.OracleDatabaseODBSubnet{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}
	i, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	id := i.(*krm.OracleDatabaseODBSubnetIdentity)

	if err := common.NormalizeGreenfieldReferences(ctx, reader, obj, nil); err != nil {
		return nil, fmt.Errorf("normalizing references: %w", err)
	}

	// Get oracledatabase GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &OdbSubnetAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelOdbSubnet) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//oracledatabase.googleapis.com/") {
		return nil, nil
	}
	id := &krm.OracleDatabaseODBSubnetIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &OdbSubnetAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelOdbSubnet) client(ctx context.Context) (*gcp.Client, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building OdbSubnet client: %w", err)
	}
	return gcpClient, err
}

type OdbSubnetAdapter struct {
	id        *krm.OracleDatabaseODBSubnetIdentity
	gcpClient *gcp.Client
	desired   *krm.OracleDatabaseODBSubnet
	actual    *oracledatabasepb.OdbSubnet
}

var _ directbase.Adapter = &OdbSubnetAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *OdbSubnetAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting OdbSubnet", "name", a.id)

	req := &oracledatabasepb.GetOdbSubnetRequest{
		Name: a.id.String(),
	}
	odbsubnetpb, err := a.gcpClient.GetOdbSubnet(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting OdbSubnet %q: %w", a.id, err)
	}

	a.actual = odbsubnetpb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *OdbSubnetAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating OdbSubnet", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := OracleDatabaseODBSubnetSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	req := &oracledatabasepb.CreateOdbSubnetRequest{
		Parent:      a.id.ParentString(),
		OdbSubnetId: a.id.OdbSubnet,
		OdbSubnet:   resource,
	}
	op, err := a.gcpClient.CreateOdbSubnet(ctx, req)
	if err != nil {
		return fmt.Errorf("creating OdbSubnet %s: %w", a.id, err)
	}
	created, err := op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("OdbSubnet %s waiting creation: %w", a.id, err)
	}
	log.V(2).Info("successfully created OdbSubnet", "name", a.id)

	status := &krm.OracleDatabaseODBSubnetStatus{}
	status.ObservedState = OracleDatabaseODBSubnetObservedState_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *OdbSubnetAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating OdbSubnet", "name", a.id)

	diffRes, err := common.CompareSpecifiedSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		OracleDatabaseODBSubnetSpec_FromProto,
		OracleDatabaseODBSubnetSpec_ToProto,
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
		req := &oracledatabasepb.UpdateOdbSubnetRequest{
			UpdateMask: diffRes.FieldMask,
			OdbSubnet:  diffRes.MergedDesired,
		}
		op, err := a.gcpClient.UpdateOdbSubnet(ctx, req)
		if err != nil {
			return fmt.Errorf("updating OdbSubnet %s: %w", a.id, err)
		}
		updated, err = op.Wait(ctx)
		if err != nil {
			return fmt.Errorf("OdbSubnet %s waiting update: %w", a.id, err)
		}
		log.V(2).Info("successfully updated OdbSubnet", "name", a.id)
	}

	status := &krm.OracleDatabaseODBSubnetStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = OracleDatabaseODBSubnetObservedState_FromProto(mapCtx, updated)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *OdbSubnetAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.OracleDatabaseODBSubnet{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(OracleDatabaseODBSubnetSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.OracleDatabaseODBSubnetGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *OdbSubnetAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting OdbSubnet", "name", a.id)

	req := &oracledatabasepb.DeleteOdbSubnetRequest{
		Name: a.id.String(),
	}
	op, err := a.gcpClient.DeleteOdbSubnet(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent OdbSubnet, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting OdbSubnet %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted OdbSubnet", "name", a.id)
	err = op.Wait(ctx)
	if err != nil {
		if direct.IsNotFound(err) || strings.Contains(err.Error(), "missing \"value\" field") {
			return true, nil
		}
		return false, fmt.Errorf("waiting delete OdbSubnet %s: %w", a.id, err)
	}
	return true, nil
}
