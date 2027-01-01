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
// krm.group: sqladmin.cnrm.cloud.google.com
// krm.version: v1alpha1
// krm.kind: SQLAdminCustomerManagedCertificateConfig

package sqladmin

import (
	"context"
	"fmt"
	"strings"
	"time"

	gcp "cloud.google.com/go/sql/apiv1"
	sqlpb "cloud.google.com/go/sql/apiv1/sqlpb"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/sqladmin/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
	"github.com/googleapis/gax-go/v2"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.SQLAdminCustomerManagedCertificateConfigGVK, NewCustomerManagedCertificateConfigModel)
}

func NewCustomerManagedCertificateConfigModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelCustomerManagedCertificateConfig{config: *config}, nil
}

var _ directbase.Model = &modelCustomerManagedCertificateConfig{}

type modelCustomerManagedCertificateConfig struct {
	config config.ControllerConfig
}

func (m *modelCustomerManagedCertificateConfig) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.SQLAdminCustomerManagedCertificateConfig{}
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
	id := i.(*krm.SQLAdminCustomerManagedCertificateConfigIdentity)

	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	operationsClient, err := m.operationsClient(ctx)
	if err != nil {
		return nil, err
	}
	return &CustomerManagedCertificateConfigAdapter{
		id:               id,
		gcpClient:        gcpClient,
		operationsClient: operationsClient,
		desired:          obj,
	}, nil
}

func (m *modelCustomerManagedCertificateConfig) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//sqladmin.googleapis.com/") {
		return nil, nil
	}
	id := &krm.SQLAdminCustomerManagedCertificateConfigIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	operationsClient, err := m.operationsClient(ctx)
	if err != nil {
		return nil, err
	}
	return &CustomerManagedCertificateConfigAdapter{
		id:               id,
		gcpClient:        gcpClient,
		operationsClient: operationsClient,
	}, nil
}

func (m *modelCustomerManagedCertificateConfig) client(ctx context.Context) (*gcp.SqlSslCertsClient, error) {
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewSqlSslCertsRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building CustomerManagedCertificateConfig client: %w", err)
	}
	return gcpClient, nil
}

func (m *modelCustomerManagedCertificateConfig) operationsClient(ctx context.Context) (*gcp.SqlOperationsClient, error) {
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	operationsClient, err := gcp.NewSqlOperationsRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building operations client: %w", err)
	}
	return operationsClient, nil
}

type CustomerManagedCertificateConfigAdapter struct {
	id               *krm.SQLAdminCustomerManagedCertificateConfigIdentity
	gcpClient        *gcp.SqlSslCertsClient
	operationsClient *gcp.SqlOperationsClient
	desired          *krm.SQLAdminCustomerManagedCertificateConfig
	actual           *sqlpb.CustomerManagedCertificateConfig
}

var _ directbase.Adapter = &CustomerManagedCertificateConfigAdapter{}

func (a *CustomerManagedCertificateConfigAdapter) findActual(ctx context.Context) (*sqlpb.CustomerManagedCertificateConfig, error) {
	req := &sqlpb.ListCustomerManagedCertificatesRequest{
		Project:  a.id.Project,
		Instance: a.id.Instance,
	}
	resp, err := a.gcpClient.ListCustomerManagedCertificates(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("listing CustomerManagedCertificateConfig for instance %q: %w", a.id.Instance, err)
	}
	for _, cert := range resp.GetCustomerManagedCertificates() {
		if cert.GetBundle() == a.id.CustomerManagedCertificate {
			return cert, nil
		}
	}
	return nil, nil
}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *CustomerManagedCertificateConfigAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting CustomerManagedCertificateConfig", "name", a.id)

	actual, err := a.findActual(ctx)
	if err != nil {
		return false, err
	}
	if actual == nil {
		return false, nil
	}
	a.actual = actual
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *CustomerManagedCertificateConfigAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating CustomerManagedCertificateConfig", "name", a.id)

	mapCtx := &direct.MapContext{}
	desired := SQLAdminCustomerManagedCertificateConfigSpec_ToProto(mapCtx, &a.desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	req := &sqlpb.UpdateCustomerManagedCertificateRequest{
		Project:                          a.id.Project,
		Instance:                         a.id.Instance,
		CertificateBundle:                a.id.CustomerManagedCertificate,
		CustomerManagedCertificateConfig: desired,
		AllowMissing:                     true,
	}

	op, err := a.gcpClient.UpdateCustomerManagedCertificate(ctx, req)
	if err != nil {
		return fmt.Errorf("creating CustomerManagedCertificateConfig %s: %w", a.id, err)
	}

	if _, err := a.pollOperation(ctx, op); err != nil {
		return fmt.Errorf("waiting for create CustomerManagedCertificateConfig operation: %w", err)
	}

	actual, err := a.findActual(ctx)
	if err != nil {
		return fmt.Errorf("fetching created CustomerManagedCertificateConfig %s: %w", a.id, err)
	}
	if actual == nil {
		return fmt.Errorf("created CustomerManagedCertificateConfig %s not found after creation", a.id)
	}
	a.actual = actual

	return a.setStatus(ctx, createOp)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *CustomerManagedCertificateConfigAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating CustomerManagedCertificateConfig", "name", a.id)

	diffRes, err := common.CompareSpecifiedSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		SQLAdminCustomerManagedCertificateConfigSpec_FromProto,
		SQLAdminCustomerManagedCertificateConfigSpec_ToProto,
		nil,
	)
	if err != nil {
		return err
	}

	if !diffRes.Empty() {
		diffRes.Diff.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, diffRes.Diff)

		mergedDesired := diffRes.MergedDesired

		req := &sqlpb.UpdateCustomerManagedCertificateRequest{
			Project:                          a.id.Project,
			Instance:                         a.id.Instance,
			CertificateBundle:                a.id.CustomerManagedCertificate,
			CustomerManagedCertificateConfig: mergedDesired,
			UpdateMask:                       diffRes.FieldMask,
		}

		op, err := a.gcpClient.UpdateCustomerManagedCertificate(ctx, req)
		if err != nil {
			return fmt.Errorf("updating CustomerManagedCertificateConfig %s: %w", a.id, err)
		}

		if _, err := a.pollOperation(ctx, op); err != nil {
			return fmt.Errorf("waiting for update CustomerManagedCertificateConfig operation: %w", err)
		}

		actual, err := a.findActual(ctx)
		if err != nil {
			return fmt.Errorf("fetching updated CustomerManagedCertificateConfig %s: %w", a.id, err)
		}
		if actual == nil {
			return fmt.Errorf("updated CustomerManagedCertificateConfig %s not found after update", a.id)
		}
		a.actual = actual
	}

	return a.setStatus(ctx, updateOp)
}

func (a *CustomerManagedCertificateConfigAdapter) setStatus(ctx context.Context, op directbase.Operation) error {
	status := &krm.SQLAdminCustomerManagedCertificateConfigStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = SQLAdminCustomerManagedCertificateConfigObservedState_FromProto(mapCtx, a.actual)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return op.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *CustomerManagedCertificateConfigAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.SQLAdminCustomerManagedCertificateConfig{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(SQLAdminCustomerManagedCertificateConfigSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.ParentRef = &refsv1beta1.SQLInstanceRef{
		External: fmt.Sprintf("projects/%s/instances/%s", a.id.Project, a.id.Instance),
	}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.CustomerManagedCertificate)
	u.SetGroupVersionKind(krm.SQLAdminCustomerManagedCertificateConfigGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *CustomerManagedCertificateConfigAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting CustomerManagedCertificateConfig", "name", a.id)

	req := &sqlpb.DeleteCustomerManagedCertificateRequest{
		Project:           a.id.Project,
		Instance:          a.id.Instance,
		CertificateBundle: a.id.CustomerManagedCertificate,
	}

	op, err := a.gcpClient.DeleteCustomerManagedCertificate(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return true, nil
		}
		return false, fmt.Errorf("deleting CustomerManagedCertificateConfig %s: %w", a.id, err)
	}

	if _, err := a.pollOperation(ctx, op); err != nil {
		return false, fmt.Errorf("waiting for delete CustomerManagedCertificateConfig operation: %w", err)
	}

	return true, nil
}

func (a *CustomerManagedCertificateConfigAdapter) pollOperation(ctx context.Context, op *sqlpb.Operation) (*sqlpb.Operation, error) {
	if op == nil {
		return nil, nil
	}
	log := klog.FromContext(ctx)
	var err error

	pollingBackoff := gax.Backoff{
		Initial:    2 * time.Second,
		Max:        30 * time.Second,
		Multiplier: 1.5,
	}

	for {
		log.V(2).Info("polling operation", "op", op.GetName(), "status", op.GetStatus())

		if op.GetStatus() == sqlpb.Operation_DONE {
			if opError := op.GetError(); opError != nil && len(opError.GetErrors()) > 0 {
				var errMsgs []string
				for _, e := range opError.GetErrors() {
					errMsgs = append(errMsgs, e.GetMessage())
				}
				return op, fmt.Errorf("operation failed: %s", strings.Join(errMsgs, "; "))
			}
			return op, nil
		}

		if err := gax.Sleep(ctx, pollingBackoff.Pause()); err != nil {
			return op, fmt.Errorf("waiting for operation %s: %w", op.GetName(), err)
		}

		op, err = a.operationsClient.Get(ctx, &sqlpb.SqlOperationsGetRequest{
			Project:   a.id.Project,
			Operation: op.GetName(),
		})
		if err != nil {
			return op, fmt.Errorf("getting operation %s: %w", op.GetName(), err)
		}
	}
}
