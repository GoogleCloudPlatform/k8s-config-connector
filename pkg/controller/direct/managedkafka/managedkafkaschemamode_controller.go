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
// krm.group: managedkafka.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: ManagedKafkaSchemaMode

package managedkafka

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/managedkafka/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/managedkafka/schemaregistry/apiv1"
	schemaregistrypb "cloud.google.com/go/managedkafka/schemaregistry/apiv1/schemaregistrypb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.ManagedKafkaSchemaModeGVK, NewSchemaModeModel)
}

func NewSchemaModeModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelSchemaMode{config: *config}, nil
}

var _ directbase.Model = &modelSchemaMode{}

type modelSchemaMode struct {
	config config.ControllerConfig
}

func (m *modelSchemaMode) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.ManagedKafkaSchemaMode{}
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
	id := i.(*krm.ManagedKafkaSchemaModeIdentity)

	// Get managedkafka GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &SchemaModeAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelSchemaMode) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//managedkafka.googleapis.com/") {
		return nil, nil
	}
	id := &krm.ManagedKafkaSchemaModeIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &SchemaModeAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelSchemaMode) client(ctx context.Context) (*gcp.ManagedSchemaRegistryClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewManagedSchemaRegistryRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building SchemaMode client: %w", err)
	}
	return gcpClient, err
}

type SchemaModeAdapter struct {
	id        *krm.ManagedKafkaSchemaModeIdentity
	gcpClient *gcp.ManagedSchemaRegistryClient
	desired   *krm.ManagedKafkaSchemaMode
	actual    *schemaregistrypb.SchemaMode
}

var _ directbase.Adapter = &SchemaModeAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *SchemaModeAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting SchemaMode", "name", a.id)

	req := &schemaregistrypb.GetSchemaModeRequest{
		Name: a.id.String(),
	}
	schemamodepb, err := a.gcpClient.GetSchemaMode(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting SchemaMode %q: %w", a.id, err)
	}

	a.actual = schemamodepb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *SchemaModeAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating SchemaMode", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := ManagedKafkaSchemaModeSpec_v1alpha1_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	req := &schemaregistrypb.UpdateSchemaModeRequest{
		Name: a.id.String(),
		Mode: resource.Mode,
	}
	created, err := a.gcpClient.UpdateSchemaMode(ctx, req)
	if err != nil {
		return fmt.Errorf("creating SchemaMode %s: %w", a.id, err)
	}
	log.V(2).Info("successfully created SchemaMode", "name", a.id)

	a.actual = created
	status := &krm.ManagedKafkaSchemaModeStatus{}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *SchemaModeAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating SchemaMode", "name", a.id)

	resource, report, _, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		ManagedKafkaSchemaModeSpec_v1alpha1_FromProto,
		ManagedKafkaSchemaModeSpec_v1alpha1_ToProto,
		nil,
	)
	if err != nil {
		return err
	}
	if !report.HasDiff() {
		log.V(2).Info("no field needs update", "name", a.id)
	} else {
		report.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, report)
		req := &schemaregistrypb.UpdateSchemaModeRequest{
			Name: a.id.String(),
			Mode: resource.Mode,
		}
		updated, err := a.gcpClient.UpdateSchemaMode(ctx, req)
		if err != nil {
			return fmt.Errorf("updating SchemaMode %s: %w", a.id, err)
		}
		a.actual = updated
		log.V(2).Info("successfully updated SchemaMode", "name", a.id)
	}

	status := &krm.ManagedKafkaSchemaModeStatus{}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *SchemaModeAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.ManagedKafkaSchemaMode{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(ManagedKafkaSchemaModeSpec_v1alpha1_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.ManagedKafkaSchemaModeGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *SchemaModeAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting SchemaMode", "name", a.id)

	req := &schemaregistrypb.DeleteSchemaModeRequest{
		Name: a.id.String(),
	}
	_, err := a.gcpClient.DeleteSchemaMode(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent SchemaMode, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting SchemaMode %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted SchemaMode", "name", a.id)
	return true, nil
}
