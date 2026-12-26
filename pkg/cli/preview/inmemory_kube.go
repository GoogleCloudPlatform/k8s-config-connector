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

package preview

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	iamv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/iam/v1beta1"
	operatorv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/apis/core/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	kccyaml "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/yaml"

	"github.com/go-logr/logr"
	corev1 "k8s.io/api/core/v1"
	apiextensions "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/record"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	"sigs.k8s.io/structured-merge-diff/v4/fieldpath"
	sigsyaml "sigs.k8s.io/yaml"
)

const previewFieldManager = "kcc-preview"

// LoadManifestsFromInputs loads KRM YAML manifests from files, directories, and/or stdin.
func LoadManifestsFromInputs(files []string, dir string, useStdin bool, stdin io.Reader) ([]*unstructured.Unstructured, error) {
	hasDashFile := false
	for _, f := range files {
		if f == "-" {
			hasDashFile = true
			break
		}
	}
	if useStdin && hasDashFile {
		return nil, fmt.Errorf("cannot specify both --stdin and '-' in --file")
	}

	var allObjects []*unstructured.Unstructured
	stdinConsumed := false

	loadFromReader := func(sourceName string, r io.Reader) error {
		if r == nil {
			return fmt.Errorf("nil input reader for %s", sourceName)
		}
		data, err := io.ReadAll(r)
		if err != nil {
			return fmt.Errorf("reading %s: %w", sourceName, err)
		}
		objs, err := ParseManifestYAML(sourceName, data)
		if err != nil {
			return err
		}
		allObjects = append(allObjects, objs...)
		return nil
	}

	loadFilePath := func(path string) error {
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("reading manifest file %q: %w", path, err)
		}
		objs, err := ParseManifestYAML(path, data)
		if err != nil {
			return err
		}
		allObjects = append(allObjects, objs...)
		return nil
	}

	loadDirPath := func(root string) error {
		var yamlFiles []string
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(path))
			if ext == ".yaml" || ext == ".yml" {
				yamlFiles = append(yamlFiles, path)
			}
			return nil
		})
		if err != nil {
			return fmt.Errorf("scanning directory %q: %w", root, err)
		}
		sort.Strings(yamlFiles)
		for _, p := range yamlFiles {
			if err := loadFilePath(p); err != nil {
				return err
			}
		}
		return nil
	}

	for _, f := range files {
		if f == "-" {
			if stdinConsumed {
				return nil, fmt.Errorf("stdin ('-') specified more than once in --file")
			}
			stdinConsumed = true
			if err := loadFromReader("stdin", stdin); err != nil {
				return nil, err
			}
			continue
		}
		info, err := os.Stat(f)
		if err != nil {
			return nil, fmt.Errorf("accessing %q: %w", f, err)
		}
		if info.IsDir() {
			if err := loadDirPath(f); err != nil {
				return nil, err
			}
		} else {
			if err := loadFilePath(f); err != nil {
				return nil, err
			}
		}
	}

	if dir != "" {
		info, err := os.Stat(dir)
		if err != nil {
			return nil, fmt.Errorf("accessing directory %q: %w", dir, err)
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("--dir path %q is not a directory", dir)
		}
		if err := loadDirPath(dir); err != nil {
			return nil, err
		}
	}

	if useStdin && !stdinConsumed {
		if err := loadFromReader("stdin", stdin); err != nil {
			return nil, err
		}
	}

	if len(allObjects) == 0 {
		return nil, fmt.Errorf("no Kubernetes or Config Connector manifests found in input")
	}

	return allObjects, nil
}

// ParseManifestYAML parses a single or multi-document YAML byte slice into validated KRM objects.
func ParseManifestYAML(sourceName string, data []byte) ([]*unstructured.Unstructured, error) {
	docs, err := kccyaml.SplitYAML(data)
	if err != nil {
		return nil, fmt.Errorf("splitting YAML in %s: %w", sourceName, err)
	}
	var objs []*unstructured.Unstructured
	for idx, doc := range docs {
		if len(bytes.TrimSpace(doc)) == 0 {
			continue
		}
		var value map[string]any
		if err := sigsyaml.Unmarshal(doc, &value); err != nil {
			return nil, fmt.Errorf("parsing YAML document %d in %s: %w", idx+1, sourceName, err)
		}
		if len(value) == 0 {
			continue
		}
		apiVersion, _ := value["apiVersion"].(string)
		kind, _ := value["kind"].(string)
		if strings.TrimSpace(apiVersion) == "" || strings.TrimSpace(kind) == "" {
			return nil, fmt.Errorf("document %d in %s is missing required apiVersion or kind", idx+1, sourceName)
		}
		u := &unstructured.Unstructured{Object: value}
		if strings.TrimSpace(u.GetName()) == "" {
			return nil, fmt.Errorf("document %d (%s/%s) in %s is missing required metadata.name", idx+1, apiVersion, kind, sourceName)
		}
		objs = append(objs, u)
	}
	return objs, nil
}

// IsKCCManagedResource reports whether u is a Config Connector GCP resource manifest
// (excluding core ConfigConnector / ConfigConnectorContext / customize operator CRDs).
func IsKCCManagedResource(u *unstructured.Unstructured) bool {
	if u == nil {
		return false
	}
	group := u.GroupVersionKind().Group
	if !strings.HasSuffix(group, ".cnrm.cloud.google.com") {
		return false
	}
	if group == "core.cnrm.cloud.google.com" || group == "customize.core.cnrm.cloud.google.com" {
		return false
	}
	return true
}

// SplitManifestEntries splits parsed manifests into target KCC resources and supporting Kubernetes objects.
func SplitManifestEntries(objs []*unstructured.Unstructured) (targets, supporting []*unstructured.Unstructured) {
	for _, obj := range objs {
		if IsKCCManagedResource(obj) {
			targets = append(targets, obj.DeepCopy())
		} else {
			supporting = append(supporting, obj.DeepCopy())
		}
	}
	return targets, supporting
}

// EnsureSyntheticManagedFields populates a synthetic Server-Side Apply FieldsV1 ManagedFieldsEntry
// when the manifest has empty metadata.managedFields. This prevents both TriggerManagedFieldsMetadata
// from wiping out spec/labels/annotations in clusterless mode and TF/DCL externally-managed-fields
// resolution from clobbering unspecified live GCP fields on minimal manifests.
// If metadata.managedFields is already present, it is preserved verbatim.
func EnsureSyntheticManagedFields(u *unstructured.Unstructured) error {
	if u == nil || len(u.GetManagedFields()) > 0 {
		return nil
	}

	root := make(map[string]any)
	if spec, ok := u.Object["spec"].(map[string]any); ok && len(spec) > 0 {
		root["f:spec"] = buildFieldsV1Map(spec)
	}

	metaFields := make(map[string]any)
	if labels := u.GetLabels(); len(labels) > 0 {
		labelFields := make(map[string]any, len(labels))
		for k := range labels {
			labelFields["f:"+k] = map[string]any{}
		}
		metaFields["f:labels"] = labelFields
	}
	if annotations := u.GetAnnotations(); len(annotations) > 0 {
		annFields := make(map[string]any, len(annotations))
		for k := range annotations {
			annFields["f:"+k] = map[string]any{}
		}
		metaFields["f:annotations"] = annFields
	}
	if len(metaFields) == 0 && len(root) == 0 {
		metaFields["f:name"] = map[string]any{}
	}
	if len(metaFields) > 0 {
		root["f:metadata"] = metaFields
	}

	raw, err := json.Marshal(root)
	if err != nil {
		return fmt.Errorf("marshaling synthetic managedFields: %w", err)
	}
	// Validate generated JSON against structured-merge-diff's FieldsV1 parser.
	checkSet := fieldpath.NewSet()
	if err := checkSet.FromJSON(bytes.NewReader(raw)); err != nil {
		return fmt.Errorf("validating synthetic managedFields JSON: %w", err)
	}

	now := metav1.Now()
	u.SetManagedFields([]metav1.ManagedFieldsEntry{
		{
			Manager:    previewFieldManager,
			Operation:  metav1.ManagedFieldsOperationApply,
			APIVersion: u.GetAPIVersion(),
			Time:       &now,
			FieldsType: k8s.ManagedFieldsTypeFieldsV1,
			FieldsV1:   &metav1.FieldsV1{Raw: raw},
		},
	})
	return nil
}

func buildFieldsV1Map(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		if nested, ok := v.(map[string]any); ok && len(nested) > 0 {
			out["f:"+k] = buildFieldsV1Map(nested)
		} else {
			out["f:"+k] = map[string]any{}
		}
	}
	return out
}

func newAdoptionScheme() (*runtime.Scheme, error) {
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		return nil, fmt.Errorf("adding corev1 to scheme: %w", err)
	}
	if err := apiextensions.AddToScheme(scheme); err != nil {
		return nil, fmt.Errorf("adding apiextensions to scheme: %w", err)
	}
	if err := apis.AddToScheme(scheme); err != nil {
		return nil, fmt.Errorf("adding KCC apis to scheme: %w", err)
	}
	if err := iamv1beta1.AddToScheme(scheme); err != nil {
		return nil, fmt.Errorf("adding iam v1beta1 to scheme: %w", err)
	}
	if err := operatorv1beta1.AddToScheme(scheme); err != nil {
		return nil, fmt.Errorf("adding operator v1beta1 to scheme: %w", err)
	}
	return scheme, nil
}

type inMemKey struct {
	Group     string
	Kind      string
	Namespace string
	Name      string
}

// inMemoryKubeClient is a thread-safe, zero-network Kubernetes client.Client used for clusterless
// local-manifest adoption previews. All reads and writes stay strictly in memory.
type inMemoryKubeClient struct {
	mu      sync.RWMutex
	scheme  *runtime.Scheme
	mapper  meta.RESTMapper
	objects map[inMemKey]*unstructured.Unstructured
}

var _ client.Client = &inMemoryKubeClient{}

func newInMemoryKubeClient(scheme *runtime.Scheme) *inMemoryKubeClient {
	mapper := meta.NewDefaultRESTMapper([]schema.GroupVersion{
		corev1.SchemeGroupVersion,
		operatorv1beta1.GroupVersion,
	})
	mapper.Add(schema.GroupVersionKind{Group: "", Version: "v1", Kind: "Namespace"}, meta.RESTScopeRoot)
	mapper.Add(schema.GroupVersionKind{Group: "", Version: "v1", Kind: "Secret"}, meta.RESTScopeNamespace)
	mapper.Add(schema.GroupVersionKind{Group: "", Version: "v1", Kind: "ConfigMap"}, meta.RESTScopeNamespace)
	mapper.Add(schema.GroupVersionKind{Group: "core.cnrm.cloud.google.com", Version: "v1beta1", Kind: "ConfigConnector"}, meta.RESTScopeRoot)
	mapper.Add(schema.GroupVersionKind{Group: "core.cnrm.cloud.google.com", Version: "v1beta1", Kind: "ConfigConnectorContext"}, meta.RESTScopeNamespace)

	return &inMemoryKubeClient{
		scheme:  scheme,
		mapper:  mapper,
		objects: make(map[inMemKey]*unstructured.Unstructured),
	}
}

func (c *inMemoryKubeClient) Seed(u *unstructured.Unstructured) {
	if u == nil {
		return
	}
	cp := u.DeepCopy()
	if cp.GetResourceVersion() == "" {
		cp.SetResourceVersion("1")
	}
	gvk := cp.GroupVersionKind()
	key := inMemKey{
		Group:     gvk.Group,
		Kind:      gvk.Kind,
		Namespace: cp.GetNamespace(),
		Name:      cp.GetName(),
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.objects[key] = cp
}

func (c *inMemoryKubeClient) GetStored(gvk schema.GroupVersionKind, nn types.NamespacedName) (*unstructured.Unstructured, bool) {
	key := inMemKey{
		Group:     gvk.Group,
		Kind:      gvk.Kind,
		Namespace: nn.Namespace,
		Name:      nn.Name,
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	u, ok := c.objects[key]
	if !ok {
		return nil, false
	}
	return u.DeepCopy(), true
}

func (c *inMemoryKubeClient) gvkForObject(obj runtime.Object) (schema.GroupVersionKind, error) {
	if u, ok := obj.(*unstructured.Unstructured); ok {
		gvk := u.GroupVersionKind()
		if gvk.Kind != "" {
			return gvk, nil
		}
	}
	if ul, ok := obj.(*unstructured.UnstructuredList); ok {
		gvk := ul.GroupVersionKind()
		if gvk.Kind != "" {
			return gvk, nil
		}
	}
	gvks, _, err := c.scheme.ObjectKinds(obj)
	if err != nil {
		return schema.GroupVersionKind{}, err
	}
	if len(gvks) == 0 {
		return schema.GroupVersionKind{}, fmt.Errorf("no GVK registered for %T", obj)
	}
	return gvks[0], nil
}

func (c *inMemoryKubeClient) toUnstructured(obj client.Object) (*unstructured.Unstructured, error) {
	if u, ok := obj.(*unstructured.Unstructured); ok {
		return u.DeepCopy(), nil
	}
	gvk, err := c.gvkForObject(obj)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(obj)
	if err != nil {
		return nil, fmt.Errorf("marshaling %T to JSON: %w", obj, err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("unmarshaling %T into map: %w", obj, err)
	}
	u := &unstructured.Unstructured{Object: m}
	if u.GroupVersionKind().Empty() {
		u.SetGroupVersionKind(gvk)
	}
	return u, nil
}

func copyUnstructuredInto(src *unstructured.Unstructured, dst client.Object) error {
	if dstU, ok := dst.(*unstructured.Unstructured); ok {
		cp := src.DeepCopy()
		dstU.Object = cp.Object
		return nil
	}
	raw, err := json.Marshal(src.Object)
	if err != nil {
		return fmt.Errorf("marshaling unstructured %s/%s: %w", src.GetNamespace(), src.GetName(), err)
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("unmarshaling unstructured into %T: %w", dst, err)
	}
	return nil
}

func nextResourceVersion(rv string) string {
	n, err := strconv.Atoi(rv)
	if err != nil || n < 1 {
		return "1"
	}
	return strconv.Itoa(n + 1)
}

func (c *inMemoryKubeClient) Get(_ context.Context, key client.ObjectKey, obj client.Object, _ ...client.GetOption) error {
	gvk, err := c.gvkForObject(obj)
	if err != nil {
		return err
	}
	lookup := inMemKey{
		Group:     gvk.Group,
		Kind:      gvk.Kind,
		Namespace: key.Namespace,
		Name:      key.Name,
	}
	c.mu.RLock()
	stored, ok := c.objects[lookup]
	c.mu.RUnlock()
	if !ok {
		return apierrors.NewNotFound(schema.GroupResource{
			Group:    gvk.Group,
			Resource: strings.ToLower(gvk.Kind) + "s",
		}, key.Name)
	}
	return copyUnstructuredInto(stored, obj)
}

func (c *inMemoryKubeClient) List(_ context.Context, list client.ObjectList, opts ...client.ListOption) error {
	listOpts := &client.ListOptions{}
	for _, opt := range opts {
		opt.ApplyToList(listOpts)
	}
	listGVK, err := c.gvkForObject(list)
	if err != nil {
		return err
	}
	itemKind := strings.TrimSuffix(listGVK.Kind, "List")

	c.mu.RLock()
	var matched []*unstructured.Unstructured
	for k, obj := range c.objects {
		if k.Group != listGVK.Group || k.Kind != itemKind {
			continue
		}
		if listOpts.Namespace != "" && k.Namespace != listOpts.Namespace {
			continue
		}
		if listOpts.LabelSelector != nil && !listOpts.LabelSelector.Matches(labelsSet(obj.GetLabels())) {
			continue
		}
		matched = append(matched, obj.DeepCopy())
	}
	c.mu.RUnlock()

	sort.Slice(matched, func(i, j int) bool {
		if matched[i].GetNamespace() != matched[j].GetNamespace() {
			return matched[i].GetNamespace() < matched[j].GetNamespace()
		}
		return matched[i].GetName() < matched[j].GetName()
	})

	if ul, ok := list.(*unstructured.UnstructuredList); ok {
		ul.Items = make([]unstructured.Unstructured, 0, len(matched))
		for _, item := range matched {
			ul.Items = append(ul.Items, *item)
		}
		return nil
	}

	rawItems := make([]map[string]any, 0, len(matched))
	for _, item := range matched {
		rawItems = append(rawItems, item.Object)
	}
	payload := map[string]any{
		"apiVersion": listGVK.GroupVersion().String(),
		"kind":       listGVK.Kind,
		"items":      rawItems,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshaling list %s: %w", listGVK.Kind, err)
	}
	return json.Unmarshal(raw, list)
}

type labelsSet map[string]string

func (l labelsSet) Has(label string) bool {
	_, ok := l[label]
	return ok
}

func (l labelsSet) Get(label string) string {
	return l[label]
}

func (c *inMemoryKubeClient) Create(_ context.Context, obj client.Object, _ ...client.CreateOption) error {
	u, err := c.toUnstructured(obj)
	if err != nil {
		return err
	}
	gvk := u.GroupVersionKind()
	key := inMemKey{
		Group:     gvk.Group,
		Kind:      gvk.Kind,
		Namespace: u.GetNamespace(),
		Name:      u.GetName(),
	}

	c.mu.Lock()
	if _, exists := c.objects[key]; exists {
		c.mu.Unlock()
		return apierrors.NewAlreadyExists(schema.GroupResource{
			Group:    gvk.Group,
			Resource: strings.ToLower(gvk.Kind) + "s",
		}, u.GetName())
	}
	u.SetResourceVersion("1")
	c.objects[key] = u.DeepCopy()
	c.mu.Unlock()

	return copyUnstructuredInto(u, obj)
}

func (c *inMemoryKubeClient) Update(_ context.Context, obj client.Object, _ ...client.UpdateOption) error {
	u, err := c.toUnstructured(obj)
	if err != nil {
		return err
	}
	gvk := u.GroupVersionKind()
	key := inMemKey{
		Group:     gvk.Group,
		Kind:      gvk.Kind,
		Namespace: u.GetNamespace(),
		Name:      u.GetName(),
	}

	c.mu.Lock()
	existing, ok := c.objects[key]
	if ok {
		// Preserve existing status subresource on main-object Update, matching kube-apiserver behavior.
		if existingStatus, hasStatus := existing.Object["status"]; hasStatus {
			u.Object["status"] = deepCopyJSONValue(existingStatus)
		}
		u.SetResourceVersion(nextResourceVersion(existing.GetResourceVersion()))
	} else {
		u.SetResourceVersion("1")
	}
	c.objects[key] = u.DeepCopy()
	c.mu.Unlock()

	return copyUnstructuredInto(u, obj)
}

func (c *inMemoryKubeClient) Patch(_ context.Context, obj client.Object, patch client.Patch, _ ...client.PatchOption) error {
	u, err := c.toUnstructured(obj)
	if err != nil {
		return err
	}
	gvk := u.GroupVersionKind()
	key := inMemKey{
		Group:     gvk.Group,
		Kind:      gvk.Kind,
		Namespace: u.GetNamespace(),
		Name:      u.GetName(),
	}

	patchBytes, err := patch.Data(obj)
	if err != nil {
		return fmt.Errorf("computing patch data: %w", err)
	}
	var patchMap map[string]any
	if len(bytes.TrimSpace(patchBytes)) > 0 {
		if err := json.Unmarshal(patchBytes, &patchMap); err != nil {
			return fmt.Errorf("unmarshaling patch JSON: %w", err)
		}
	}

	c.mu.Lock()
	var merged *unstructured.Unstructured
	if existing, ok := c.objects[key]; ok {
		merged = existing.DeepCopy()
	} else {
		merged = u.DeepCopy()
	}
	if patchMap != nil {
		merged.Object = mergeJSONObjects(merged.Object, patchMap)
	}
	merged.SetGroupVersionKind(gvk)
	merged.SetResourceVersion(nextResourceVersion(merged.GetResourceVersion()))
	c.objects[key] = merged.DeepCopy()
	c.mu.Unlock()

	return copyUnstructuredInto(merged, obj)
}

func (c *inMemoryKubeClient) Delete(_ context.Context, obj client.Object, _ ...client.DeleteOption) error {
	gvk, err := c.gvkForObject(obj)
	if err != nil {
		return err
	}
	key := inMemKey{
		Group:     gvk.Group,
		Kind:      gvk.Kind,
		Namespace: obj.GetNamespace(),
		Name:      obj.GetName(),
	}
	c.mu.Lock()
	delete(c.objects, key)
	c.mu.Unlock()
	return nil
}

func (c *inMemoryKubeClient) DeleteAllOf(_ context.Context, obj client.Object, opts ...client.DeleteAllOfOption) error {
	delOpts := &client.DeleteAllOfOptions{}
	for _, opt := range opts {
		opt.ApplyToDeleteAllOf(delOpts)
	}
	gvk, err := c.gvkForObject(obj)
	if err != nil {
		return err
	}
	c.mu.Lock()
	for k := range c.objects {
		if k.Group == gvk.Group && k.Kind == gvk.Kind {
			if delOpts.Namespace == "" || k.Namespace == delOpts.Namespace {
				delete(c.objects, k)
			}
		}
	}
	c.mu.Unlock()
	return nil
}

func (c *inMemoryKubeClient) Status() client.SubResourceWriter {
	return &inMemorySubResourceClient{client: c, subResource: "status"}
}

func (c *inMemoryKubeClient) SubResource(subResource string) client.SubResourceClient {
	return &inMemorySubResourceClient{client: c, subResource: subResource}
}

func (c *inMemoryKubeClient) Scheme() *runtime.Scheme {
	return c.scheme
}

func (c *inMemoryKubeClient) RESTMapper() meta.RESTMapper {
	return c.mapper
}

func (c *inMemoryKubeClient) GroupVersionKindFor(obj runtime.Object) (schema.GroupVersionKind, error) {
	return c.gvkForObject(obj)
}

func (c *inMemoryKubeClient) IsObjectNamespaced(obj runtime.Object) (bool, error) {
	gvk, err := c.gvkForObject(obj)
	if err != nil {
		return false, err
	}
	if gvk.Group == "" && gvk.Kind == "Namespace" {
		return false, nil
	}
	if gvk.Group == "core.cnrm.cloud.google.com" && gvk.Kind == "ConfigConnector" {
		return false, nil
	}
	return true, nil
}

type inMemorySubResourceClient struct {
	client      *inMemoryKubeClient
	subResource string
}

var _ client.SubResourceClient = &inMemorySubResourceClient{}

func (s *inMemorySubResourceClient) Get(ctx context.Context, obj client.Object, subResource client.Object, opts ...client.SubResourceGetOption) error {
	return s.client.Get(ctx, client.ObjectKeyFromObject(obj), subResource)
}

func (s *inMemorySubResourceClient) Create(_ context.Context, obj client.Object, _ client.Object, _ ...client.SubResourceCreateOption) error {
	return nil
}

func (s *inMemorySubResourceClient) Update(_ context.Context, obj client.Object, _ ...client.SubResourceUpdateOption) error {
	u, err := s.client.toUnstructured(obj)
	if err != nil {
		return err
	}
	gvk := u.GroupVersionKind()
	key := inMemKey{
		Group:     gvk.Group,
		Kind:      gvk.Kind,
		Namespace: u.GetNamespace(),
		Name:      u.GetName(),
	}

	s.client.mu.Lock()
	var updated *unstructured.Unstructured
	if existing, ok := s.client.objects[key]; ok {
		updated = existing.DeepCopy()
		if statusVal, hasStatus := u.Object[s.subResource]; hasStatus {
			updated.Object[s.subResource] = deepCopyJSONValue(statusVal)
		}
		updated.SetResourceVersion(nextResourceVersion(existing.GetResourceVersion()))
	} else {
		updated = u.DeepCopy()
		updated.SetResourceVersion("1")
	}
	s.client.objects[key] = updated.DeepCopy()
	s.client.mu.Unlock()

	return copyUnstructuredInto(updated, obj)
}

func (s *inMemorySubResourceClient) Patch(_ context.Context, obj client.Object, patch client.Patch, _ ...client.SubResourcePatchOption) error {
	u, err := s.client.toUnstructured(obj)
	if err != nil {
		return err
	}
	gvk := u.GroupVersionKind()
	key := inMemKey{
		Group:     gvk.Group,
		Kind:      gvk.Kind,
		Namespace: u.GetNamespace(),
		Name:      u.GetName(),
	}

	patchBytes, err := patch.Data(obj)
	if err != nil {
		return fmt.Errorf("computing subresource patch data: %w", err)
	}
	var patchMap map[string]any
	if len(bytes.TrimSpace(patchBytes)) > 0 {
		if err := json.Unmarshal(patchBytes, &patchMap); err != nil {
			return fmt.Errorf("unmarshaling subresource patch JSON: %w", err)
		}
	}

	s.client.mu.Lock()
	var updated *unstructured.Unstructured
	if existing, ok := s.client.objects[key]; ok {
		updated = existing.DeepCopy()
	} else {
		updated = u.DeepCopy()
	}
	if patchMap != nil {
		if subVal, ok := patchMap[s.subResource].(map[string]any); ok {
			existingSub, _ := updated.Object[s.subResource].(map[string]any)
			if existingSub == nil {
				existingSub = make(map[string]any)
			}
			updated.Object[s.subResource] = mergeJSONObjects(existingSub, subVal)
		}
	}
	updated.SetResourceVersion(nextResourceVersion(updated.GetResourceVersion()))
	s.client.objects[key] = updated.DeepCopy()
	s.client.mu.Unlock()

	return copyUnstructuredInto(updated, obj)
}

func mergeJSONObjects(base, patch map[string]any) map[string]any {
	out := make(map[string]any, len(base))
	for k, v := range base {
		out[k] = deepCopyJSONValue(v)
	}
	for k, v := range patch {
		if v == nil {
			delete(out, k)
			continue
		}
		patchChild, pOK := v.(map[string]any)
		baseChild, bOK := out[k].(map[string]any)
		if pOK && bOK {
			out[k] = mergeJSONObjects(baseChild, patchChild)
		} else {
			out[k] = deepCopyJSONValue(v)
		}
	}
	return out
}

func deepCopyJSONValue(v any) any {
	switch tv := v.(type) {
	case map[string]any:
		cp := make(map[string]any, len(tv))
		for k, val := range tv {
			cp[k] = deepCopyJSONValue(val)
		}
		return cp
	case []any:
		cp := make([]any, len(tv))
		for i, elem := range tv {
			cp[i] = deepCopyJSONValue(elem)
		}
		return cp
	default:
		return v
	}
}

// CapturedKubeEvent records a Kubernetes Event emitted during clusterless preview reconciliation.
type CapturedKubeEvent struct {
	EventType string
	Reason    string
	Message   string
}

type capturingEventRecorder struct {
	mu     sync.Mutex
	events []CapturedKubeEvent
}

var _ record.EventRecorder = &capturingEventRecorder{}

func (r *capturingEventRecorder) Event(_ runtime.Object, eventtype, reason, message string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, CapturedKubeEvent{
		EventType: eventtype,
		Reason:    reason,
		Message:   message,
	})
}

func (r *capturingEventRecorder) Eventf(object runtime.Object, eventtype, reason, messageFmt string, args ...any) {
	r.Event(object, eventtype, reason, fmt.Sprintf(messageFmt, args...))
}

func (r *capturingEventRecorder) AnnotatedEventf(object runtime.Object, _ map[string]string, eventtype, reason, messageFmt string, args ...any) {
	r.Event(object, eventtype, reason, fmt.Sprintf(messageFmt, args...))
}

func (r *capturingEventRecorder) Events() []CapturedKubeEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]CapturedKubeEvent, len(r.events))
	copy(out, r.events)
	return out
}

func (r *capturingEventRecorder) Reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = nil
}

// inMemoryManager implements the subset of manager.Manager required by KCC reconcilers
// when invoked synchronously without starting a controller-runtime manager or live cluster.
type inMemoryManager struct {
	manager.Manager
	client        *inMemoryKubeClient
	scheme        *runtime.Scheme
	eventRecorder *capturingEventRecorder
	logger        logr.Logger
}

func newInMemoryManager(ctx context.Context, c *inMemoryKubeClient, eventRecorder *capturingEventRecorder) *inMemoryManager {
	return &inMemoryManager{
		client:        c,
		scheme:        c.Scheme(),
		eventRecorder: eventRecorder,
		logger:        klog.FromContext(ctx),
	}
}

func (m *inMemoryManager) GetClient() client.Client {
	return m.client
}

func (m *inMemoryManager) GetAPIReader() client.Reader {
	return m.client
}

func (m *inMemoryManager) GetEventRecorderFor(_ string) record.EventRecorder {
	return m.eventRecorder
}

func (m *inMemoryManager) GetScheme() *runtime.Scheme {
	return m.scheme
}

func (m *inMemoryManager) GetConfig() *rest.Config {
	return &rest.Config{}
}

func (m *inMemoryManager) GetLogger() logr.Logger {
	return m.logger
}

func (m *inMemoryManager) GetRESTMapper() meta.RESTMapper {
	return m.client.RESTMapper()
}
