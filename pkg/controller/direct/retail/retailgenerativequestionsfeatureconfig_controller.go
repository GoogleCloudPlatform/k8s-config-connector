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
// krm.group: retail.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: RetailGenerativeQuestionsFeatureConfig

package retail

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/retail/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/retail/apiv2"
	retailpb "cloud.google.com/go/retail/apiv2/retailpb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.RetailGenerativeQuestionsFeatureConfigGVK, NewGenerativeQuestionsFeatureConfigModel)
}

func NewGenerativeQuestionsFeatureConfigModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelGenerativeQuestionsFeatureConfig{config: *config}, nil
}

var _ directbase.Model = &modelGenerativeQuestionsFeatureConfig{}

type modelGenerativeQuestionsFeatureConfig struct {
	config config.ControllerConfig
}

func (m *modelGenerativeQuestionsFeatureConfig) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.RetailGenerativeQuestionsFeatureConfig{}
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
	id := i.(*krm.RetailGenerativeQuestionsFeatureConfigIdentity)

	// Get retail GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &GenerativeQuestionsFeatureConfigAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelGenerativeQuestionsFeatureConfig) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//retail.googleapis.com/") {
		return nil, nil
	}
	id := &krm.RetailGenerativeQuestionsFeatureConfigIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &GenerativeQuestionsFeatureConfigAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelGenerativeQuestionsFeatureConfig) client(ctx context.Context) (*gcp.GenerativeQuestionClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewGenerativeQuestionRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building GenerativeQuestionsFeatureConfig client: %w", err)
	}
	return gcpClient, err
}

type GenerativeQuestionsFeatureConfigAdapter struct {
	id        *krm.RetailGenerativeQuestionsFeatureConfigIdentity
	gcpClient *gcp.GenerativeQuestionClient
	desired   *krm.RetailGenerativeQuestionsFeatureConfig
	actual    *retailpb.GenerativeQuestionsFeatureConfig
}

var _ directbase.Adapter = &GenerativeQuestionsFeatureConfigAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *GenerativeQuestionsFeatureConfigAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting GenerativeQuestionsFeatureConfig", "name", a.id)

	req := &retailpb.GetGenerativeQuestionsFeatureConfigRequest{
		Catalog: a.id.ParentString(),
	}
	generativequestionsfeatureconfigpb, err := a.gcpClient.GetGenerativeQuestionsFeatureConfig(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting GenerativeQuestionsFeatureConfig %q: %w", a.id, err)
	}

	a.actual = generativequestionsfeatureconfigpb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *GenerativeQuestionsFeatureConfigAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating (updating singleton) GenerativeQuestionsFeatureConfig", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := RetailGenerativeQuestionsFeatureConfigSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	resource.Catalog = a.id.ParentString()

	req := &retailpb.UpdateGenerativeQuestionsFeatureConfigRequest{
		GenerativeQuestionsFeatureConfig: resource,
	}
	_, err := a.gcpClient.UpdateGenerativeQuestionsFeatureConfig(ctx, req)
	if err != nil {
		return fmt.Errorf("creating GenerativeQuestionsFeatureConfig %s: %w", a.id, err)
	}
	log.V(2).Info("successfully created GenerativeQuestionsFeatureConfig", "name", a.id)

	status := &krm.RetailGenerativeQuestionsFeatureConfigStatus{}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *GenerativeQuestionsFeatureConfigAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating GenerativeQuestionsFeatureConfig", "name", a.id)

	resource, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		RetailGenerativeQuestionsFeatureConfigSpec_FromProto,
		RetailGenerativeQuestionsFeatureConfigSpec_ToProto,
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
		resource.Catalog = a.id.ParentString()
		req := &retailpb.UpdateGenerativeQuestionsFeatureConfigRequest{
			UpdateMask:                       updateMask,
			GenerativeQuestionsFeatureConfig: resource,
		}
		_, err = a.gcpClient.UpdateGenerativeQuestionsFeatureConfig(ctx, req)
		if err != nil {
			return fmt.Errorf("updating GenerativeQuestionsFeatureConfig %s: %w", a.id, err)
		}
		log.V(2).Info("successfully updated GenerativeQuestionsFeatureConfig", "name", a.id)
	}

	status := &krm.RetailGenerativeQuestionsFeatureConfigStatus{}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *GenerativeQuestionsFeatureConfigAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.RetailGenerativeQuestionsFeatureConfig{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(RetailGenerativeQuestionsFeatureConfigSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.RetailGenerativeQuestionsFeatureConfigGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *GenerativeQuestionsFeatureConfigAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deletion not supported for GenerativeQuestionsFeatureConfig, removing finalizer without deleting GCP resource", "name", a.id)
	return true, nil
}
