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
// krm.kind: OracleDatabaseODBDNSZone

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
	registry.RegisterModel(krm.OracleDatabaseODBDNSZoneGVK, NewOdbDnsZoneModel)
}

func NewOdbDnsZoneModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelOdbDnsZone{config: *config}, nil
}

var _ directbase.Model = &modelOdbDnsZone{}

type modelOdbDnsZone struct {
	config config.ControllerConfig
}

func (m *modelOdbDnsZone) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.OracleDatabaseODBDNSZone{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}
	i, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	id := i.(*krm.OracleDatabaseODBDNSZoneIdentity)

	if err := common.NormalizeGreenfieldReferences(ctx, reader, obj, nil); err != nil {
		return nil, fmt.Errorf("normalizing references: %w", err)
	}

	// Get oracledatabase GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &OdbDnsZoneAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelOdbDnsZone) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//oracledatabase.googleapis.com/") {
		return nil, nil
	}
	id := &krm.OracleDatabaseODBDNSZoneIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &OdbDnsZoneAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelOdbDnsZone) client(ctx context.Context) (*gcp.Client, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building OdbDnsZone client: %w", err)
	}
	return gcpClient, err
}

type OdbDnsZoneAdapter struct {
	id        *krm.OracleDatabaseODBDNSZoneIdentity
	gcpClient *gcp.Client
	desired   *krm.OracleDatabaseODBDNSZone
	actual    *oracledatabasepb.OdbDnsZone
}

var _ directbase.Adapter = &OdbDnsZoneAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *OdbDnsZoneAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting OdbDnsZone", "name", a.id)

	req := &oracledatabasepb.GetOdbDnsZoneRequest{
		Name: a.id.String(),
	}
	odbdnszonepb, err := a.gcpClient.GetOdbDnsZone(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting OdbDnsZone %q: %w", a.id, err)
	}

	a.actual = odbdnszonepb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *OdbDnsZoneAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating OdbDnsZone", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := OracleDatabaseODBDNSZoneSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	req := &oracledatabasepb.CreateOdbDnsZoneRequest{
		Parent:       a.id.ParentString(),
		OdbDnsZoneId: a.id.OdbDnsZone,
		OdbDnsZone:   resource,
	}
	op, err := a.gcpClient.CreateOdbDnsZone(ctx, req)
	if err != nil {
		return fmt.Errorf("creating OdbDnsZone %s: %w", a.id, err)
	}
	created, err := op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("OdbDnsZone %s waiting creation: %w", a.id, err)
	}
	log.V(2).Info("successfully created OdbDnsZone", "name", a.id)

	status := &krm.OracleDatabaseODBDNSZoneStatus{}
	status.ObservedState = OracleDatabaseODBDNSZoneObservedState_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *OdbDnsZoneAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating OdbDnsZone", "name", a.id)

	diffRes, err := common.CompareSpecifiedSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		OracleDatabaseODBDNSZoneSpec_FromProto,
		OracleDatabaseODBDNSZoneSpec_ToProto,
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
		req := &oracledatabasepb.UpdateOdbDnsZoneRequest{
			UpdateMask: diffRes.FieldMask,
			OdbDnsZone: diffRes.MergedDesired,
		}
		op, err := a.gcpClient.UpdateOdbDnsZone(ctx, req)
		if err != nil {
			return fmt.Errorf("updating OdbDnsZone %s: %w", a.id, err)
		}
		updated, err = op.Wait(ctx)
		if err != nil {
			return fmt.Errorf("OdbDnsZone %s waiting update: %w", a.id, err)
		}
		log.V(2).Info("successfully updated OdbDnsZone", "name", a.id)
	}

	status := &krm.OracleDatabaseODBDNSZoneStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = OracleDatabaseODBDNSZoneObservedState_FromProto(mapCtx, updated)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *OdbDnsZoneAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.OracleDatabaseODBDNSZone{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(OracleDatabaseODBDNSZoneSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.OracleDatabaseODBDNSZoneGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *OdbDnsZoneAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting OdbDnsZone", "name", a.id)

	req := &oracledatabasepb.DeleteOdbDnsZoneRequest{
		Name: a.id.String(),
	}
	op, err := a.gcpClient.DeleteOdbDnsZone(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent OdbDnsZone, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting OdbDnsZone %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted OdbDnsZone", "name", a.id)
	err = op.Wait(ctx)
	if err != nil {
		if direct.IsNotFound(err) || strings.Contains(err.Error(), "missing \"value\" field") {
			return true, nil
		}
		return false, fmt.Errorf("waiting delete OdbDnsZone %s: %w", a.id, err)
	}
	return true, nil
}
