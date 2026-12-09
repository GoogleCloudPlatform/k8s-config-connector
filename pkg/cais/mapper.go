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
	"strings"
	"sync"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Option configures a Mapper.
type Option func(*Mapper)

// WithReader sets the Kubernetes client.Reader used to resolve cross-resource
// references and harvest Project resources.
func WithReader(reader client.Reader) Option {
	return func(m *Mapper) {
		m.reader = reader
	}
}

// WithProjectNumberResolver configures a ProjectNumberResolver on the Mapper.
//
// Precedence:
//   - Numeric project IDs always pass through directly without calling resolvers.
//   - A *KRMProjectNumberResolver is used directly without wrapping (with any
//     WithProjectObjects manifests added to it).
//   - A *StaticProjectNumberResolver takes precedence over KRM Project harvesting.
//   - A *ChainProjectNumberResolver is evaluated in its explicit order (with KRM
//     Project harvesting appended if the chain does not already include one).
//   - Any other resolver (such as *CRMProjectNumberResolver or a custom resolver)
//     is consulted after KRM Project harvesting so offline/cluster Project status
//     avoids unnecessary external lookups.
func WithProjectNumberResolver(resolver ProjectNumberResolver) Option {
	return func(m *Mapper) {
		m.customProjectResolver = resolver
	}
}

// WithSchemaRevisionResolver configures an optional SchemaRevisionResolver used
// to resolve @<revision> suffixes for PubSubSchema CAI asset names.
func WithSchemaRevisionResolver(resolver SchemaRevisionResolver) Option {
	return func(m *Mapper) {
		m.schemaRevisionResolver = resolver
	}
}

// WithProjectObjects pre-populates the Mapper's KRM Project harvester with
// objects (typically the full unfiltered manifest set so Project resources
// remain available even when output is filtered by kind, name, or namespace).
func WithProjectObjects(objs []*unstructured.Unstructured) Option {
	return func(m *Mapper) {
		m.projectObjects = append(m.projectObjects, objs...)
	}
}

// Mapper maps KRM objects to official Google Cloud Asset Inventory (CAI) asset
// names (https://cloud.google.com/asset-inventory/docs/asset-names).
type Mapper struct {
	reader                 client.Reader
	projectObjects         []*unstructured.Unstructured
	customProjectResolver  ProjectNumberResolver
	schemaRevisionResolver SchemaRevisionResolver

	effectiveResolver ProjectNumberResolver

	cacheMu        sync.RWMutex
	projectCache   map[string]string
	schemaRevCache map[string]string
}

// NewMapper constructs a Mapper configured with the given functional options.
// By default, the Mapper operates strictly offline with zero GCP network calls.
func NewMapper(opts ...Option) *Mapper {
	m := &Mapper{
		projectCache:   make(map[string]string),
		schemaRevCache: make(map[string]string),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(m)
		}
	}

	switch r := m.customProjectResolver.(type) {
	case nil:
		m.effectiveResolver = NewKRMProjectNumberResolver(m.reader, m.projectObjects)
	case *KRMProjectNumberResolver:
		if r == nil {
			m.effectiveResolver = NewKRMProjectNumberResolver(m.reader, m.projectObjects)
		} else {
			r.AddObjects(m.projectObjects)
			m.effectiveResolver = r
		}
	case *StaticProjectNumberResolver:
		krmResolver := NewKRMProjectNumberResolver(m.reader, m.projectObjects)
		if r == nil {
			m.effectiveResolver = krmResolver
		} else {
			m.effectiveResolver = NewChainProjectNumberResolver(r, krmResolver)
		}
	case *ChainProjectNumberResolver:
		if r == nil {
			m.effectiveResolver = NewKRMProjectNumberResolver(m.reader, m.projectObjects)
		} else if r.containsKRMResolver() {
			r.addProjectObjects(m.projectObjects)
			m.effectiveResolver = r
		} else {
			krmResolver := NewKRMProjectNumberResolver(m.reader, m.projectObjects)
			m.effectiveResolver = NewChainProjectNumberResolver(r, krmResolver)
		}
	default:
		krmResolver := NewKRMProjectNumberResolver(m.reader, m.projectObjects)
		m.effectiveResolver = NewChainProjectNumberResolver(krmResolver, r)
	}

	return m
}

// MapObjects maps a slice of KRM unstructured objects to CAI asset name results.
// Any Project resources present in objs are automatically indexed for offline
// project-number resolution.
func (m *Mapper) MapObjects(ctx context.Context, objs []*unstructured.Unstructured) ([]CAISIdentityResult, error) {
	switch r := m.effectiveResolver.(type) {
	case *KRMProjectNumberResolver:
		r.AddObjects(objs)
	case *ChainProjectNumberResolver:
		r.addProjectObjects(objs)
	}
	results := make([]CAISIdentityResult, 0, len(objs))
	for _, u := range objs {
		if u == nil {
			continue
		}
		results = append(results, m.ResourceToCAISURL(ctx, u))
	}
	return results, nil
}

// ResourceToCAISURL maps a single KRM object to its official Cloud Asset
// Inventory asset name.
func (m *Mapper) ResourceToCAISURL(ctx context.Context, u *unstructured.Unstructured) CAISIdentityResult {
	if u == nil {
		return CAISIdentityResult{CAISURL: "unknown"}
	}
	gvk := u.GroupVersionKind()
	res := CAISIdentityResult{
		Group:     gvk.Group,
		Version:   gvk.Version,
		Kind:      gvk.Kind,
		Namespace: u.GetNamespace(),
		Name:      u.GetName(),
		CAISURL:   "unknown",
	}

	gk := gvk.GroupKind()

	// 1. Exclude kinds with no Cloud Asset Inventory asset type before calling GetIdentity.
	if nonCAIKinds[gk] {
		res.Error = nonCAIError(gk)
		return res
	}

	// 2. Preserve legacy unsupported-kind exclusions for CAI kinds whose identity
	// mapping is not yet supported.
	if unsupportedKinds[gk] {
		res.Error = "not yet supported"
		return res
	}

	// 3. Resolve KCC IdentityV2 via shared identity resolution helper.
	resolved, err := resolveObjectIdentity(ctx, m.reader, u)
	if err != nil {
		// CAI names storage.googleapis.com/Bucket globally without a project segment,
		// so allow offline StorageBucket manifests that omit project annotation/ref
		// to resolve from spec.resourceID / metadata.name.
		if gk == storageBucketGK && strings.Contains(err.Error(), "cannot resolve project") {
			url, fallbackErr := formatStorageBucketFallbackCAIURL(u)
			if fallbackErr != nil {
				res.Error = fallbackErr.Error()
				return res
			}
			res.CAISURL = url
			return res
		}
		res.Error = err.Error()
		return res
	}

	if resolved.isNil || !resolved.hasIdentity || resolved.idV2 == nil {
		return res
	}

	caisURL, err := m.formatCAIURLFromIdentity(ctx, gk, u, resolved.idV2)
	if err != nil {
		res.Error = err.Error()
		return res
	}

	res.CAISURL = caisURL
	return res
}

func (m *Mapper) resolveProjectNumber(ctx context.Context, target *unstructured.Unstructured, projectID string) (string, error) {
	key := strings.TrimPrefix(strings.TrimSpace(projectID), "projects/")
	if IsValidProjectNumber(key) {
		return key, nil
	}

	m.cacheMu.RLock()
	if cached, ok := m.projectCache[key]; ok {
		m.cacheMu.RUnlock()
		return cached, nil
	}
	m.cacheMu.RUnlock()

	var (
		num string
		err error
	)
	if aware, ok := m.effectiveResolver.(objectAwareProjectNumberResolver); ok {
		num, err = aware.resolveProjectNumberForObject(ctx, target, key)
	} else if m.effectiveResolver != nil {
		num, err = m.effectiveResolver.ResolveProjectNumber(ctx, key)
	}
	if err != nil {
		return "", err
	}
	if num == "" {
		return "", nil
	}
	normalized, err := normalizeProjectNumberValue(num)
	if err != nil {
		return "", err
	}

	m.cacheMu.Lock()
	m.projectCache[key] = normalized
	m.cacheMu.Unlock()
	return normalized, nil
}

func (m *Mapper) resolveSchemaRevision(ctx context.Context, projectID, schemaID string) (string, error) {
	cacheKey := fmt.Sprintf("projects/%s/schemas/%s", projectID, schemaID)

	m.cacheMu.RLock()
	if cached, ok := m.schemaRevCache[cacheKey]; ok {
		m.cacheMu.RUnlock()
		return cached, nil
	}
	m.cacheMu.RUnlock()

	rev, err := m.schemaRevisionResolver.ResolveSchemaRevision(ctx, projectID, schemaID)
	if err != nil {
		return "", err
	}
	if rev == "" {
		return "", nil
	}
	if !isValidPubSubSchemaRevision(rev) {
		return "", fmt.Errorf("invalid PubSubSchema revision ID %q", rev)
	}
	m.cacheMu.Lock()
	m.schemaRevCache[cacheKey] = rev
	m.cacheMu.Unlock()
	return rev, nil
}
