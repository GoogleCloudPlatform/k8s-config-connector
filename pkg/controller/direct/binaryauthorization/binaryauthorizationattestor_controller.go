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

package binaryauthorization

import (
	"context"
	"fmt"

	gcp "cloud.google.com/go/binaryauthorization/apiv1"
	pb "cloud.google.com/go/binaryauthorization/apiv1/binaryauthorizationpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/binaryauthorization/v1beta1"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func init() {
	registry.RegisterModel(krm.BinaryAuthorizationAttestorGVK, NewBinaryAuthorizationAttestorModel)
}

func NewBinaryAuthorizationAttestorModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &attestorModel{config: config}, nil
}

type attestorModel struct {
	config *config.ControllerConfig
}

var _ directbase.Model = &attestorModel{}

func (m *attestorModel) client(ctx context.Context) (*gcp.BinauthzManagementClient, error) {
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	return gcp.NewBinauthzManagementRESTClient(ctx, opts...)
}

func (m *attestorModel) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.BinaryAuthorizationAttestor{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}

	idVal, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	id, ok := idVal.(*krm.BinaryAuthorizationAttestorIdentity)
	if !ok {
		return nil, fmt.Errorf("unexpected identity type: %T", idVal)
	}

	// Always call common.NormalizeReferences to resolve any resource references
	if err := common.NormalizeReferences(ctx, reader, obj, nil); err != nil {
		return nil, fmt.Errorf("normalizing references: %w", err)
	}

	if !op.IsDeleting() {
		if err := resolveNoteRef(ctx, reader, obj, id.Project); err != nil {
			return nil, err
		}
	}

	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}

	return &attestorAdapter{
		gcpClient: gcpClient,
		id:        id,
		desired:   obj,
		reader:    reader,
	}, nil
}

func resolveNoteRef(ctx context.Context, reader client.Reader, obj *krm.BinaryAuthorizationAttestor, defaultProject string) error {
	if obj.Spec.UserOwnedDrydockNote == nil {
		return nil
	}
	ref := &obj.Spec.UserOwnedDrydockNote.NoteRef
	if ref.External != "" {
		return nil
	}
	if ref.Name == "" {
		return fmt.Errorf("spec.userOwnedDrydockNote.noteRef must specify either name or external")
	}
	key := types.NamespacedName{
		Namespace: ref.Namespace,
		Name:      ref.Name,
	}
	if key.Namespace == "" {
		key.Namespace = obj.GetNamespace()
	}
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(schema.GroupVersionKind{
		Group:   "containeranalysis.cnrm.cloud.google.com",
		Version: "v1beta1",
		Kind:    "ContainerAnalysisNote",
	})
	if err := reader.Get(ctx, key, u); err != nil {
		if apierrors.IsNotFound(err) {
			return k8s.NewReferenceNotFoundError(u.GroupVersionKind(), key)
		}
		return fmt.Errorf("reading referenced %s %s: %w", u.GroupVersionKind(), key, err)
	}
	if externalRef, _, _ := unstructured.NestedString(u.Object, "status", "externalRef"); externalRef != "" {
		ref.External = externalRef
		return nil
	}
	projectID, err := refsv1beta1.ResolveProjectID(ctx, reader, u)
	if err != nil || projectID == "" {
		projectID = defaultProject
	}
	noteID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
	if noteID == "" {
		noteID = u.GetName()
	}
	ref.External = fmt.Sprintf("projects/%s/notes/%s", projectID, noteID)
	return nil
}

func (m *attestorModel) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	id := &krm.BinaryAuthorizationAttestorIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	return &attestorAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}

type attestorAdapter struct {
	gcpClient *gcp.BinauthzManagementClient
	id        *krm.BinaryAuthorizationAttestorIdentity
	desired   *krm.BinaryAuthorizationAttestor
	actual    *pb.Attestor
	reader    client.Reader
}

var _ directbase.Adapter = &attestorAdapter{}

// Find retrieves the GCP resource.
func (a *attestorAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting attestor", "name", a.id)

	req := &pb.GetAttestorRequest{
		Name: a.id.String(),
	}
	actual, err := a.gcpClient.GetAttestor(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting attestor %s: %w", a.id, err)
	}
	a.actual = actual
	return true, nil
}

// Create creates the resource in GCP.
func (a *attestorAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating attestor", "name", a.id)

	mapCtx := &direct.MapContext{}
	desiredPb := BinaryAuthorizationAttestorSpec_ToProto(mapCtx, &a.desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	desiredPb.Name = a.id.String()

	req := &pb.CreateAttestorRequest{
		Parent:     a.id.ParentString(),
		AttestorId: a.id.Attestor,
		Attestor:   desiredPb,
	}

	created, err := a.gcpClient.CreateAttestor(ctx, req)
	if err != nil {
		return fmt.Errorf("creating attestor %s: %w", a.id, err)
	}
	a.actual = created

	return a.updateStatus(ctx, createOp, created)
}

// Update updates the resource in GCP.
func (a *attestorAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating attestor", "name", a.id)

	diffRes, err := common.CompareSpecifiedSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		BinaryAuthorizationAttestorSpec_FromProto,
		BinaryAuthorizationAttestorSpec_ToProto,
		nil,
	)
	if err != nil {
		return fmt.Errorf("comparing spec: %w", err)
	}

	if diffRes.Empty() {
		log.V(2).Info("no changes detected for attestor", "name", a.id)
		return a.updateStatus(ctx, updateOp, a.actual)
	}

	diffRes.Diff.Object = updateOp.GetUnstructured()
	structuredreporting.ReportDiff(ctx, diffRes.Diff)

	mapCtx := &direct.MapContext{}
	desiredPb := BinaryAuthorizationAttestorSpec_ToProto(mapCtx, &a.desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	desiredPb.Name = a.id.String()

	req := &pb.UpdateAttestorRequest{
		Attestor: desiredPb,
	}

	updated, err := a.gcpClient.UpdateAttestor(ctx, req)
	if err != nil {
		return fmt.Errorf("updating attestor %s: %w", a.id, err)
	}
	a.actual = updated

	return a.updateStatus(ctx, updateOp, updated)
}

// Delete deletes the resource from GCP.
func (a *attestorAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting attestor", "name", a.id)

	req := &pb.DeleteAttestorRequest{
		Name: a.id.String(),
	}
	err := a.gcpClient.DeleteAttestor(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return true, nil
		}
		return false, fmt.Errorf("deleting attestor %s: %w", a.id, err)
	}
	return true, nil
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *attestorAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.BinaryAuthorizationAttestor{}
	mapCtx := &direct.MapContext{}
	obj.Spec = *BinaryAuthorizationAttestorSpec_FromProto(mapCtx, a.actual)
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}

	obj.Spec.ProjectRef = refs.ProjectRef{
		External: a.id.Project,
	}

	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.Attestor)
	u.SetGroupVersionKind(krm.BinaryAuthorizationAttestorGVK)
	return u, nil
}

func (a *attestorAdapter) updateStatus(ctx context.Context, op directbase.Operation, latest *pb.Attestor) error {
	status := &krm.BinaryAuthorizationAttestorStatus{}
	mapCtx := &direct.MapContext{}

	if latest.GetUpdateTime() != nil {
		status.UpdateTime = direct.StringTimestamp_FromProto(mapCtx, latest.GetUpdateTime())
	}
	if note := latest.GetUserOwnedGrafeasNote(); note != nil {
		if email := note.GetDelegationServiceAccountEmail(); email != "" {
			status.UserOwnedDrydockNote = &krm.AttestorUserOwnedDrydockNoteStatus{
				DelegationServiceAccountEmail: direct.LazyPtr(email),
			}
		}
	}
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	status.ExternalRef = direct.LazyPtr(a.id.String())
	return op.UpdateStatus(ctx, status, nil)
}
