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
// krm.version: v1beta1
// krm.kind: DLPStoredInfoType

package dlp

import (
	"context"
	"fmt"
	"strings"

	gcp "cloud.google.com/go/dlp/apiv2"
	pb "cloud.google.com/go/dlp/apiv2/dlppb"
	"google.golang.org/api/option"
	fieldmaskpb "google.golang.org/protobuf/types/known/fieldmaskpb"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/dlp/v1beta1"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
)

func init() {
	registry.RegisterModel(krm.DLPStoredInfoTypeGVK, NewDLPStoredInfoTypeModel)
}

func NewDLPStoredInfoTypeModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &dlpStoredInfoTypeModel{config: config}, nil
}

type dlpStoredInfoTypeModel struct {
	config *config.ControllerConfig
}

var _ directbase.Model = &dlpStoredInfoTypeModel{}

func (m *dlpStoredInfoTypeModel) client(ctx context.Context) (*gcp.Client, error) {
	var opts []option.ClientOption
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	gcpClient, err := gcp.NewRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building DLP REST client: %w", err)
	}
	return gcpClient, nil
}

func (m *dlpStoredInfoTypeModel) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.DLPStoredInfoType{}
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
	id := i.(*krm.DLPStoredInfoTypeIdentity)

	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}

	return &dlpStoredInfoTypeAdapter{
		gcpClient: gcpClient,
		id:        id,
		desired:   obj,
	}, nil
}

func (m *dlpStoredInfoTypeModel) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//dlp.googleapis.com/") {
		return nil, nil
	}
	id := &krm.DLPStoredInfoTypeIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &dlpStoredInfoTypeAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}

type dlpStoredInfoTypeAdapter struct {
	gcpClient *gcp.Client
	id        *krm.DLPStoredInfoTypeIdentity
	desired   *krm.DLPStoredInfoType
	actual    *pb.StoredInfoType
}

var _ directbase.Adapter = &dlpStoredInfoTypeAdapter{}

func (a *dlpStoredInfoTypeAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting DLPStoredInfoType", "name", a.id.String())

	// Rule 2 for service-generated IDs: check if resource ID is empty.
	if a.id.StoredInfoType == "" {
		return false, nil
	}

	req := &pb.GetStoredInfoTypeRequest{
		Name: a.id.String(),
	}

	actual, err := a.gcpClient.GetStoredInfoType(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting DLPStoredInfoType %q: %w", a.id.String(), err)
	}

	a.actual = actual
	return true, nil
}

func (a *dlpStoredInfoTypeAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating DLPStoredInfoType", "name", a.id.String())

	mapCtx := &direct.MapContext{}
	protoObj := DLPStoredInfoTypeSpec_ToProto(mapCtx, &a.desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	// Rule 3 for service-generated IDs: Name must NOT be set in protoObj / request config.
	req := &pb.CreateStoredInfoTypeRequest{
		Parent: a.id.ParentString(),
		Config: protoObj.GetCurrentVersion().GetConfig(),
	}

	if a.id.StoredInfoType != "" {
		req.StoredInfoTypeId = a.id.StoredInfoType
	}

	created, err := a.gcpClient.CreateStoredInfoType(ctx, req)
	if err != nil {
		return fmt.Errorf("creating DLPStoredInfoType %s: %w", a.id.ParentString(), err)
	}

	// Update identity with created name if it was service-generated.
	if a.id.StoredInfoType == "" {
		if err := a.id.FromExternal(created.GetName()); err != nil {
			return fmt.Errorf("parsing created DLPStoredInfoType name %q: %w", created.GetName(), err)
		}
	}

	log.V(2).Info("successfully created DLPStoredInfoType", "name", a.id.String())

	return a.updateStatus(ctx, createOp, created)
}

func (a *dlpStoredInfoTypeAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating DLPStoredInfoType", "name", a.id.String())

	diffRes, err := common.CompareSpecifiedSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		DLPStoredInfoTypeSpec_FromProto,
		DLPStoredInfoTypeSpec_ToProto,
		nil,
		common.WithFineGrained(),
		common.WithSortAllListFields(),
	)
	if err != nil {
		return fmt.Errorf("comparing spec: %w", err)
	}

	// Remove output-only or unmapped paths that shouldn't trigger an update if any.
	// We want to update config if there are differences.
	diffRes.RemovePathWithPrefix("name")

	paths := diffRes.FieldMask.GetPaths()
	if len(paths) == 0 {
		log.V(2).Info("no fields need update for DLPStoredInfoType", "name", a.id.String())
		return a.updateStatus(ctx, updateOp, a.actual)
	}

	structuredreporting.ReportDiff(ctx, diffRes.Diff)

	// In DLP API, UpdateStoredInfoType takes config and update_mask for config subfields.
	// The paths from CompareSpecifiedSpec might be prefixed with "current_version.config."
	// We strip "current_version.config." or "current_version." to produce updateMask paths relative to config.
	var configPaths []string
	for _, p := range paths {
		if strings.HasPrefix(p, "current_version.config.") {
			configPaths = append(configPaths, strings.TrimPrefix(p, "current_version.config."))
		} else if strings.HasPrefix(p, "current_version.") {
			configPaths = append(configPaths, strings.TrimPrefix(p, "current_version."))
		} else {
			configPaths = append(configPaths, p)
		}
	}

	mapCtx := &direct.MapContext{}
	protoObj := DLPStoredInfoTypeSpec_ToProto(mapCtx, &a.desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	req := &pb.UpdateStoredInfoTypeRequest{
		Name:       a.id.String(),
		Config:     protoObj.GetCurrentVersion().GetConfig(),
		UpdateMask: &fieldmaskpb.FieldMask{Paths: configPaths},
	}

	updated, err := a.gcpClient.UpdateStoredInfoType(ctx, req)
	if err != nil {
		return fmt.Errorf("updating DLPStoredInfoType %s: %w", a.id.String(), err)
	}

	log.V(2).Info("successfully updated DLPStoredInfoType", "name", a.id.String())

	return a.updateStatus(ctx, updateOp, updated)
}

func (a *dlpStoredInfoTypeAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.DLPStoredInfoType{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(DLPStoredInfoTypeSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}

	if a.id == nil {
		a.id = &krm.DLPStoredInfoTypeIdentity{}
	}
	if (a.id.Project == "" && a.id.Organization == "") || a.id.StoredInfoType == "" || a.id.Location == "" {
		_ = a.id.FromExternal(a.actual.GetName())
	}

	if a.id.Project != "" {
		obj.Spec.ProjectRef = &refs.ProjectRef{External: a.id.Project}
	} else if a.id.Organization != "" {
		obj.Spec.OrganizationRef = &refs.OrganizationRef{External: a.id.Organization}
	}
	if a.id.Location != "" {
		obj.Spec.Location = &a.id.Location
	}

	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	name := a.id.StoredInfoType
	if name == "" && a.actual.GetName() != "" {
		tokens := strings.Split(a.actual.GetName(), "/")
		name = tokens[len(tokens)-1]
	}
	u.SetName(name)
	u.SetGroupVersionKind(krm.DLPStoredInfoTypeGVK)

	return u, nil
}

func (a *dlpStoredInfoTypeAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting DLPStoredInfoType", "name", a.id.String())

	if a.id.StoredInfoType == "" {
		return true, nil
	}

	req := &pb.DeleteStoredInfoTypeRequest{
		Name: a.id.String(),
	}

	err := a.gcpClient.DeleteStoredInfoType(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			log.V(2).Info("DLPStoredInfoType already deleted", "name", a.id.String())
			return true, nil
		}
		return false, fmt.Errorf("deleting DLPStoredInfoType %s: %w", a.id.String(), err)
	}

	log.V(2).Info("successfully deleted DLPStoredInfoType", "name", a.id.String())
	return true, nil
}

func (a *dlpStoredInfoTypeAdapter) updateStatus(ctx context.Context, op directbase.Operation, latest *pb.StoredInfoType) error {
	status := &krm.DLPStoredInfoTypeStatus{}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return op.UpdateStatus(ctx, status, nil)
}
