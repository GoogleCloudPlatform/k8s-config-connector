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

package healthcare

import (
	"context"
	"fmt"
	"strings"
	"time"

	api "google.golang.org/api/healthcare/v1"
	"google.golang.org/api/option"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/healthcare/v1alpha1"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/diffs"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/mappers"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
)

func init() {
	registry.RegisterModel(krm.HealthcareDatasetGVK, NewDatasetModel)
}

func NewDatasetModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &datasetModel{config: *config}, nil
}

var _ directbase.Model = &datasetModel{}

type datasetModel struct {
	config config.ControllerConfig
}

func (m *datasetModel) client(ctx context.Context) (*api.Service, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := api.NewService(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building healthcare client: %w", err)
	}
	return gcpClient, nil
}

func (m *datasetModel) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.HealthcareDataset{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}

	if err := common.NormalizeReferences(ctx, reader, obj, nil); err != nil {
		return nil, fmt.Errorf("normalizing references: %w", err)
	}

	idVal, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	id, ok := idVal.(*krm.HealthcareDatasetIdentity)
	if !ok {
		return nil, fmt.Errorf("unexpected identity type: %T", idVal)
	}

	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}

	return &DatasetAdapter{
		id:        id,
		gcpClient: gcpClient,
		desired:   obj,
	}, nil
}

func (m *datasetModel) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	id := &krm.HealthcareDatasetIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &DatasetAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}

type DatasetAdapter struct {
	id        *krm.HealthcareDatasetIdentity
	gcpClient *api.Service
	desired   *krm.HealthcareDataset
	actual    *api.Dataset
}

var _ directbase.Adapter = &DatasetAdapter{}

func (a *DatasetAdapter) buildDesired(ctx context.Context) (*api.Dataset, error) {
	mapCtx := &direct.MapContext{}
	desired := HealthcareDatasetSpec_ToAPI(mapCtx, &a.desired.Spec)
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}

	return desired, nil
}

func (a *DatasetAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting HealthcareDataset", "name", a.id.String())

	actual, err := a.gcpClient.Projects.Locations.Datasets.Get(a.id.String()).Context(ctx).Do()
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting HealthcareDataset %q from GCP: %w", a.id.String(), err)
	}
	a.actual = actual
	return true, nil
}

func (a *DatasetAdapter) waitForOperation(ctx context.Context, op *api.Operation) error {
	if op.Done {
		if op.Error != nil {
			return fmt.Errorf("operation failed: %v", op.Error.Message)
		}
		return nil
	}

	_, err := common.WaitForOperation(ctx, 2*time.Second, func(current *api.Operation) (bool, error) {
		if !current.Done {
			return false, nil
		}
		if current.Error != nil {
			return true, fmt.Errorf("operation failed: %v", current.Error.Message)
		}
		return true, nil
	}, func() (*api.Operation, error) {
		return a.gcpClient.Projects.Locations.Datasets.Operations.Get(op.Name).Context(ctx).Do()
	})
	return err
}

func (a *DatasetAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating HealthcareDataset", "name", a.id.String())

	desired, err := a.buildDesired(ctx)
	if err != nil {
		return err
	}

	call := a.gcpClient.Projects.Locations.Datasets.Create(a.id.ParentString(), desired)
	if a.id.Dataset != "" {
		call.DatasetId(a.id.Dataset)
	}
	op, err := call.Context(ctx).Do()
	if err != nil {
		return fmt.Errorf("creating HealthcareDataset %q: %w", a.id.String(), err)
	}

	if err := a.waitForOperation(ctx, op); err != nil {
		return fmt.Errorf("waiting for creation of HealthcareDataset %q: %w", a.id.String(), err)
	}

	created, err := a.gcpClient.Projects.Locations.Datasets.Get(a.id.String()).Context(ctx).Do()
	if err != nil {
		return fmt.Errorf("getting created HealthcareDataset %q: %w", a.id.String(), err)
	}

	log.V(2).Info("successfully created HealthcareDataset", "name", a.id.String())

	return a.updateStatus(ctx, createOp, created)
}

func (a *DatasetAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating HealthcareDataset", "name", a.id.String())

	u := updateOp.GetUnstructured()
	desired, err := a.buildDesired(ctx)
	if err != nil {
		return err
	}

	diffResults, updatePaths, err := compareDataset(ctx, a.actual, desired)
	if err != nil {
		return err
	}

	latest := a.actual
	if !diffResults.HasDiff() {
		log.V(2).Info("no field needs update", "name", a.id.String())
	} else {
		log.V(2).Info("fields need update", "name", a.id.String())

		diffResults.Object = u
		structuredreporting.ReportDiff(ctx, diffResults)

		patch := &api.Dataset{}
		for _, path := range updatePaths {
			switch path {
			case "timeZone":
				patch.TimeZone = desired.TimeZone
				if patch.TimeZone == "" {
					patch.ForceSendFields = append(patch.ForceSendFields, "TimeZone")
				}
			default:
				return fmt.Errorf("unsupported update field %q", path)
			}
		}

		updateMask := strings.Join(updatePaths, ",")
		updated, err := a.gcpClient.Projects.Locations.Datasets.Patch(a.id.String(), patch).
			UpdateMask(updateMask).Context(ctx).Do()
		if err != nil {
			return fmt.Errorf("updating HealthcareDataset %q: %w", a.id.String(), err)
		}
		log.V(2).Info("successfully updated HealthcareDataset", "name", a.id.String())
		latest = updated
	}

	return a.updateStatus(ctx, updateOp, latest)
}

func compareDataset(ctx context.Context, actual, desired *api.Dataset) (*structuredreporting.Diff, []string, error) {
	maskedActual, err := mappers.OnlySpecFields(actual, HealthcareDatasetSpec_FromAPI, HealthcareDatasetSpec_ToAPI)
	if err != nil {
		return nil, nil, err
	}

	clonedDesired := common.DeepCopy(desired)
	if clonedDesired.TimeZone == "" {
		clonedDesired.TimeZone = "UTC"
	}

	return diffs.GoogleAPI.Diff(ctx, maskedActual, clonedDesired)
}

func (a *DatasetAdapter) updateStatus(ctx context.Context, op directbase.Operation, latest *api.Dataset) error {
	mapCtx := &direct.MapContext{}
	status := HealthcareDatasetStatus_FromAPI(mapCtx, latest)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	if latest.Name != "" {
		status.SelfLink = direct.LazyPtr(latest.Name)
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return op.UpdateStatus(ctx, status, nil)
}

func (a *DatasetAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}

	obj := &krm.HealthcareDataset{}
	mapCtx := &direct.MapContext{}
	spec := HealthcareDatasetSpec_FromAPI(mapCtx, a.actual)
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	spec.Location = a.id.Location
	spec.ProjectRef = refs.ProjectRef{External: a.id.Project}
	spec.ResourceID = direct.LazyPtr(a.id.Dataset)
	obj.Spec = *spec
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u := &unstructured.Unstructured{Object: uObj}
	u.SetName(a.id.Dataset)
	u.SetGroupVersionKind(krm.HealthcareDatasetGVK)

	return u, nil
}

func (a *DatasetAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting HealthcareDataset", "name", a.id.String())

	_, err := a.gcpClient.Projects.Locations.Datasets.Delete(a.id.String()).Context(ctx).Do()
	if err != nil {
		if direct.IsNotFound(err) {
			return true, nil
		}
		return false, fmt.Errorf("deleting HealthcareDataset %q: %w", a.id.String(), err)
	}
	log.V(2).Info("successfully deleted HealthcareDataset", "name", a.id.String())

	return true, nil
}
