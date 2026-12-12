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
// krm.group: dialogflow.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: DialogflowEncryptionSpec

package dialogflow

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/parent"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/dialogflow/v1alpha1"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/dialogflow/apiv2"
	dialogflowpb "cloud.google.com/go/dialogflow/apiv2/dialogflowpb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.DialogflowEncryptionSpecGVK, NewEncryptionSpecModel)
}

func NewEncryptionSpecModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelEncryptionSpec{config: *config}, nil
}

var _ directbase.Model = &modelEncryptionSpec{}

type modelEncryptionSpec struct {
	config config.ControllerConfig
}

func (m *modelEncryptionSpec) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.DialogflowEncryptionSpec{}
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
	id := i.(*krm.DialogflowEncryptionSpecIdentity)

	// Get dialogflow GCP client
	gcpClient, err := m.client(ctx, id.Location)
	if err != nil {
		return nil, err
	}
	return &EncryptionSpecAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelEncryptionSpec) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//dialogflow.googleapis.com/") {
		return nil, nil
	}
	id := &krm.DialogflowEncryptionSpecIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx, id.Location)
	if err != nil {
		return nil, err
	}
	return &EncryptionSpecAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}

func (m *modelEncryptionSpec) client(ctx context.Context, location string) (*gcp.EncryptionSpecClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	if location != "" && location != "global" {
		opts = append(opts, option.WithEndpoint(fmt.Sprintf("%s-dialogflow.googleapis.com:443", location)))
	}
	gcpClient, err := gcp.NewEncryptionSpecRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building EncryptionSpec client: %w", err)
	}
	return gcpClient, err
}

type EncryptionSpecAdapter struct {
	id        *krm.DialogflowEncryptionSpecIdentity
	gcpClient *gcp.EncryptionSpecClient
	desired   *krm.DialogflowEncryptionSpec
	actual    *dialogflowpb.EncryptionSpec
}

var _ directbase.Adapter = &EncryptionSpecAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *EncryptionSpecAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting EncryptionSpec", "name", a.id)

	req := &dialogflowpb.GetEncryptionSpecRequest{
		Name: a.id.String(),
	}
	encryptionspecpb, err := a.gcpClient.GetEncryptionSpec(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting EncryptionSpec %q: %w", a.id, err)
	}
	if encryptionspecpb.GetKmsKey() == "" {
		return false, nil
	}

	a.actual = encryptionspecpb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *EncryptionSpecAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("initializing EncryptionSpec", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := DialogflowEncryptionSpecSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	resource.Name = a.id.String()

	req := &dialogflowpb.InitializeEncryptionSpecRequest{
		EncryptionSpec: resource,
	}
	op, err := a.gcpClient.InitializeEncryptionSpec(ctx, req)
	if err != nil {
		return fmt.Errorf("initializing EncryptionSpec %s: %w", a.id, err)
	}
	_, err = op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("EncryptionSpec %s waiting initialization: %w", a.id, err)
	}
	log.V(2).Info("successfully initialized EncryptionSpec", "name", a.id)

	// Poll GetEncryptionSpec until kmsKey is visible due to eventual consistency.
	var actual *dialogflowpb.EncryptionSpec
	for i := 0; i < 30; i++ {
		actual, err = a.gcpClient.GetEncryptionSpec(ctx, &dialogflowpb.GetEncryptionSpecRequest{Name: a.id.String()})
		if err != nil {
			return fmt.Errorf("getting EncryptionSpec %s after initialization: %w", a.id, err)
		}
		if actual.GetKmsKey() != "" {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	if actual == nil || actual.GetKmsKey() == "" {
		return fmt.Errorf("timed out waiting for EncryptionSpec %s kmsKey to be visible after initialization", a.id)
	}
	a.actual = actual

	status := &krm.DialogflowEncryptionSpecStatus{}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *EncryptionSpecAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating EncryptionSpec", "name", a.id)

	_, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		DialogflowEncryptionSpecSpec_FromProto,
		DialogflowEncryptionSpecSpec_ToProto,
		nil,
	)
	if err != nil {
		return err
	}
	if report.HasDiff() {
		report.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, report)
		return fmt.Errorf("updating DialogflowEncryptionSpec is not supported, fields modified: %v", updateMask.Paths)
	}

	status := &krm.DialogflowEncryptionSpecStatus{}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *EncryptionSpecAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.DialogflowEncryptionSpec{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(DialogflowEncryptionSpecSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.ProjectAndLocationRef = &parent.ProjectAndLocationRef{
		ProjectRef: &refsv1beta1.ProjectRef{External: a.id.Project},
		Location:   a.id.Location,
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.DialogflowEncryptionSpecGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *EncryptionSpecAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deletion not supported for EncryptionSpec, removing finalizer without deleting GCP resource", "name", a.id)
	return true, nil
}
