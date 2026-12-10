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
// krm.group: logging.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: LoggingSetting

package logging

import (
	"context"
	"fmt"
	"strings"

	billingv1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/billing/v1alpha1"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/logging/v1alpha1"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/logging/apiv2"
	loggingpb "cloud.google.com/go/logging/apiv2/loggingpb"
	"google.golang.org/api/option"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.LoggingSettingGVK, NewSettingsModel)
}

func NewSettingsModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelSettings{config: *config}, nil
}

var _ directbase.Model = &modelSettings{}

type modelSettings struct {
	config config.ControllerConfig
}

func (m *modelSettings) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.LoggingSetting{}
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
	id := i.(*krm.LoggingSettingIdentity)

	// Get logging GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &SettingsAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelSettings) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//logging.googleapis.com/") {
		return nil, nil
	}
	id := &krm.LoggingSettingIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &SettingsAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelSettings) client(ctx context.Context) (*gcp.ConfigClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewConfigRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building Settings client: %w", err)
	}
	return gcpClient, err
}

type SettingsAdapter struct {
	id        *krm.LoggingSettingIdentity
	gcpClient *gcp.ConfigClient
	desired   *krm.LoggingSetting
	actual    *loggingpb.Settings
}

var _ directbase.Adapter = &SettingsAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *SettingsAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting Settings", "name", a.id)

	req := &loggingpb.GetSettingsRequest{
		Name: a.id.ParentString(),
	}
	settingspb, err := a.gcpClient.GetSettings(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting Settings %q: %w", a.id, err)
	}

	a.actual = settingspb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *SettingsAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating (updating singleton) Settings", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := LoggingSettingSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	resource.Name = a.id.String()

	var paths []string
	if resource.KmsKeyName != "" {
		paths = append(paths, "kms_key_name")
	}
	if resource.StorageLocation != "" {
		paths = append(paths, "storage_location")
	}
	if desired.Spec.DisableDefaultSink != nil {
		paths = append(paths, "disable_default_sink")
	}
	var updateMask *fieldmaskpb.FieldMask
	if len(paths) > 0 {
		updateMask = &fieldmaskpb.FieldMask{Paths: paths}
	}

	req := &loggingpb.UpdateSettingsRequest{
		Name:       a.id.ParentString(),
		UpdateMask: updateMask,
		Settings:   resource,
	}
	created, err := a.gcpClient.UpdateSettings(ctx, req)
	if err != nil {
		return fmt.Errorf("creating Settings %s: %w", a.id, err)
	}
	log.V(2).Info("successfully created Settings", "name", a.id)

	status := &krm.LoggingSettingStatus{}
	status.ObservedState = LoggingSettingObservedState_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *SettingsAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating Settings", "name", a.id)

	resource, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		LoggingSettingSpec_FromProto,
		LoggingSettingSpec_ToProto,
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
		req := &loggingpb.UpdateSettingsRequest{
			Name:       a.id.ParentString(),
			UpdateMask: updateMask,
			Settings:   resource,
		}
		updated, err = a.gcpClient.UpdateSettings(ctx, req)
		if err != nil {
			return fmt.Errorf("updating Settings %s: %w", a.id, err)
		}
		log.V(2).Info("successfully updated Settings", "name", a.id)
	}

	status := &krm.LoggingSettingStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = LoggingSettingObservedState_FromProto(mapCtx, updated)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *SettingsAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.LoggingSetting{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(LoggingSettingSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	if a.id.Project != "" {
		obj.Spec.ProjectRef = &refsv1beta1.ProjectRef{External: a.id.Project}
	} else if a.id.Folder != "" {
		obj.Spec.FolderRef = &refsv1beta1.FolderRef{External: a.id.Folder}
	} else if a.id.Organization != "" {
		obj.Spec.OrganizationRef = &refsv1beta1.OrganizationRef{External: a.id.Organization}
	} else if a.id.BillingAccount != "" {
		obj.Spec.BillingAccountRef = &billingv1alpha1.BillingAccountRef{External: a.id.BillingAccount}
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.LoggingSettingGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *SettingsAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deletion not supported for Settings, removing finalizer without deleting GCP resource", "name", a.id)
	return true, nil
}
