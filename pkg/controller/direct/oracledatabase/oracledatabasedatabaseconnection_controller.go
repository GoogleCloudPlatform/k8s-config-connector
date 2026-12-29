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
// krm.kind: OracleDatabaseDatabaseConnection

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
	registry.RegisterModel(krm.OracleDatabaseDatabaseConnectionGVK, NewDatabaseConnectionModel)
}

func NewDatabaseConnectionModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelDatabaseConnection{config: *config}, nil
}

var _ directbase.Model = &modelDatabaseConnection{}

type modelDatabaseConnection struct {
	config config.ControllerConfig
}

func (m *modelDatabaseConnection) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.OracleDatabaseDatabaseConnection{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}
	i, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	id := i.(*krm.OracleDatabaseDatabaseConnectionIdentity)

	if err := common.NormalizeGreenfieldReferences(ctx, reader, obj, nil); err != nil {
		return nil, fmt.Errorf("normalizing references: %w", err)
	}

	// Get oracledatabase GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &DatabaseConnectionAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelDatabaseConnection) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//oracledatabase.googleapis.com/") {
		return nil, nil
	}
	id := &krm.OracleDatabaseDatabaseConnectionIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &DatabaseConnectionAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelDatabaseConnection) client(ctx context.Context) (*gcp.Client, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building DatabaseConnection client: %w", err)
	}
	return gcpClient, err
}

type DatabaseConnectionAdapter struct {
	id        *krm.OracleDatabaseDatabaseConnectionIdentity
	gcpClient *gcp.Client
	desired   *krm.OracleDatabaseDatabaseConnection
	actual    *oracledatabasepb.DatabaseConnection
}

var _ directbase.Adapter = &DatabaseConnectionAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *DatabaseConnectionAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting DatabaseConnection", "name", a.id)

	req := &oracledatabasepb.GetDatabaseConnectionRequest{
		Name: a.id.String(),
	}
	databaseconnectionpb, err := a.gcpClient.GetDatabaseConnection(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting DatabaseConnection %q: %w", a.id, err)
	}

	a.actual = databaseconnectionpb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *DatabaseConnectionAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating DatabaseConnection", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := OracleDatabaseDatabaseConnectionSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	req := &oracledatabasepb.CreateDatabaseConnectionRequest{
		Parent:               a.id.ParentString(),
		DatabaseConnectionId: a.id.DatabaseConnection,
		DatabaseConnection:   resource,
	}
	op, err := a.gcpClient.CreateDatabaseConnection(ctx, req)
	if err != nil {
		return fmt.Errorf("creating DatabaseConnection %s: %w", a.id, err)
	}
	created, err := op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("DatabaseConnection %s waiting creation: %w", a.id, err)
	}
	log.V(2).Info("successfully created DatabaseConnection", "name", a.id)

	status := &krm.OracleDatabaseDatabaseConnectionStatus{}
	status.ObservedState = OracleDatabaseDatabaseConnectionObservedState_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *DatabaseConnectionAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating DatabaseConnection", "name", a.id)

	diffRes, err := common.CompareSpecifiedSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		OracleDatabaseDatabaseConnectionSpec_FromProto,
		OracleDatabaseDatabaseConnectionSpec_ToProto,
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
		req := &oracledatabasepb.UpdateDatabaseConnectionRequest{
			UpdateMask:         diffRes.FieldMask,
			DatabaseConnection: diffRes.MergedDesired,
		}
		op, err := a.gcpClient.UpdateDatabaseConnection(ctx, req)
		if err != nil {
			return fmt.Errorf("updating DatabaseConnection %s: %w", a.id, err)
		}
		updated, err = op.Wait(ctx)
		if err != nil {
			return fmt.Errorf("DatabaseConnection %s waiting update: %w", a.id, err)
		}
		log.V(2).Info("successfully updated DatabaseConnection", "name", a.id)
	}

	status := &krm.OracleDatabaseDatabaseConnectionStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = OracleDatabaseDatabaseConnectionObservedState_FromProto(mapCtx, updated)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *DatabaseConnectionAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.OracleDatabaseDatabaseConnection{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(OracleDatabaseDatabaseConnectionSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.OracleDatabaseDatabaseConnectionGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *DatabaseConnectionAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting DatabaseConnection", "name", a.id)

	req := &oracledatabasepb.DeleteDatabaseConnectionRequest{
		Name: a.id.String(),
	}
	op, err := a.gcpClient.DeleteDatabaseConnection(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent DatabaseConnection, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting DatabaseConnection %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted DatabaseConnection", "name", a.id)
	err = op.Wait(ctx)
	if err != nil {
		if direct.IsNotFound(err) || strings.Contains(err.Error(), "missing \"value\" field") {
			return true, nil
		}
		return false, fmt.Errorf("waiting delete DatabaseConnection %s: %w", a.id, err)
	}
	return true, nil
}
