// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0
package pubsub

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	transport_tpg "github.com/hashicorp/terraform-provider-google-beta/google-beta/transport"
)

func TestExpandPubsubSubscriptionCloudStorageConfigAvroConfig(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		in   interface{}
		want interface{}
	}{
		{
			name: "nil input",
			in:   nil,
			want: nil,
		},
		{
			name: "empty slice",
			in:   []interface{}{},
			want: nil,
		},
		{
			name: "empty block with nil element",
			in:   []interface{}{nil},
			want: map[string]interface{}{},
		},
		{
			name: "empty block with empty map",
			in:   []interface{}{map[string]interface{}{}},
			want: map[string]interface{}{},
		},
		{
			name: "write_metadata explicitly false",
			in:   []interface{}{map[string]interface{}{"write_metadata": false}},
			want: map[string]interface{}{"writeMetadata": false},
		},
		{
			name: "write_metadata explicitly true",
			in:   []interface{}{map[string]interface{}{"write_metadata": true}},
			want: map[string]interface{}{"writeMetadata": true},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := expandPubsubSubscriptionCloudStorageConfigAvroConfig(tc.in, nil, nil)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestExpandPubsubSubscriptionCloudStorageConfig_AvroConfig(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name          string
		avroConfig    interface{}
		wantHasAvro   bool
		wantAvroValue interface{}
	}{
		{
			name:        "omitted avro_config does not emit avroConfig key",
			avroConfig:  nil,
			wantHasAvro: false,
		},
		{
			name:        "empty avro_config slice does not emit avroConfig key",
			avroConfig:  []interface{}{},
			wantHasAvro: false,
		},
		{
			name:          "empty avro_config block with nil element emits empty object",
			avroConfig:    []interface{}{nil},
			wantHasAvro:   true,
			wantAvroValue: map[string]interface{}{},
		},
		{
			name:          "empty avro_config map emits empty object",
			avroConfig:    []interface{}{map[string]interface{}{}},
			wantHasAvro:   true,
			wantAvroValue: map[string]interface{}{},
		},
		{
			name:          "write_metadata false emits avroConfig with writeMetadata false",
			avroConfig:    []interface{}{map[string]interface{}{"write_metadata": false}},
			wantHasAvro:   true,
			wantAvroValue: map[string]interface{}{"writeMetadata": false},
		},
		{
			name:          "write_metadata true emits avroConfig with writeMetadata true",
			avroConfig:    []interface{}{map[string]interface{}{"write_metadata": true}},
			wantHasAvro:   true,
			wantAvroValue: map[string]interface{}{"writeMetadata": true},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			input := []interface{}{
				map[string]interface{}{
					"bucket":       "test-bucket",
					"max_duration": "300s",
					"avro_config":  tc.avroConfig,
				},
			}
			gotRaw, err := expandPubsubSubscriptionCloudStorageConfig(input, nil, nil)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			got, ok := gotRaw.(map[string]interface{})
			if !ok {
				t.Fatalf("expected map[string]interface{}, got %T", gotRaw)
			}
			avroVal, hasAvro := got["avroConfig"]
			if hasAvro != tc.wantHasAvro {
				t.Fatalf("has avroConfig = %v, want %v (full map: %#v)", hasAvro, tc.wantHasAvro, got)
			}
			if tc.wantHasAvro && !reflect.DeepEqual(avroVal, tc.wantAvroValue) {
				t.Errorf("avroConfig = %#v, want %#v", avroVal, tc.wantAvroValue)
			}
		})
	}
}

func TestFlattenPubsubSubscriptionCloudStorageConfigAvroConfig(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		in   interface{}
		want interface{}
	}{
		{
			name: "nil returns nil",
			in:   nil,
			want: nil,
		},
		{
			name: "empty avroConfig map from API preserves avro_config block",
			in:   map[string]interface{}{},
			want: []interface{}{
				map[string]interface{}{
					"write_metadata": nil,
				},
			},
		},
		{
			name: "writeMetadata false preserves avro_config block",
			in:   map[string]interface{}{"writeMetadata": false},
			want: []interface{}{
				map[string]interface{}{
					"write_metadata": false,
				},
			},
		},
		{
			name: "writeMetadata true preserves avro_config block",
			in:   map[string]interface{}{"writeMetadata": true},
			want: []interface{}{
				map[string]interface{}{
					"write_metadata": true,
				},
			},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := flattenPubsubSubscriptionCloudStorageConfigAvroConfig(tc.in, nil, nil)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestResourcePubsubSubscription_CloudStorageEmptyAvroConfigLifecycle(t *testing.T) {
	t.Parallel()

	var (
		mu             sync.Mutex
		stored         map[string]interface{}
		lastPutBody    map[string]interface{}
		lastPatchBody  map[string]interface{}
		lastUpdateMask string
	)

	normalizeCloudStorage := func(csc map[string]interface{}) map[string]interface{} {
		out := map[string]interface{}{
			"bucket":      csc["bucket"],
			"maxDuration": csc["maxDuration"],
			"state":       "ACTIVE",
		}
		if out["maxDuration"] == nil || out["maxDuration"] == "" {
			out["maxDuration"] = "300s"
		}
		if avroRaw, hasAvro := csc["avroConfig"]; hasAvro && avroRaw != nil {
			avroMap, _ := avroRaw.(map[string]interface{})
			if wm, ok := avroMap["writeMetadata"].(bool); ok && wm {
				out["avroConfig"] = map[string]interface{}{"writeMetadata": true}
			} else {
				// GCP Pub/Sub returns empty object for default avroConfig fields.
				out["avroConfig"] = map[string]interface{}{}
			}
		} else {
			out["textConfig"] = map[string]interface{}{}
		}
		return out
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		bodyBytes, _ := io.ReadAll(r.Body)

		switch r.Method {
		case http.MethodPut:
			var req map[string]interface{}
			if err := json.Unmarshal(bodyBytes, &req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			lastPutBody = req
			stored = map[string]interface{}{
				"name":                     "projects/test-project/subscriptions/test-sub",
				"topic":                    req["topic"],
				"ackDeadlineSeconds":       300,
				"messageRetentionDuration": "604800s",
				"expirationPolicy":         map[string]interface{}{"ttl": "2678400s"},
			}
			if csc, ok := req["cloudStorageConfig"].(map[string]interface{}); ok {
				stored["cloudStorageConfig"] = normalizeCloudStorage(csc)
			}
			_ = json.NewEncoder(w).Encode(stored)

		case http.MethodGet:
			if stored == nil {
				http.Error(w, `{"error":{"code":404,"message":"not found"}}`, http.StatusNotFound)
				return
			}
			_ = json.NewEncoder(w).Encode(stored)

		case http.MethodPatch:
			var req map[string]interface{}
			if err := json.Unmarshal(bodyBytes, &req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			lastPatchBody = req
			lastUpdateMask = r.URL.Query().Get("updateMask")
			sub, _ := req["subscription"].(map[string]interface{})
			if csc, ok := sub["cloudStorageConfig"].(map[string]interface{}); ok {
				stored["cloudStorageConfig"] = normalizeCloudStorage(csc)
			}
			_ = json.NewEncoder(w).Encode(stored)

		default:
			http.Error(w, "unsupported method", http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()

	res := ResourcePubsubSubscription()
	cfg := &transport_tpg.Config{
		Project:        "test-project",
		PubsubBasePath: srv.URL + "/v1/",
		Client:         srv.Client(),
	}

	makeConfig := func(avroConfig []interface{}) *terraform.ResourceConfig {
		csc := map[string]interface{}{
			"bucket":       "test-bucket",
			"max_duration": "300s",
		}
		if len(avroConfig) > 0 {
			csc["avro_config"] = avroConfig
		}
		return terraform.NewResourceConfigRaw(map[string]interface{}{
			"name":                 "test-sub",
			"project":              "test-project",
			"topic":                "projects/test-project/topics/test-topic",
			"cloud_storage_config": []interface{}{csc},
		})
	}

	// 1. Create with empty avro_config ({}).
	emptyAvroCfg := makeConfig([]interface{}{map[string]interface{}{}})
	diff, err := res.Diff(context.Background(), nil, emptyAvroCfg, cfg)
	if err != nil {
		t.Fatalf("Create Diff failed: %v", err)
	}
	state, diags := res.Apply(context.Background(), nil, diff, cfg)
	if diags.HasError() {
		t.Fatalf("Create Apply failed: %v", diags)
	}

	mu.Lock()
	putCSC, _ := lastPutBody["cloudStorageConfig"].(map[string]interface{})
	_, putHasAvro := putCSC["avroConfig"]
	storedCSC, _ := stored["cloudStorageConfig"].(map[string]interface{})
	_, storedHasAvro := storedCSC["avroConfig"]
	_, storedHasText := storedCSC["textConfig"]
	mu.Unlock()

	if !putHasAvro {
		t.Fatalf("PUT cloudStorageConfig missing avroConfig: %#v", putCSC)
	}
	if !storedHasAvro || storedHasText {
		t.Fatalf("stored subscription should have avroConfig (not textConfig): %#v", storedCSC)
	}
	if state.Attributes["cloud_storage_config.0.avro_config.#"] != "1" {
		t.Fatalf("state lost avro_config block after Create+Read: %#v", state.Attributes)
	}

	// 2. Steady-state Refresh + Diff must be empty (zero drift).
	refreshedState, diags := res.RefreshWithoutUpgrade(context.Background(), state, cfg)
	if diags.HasError() {
		t.Fatalf("Refresh failed: %v", diags)
	}
	steadyDiff, err := res.Diff(context.Background(), refreshedState, emptyAvroCfg, cfg)
	if err != nil {
		t.Fatalf("Steady-state Diff failed: %v", err)
	}
	if !steadyDiff.Empty() {
		t.Fatalf("expected empty steady-state diff for empty avro_config, got: %#v", steadyDiff.Attributes)
	}

	// 3. Update write_metadata true -> false must send avroConfig and preserve Avro format.
	trueAvroCfg := makeConfig([]interface{}{map[string]interface{}{"write_metadata": true}})
	diffTrue, err := res.Diff(context.Background(), refreshedState, trueAvroCfg, cfg)
	if err != nil {
		t.Fatalf("Update-to-true Diff failed: %v", err)
	}
	stateTrue, diags := res.Apply(context.Background(), refreshedState, diffTrue, cfg)
	if diags.HasError() {
		t.Fatalf("Update-to-true Apply failed: %v", diags)
	}

	falseAvroCfg := makeConfig([]interface{}{map[string]interface{}{"write_metadata": false}})
	diffFalse, err := res.Diff(context.Background(), stateTrue, falseAvroCfg, cfg)
	if err != nil {
		t.Fatalf("Update-to-false Diff failed: %v", err)
	}
	stateFalse, diags := res.Apply(context.Background(), stateTrue, diffFalse, cfg)
	if diags.HasError() {
		t.Fatalf("Update-to-false Apply failed: %v", diags)
	}

	mu.Lock()
	patchSub, _ := lastPatchBody["subscription"].(map[string]interface{})
	patchCSC, _ := patchSub["cloudStorageConfig"].(map[string]interface{})
	patchAvro, patchHasAvro := patchCSC["avroConfig"]
	storedCSC, _ = stored["cloudStorageConfig"].(map[string]interface{})
	_, storedHasAvro = storedCSC["avroConfig"]
	_, storedHasText = storedCSC["textConfig"]
	gotMask := lastUpdateMask
	mu.Unlock()

	if !patchHasAvro {
		t.Fatalf("PATCH cloudStorageConfig missing avroConfig on write_metadata=false: %#v", patchCSC)
	}
	if !reflect.DeepEqual(patchAvro, map[string]interface{}{"writeMetadata": false}) {
		t.Errorf("PATCH avroConfig = %#v, want writeMetadata=false", patchAvro)
	}
	if !strings.Contains(gotMask, "cloudStorageConfig") {
		t.Errorf("PATCH updateMask = %q, want cloudStorageConfig", gotMask)
	}
	if !storedHasAvro || storedHasText {
		t.Fatalf("stored subscription lost avroConfig on update to write_metadata=false: %#v", storedCSC)
	}
	if stateFalse.Attributes["cloud_storage_config.0.avro_config.#"] != "1" {
		t.Fatalf("state lost avro_config block after update to write_metadata=false: %#v", stateFalse.Attributes)
	}

	// 4. Out-of-band drift to textConfig must be detected and reconciled back to avroConfig.
	mu.Lock()
	stored["cloudStorageConfig"] = map[string]interface{}{
		"bucket":      "test-bucket",
		"maxDuration": "300s",
		"state":       "ACTIVE",
		"textConfig":  map[string]interface{}{},
	}
	mu.Unlock()

	driftedState, diags := res.RefreshWithoutUpgrade(context.Background(), stateFalse, cfg)
	if diags.HasError() {
		t.Fatalf("Drift Refresh failed: %v", diags)
	}
	driftDiff, err := res.Diff(context.Background(), driftedState, emptyAvroCfg, cfg)
	if err != nil {
		t.Fatalf("Drift Diff failed: %v", err)
	}
	if driftDiff.Empty() {
		t.Fatalf("expected non-empty diff when remote drifted to textConfig")
	}
	reconciledState, diags := res.Apply(context.Background(), driftedState, driftDiff, cfg)
	if diags.HasError() {
		t.Fatalf("Drift recovery Apply failed: %v", diags)
	}

	mu.Lock()
	storedCSC, _ = stored["cloudStorageConfig"].(map[string]interface{})
	_, storedHasAvro = storedCSC["avroConfig"]
	_, storedHasText = storedCSC["textConfig"]
	mu.Unlock()

	if !storedHasAvro || storedHasText {
		t.Fatalf("stored subscription did not recover avroConfig after drift: %#v", storedCSC)
	}
	finalDiff, err := res.Diff(context.Background(), reconciledState, emptyAvroCfg, cfg)
	if err != nil {
		t.Fatalf("Final Diff failed: %v", err)
	}
	if !finalDiff.Empty() {
		t.Fatalf("expected empty diff after drift recovery, got: %#v", finalDiff.Attributes)
	}

	// 5. Removing avro_config must omit avroConfig in PATCH, transition server to textConfig,
	// clear avro_config from TF state, and converge with an empty steady-state diff.
	mu.Lock()
	lastPatchBody = nil
	lastUpdateMask = ""
	mu.Unlock()

	textCfg := makeConfig(nil)
	removeDiff, err := res.Diff(context.Background(), reconciledState, textCfg, cfg)
	if err != nil {
		t.Fatalf("Remove-avro Diff failed: %v", err)
	}
	if removeDiff.Empty() {
		t.Fatalf("expected non-empty diff when removing avro_config")
	}
	textState, diags := res.Apply(context.Background(), reconciledState, removeDiff, cfg)
	if diags.HasError() {
		t.Fatalf("Remove-avro Apply failed: %v", diags)
	}

	mu.Lock()
	gotPatchBody := lastPatchBody
	gotMask = lastUpdateMask
	storedCSC, _ = stored["cloudStorageConfig"].(map[string]interface{})
	_, storedHasAvro = storedCSC["avroConfig"]
	_, storedHasText = storedCSC["textConfig"]
	mu.Unlock()

	if gotPatchBody == nil {
		t.Fatalf("expected PATCH request when removing avro_config")
	}
	patchSub, _ = gotPatchBody["subscription"].(map[string]interface{})
	patchCSC, _ = patchSub["cloudStorageConfig"].(map[string]interface{})
	if _, patchHasAvro := patchCSC["avroConfig"]; patchHasAvro {
		t.Fatalf("PATCH cloudStorageConfig should omit avroConfig when removed: %#v", patchCSC)
	}
	if !strings.Contains(gotMask, "cloudStorageConfig") {
		t.Errorf("PATCH updateMask = %q, want cloudStorageConfig", gotMask)
	}
	if storedHasAvro || !storedHasText {
		t.Fatalf("stored subscription should transition to textConfig when avro_config removed: %#v", storedCSC)
	}
	if avroCount := textState.Attributes["cloud_storage_config.0.avro_config.#"]; avroCount != "" && avroCount != "0" {
		t.Fatalf("expected avro_config cleared from state, got count=%q (attrs=%#v)", avroCount, textState.Attributes)
	}
	if _, hasWriteMetadata := textState.Attributes["cloud_storage_config.0.avro_config.0.write_metadata"]; hasWriteMetadata {
		t.Fatalf("expected write_metadata cleared from state: %#v", textState.Attributes)
	}

	refreshedTextState, diags := res.RefreshWithoutUpgrade(context.Background(), textState, cfg)
	if diags.HasError() {
		t.Fatalf("Text Refresh failed: %v", diags)
	}
	textSteadyDiff, err := res.Diff(context.Background(), refreshedTextState, textCfg, cfg)
	if err != nil {
		t.Fatalf("Text steady-state Diff failed: %v", err)
	}
	if !textSteadyDiff.Empty() {
		t.Fatalf("expected empty steady-state diff after transitioning to textConfig, got: %#v", textSteadyDiff.Attributes)
	}
}
