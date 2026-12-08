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
// krm.group: artifactregistry.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: ArtifactRegistryProjectSettings

package artifactregistry

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/artifactregistry/v1alpha1"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/artifactregistry/apiv1"
	artifactregistrypb "cloud.google.com/go/artifactregistry/apiv1/artifactregistrypb"
	"google.golang.org/api/option"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.ArtifactRegistryProjectSettingsGVK, NewProjectSettingsModel)
}

func NewProjectSettingsModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelProjectSettings{config: *config}, nil
}

var _ directbase.Model = &modelProjectSettings{}

type modelProjectSettings struct {
	config config.ControllerConfig
}

func (m *modelProjectSettings) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.ArtifactRegistryProjectSettings{}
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
	id := i.(*krm.ArtifactRegistryProjectSettingsIdentity)

	// Get artifactregistry GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &ProjectSettingsAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelProjectSettings) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//artifactregistry.googleapis.com/") {
		return nil, nil
	}
	id := &krm.ArtifactRegistryProjectSettingsIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &ProjectSettingsAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelProjectSettings) client(ctx context.Context) (*gcp.Client, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building ProjectSettings client: %w", err)
	}
	return gcpClient, err
}

type ProjectSettingsAdapter struct {
	id        *krm.ArtifactRegistryProjectSettingsIdentity
	gcpClient *gcp.Client
	desired   *krm.ArtifactRegistryProjectSettings
	actual    *artifactregistrypb.ProjectSettings
}

var _ directbase.Adapter = &ProjectSettingsAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *ProjectSettingsAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting ProjectSettings", "name", a.id)

	req := &artifactregistrypb.GetProjectSettingsRequest{
		Name: a.id.String(),
	}
	projectsettingspb, err := a.gcpClient.GetProjectSettings(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting ProjectSettings %q: %w", a.id, err)
	}

	a.actual = projectsettingspb
	return true, nil
}

func normalizeProjectSettings(ctx context.Context, p *artifactregistrypb.ProjectSettings) error {
	if p.GetLegacyRedirectionState() != artifactregistrypb.ProjectSettings_REDIRECTION_FROM_GCR_IO_PARTIAL_AND_COPYING {
		p.PullPercent = 0
	}
	return nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *ProjectSettingsAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating (updating singleton) ProjectSettings", "name", a.id)

	if a.actual == nil {
		if actual, err := a.gcpClient.GetProjectSettings(ctx, &artifactregistrypb.GetProjectSettingsRequest{Name: a.id.String()}); err == nil {
			a.actual = actual
		}
	}

	var resource *artifactregistrypb.ProjectSettings
	var updateMask *fieldmaskpb.FieldMask
	if a.actual != nil {
		var report *structuredreporting.Diff
		var err error
		resource, report, updateMask, err = common.CompareGreenfieldSpec(
			ctx,
			&a.desired.Spec,
			a.actual,
			ArtifactRegistryProjectSettingsSpec_v1alpha1_FromProto,
			ArtifactRegistryProjectSettingsSpec_v1alpha1_ToProto,
			normalizeProjectSettings,
		)
		if err != nil {
			return err
		}
		if !report.HasDiff() {
			log.V(2).Info("no field needs update", "name", a.id)
			status := &krm.ArtifactRegistryProjectSettingsStatus{}
			status.ExternalRef = direct.LazyPtr(a.id.String())
			return createOp.UpdateStatus(ctx, status, nil)
		}
	} else {
		mapCtx := &direct.MapContext{}
		desired := a.desired.DeepCopy()
		resource = ArtifactRegistryProjectSettingsSpec_v1alpha1_ToProto(mapCtx, &desired.Spec)
		if mapCtx.Err() != nil {
			return mapCtx.Err()
		}
	}

	resource.Name = a.id.String()
	req := &artifactregistrypb.UpdateProjectSettingsRequest{
		UpdateMask:      updateMask,
		ProjectSettings: resource,
	}
	_, err := a.gcpClient.UpdateProjectSettings(ctx, req)
	if err != nil {
		return fmt.Errorf("creating ProjectSettings %s: %w", a.id, err)
	}
	log.V(2).Info("successfully created ProjectSettings", "name", a.id)

	status := &krm.ArtifactRegistryProjectSettingsStatus{}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *ProjectSettingsAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating ProjectSettings", "name", a.id)

	resource, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		ArtifactRegistryProjectSettingsSpec_v1alpha1_FromProto,
		ArtifactRegistryProjectSettingsSpec_v1alpha1_ToProto,
		normalizeProjectSettings,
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
		req := &artifactregistrypb.UpdateProjectSettingsRequest{
			UpdateMask:      updateMask,
			ProjectSettings: resource,
		}
		_, err = a.gcpClient.UpdateProjectSettings(ctx, req)
		if err != nil {
			return fmt.Errorf("updating ProjectSettings %s: %w", a.id, err)
		}
		log.V(2).Info("successfully updated ProjectSettings", "name", a.id)
	}

	status := &krm.ArtifactRegistryProjectSettingsStatus{}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *ProjectSettingsAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.ArtifactRegistryProjectSettings{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(ArtifactRegistryProjectSettingsSpec_v1alpha1_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.ProjectRef = &refsv1beta1.ProjectRef{External: a.id.ParentString()}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.ArtifactRegistryProjectSettingsGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *ProjectSettingsAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deletion not supported for ProjectSettings, removing finalizer without deleting GCP resource", "name", a.id)
	return true, nil
}
