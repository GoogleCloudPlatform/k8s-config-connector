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
// krm.group: iam.cnrm.cloud.google.com
// krm.version: v1beta1
// krm.kind: IAMWorkforcePool

package iam

import (
	"context"
	"fmt"
	"strings"
	"time"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/iam/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/diffs"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/mappers"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	api "google.golang.org/api/iam/v1"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.IAMWorkforcePoolGVK, NewIAMWorkforcePoolModel)
}

func NewIAMWorkforcePoolModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelIAMWorkforcePool{config: *config}, nil
}

var _ directbase.Model = &modelIAMWorkforcePool{}

type modelIAMWorkforcePool struct {
	config config.ControllerConfig
}

func (m *modelIAMWorkforcePool) client(ctx context.Context) (*api.Service, error) {
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := api.NewService(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building IAM client: %w", err)
	}
	return gcpClient, nil
}

func (m *modelIAMWorkforcePool) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.IAMWorkforcePool{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}

	if err := common.NormalizeReferences(ctx, reader, obj, nil); err != nil {
		return nil, fmt.Errorf("normalizing references: %w", err)
	}

	i, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	id := i.(*krm.IAMWorkforcePoolIdentity)

	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}

	return &IAMWorkforcePoolAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *modelIAMWorkforcePool) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//iam.googleapis.com/") {
		return nil, nil
	}
	id := &krm.IAMWorkforcePoolIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &IAMWorkforcePoolAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}

type IAMWorkforcePoolAdapter struct {
	id        *krm.IAMWorkforcePoolIdentity
	gcpClient *api.Service
	desired   *krm.IAMWorkforcePool
	actual    *api.WorkforcePool
}

var _ directbase.Adapter = &IAMWorkforcePoolAdapter{}

func (a *IAMWorkforcePoolAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting IAMWorkforcePool", "name", a.id)

	pool, err := a.gcpClient.Locations.WorkforcePools.Get(a.id.String()).Context(ctx).Do()
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting IAMWorkforcePool %s: %w", a.id, err)
	}

	a.actual = pool
	return true, nil
}

func (a *IAMWorkforcePoolAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating IAMWorkforcePool", "name", a.id)

	mapCtx := &direct.MapContext{}
	pool := IAMWorkforcePoolSpec_ToAPI(mapCtx, &a.desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	if a.desired.Spec.OrganizationRef != nil {
		pool.Parent = a.desired.Spec.OrganizationRef.External
	}

	parent := a.id.ParentString()
	op, err := a.gcpClient.Locations.WorkforcePools.Create(parent, pool).
		WorkforcePoolId(a.id.WorkforcePool).
		Context(ctx).
		Do()
	if err != nil {
		return fmt.Errorf("creating IAMWorkforcePool %s: %w", a.id, err)
	}

	if err := a.waitForOp(ctx, op); err != nil {
		return fmt.Errorf("waiting for creation of IAMWorkforcePool %s: %w", a.id, err)
	}

	created, err := a.gcpClient.Locations.WorkforcePools.Get(a.id.String()).Context(ctx).Do()
	if err != nil {
		return fmt.Errorf("getting created IAMWorkforcePool %s: %w", a.id, err)
	}

	log.V(2).Info("successfully created IAMWorkforcePool", "name", a.id)
	return a.updateStatus(ctx, createOp, created)
}

func (a *IAMWorkforcePoolAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating IAMWorkforcePool", "name", a.id)

	mapCtx := &direct.MapContext{}
	desired := IAMWorkforcePoolSpec_ToAPI(mapCtx, &a.desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	maskedActual, err := mappers.OnlySpecFields(a.actual, IAMWorkforcePoolSpec_FromAPI, IAMWorkforcePoolSpec_ToAPI)
	if err != nil {
		return err
	}

	diffsReport, updatePaths, err := diffs.GoogleAPI.Diff(ctx, maskedActual, desired)
	if err != nil {
		return err
	}

	latest := a.actual

	if diffsReport.HasDiff() {
		structuredreporting.ReportDiff(ctx, diffsReport)

		patch := &api.WorkforcePool{}
		for _, path := range updatePaths {
			switch path {
			case "description":
				patch.Description = desired.Description
				patch.ForceSendFields = append(patch.ForceSendFields, "Description")
			case "disabled":
				patch.Disabled = desired.Disabled
				patch.ForceSendFields = append(patch.ForceSendFields, "Disabled")
			case "displayName":
				patch.DisplayName = desired.DisplayName
				patch.ForceSendFields = append(patch.ForceSendFields, "DisplayName")
			case "sessionDuration":
				patch.SessionDuration = desired.SessionDuration
				patch.ForceSendFields = append(patch.ForceSendFields, "SessionDuration")
			}
		}

		updateMask := strings.Join(updatePaths, ",")
		op, err := a.gcpClient.Locations.WorkforcePools.Patch(a.id.String(), patch).
			UpdateMask(updateMask).
			Context(ctx).
			Do()
		if err != nil {
			return fmt.Errorf("updating IAMWorkforcePool %s: %w", a.id, err)
		}

		if err := a.waitForOp(ctx, op); err != nil {
			return fmt.Errorf("waiting for update of IAMWorkforcePool %s: %w", a.id, err)
		}

		latest, err = a.gcpClient.Locations.WorkforcePools.Get(a.id.String()).Context(ctx).Do()
		if err != nil {
			return fmt.Errorf("getting updated IAMWorkforcePool %s: %w", a.id, err)
		}

		log.V(2).Info("successfully updated IAMWorkforcePool", "name", a.id)
	}

	return a.updateStatus(ctx, updateOp, latest)
}

func (a *IAMWorkforcePoolAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}

	obj := &krm.IAMWorkforcePool{}
	mapCtx := &direct.MapContext{}
	spec := IAMWorkforcePoolSpec_FromAPI(mapCtx, a.actual)
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec = *spec
	obj.Spec.Location = a.id.Location
	if a.actual.Parent != "" {
		obj.Spec.OrganizationRef = &krm.IAMWorkforcePoolOrganizationRef{
			External: a.actual.Parent,
		}
	}

	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u := &unstructured.Unstructured{Object: uObj}
	u.SetName(a.id.WorkforcePool)
	u.SetGroupVersionKind(krm.IAMWorkforcePoolGVK)

	return u, nil
}

func (a *IAMWorkforcePoolAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting IAMWorkforcePool", "name", a.id)

	op, err := a.gcpClient.Locations.WorkforcePools.Delete(a.id.String()).Context(ctx).Do()
	if err != nil {
		if direct.IsNotFound(err) {
			return true, nil
		}
		return false, fmt.Errorf("deleting IAMWorkforcePool %s: %w", a.id, err)
	}

	if err := a.waitForOp(ctx, op); err != nil {
		if direct.IsNotFound(err) {
			return true, nil
		}
		return false, fmt.Errorf("waiting for deletion of IAMWorkforcePool %s: %w", a.id, err)
	}

	log.V(2).Info("successfully deleted IAMWorkforcePool", "name", a.id)
	return true, nil
}

func (a *IAMWorkforcePoolAdapter) updateStatus(ctx context.Context, op directbase.Operation, latest *api.WorkforcePool) error {
	mapCtx := &direct.MapContext{}
	status := IAMWorkforcePoolStatus_FromAPI(mapCtx, latest)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	status.ExternalRef = direct.LazyPtr(a.id.String())
	status.SelfLink = direct.LazyPtr(a.id.String())

	return op.UpdateStatus(ctx, status, nil)
}

func (a *IAMWorkforcePoolAdapter) waitForOp(ctx context.Context, op *api.Operation) error {
	if op.Done {
		if op.Error != nil {
			return fmt.Errorf("operation failed: %v", op.Error.Message)
		}
		return nil
	}

	opsService := api.NewLocationsWorkforcePoolsOperationsService(a.gcpClient)
	return common.WaitForDoneOrTimeout(ctx, 2*time.Second, func() (bool, error) {
		current, err := opsService.Get(op.Name).Context(ctx).Do()
		if err != nil {
			if direct.IsNotFound(err) {
				return true, nil
			}
			return false, fmt.Errorf("getting operation %s: %w", op.Name, err)
		}
		if current.Done {
			if current.Error != nil {
				return true, fmt.Errorf("operation %s failed: %v", op.Name, current.Error.Message)
			}
			return true, nil
		}
		return false, nil
	})
}
