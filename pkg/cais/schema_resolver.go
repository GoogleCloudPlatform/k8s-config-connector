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
	"time"

	pubsub "cloud.google.com/go/pubsub/v2/apiv1"
	"cloud.google.com/go/pubsub/v2/apiv1/pubsubpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/gcp"
	"golang.org/x/oauth2"
	"google.golang.org/api/option"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

const defaultSchemaLookupTimeout = 10 * time.Second

// SchemaRevisionResolver resolves the active server-assigned revision ID
// (for example, "abc123ef") for a Pub/Sub schema.
//
// Returning ("", nil) indicates no revision ID is available.
type SchemaRevisionResolver interface {
	ResolveSchemaRevision(ctx context.Context, projectID, schemaID string) (string, error)
}

// ExtractPubSubSchemaRevision defensively inspects unstructured status fields
// of a PubSubSchema object for a server-assigned revision ID.
func ExtractPubSubSchemaRevision(u *unstructured.Unstructured) string {
	if u == nil {
		return ""
	}
	paths := [][]string{
		{"status", "observedState", "revisionId"},
		{"status", "observedState", "revisionID"},
		{"status", "revisionId"},
		{"status", "revisionID"},
	}
	for _, p := range paths {
		val, found, err := unstructured.NestedString(u.Object, p...)
		if err == nil && found && val != "" {
			return val
		}
	}
	return ""
}

// PubSubSchemaRevisionResolver queries the Pub/Sub Schema API to resolve the
// latest revision ID for a PubSubSchema resource, caching results in memory.
// This resolver makes GCP network calls and is strictly opt-in.
type PubSubSchemaRevisionResolver struct {
	client *pubsub.SchemaClient

	mu    sync.RWMutex
	cache map[string]string
}

// NewPubSubSchemaRevisionResolver constructs an opt-in online Pub/Sub schema
// revision resolver. When oauth2Token is non-empty, it authenticates using a
// static OAuth 2.0 token; otherwise it uses Application Default Credentials.
func NewPubSubSchemaRevisionResolver(ctx context.Context, oauth2Token string, extraOpts ...option.ClientOption) (*PubSubSchemaRevisionResolver, error) {
	opts := []option.ClientOption{
		option.WithUserAgent(gcp.KCCUserAgent()),
	}
	if oauth2Token != "" {
		opts = append(opts, option.WithTokenSource(oauth2.StaticTokenSource(&oauth2.Token{
			AccessToken: oauth2Token,
		})))
	}
	opts = append(opts, extraOpts...)

	schemaClient, err := pubsub.NewSchemaRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("building Pub/Sub schema client: %w", err)
	}
	return &PubSubSchemaRevisionResolver{
		client: schemaClient,
		cache:  make(map[string]string),
	}, nil
}

// ResolveSchemaRevision fetches and caches the latest revision ID of the schema
// projects/<projectID>/schemas/<schemaID> from the Pub/Sub API.
func (r *PubSubSchemaRevisionResolver) ResolveSchemaRevision(ctx context.Context, projectID, schemaID string) (string, error) {
	if r == nil || r.client == nil {
		return "", nil
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if !isValidSingleSegment(projectID) {
		return "", fmt.Errorf("invalid Pub/Sub schema project ID %q", projectID)
	}
	if !isValidSingleSegment(schemaID) || strings.Contains(schemaID, "@") {
		return "", fmt.Errorf("invalid Pub/Sub schema ID %q", schemaID)
	}
	name := fmt.Sprintf("projects/%s/schemas/%s", projectID, schemaID)

	r.mu.RLock()
	if rev, ok := r.cache[name]; ok {
		r.mu.RUnlock()
		return rev, nil
	}
	r.mu.RUnlock()

	callCtx := ctx
	var cancel context.CancelFunc
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		callCtx, cancel = context.WithTimeout(ctx, defaultSchemaLookupTimeout)
		defer cancel()
	}

	resp, err := r.client.GetSchema(callCtx, &pubsubpb.GetSchemaRequest{Name: name})
	if err != nil {
		return "", fmt.Errorf("getting Pub/Sub schema %q: %w", name, err)
	}
	rev := resp.GetRevisionId()
	if rev == "" {
		return "", nil
	}
	if !isValidPubSubSchemaRevision(rev) {
		return "", fmt.Errorf("Pub/Sub API returned invalid revision ID %q for schema %q", rev, name)
	}
	r.mu.Lock()
	r.cache[name] = rev
	r.mu.Unlock()
	return rev, nil
}

// Close releases resources held by the underlying Pub/Sub schema client.
func (r *PubSubSchemaRevisionResolver) Close() error {
	if r == nil || r.client == nil {
		return nil
	}
	return r.client.Close()
}
