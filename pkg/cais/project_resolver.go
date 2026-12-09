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
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	resourcemanager "cloud.google.com/go/resourcemanager/apiv3"
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/gcp"
	"golang.org/x/oauth2"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	resourceManagerGroup = "resourcemanager.cnrm.cloud.google.com"
	projectKind          = "Project"
	defaultProjectTTL    = 4 * time.Hour
)

// ErrProjectNumberNotFound may be returned by a ProjectNumberResolver to indicate
// that a project ID was not found while allowing a ChainProjectNumberResolver to
// continue trying downstream resolvers.
var ErrProjectNumberNotFound = errors.New("project number not found")

// ProjectNumberResolver resolves a GCP project ID (or numeric project number)
// to its canonical numeric GCP project number string (for example, "123456789012").
//
// Returning ("", nil) or an explicit NotFound error (ErrProjectNumberNotFound,
// Kubernetes NotFound, gRPC NotFound, or Google API HTTP 404) indicates that
// this resolver has no mapping for projectID, allowing downstream resolvers in
// a ChainProjectNumberResolver to handle the lookup. Non-NotFound errors and
// context cancellation stop the chain immediately.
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
	if !isValidSingleSegment(id) {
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
		if prev, exists := out[projectID]; exists && prev != projectNum {
			return nil, fmt.Errorf("conflicting --project-number mappings for project %q: %q vs %q", projectID, prev, projectNum)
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
// satisfy IsValidProjectNumber. Conflicting mappings for the same normalized
// project ID are rejected deterministically.
func NewStaticProjectNumberResolver(mappings map[string]string) (*StaticProjectNumberResolver, error) {
	keys := make([]string, 0, len(mappings))
	for rawID := range mappings {
		keys = append(keys, rawID)
	}
	sort.Strings(keys)

	normalized := make(map[string]string, len(mappings))
	for _, rawID := range keys {
		rawNum := mappings[rawID]
		projectID, err := normalizeProjectIDKey(rawID)
		if err != nil {
			return nil, err
		}
		projectNum, err := normalizeProjectNumberValue(rawNum)
		if err != nil {
			return nil, fmt.Errorf("project %q: %w", projectID, err)
		}
		if prev, exists := normalized[projectID]; exists && prev != projectNum {
			return nil, fmt.Errorf("conflicting project number mappings for project %q: %q vs %q", projectID, prev, projectNum)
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

	mu               sync.RWMutex
	byProjectID      map[string]string
	clusterListed    bool
	listedNamespaces map[string]bool
}

// NewKRMProjectNumberResolver creates a KRMProjectNumberResolver pre-populated
// with any Project resources present in initialObjects.
func NewKRMProjectNumberResolver(reader client.Reader, initialObjects []*unstructured.Unstructured) *KRMProjectNumberResolver {
	r := &KRMProjectNumberResolver{
		reader:           reader,
		byProjectID:      make(map[string]string),
		listedNamespaces: make(map[string]bool),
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
	if r.byProjectID == nil {
		r.byProjectID = make(map[string]string)
	}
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
		if r.byProjectID == nil {
			r.byProjectID = make(map[string]string)
		}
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
			if err := ctx.Err(); err != nil {
				return "", err
			}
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
			getErr := r.reader.Get(ctx, client.ObjectKey{Namespace: refNamespace, Name: refName}, projObj)
			if cErr := contextErr(ctx, getErr); cErr != nil {
				return "", cErr
			}
			if getErr == nil {
				if projObj.GroupVersionKind().Kind == "" {
					projObj.SetGroupVersionKind(schema.GroupVersionKind{
						Group:   resourceManagerGroup,
						Version: "v1beta1",
						Kind:    projectKind,
					})
				}
				if pID, pNum, ok := extractProjectIDAndNumber(projObj); ok {
					r.mu.Lock()
					if r.byProjectID == nil {
						r.byProjectID = make(map[string]string)
					}
					r.byProjectID[pID] = pNum
					r.mu.Unlock()
					if pID == key {
						return pNum, nil
					}
				}
			}
		}
	}

	// 4. Lazy cached List of Project objects from reader, with namespace-scoped
	// fallback when cluster-wide List fails (e.g., namespace-scoped RBAC).
	if err := ctx.Err(); err != nil {
		return "", err
	}
	ns := ""
	if target != nil {
		ns = target.GetNamespace()
	}

	r.mu.RLock()
	alreadyListed := r.clusterListed || (ns != "" && r.listedNamespaces[ns])
	r.mu.RUnlock()

	if !alreadyListed {
		clusterList := newProjectUnstructuredList()
		clusterErr := r.reader.List(ctx, clusterList)
		if cErr := contextErr(ctx, clusterErr); cErr != nil {
			return "", cErr
		}
		if clusterErr == nil {
			r.indexProjectList(clusterList, true, "")
		} else if ns != "" {
			nsList := newProjectUnstructuredList()
			nsErr := r.reader.List(ctx, nsList, client.InNamespace(ns))
			if cErr := contextErr(ctx, nsErr); cErr != nil {
				return "", cErr
			}
			if nsErr == nil {
				r.indexProjectList(nsList, false, ns)
			}
		}
	}

	r.mu.RLock()
	num, ok = r.byProjectID[key]
	r.mu.RUnlock()
	if ok {
		return num, nil
	}
	return "", nil
}

func newProjectUnstructuredList() *unstructured.UnstructuredList {
	uList := &unstructured.UnstructuredList{}
	uList.SetGroupVersionKind(schema.GroupVersionKind{
		Group:   resourceManagerGroup,
		Version: "v1beta1",
		Kind:    projectKind + "List",
	})
	return uList
}

func (r *KRMProjectNumberResolver) indexProjectList(uList *unstructured.UnstructuredList, markCluster bool, markNamespace string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.byProjectID == nil {
		r.byProjectID = make(map[string]string)
	}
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
	if markCluster {
		r.clusterListed = true
	}
	if markNamespace != "" {
		if r.listedNamespaces == nil {
			r.listedNamespaces = make(map[string]bool)
		}
		r.listedNamespaces[markNamespace] = true
	}
}

func contextErr(ctx context.Context, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return nil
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
	if r == nil || r.mapper == nil {
		return "", nil
	}
	key, err := normalizeProjectIDKey(projectID)
	if err != nil {
		return "", err
	}
	if IsValidProjectNumber(key) {
		return key, nil
	}
	// Reject non-canonical numeric/signed strings (such as "012345", "+12345", "0",
	// "-12345", or overflowing digit strings like "99999999999999999999") before
	// delegating to ProjectMapper.LookupProjectNumber, which parses int64 directly
	// via strconv.ParseInt without querying Cloud Resource Manager.
	if _, parseErr := strconv.ParseInt(key, 10, 64); parseErr == nil || errors.Is(parseErr, strconv.ErrRange) {
		return "", fmt.Errorf("invalid project identifier %q: numeric project numbers must be positive 64-bit integers without leading zeros or sign", projectID)
	}
	if err := ctx.Err(); err != nil {
		return "", err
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

func isProjectNumberNotFoundError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrProjectNumberNotFound) || apierrors.IsNotFound(err) {
		return true
	}
	if status.Code(err) == codes.NotFound {
		return true
	}
	var gErr *googleapi.Error
	return errors.As(err, &gErr) && gErr.Code == http.StatusNotFound
}

func (c *ChainProjectNumberResolver) resolveProjectNumberForObject(ctx context.Context, target *unstructured.Unstructured, projectID string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	key := strings.TrimPrefix(strings.TrimSpace(projectID), "projects/")
	if IsValidProjectNumber(key) {
		return key, nil
	}
	if c == nil {
		return "", nil
	}
	var lastNotFoundErr error
	for _, r := range c.resolvers {
		if err := ctx.Err(); err != nil {
			return "", err
		}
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
			if cErr := contextErr(ctx, err); cErr != nil {
				return "", cErr
			}
			if isProjectNumberNotFoundError(err) {
				lastNotFoundErr = err
				continue
			}
			return "", err
		}
		if num != "" {
			normalized, normErr := normalizeProjectNumberValue(num)
			if normErr != nil {
				return "", normErr
			}
			return normalized, nil
		}
	}
	if lastNotFoundErr != nil {
		return "", lastNotFoundErr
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
			if typed != nil {
				return true
			}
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
