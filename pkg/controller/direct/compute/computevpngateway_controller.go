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
// proto.service: google.cloud.compute.v1.VpnGateways
// proto.message: google.cloud.compute.v1.VpnGateway
// crd.type: ComputeVPNGateway
// crd.version: v1beta1

package compute

import (
	"context"
	"fmt"

	compute "cloud.google.com/go/compute/apiv1"
	computepb "cloud.google.com/go/compute/apiv1/computepb"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
)

func init() {
	registry.RegisterModel(krm.ComputeVPNGatewayGVK, NewComputeVPNGatewayModel)
}

func NewComputeVPNGatewayModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &ComputeVPNGatewayModel{config: config}, nil
}

var _ directbase.Model = &ComputeVPNGatewayModel{}

type ComputeVPNGatewayModel struct {
	config *config.ControllerConfig
}

func (m *ComputeVPNGatewayModel) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.ComputeVPNGateway{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}

	id, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}

	gcpClient, err := newGCPClient(m.config)
	if err != nil {
		return nil, fmt.Errorf("building gcp client: %w", err)
	}
	client, err := gcpClient.newVpnGatewaysClient(ctx)
	if err != nil {
		return nil, err
	}

	if err := common.NormalizeReferences(ctx, reader, obj, nil); err != nil {
		return nil, fmt.Errorf("normalizing references: %w", err)
	}

	return &ComputeVPNGatewayAdapter{
		gcpClient: client,
		id:        id.(*krm.ComputeVPNGatewayIdentity),
		desired:   obj,
		reader:    reader,
	}, nil
}

func (m *ComputeVPNGatewayModel) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	id := &krm.ComputeVPNGatewayIdentity{}
	if err := id.FromExternal(url); err != nil {
		// Not recognized
		return nil, nil
	}

	gcpClient, err := newGCPClient(m.config)
	if err != nil {
		return nil, fmt.Errorf("building gcp client: %w", err)
	}
	client, err := gcpClient.newVpnGatewaysClient(ctx)
	if err != nil {
		return nil, err
	}

	return &ComputeVPNGatewayAdapter{
		gcpClient: client,
		id:        id,
	}, nil
}

type ComputeVPNGatewayAdapter struct {
	gcpClient *compute.VpnGatewaysClient
	id        *krm.ComputeVPNGatewayIdentity
	desired   *krm.ComputeVPNGateway
	actual    *computepb.VpnGateway
	reader    client.Reader
}

var _ directbase.Adapter = &ComputeVPNGatewayAdapter{}

func (a *ComputeVPNGatewayAdapter) get(ctx context.Context) (*computepb.VpnGateway, error) {
	req := &computepb.GetVpnGatewayRequest{
		Project:    a.id.Project,
		Region:     a.id.Region,
		VpnGateway: a.id.VpnGateway,
	}
	return a.gcpClient.Get(ctx, req)
}

func (a *ComputeVPNGatewayAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting ComputeVPNGateway", "name", a.id)

	actual, err := a.get(ctx)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting ComputeVPNGateway %q: %w", a.id, err)
	}

	a.actual = actual
	return true, nil
}

func (a *ComputeVPNGatewayAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating ComputeVPNGateway", "name", a.id)

	mapCtx := &direct.MapContext{}
	desired := ComputeVPNGatewaySpec_v1beta1_ToProto(mapCtx, &a.desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	desired.Name = direct.LazyPtr(a.id.VpnGateway)
	if desired.StackType == nil {
		desired.StackType = direct.LazyPtr("IPV4_ONLY")
	}

	req := &computepb.InsertVpnGatewayRequest{
		Project:            a.id.Project,
		Region:             a.id.Region,
		VpnGatewayResource: desired,
	}

	op, err := a.gcpClient.Insert(ctx, req)
	if err != nil {
		return fmt.Errorf("creating ComputeVPNGateway %s: %w", a.id.String(), err)
	}

	if !op.Done() {
		err = op.Wait(ctx)
		if err != nil {
			return fmt.Errorf("waiting ComputeVPNGateway %s create failed: %w", a.id.String(), err)
		}
	}
	log.V(2).Info("successfully created ComputeVPNGateway", "name", a.id)

	created, err := a.get(ctx)
	if err != nil {
		return fmt.Errorf("getting created ComputeVPNGateway %s: %w", a.id.String(), err)
	}

	return a.updateStatus(ctx, createOp, created)
}

func (a *ComputeVPNGatewayAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating ComputeVPNGateway", "name", a.id)

	diffs, err := compareComputeVPNGateway(ctx, &a.desired.Spec, a.actual)
	if err != nil {
		return err
	}

	if !diffs.HasDiff() {
		log.V(2).Info("no diff detected for ComputeVPNGateway", "name", a.id)
		return a.updateStatus(ctx, updateOp, a.actual)
	}

	diffs.Object = updateOp.GetUnstructured()
	structuredreporting.ReportDiff(ctx, diffs)

	return fmt.Errorf("ComputeVPNGateway %s is immutable and cannot be updated", a.id.String())
}

func (a *ComputeVPNGatewayAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.ComputeVPNGateway{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(ComputeVPNGatewaySpec_v1beta1_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}

	obj.Spec.Region = a.id.Region
	obj.Spec.ResourceID = direct.LazyPtr(a.id.VpnGateway)

	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.SetName(a.id.VpnGateway)
	u.SetGroupVersionKind(krm.ComputeVPNGatewayGVK)

	u.Object = uObj
	return u, nil
}

func (a *ComputeVPNGatewayAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting ComputeVPNGateway", "name", a.id)

	req := &computepb.DeleteVpnGatewayRequest{
		Project:    a.id.Project,
		Region:     a.id.Region,
		VpnGateway: a.id.VpnGateway,
	}

	op, err := a.gcpClient.Delete(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return true, nil
		}
		return false, fmt.Errorf("deleting ComputeVPNGateway %s: %w", a.id.String(), err)
	}

	if !op.Done() {
		err = op.Wait(ctx)
		if err != nil {
			if direct.IsNotFound(err) {
				return true, nil
			}
			return false, fmt.Errorf("waiting for deletion of ComputeVPNGateway %s: %w", a.id.String(), err)
		}
	}
	log.V(2).Info("successfully deleted ComputeVPNGateway", "name", a.id)

	return true, nil
}

func (a *ComputeVPNGatewayAdapter) updateStatus(ctx context.Context, op directbase.Operation, latest *computepb.VpnGateway) error {
	mapCtx := &direct.MapContext{}
	status := ComputeVPNGatewayStatus_v1beta1_FromProto(mapCtx, latest)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	return op.UpdateStatus(ctx, status, nil)
}

func compareComputeVPNGateway(ctx context.Context, desiredKRM *krm.ComputeVPNGatewaySpec, actual *computepb.VpnGateway) (*structuredreporting.Diff, error) {
	mapCtx := &direct.MapContext{}
	normalize := func(ctx context.Context, pb *computepb.VpnGateway) error {
		if err := common.NormalizeManagedComputeURIs(mapCtx, pb, ComputeVPNGatewaySpec_v1beta1_FromProto, ComputeVPNGatewaySpec_v1beta1_ToProto); err != nil {
			return err
		}
		if pb.Region != nil {
			*pb.Region = lastComponent(*pb.Region)
		}
		return nil
	}

	diffs, _, err := common.CompareBrownfieldSpec(
		ctx,
		desiredKRM,
		actual,
		ComputeVPNGatewaySpec_v1beta1_FromProto,
		ComputeVPNGatewaySpec_v1beta1_ToProto,
		normalize,
	)
	if err != nil {
		return nil, err
	}
	return diffs, nil
}
