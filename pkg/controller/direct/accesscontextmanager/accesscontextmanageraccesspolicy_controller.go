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
// proto.service: google.identity.accesscontextmanager.v1.AccessContextManager
// crd.type: AccessContextManagerAccessPolicy
// crd.version: v1beta1

package accesscontextmanager

import (
	"context"
	"fmt"
	"strings"

	api "cloud.google.com/go/accesscontextmanager/apiv1"
	pb "cloud.google.com/go/accesscontextmanager/apiv1/accesscontextmanagerpb"
	"google.golang.org/api/option"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/accesscontextmanager/v1beta1"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
)

func init() {
	registry.RegisterModel(krm.AccessContextManagerAccessPolicyGVK, NewAccessContextManagerAccessPolicyModel)
}

func NewAccessContextManagerAccessPolicyModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &accessContextManagerAccessPolicyModel{config: *config}, nil
}

var _ directbase.Model = &accessContextManagerAccessPolicyModel{}

type accessContextManagerAccessPolicyModel struct {
	config config.ControllerConfig
}

func (m *accessContextManagerAccessPolicyModel) client(ctx context.Context) (*api.Client, error) {
	var opts []option.ClientOption

	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}

	gcpClient, err := api.NewRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building accesscontextmanager client: %w", err)
	}

	return gcpClient, nil
}

func (m *accessContextManagerAccessPolicyModel) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.AccessContextManagerAccessPolicy{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}

	// Always call common.NormalizeReferences to resolve references
	if err := common.NormalizeReferences(ctx, reader, obj, nil); err != nil {
		return nil, fmt.Errorf("normalizing references: %w", err)
	}

	resolvedID, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	id := resolvedID.(*krm.AccessContextManagerAccessPolicyIdentity)

	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}

	org, err := refs.ResolveOrganizationFromAnnotation(ctx, reader, obj)
	if err != nil {
		return nil, fmt.Errorf("resolving organization parent: %w", err)
	}
	organizationID := strings.TrimPrefix(org.OrganizationID, "organizations/")

	return &accessContextManagerAccessPolicyAdapter{
		gcpClient:      gcpClient,
		id:             id,
		desired:        obj,
		organizationID: organizationID,
		reader:         reader,
	}, nil
}

func (m *accessContextManagerAccessPolicyModel) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	id := &krm.AccessContextManagerAccessPolicyIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}

	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}

	return &accessContextManagerAccessPolicyAdapter{
		gcpClient: gcpClient,
		id:        id,
	}, nil
}

type accessContextManagerAccessPolicyAdapter struct {
	gcpClient      *api.Client
	id             *krm.AccessContextManagerAccessPolicyIdentity
	desired        *krm.AccessContextManagerAccessPolicy
	actual         *pb.AccessPolicy
	organizationID string
	reader         client.Reader
}

var _ directbase.Adapter = &accessContextManagerAccessPolicyAdapter{}

func (a *accessContextManagerAccessPolicyAdapter) Find(ctx context.Context) (bool, error) {
	// Rule 2: Find() Pre-Check Guard for service-generated ID
	if a.id.AccessPolicy == "" {
		return false, nil
	}

	log := klog.FromContext(ctx)
	log.V(2).Info("finding AccessContextManagerAccessPolicy", "name", a.id.String())

	req := &pb.GetAccessPolicyRequest{
		Name: a.id.String(),
	}
	actual, err := a.gcpClient.GetAccessPolicy(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting AccessContextManagerAccessPolicy %q: %w", a.id.String(), err)
	}

	a.actual = actual
	return true, nil
}

func (a *accessContextManagerAccessPolicyAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating AccessContextManagerAccessPolicy", "name", a.id.String())

	mapCtx := &direct.MapContext{}
	desiredpb := AccessContextManagerAccessPolicySpec_ToProto(mapCtx, &a.desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	// Rule 3: Create() implementation MUST NEVER set the desiredpb.Name in the GCP request payload
	desiredpb.Name = ""
	desiredpb.Parent = "organizations/" + a.organizationID

	opLRO, err := a.gcpClient.CreateAccessPolicy(ctx, desiredpb)
	if err != nil {
		return fmt.Errorf("creating AccessContextManagerAccessPolicy: %w", err)
	}

	created, err := opLRO.Wait(ctx)
	if err != nil {
		return fmt.Errorf("waiting for AccessContextManagerAccessPolicy creation: %w", err)
	}
	log.V(2).Info("successfully created AccessContextManagerAccessPolicy", "name", created.GetName())

	// Since the ID is server-generated, write it back to spec.resourceID if not set.
	createdID := &krm.AccessContextManagerAccessPolicyIdentity{}
	if err := createdID.FromExternal(created.GetName()); err != nil {
		return fmt.Errorf("parsing created resource name %q: %w", created.GetName(), err)
	}
	resourceID := createdID.AccessPolicy
	if a.desired.Spec.ResourceID == nil || *a.desired.Spec.ResourceID == "" {
		if err := createOp.SetSpecResourceID(ctx, resourceID); err != nil {
			return err
		}
	}
	a.id.AccessPolicy = resourceID
	a.actual = created

	return a.updateStatus(ctx, createOp, created)
}

func (a *accessContextManagerAccessPolicyAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating AccessContextManagerAccessPolicy", "name", a.id.String())

	diffs, updateMask, err := common.CompareBrownfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		AccessContextManagerAccessPolicySpec_FromProto,
		AccessContextManagerAccessPolicySpec_ToProto,
		nil,
	)
	if err != nil {
		return err
	}

	if !diffs.HasDiff() {
		log.V(2).Info("no diff detected for AccessContextManagerAccessPolicy", "name", a.id.String())
		return a.updateStatus(ctx, updateOp, a.actual)
	}

	diffs.Object = updateOp.GetUnstructured()
	structuredreporting.ReportDiff(ctx, diffs)

	mapCtx := &direct.MapContext{}
	desiredpb := AccessContextManagerAccessPolicySpec_ToProto(mapCtx, &a.desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	desiredpb.Name = a.id.String()

	if updateMask == nil || len(updateMask.Paths) == 0 {
		updateMask = &fieldmaskpb.FieldMask{Paths: []string{"title"}}
	}

	req := &pb.UpdateAccessPolicyRequest{
		Policy:     desiredpb,
		UpdateMask: updateMask,
	}

	opLRO, err := a.gcpClient.UpdateAccessPolicy(ctx, req)
	if err != nil {
		return fmt.Errorf("updating AccessContextManagerAccessPolicy %s: %w", a.id.String(), err)
	}

	latest, err := opLRO.Wait(ctx)
	if err != nil {
		return fmt.Errorf("waiting for AccessContextManagerAccessPolicy %s update: %w", a.id.String(), err)
	}
	log.V(2).Info("successfully updated AccessContextManagerAccessPolicy", "name", a.id.String())

	a.actual = latest
	return a.updateStatus(ctx, updateOp, latest)
}

func (a *accessContextManagerAccessPolicyAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.AccessContextManagerAccessPolicy{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(AccessContextManagerAccessPolicySpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.ResourceID = direct.LazyPtr(a.id.AccessPolicy)

	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.AccessPolicy)
	u.SetGroupVersionKind(krm.AccessContextManagerAccessPolicyGVK)
	if a.actual.Parent != "" {
		orgID := strings.TrimPrefix(a.actual.Parent, "organizations/")
		annotations := u.GetAnnotations()
		if annotations == nil {
			annotations = make(map[string]string)
		}
		annotations["cnrm.cloud.google.com/organization-id"] = orgID
		u.SetAnnotations(annotations)
	}
	return u, nil
}

func (a *accessContextManagerAccessPolicyAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting AccessContextManagerAccessPolicy", "name", a.id.String())

	if a.id.AccessPolicy == "" {
		return true, nil
	}

	req := &pb.DeleteAccessPolicyRequest{
		Name: a.id.String(),
	}
	opLRO, err := a.gcpClient.DeleteAccessPolicy(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return true, nil
		}
		return false, fmt.Errorf("deleting AccessContextManagerAccessPolicy %s: %w", a.id.String(), err)
	}

	if err := opLRO.Wait(ctx); err != nil {
		if direct.IsNotFound(err) {
			return true, nil
		}
		return false, fmt.Errorf("waiting for AccessContextManagerAccessPolicy %s deletion: %w", a.id.String(), err)
	}

	return true, nil
}

func (a *accessContextManagerAccessPolicyAdapter) updateStatus(ctx context.Context, op directbase.Operation, latest *pb.AccessPolicy) error {
	status := &krm.AccessContextManagerAccessPolicyStatus{}
	status.Name = a.id.AccessPolicy
	return op.UpdateStatus(ctx, status, nil)
}
