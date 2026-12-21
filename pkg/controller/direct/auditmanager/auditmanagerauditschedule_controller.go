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
// krm.group: auditmanager.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: AuditManagerAuditSchedule

package auditmanager

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/auditmanager/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/auditmanager/apiv1"
	auditmanagerpb "cloud.google.com/go/auditmanager/apiv1/auditmanagerpb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.AuditManagerAuditScheduleGVK, NewAuditScheduleModel)
}

func NewAuditScheduleModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelAuditSchedule{config: *config}, nil
}

var _ directbase.Model = &modelAuditSchedule{}

type modelAuditSchedule struct {
	config config.ControllerConfig
}

func (m *modelAuditSchedule) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.AuditManagerAuditSchedule{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}

	if err := common.NormalizeGreenfieldReferences(ctx, reader, obj, nil); err != nil {
		return nil, err
	}

	i, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	id := i.(*krm.AuditManagerAuditScheduleIdentity)

	// Get auditmanager GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &AuditScheduleAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelAuditSchedule) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//auditmanager.googleapis.com/") {
		return nil, nil
	}
	id := &krm.AuditManagerAuditScheduleIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &AuditScheduleAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelAuditSchedule) client(ctx context.Context) (*gcp.Client, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building AuditSchedule client: %w", err)
	}
	return gcpClient, err
}

type AuditScheduleAdapter struct {
	id        *krm.AuditManagerAuditScheduleIdentity
	gcpClient *gcp.Client
	desired   *krm.AuditManagerAuditSchedule
	actual    *auditmanagerpb.AuditSchedule
}

var _ directbase.Adapter = &AuditScheduleAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *AuditScheduleAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting AuditSchedule", "name", a.id)

	req := &auditmanagerpb.GetAuditScheduleRequest{
		Name: a.id.String(),
	}
	auditschedulepb, err := a.gcpClient.GetAuditSchedule(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting AuditSchedule %q: %w", a.id, err)
	}

	a.actual = auditschedulepb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *AuditScheduleAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating AuditSchedule", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := AuditManagerAuditScheduleSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	req := &auditmanagerpb.CreateAuditScheduleRequest{
		Parent:          a.id.ParentString(),
		AuditScheduleId: a.id.AuditSchedule,
		AuditSchedule:   resource,
	}
	created, err := a.gcpClient.CreateAuditSchedule(ctx, req)
	if err != nil {
		return fmt.Errorf("creating AuditSchedule %s: %w", a.id, err)
	}
	log.V(2).Info("successfully created AuditSchedule", "name", a.id)

	status := &krm.AuditManagerAuditScheduleStatus{}
	status.ObservedState = AuditManagerAuditScheduleObservedState_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *AuditScheduleAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating AuditSchedule", "name", a.id)

	normalize := func(ctx context.Context, pb *auditmanagerpb.AuditSchedule) error {
		// DisplayName is ignored by the GCP Audit Manager API on creation and updates.
		// Adopt actual's DisplayName during comparison so re-reconciliation does not falsely report diffs.
		if a.actual != nil {
			pb.DisplayName = a.actual.GetDisplayName()
		}
		return nil
	}

	resource, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		AuditManagerAuditScheduleSpec_FromProto,
		AuditManagerAuditScheduleSpec_ToProto,
		normalize,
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
		req := &auditmanagerpb.UpdateAuditScheduleRequest{
			UpdateMask:    updateMask,
			AuditSchedule: resource,
		}
		updated, err = a.gcpClient.UpdateAuditSchedule(ctx, req)
		if err != nil {
			return fmt.Errorf("updating AuditSchedule %s: %w", a.id, err)
		}
		log.V(2).Info("successfully updated AuditSchedule", "name", a.id)
	}

	status := &krm.AuditManagerAuditScheduleStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = AuditManagerAuditScheduleObservedState_FromProto(mapCtx, updated)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *AuditScheduleAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.AuditManagerAuditSchedule{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(AuditManagerAuditScheduleSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.AuditManagerAuditScheduleGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *AuditScheduleAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deletion not supported for AuditSchedule, removing finalizer without deleting GCP resource", "name", a.id)
	return true, nil
}
