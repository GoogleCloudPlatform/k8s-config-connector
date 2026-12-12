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
// krm.group: cloudnumberregistry.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: CloudNumberRegistryIpamAdminScope

package cloudnumberregistry

import (
	"context"
	"fmt"
	"strings"
	"time"

	longrunningpb "cloud.google.com/go/longrunning/autogen/longrunningpb"
	"google.golang.org/api/option"
	"google.golang.org/api/transport/grpc"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/cloudnumberregistry/v1alpha1"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/cloudnumberregistry/pb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
)

func init() {
	registry.RegisterModel(krm.CloudNumberRegistryIpamAdminScopeGVK, NewIpamAdminScopeModel)
}

func NewIpamAdminScopeModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelIpamAdminScope{config: *config}, nil
}

var _ directbase.Model = &modelIpamAdminScope{}

type modelIpamAdminScope struct {
	config config.ControllerConfig
}

func (m *modelIpamAdminScope) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.CloudNumberRegistryIpamAdminScope{}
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
	id := i.(*krm.CloudNumberRegistryIpamAdminScopeIdentity)

	gcpClient, operationsClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &IpamAdminScopeAdapter{
		id:               id,
		gcpClient:        gcpClient,
		operationsClient: operationsClient,
		desired:          obj,
	}, nil
}

func (m *modelIpamAdminScope) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//cloudnumberregistry.googleapis.com/") {
		return nil, nil
	}
	id := &krm.CloudNumberRegistryIpamAdminScopeIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, operationsClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &IpamAdminScopeAdapter{
		id:               id,
		gcpClient:        gcpClient,
		operationsClient: operationsClient,
	}, nil
}

func (m *modelIpamAdminScope) client(ctx context.Context) (pb.CloudNumberRegistryClient, longrunningpb.OperationsClient, error) {
	var opts []option.ClientOption

	config := m.config
	opts, err := config.GRPCClientOptions()
	if err != nil {
		return nil, nil, err
	}

	opts = append(opts, option.WithEndpoint("cloudnumberregistry.googleapis.com:443"))
	opts = append(opts, option.WithScopes("https://www.googleapis.com/auth/cloud-platform"))

	conn, err := grpc.Dial(ctx, opts...)
	if err != nil {
		return nil, nil, fmt.Errorf("dialing cloudnumberregistry service: %w", err)
	}

	return pb.NewCloudNumberRegistryClient(conn), longrunningpb.NewOperationsClient(conn), nil
}

type IpamAdminScopeAdapter struct {
	id               *krm.CloudNumberRegistryIpamAdminScopeIdentity
	gcpClient        pb.CloudNumberRegistryClient
	operationsClient longrunningpb.OperationsClient
	desired          *krm.CloudNumberRegistryIpamAdminScope
	actual           *pb.IpamAdminScope
}

var _ directbase.Adapter = &IpamAdminScopeAdapter{}

// Find retrieves the GCP resource.
func (a *IpamAdminScopeAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting IpamAdminScope", "name", a.id)

	req := &pb.GetIpamAdminScopeRequest{
		Name: a.id.String(),
	}
	ipamadminscopepb, err := a.gcpClient.GetIpamAdminScope(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting IpamAdminScope %q: %w", a.id, err)
	}

	a.actual = ipamadminscopepb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *IpamAdminScopeAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating IpamAdminScope", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := CloudNumberRegistryIpamAdminScopeSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	req := &pb.CreateIpamAdminScopeRequest{
		Parent:           a.id.ParentString(),
		IpamAdminScopeId: a.id.IpamAdminScope,
		IpamAdminScope:   resource,
	}
	op, err := a.gcpClient.CreateIpamAdminScope(ctx, req)
	if err != nil {
		return fmt.Errorf("creating IpamAdminScope %s: %w", a.id, err)
	}
	createdOp, err := a.waitForLRO(ctx, op)
	if err != nil {
		return fmt.Errorf("IpamAdminScope %s waiting creation: %w", a.id, err)
	}
	log.V(2).Info("successfully created IpamAdminScope", "name", a.id)

	var created pb.IpamAdminScope
	if err := createdOp.GetResponse().UnmarshalTo(&created); err != nil {
		return fmt.Errorf("unmarshalling IpamAdminScope from LRO response: %w", err)
	}

	status := &krm.CloudNumberRegistryIpamAdminScopeStatus{}
	status.ObservedState = CloudNumberRegistryIpamAdminScopeObservedState_FromProto(mapCtx, &created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *IpamAdminScopeAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating IpamAdminScope", "name", a.id)

	resource, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		CloudNumberRegistryIpamAdminScopeSpec_FromProto,
		CloudNumberRegistryIpamAdminScopeSpec_ToProto,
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
		req := &pb.UpdateIpamAdminScopeRequest{
			UpdateMask:     updateMask,
			IpamAdminScope: resource,
		}
		op, err := a.gcpClient.UpdateIpamAdminScope(ctx, req)
		if err != nil {
			return fmt.Errorf("updating IpamAdminScope %s: %w", a.id, err)
		}
		updatedOp, err := a.waitForLRO(ctx, op)
		if err != nil {
			return fmt.Errorf("IpamAdminScope %s waiting update: %w", a.id, err)
		}
		log.V(2).Info("successfully updated IpamAdminScope", "name", a.id)

		var updatedResource pb.IpamAdminScope
		if err := updatedOp.GetResponse().UnmarshalTo(&updatedResource); err != nil {
			return fmt.Errorf("unmarshalling IpamAdminScope from LRO response: %w", err)
		}
		updated = &updatedResource
	}

	status := &krm.CloudNumberRegistryIpamAdminScopeStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = CloudNumberRegistryIpamAdminScopeObservedState_FromProto(mapCtx, updated)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *IpamAdminScopeAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.CloudNumberRegistryIpamAdminScope{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(CloudNumberRegistryIpamAdminScopeSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.ProjectRef = &refsv1beta1.ProjectRef{External: a.id.Project}
	obj.Spec.Location = &a.id.Location
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.IpamAdminScope)
	u.SetGroupVersionKind(krm.CloudNumberRegistryIpamAdminScopeGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *IpamAdminScopeAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting IpamAdminScope", "name", a.id)

	req := &pb.DeleteIpamAdminScopeRequest{
		Name: a.id.String(),
	}
	op, err := a.gcpClient.DeleteIpamAdminScope(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			log.V(2).Info("skipping delete for non-existent IpamAdminScope, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting IpamAdminScope %s: %w", a.id, err)
	}
	_, err = a.waitForLRO(ctx, op)
	if err != nil {
		if direct.IsNotFound(err) || strings.Contains(err.Error(), "missing \"value\" field") {
			return true, nil
		}
		return false, fmt.Errorf("waiting delete IpamAdminScope %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted IpamAdminScope", "name", a.id)
	return true, nil
}

func (a *IpamAdminScopeAdapter) waitForLRO(ctx context.Context, op *longrunningpb.Operation) (*longrunningpb.Operation, error) {
	pollInterval := 1 * time.Second
	return common.WaitForOperation(ctx, pollInterval, func(op *longrunningpb.Operation) (bool, error) {
		if !op.Done {
			return false, nil
		}
		if errProto := op.GetError(); errProto != nil {
			return true, fmt.Errorf("operation %s failed: %s (code %d)", op.Name, errProto.GetMessage(), errProto.GetCode())
		}
		return true, nil
	}, func() (*longrunningpb.Operation, error) {
		return a.operationsClient.GetOperation(ctx, &longrunningpb.GetOperationRequest{Name: op.Name})
	})
}
