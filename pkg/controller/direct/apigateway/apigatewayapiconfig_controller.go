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

// +tool:controller
// proto.service: google.cloud.apigateway.v1.ApiGatewayService
// proto.message: google.cloud.apigateway.v1.ApiConfig
// crd.type: APIGatewayAPIConfig
// crd.version: v1alpha1

package apigateway

import (
	"context"
	"fmt"

	gcp "cloud.google.com/go/apigateway/apiv1"
	pb "cloud.google.com/go/apigateway/apiv1/apigatewaypb"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/apigateway/v1alpha1"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/export"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/label"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
)

func init() {
	registry.RegisterModel(krm.APIGatewayAPIConfigGVK, NewApiConfigModel)
}

func NewApiConfigModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &apiConfigModel{config: *config}, nil
}

var _ directbase.Model = &apiConfigModel{}

type apiConfigModel struct {
	config config.ControllerConfig
}

func (m *apiConfigModel) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.APIGatewayAPIConfig{}

	copied := u.DeepCopy()
	if err := label.ComputeLabels(copied); err != nil {
		return nil, err
	}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(copied.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}

	id, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	apiConfigId := id.(*krm.APIGatewayAPIConfigIdentity)

	gcpClient, err := newGCPClient(ctx, &m.config)
	if err != nil {
		return nil, err
	}
	apiGatewayClient, err := gcpClient.newApiGatewayClient(ctx)
	if err != nil {
		return nil, err
	}
	return &apiConfigAdapter{
		gcpClient: apiGatewayClient,
		id:        apiConfigId,
		desired:   obj,
		reader:    reader,
	}, nil
}

func (m *apiConfigModel) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	id := &krm.APIGatewayAPIConfigIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := newGCPClient(ctx, &m.config)
	if err != nil {
		return nil, err
	}
	apiGatewayClient, err := gcpClient.newApiGatewayClient(ctx)
	if err != nil {
		return nil, err
	}
	return &apiConfigAdapter{
		gcpClient: apiGatewayClient,
		id:        id,
	}, nil
}

type apiConfigAdapter struct {
	gcpClient *gcp.Client
	id        *krm.APIGatewayAPIConfigIdentity
	desired   *krm.APIGatewayAPIConfig
	actual    *pb.ApiConfig
	reader    client.Reader
}

var _ directbase.Adapter = &apiConfigAdapter{}

func (a *apiConfigAdapter) buildDesired(ctx context.Context, u *unstructured.Unstructured) (*pb.ApiConfig, error) {
	if a.reader != nil {
		if err := common.NormalizeReferences(ctx, a.reader, a.desired, nil); err != nil {
			return nil, fmt.Errorf("normalizing references: %w", err)
		}
	}

	mapCtx := &direct.MapContext{}
	desired := APIGatewayAPIConfigSpec_ToProto(mapCtx, &a.desired.Spec)
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}

	desired.Name = a.id.String()
	desired.Labels = label.GCPLabels(u)

	return desired, nil
}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *apiConfigAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting apigateway apiconfig", "name", a.id.String())

	req := &pb.GetApiConfigRequest{
		Name: a.id.String(),
		View: pb.GetApiConfigRequest_FULL,
	}
	actual, err := a.gcpClient.GetApiConfig(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting apigateway apiconfig %q from gcp: %w", a.id.String(), err)
	}

	a.actual = actual
	return true, nil
}

// Create creates the resource in GCP based on `spec` and updates the Config Connector object `status` based on the GCP response.
func (a *apiConfigAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating apigateway apiconfig", "name", a.id.String())

	u := createOp.GetUnstructured()
	desired, err := a.buildDesired(ctx, u)
	if err != nil {
		return err
	}

	req := &pb.CreateApiConfigRequest{
		Parent:      a.id.ParentString(),
		ApiConfigId: a.id.Config,
		ApiConfig:   desired,
	}
	op, err := a.gcpClient.CreateApiConfig(ctx, req)
	if err != nil {
		return fmt.Errorf("creating apigateway apiconfig %s: %w", a.id.String(), err)
	}
	created, err := op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("apigateway apiconfig %s waiting creation: %w", a.id.String(), err)
	}
	log.V(2).Info("successfully created apigateway apiconfig in gcp", "name", a.id.String())

	return a.updateStatus(ctx, createOp, created)
}

// Update updates the resource in GCP based on `spec` and updates the Config Connector object `status` based on the GCP response.
func (a *apiConfigAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating apigateway apiconfig", "name", a.id.String())

	u := updateOp.GetUnstructured()
	desired, err := a.buildDesired(ctx, u)
	if err != nil {
		return err
	}

	diff, updateMask, err := common.CompareBrownfieldSpecAndLabels(
		ctx,
		u,
		&a.desired.Spec,
		a.actual,
		"labels",
		APIGatewayAPIConfigSpec_FromProto,
		APIGatewayAPIConfigSpec_ToProto,
		nil,
	)
	if err != nil {
		return fmt.Errorf("comparing %s: %w", a.id.String(), err)
	}

	latest := a.actual
	if updateMask != nil && len(updateMask.Paths) > 0 {
		structuredreporting.ReportDiff(ctx, diff)

		req := &pb.UpdateApiConfigRequest{
			ApiConfig:  desired,
			UpdateMask: updateMask,
		}
		op, err := a.gcpClient.UpdateApiConfig(ctx, req)
		if err != nil {
			return fmt.Errorf("updating apigateway apiconfig %s: %w", a.id.String(), err)
		}
		latest, err = op.Wait(ctx)
		if err != nil {
			return fmt.Errorf("apigateway apiconfig %s waiting for update: %w", a.id.String(), err)
		}
		log.V(2).Info("successfully updated apigateway apiconfig", "name", a.id.String())
	} else {
		log.V(2).Info("no field needs update", "name", a.id.String())
	}

	return a.updateStatus(ctx, updateOp, latest)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *apiConfigAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.APIGatewayAPIConfig{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(APIGatewayAPIConfigSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.ProjectRef = refs.ProjectRef{External: a.id.Project}
	obj.Spec.Api = a.id.Api
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.Config)
	u.SetGroupVersionKind(krm.APIGatewayAPIConfigGVK)
	export.SetLabels(u, a.actual.Labels)
	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *apiConfigAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting apigateway apiconfig", "name", a.id.String())

	req := &pb.DeleteApiConfigRequest{Name: a.id.String()}
	op, err := a.gcpClient.DeleteApiConfig(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			log.V(2).Info("skipping delete for non-existent apigateway apiconfig, assuming it was already deleted", "name", a.id.String())
			return true, nil
		}
		return false, fmt.Errorf("deleting apigateway apiconfig %s: %w", a.id.String(), err)
	}

	err = op.Wait(ctx)
	if err != nil {
		return false, fmt.Errorf("waiting delete apigateway apiconfig %s: %w", a.id.String(), err)
	}
	log.V(2).Info("successfully deleted apigateway apiconfig", "name", a.id.String())
	return true, nil
}

func (a *apiConfigAdapter) updateStatus(ctx context.Context, op directbase.Operation, latest *pb.ApiConfig) error {
	mapCtx := &direct.MapContext{}
	status := APIGatewayAPIConfigStatus_FromProto(mapCtx, latest)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return op.UpdateStatus(ctx, status, nil)
}
