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
// krm.kind: ArtifactRegistryVPCSCConfig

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
	registry.RegisterModel(krm.ArtifactRegistryVPCSCConfigGVK, NewVPCSCConfigModel)
}

func NewVPCSCConfigModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelVPCSCConfig{config: *config}, nil
}

var _ directbase.Model = &modelVPCSCConfig{}

type modelVPCSCConfig struct {
	config config.ControllerConfig
}

func (m *modelVPCSCConfig) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.ArtifactRegistryVPCSCConfig{}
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
	id := i.(*krm.ArtifactRegistryVPCSCConfigIdentity)

	// Get artifactregistry GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &VPCSCConfigAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelVPCSCConfig) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//artifactregistry.googleapis.com/") {
		return nil, nil
	}
	id := &krm.ArtifactRegistryVPCSCConfigIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &VPCSCConfigAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelVPCSCConfig) client(ctx context.Context) (*gcp.Client, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building VPCSCConfig client: %w", err)
	}
	return gcpClient, err
}

type VPCSCConfigAdapter struct {
	id        *krm.ArtifactRegistryVPCSCConfigIdentity
	gcpClient *gcp.Client
	desired   *krm.ArtifactRegistryVPCSCConfig
	actual    *artifactregistrypb.VPCSCConfig
}

var _ directbase.Adapter = &VPCSCConfigAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *VPCSCConfigAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting VPCSCConfig", "name", a.id)

	req := &artifactregistrypb.GetVPCSCConfigRequest{
		Name: a.id.String(),
	}
	vpcscconfigpb, err := a.gcpClient.GetVPCSCConfig(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting VPCSCConfig %q: %w", a.id.String(), err)
	}

	a.actual = vpcscconfigpb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *VPCSCConfigAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating (updating singleton) VPCSCConfig", "name", a.id)

	if a.actual == nil {
		if actual, err := a.gcpClient.GetVPCSCConfig(ctx, &artifactregistrypb.GetVPCSCConfigRequest{Name: a.id.String()}); err == nil {
			a.actual = actual
		}
	}

	var resource *artifactregistrypb.VPCSCConfig
	var updateMask *fieldmaskpb.FieldMask
	if a.actual != nil {
		var report *structuredreporting.Diff
		var err error
		resource, report, updateMask, err = common.CompareGreenfieldSpec(
			ctx,
			&a.desired.Spec,
			a.actual,
			ArtifactRegistryVPCSCConfigSpec_v1alpha1_FromProto,
			ArtifactRegistryVPCSCConfigSpec_v1alpha1_ToProto,
			nil,
		)
		if err != nil {
			return err
		}
		if !report.HasDiff() {
			log.V(2).Info("no field needs update", "name", a.id)
			status := &krm.ArtifactRegistryVPCSCConfigStatus{}
			status.ExternalRef = direct.LazyPtr(a.id.String())
			return createOp.UpdateStatus(ctx, status, nil)
		}
		report.Object = createOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, report)
	} else {
		mapCtx := &direct.MapContext{}
		desired := a.desired.DeepCopy()
		resource = ArtifactRegistryVPCSCConfigSpec_v1alpha1_ToProto(mapCtx, &desired.Spec)
		if mapCtx.Err() != nil {
			return mapCtx.Err()
		}
		updateMask = &fieldmaskpb.FieldMask{Paths: []string{"vpcsc_policy"}}
	}

	resource.Name = a.id.String()
	req := &artifactregistrypb.UpdateVPCSCConfigRequest{
		UpdateMask:  updateMask,
		VpcscConfig: resource,
	}
	_, err := a.gcpClient.UpdateVPCSCConfig(ctx, req)
	if err != nil {
		return fmt.Errorf("creating VPCSCConfig %s: %w", a.id, err)
	}
	log.V(2).Info("successfully created VPCSCConfig", "name", a.id)

	status := &krm.ArtifactRegistryVPCSCConfigStatus{}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *VPCSCConfigAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating VPCSCConfig", "name", a.id)

	resource, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		ArtifactRegistryVPCSCConfigSpec_v1alpha1_FromProto,
		ArtifactRegistryVPCSCConfigSpec_v1alpha1_ToProto,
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
		resource.Name = a.id.String()
		req := &artifactregistrypb.UpdateVPCSCConfigRequest{
			UpdateMask:  updateMask,
			VpcscConfig: resource,
		}
		_, err = a.gcpClient.UpdateVPCSCConfig(ctx, req)
		if err != nil {
			return fmt.Errorf("updating VPCSCConfig %s: %w", a.id, err)
		}
		log.V(2).Info("successfully updated VPCSCConfig", "name", a.id)
	}

	status := &krm.ArtifactRegistryVPCSCConfigStatus{}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *VPCSCConfigAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.ArtifactRegistryVPCSCConfig{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(ArtifactRegistryVPCSCConfigSpec_v1alpha1_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.ProjectRef = &refsv1beta1.ProjectRef{External: a.id.Project}
	obj.Spec.Location = direct.LazyPtr(a.id.Location)
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.ArtifactRegistryVPCSCConfigGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *VPCSCConfigAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deletion not supported for VPCSCConfig, removing finalizer without deleting GCP resource", "name", a.id)
	return true, nil
}
