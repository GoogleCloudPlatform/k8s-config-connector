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
// krm.kind: OracleDatabaseCloudExadataInfrastructure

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
	registry.RegisterModel(krm.OracleDatabaseCloudExadataInfrastructureGVK, NewCloudExadataInfrastructureModel)
}

func NewCloudExadataInfrastructureModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelCloudExadataInfrastructure{config: *config}, nil
}

var _ directbase.Model = &modelCloudExadataInfrastructure{}

type modelCloudExadataInfrastructure struct {
	config config.ControllerConfig
}

func (m *modelCloudExadataInfrastructure) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.OracleDatabaseCloudExadataInfrastructure{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}
	i, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	id := i.(*krm.OracleDatabaseCloudExadataInfrastructureIdentity)

	// Get oracledatabase GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &CloudExadataInfrastructureAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelCloudExadataInfrastructure) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//oracledatabase.googleapis.com/") {
		return nil, nil
	}
	id := &krm.OracleDatabaseCloudExadataInfrastructureIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &CloudExadataInfrastructureAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelCloudExadataInfrastructure) client(ctx context.Context) (*gcp.Client, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building CloudExadataInfrastructure client: %w", err)
	}
	return gcpClient, err
}

type CloudExadataInfrastructureAdapter struct {
	id        *krm.OracleDatabaseCloudExadataInfrastructureIdentity
	gcpClient *gcp.Client
	desired   *krm.OracleDatabaseCloudExadataInfrastructure
	actual    *oracledatabasepb.CloudExadataInfrastructure
}

var _ directbase.Adapter = &CloudExadataInfrastructureAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *CloudExadataInfrastructureAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting CloudExadataInfrastructure", "name", a.id)

	req := &oracledatabasepb.GetCloudExadataInfrastructureRequest{
		Name: a.id.String(),
	}
	cloudexadatainfrastructurepb, err := a.gcpClient.GetCloudExadataInfrastructure(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting CloudExadataInfrastructure %q: %w", a.id, err)
	}

	a.actual = cloudexadatainfrastructurepb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *CloudExadataInfrastructureAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating CloudExadataInfrastructure", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := OracleDatabaseCloudExadataInfrastructureSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	req := &oracledatabasepb.CreateCloudExadataInfrastructureRequest{
		Parent:                       a.id.ParentString(),
		CloudExadataInfrastructureId: a.id.CloudExadataInfrastructure,
		CloudExadataInfrastructure:   resource,
	}
	op, err := a.gcpClient.CreateCloudExadataInfrastructure(ctx, req)
	if err != nil {
		return fmt.Errorf("creating CloudExadataInfrastructure %s: %w", a.id, err)
	}
	created, err := op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("CloudExadataInfrastructure %s waiting creation: %w", a.id, err)
	}
	log.V(2).Info("successfully created CloudExadataInfrastructure", "name", a.id)

	status := &krm.OracleDatabaseCloudExadataInfrastructureStatus{}
	status.ObservedState = OracleDatabaseCloudExadataInfrastructureObservedState_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *CloudExadataInfrastructureAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating CloudExadataInfrastructure", "name", a.id)

	diffRes, err := common.CompareSpecifiedSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		OracleDatabaseCloudExadataInfrastructureSpec_FromProto,
		OracleDatabaseCloudExadataInfrastructureSpec_ToProto,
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
		req := &oracledatabasepb.UpdateCloudExadataInfrastructureRequest{
			UpdateMask:                 diffRes.FieldMask,
			CloudExadataInfrastructure: diffRes.MergedDesired,
		}
		op, err := a.gcpClient.UpdateCloudExadataInfrastructure(ctx, req)
		if err != nil {
			return fmt.Errorf("updating CloudExadataInfrastructure %s: %w", a.id, err)
		}
		updated, err = op.Wait(ctx)
		if err != nil {
			return fmt.Errorf("CloudExadataInfrastructure %s waiting update: %w", a.id, err)
		}
		log.V(2).Info("successfully updated CloudExadataInfrastructure", "name", a.id)
	}

	status := &krm.OracleDatabaseCloudExadataInfrastructureStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = OracleDatabaseCloudExadataInfrastructureObservedState_FromProto(mapCtx, updated)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *CloudExadataInfrastructureAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.OracleDatabaseCloudExadataInfrastructure{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(OracleDatabaseCloudExadataInfrastructureSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.OracleDatabaseCloudExadataInfrastructureGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *CloudExadataInfrastructureAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting CloudExadataInfrastructure", "name", a.id)

	req := &oracledatabasepb.DeleteCloudExadataInfrastructureRequest{
		Name: a.id.String(),
	}
	op, err := a.gcpClient.DeleteCloudExadataInfrastructure(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent CloudExadataInfrastructure, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting CloudExadataInfrastructure %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted CloudExadataInfrastructure", "name", a.id)
	err = op.Wait(ctx)
	if err != nil {
		if direct.IsNotFound(err) || strings.Contains(err.Error(), "missing \"value\" field") {
			return true, nil
		}
		return false, fmt.Errorf("waiting delete CloudExadataInfrastructure %s: %w", a.id, err)
	}
	return true, nil
}
