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
// krm.group: testing.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: TestingTestMatrix

package testing

import (
	"context"
	"fmt"
	"strings"

	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/testing/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	testingpb "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/testing/pb"
	"google.golang.org/api/option"
	"google.golang.org/api/transport/grpc"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.TestingTestMatrixGVK, NewTestMatrixModel)
}

func NewTestMatrixModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelTestMatrix{config: *config}, nil
}

var _ directbase.Model = &modelTestMatrix{}

type modelTestMatrix struct {
	config config.ControllerConfig
}

func (m *modelTestMatrix) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.TestingTestMatrix{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}

	if err := common.NormalizeGreenfieldReferences(ctx, reader, obj, nil); err != nil {
		return nil, err
	}

	i, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	id := i.(*krm.TestingTestMatrixIdentity)

	// Get testing GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &TestMatrixAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelTestMatrix) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//testing.googleapis.com/") {
		return nil, nil
	}
	id := &krm.TestingTestMatrixIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &TestMatrixAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}

func (m *modelTestMatrix) client(ctx context.Context) (testingpb.TestExecutionServiceClient, error) {
	var opts []option.ClientOption

	config := m.config
	opts, err := config.GRPCClientOptions()
	if err != nil {
		return nil, err
	}

	opts = append(opts, option.WithEndpoint("testing.googleapis.com:443"))
	opts = append(opts, option.WithScopes("https://www.googleapis.com/auth/cloud-platform"))

	conn, err := grpc.Dial(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("dialing testing service: %w", err)
	}

	return testingpb.NewTestExecutionServiceClient(conn), nil
}

type TestMatrixAdapter struct {
	id        *krm.TestingTestMatrixIdentity
	gcpClient testingpb.TestExecutionServiceClient
	desired   *krm.TestingTestMatrix
	actual    *testingpb.TestMatrix
}

var _ directbase.Adapter = &TestMatrixAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *TestMatrixAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting TestMatrix", "name", a.id)
	if !a.id.HasIdentitySpecified() {
		return false, nil
	}

	req := &testingpb.GetTestMatrixRequest{
		ProjectId:    a.id.Projectid,
		TestMatrixId: a.id.Testmatrixid,
	}
	testmatrixpb, err := a.gcpClient.GetTestMatrix(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting TestMatrix %q: %w", a.id, err)
	}

	a.actual = testmatrixpb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *TestMatrixAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating TestMatrix", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := TestingTestMatrixSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	req := &testingpb.CreateTestMatrixRequest{
		ProjectId:  a.id.Projectid,
		TestMatrix: resource,
	}
	created, err := a.gcpClient.CreateTestMatrix(ctx, req)
	if err != nil {
		return fmt.Errorf("creating TestMatrix %s: %w", a.id, err)
	}
	log.V(2).Info("successfully created TestMatrix", "name", a.id)

	a.id.Testmatrixid = created.TestMatrixId

	status := &krm.TestingTestMatrixStatus{}
	status.ObservedState = TestingTestMatrixObservedState_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *TestMatrixAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating TestMatrix", "name", a.id)

	_, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		TestingTestMatrixSpec_FromProto,
		TestingTestMatrixSpec_ToProto,
		nil,
	)
	if err != nil {
		return err
	}
	if report.HasDiff() {
		report.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, report)
		return fmt.Errorf("updating TestingTestMatrix is not supported, fields modified: %v", updateMask.Paths)
	}

	status := &krm.TestingTestMatrixStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = TestingTestMatrixObservedState_FromProto(mapCtx, a.actual)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *TestMatrixAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.TestingTestMatrix{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(TestingTestMatrixSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.ProjectRef = &refs.ProjectRef{External: a.id.Projectid}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.Testmatrixid)
	u.SetGroupVersionKind(krm.TestingTestMatrixGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *TestMatrixAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deletion not supported for TestMatrix, removing finalizer without deleting GCP resource", "name", a.id)
	return true, nil
}
