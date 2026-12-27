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
// krm.group: kms.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: KMSEKMConfig

package kms

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/kms/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/kms/apiv1"
	kmspb "cloud.google.com/go/kms/apiv1/kmspb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.KMSEKMConfigGVK, NewEkmConfigModel)
}

func NewEkmConfigModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelEkmConfig{config: *config}, nil
}

var _ directbase.Model = &modelEkmConfig{}

type modelEkmConfig struct {
	config config.ControllerConfig
}

func (m *modelEkmConfig) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.KMSEKMConfig{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}
	i, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	id := i.(*krm.KMSEKMConfigIdentity)

	if err := common.NormalizeGreenfieldReferences(ctx, reader, obj, nil); err != nil {
		return nil, fmt.Errorf("normalizing references: %w", err)
	}

	// Get kms GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &EkmConfigAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelEkmConfig) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//cloudkms.googleapis.com/") {
		return nil, nil
	}
	id := &krm.KMSEKMConfigIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &EkmConfigAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelEkmConfig) client(ctx context.Context) (*gcp.EkmClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewEkmRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building EkmConfig client: %w", err)
	}
	return gcpClient, err
}

type EkmConfigAdapter struct {
	id        *krm.KMSEKMConfigIdentity
	gcpClient *gcp.EkmClient
	desired   *krm.KMSEKMConfig
	actual    *kmspb.EkmConfig
}

var _ directbase.Adapter = &EkmConfigAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *EkmConfigAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting EkmConfig", "name", a.id)

	req := &kmspb.GetEkmConfigRequest{
		Name: a.id.String(),
	}
	ekmconfigpb, err := a.gcpClient.GetEkmConfig(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting EkmConfig %q: %w", a.id, err)
	}

	a.actual = ekmconfigpb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *EkmConfigAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating (updating singleton) EkmConfig", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := KMSEKMConfigSpec_v1alpha1_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	resource.Name = a.id.String()

	req := &kmspb.UpdateEkmConfigRequest{
		EkmConfig: resource,
	}
	_, err := a.gcpClient.UpdateEkmConfig(ctx, req)
	if err != nil {
		return fmt.Errorf("creating EkmConfig %s: %w", a.id, err)
	}
	log.V(2).Info("successfully created EkmConfig", "name", a.id)

	status := &krm.KMSEKMConfigStatus{}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *EkmConfigAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating EkmConfig", "name", a.id)

	diffRes, err := common.CompareSpecifiedSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		KMSEKMConfigSpec_v1alpha1_FromProto,
		KMSEKMConfigSpec_v1alpha1_ToProto,
		nil,
	)
	if err != nil {
		return err
	}
	if diffRes.Empty() {
		log.V(2).Info("no field needs update", "name", a.id)
	} else {
		diffRes.Diff.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, diffRes.Diff)
		diffRes.MergedDesired.Name = a.id.String()
		req := &kmspb.UpdateEkmConfigRequest{
			UpdateMask: diffRes.FieldMask,
			EkmConfig:  diffRes.MergedDesired,
		}
		_, err = a.gcpClient.UpdateEkmConfig(ctx, req)
		if err != nil {
			return fmt.Errorf("updating EkmConfig %s: %w", a.id, err)
		}
		log.V(2).Info("successfully updated EkmConfig", "name", a.id)
	}

	status := &krm.KMSEKMConfigStatus{}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *EkmConfigAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.KMSEKMConfig{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(KMSEKMConfigSpec_v1alpha1_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.KMSEKMConfigGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *EkmConfigAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deletion not supported for EkmConfig, removing finalizer without deleting GCP resource", "name", a.id)
	return true, nil
}
