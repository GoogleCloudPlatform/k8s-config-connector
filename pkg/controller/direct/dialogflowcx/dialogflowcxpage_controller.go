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
// krm.kind: DialogflowCXPage

package dialogflowcx

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/dialogflowcx/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/dialogflow/cx/apiv3"
	cxpb "cloud.google.com/go/dialogflow/cx/apiv3/cxpb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.DialogflowCXPageGVK, NewPageModel)
}

func NewPageModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelPage{config: *config}, nil
}

var _ directbase.Model = &modelPage{}

type modelPage struct {
	config config.ControllerConfig
}

func (m *modelPage) client(ctx context.Context, location string) (*gcp.PagesClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	if location != "" {
		opts = append(opts, option.WithEndpoint(fmt.Sprintf("%s-dialogflow.googleapis.com", location)))
	}
	gcpClient, err := gcp.NewPagesRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building Page client: %w", err)
	}
	return gcpClient, nil
}

func (m *modelPage) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.DialogflowCXPage{}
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
	id := i.(*krm.DialogflowCXPageIdentity)

	gcpClient, err := m.client(ctx, id.Location)
	if err != nil {
		return nil, err
	}
	return &PageAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelPage) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//dialogflow.googleapis.com/") {
		return nil, nil
	}
	id := &krm.DialogflowCXPageIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx, id.Location)
	if err != nil {
		return nil, err
	}
	return &PageAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}

type PageAdapter struct {
	id        *krm.DialogflowCXPageIdentity
	gcpClient *gcp.PagesClient
	desired   *krm.DialogflowCXPage
	actual    *cxpb.Page
}

var _ directbase.Adapter = &PageAdapter{}

func (a *PageAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	if !a.id.HasIdentitySpecified() {
		return false, nil
	}

	log.V(2).Info("getting DialogflowCXPage", "name", a.id)

	req := &cxpb.GetPageRequest{
		Name: a.id.String(),
	}
	if a.desired != nil {
		req.LanguageCode = direct.ValueOf(a.desired.Spec.LanguageCode)
	}
	pagepb, err := a.gcpClient.GetPage(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting DialogflowCXPage %q: %w", a.id, err)
	}

	a.actual = pagepb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and updates the Config Connector object `status` based on the GCP response.
func (a *PageAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating DialogflowCXPage", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := DialogflowCXPageSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	resource.Name = ""

	req := &cxpb.CreatePageRequest{
		Parent:       a.id.ParentString(),
		Page:         resource,
		LanguageCode: direct.ValueOf(desired.Spec.LanguageCode),
	}
	created, err := a.gcpClient.CreatePage(ctx, req)
	if err != nil {
		return fmt.Errorf("creating DialogflowCXPage %s: %w", a.id, err)
	}
	log.V(2).Info("successfully created DialogflowCXPage", "name", created.GetName())

	parsedID := &krm.DialogflowCXPageIdentity{}
	if err := parsedID.FromExternal(created.GetName()); err != nil {
		return err
	}
	resourceID := parsedID.Page
	if a.desired.Spec.ResourceID == nil || *a.desired.Spec.ResourceID == "" {
		if err := createOp.SetSpecResourceID(ctx, resourceID); err != nil {
			return err
		}
	}
	a.id.Page = resourceID
	a.actual = created

	return a.updateStatus(ctx, createOp, created)
}

// Update updates the resource in GCP based on `spec` and updates the Config Connector object `status` based on the GCP response.
func (a *PageAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating DialogflowCXPage", "name", a.id)

	diffs, updateMask, err := common.CompareBrownfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		DialogflowCXPageSpec_FromProto,
		DialogflowCXPageSpec_ToProto,
		nil,
	)
	if err != nil {
		return err
	}
	if !diffs.HasDiff() {
		log.V(2).Info("no diff detected for DialogflowCXPage", "name", a.id)
		return a.updateStatus(ctx, updateOp, a.actual)
	}

	diffs.Object = updateOp.GetUnstructured()
	structuredreporting.ReportDiff(ctx, diffs)

	mapCtx := &direct.MapContext{}
	desired := a.desired.DeepCopy()
	resource := DialogflowCXPageSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	resource.Name = a.id.String()

	req := &cxpb.UpdatePageRequest{
		UpdateMask:   updateMask,
		Page:         resource,
		LanguageCode: direct.ValueOf(a.desired.Spec.LanguageCode),
	}
	updated, err := a.gcpClient.UpdatePage(ctx, req)
	if err != nil {
		return fmt.Errorf("updating DialogflowCXPage %s: %w", a.id, err)
	}
	log.V(2).Info("successfully updated DialogflowCXPage", "name", a.id)

	a.actual = updated
	return a.updateStatus(ctx, updateOp, updated)
}

func (a *PageAdapter) updateStatus(ctx context.Context, op directbase.Operation, latest *cxpb.Page) error {
	status := &krm.DialogflowCXPageStatus{}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	status.Name = direct.LazyPtr(a.id.Page)
	return op.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *PageAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.DialogflowCXPage{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(DialogflowCXPageSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	parent := a.id.ParentString()
	obj.Spec.Parent = &parent
	if a.id.Page != "" {
		obj.Spec.ResourceID = &a.id.Page
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.Page)
	u.SetGroupVersionKind(krm.DialogflowCXPageGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *PageAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	if !a.id.HasIdentitySpecified() {
		return true, nil
	}

	fqn := a.id.String()
	log.V(2).Info("deleting DialogflowCXPage", "name", fqn)

	req := &cxpb.DeletePageRequest{
		Name: fqn,
	}
	err := a.gcpClient.DeletePage(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent DialogflowCXPage, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting DialogflowCXPage %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted DialogflowCXPage", "name", a.id)
	return true, nil
}
