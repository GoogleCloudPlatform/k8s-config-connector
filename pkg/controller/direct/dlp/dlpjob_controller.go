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
// krm.group: dlp.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: DLPJob

package dlp

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/dlp/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/dlp/apiv2"
	dlppb "cloud.google.com/go/dlp/apiv2/dlppb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.DLPJobGVK, NewDlpJobModel)
}

func NewDlpJobModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelDlpJob{config: *config}, nil
}

var _ directbase.Model = &modelDlpJob{}

type modelDlpJob struct {
	config config.ControllerConfig
}

func (m *modelDlpJob) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.DLPJob{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}
	i, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	id := i.(*krm.DLPJobIdentity)

	if err := common.NormalizeGreenfieldReferences(ctx, reader, obj, nil); err != nil {
		return nil, fmt.Errorf("normalizing references: %w", err)
	}

	// Get dlp GCP client
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &DlpJobAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelDlpJob) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//dlp.googleapis.com/") {
		return nil, nil
	}
	id := &krm.DLPJobIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &DlpJobAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelDlpJob) client(ctx context.Context) (*gcp.Client, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building DlpJob client: %w", err)
	}
	return gcpClient, err
}

type DlpJobAdapter struct {
	id        *krm.DLPJobIdentity
	gcpClient *gcp.Client
	desired   *krm.DLPJob
	actual    *dlppb.DlpJob
}

var _ directbase.Adapter = &DlpJobAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *DlpJobAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting DlpJob", "name", a.id)

	if a.id.DlpJob == "" {
		return false, nil
	}

	dlpJobName := a.id.DlpJob
	if !strings.HasPrefix(dlpJobName, "i-") && !strings.HasPrefix(dlpJobName, "r-") {
		dlpJobName = "i-" + dlpJobName
	}

	req := &dlppb.GetDlpJobRequest{
		Name: fmt.Sprintf("projects/%s/locations/%s/dlpJobs/%s", a.id.Project, a.id.Location, dlpJobName),
	}

	dlpjobpb, err := a.gcpClient.GetDlpJob(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) || strings.Contains(err.Error(), "Invalid path:") {
			return false, nil
		}
		return false, fmt.Errorf("getting DlpJob %q: %w", a.id, err)
	}

	a.actual = dlpjobpb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *DlpJobAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating DlpJob", "name", a.id)
	mapCtx := &direct.MapContext{}

	req := &dlppb.CreateDlpJobRequest{
		Parent: a.id.ParentString(),
		JobId:  a.id.DlpJob,
	}
	if a.desired.Spec.InspectDetails != nil && a.desired.Spec.InspectDetails.RequestedOptions != nil && a.desired.Spec.InspectDetails.RequestedOptions.JobConfig != nil {
		req.Job = &dlppb.CreateDlpJobRequest_InspectJob{
			InspectJob: InspectJobConfig_ToProto(mapCtx, a.desired.Spec.InspectDetails.RequestedOptions.JobConfig),
		}
	} else if a.desired.Spec.RiskDetails != nil && a.desired.Spec.RiskDetails.RequestedOptions != nil && a.desired.Spec.RiskDetails.RequestedOptions.JobConfig != nil {
		req.Job = &dlppb.CreateDlpJobRequest_RiskJob{
			RiskJob: RiskAnalysisJobConfig_ToProto(mapCtx, a.desired.Spec.RiskDetails.RequestedOptions.JobConfig),
		}
	}
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	created, err := a.gcpClient.CreateDlpJob(ctx, req)
	if err != nil {
		return fmt.Errorf("creating DlpJob %s: %w", a.id, err)
	}
	log.V(2).Info("successfully created DlpJob", "name", a.id)

	status := &krm.DLPJobStatus{}
	status.ObservedState = DLPJobObservedState_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(created.Name)
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *DlpJobAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating DlpJob", "name", a.id)

	_, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		DLPJobSpec_FromProto,
		DLPJobSpec_ToProto,
		nil,
	)
	if err != nil {
		return err
	}
	if report.HasDiff() {
		report.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, report)
		return fmt.Errorf("updating DLPJob is not supported, fields modified: %v", updateMask.Paths)
	}

	status := &krm.DLPJobStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = DLPJobObservedState_FromProto(mapCtx, a.actual)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *DlpJobAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.DLPJob{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(DLPJobSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.DLPJobGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *DlpJobAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting DlpJob", "name", a.id)

	if a.id.DlpJob == "" {
		return true, nil
	}

	dlpJobName := a.id.DlpJob
	if !strings.HasPrefix(dlpJobName, "i-") && !strings.HasPrefix(dlpJobName, "r-") {
		dlpJobName = "i-" + dlpJobName
	}

	req := &dlppb.DeleteDlpJobRequest{
		Name: fmt.Sprintf("projects/%s/locations/%s/dlpJobs/%s", a.id.Project, a.id.Location, dlpJobName),
	}
	err := a.gcpClient.DeleteDlpJob(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) || strings.Contains(err.Error(), "Invalid path:") {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent DlpJob, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting DlpJob %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted DlpJob", "name", a.id)
	return true, nil
}
