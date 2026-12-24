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

package vertexai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	gcp "cloud.google.com/go/aiplatform/apiv1beta1"
	pb "cloud.google.com/go/aiplatform/apiv1beta1/aiplatformpb"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs"
	krmv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/vertexai/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/label"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
	"google.golang.org/api/option"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func init() {
	registry.RegisterModel(krmv1beta1.VertexAIIndexGVK, NewIndexModel)
}

func NewIndexModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelIndex{config: *config}, nil
}

type modelIndex struct {
	config config.ControllerConfig
}

func (m *modelIndex) client(ctx context.Context, location string) (*gcp.IndexClient, error) {
	opts, err := m.config.RESTClientOptions()
	if err != nil {
		return nil, err
	}
	endpoint := fmt.Sprintf("https://%s-aiplatform.googleapis.com", location)
	opts = append(opts, option.WithEndpoint(endpoint))
	gcpClient, err := gcp.NewIndexRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building Index client: %w", err)
	}
	return gcpClient, nil
}

func (m *modelIndex) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krmv1beta1.VertexAIIndex{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, obj); err != nil {
		return nil, fmt.Errorf("error converting to %T: %w", obj, err)
	}

	id, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	indexID, ok := id.(*krmv1beta1.VertexAIIndexIdentity)
	if !ok {
		return nil, fmt.Errorf("unexpected identity type: %T", id)
	}
	if indexID.Location == "" {
		return nil, fmt.Errorf("location is required")
	}

	gcpClient, err := m.client(ctx, indexID.Location)
	if err != nil {
		return nil, err
	}

	return &vertexAIIndexAdapter{
		id:        indexID,
		gcpClient: gcpClient,
		desired:   obj,
		reader:    reader,
	}, nil
}

func (m *modelIndex) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	id := &krmv1beta1.VertexAIIndexIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx, id.Location)
	if err != nil {
		return nil, err
	}
	return &vertexAIIndexAdapter{
		id:        id,
		gcpClient: gcpClient,
	}, nil
}

type vertexAIIndexAdapter struct {
	id        *krmv1beta1.VertexAIIndexIdentity
	gcpClient *gcp.IndexClient
	desired   *krmv1beta1.VertexAIIndex
	actual    *pb.Index
	reader    client.Reader
}

var _ directbase.Adapter = &vertexAIIndexAdapter{}

func (a *vertexAIIndexAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("finding Index", "name", a.id.String())

	// Rule 2 for service-generated resource IDs: guard against querying when ID is empty.
	if a.id.Index == "" {
		return false, nil
	}

	req := &pb.GetIndexRequest{
		Name: a.id.String(),
	}
	actual, err := a.gcpClient.GetIndex(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting Index %q: %w", a.id.String(), err)
	}
	a.actual = actual
	return true, nil
}

func (a *vertexAIIndexAdapter) buildDesired(ctx context.Context, u *unstructured.Unstructured) (*pb.Index, error) {
	if a.desired == nil {
		return nil, fmt.Errorf("desired is nil")
	}

	if err := common.NormalizeReferences(ctx, a.reader, a.desired, nil); err != nil {
		return nil, fmt.Errorf("normalizing references: %w", err)
	}

	mapCtx := &direct.MapContext{}
	desired := VertexAIIndexSpec_ToProto(mapCtx, &a.desired.Spec)
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}

	desired.Labels = label.GCPLabels(u)
	return desired, nil
}

func (a *vertexAIIndexAdapter) computeMBUR() (string, error) {
	if a.desired == nil || a.desired.Spec.Metadata == nil || a.desired.Spec.Metadata.ContentsDeltaUri == nil {
		return "", nil
	}
	uri := *a.desired.Spec.Metadata.ContentsDeltaUri
	if uri == "" {
		return "", nil
	}
	h := sha256.Sum256([]byte(uri))
	return hex.EncodeToString(h[:]), nil
}

func (a *vertexAIIndexAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating Index", "parent", a.id.ParentString())

	u := createOp.GetUnstructured()
	desired, err := a.buildDesired(ctx, u)
	if err != nil {
		return err
	}

	// Rule 3 for service-generated IDs: do not set desired.Name, let GCP assign it.
	desired.Name = ""

	req := &pb.CreateIndexRequest{
		Parent: a.id.ParentString(),
		Index:  desired,
	}

	op, err := a.gcpClient.CreateIndex(ctx, req)
	if err != nil {
		return fmt.Errorf("creating Index in %s: %w", a.id.ParentString(), err)
	}

	created, err := op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("waiting for Index creation in %s: %w", a.id.ParentString(), err)
	}

	createdID := &krmv1beta1.VertexAIIndexIdentity{}
	if err := createdID.FromExternal(created.GetName()); err != nil {
		return fmt.Errorf("parsing created Index name %q: %w", created.GetName(), err)
	}
	a.id.Index = createdID.Index

	if err := createOp.SetSpecResourceID(ctx, a.id.Index); err != nil {
		return fmt.Errorf("setting spec.resourceID: %w", err)
	}

	if err := createOp.SetMBUR(ctx, a.computeMBUR); err != nil {
		return fmt.Errorf("setting MBUR: %w", err)
	}

	latest, err := a.gcpClient.GetIndex(ctx, &pb.GetIndexRequest{Name: created.GetName()})
	if err != nil {
		return fmt.Errorf("getting created Index %q: %w", created.GetName(), err)
	}
	a.actual = latest

	return a.updateStatus(ctx, createOp, latest)
}

func (a *vertexAIIndexAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating Index", "name", a.id.String())

	u := updateOp.GetUnstructured()
	desired, err := a.buildDesired(ctx, u)
	if err != nil {
		return err
	}
	desired.Name = a.id.String()

	mburMatch, err := updateOp.CompareMBUR(a.computeMBUR)
	if err != nil {
		return fmt.Errorf("comparing MBUR: %w", err)
	}
	if !mburMatch && a.desired.Spec.Metadata != nil && a.desired.Spec.Metadata.ContentsDeltaUri != nil {
		annotations := u.GetAnnotations()
		if _, hasHash := annotations[k8s.MutableButUnreadableFieldsHashAnnotation]; !hasHash {
			if legacyMBUR, hasLegacy := annotations[k8s.MutableButUnreadableFieldsAnnotation]; hasLegacy && legacyMBUR != "" {
				var legacyObj struct {
					Spec struct {
						Metadata struct {
							ContentsDeltaUri string `json:"contentsDeltaUri"`
						} `json:"metadata"`
					} `json:"spec"`
				}
				if err := json.Unmarshal([]byte(legacyMBUR), &legacyObj); err == nil {
					if legacyObj.Spec.Metadata.ContentsDeltaUri == *a.desired.Spec.Metadata.ContentsDeltaUri {
						mburMatch = true
					}
				}
			}
		}
	}

	normalize := func(ctx context.Context, p *pb.Index) error {
		if p.Metadata != nil {
			if mburMatch {
				if st := p.Metadata.GetStructValue(); st != nil && st.Fields != nil {
					delete(st.Fields, "contentsDeltaUri")
					delete(st.Fields, "isCompleteOverwrite")
				}
			}
			// metadata.config is immutable in GCP, align to actual to prevent spurious diffs.
			if a.actual != nil && a.actual.Metadata != nil {
				if actualSt := a.actual.Metadata.GetStructValue(); actualSt != nil {
					if actualCfg, ok := actualSt.Fields["config"]; ok {
						if st := p.Metadata.GetStructValue(); st != nil && st.Fields != nil {
							st.Fields["config"] = actualCfg
						}
					}
				}
			}
		}
		return nil
	}

	diff, updateMask, err := common.CompareBrownfieldSpecAndLabels(
		ctx,
		u,
		&a.desired.Spec,
		a.actual,
		"labels",
		VertexAIIndexSpec_FromProto,
		VertexAIIndexSpec_ToProto,
		normalize,
	)
	if err != nil {
		return fmt.Errorf("comparing %s: %w", a.id.String(), err)
	}

	if updateMask == nil || len(updateMask.Paths) == 0 {
		log.V(2).Info("no diff detected for Index", "name", a.id.String())
		if err := updateOp.SetMBUR(ctx, a.computeMBUR); err != nil {
			return fmt.Errorf("setting MBUR: %w", err)
		}
		return a.updateStatus(ctx, updateOp, a.actual)
	}

	diff.Object = u
	structuredreporting.ReportDiff(ctx, diff)

	req := &pb.UpdateIndexRequest{
		Index:      desired,
		UpdateMask: updateMask,
	}

	op, err := a.gcpClient.UpdateIndex(ctx, req)
	if err != nil {
		return fmt.Errorf("updating Index %s: %w", a.id.String(), err)
	}

	if _, err := op.Wait(ctx); err != nil {
		return fmt.Errorf("waiting for Index update %s: %w", a.id.String(), err)
	}

	if err := updateOp.SetMBUR(ctx, a.computeMBUR); err != nil {
		return fmt.Errorf("setting MBUR: %w", err)
	}

	latest, err := a.gcpClient.GetIndex(ctx, &pb.GetIndexRequest{Name: a.id.String()})
	if err != nil {
		return fmt.Errorf("getting Index %q after update: %w", a.id.String(), err)
	}
	a.actual = latest

	return a.updateStatus(ctx, updateOp, latest)
}

func (a *vertexAIIndexAdapter) updateStatus(ctx context.Context, op directbase.Operation, latest *pb.Index) error {
	mapCtx := &direct.MapContext{}
	status := &krmv1beta1.VertexAIIndexStatus{}
	status.ObservedState = VertexAIIndexObservedState_FromProto(mapCtx, latest)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return op.UpdateStatus(ctx, status, nil)
}

func (a *vertexAIIndexAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting Index", "name", a.id.String())

	if a.id.Index == "" {
		return false, nil
	}

	req := &pb.DeleteIndexRequest{
		Name: a.id.String(),
	}
	op, err := a.gcpClient.DeleteIndex(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return true, nil
		}
		return false, fmt.Errorf("deleting Index %s: %w", a.id.String(), err)
	}

	if err := op.Wait(ctx); err != nil {
		if direct.IsNotFound(err) {
			return true, nil
		}
		return false, fmt.Errorf("waiting for Index deletion %s: %w", a.id.String(), err)
	}

	return true, nil
}

func (a *vertexAIIndexAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krmv1beta1.VertexAIIndex{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(VertexAIIndexSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.ProjectRef = refs.ProjectRef{External: a.id.Project}
	obj.Spec.Region = a.id.Location
	obj.Spec.ResourceID = direct.LazyPtr(a.id.Index)

	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}
	u.Object = uObj
	u.SetName(a.id.Index)
	u.SetGroupVersionKind(krmv1beta1.VertexAIIndexGVK)
	return u, nil
}
