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
// krm.group: aiplatform.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: AIPlatformNasJob

package aiplatform

import (
	"context"
	"fmt"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/aiplatform/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	gcp "cloud.google.com/go/aiplatform/apiv1"
	aiplatformpb "cloud.google.com/go/aiplatform/apiv1/aiplatformpb"
	"google.golang.org/api/option"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.AIPlatformNasJobGVK, NewNasJobModel)
}

func NewNasJobModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelNasJob{config: *config}, nil
}

var _ directbase.Model = &modelNasJob{}

type modelNasJob struct {
	config config.ControllerConfig
}

func (m *modelNasJob) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.AIPlatformNasJob{}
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
	id := i.(*krm.AIPlatformNasJobIdentity)

	// Get aiplatform GCP client
	gcpClient, err := m.client(ctx, id.Location)
	if err != nil {
		return nil, err
	}
	return &NasJobAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelNasJob) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//aiplatform.googleapis.com/") {
		return nil, nil
	}
	id := &krm.AIPlatformNasJobIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx, id.Location)
	if err != nil {
		return nil, err
	}
	return &NasJobAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}
func (m *modelNasJob) client(ctx context.Context, location string) (*gcp.JobClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.GRPCClientOptions()
	if err != nil {
		return nil, err
	}
	if location != "" && location != "global" {
		opts = append(opts, option.WithEndpoint(fmt.Sprintf("%s-aiplatform.googleapis.com:443", location)))
	}
	gcpClient, err := gcp.NewJobClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building NasJob client: %w", err)
	}
	return gcpClient, err
}

type NasJobAdapter struct {
	id        *krm.AIPlatformNasJobIdentity
	gcpClient *gcp.JobClient
	desired   *krm.AIPlatformNasJob
	actual    *aiplatformpb.NasJob
}

var _ directbase.Adapter = &NasJobAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *NasJobAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting NasJob", "name", a.id)
	if !a.id.HasIdentitySpecified() {
		return false, nil
	}

	req := &aiplatformpb.GetNasJobRequest{
		Name: a.id.String(),
	}
	nasjobpb, err := a.gcpClient.GetNasJob(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting NasJob %q: %w", a.id, err)
	}

	a.actual = nasjobpb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *NasJobAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating NasJob", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := AIPlatformNasJobSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	req := &aiplatformpb.CreateNasJobRequest{
		Parent: a.id.ParentString(),
		NasJob: resource,
	}
	created, err := a.gcpClient.CreateNasJob(ctx, req)
	if err != nil {
		return fmt.Errorf("creating NasJob %s: %w", a.id, err)
	}
	log.V(2).Info("successfully created NasJob", "name", a.id)

	status := &krm.AIPlatformNasJobStatus{}
	status.ObservedState = AIPlatformNasJobObservedState_FromProto(mapCtx, created)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	parsedID := &krm.AIPlatformNasJobIdentity{}
	if err := parsedID.FromExternal(created.Name); err != nil {
		return err
	}
	a.id.NasJob = parsedID.NasJob
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return createOp.UpdateStatus(ctx, status, nil)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *NasJobAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating NasJob", "name", a.id)

	_, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		AIPlatformNasJobSpec_FromProto,
		AIPlatformNasJobSpec_ToProto,
		nil,
	)
	if err != nil {
		return err
	}
	if report.HasDiff() {
		report.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, report)
		return fmt.Errorf("updating AIPlatformNasJob is not supported, fields modified: %v", updateMask.Paths)
	}

	status := &krm.AIPlatformNasJobStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = AIPlatformNasJobObservedState_FromProto(mapCtx, a.actual)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return updateOp.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *NasJobAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.AIPlatformNasJob{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(AIPlatformNasJobSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	expandNasJobSpecRefs(obj.Spec.NasJobSpec, a.id.Project, a.id.Location)
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.AIPlatformNasJobGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *NasJobAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting NasJob", "name", a.id)

	if !a.id.HasIdentitySpecified() {
		return true, nil
	}

	// 1. Check current job state before deleting
	getReq := &aiplatformpb.GetNasJobRequest{
		Name: a.id.String(),
	}
	actual, err := a.gcpClient.GetNasJob(ctx, getReq)
	if err != nil {
		if direct.IsNotFound(err) {
			return true, nil
		}
		return false, fmt.Errorf("getting NasJob before deletion %q: %w", a.id.String(), err)
	}

	// 2. If the state is not terminal, initiate cancellation and wait
	isTerminal := func(state aiplatformpb.JobState) bool {
		return state == aiplatformpb.JobState_JOB_STATE_SUCCEEDED ||
			state == aiplatformpb.JobState_JOB_STATE_FAILED ||
			state == aiplatformpb.JobState_JOB_STATE_CANCELLED
	}

	if !isTerminal(actual.State) {
		if actual.State != aiplatformpb.JobState_JOB_STATE_CANCELLING {
			log.V(2).Info("cancelling NasJob before deletion", "name", a.id.String(), "currentState", actual.State)
			cancelReq := &aiplatformpb.CancelNasJobRequest{
				Name: a.id.String(),
			}
			if err := a.gcpClient.CancelNasJob(ctx, cancelReq); err != nil {
				log.Error(err, "error cancelling NasJob", "name", a.id.String())
				return false, fmt.Errorf("cancelling NasJob %q: %w", a.id.String(), err)
			}
		}
		return false, fmt.Errorf("NasJob %q is in state %s; waiting for terminal state before deletion", a.id.String(), actual.State)
	}

	req := &aiplatformpb.DeleteNasJobRequest{
		Name: a.id.String(),
	}
	op, err := a.gcpClient.DeleteNasJob(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent NasJob, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting NasJob %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted NasJob", "name", a.id)
	err = op.Wait(ctx)
	if err != nil {
		if direct.IsNotFound(err) || strings.Contains(err.Error(), "missing \"value\" field") {
			return true, nil
		}
		return false, fmt.Errorf("waiting delete NasJob %s: %w", a.id, err)
	}
	return true, nil
}
