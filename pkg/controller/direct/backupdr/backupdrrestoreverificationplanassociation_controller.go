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
// krm.group: backupdr.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: BackupDRRestoreVerificationPlanAssociation

package backupdr

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/backupdr/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/backupdr/apiv1"
	backupdrpb "cloud.google.com/go/backupdr/apiv1/backupdrpb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.BackupDRRestoreVerificationPlanAssociationGVK, NewRestoreVerificationPlanAssociationModel)
}

func NewRestoreVerificationPlanAssociationModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelRestoreVerificationPlanAssociation{config: *config}, nil
}

var _ directbase.Model = &modelRestoreVerificationPlanAssociation{}

type modelRestoreVerificationPlanAssociation struct {
	config config.ControllerConfig
}

func (m *modelRestoreVerificationPlanAssociation) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.BackupDRRestoreVerificationPlanAssociation{}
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
	id := i.(*krm.BackupDRRestoreVerificationPlanAssociationIdentity)

	// Get backupdr GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &RestoreVerificationPlanAssociationAdapter{
		id:            id,
		gcpClient:     gcpClient,
		desired:       obj,
		projectMapper: m.config.ProjectMapper,
	}, nil
}

func (m *modelRestoreVerificationPlanAssociation) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//backupdr.googleapis.com/") {
		return nil, nil
	}
	id := &krm.BackupDRRestoreVerificationPlanAssociationIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &RestoreVerificationPlanAssociationAdapter{
		id:            id,
		gcpClient:     gcpClient,
		projectMapper: m.config.ProjectMapper,
	}, nil
}

func (m *modelRestoreVerificationPlanAssociation) client(ctx context.Context) (*gcp.Client, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building RestoreVerificationPlanAssociation client: %w", err)
	}
	return gcpClient, err
}

type RestoreVerificationPlanAssociationAdapter struct {
	id            *krm.BackupDRRestoreVerificationPlanAssociationIdentity
	gcpClient     *gcp.Client
	desired       *krm.BackupDRRestoreVerificationPlanAssociation
	actual        *backupdrpb.RestoreVerificationPlanAssociation
	projectMapper *projects.ProjectMapper
}

var _ directbase.Adapter = &RestoreVerificationPlanAssociationAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *RestoreVerificationPlanAssociationAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting RestoreVerificationPlanAssociation", "name", a.id)

	req := &backupdrpb.GetRestoreVerificationPlanAssociationRequest{
		Name: a.id.String(),
	}
	actual, err := a.gcpClient.GetRestoreVerificationPlanAssociation(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting RestoreVerificationPlanAssociation %q: %w", a.id, err)
	}

	a.actual = actual
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *RestoreVerificationPlanAssociationAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating RestoreVerificationPlanAssociation", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := BackupDRRestoreVerificationPlanAssociationSpec_v1alpha1_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	req := &backupdrpb.CreateRestoreVerificationPlanAssociationRequest{
		Parent:                               a.id.ParentString(),
		RestoreVerificationPlanAssociationId: a.id.Association,
		RestoreVerificationPlanAssociation:   resource,
	}
	op, err := a.gcpClient.CreateRestoreVerificationPlanAssociation(ctx, req)
	if err != nil {
		return fmt.Errorf("creating RestoreVerificationPlanAssociation %s: %w", a.id, err)
	}
	created, err := op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("RestoreVerificationPlanAssociation %s waiting creation: %w", a.id, err)
	}
	log.V(2).Info("successfully created RestoreVerificationPlanAssociation", "name", a.id)

	status := &krm.BackupDRRestoreVerificationPlanAssociationStatus{}
	status.ObservedState = BackupDRRestoreVerificationPlanAssociationObservedState_v1alpha1_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *RestoreVerificationPlanAssociationAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating RestoreVerificationPlanAssociation", "name", a.id)

	normalize := func(ctx context.Context, p *backupdrpb.RestoreVerificationPlanAssociation) error {
		if a.projectMapper != nil && p.GetRestoreTemplate() != "" {
			normalized, err := a.projectMapper.ReplaceProjectNumberWithIDInLink(ctx, p.GetRestoreTemplate())
			if err != nil {
				return err
			}
			p.Association = &backupdrpb.RestoreVerificationPlanAssociation_RestoreTemplate{
				RestoreTemplate: normalized,
			}
		}
		return nil
	}

	_, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		BackupDRRestoreVerificationPlanAssociationSpec_v1alpha1_FromProto,
		BackupDRRestoreVerificationPlanAssociationSpec_v1alpha1_ToProto,
		normalize,
	)
	if err != nil {
		return err
	}
	if report.HasDiff() {
		report.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, report)
		return fmt.Errorf("updating BackupDRRestoreVerificationPlanAssociation is not supported, fields modified: %v", updateMask.Paths)
	}

	status := &krm.BackupDRRestoreVerificationPlanAssociationStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = BackupDRRestoreVerificationPlanAssociationObservedState_v1alpha1_FromProto(mapCtx, a.actual)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *RestoreVerificationPlanAssociationAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.BackupDRRestoreVerificationPlanAssociation{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(BackupDRRestoreVerificationPlanAssociationSpec_v1alpha1_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.ParentRef = &krm.BackupDRRestoreVerificationPlanRef{
		External: a.id.ParentString(),
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.Association)
	u.SetGroupVersionKind(krm.BackupDRRestoreVerificationPlanAssociationGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *RestoreVerificationPlanAssociationAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting RestoreVerificationPlanAssociation", "name", a.id)

	req := &backupdrpb.DeleteRestoreVerificationPlanAssociationRequest{
		Name: a.id.String(),
	}
	op, err := a.gcpClient.DeleteRestoreVerificationPlanAssociation(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent RestoreVerificationPlanAssociation, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting RestoreVerificationPlanAssociation %s: %w", a.id, err)
	}
	err = op.Wait(ctx)
	if err != nil {
		if direct.IsNotFound(err) || strings.Contains(err.Error(), "missing \"value\" field") {
			return true, nil
		}
		return false, fmt.Errorf("waiting delete RestoreVerificationPlanAssociation %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted RestoreVerificationPlanAssociation", "name", a.id)
	return true, nil
}
