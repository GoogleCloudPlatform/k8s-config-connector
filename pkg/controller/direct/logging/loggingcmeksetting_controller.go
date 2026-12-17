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
// krm.kind: LoggingCMEKSetting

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
	registry.RegisterModel(krm.LoggingCMEKSettingGVK, NewCmekSettingsModel)
}

func NewCmekSettingsModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelCmekSettings{config: *config}, nil
}

var _ directbase.Model = &modelCmekSettings{}

type modelCmekSettings struct {
	config config.ControllerConfig
}

func (m *modelCmekSettings) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.LoggingCMEKSetting{}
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
	id := i.(*krm.LoggingCMEKSettingIdentity)

	// Get logging GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &CmekSettingsAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelCmekSettings) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//logging.googleapis.com/") {
		return nil, nil
	}
	id := &krm.LoggingCMEKSettingIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &CmekSettingsAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelCmekSettings) client(ctx context.Context) (*gcp.ConfigClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewConfigRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building CmekSettings client: %w", err)
	}
	return gcpClient, err
}

type CmekSettingsAdapter struct {
	id        *krm.LoggingCMEKSettingIdentity
	gcpClient *gcp.ConfigClient
	desired   *krm.LoggingCMEKSetting
	actual    *loggingpb.CmekSettings
}

var _ directbase.Adapter = &CmekSettingsAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *CmekSettingsAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting CmekSettings", "name", a.id)

	req := &loggingpb.GetCmekSettingsRequest{
		Name: a.id.ParentString(),
	}
	cmeksettingspb, err := a.gcpClient.GetCmekSettings(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting CmekSettings %q: %w", a.id, err)
	}

	a.actual = cmeksettingspb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *CmekSettingsAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating (updating singleton) CmekSettings", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := LoggingCMEKSettingSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	resource.Name = a.id.String()

	var updateMask *fieldmaskpb.FieldMask
	var paths []string
	if resource.KmsKeyName != "" {
		paths = append(paths, "kms_key_name")
	}
	if len(paths) > 0 {
		updateMask = &fieldmaskpb.FieldMask{Paths: paths}
	}

	req := &loggingpb.UpdateCmekSettingsRequest{
		Name:         a.id.ParentString(),
		UpdateMask:   updateMask,
		CmekSettings: resource,
	}
	created, err := a.gcpClient.UpdateCmekSettings(ctx, req)
	if err != nil {
		return fmt.Errorf("creating CmekSettings %s: %w", a.id, err)
	}
	log.V(2).Info("successfully created CmekSettings", "name", a.id)

	status := &krm.LoggingCMEKSettingStatus{}
	status.ObservedState = LoggingCMEKSettingObservedState_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *CmekSettingsAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating CmekSettings", "name", a.id)

	resource, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		LoggingCMEKSettingSpec_FromProto,
		LoggingCMEKSettingSpec_ToProto,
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
		req := &loggingpb.UpdateCmekSettingsRequest{
			Name:         a.id.ParentString(),
			UpdateMask:   updateMask,
			CmekSettings: resource,
		}
		updated, err = a.gcpClient.UpdateCmekSettings(ctx, req)
		if err != nil {
			return fmt.Errorf("updating CmekSettings %s: %w", a.id, err)
		}
		log.V(2).Info("successfully updated CmekSettings", "name", a.id)
	}

	status := &krm.LoggingCMEKSettingStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = LoggingCMEKSettingObservedState_FromProto(mapCtx, updated)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *CmekSettingsAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.LoggingCMEKSetting{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(LoggingCMEKSettingSpec_FromProto(mapCtx, a.actual))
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
	u.SetGroupVersionKind(krm.LoggingCMEKSettingGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *CmekSettingsAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deletion not supported for CmekSettings, removing finalizer without deleting GCP resource", "name", a.id)
	return true, nil
}
