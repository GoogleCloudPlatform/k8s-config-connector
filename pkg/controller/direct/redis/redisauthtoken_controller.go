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
// krm.group: redis.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: RedisAuthToken

package redis

import (
	"context"
	"errors"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/redis/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/redis/cluster/apiv1"
	clusterpb "cloud.google.com/go/redis/cluster/apiv1/clusterpb"
	"google.golang.org/api/iterator"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.RedisAuthTokenGVK, NewAuthTokenModel)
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
	obj := &krm.RedisAuthToken{}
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
	id := i.(*krm.RedisAuthTokenIdentity)

	// Get redis GCP client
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
	if !strings.HasPrefix(url, "//redis.googleapis.com/") {
		return nil, nil
	}
	id := &krm.RedisAuthTokenIdentity{}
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
func (m *modelAuthToken) client(ctx context.Context) (*gcp.CloudRedisClusterClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewCloudRedisClusterRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building AuthToken client: %w", err)
	}
	return gcpClient, err
}

type AuthTokenAdapter struct {
	id        *krm.RedisAuthTokenIdentity
	gcpClient *gcp.CloudRedisClusterClient
	desired   *krm.RedisAuthToken
	actual    *clusterpb.AuthToken
}

var _ directbase.Adapter = &AuthTokenAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *AuthTokenAdapter) Find(ctx context.Context) (bool, error) {
	if a.id.AuthToken == "" {
		return false, nil
	}

	log := klog.FromContext(ctx)
	log.V(2).Info("getting AuthToken", "name", a.id)

	req := &clusterpb.GetAuthTokenRequest{
		Name: a.id.String(),
	}
	authtokenpb, err := a.gcpClient.GetAuthToken(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting AuthToken %q: %w", a.id, err)
	}

	a.actual = authtokenpb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *AuthTokenAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating AuthToken", "name", a.id)

	// Capture existing token names before AddAuthToken so we can detect the new service-generated token name
	beforeTokens := make(map[string]bool)
	it := a.gcpClient.ListAuthTokens(ctx, &clusterpb.ListAuthTokensRequest{
		Parent: a.id.ParentString(),
	})
	for {
		tok, err := it.Next()
		if errors.Is(err, iterator.Done) {
			break
		}
		if err != nil {
			return fmt.Errorf("listing existing AuthTokens for %s: %w", a.id.ParentString(), err)
		}
		beforeTokens[tok.GetName()] = true
	}

	req := &clusterpb.AddAuthTokenRequest{
		TokenAuthUser: a.id.ParentString(),
		AuthToken:     &clusterpb.AuthToken{},
	}
	op, err := a.gcpClient.AddAuthToken(ctx, req)
	if err != nil {
		return fmt.Errorf("creating AuthToken %s: %w", a.id, err)
	}
	log.V(2).Info("waiting for AuthToken creation", "name", a.id)
	if _, err := op.Wait(ctx); err != nil {
		return fmt.Errorf("waiting for AuthToken %s creation: %w", a.id, err)
	}
	log.V(2).Info("successfully created AuthToken", "name", a.id)

	var newlyCreated *clusterpb.AuthToken
	it = a.gcpClient.ListAuthTokens(ctx, &clusterpb.ListAuthTokensRequest{
		Parent: a.id.ParentString(),
	})
	for {
		tok, err := it.Next()
		if errors.Is(err, iterator.Done) {
			break
		}
		if err != nil {
			return fmt.Errorf("listing AuthTokens after creation for %s: %w", a.id.ParentString(), err)
		}
		if !beforeTokens[tok.GetName()] {
			newlyCreated = tok
			break
		}
	}
	if newlyCreated == nil {
		return fmt.Errorf("could not find newly created AuthToken for %s", a.id.ParentString())
	}

	if err := a.id.FromExternal(newlyCreated.GetName()); err != nil {
		return fmt.Errorf("parsing external name for newly created AuthToken: %w", err)
	}
	a.actual = newlyCreated

	status := &krm.RedisAuthTokenStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = RedisAuthTokenObservedState_v1alpha1_FromProto(mapCtx, newlyCreated)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *AuthTokenAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating AuthToken", "name", a.id)

	_, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		RedisAuthTokenSpec_v1alpha1_FromProto,
		RedisAuthTokenSpec_v1alpha1_ToProto,
		nil,
	)
	if err != nil {
		return err
	}
	if report.HasDiff() {
		report.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, report)
		return fmt.Errorf("updating RedisAuthToken is not supported, fields modified: %v", updateMask.Paths)
	}

	status := &krm.RedisAuthTokenStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = RedisAuthTokenObservedState_v1alpha1_FromProto(mapCtx, a.actual)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *AuthTokenAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.RedisAuthToken{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(RedisAuthTokenSpec_v1alpha1_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.ParentRef = &krm.RedisTokenAuthUserRef{External: a.id.ParentString()}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.RedisAuthTokenGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *AuthTokenAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting AuthToken", "name", a.id)

	req := &clusterpb.DeleteAuthTokenRequest{
		Name: a.id.String(),
	}
	op, err := a.gcpClient.DeleteAuthToken(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent AuthToken, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		// GCP enforces: "number of active auth tokens for tokenauthuser ... should be at least 2 before deletion".
		// When only 1 token remains, GCP does not allow deleting it individually; it will be automatically
		// removed when its parent TokenAuthUser is deleted.
		if strings.Contains(err.Error(), "should be at least 2 before deletion") {
			log.V(2).Info("last active AuthToken cannot be deleted individually; will be cleaned up with parent TokenAuthUser", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting AuthToken %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted AuthToken", "name", a.id)
	err = op.Wait(ctx)
	if err != nil {
		if direct.IsNotFound(err) || strings.Contains(err.Error(), "missing \"value\" field") {
			return true, nil
		}
		if strings.Contains(err.Error(), "should be at least 2 before deletion") {
			log.V(2).Info("last active AuthToken cannot be deleted individually; will be cleaned up with parent TokenAuthUser", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("waiting delete AuthToken %s: %w", a.id, err)
	}
	return true, nil
}
