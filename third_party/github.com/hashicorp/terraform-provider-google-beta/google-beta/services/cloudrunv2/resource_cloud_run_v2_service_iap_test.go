// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0
package cloudrunv2

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	transport_tpg "github.com/hashicorp/terraform-provider-google-beta/google-beta/transport"
)

func TestCloudRunV2ServiceIapEnabledSchema(t *testing.T) {
	t.Parallel()

	res := ResourceCloudRunV2Service()
	s, ok := res.Schema["iap_enabled"]
	if !ok {
		t.Fatalf("expected iap_enabled in ResourceCloudRunV2Service schema")
	}
	if s.Type != schema.TypeBool {
		t.Errorf("iap_enabled Type = %v, want %v", s.Type, schema.TypeBool)
	}
	if !s.Optional {
		t.Errorf("iap_enabled Optional = false, want true")
	}
	if s.Required {
		t.Errorf("iap_enabled Required = true, want false")
	}
	if s.Computed {
		t.Errorf("iap_enabled Computed = true, want false")
	}
	if s.ForceNew {
		t.Errorf("iap_enabled ForceNew = true, want false")
	}
	if s.Default != nil {
		t.Errorf("iap_enabled Default = %v, want nil", s.Default)
	}
	if s.Description == "" {
		t.Errorf("iap_enabled Description must not be empty")
	}
	if strings.Contains(strings.ToLower(s.Description), "terraform") {
		t.Errorf("iap_enabled Description %q must not reference terraform", s.Description)
	}
}

func TestCloudRunV2ServiceIapEnabledLifecycle(t *testing.T) {
	t.Parallel()

	const (
		project     = "tf-test-project"
		location    = "us-central1"
		serviceName = "tf-test-iap-service"
	)

	var (
		mu              sync.Mutex
		storedService   map[string]interface{}
		lastPostBody    map[string]interface{}
		lastPatchBody   map[string]interface{}
		lastPatchQuery  string
		postCount       int
		patchCount      int
		serviceResource = fmt.Sprintf("projects/%s/locations/%s/services/%s", project, location, serviceName)
		opName          = fmt.Sprintf("projects/%s/locations/%s/operations/op-1", project, location)
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		defer mu.Unlock()

		switch {
		case r.Method == http.MethodPost && r.URL.Path == fmt.Sprintf("/v2/projects/%s/locations/%s/services", project, location):
			var body map[string]interface{}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			postCount++
			lastPostBody = body
			storedService = map[string]interface{}{
				"name": serviceResource,
			}
			if desc, ok := body["description"]; ok {
				storedService["description"] = desc
			}
			if iap, ok := body["iapEnabled"].(bool); ok && iap {
				storedService["iapEnabled"] = true
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"name":     opName,
				"done":     true,
				"response": storedService,
			})

		case r.Method == http.MethodPatch && r.URL.Path == "/v2/"+serviceResource:
			var body map[string]interface{}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			patchCount++
			lastPatchBody = body
			lastPatchQuery = r.URL.RawQuery
			// Cloud Run v2 PATCH without updateMask performs full-resource replacement:
			// omitting "iapEnabled" resets iap_enabled to false (proto3 default).
			updated := map[string]interface{}{
				"name": serviceResource,
			}
			if desc, ok := body["description"]; ok {
				updated["description"] = desc
			}
			if iap, ok := body["iapEnabled"].(bool); ok && iap {
				updated["iapEnabled"] = true
			}
			storedService = updated
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"name":     opName,
				"done":     true,
				"response": storedService,
			})

		case r.Method == http.MethodGet && r.URL.Path == "/v2/"+opName:
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"name":     opName,
				"done":     true,
				"response": storedService,
			})

		case r.Method == http.MethodGet && r.URL.Path == "/v2/"+serviceResource:
			_ = json.NewEncoder(w).Encode(storedService)

		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	cfg := &transport_tpg.Config{
		Context:            context.Background(),
		Client:             server.Client(),
		Project:            project,
		PollInterval:       time.Millisecond,
		CloudRunV2BasePath: server.URL + "/v2/",
	}

	res := ResourceCloudRunV2Service()
	internalMap := schema.InternalMap(res.Schema)

	// 1. Create with iap_enabled unset: POST body must omit "iapEnabled"; Read sets false.
	dUnset, err := internalMap.Data(&terraform.InstanceState{}, &terraform.InstanceDiff{
		Attributes: map[string]*terraform.ResourceAttrDiff{
			"name":        {New: serviceName},
			"location":    {New: location},
			"description": {New: "unset-iap"},
		},
	})
	if err != nil {
		t.Fatalf("Data init (unset) failed: %v", err)
	}
	if err := res.Create(dUnset, cfg); err != nil {
		t.Fatalf("Create (unset) failed: %v", err)
	}
	if _, exists := lastPostBody["iapEnabled"]; exists {
		t.Fatalf("POST body for unset iap_enabled unexpectedly contained iapEnabled: %v", lastPostBody)
	}
	if got := dUnset.Get("iap_enabled").(bool); got {
		t.Fatalf("Read after unset Create: iap_enabled = true, want false")
	}

	// 2. Create with iap_enabled = true: POST body must include "iapEnabled": true; Read sets true.
	dEnabled, err := internalMap.Data(&terraform.InstanceState{}, &terraform.InstanceDiff{
		Attributes: map[string]*terraform.ResourceAttrDiff{
			"name":        {New: serviceName},
			"location":    {New: location},
			"description": {New: "v1"},
			"iap_enabled": {New: "true"},
		},
	})
	if err != nil {
		t.Fatalf("Data init (enabled) failed: %v", err)
	}
	if err := res.Create(dEnabled, cfg); err != nil {
		t.Fatalf("Create (enabled) failed: %v", err)
	}
	if postCount != 2 {
		t.Fatalf("postCount = %d, want 2", postCount)
	}
	if got, ok := lastPostBody["iapEnabled"].(bool); !ok || !got {
		t.Fatalf("POST body iapEnabled = (%v, %v), want (true, true)", lastPostBody["iapEnabled"], ok)
	}
	if got := dEnabled.Get("iap_enabled").(bool); !got {
		t.Fatalf("Read after enabled Create: iap_enabled = false, want true")
	}

	// 3. Update unrelated field (description) while iap_enabled remains true:
	// PATCH must preserve "iapEnabled": true.
	ctx := context.Background()
	state := dEnabled.State()
	diffPreserve, err := res.Diff(ctx, state, terraform.NewResourceConfigRaw(map[string]interface{}{
		"name":        serviceName,
		"location":    location,
		"description": "v2",
		"iap_enabled": true,
	}), cfg)
	if err != nil {
		t.Fatalf("Diff (preserve true) failed: %v", err)
	}
	if diffPreserve.Empty() {
		t.Fatalf("expected non-empty diff when description changes")
	}
	state, diags := res.Apply(ctx, state, diffPreserve, cfg)
	if diags.HasError() {
		t.Fatalf("Apply (preserve true) failed: %v", diags)
	}
	if patchCount != 1 {
		t.Fatalf("patchCount = %d, want 1", patchCount)
	}
	if strings.Contains(lastPatchQuery, "updateMask") {
		t.Fatalf("PATCH unexpectedly sent updateMask query: %q", lastPatchQuery)
	}
	if got, ok := lastPatchBody["iapEnabled"].(bool); !ok || !got {
		t.Fatalf("PATCH body (preserve true) iapEnabled = (%v, %v), want (true, true)", lastPatchBody["iapEnabled"], ok)
	}
	if state.Attributes["iap_enabled"] != "true" {
		t.Fatalf("state iap_enabled after preserve update = %q, want %q", state.Attributes["iap_enabled"], "true")
	}

	// 4. Update iap_enabled: true -> false:
	// Diff must detect change, PATCH omits "iapEnabled" (full-replace resets it to false), Read sets false.
	diffDisable, err := res.Diff(ctx, state, terraform.NewResourceConfigRaw(map[string]interface{}{
		"name":        serviceName,
		"location":    location,
		"description": "v2",
		"iap_enabled": false,
	}), cfg)
	if err != nil {
		t.Fatalf("Diff (true -> false) failed: %v", err)
	}
	if diffDisable.Empty() {
		t.Fatalf("expected non-empty diff when toggling iap_enabled true -> false")
	}
	state, diags = res.Apply(ctx, state, diffDisable, cfg)
	if diags.HasError() {
		t.Fatalf("Apply (true -> false) failed: %v", diags)
	}
	if patchCount != 2 {
		t.Fatalf("patchCount = %d, want 2", patchCount)
	}
	if _, exists := lastPatchBody["iapEnabled"]; exists {
		t.Fatalf("PATCH body (true -> false) unexpectedly contained iapEnabled: %v", lastPatchBody)
	}
	if state.Attributes["iap_enabled"] != "false" {
		t.Fatalf("state iap_enabled after disable update = %q, want %q", state.Attributes["iap_enabled"], "false")
	}

	// 5. Update iap_enabled: false -> true:
	// Diff must detect change, PATCH includes "iapEnabled": true, Read sets true.
	diffReenable, err := res.Diff(ctx, state, terraform.NewResourceConfigRaw(map[string]interface{}{
		"name":        serviceName,
		"location":    location,
		"description": "v2",
		"iap_enabled": true,
	}), cfg)
	if err != nil {
		t.Fatalf("Diff (false -> true) failed: %v", err)
	}
	if diffReenable.Empty() {
		t.Fatalf("expected non-empty diff when toggling iap_enabled false -> true")
	}
	state, diags = res.Apply(ctx, state, diffReenable, cfg)
	if diags.HasError() {
		t.Fatalf("Apply (false -> true) failed: %v", diags)
	}
	if patchCount != 3 {
		t.Fatalf("patchCount = %d, want 3", patchCount)
	}
	if got, ok := lastPatchBody["iapEnabled"].(bool); !ok || !got {
		t.Fatalf("PATCH body (false -> true) iapEnabled = (%v, %v), want (true, true)", lastPatchBody["iapEnabled"], ok)
	}
	if state.Attributes["iap_enabled"] != "true" {
		t.Fatalf("state iap_enabled after re-enable update = %q, want %q", state.Attributes["iap_enabled"], "true")
	}

	// 6. Update iap_enabled: true -> unset (removing iap_enabled from config):
	// Diff must detect removal (true -> false), PATCH omits "iapEnabled" (full-replace resets it),
	// Read sets false, and a subsequent Diff with iap_enabled still unset must be empty.
	diffUnset, err := res.Diff(ctx, state, terraform.NewResourceConfigRaw(map[string]interface{}{
		"name":        serviceName,
		"location":    location,
		"description": "v2",
	}), cfg)
	if err != nil {
		t.Fatalf("Diff (true -> unset) failed: %v", err)
	}
	if diffUnset.Empty() {
		t.Fatalf("expected non-empty diff when removing iap_enabled (true -> unset)")
	}
	iapAttrDiff, ok := diffUnset.Attributes["iap_enabled"]
	if !ok || iapAttrDiff.Old != "true" || iapAttrDiff.New != "false" || !iapAttrDiff.NewRemoved {
		t.Fatalf("unexpected iap_enabled diff for true -> unset: %+v", iapAttrDiff)
	}
	state, diags = res.Apply(ctx, state, diffUnset, cfg)
	if diags.HasError() {
		t.Fatalf("Apply (true -> unset) failed: %v", diags)
	}
	if patchCount != 4 {
		t.Fatalf("patchCount = %d, want 4", patchCount)
	}
	if strings.Contains(lastPatchQuery, "updateMask") {
		t.Fatalf("PATCH (true -> unset) unexpectedly sent updateMask query: %q", lastPatchQuery)
	}
	if _, exists := lastPatchBody["iapEnabled"]; exists {
		t.Fatalf("PATCH body (true -> unset) unexpectedly contained iapEnabled: %v", lastPatchBody)
	}
	if state.Attributes["iap_enabled"] != "false" {
		t.Fatalf("state iap_enabled after unset update = %q, want %q", state.Attributes["iap_enabled"], "false")
	}
	diffUnsetNoop, err := res.Diff(ctx, state, terraform.NewResourceConfigRaw(map[string]interface{}{
		"name":        serviceName,
		"location":    location,
		"description": "v2",
	}), cfg)
	if err != nil {
		t.Fatalf("Diff (unset convergence) failed: %v", err)
	}
	if !diffUnsetNoop.Empty() {
		t.Fatalf("expected empty diff after true -> unset convergence, got: %+v", diffUnsetNoop.Attributes)
	}

	// 7. Direct Read test when server omits vs returns "iapEnabled": true.
	mu.Lock()
	storedService = map[string]interface{}{"name": serviceResource}
	mu.Unlock()
	dRead := res.Data(state)
	if err := res.Read(dRead, cfg); err != nil {
		t.Fatalf("Read (omitted) failed: %v", err)
	}
	if got := dRead.Get("iap_enabled").(bool); got {
		t.Fatalf("Read (omitted) iap_enabled = true, want false")
	}

	mu.Lock()
	storedService = map[string]interface{}{"name": serviceResource, "iapEnabled": true}
	mu.Unlock()
	if err := res.Read(dRead, cfg); err != nil {
		t.Fatalf("Read (true) failed: %v", err)
	}
	if got := dRead.Get("iap_enabled").(bool); !got {
		t.Fatalf("Read (true) iap_enabled = false, want true")
	}
}
