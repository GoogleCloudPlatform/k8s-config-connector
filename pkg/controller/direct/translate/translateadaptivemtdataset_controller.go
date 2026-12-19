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
// krm.group: translate.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: TranslateAdaptiveMTDataset

package translate

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/translate/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/translate/apiv3"
	translatepb "cloud.google.com/go/translate/apiv3/translatepb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.TranslateAdaptiveMTDatasetGVK, NewAdaptiveMtDatasetModel)
}

func NewAdaptiveMtDatasetModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelAdaptiveMtDataset{config: *config}, nil
}

var _ directbase.Model = &modelAdaptiveMtDataset{}

type modelAdaptiveMtDataset struct {
	config config.ControllerConfig
}

func (m *modelAdaptiveMtDataset) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.TranslateAdaptiveMTDataset{}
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
	id := i.(*krm.TranslateAdaptiveMTDatasetIdentity)

	// Get translate GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &AdaptiveMtDatasetAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelAdaptiveMtDataset) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//translate.googleapis.com/") {
		return nil, nil
	}
	id := &krm.TranslateAdaptiveMTDatasetIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &AdaptiveMtDatasetAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelAdaptiveMtDataset) client(ctx context.Context) (*gcp.TranslationClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewTranslationRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building AdaptiveMtDataset client: %w", err)
	}
	return gcpClient, err
}

type AdaptiveMtDatasetAdapter struct {
	id        *krm.TranslateAdaptiveMTDatasetIdentity
	gcpClient *gcp.TranslationClient
	desired   *krm.TranslateAdaptiveMTDataset
	actual    *translatepb.AdaptiveMtDataset
}

var _ directbase.Adapter = &AdaptiveMtDatasetAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *AdaptiveMtDatasetAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting AdaptiveMtDataset", "name", a.id)

	req := &translatepb.GetAdaptiveMtDatasetRequest{
		Name: a.id.String(),
	}
	adaptivemtdatasetpb, err := a.gcpClient.GetAdaptiveMtDataset(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting AdaptiveMtDataset %q: %w", a.id, err)
	}

	a.actual = adaptivemtdatasetpb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *AdaptiveMtDatasetAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating AdaptiveMtDataset", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := TranslateAdaptiveMTDatasetSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	resource.Name = a.id.String()

	req := &translatepb.CreateAdaptiveMtDatasetRequest{
		Parent:            a.id.ParentString(),
		AdaptiveMtDataset: resource,
	}
	created, err := a.gcpClient.CreateAdaptiveMtDataset(ctx, req)
	if err != nil {
		return fmt.Errorf("creating AdaptiveMtDataset %s: %w", a.id, err)
	}
	log.V(2).Info("successfully created AdaptiveMtDataset", "name", a.id)

	a.actual = created

	status := &krm.TranslateAdaptiveMTDatasetStatus{}
	status.ObservedState = TranslateAdaptiveMTDatasetObservedState_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *AdaptiveMtDatasetAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating AdaptiveMtDataset", "name", a.id)

	_, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		TranslateAdaptiveMTDatasetSpec_FromProto,
		TranslateAdaptiveMTDatasetSpec_ToProto,
		nil,
	)
	if err != nil {
		return err
	}
	if report.HasDiff() {
		report.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, report)
		return fmt.Errorf("updating TranslateAdaptiveMTDataset is not supported, fields modified: %v", updateMask.Paths)
	}

	status := &krm.TranslateAdaptiveMTDatasetStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = TranslateAdaptiveMTDatasetObservedState_FromProto(mapCtx, a.actual)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *AdaptiveMtDatasetAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.TranslateAdaptiveMTDataset{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(TranslateAdaptiveMTDatasetSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.TranslateAdaptiveMTDatasetGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *AdaptiveMtDatasetAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting AdaptiveMtDataset", "name", a.id)

	req := &translatepb.DeleteAdaptiveMtDatasetRequest{
		Name: a.id.String(),
	}
	err := a.gcpClient.DeleteAdaptiveMtDataset(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent AdaptiveMtDataset, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting AdaptiveMtDataset %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted AdaptiveMtDataset", "name", a.id)
	return true, nil
}
