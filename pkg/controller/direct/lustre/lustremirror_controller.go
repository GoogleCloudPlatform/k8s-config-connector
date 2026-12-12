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
// krm.group: lustre.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: LustreMirror

package lustre

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/lustre/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/label"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/lustre/apiv1"
	lustrepb "cloud.google.com/go/lustre/apiv1/lustrepb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.LustreMirrorGVK, NewMirrorModel)
}

func NewMirrorModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelMirror{config: *config}, nil
}

var _ directbase.Model = &modelMirror{}

type modelMirror struct {
	config config.ControllerConfig
}

func (m *modelMirror) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.LustreMirror{}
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
	id := i.(*krm.LustreMirrorIdentity)

	// Get lustre GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &MirrorAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelMirror) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//lustre.googleapis.com/") {
		return nil, nil
	}
	id := &krm.LustreMirrorIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &MirrorAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelMirror) client(ctx context.Context) (*gcp.Client, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building Mirror client: %w", err)
	}
	return gcpClient, err
}

type MirrorAdapter struct {
	id        *krm.LustreMirrorIdentity
	gcpClient *gcp.Client
	desired   *krm.LustreMirror
	actual    *lustrepb.Mirror
}

var _ directbase.Adapter = &MirrorAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *MirrorAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting Mirror", "name", a.id)

	req := &lustrepb.GetMirrorRequest{
		Name: a.id.String(),
	}
	mirrorpb, err := a.gcpClient.GetMirror(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting Mirror %q: %w", a.id, err)
	}

	a.actual = mirrorpb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *MirrorAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating Mirror", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := LustreMirrorSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	labels, err := label.GCPLabelsForUpdate(ctx, createOp.GetUnstructured(), nil)
	if err != nil {
		return fmt.Errorf("reconciling labels for Mirror %s: %w", a.id, err)
	}
	resource.Labels = labels

	req := &lustrepb.CreateMirrorRequest{
		Parent:   a.id.ParentString(),
		MirrorId: a.id.Mirror,
		Mirror:   resource,
	}
	op, err := a.gcpClient.CreateMirror(ctx, req)
	if err != nil {
		return fmt.Errorf("creating Mirror %s: %w", a.id, err)
	}
	created, err := op.Wait(ctx)
	if err != nil {
		if !isProtoResolutionError(err) {
			return fmt.Errorf("Mirror %s waiting creation: %w", a.id, err)
		}
		created, err = a.gcpClient.GetMirror(ctx, &lustrepb.GetMirrorRequest{Name: a.id.String()})
		if err != nil {
			return fmt.Errorf("getting Mirror %s after creation: %w", a.id, err)
		}
	}
	log.V(2).Info("successfully created Mirror", "name", a.id)

	status := &krm.LustreMirrorStatus{}
	status.ObservedState = LustreMirrorObservedState_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *MirrorAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating Mirror", "name", a.id)

	resource, report, updateMask, err := common.CompareGreenfieldSpecAndLabels(
		ctx,
		updateOp.GetUnstructured(),
		&a.desired.Spec,
		a.actual,
		"labels",
		LustreMirrorSpec_FromProto,
		LustreMirrorSpec_ToProto,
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
		req := &lustrepb.UpdateMirrorRequest{
			UpdateMask: updateMask,
			Mirror:     resource,
		}
		op, err := a.gcpClient.UpdateMirror(ctx, req)
		if err != nil {
			return fmt.Errorf("updating Mirror %s: %w", a.id, err)
		}
		updated, err = op.Wait(ctx)
		if err != nil {
			if !isProtoResolutionError(err) {
				return fmt.Errorf("Mirror %s waiting update: %w", a.id, err)
			}
			updated, err = a.gcpClient.GetMirror(ctx, &lustrepb.GetMirrorRequest{Name: a.id.String()})
			if err != nil {
				return fmt.Errorf("getting Mirror %s after update: %w", a.id, err)
			}
		}
		log.V(2).Info("successfully updated Mirror", "name", a.id)
	}

	status := &krm.LustreMirrorStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = LustreMirrorObservedState_FromProto(mapCtx, updated)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *MirrorAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.LustreMirror{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(LustreMirrorSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.LustreMirrorGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *MirrorAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting Mirror", "name", a.id)

	req := &lustrepb.DeleteMirrorRequest{
		Name: a.id.String(),
	}
	op, err := a.gcpClient.DeleteMirror(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent Mirror, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting Mirror %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted Mirror", "name", a.id)
	err = op.Wait(ctx)
	if err != nil {
		if direct.IsNotFound(err) || strings.Contains(err.Error(), "missing \"value\" field") || isProtoResolutionError(err) {
			return true, nil
		}
		return false, fmt.Errorf("waiting delete Mirror %s: %w", a.id, err)
	}
	return true, nil
}

func isProtoResolutionError(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return strings.Contains(s, "unable to resolve") || strings.Contains(s, "v1main")
}
