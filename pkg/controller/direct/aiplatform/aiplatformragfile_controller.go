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
// krm.kind: AIPlatformRAGFile

package aiplatform

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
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
	"google.golang.org/protobuf/encoding/protojson"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

func init() {
	registry.RegisterModel(krm.AIPlatformRAGFileGVK, NewRagFileModel)
}

func NewRagFileModel(ctx context.Context, config *config.ControllerConfig) (directbase.Model, error) {
	return &modelRagFile{config: *config}, nil
}

var _ directbase.Model = &modelRagFile{}

type modelRagFile struct {
	config config.ControllerConfig
}

func (m *modelRagFile) AdapterForObject(ctx context.Context, op *directbase.AdapterForObjectOperation) (directbase.Adapter, error) {
	u := op.GetUnstructured()
	reader := op.Reader
	obj := &krm.AIPlatformRAGFile{}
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
	id := i.(*krm.AIPlatformRAGFileIdentity)

	// Get aiplatform GCP client
	gcpClient, err := m.client(ctx, id.Location)
	if err != nil {
		return nil, err
	}
	httpClient, err := m.config.NewAuthenticatedHTTPClient(ctx)
	if err != nil {
		return nil, err
	}
	return &RagFileAdapter{
		id:         id,
		gcpClient:  gcpClient,
		httpClient: httpClient,
		desired:    obj,
	}, nil
}

func (m *modelRagFile) AdapterForURL(ctx context.Context, url string) (directbase.Adapter, error) {
	if !strings.HasPrefix(url, "//aiplatform.googleapis.com/") {
		return nil, nil
	}
	id := &krm.AIPlatformRAGFileIdentity{}
	if err := id.FromExternal(url); err != nil {
		return nil, nil
	}
	gcpClient, err := m.client(ctx, id.Location)
	if err != nil {
		return nil, err
	}
	httpClient, err := m.config.NewAuthenticatedHTTPClient(ctx)
	if err != nil {
		return nil, err
	}
	return &RagFileAdapter{
		id:         id,
		gcpClient:  gcpClient,
		httpClient: httpClient,
	}, nil
}

func (m *modelRagFile) client(ctx context.Context, location string) (*gcp.VertexRagDataClient, error) {
	var opts []option.ClientOption
	opts, err := m.config.GRPCClientOptions()
	if err != nil {
		return nil, err
	}
	if location != "" && location != "global" {
		opts = append(opts, option.WithEndpoint(fmt.Sprintf("%s-aiplatform.googleapis.com:443", location)))
	}
	gcpClient, err := gcp.NewVertexRagDataClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building RagFile client: %w", err)
	}
	return gcpClient, err
}

type RagFileAdapter struct {
	id         *krm.AIPlatformRAGFileIdentity
	gcpClient  *gcp.VertexRagDataClient
	httpClient *http.Client
	desired    *krm.AIPlatformRAGFile
	actual     *aiplatformpb.RagFile
}

var _ directbase.Adapter = &RagFileAdapter{}

// Find retrieves the GCP resource.
// Return true means the object is found. This triggers Adapter `Update` call.
// Return false means the object is not found. This triggers Adapter `Create` call.
// Return a non-nil error requeues the requests.
func (a *RagFileAdapter) Find(ctx context.Context) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("getting RagFile", "name", a.id)
	if !a.id.HasIdentitySpecified() {
		return false, nil
	}

	req := &aiplatformpb.GetRagFileRequest{
		Name: a.id.String(),
	}
	ragfilepb, err := a.gcpClient.GetRagFile(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("getting RagFile %q: %w", a.id, err)
	}

	a.actual = ragfilepb
	return true, nil
}

// Create creates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *RagFileAdapter) Create(ctx context.Context, createOp *directbase.CreateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("creating RagFile", "name", a.id)
	mapCtx := &direct.MapContext{}

	desired := a.desired.DeepCopy()
	resource := AIPlatformRAGFileSpec_ToProto(mapCtx, &desired.Spec)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}

	// Prepare multipart form data for UploadRagFile
	var b bytes.Buffer
	w := multipart.NewWriter(&b)

	metaPart, err := w.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": []string{`form-data; name="metadata"`},
		"Content-Type":        []string{"application/json; charset=UTF-8"},
	})
	if err != nil {
		return fmt.Errorf("creating metadata part: %w", err)
	}

	metaJSON, err := protojson.Marshal(resource)
	if err != nil {
		return fmt.Errorf("marshaling resource metadata: %w", err)
	}
	metadataStr := fmt.Sprintf(`{"rag_file": %s}`, string(metaJSON))
	if _, err := metaPart.Write([]byte(metadataStr)); err != nil {
		return fmt.Errorf("writing metadata part: %w", err)
	}

	displayName := direct.ValueOf(desired.Spec.DisplayName)
	if displayName == "" {
		displayName = desired.GetName()
	}
	filename := displayName
	if !strings.Contains(filename, ".") {
		filename += ".txt"
	}

	filePart, err := w.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": []string{fmt.Sprintf(`form-data; name="file"; filename=%q`, filename)},
		"Content-Type":        []string{"text/plain"},
	})
	if err != nil {
		return fmt.Errorf("creating file part: %w", err)
	}

	fileContent := direct.ValueOf(desired.Spec.Description)
	if fileContent == "" {
		fileContent = displayName
	}
	if _, err := filePart.Write([]byte(fileContent)); err != nil {
		return fmt.Errorf("writing file part content: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("closing multipart writer: %w", err)
	}

	endpoint := fmt.Sprintf("https://%s-aiplatform.googleapis.com/upload/v1/%s/ragFiles:upload", a.id.Location, a.id.ParentString())
	httpReq, err := http.NewRequestWithContext(ctx, "POST", endpoint, &b)
	if err != nil {
		return fmt.Errorf("creating HTTP request: %w", err)
	}
	httpReq.Header.Set("Content-Type", w.FormDataContentType())
	httpReq.Header.Set("X-Goog-Upload-Protocol", "multipart")

	httpResp, err := a.httpClient.Do(httpReq)
	if err != nil {
		return fmt.Errorf("uploading RagFile: %w", err)
	}
	defer httpResp.Body.Close()
	respBytes, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return fmt.Errorf("reading response: %w", err)
	}
	if httpResp.StatusCode >= 400 {
		return fmt.Errorf("uploading RagFile failed (HTTP %d): %s", httpResp.StatusCode, string(respBytes))
	}

	var rawResp map[string]json.RawMessage
	if err := json.Unmarshal(respBytes, &rawResp); err != nil {
		return fmt.Errorf("parsing upload response: %w", err)
	}
	if errRaw, ok := rawResp["error"]; ok {
		return fmt.Errorf("uploading RagFile: %s", string(errRaw))
	}
	ragFileRaw, ok := rawResp["ragFile"]
	if !ok {
		return fmt.Errorf("uploading RagFile: missing ragFile in response: %s", string(respBytes))
	}
	actual := &aiplatformpb.RagFile{}
	if err := protojson.Unmarshal(ragFileRaw, actual); err != nil {
		return fmt.Errorf("unmarshaling ragFile from response: %w", err)
	}

	id := &krm.AIPlatformRAGFileIdentity{}
	if err := id.FromExternal(actual.GetName()); err != nil {
		return err
	}
	a.id = id

	// Fetch full state via GetRagFile
	getReq := &aiplatformpb.GetRagFileRequest{
		Name: a.id.String(),
	}
	latest, err := a.gcpClient.GetRagFile(ctx, getReq)
	if err != nil {
		return fmt.Errorf("getting created RagFile %s: %w", a.id.String(), err)
	}
	a.actual = latest

	return a.setStatus(ctx, createOp, latest)
}

// Update updates the resource in GCP based on `spec` and update the Config Connector object `status` based on the GCP response.
func (a *RagFileAdapter) Update(ctx context.Context, updateOp *directbase.UpdateOperation) error {
	log := klog.FromContext(ctx)
	log.V(2).Info("updating RagFile", "name", a.id)

	_, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&a.desired.Spec,
		a.actual,
		AIPlatformRAGFileSpec_FromProto,
		AIPlatformRAGFileSpec_ToProto,
		nil,
	)
	if err != nil {
		return err
	}
	if report.HasDiff() {
		report.Object = updateOp.GetUnstructured()
		structuredreporting.ReportDiff(ctx, report)
		return fmt.Errorf("updating AIPlatformRAGFile is not supported, fields modified: %v", updateMask.Paths)
	}

	return a.setStatus(ctx, updateOp, a.actual)
}

func (a *RagFileAdapter) setStatus(ctx context.Context, op directbase.Operation, latest *aiplatformpb.RagFile) error {
	status := &krm.AIPlatformRAGFileStatus{}
	mapCtx := &direct.MapContext{}
	status.ObservedState = AIPlatformRAGFileObservedState_FromProto(mapCtx, latest)
	if mapCtx.Err() != nil {
		return mapCtx.Err()
	}
	status.ExternalRef = direct.LazyPtr(a.id.String())
	return op.UpdateStatus(ctx, status, nil)
}

// Export maps the GCP object to a Config Connector resource `spec`.
func (a *RagFileAdapter) Export(ctx context.Context) (*unstructured.Unstructured, error) {
	if a.actual == nil {
		return nil, fmt.Errorf("Find() not called")
	}
	u := &unstructured.Unstructured{}

	obj := &krm.AIPlatformRAGFile{}
	mapCtx := &direct.MapContext{}
	obj.Spec = direct.ValueOf(AIPlatformRAGFileSpec_FromProto(mapCtx, a.actual))
	if mapCtx.Err() != nil {
		return nil, mapCtx.Err()
	}
	obj.Spec.ParentRef = &krm.AIPlatformRAGCorpusRef{External: a.id.ParentString()}
	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, err
	}

	u.Object = uObj
	u.SetName(a.id.String())
	u.SetGroupVersionKind(krm.AIPlatformRAGFileGVK)

	return u, nil
}

// Delete the resource from GCP service when the corresponding Config Connector resource is deleted.
func (a *RagFileAdapter) Delete(ctx context.Context, deleteOp *directbase.DeleteOperation) (bool, error) {
	log := klog.FromContext(ctx)
	log.V(2).Info("deleting RagFile", "name", a.id)

	req := &aiplatformpb.DeleteRagFileRequest{
		Name: a.id.String(),
	}
	op, err := a.gcpClient.DeleteRagFile(ctx, req)
	if err != nil {
		if direct.IsNotFound(err) {
			// Return success if not found (assume it was already deleted).
			log.V(2).Info("skipping delete for non-existent RagFile, assuming it was already deleted", "name", a.id)
			return true, nil
		}
		return false, fmt.Errorf("deleting RagFile %s: %w", a.id, err)
	}
	log.V(2).Info("successfully deleted RagFile", "name", a.id)
	err = op.Wait(ctx)
	if err != nil {
		if direct.IsNotFound(err) || strings.Contains(err.Error(), "missing \"value\" field") {
			return true, nil
		}
		return false, fmt.Errorf("waiting delete RagFile %s: %w", a.id, err)
	}
	return true, nil
}
