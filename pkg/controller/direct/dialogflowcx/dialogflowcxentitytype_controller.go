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
// krm.group: dialogflowcx.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: DialogflowCXEntityType

package dialogflowcx

import (
	"context"
	"fmt"
	"strings"

	gcp "cloud.google.com/go/dialogflow/cx/apiv3"
	cxpb "cloud.google.com/go/dialogflow/cx/apiv3/cxpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/dialogflowcx/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
	"google.golang.org/api/option"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.DialogflowCXEntityTypeGVK, NewEntityTypeModel)
}

func NewEntityTypeModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelEntityType{config: *config}, nil
}

var _ directbase.Model = &modelEntityType{}

type modelEntityType struct {
	config config.ControllerConfig
}

func (m *modelEntityType) client(ctx context.Context, location string) (*gcp.EntityTypesClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	if location != "" {
		opts = append(opts, option.WithEndpoint(fmt.Sprintf("%s-dialogflow.googleapis.com", location)))
	}
	gcpClient, err := gcp.NewEntityTypesRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building EntityTypes REST client: %w", err)
	}
	return gcpClient, nil
}

func (m *modelEntityType) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.DialogflowCXEntityType{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}
	if err := common.NormalizeReferences(ctx, reader, obj, nil); err != nil {
		return nil, fmt.Errorf("normalizing references: %w", err)
	}

	i, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	id := i.(*krm.DialogflowCXEntityTypeIdentity)

	gcpClient, err := m.client(ctx, id.Location)
	if err != nil {
		return nil, err
	}
	return &EntityTypeAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelEntityType) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//dialogflow.googleapis.com/") {
		return nil, nil
	}
	id := &krm.DialogflowCXEntityTypeIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx, id.Location)
	if err != nil {
		return nil, err
	}
	return &EntityTypeAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}

type EntityTypeAdapter struct {
	id        *krm.DialogflowCXEntityTypeIdentity
	gcpClient *gcp.EntityTypesClient
	desired   *krm.DialogflowCXEntityType
	actual    *cxpb.EntityType
}

var _ directbase.Adapter = &EntityTypeAdapter{}

func (a *EntityTypeAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting EntityType", "name", a.id)
	if !a.id.HasIdentitySpecified() {
		return false, nil
	}

	req := &cxpb.GetEntityTypeRequest{
		Name: a.id.String(),
	}
	if a.desired != nil && a.desired.Spec.LanguageCode != nil {
		req.LanguageCode = *a.desired.Spec.LanguageCode
	}
	entityTypepb, err := a.gcpClient.GetEntityType(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting EntityType %q: %w", a.id, err)
	}

	a.actual = entityTypepb
	return true, nil
}

func (a *EntityTypeAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating EntityType", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := DialogflowCXEntityTypeSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	req := &cxpb.CreateEntityTypeRequest{
		Parent:     a.id.ParentString(),
		EntityType: resource,
	}
	if desired.Spec.LanguageCode != nil {
		req.LanguageCode = *desired.Spec.LanguageCode
	}
	created, err := a.gcpClient.CreateEntityType(ctx, req)
	if err != nil {
		return fmt.Errorf("creating EntityType %s: %w", a.id, err)
	}
	log.V(2).Info("successfully created EntityType", "name", created.GetName())

	parsedID := &krm.DialogflowCXEntityTypeIdentity{}
	if err := parsedID.FromExternal(created.GetName()); err != nil {
		return err
	}
	a.id.EntityType = parsedID.EntityType

	status := &krm.DialogflowCXEntityTypeStatus{}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	status.Name = direct.LazyPtr(a.id.EntityType)
	return createOp.UpdateStatus(ctx, status, nil)
}

func (a *EntityTypeAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating EntityType", "name", a.id)

	report, updateMask, err := common.CompareBrownfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		DialogflowCXEntityTypeSpec_FromProto,
		DialogflowCXEntityTypeSpec_ToProto,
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

		mapCtx := &direct.MapContext{}
		desired := a.desired.DeepCopy()
		resource := DialogflowCXEntityTypeSpec_ToProto(mapCtx, &desired.Spec)
		if mapCtx.Err() != nil {
			return mapCtx.Err()
		}
		resource.Name = a.id.String()

		req := &cxpb.UpdateEntityTypeRequest{
			UpdateMask: updateMask,
			EntityType: resource,
		}
		if a.desired.Spec.LanguageCode != nil {
			req.LanguageCode = *a.desired.Spec.LanguageCode
		}
		_, err = a.gcpClient.UpdateEntityType(ctx, req)
		if err != nil {
			return fmt.Errorf("updating EntityType %s: %w", a.id, err)
		}
		log.V(2).Info("successfully updated EntityType", "name", a.id)
	}

	status := &krm.DialogflowCXEntityTypeStatus{}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	status.Name = direct.LazyPtr(a.id.EntityType)
	return updateOp.UpdateStatus(ctx, status, nil)
}

func (a *EntityTypeAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.DialogflowCXEntityType{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(DialogflowCXEntityTypeSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.DialogflowCXEntityTypeGVK)

	return u, nil
}

func (a *EntityTypeAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting EntityType", "name", a.id)

	req := &cxpb.DeleteEntityTypeRequest{
		Name: a.id.String(),
	}
	err := a.gcpClient.DeleteEntityType(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			log.V(2).Info("skipping delete for non-existent EntityType, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting EntityType %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted EntityType", "name", a.id)
	return true, nil
}
