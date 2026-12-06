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
// krm.group: advisorynotifications.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: AdvisoryNotificationsSetting

package advisorynotifications

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/advisorynotifications/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/advisorynotifications/apiv1"
	advisorynotificationspb "cloud.google.com/go/advisorynotifications/apiv1/advisorynotificationspb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.AdvisoryNotificationsSettingGVK, NewSettingModel)
}

func NewSettingModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelSetting{config: *config}, nil
}

var _ directbase.Model = &modelSetting{}

type modelSetting struct {
	config config.ControllerConfig
}

func (m *modelSetting) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.AdvisoryNotificationsSetting{}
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
	id := i.(*krm.AdvisoryNotificationsSettingIdentity)

	if id.Project != "" && m.config.ProjectMapper != nil {
		projectNumber, err := m.config.ProjectMapper.LookupProjectNumber(ctx, id.Project)
		if err != nil {
			return nil, fmt.Errorf("mapping project ID to number: %w", err)
		}
		id.Project = strconv.FormatInt(projectNumber, 10)
	}

	// Get advisorynotifications GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &SettingAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelSetting) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//advisorynotifications.googleapis.com/") {
		return nil, nil
	}
	id := &krm.AdvisoryNotificationsSettingIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	if id.Project != "" && m.config.ProjectMapper != nil {
		projectNumber, err := m.config.ProjectMapper.LookupProjectNumber(ctx, id.Project)
		if err != nil {
			return nil, fmt.Errorf("mapping project ID to number: %w", err)
		}
		id.Project = strconv.FormatInt(projectNumber, 10)
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &SettingAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}

func (m *modelSetting) client(ctx context.Context) (*gcp.Client, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building Setting client: %w", err)
	}
	return gcpClient, err
}

type SettingAdapter struct {
	id        *krm.AdvisoryNotificationsSettingIdentity
	gcpClient *gcp.Client
	desired   *krm.AdvisoryNotificationsSetting
	actual    *advisorynotificationspb.Settings
}

var _ directbase.Adapter = &SettingAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *SettingAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting Setting", "name", a.id)

	req := &advisorynotificationspb.GetSettingsRequest{
		Name: a.id.String(),
	}
	settingspb, err := a.gcpClient.GetSettings(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting Setting %q: %w", a.id, err)
	}

	a.actual = settingspb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *SettingAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating (updating singleton) Setting", "name", a.id)
	mapCtx := &direct.MapContext{}

	if a.actual == nil {
		if actual, err := a.gcpClient.GetSettings(ctx, &advisorynotificationspb.GetSettingsRequest{Name: a.id.String()}); err == nil {
			a.actual = actual
		}
	}

	desired := a.desired.DeepCopy()
	if a.actual != nil && a.actual.NotificationSettings != nil {
		if desired.Spec.NotificationSettings == nil {
			desired.Spec.NotificationSettings = make(map[string]krm.NotificationSettings)
		}
		for k, v := range a.actual.NotificationSettings {
			if _, exists := desired.Spec.NotificationSettings[k]; !exists && v != nil {
				desired.Spec.NotificationSettings[k] = *NotificationSettings_FromProto(mapCtx, v)
			}
		}
	}

	resource := AdvisoryNotificationsSettingSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	resource.Name = a.id.String()
	if a.actual != nil {
		resource.Etag = a.actual.GetEtag()
	}

	req := &advisorynotificationspb.UpdateSettingsRequest{
		Settings: resource,
	}
	created, err := a.gcpClient.UpdateSettings(ctx, req)
	if err != nil {
		return fmt.Errorf("creating Setting %s: %w", a.id, err)
	}
	log.V(2).Info("successfully created Setting", "name", a.id)

	status := &krm.AdvisoryNotificationsSettingStatus{}
	status.ObservedState = AdvisoryNotificationsSettingObservedState_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *SettingAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating Setting", "name", a.id)

	desiredSpec := a.desired.Spec.DeepCopy()
	if a.actual != nil && a.actual.NotificationSettings != nil {
		if desiredSpec.NotificationSettings == nil {
			desiredSpec.NotificationSettings = make(map[string]krm.NotificationSettings)
		}
		mapCtx := &direct.MapContext{}
		for k, v := range a.actual.NotificationSettings {
			if _, exists := desiredSpec.NotificationSettings[k]; !exists && v != nil {
				desiredSpec.NotificationSettings[k] = *NotificationSettings_FromProto(mapCtx, v)
			}
		}
	}

	resource, report, _, err := common.CompareGreenfieldSpec(
		ctx,
		desiredSpec,
		a.actual,
		AdvisoryNotificationsSettingSpec_FromProto,
		AdvisoryNotificationsSettingSpec_ToProto,
		nil,
	)
	if err != nil {
		return err
	}
	updated := a.actual
	if !report.HasDiff() {
		log.V(2).Info("no field needs update", "name", a.id)
	} else {
		report.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, report)
		resource.Name = a.id.String()
		resource.Etag = a.actual.GetEtag()
		req := &advisorynotificationspb.UpdateSettingsRequest{
			Settings: resource,
		}
		updated, err = a.gcpClient.UpdateSettings(ctx, req)
		if err != nil {
			return fmt.Errorf("updating Setting %s: %w", a.id, err)
		}
		log.V(2).Info("successfully updated Setting", "name", a.id)
	}

	status := &krm.AdvisoryNotificationsSettingStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = AdvisoryNotificationsSettingObservedState_FromProto(mapCtx, updated)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *SettingAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.AdvisoryNotificationsSetting{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(AdvisoryNotificationsSettingSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.AdvisoryNotificationsSettingGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *SettingAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deletion not supported for Setting, removing finalizer without deleting GCP resource", "name", a.id)
	return true, nil
}
