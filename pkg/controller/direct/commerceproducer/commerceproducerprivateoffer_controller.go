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
// krm.group: commerceproducer.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: CommerceProducerPrivateOffer

package commerceproducer

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/commerceproducer/v1alpha1"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/commerceproducer/apiv1beta"
	commerceproducerpb "cloud.google.com/go/commerceproducer/apiv1beta/commerceproducerpb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.CommerceProducerPrivateOfferGVK, NewPrivateOfferModel)
}

func NewPrivateOfferModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelPrivateOffer{config: *config}, nil
}

var _ directbase.Model = &modelPrivateOffer{}

type modelPrivateOffer struct {
	config config.ControllerConfig
}

func (m *modelPrivateOffer) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.CommerceProducerPrivateOffer{}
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
	id := i.(*krm.CommerceProducerPrivateOfferIdentity)

	// Get commerceproducer GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &PrivateOfferAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelPrivateOffer) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//commerceproducer.googleapis.com/") {
		return nil, nil
	}
	id := &krm.CommerceProducerPrivateOfferIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &PrivateOfferAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelPrivateOffer) client(ctx context.Context) (*gcp.CommerceTransactionClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewCommerceTransactionRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building PrivateOffer client: %w", err)
	}
	return gcpClient, err
}

type PrivateOfferAdapter struct {
	id        *krm.CommerceProducerPrivateOfferIdentity
	gcpClient *gcp.CommerceTransactionClient
	desired   *krm.CommerceProducerPrivateOffer
	actual    *commerceproducerpb.PrivateOffer
}

var _ directbase.Adapter = &PrivateOfferAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *PrivateOfferAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting PrivateOffer", "name", a.id)

	if !a.id.HasIdentitySpecified() {
		return false, nil
	}

	req := &commerceproducerpb.GetPrivateOfferRequest{
		Name: a.id.String(),
	}
	privateofferpb, err := a.gcpClient.GetPrivateOffer(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting PrivateOffer %q: %w", a.id, err)
	}

	a.actual = privateofferpb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *PrivateOfferAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating PrivateOffer", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := CommerceProducerPrivateOfferSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	req := &commerceproducerpb.CreatePrivateOfferRequest{
		Parent:       a.id.ParentString(),
		PrivateOffer: resource,
	}
	created, err := a.gcpClient.CreatePrivateOffer(ctx, req)
	if err != nil {
		return fmt.Errorf("creating PrivateOffer %s: %w", a.id, err)
	}
	log.V(2).Info("successfully created PrivateOffer", "name", a.id)

	if err := a.id.FromExternal(created.Name); err != nil {
		return fmt.Errorf("parsing created PrivateOffer name %q: %w", created.Name, err)
	}

	status := &krm.CommerceProducerPrivateOfferStatus{}
	status.ObservedState = CommerceProducerPrivateOfferObservedState_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *PrivateOfferAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating PrivateOffer", "name", a.id)

	diffRes, err := common.CompareSpecifiedSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		CommerceProducerPrivateOfferSpec_FromProto,
		CommerceProducerPrivateOfferSpec_ToProto,
		nil,
	)
	if err != nil {
		return err
	}
	updated := a.actual
	if diffRes.Empty() {
		log.V(2).Info("no field needs update", "name", a.id)
	} else {
		diffRes.Diff.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, diffRes.Diff)
		diffRes.MergedDesired.Name = a.id.String()
		req := &commerceproducerpb.UpdatePrivateOfferRequest{
			UpdateMask:   diffRes.FieldMask,
			PrivateOffer: diffRes.MergedDesired,
		}
		updated, err = a.gcpClient.UpdatePrivateOffer(ctx, req)
		if err != nil {
			return fmt.Errorf("updating PrivateOffer %s: %w", a.id, err)
		}
		log.V(2).Info("successfully updated PrivateOffer", "name", a.id)
	}

	status := &krm.CommerceProducerPrivateOfferStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = CommerceProducerPrivateOfferObservedState_FromProto(mapCtx, updated)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *PrivateOfferAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.CommerceProducerPrivateOffer{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(CommerceProducerPrivateOfferSpec_FromProto(mapCtx, a.actual))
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
	u.SetName(a.id.PrivateOffer)
	u.SetGroupVersionKind(krm.CommerceProducerPrivateOfferGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *PrivateOfferAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting PrivateOffer", "name", a.id)

	if !a.id.HasIdentitySpecified() {
		return true, nil
	}

	req := &commerceproducerpb.DeletePrivateOfferRequest{
		Name: a.id.String(),
	}
	err := a.gcpClient.DeletePrivateOffer(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent PrivateOffer, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting PrivateOffer %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted PrivateOffer", "name", a.id)
	return true, nil
}
