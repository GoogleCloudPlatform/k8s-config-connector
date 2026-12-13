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
// krm.group: memorystore.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: MemorystoreAuthToken

package memorystore

import (
	"context"
	"errors"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/memorystore/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/memorystore/apiv1"
	memorystorepb "cloud.google.com/go/memorystore/apiv1/memorystorepb"
	"google.golang.org/api/iterator"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.MemorystoreAuthTokenGVK, NewAuthTokenModel)
}

func NewAuthTokenModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelAuthToken{config: *config}, nil
}

var _ directbase.Model = &modelAuthToken{}

type modelAuthToken struct {
	config config.ControllerConfig
}

func (m *modelAuthToken) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.MemorystoreAuthToken{}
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
	id := i.(*krm.MemorystoreAuthTokenIdentity)

	// Get memorystore GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &AuthTokenAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelAuthToken) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//memorystore.googleapis.com/") {
		return nil, nil
	}
	id := &krm.MemorystoreAuthTokenIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &AuthTokenAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelAuthToken) client(ctx context.Context) (*gcp.Client, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building AuthToken client: %w", err)
	}
	return gcpClient, err
}

type AuthTokenAdapter struct {
	id        *krm.MemorystoreAuthTokenIdentity
	gcpClient *gcp.Client
	desired   *krm.MemorystoreAuthToken
	actual    *memorystorepb.AuthToken
}

var _ directbase.Adapter = &AuthTokenAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *AuthTokenAdapter) Find(ctx context.Context) (bool, error) {
	// Rule 2: Find() Pre-Check Guard
	if a.id.AuthToken == "" {
		return false, nil
	}

	log := klog.FromContext(ctx)
	log.V(2).Info("getting AuthToken", "name", a.id.String())

	req := &memorystorepb.GetAuthTokenRequest{
		Name: a.id.String(),
	}
	authtokenpb, err := a.gcpClient.GetAuthToken(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting AuthToken %q: %w", a.id.String(), err)
	}

	a.actual = authtokenpb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *AuthTokenAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating AuthToken", "name", a.id.String())

	// Rule 3: Create() implementation MUST NEVER set desiredpb.Name in the GCP request payload
	req := &memorystorepb.AddAuthTokenRequest{
		TokenAuthUser: a.id.ParentString(),
		AuthToken:     &memorystorepb.AuthToken{},
	}
	op, err := a.gcpClient.AddAuthToken(ctx, req)
	if err != nil {
		return fmt.Errorf("creating AuthToken %s: %w", a.id.ParentString(), err)
	}
	log.V(2).Info("waiting for AuthToken creation", "name", a.id.ParentString())
	if _, err := op.Wait(ctx); err != nil {
		return fmt.Errorf("waiting for AuthToken %s creation: %w", a.id.ParentString(), err)
	}
	log.V(2).Info("successfully created AuthToken", "name", a.id.ParentString())

	// List auth tokens for this user and pick the newest token
	var created *memorystorepb.AuthToken
	it := a.gcpClient.ListAuthTokens(ctx, &memorystorepb.ListAuthTokensRequest{
		Parent: a.id.ParentString(),
	})
	for {
		token, err := it.Next()
		if errors.Is(err, iterator.Done) {
			break
		}
		if err != nil {
			return fmt.Errorf("listing AuthTokens for %s: %w", a.id.ParentString(), err)
		}
		if created == nil || (token.GetCreateTime() != nil && created.GetCreateTime() != nil && token.GetCreateTime().AsTime().After(created.GetCreateTime().AsTime())) {
			created = token
		}
	}
	if created == nil {
		return fmt.Errorf("no AuthToken found for %s after creation", a.id.ParentString())
	}

	createdID := &krm.MemorystoreAuthTokenIdentity{}
	if err := createdID.FromExternal(created.GetName()); err != nil {
		return fmt.Errorf("parsing created resource name %q: %w", created.GetName(), err)
	}
	resourceID := createdID.AuthToken
	if a.desired.Spec.ResourceID == nil || *a.desired.Spec.ResourceID == "" {
		if err := createOp.SetSpecResourceID(ctx, resourceID); err != nil {
			return err
		}
	}
	a.id.AuthToken = resourceID
	a.actual = created

	return a.setStatus(ctx, createOp, created)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *AuthTokenAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating AuthToken", "name", a.id.String())

	_, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		MemorystoreAuthTokenSpec_FromProto,
		MemorystoreAuthTokenSpec_ToProto,
		nil,
	)
	if err != nil {
		return err
	}
	if report.HasDiff() {
		report.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, report)
		return fmt.Errorf("updating MemorystoreAuthToken is not supported, fields modified: %v", updateMask.Paths)
	}

	return a.setStatus(ctx, updateOp, a.actual)
}

func (a *AuthTokenAdapter) setStatus(ctx context.Context, op directbase.Operation, actual *memorystorepb.AuthToken) error {
	status := &krm.MemorystoreAuthTokenStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = MemorystoreAuthTokenObservedState_FromProto(mapCtx, actual)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(actual.GetName())
	return op.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *AuthTokenAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.MemorystoreAuthToken{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(MemorystoreAuthTokenSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.MemorystoreAuthTokenGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *AuthTokenAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	if a.id.AuthToken == "" {
		return true, nil
	}

	log := klog.FromContext(ctx)
	log.V(2).Info("deleting AuthToken", "name", a.id.String())

	req := &memorystorepb.DeleteAuthTokenRequest{
		Name: a.id.String(),
	}
	op, err := a.gcpClient.DeleteAuthToken(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent AuthToken, assuming it was already deleted", "name", a.id.String())
			return true, nil
		}
		return false, fmt.Errorf("deleting AuthToken %s: %w", a.id.String(), err)
	}
	log.V(2).Info("successfully deleted AuthToken", "name", a.id.String())
	err = op.Wait(ctx)
	if err != nil {
		if direct.IsNotFound(err) || strings.Contains(err.Error(), "missing \"value\" field") {
			return true, nil
		}
		return false, fmt.Errorf("waiting delete AuthToken %s: %w", a.id.String(), err)
	}
	return true, nil
}
