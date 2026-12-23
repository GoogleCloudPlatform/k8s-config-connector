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

package networkservices

import (
	"context"
	"fmt"

	gcp "cloud.google.com/go/networkservices/apiv1"
	pb "cloud.google.com/go/networkservices/apiv1/networkservicespb"
	"google.golang.org/api/option"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"

	networksecurityv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/networksecurity/v1beta1"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/networkservices/v1beta1"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/export"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/label"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
)

func init() {
	registry.RegisterModel(krm.NetworkServicesEndpointPolicyGVK, NewNetworkServicesEndpointPolicyModel)
}

func NewNetworkServicesEndpointPolicyModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelNetworkServicesEndpointPolicy{config: *config}, nil
}

var _ directbase.Model = &modelNetworkServicesEndpointPolicy{}

type modelNetworkServicesEndpointPolicy struct {
	config config.ControllerConfig
}

func (m *modelNetworkServicesEndpointPolicy) client(ctx context.Context) (*gcp.Client, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building NetworkServicesEndpointPolicy client: %w", err)
	}
	return gcpClient, err
}

func (m *modelNetworkServicesEndpointPolicy) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.NetworkServicesEndpointPolicy{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}

	id, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	typedID := id.(*krm.NetworkServicesEndpointPolicyIdentity)

	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}

	return &NetworkServicesEndpointPolicyAdapter{
		id:        typedID,
		gcpClient: gcpClient,
		desired:   obj,
		reader:    reader,
	}, nil
}

func (m *modelNetworkServicesEndpointPolicy) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	id := &krm.NetworkServicesEndpointPolicyIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}

	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}

	return &NetworkServicesEndpointPolicyAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}

type NetworkServicesEndpointPolicyAdapter struct {
	id        *krm.NetworkServicesEndpointPolicyIdentity
	gcpClient *gcp.Client
	desired   *krm.NetworkServicesEndpointPolicy
	actual    *pb.EndpointPolicy
	reader    client.Reader
}

var _ directbase.Adapter = &NetworkServicesEndpointPolicyAdapter{}

func (a *NetworkServicesEndpointPolicyAdapter) normalizeReferences(ctx context.Context) error {
	if err := common.NormalizeReferences(ctx, a.reader, a.desired, nil); err != nil {
		return fmt.Errorf("normalizing references: %w", err)
	}

	if a.desired.Spec.AuthorizationPolicyRef != nil && a.desired.Spec.AuthorizationPolicyRef.External == "" {
		key := types.NamespacedName{
			Name:      a.desired.Spec.AuthorizationPolicyRef.Name,
			Namespace: a.desired.Spec.AuthorizationPolicyRef.Namespace,
		}
		if key.Namespace == "" {
			key.Namespace = a.desired.GetNamespace()
		}
		u := &unstructured.Unstructured{}
		u.SetGroupVersionKind(networksecurityv1beta1.NetworkSecurityAuthorizationPolicyGVK)
		if err := a.reader.Get(ctx, key, u); err != nil {
			if apierrors.IsNotFound(err) {
				return k8s.NewReferenceNotFoundError(u.GroupVersionKind(), key)
			}
			return fmt.Errorf("reading referenced %s %s: %w", u.GroupVersionKind(), key, err)
		}
		externalRef, _, _ := unstructured.NestedString(u.Object, "status", "externalRef")
		if externalRef == "" {
			resourceID, err := refsv1beta1.GetResourceID(u)
			if err != nil {
				return err
			}
			projectID, err := refsv1beta1.ResolveProjectID(ctx, a.reader, u)
			if err != nil {
				return err
			}
			location, err := refsv1beta1.GetLocation(u)
			if err != nil {
				return err
			}
			externalRef = fmt.Sprintf("projects/%s/locations/%s/authorizationPolicies/%s", projectID, location, resourceID)
		}
		a.desired.Spec.AuthorizationPolicyRef.External = externalRef
	}

	if a.desired.Spec.ClientTlsPolicyRef != nil && a.desired.Spec.ClientTlsPolicyRef.External == "" {
		ref := &networksecurityv1beta1.NetworkSecurityClientTLSPolicyRef{
			Name:      a.desired.Spec.ClientTlsPolicyRef.Name,
			Namespace: a.desired.Spec.ClientTlsPolicyRef.Namespace,
		}
		if err := ref.Normalize(ctx, a.reader, a.desired.GetNamespace()); err != nil {
			return fmt.Errorf("normalizing clientTlsPolicyRef: %w", err)
		}
		a.desired.Spec.ClientTlsPolicyRef.External = ref.External
	}

	if a.desired.Spec.ServerTlsPolicyRef != nil && a.desired.Spec.ServerTlsPolicyRef.External == "" {
		ref := &networksecurityv1beta1.NetworkSecurityServerTLSPolicyRef{
			Name:      a.desired.Spec.ServerTlsPolicyRef.Name,
			Namespace: a.desired.Spec.ServerTlsPolicyRef.Namespace,
		}
		if err := ref.Normalize(ctx, a.reader, a.desired.GetNamespace()); err != nil {
			return fmt.Errorf("normalizing serverTlsPolicyRef: %w", err)
		}
		a.desired.Spec.ServerTlsPolicyRef.External = ref.External
	}

	return nil
}

func (a *NetworkServicesEndpointPolicyAdapter) buildDesired(ctx context.Context, u *unstructured.Unstructured) (*pb.EndpointPolicy, error) {
	if err := a.normalizeReferences(ctx); err != nil {
		return nil, err
	}

	mapCtx := &direct.MapContext{}
	desired := NetworkServicesEndpointPolicySpec_ToProto(mapCtx, &a.desired.Spec)
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}

	desired.Name = a.id.String()
	desired.Labels = label.GCPLabels(u)

	return desired, nil
}

func (a *NetworkServicesEndpointPolicyAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting NetworkServicesEndpointPolicy", "name", a.id.String())

	req := &pb.GetEndpointPolicyRequest{
		Name: a.id.String(),
	}
	actual, err := a.gcpClient.GetEndpointPolicy(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting NetworkServicesEndpointPolicy %q: %w", a.id.String(), err)
	}
	a.actual = actual
	return true, nil
}

func (a *NetworkServicesEndpointPolicyAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating NetworkServicesEndpointPolicy", "name", a.id.String())

	u := createOp.GetUnstructured()
	desired, err := a.buildDesired(ctx, u)
	if err != nil {
		return err
	}

	req := &pb.CreateEndpointPolicyRequest{
		Parent:           a.id.ParentString(),
		EndpointPolicyId: a.id.EndpointPolicy,
		EndpointPolicy:   desired,
	}

	op, err := a.gcpClient.CreateEndpointPolicy(ctx, req)
	if err != nil {
		return fmt.Errorf("creating NetworkServicesEndpointPolicy %q: %w", a.id.String(), err)
	}

	latest, err := op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("waiting for NetworkServicesEndpointPolicy %q creation: %w", a.id.String(), err)
	}

	return a.updateStatus(ctx, createOp, latest)
}

func (a *NetworkServicesEndpointPolicyAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating NetworkServicesEndpointPolicy", "name", a.id.String())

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
		NetworkServicesEndpointPolicySpec_FromProto,
		NetworkServicesEndpointPolicySpec_ToProto,
		nil,
	)
	if err != nil {
		return fmt.Errorf("comparing %s: %w", a.id.String(), err)
	}

	latest := a.actual
	if updateMask != nil && len(updateMask.Paths) > 0 {
		structuredreporting.ReportDiff(ctx, diff)

		req := &pb.UpdateEndpointPolicyRequest{
			EndpointPolicy: desired,
			UpdateMask:     updateMask,
		}

		op, err := a.gcpClient.UpdateEndpointPolicy(ctx, req)
		if err != nil {
			return fmt.Errorf("updating NetworkServicesEndpointPolicy %q: %w", a.id.String(), err)
		}

		latest, err = op.Wait(ctx)
		if err != nil {
			return fmt.Errorf("waiting for NetworkServicesEndpointPolicy %q update: %w", a.id.String(), err)
		}
	}

	return a.updateStatus(ctx, updateOp, latest)
}

func (a *NetworkServicesEndpointPolicyAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	desired := &krm.NetworkServicesEndpointPolicy{}
	mapCtx := &direct.MapContext{}
	desired.Spec = direct.ValueOf(NetworkServicesEndpointPolicySpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}

	desired.Spec.Location = a.id.Location
	desired.Spec.ProjectRef = &krm.EndpointpolicyProjectRef{External: a.id.Project}

	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(desired)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.EndpointPolicy)
	u.SetGroupVersionKind(krm.NetworkServicesEndpointPolicyGVK)

	export.SetLabels(u, a.actual.Labels)

	return u, nil
}

func (a *NetworkServicesEndpointPolicyAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting NetworkServicesEndpointPolicy", "name", a.id.String())

	req := &pb.DeleteEndpointPolicyRequest{
		Name: a.id.String(),
	}

	op, err := a.gcpClient.DeleteEndpointPolicy(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return true, nil
		}
		return false, fmt.Errorf("deleting NetworkServicesEndpointPolicy %q: %w", a.id.String(), err)
	}

	if err := op.Wait(ctx); err != nil {
		return false, fmt.Errorf("waiting for NetworkServicesEndpointPolicy %q delete: %w", a.id.String(), err)
	}

	return true, nil
}

func (a *NetworkServicesEndpointPolicyAdapter) updateStatus(ctx context.Context, op directbase.Operation, latest *pb.EndpointPolicy) error {
	mapCtx := &direct.MapContext{}
	status := NetworkServicesEndpointPolicyStatus_FromProto(mapCtx, latest)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return op.UpdateStatus(ctx, status, nil)
}
