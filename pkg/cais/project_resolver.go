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

package cais

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	resourcemanager "cloud.google.com/go/resourcemanager/apiv3"
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/gcp"
	"golang.org/x/oauth2"
	"google.golang.org/api/option"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	resourceManagerGroup = "resourcemanager.cnrm.cloud.google.com"
	projectKind          = "Project"
	defaultProjectTTL    = 4 * time.Hour
)

// ProjectNumberResolver resolves a GCP project ID (or numeric project number)
// to its canonical numeric GCP project number string (for example, "123456789012").
//
// Returning ("", nil) indicates that this resolver has no mapping for projectID,
// allowing downstream resolvers in a chain to handle the lookup.
type ProjectNumberResolver interface {
	ResolveProjectNumber(ctx context.Context, projectID string) (string, error)
}

// objectAwareProjectNumberResolver is an optional internal interface implemented
// by resolvers that can also inspect the target KRM object (for example,
// spec.projectRef.name or a Project resource's own status.number).
type objectAwareProjectNumberResolver interface {
	ProjectNumberResolver
	resolveProjectNumberForObject(ctx context.Context, target *unstructured.Unstructured, projectID string) (string, error)
}

// IsValidProjectNumber reports whether s is a valid positive 64-bit decimal GCP
// project number without leading zeros (matching ^[1-9][0-9]{0,18}$ and fitting
// in a positive int64).
func IsValidProjectNumber(s string) bool {
	if len(s) == 0 || len(s) > 19 || s[0] < '1' || s[0] > '9' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return err == nil && n > 0
}

func normalizeProjectIDKey(raw string) (string, error) {
	id := strings.TrimPrefix(strings.TrimSpace(raw), "projects/")
	if id == "" || strings.Contains(id, "/") {
		return "", fmt.Errorf("invalid project ID %q", raw)
	}
	return id, nil
}

func normalizeProjectNumberValue(raw string) (string, error) {
	num := strings.TrimPrefix(strings.TrimSpace(raw), "projects/")
	if !IsValidProjectNumber(num) {
		return "", fmt.Errorf("invalid project number %q: must be a positive numeric string without leading zeros", raw)
	}
	return num, nil
}

// ParseProjectNumberMappings parses repeated <project-id>=<project-number> flag
// entries into a validated map of project ID to numeric project number.
func ParseProjectNumberMappings(entries []string) (map[string]string, error) {
	if len(entries) == 0 {
		return nil, nil
	}
	out := make(map[string]string, len(entries))
	for _, entry := range entries {
		rawID, rawNum, ok := strings.Cut(entry, "=")
		if !ok {
			return nil, fmt.Errorf("invalid --project-number value %q: expected <project-id>=<project-number>", entry)
		}
		projectID, err := normalizeProjectIDKey(rawID)
		if err != nil {
			return nil, fmt.Errorf("invalid --project-number entry %q: %w", entry, err)
		}
		projectNum, err := normalizeProjectNumberValue(rawNum)
		if err != nil {
			return nil, fmt.Errorf("invalid --project-number entry %q: %w", entry, err)
		}
		out[projectID] = projectNum
	}
	return out, nil
}

// StaticProjectNumberResolver resolves project IDs from an explicit in-memory map.
type StaticProjectNumberResolver struct {
	mappings map[string]string
}

// NewStaticProjectNumberResolver validates and constructs a StaticProjectNumberResolver.
// Optional "projects/" prefixes on keys and values are trimmed; all values must
// satisfy IsValidProjectNumber.
func NewStaticProjectNumberResolver(mappings map[string]string) (*StaticProjectNumberResolver, error) {
	normalized := make(map[string]string, len(mappings))
	for rawID, rawNum := range mappings {
		projectID, err := normalizeProjectIDKey(rawID)
		if err != nil {
			return nil, err
		}
		projectNum, err := normalizeProjectNumberValue(rawNum)
		if err != nil {
			return nil, fmt.Errorf("project %q: %w", projectID, err)
		}
		normalized[projectID] = projectNum
	}
	return &StaticProjectNumberResolver{mappings: normalized}, nil
}

// ResolveProjectNumber looks up projectID in the static map.
func (r *StaticProjectNumberResolver) ResolveProjectNumber(_ context.Context, projectID string) (string, error) {
	if r == nil {
		return "", nil
	}
	key := strings.TrimPrefix(strings.TrimSpace(projectID), "projects/")
	if IsValidProjectNumber(key) {
		return key, nil
	}
	if num, ok := r.mappings[key]; ok {
		return num, nil
	}
	return "", nil
}

// KRMProjectNumberResolver harvests GCP project numbers from KRM Project
// resources (resourcemanager.cnrm.cloud.google.com/Project) in provided objects
// and/or via a Kubernetes client.Reader (targeted Get on spec.projectRef.name
// and lazy cached ProjectList).
type KRMProjectNumberResolver struct {
	reader client.Reader

	mu          sync.RWMutex
	byProjectID map[string]string
	listOnce    sync.Once
}

// NewKRMProjectNumberResolver creates a KRMProjectNumberResolver pre-populated
// with any Project resources present in initialObjects.
func NewKRMProjectNumberResolver(reader client.Reader, initialObjects []*unstructured.Unstructured) *KRMProjectNumberResolver {
	r := &KRMProjectNumberResolver{
		reader:      reader,
		byProjectID: make(map[string]string),
	}
	r.AddObjects(initialObjects)
	return r
}

// AddObjects indexes any resourcemanager.cnrm.cloud.google.com Project objects
// carrying a valid status.number.
func (r *KRMProjectNumberResolver) AddObjects(objs []*unstructured.Unstructured) {
	if r == nil || len(objs) == 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, u := range objs {
		r.indexProjectLocked(u)
	}
}

func extractProjectIDAndNumber(u *unstructured.Unstructured) (string, string, bool) {
	if u == nil {
		return "", "", false
	}
	gvk := u.GroupVersionKind()
	if gvk.Group != resourceManagerGroup || gvk.Kind != projectKind {
		return "", "", false
	}
	rawNumber, found, err := unstructured.NestedString(u.Object, "status", "number")
	if err != nil || !found || rawNumber == "" {
		return "", "", false
	}
	num, err := normalizeProjectNumberValue(rawNumber)
	if err != nil {
		return "", "", false
	}
	projectID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		projectID = strings.TrimSpace(u.GetName())
	}
	if projectID == "" {
		return "", "", false
	}
	return projectID, num, true
}

func (r *KRMProjectNumberResolver) indexProjectLocked(u *unstructured.Unstructured) {
	if projectID, num, ok := extractProjectIDAndNumber(u); ok {
		r.byProjectID[projectID] = num
	}
}

// ResolveProjectNumber looks up projectID from indexed Project resources or via
// a lazy ProjectList query against the configured client.Reader.
func (r *KRMProjectNumberResolver) ResolveProjectNumber(ctx context.Context, projectID string) (string, error) {
	return r.resolveProjectNumberForObject(ctx, nil, projectID)
}

func (r *KRMProjectNumberResolver) resolveProjectNumberForObject(ctx context.Context, target *unstructured.Unstructured, projectID string) (string, error) {
	if r == nil {
		return "", nil
	}
	key := strings.TrimPrefix(strings.TrimSpace(projectID), "projects/")
	if IsValidProjectNumber(key) {
		return key, nil
	}

	// 1. Check if the target object itself is a Project with status.number.
	if ownID, ownNum, ok := extractProjectIDAndNumber(target); ok && ownID == key {
		r.mu.Lock()
		r.byProjectID[ownID] = ownNum
		r.mu.Unlock()
		return ownNum, nil
	}

	// 2. Check already-indexed Project objects.
	r.mu.RLock()
	num, ok := r.byProjectID[key]
	r.mu.RUnlock()
	if ok {
		return num, nil
	}

	if r.reader == nil {
		return "", nil
	}

	// 3. Targeted Get when target specifies spec.projectRef.name.
	if target != nil {
		refName, found, err := unstructured.NestedString(target.Object, "spec", "projectRef", "name")
		if err == nil && found && refName != "" {
			refNamespace, _, _ := unstructured.NestedString(target.Object, "spec", "projectRef", "namespace")
			if refNamespace == "" {
				refNamespace = target.GetNamespace()
			}
			projObj := &unstructured.Unstructured{}
			projObj.SetGroupVersionKind(schema.GroupVersionKind{
				Group:   resourceManagerGroup,
				Version: "v1beta1",
				Kind:    projectKind,
			})
			if err := r.reader.Get(ctx, client.ObjectKey{Namespace: refNamespace, Name: refName}, projObj); err == nil {
				if pID, pNum, ok := extractProjectIDAndNumber(projObj); ok {
					r.mu.Lock()
					r.byProjectID[pID] = pNum
					r.mu.Unlock()
					if pID == key {
						return pNum, nil
					}
				}
			}
		}
	}

	// 4. Lazy one-shot List of Project objects from reader.
	r.listOnce.Do(func() {
		uList := &unstructured.UnstructuredList{}
		uList.SetGroupVersionKind(schema.GroupVersionKind{
			Group:   resourceManagerGroup,
			Version: "v1beta1",
			Kind:    projectKind + "List",
		})
		if err := r.reader.List(ctx, uList); err != nil {
			// Gracefully ignore list errors (e.g., offline reader or restricted RBAC).
			return
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		for i := range uList.Items {
			item := &uList.Items[i]
			if item.GroupVersionKind().Kind == "" {
				item.SetGroupVersionKind(schema.GroupVersionKind{
					Group:   resourceManagerGroup,
					Version: "v1beta1",
					Kind:    projectKind,
				})
			}
			r.indexProjectLocked(item)
		}
	})

	r.mu.RLock()
	num, ok = r.byProjectID[key]
	r.mu.RUnlock()
	if ok {
		return num, nil
	}
	return "", nil
}

// CRMProjectNumberResolver resolves GCP project IDs to numeric project numbers
// via the Cloud Resource Manager v3 API with an in-memory cache.
// This resolver makes GCP network calls and is strictly opt-in.
type CRMProjectNumberResolver struct {
	client *resourcemanager.ProjectsClient
	mapper *projects.ProjectMapper
}

// NewCRMProjectNumberResolver constructs an opt-in online Cloud Resource Manager
// project number resolver. When oauth2Token is non-empty, it authenticates using
// a static OAuth 2.0 token; otherwise it uses Application Default Credentials.
func NewCRMProjectNumberResolver(ctx context.Context, oauth2Token string, extraOpts ...option.ClientOption) (*CRMProjectNumberResolver, error) {
	opts := []option.ClientOption{
		option.WithUserAgent(gcp.KCCUserAgent()),
	}
	if oauth2Token != "" {
		opts = append(opts, option.WithTokenSource(oauth2.StaticTokenSource(&oauth2.Token{
			AccessToken: oauth2Token,
		})))
	}
	opts = append(opts, extraOpts...)

	projectsClient, err := resourcemanager.NewProjectsRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building Cloud Resource Manager client: %w", err)
	}
	projectCache := projects.NewProjectCache(projectsClient, defaultProjectTTL)
	return &CRMProjectNumberResolver{
		client: projectsClient,
		mapper: projects.NewProjectMapper(projectCache),
	}, nil
}

// ResolveProjectNumber looks up projectID via the cached Cloud Resource Manager mapper.
func (r *CRMProjectNumberResolver) ResolveProjectNumber(ctx context.Context, projectID string) (string, error) {
	if r == nil {
		return "", nil
	}
	key := strings.TrimPrefix(strings.TrimSpace(projectID), "projects/")
	if IsValidProjectNumber(key) {
		return key, nil
	}
	num, err := r.mapper.LookupProjectNumber(ctx, key)
	if err != nil {
		return "", err
	}
	numStr := strconv.FormatInt(num, 10)
	if !IsValidProjectNumber(numStr) {
		return "", fmt.Errorf("Cloud Resource Manager returned invalid project number %q for project %q", numStr, key)
	}
	return numStr, nil
}

// Close releases resources held by the underlying Cloud Resource Manager client.
func (r *CRMProjectNumberResolver) Close() error {
	if r == nil || r.client == nil {
		return nil
	}
	return r.client.Close()
}

// ChainProjectNumberResolver tries multiple ProjectNumberResolvers in order
// until one returns a project number.
type ChainProjectNumberResolver struct {
	resolvers []ProjectNumberResolver
}

// NewChainProjectNumberResolver creates a ChainProjectNumberResolver skipping nil entries.
func NewChainProjectNumberResolver(resolvers ...ProjectNumberResolver) *ChainProjectNumberResolver {
	filtered := make([]ProjectNumberResolver, 0, len(resolvers))
	for _, r := range resolvers {
		if r != nil {
			filtered = append(filtered, r)
		}
	}
	return &ChainProjectNumberResolver{resolvers: filtered}
}

// ResolveProjectNumber resolves projectID using the first matching resolver in the chain.
func (c *ChainProjectNumberResolver) ResolveProjectNumber(ctx context.Context, projectID string) (string, error) {
	return c.resolveProjectNumberForObject(ctx, nil, projectID)
}

func (c *ChainProjectNumberResolver) resolveProjectNumberForObject(ctx context.Context, target *unstructured.Unstructured, projectID string) (string, error) {
	key := strings.TrimPrefix(strings.TrimSpace(projectID), "projects/")
	if IsValidProjectNumber(key) {
		return key, nil
	}
	if c == nil {
		return "", nil
	}
	var lastErr error
	for _, r := range c.resolvers {
		var (
			num string
			err error
		)
		if aware, ok := r.(objectAwareProjectNumberResolver); ok {
			num, err = aware.resolveProjectNumberForObject(ctx, target, key)
		} else {
			num, err = r.ResolveProjectNumber(ctx, key)
		}
		if err != nil {
			lastErr = err
			continue
		}
		if num != "" {
			normalized, normErr := normalizeProjectNumberValue(num)
			if normErr != nil {
				return "", normErr
			}
			return normalized, nil
		}
	}
	if lastErr != nil {
		return "", lastErr
	}
	return "", nil
}

func (c *ChainProjectNumberResolver) containsKRMResolver() bool {
	if c == nil {
		return false
	}
	for _, r := range c.resolvers {
		switch typed := r.(type) {
		case *KRMProjectNumberResolver:
			return true
		case *ChainProjectNumberResolver:
			if typed.containsKRMResolver() {
				return true
			}
		}
	}
	return false
}

func (c *ChainProjectNumberResolver) addProjectObjects(objs []*unstructured.Unstructured) {
	if c == nil || len(objs) == 0 {
		return
	}
	for _, r := range c.resolvers {
		switch typed := r.(type) {
		case *KRMProjectNumberResolver:
			typed.AddObjects(objs)
		case *ChainProjectNumberResolver:
			typed.addProjectObjects(objs)
		}
	}
}
