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
// krm.group: tpu.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: TPUQueuedResource

package tpu

import (
	"context"
	"fmt"
	"strings"
	"time"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/tpu/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	pb "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/gcpclients/generated/google/cloud/tpu/v2"
	"google.golang.org/api/option"
	"google.golang.org/api/transport/grpc"
	longrunningpb "google.golang.org/genproto/googleapis/longrunning"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.TPUQueuedResourceGVK, NewQueuedResourceModel)
}

func NewQueuedResourceModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelQueuedResource{config: *config}, nil
}

var _ directbase.Model = &modelQueuedResource{}

type modelQueuedResource struct {
	config config.ControllerConfig
}

func (m *modelQueuedResource) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.TPUQueuedResource{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}
	i, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	id := i.(*krm.TPUQueuedResourceIdentity)

	if err := common.NormalizeGreenfieldReferences(ctx, reader, obj, nil); err != nil {
		return nil, fmt.Errorf("normalizing references: %w", err)
	}

	gcpClient, operationsClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &QueuedResourceAdapter{
		id:               id,
		gcpClient:        gcpClient,
		operationsClient: operationsClient,
		desired:          obj,
	}, nil
}

func (m *modelQueuedResource) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//tpu.googleapis.com/") {
		return nil, nil
	}
	id := &krm.TPUQueuedResourceIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, operationsClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &QueuedResourceAdapter{
		id:               id,
		gcpClient:        gcpClient,
		operationsClient: operationsClient,
	}, nil
}

func (m *modelQueuedResource) client(ctx context.Context) (pb.TpuClient, longrunningpb.OperationsClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.GRPCClientOptions()
	if err != nil {
		return nil, nil, err
	}
	opts = append(opts, option.WithEndpoint("tpu.googleapis.com:443"))
	opts = append(opts, option.WithScopes("https://www.googleapis.com/auth/cloud-platform"))
	conn, err := grpc.Dial(ctx, opts...)
	if err != nil {
		return nil, nil, fmt.Errorf("dialing tpu service: %w", err)
	}
	return pb.NewTpuClient(conn), longrunningpb.NewOperationsClient(conn), nil
}

type QueuedResourceAdapter struct {
	id               *krm.TPUQueuedResourceIdentity
	gcpClient        pb.TpuClient
	operationsClient longrunningpb.OperationsClient
	desired          *krm.TPUQueuedResource
	actual           *pb.QueuedResource
}

var _ directbase.Adapter = &QueuedResourceAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *QueuedResourceAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting QueuedResource", "name", a.id)

	req := &pb.GetQueuedResourceRequest{
		Name: a.id.String(),
	}
	queuedresourcepb, err := a.gcpClient.GetQueuedResource(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting QueuedResource %q: %w", a.id, err)
	}

	a.actual = queuedresourcepb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *QueuedResourceAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating QueuedResource", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := TPUQueuedResourceSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	req := &pb.CreateQueuedResourceRequest{
		Parent:           a.id.ParentString(),
		QueuedResourceId: a.id.QueuedResource,
		QueuedResource:   resource,
	}
	op, err := a.gcpClient.CreateQueuedResource(ctx, req)
	if err != nil {
		return fmt.Errorf("creating QueuedResource %s: %w", a.id, err)
	}
	if err := a.waitForOperation(ctx, op); err != nil {
		return fmt.Errorf("QueuedResource %s waiting creation: %w", a.id, err)
	}
	log.V(2).Info("successfully created QueuedResource", "name", a.id)

	created, err := a.gcpClient.GetQueuedResource(ctx, &pb.GetQueuedResourceRequest{Name: a.id.String()})
	if err != nil {
		return fmt.Errorf("getting created QueuedResource %s: %w", a.id, err)
	}

	return a.setStatus(ctx, createOp, created)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *QueuedResourceAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating QueuedResource", "name", a.id)

	diffRes, err := common.CompareSpecifiedSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		TPUQueuedResourceSpec_FromProto,
		TPUQueuedResourceSpec_ToProto,
		nil,
	)
	if err != nil {
		return err
	}
	if !diffRes.Empty() {
		diffRes.Diff.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, diffRes.Diff)
		return fmt.Errorf("updating TPUQueuedResource is not supported, fields modified: %v", diffRes.FieldMask.Paths)
	}

	return a.setStatus(ctx, updateOp, a.actual)
}

func (a *QueuedResourceAdapter) setStatus(ctx context.Context, op directbase.Operation, actual *pb.QueuedResource) error {
	status := &krm.TPUQueuedResourceStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = TPUQueuedResourceObservedState_FromProto(mapCtx, actual)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return op.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *QueuedResourceAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.TPUQueuedResource{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(TPUQueuedResourceSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.TPUQueuedResourceGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *QueuedResourceAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting QueuedResource", "name", a.id)

	req := &pb.DeleteQueuedResourceRequest{
		Name: a.id.String(),
	}
	op, err := a.gcpClient.DeleteQueuedResource(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent QueuedResource, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting QueuedResource %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted QueuedResource", "name", a.id)
	err = a.waitForOperation(ctx, op)
	if err != nil {
		if direct.IsNotFound(err) || strings.Contains(err.Error(), "missing \"value\" field") {
			return true, nil
		}
		return false, fmt.Errorf("waiting delete QueuedResource %s: %w", a.id, err)
	}
	return true, nil
}

func (a *QueuedResourceAdapter) waitForOperation(ctx context.Context, op *longrunningpb.Operation) error {
	if op.Done {
		if op.GetError() != nil {
			return fmt.Errorf("operation failed: %s", op.GetError().GetMessage())
		}
		return nil
	}

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
			current, err := a.operationsClient.GetOperation(ctx, &longrunningpb.GetOperationRequest{Name: op.Name})
			if err != nil {
				return fmt.Errorf("getting operation %q: %w", op.Name, err)
			}
			if current.Done {
				if current.GetError() != nil {
					return fmt.Errorf("operation failed: %s", current.GetError().GetMessage())
				}
				return nil
			}
		}
	}
}
