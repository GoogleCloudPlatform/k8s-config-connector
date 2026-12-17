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
// krm.kind: DialogflowCXGenerativeSetting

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
	registry.RegisterModel(krm.DialogflowCXGenerativeSettingGVK, NewGenerativeSettingsModel)
}

func NewGenerativeSettingsModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelGenerativeSettings{config: *config}, nil
}

var _ directbase.Model = &modelGenerativeSettings{}

type modelGenerativeSettings struct {
	config config.ControllerConfig
}

func (m *modelGenerativeSettings) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.DialogflowCXGenerativeSetting{}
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
	id := i.(*krm.DialogflowCXGenerativeSettingIdentity)

	// Get dialogflowcx GCP client
	gcpClient, err := m.client(ctx, id.Location)
	if err != nil {
		return nil, err
	}
	return &GenerativeSettingsAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelGenerativeSettings) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//dialogflow.googleapis.com/") {
		return nil, nil
	}
	id := &krm.DialogflowCXGenerativeSettingIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx, id.Location)
	if err != nil {
		return nil, err
	}
	return &GenerativeSettingsAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelGenerativeSettings) client(ctx context.Context, location string) (*gcp.AgentsClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	if location != "" {
		opts = append(opts, option.WithEndpoint(fmt.Sprintf("%s-dialogflow.googleapis.com", location)))
	}
	gcpClient, err := gcp.NewAgentsRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building GenerativeSettings client: %w", err)
	}
	return gcpClient, err
}

type GenerativeSettingsAdapter struct {
	id        *krm.DialogflowCXGenerativeSettingIdentity
	gcpClient *gcp.AgentsClient
	desired   *krm.DialogflowCXGenerativeSetting
	actual    *cxpb.GenerativeSettings
}

var _ directbase.Adapter = &GenerativeSettingsAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *GenerativeSettingsAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting GenerativeSettings", "name", a.id)

	req := &cxpb.GetGenerativeSettingsRequest{
		Name: a.id.String(),
	}
	if a.desired != nil && a.desired.Spec.LanguageCode != nil {
		req.LanguageCode = *a.desired.Spec.LanguageCode
	}
	generativesettingspb, err := a.gcpClient.GetGenerativeSettings(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting GenerativeSettings %q: %w", a.id, err)
	}

	a.actual = generativesettingspb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *GenerativeSettingsAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating (updating singleton) GenerativeSettings", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := DialogflowCXGenerativeSettingSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	resource.Name = a.id.String()

	req := &cxpb.UpdateGenerativeSettingsRequest{
		GenerativeSettings: resource,
	}
	_, err := a.gcpClient.UpdateGenerativeSettings(ctx, req)
	if err != nil {
		return fmt.Errorf("creating GenerativeSettings %s: %w", a.id, err)
	}
	log.V(2).Info("successfully created GenerativeSettings", "name", a.id)

	status := &krm.DialogflowCXGenerativeSettingStatus{}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *GenerativeSettingsAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating GenerativeSettings", "name", a.id)

	normalize := func(ctx context.Context, p *cxpb.GenerativeSettings) error {
		if p.GetFallbackSettings() != nil {
			var filtered []*cxpb.GenerativeSettings_FallbackSettings_PromptTemplate
			for _, pt := range p.GetFallbackSettings().GetPromptTemplates() {
				if pt.GetFrozen() {
					continue
				}
				filtered = append(filtered, pt)
			}
			p.GetFallbackSettings().PromptTemplates = filtered
		}
		return nil
	}

	resource, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		DialogflowCXGenerativeSettingSpec_FromProto,
		DialogflowCXGenerativeSettingSpec_ToProto,
		normalize,
	)
	if err != nil {
		return err
	}
	if !report.HasDiff() {
		log.V(2).Info("no field needs update", "name", a.id)
	} else {
		report.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, report)
		resource.Name = a.id.String()
		req := &cxpb.UpdateGenerativeSettingsRequest{
			UpdateMask:         updateMask,
			GenerativeSettings: resource,
		}
		_, err = a.gcpClient.UpdateGenerativeSettings(ctx, req)
		if err != nil {
			return fmt.Errorf("updating GenerativeSettings %s: %w", a.id, err)
		}
		log.V(2).Info("successfully updated GenerativeSettings", "name", a.id)
	}

	status := &krm.DialogflowCXGenerativeSettingStatus{}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *GenerativeSettingsAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.DialogflowCXGenerativeSetting{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(DialogflowCXGenerativeSettingSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.DialogflowCXGenerativeSettingGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *GenerativeSettingsAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deletion not supported for GenerativeSettings, removing finalizer without deleting GCP resource", "name", a.id)
	return true, nil
}
