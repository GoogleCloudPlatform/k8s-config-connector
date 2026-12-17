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
// krm.kind: RedisTokenAuthUser

package redis

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/redis/v1alpha1"
	redisv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/redis/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/redis/cluster/apiv1"
	clusterpb "cloud.google.com/go/redis/cluster/apiv1/clusterpb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.RedisTokenAuthUserGVK, NewTokenAuthUserModel)
}

func NewTokenAuthUserModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelTokenAuthUser{config: *config}, nil
}

var _ directbase.Model = &modelTokenAuthUser{}

type modelTokenAuthUser struct {
	config config.ControllerConfig
}

func (m *modelTokenAuthUser) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.RedisTokenAuthUser{}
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
	id := i.(*krm.RedisTokenAuthUserIdentity)

	// Get redis GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &TokenAuthUserAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelTokenAuthUser) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//redis.googleapis.com/") {
		return nil, nil
	}
	id := &krm.RedisTokenAuthUserIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &TokenAuthUserAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelTokenAuthUser) client(ctx context.Context) (*gcp.CloudRedisClusterClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewCloudRedisClusterRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building TokenAuthUser client: %w", err)
	}
	return gcpClient, err
}

type TokenAuthUserAdapter struct {
	id        *krm.RedisTokenAuthUserIdentity
	gcpClient *gcp.CloudRedisClusterClient
	desired   *krm.RedisTokenAuthUser
	actual    *clusterpb.TokenAuthUser
}

var _ directbase.Adapter = &TokenAuthUserAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *TokenAuthUserAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting TokenAuthUser", "name", a.id)

	req := &clusterpb.GetTokenAuthUserRequest{
		Name: a.id.String(),
	}
	tokenauthuserpb, err := a.gcpClient.GetTokenAuthUser(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting TokenAuthUser %q: %w", a.id, err)
	}

	a.actual = tokenauthuserpb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *TokenAuthUserAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating TokenAuthUser", "name", a.id)

	req := &clusterpb.AddTokenAuthUserRequest{
		Cluster:       a.id.ParentString(),
		TokenAuthUser: a.id.TokenAuthUser,
	}
	op, err := a.gcpClient.AddTokenAuthUser(ctx, req)
	if err != nil {
		return fmt.Errorf("creating TokenAuthUser %s: %w", a.id, err)
	}
	log.V(2).Info("waiting for TokenAuthUser creation", "name", a.id)
	if _, err := op.Wait(ctx); err != nil {
		return fmt.Errorf("waiting for TokenAuthUser %s creation: %w", a.id, err)
	}
	log.V(2).Info("successfully created TokenAuthUser", "name", a.id)

	created, err := a.gcpClient.GetTokenAuthUser(ctx, &clusterpb.GetTokenAuthUserRequest{
		Name: a.id.String(),
	})
	if err != nil {
		return fmt.Errorf("getting TokenAuthUser %s after creation: %w", a.id, err)
	}

	status := &krm.RedisTokenAuthUserStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = RedisTokenAuthUserObservedState_v1alpha1_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *TokenAuthUserAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating TokenAuthUser", "name", a.id)

	_, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		RedisTokenAuthUserSpec_v1alpha1_FromProto,
		RedisTokenAuthUserSpec_v1alpha1_ToProto,
		nil,
	)
	if err != nil {
		return err
	}
	if report.HasDiff() {
		report.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, report)
		return fmt.Errorf("updating RedisTokenAuthUser is not supported, fields modified: %v", updateMask.Paths)
	}

	status := &krm.RedisTokenAuthUserStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = RedisTokenAuthUserObservedState_v1alpha1_FromProto(mapCtx, a.actual)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *TokenAuthUserAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.RedisTokenAuthUser{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(RedisTokenAuthUserSpec_v1alpha1_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.ParentRef = &redisv1beta1.RedisClusterRef{External: a.id.ParentString()}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.RedisTokenAuthUserGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *TokenAuthUserAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting TokenAuthUser", "name", a.id)

	req := &clusterpb.DeleteTokenAuthUserRequest{
		Name: a.id.String(),
	}
	op, err := a.gcpClient.DeleteTokenAuthUser(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent TokenAuthUser, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting TokenAuthUser %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted TokenAuthUser", "name", a.id)
	err = op.Wait(ctx)
	if err != nil {
		if direct.IsNotFound(err) || strings.Contains(err.Error(), "missing \"value\" field") {
			return true, nil
		}
		return false, fmt.Errorf("waiting delete TokenAuthUser %s: %w", a.id, err)
	}
	return true, nil
}
