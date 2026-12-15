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

package bigquery

import (
	"context"
	"fmt"
	"maps"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/bigquery/v1alpha1"
	bigqueryv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/bigquery/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	"google.golang.org/api/bigquery/v2"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.BigQueryModelGVK, NewBigQueryModelModel)
}

func NewBigQueryModelModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &bigQueryModelModel{config: config}, nil
}

type bigQueryModelModel struct {
	config *config.ControllerConfig
}

var _ directbase.Model = &bigQueryModelModel{}

func (m *bigQueryModelModel) modelsService(ctx context.Context) (*bigquery.ModelsService, error) {
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpService, err := bigquery.NewService(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building BigQuery client: %w", err)
	}
	return gcpService.Models, nil
}

func (m *bigQueryModelModel) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.BigQueryModel{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}

	if err := common.NormalizeGreenfieldReferences(ctx, reader, obj, nil); err != nil {
		return nil, fmt.Errorf("normalizing references: %w", err)
	}

	rawID, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	id, ok := rawID.(*krm.BigQueryModelIdentity)
	if !ok {
		return nil, fmt.Errorf("unexpected identity type: %T", rawID)
	}

	service, err := m.modelsService(ctx)
	if err != nil {
		return nil, err
	}

	return &bigQueryModelAdapter{
		service: service,
		id:      id,
		desired: obj,
	}, nil
}

func (m *bigQueryModelModel) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	id := &krm.BigQueryModelIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	service, err := m.modelsService(ctx)
	if err != nil {
		return nil, err
	}
	return &bigQueryModelAdapter{
		service: service,
		id:      id,
	}, nil
}

type bigQueryModelAdapter struct {
	service *bigquery.ModelsService
	id      *krm.BigQueryModelIdentity
	desired *krm.BigQueryModel
	actual  *bigquery.Model
}

var _ directbase.Adapter = &bigQueryModelAdapter{}

func (a *bigQueryModelAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting BigQueryModel", "name", a.id.String())

	actual, err := a.service.Get(a.id.Project, a.id.Dataset, a.id.Model).Context(ctx).Do()
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting BigQueryModel %q: %w", a.id.String(), err)
	}

	a.actual = actual
	return true, nil
}

func (a *bigQueryModelAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	return fmt.Errorf("create not supported for %s: BigQuery models must be created before they can be managed by Config Connector (e.g. via BigQueryJob)", krm.BigQueryModelGVK)
}

func (a *bigQueryModelAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating BigQueryModel", "name", a.id.String())

	mapCtx := &direct.MapContext{}
	desired := BigQueryModelSpec_ToAPI(mapCtx, &a.desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	report := &structuredreporting.Diff{Object: updateOp.GetUnstructured()}
	diff, patchBody := computeModelPatch(a.actual, desired, report)

	if !diff {
		log.V(2).Info("no diff detected for BigQueryModel", "name", a.id.String())
		status := BigQueryModelStatus_FromAPI(mapCtx, a.actual)
		if mapCtx.Err() != nil {
			return mapCtx.Err()
		}
		status.ExternalRef = direct.LazyPtr(a.id.String())
		return setStatus(updateOp.GetUnstructured(), status)
	}

	structuredreporting.ReportDiff(ctx, report)

	updated, err := a.service.Patch(a.id.Project, a.id.Dataset, a.id.Model, patchBody).Context(ctx).Do()
	if err != nil {
		return fmt.Errorf("patching BigQueryModel %q: %w", a.id.String(), err)
	}

	status := BigQueryModelStatus_FromAPI(mapCtx, updated)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	status.ExternalRef = direct.LazyPtr(a.id.String())
	return setStatus(updateOp.GetUnstructured(), status)
}

func computeModelPatch(actual, desired *bigquery.Model, report *structuredreporting.Diff) (bool, *bigquery.Model) {
	diff := false
	patchBody := &bigquery.Model{}

	if actual.Description != desired.Description {
		if report != nil {
			report.AddField("description", actual.Description, desired.Description)
		}
		diff = true
		patchBody.Description = desired.Description
		if desired.Description == "" {
			patchBody.NullFields = append(patchBody.NullFields, "Description")
		}
	}

	if actual.FriendlyName != desired.FriendlyName {
		if report != nil {
			report.AddField("friendlyName", actual.FriendlyName, desired.FriendlyName)
		}
		diff = true
		patchBody.FriendlyName = desired.FriendlyName
		if desired.FriendlyName == "" {
			patchBody.NullFields = append(patchBody.NullFields, "FriendlyName")
		}
	}

	if !maps.Equal(actual.Labels, desired.Labels) {
		if report != nil {
			report.AddField("labels", actual.Labels, desired.Labels)
		}
		diff = true
		patchBody.Labels = desired.Labels
		if len(desired.Labels) == 0 {
			patchBody.ForceSendFields = append(patchBody.ForceSendFields, "Labels")
		}
	}

	if actual.ExpirationTime != desired.ExpirationTime {
		if report != nil {
			report.AddField("expirationTime", actual.ExpirationTime, desired.ExpirationTime)
		}
		diff = true
		patchBody.ExpirationTime = desired.ExpirationTime
		if desired.ExpirationTime == 0 {
			patchBody.NullFields = append(patchBody.NullFields, "ExpirationTime")
		}
	}

	actualKMS := ""
	if actual.EncryptionConfiguration != nil {
		actualKMS = actual.EncryptionConfiguration.KmsKeyName
	}
	desiredKMS := ""
	if desired.EncryptionConfiguration != nil {
		desiredKMS = desired.EncryptionConfiguration.KmsKeyName
	}
	// BigQuery only supports updating the KMS key on an already-encrypted model via Patch.
	// Reverting to Google-managed keys is not supported, and omitting encryptionConfiguration
	// from KRM must not trigger a diff loop for acquired CMEK models.
	if desiredKMS != "" && actualKMS != desiredKMS {
		if report != nil {
			report.AddField("encryptionConfiguration.kmsKeyRef", actualKMS, desiredKMS)
		}
		diff = true
		patchBody.EncryptionConfiguration = desired.EncryptionConfiguration
	}

	return diff, patchBody
}

func (a *bigQueryModelAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.BigQueryModel{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(BigQueryModelSpec_FromAPI(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.ParentRef = &bigqueryv1beta1.DatasetRef{
		External: fmt.Sprintf("projects/%s/datasets/%s", a.id.Project, a.id.Dataset),
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.Model)
	u.SetGroupVersionKind(krm.BigQueryModelGVK)

	status := BigQueryModelStatus_FromAPI(mapCtx, a.actual)
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	if err := setStatus(u, status); err != nil {
		return nil, err
	}

	return u, nil
}

func (a *bigQueryModelAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting BigQueryModel", "name", a.id.String())

	err := a.service.Delete(a.id.Project, a.id.Dataset, a.id.Model).Context(ctx).Do()
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("deleting BigQueryModel %q: %w", a.id.String(), err)
	}

	return true, nil
}
