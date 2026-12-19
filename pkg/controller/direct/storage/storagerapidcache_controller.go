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
// krm.group: storage.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: StorageRapidCache

package storage

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/storage/v1alpha1"
	storagev1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/storage/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/storage/control/apiv2"
	controlpb "cloud.google.com/go/storage/control/apiv2/controlpb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.StorageRapidCacheGVK, NewRapidCacheModel)
}

func NewRapidCacheModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelRapidCache{config: *config}, nil
}

var _ directbase.Model = &modelRapidCache{}

type modelRapidCache struct {
	config config.ControllerConfig
}

func (m *modelRapidCache) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.StorageRapidCache{}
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
	id := i.(*krm.StorageRapidCacheIdentity)

	// Get storage GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &RapidCacheAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelRapidCache) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//storage.googleapis.com/") {
		return nil, nil
	}
	id := &krm.StorageRapidCacheIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &RapidCacheAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelRapidCache) client(ctx context.Context) (*gcp.StorageControlClient, error) {
	// StorageControl in GCP does not support REST ($alt=json query parameter rejected with 400),
	// so GRPC client is used.
	var opts []option.ClientOption
	opts, err := m.config.GRPCClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewStorageControlClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building RapidCache client: %w", err)
	}
	return gcpClient, err
}

type RapidCacheAdapter struct {
	id        *krm.StorageRapidCacheIdentity
	gcpClient *gcp.StorageControlClient
	desired   *krm.StorageRapidCache
	actual    *controlpb.RapidCache
}

var _ directbase.Adapter = &RapidCacheAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *RapidCacheAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting RapidCache", "name", a.id)
	if !a.id.HasIdentitySpecified() {
		return false, nil
	}

	req := &controlpb.GetRapidCacheRequest{
		Name: fmt.Sprintf("projects/_/buckets/%s/rapidCaches/%s", a.id.Bucket, a.id.RapidCache),
	}
	rapidcachepb, err := a.gcpClient.GetRapidCache(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting RapidCache %q: %w", a.id, err)
	}

	a.actual = rapidcachepb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *RapidCacheAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating RapidCache", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := StorageRapidCacheSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	req := &controlpb.CreateRapidCacheRequest{
		Parent:     fmt.Sprintf("projects/_/buckets/%s", a.id.Bucket),
		RapidCache: resource,
	}
	op, err := a.gcpClient.CreateRapidCache(ctx, req)
	if err != nil {
		return fmt.Errorf("creating RapidCache %s: %w", a.id, err)
	}
	created, err := op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("RapidCache %s waiting creation: %w", a.id, err)
	}
	log.V(2).Info("successfully created RapidCache", "name", a.id)

	parsedID := &krm.StorageRapidCacheIdentity{}
	if err := parsedID.FromExternal(created.GetName()); err != nil {
		return err
	}
	a.id.RapidCache = parsedID.RapidCache

	return a.setStatus(ctx, createOp, created)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *RapidCacheAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating RapidCache", "name", a.id)

	resource, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		StorageRapidCacheSpec_FromProto,
		StorageRapidCacheSpec_ToProto,
		nil,
	)
	if err != nil {
		return err
	}
	actual := a.actual
	if !report.HasDiff() {
		log.V(2).Info("no field needs update", "name", a.id)
	} else {
		report.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, report)
		resource.Name = fmt.Sprintf("projects/_/buckets/%s/rapidCaches/%s", a.id.Bucket, a.id.RapidCache)
		req := &controlpb.UpdateRapidCacheRequest{
			UpdateMask: updateMask,
			RapidCache: resource,
		}
		op, err := a.gcpClient.UpdateRapidCache(ctx, req)
		if err != nil {
			return fmt.Errorf("updating RapidCache %s: %w", a.id, err)
		}
		updated, err := op.Wait(ctx)
		if err != nil {
			return fmt.Errorf("RapidCache %s waiting update: %w", a.id, err)
		}
		log.V(2).Info("successfully updated RapidCache", "name", a.id)
		if updated != nil {
			actual = updated
		}
	}

	return a.setStatus(ctx, updateOp, actual)
}

func (a *RapidCacheAdapter) setStatus(ctx context.Context, op directbase.Operation, actual *controlpb.RapidCache) error {
	status := &krm.StorageRapidCacheStatus{}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	mapCtx := &direct.MapContext{}
	status.ObservedState = StorageRapidCacheObservedState_FromProto(mapCtx, actual)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	return op.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *RapidCacheAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.StorageRapidCache{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(StorageRapidCacheSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.ParentRef = &storagev1beta1.StorageBucketRef{
		External: a.id.ParentString(),
	}
	obj.Spec.ResourceID = direct.LazyPtr(a.id.RapidCache)
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.RapidCache)
	u.SetGroupVersionKind(krm.StorageRapidCacheGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *RapidCacheAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("attempting to disable (delete) RapidCache", "name", a.id)

	if !a.id.HasIdentitySpecified() {
		log.V(2).Info("RapidCache has no identity specified, assuming already deleted", "name", a.id)
		return true, nil
	}

	if a.actual != nil && strings.ToLower(a.actual.GetState()) == "disabled" {
		log.V(2).Info("RapidCache is already disabled", "name", a.id)
		return true, nil
	}

	req := &controlpb.DisableRapidCacheRequest{
		Name: fmt.Sprintf("projects/_/buckets/%s/rapidCaches/%s", a.id.Bucket, a.id.RapidCache),
	}
	op, err := a.gcpClient.DisableRapidCache(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			log.V(2).Info("RapidCache not found in GCP, assuming it was already deleted/disabled", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("disabling (deleting) RapidCache %s: %w", a.id, err)
	}
	if _, err := op.Wait(ctx); err != nil {
		if direct.IsNotFound(err) {
			return true, nil
		}
		return false, fmt.Errorf("waiting to disable RapidCache %s: %w", a.id, err)
	}
	log.V(2).Info("successfully disabled RapidCache", "name", a.id)
	return true, nil
}
