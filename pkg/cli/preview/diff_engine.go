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
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"regexp"
	"sort"
	"strings"

	mmdcl "github.com/GoogleCloudPlatform/declarative-resource-client-library/dcl"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// AdoptionEvalInput bundles all telemetry captured from a single synchronous reconcile pass
// of a local KCC manifest so the diff engine can classify the adoption outcome and field diffs.
type AdoptionEvalInput struct {
	Object            *unstructured.Unstructured
	ControllerType    k8s.ReconcilerType
	DefaultProject    string
	CAIName           string
	Reads             []CapturedGCPRead
	BlockedWrites     []BlockedGCPError
	StructuredDiffs   []*structuredreporting.Diff
	ReportedErrors    []error
	ReconcileErr      error
	FinalStoredObject *unstructured.Unstructured
	Events            []CapturedKubeEvent
}

// ignoredServerFields are server-generated metadata fields excluded from full-replacement PUT diffs
// and CREATE field summaries.
var ignoredServerFields = map[string]bool{
	"etag":             true,
	"selfLink":         true,
	"timeCreated":      true,
	"updated":          true,
	"creationTime":     true,
	"lastModifiedTime": true,
	"metageneration":   true,
	"generation":       true,
	"id":               true,
	"kind":             true,
	"projectNumber":    true,
	"createTime":       true,
	"updateTime":       true,
	"uid":              true,
	"locationType":     true,
}

// EvaluateAdoption runs the dual-signal diff engine and strict-priority 5-way classifier
// (IMMUTABLE_CONFLICT, CREATE, UPDATE, ERROR, NO_OP).
func EvaluateAdoption(input AdoptionEvalInput) ResourceAdoptionResult {
	res := ResourceAdoptionResult{}
	if input.Object != nil {
		res.APIVersion = input.Object.GetAPIVersion()
		res.Kind = input.Object.GetKind()
		res.Namespace = input.Object.GetNamespace()
		res.Name = input.Object.GetName()
	}
	res.ControllerType = string(input.ControllerType)

	// Populate planned blocked GCP calls.
	for _, bw := range input.BlockedWrites {
		res.PlannedCalls = append(res.PlannedCalls, PlannedGCPCall{
			Method:     bw.Method,
			URL:        bw.URL,
			UpdateMask: bw.UpdateMask,
		})
	}

	// Identify the primary live GCP read (skipping auxiliary IAM/CRM reads).
	primaryRead := findPrimaryRead(input.Object, input.Reads, input.BlockedWrites)
	var liveMap map[string]any
	liveExists := false
	if primaryRead != nil {
		res.TargetResource = formatTargetResource(primaryRead)
		if primaryRead.StatusCode >= 200 && primaryRead.StatusCode < 300 {
			liveExists = true
			if primaryRead.Body != "" {
				_ = json.Unmarshal([]byte(primaryRead.Body), &liveMap)
			}
		} else if primaryRead.StatusCode == http.StatusNotFound {
			liveExists = false
		}
	} else if len(input.BlockedWrites) > 0 {
		res.TargetResource = input.BlockedWrites[0].URL
	}
	res.LiveExists = liveExists

	// Collect all non-blocked errors from reconcile, structured reporting, and final status conditions.
	allErrors := collectAllErrors(input)
	var nonBlockedErrors []error
	for _, err := range allErrors {
		if err == nil || IsBlockedError(err) {
			continue
		}
		nonBlockedErrors = append(nonBlockedErrors, err)
	}

	// Check if structured diffs indicate a brand-new object.
	structuredIsNew := false
	for _, sd := range input.StructuredDiffs {
		if sd != nil && sd.IsNewObject {
			structuredIsNew = true
			break
		}
	}

	// Compute dual-signal field diffs when updating an existing resource.
	var wireDiffs []FieldDiff
	if liveExists && len(input.BlockedWrites) > 0 {
		for _, bw := range input.BlockedWrites {
			if isDeleteBlockedCall(bw) {
				continue
			}
			wireDiffs = append(wireDiffs, computeWireDiffs(liveMap, bw)...)
		}
	}
	mergedDiffs := mergeWithStructuredDiffs(wireDiffs, input.StructuredDiffs)

	// Priority 1: IMMUTABLE_CONFLICT
	immutableFields, isImmutable := detectImmutableConflict(liveExists, nonBlockedErrors, input.BlockedWrites)
	if isImmutable {
		res.Action = AdoptionActionImmutableConflict
		res.ImmutableFields = immutableFields
		res.Diffs = mergedDiffs
		res.Warnings = append(res.Warnings, "Resource cannot be adopted with the current manifest because one or more immutable fields differ from live GCP state; applying this manifest will fail.")
		for _, err := range nonBlockedErrors {
			res.Errors = appendUniqueString(res.Errors, err.Error())
		}
	} else if !liveExists && len(nonBlockedErrors) == 0 && (hasNonDeleteBlockedCall(input.BlockedWrites) || structuredIsNew) {
		// Priority 2: CREATE
		res.Action = AdoptionActionCreate
		res.Diffs = extractCreateDiffs(input.BlockedWrites, input.StructuredDiffs)
		res.Warnings = append(res.Warnings, "Resource was not found in GCP; applying this manifest will CREATE a new resource instead of adopting an existing one.")
		if input.CAIName != "" {
			res.Warnings = append(res.Warnings, fmt.Sprintf("--cai-name %q indicates intent to adopt an existing asset, but GCP returned NotFound (404); applying this manifest will CREATE a new resource.", input.CAIName))
		}
	} else if liveExists && len(nonBlockedErrors) == 0 && (len(input.BlockedWrites) > 0 || len(mergedDiffs) > 0) {
		// Priority 3: UPDATE
		res.Action = AdoptionActionUpdate
		res.Diffs = mergedDiffs
		if isOnlyManagedByCNRMAdd(mergedDiffs) {
			res.Warnings = append(res.Warnings, "The only planned mutation is adding the Config Connector ownership label 'labels.managed-by-cnrm: true'.")
		}
	} else if len(nonBlockedErrors) > 0 {
		// Priority 4: ERROR
		res.Action = AdoptionActionError
		for _, err := range nonBlockedErrors {
			res.Errors = appendUniqueString(res.Errors, err.Error())
		}
	} else if len(input.BlockedWrites) > 0 {
		// Defensive fail-safe: a blocked write (e.g. DELETE attempted when !liveExists)
		// must never fall through to NO_OP.
		res.Action = AdoptionActionError
		res.Errors = appendUniqueString(res.Errors, "unexpected DELETE mutation was attempted while no live GCP resource was observed")
	} else {
		// Priority 5: NO_OP
		res.Action = AdoptionActionNoOp
		if !liveExists {
			if primaryRead == nil {
				res.Warnings = append(res.Warnings, "No live GCP read was performed (reconciliation may have been skipped by annotation).")
			} else if primaryRead.StatusCode == http.StatusNotFound {
				res.Warnings = append(res.Warnings, "Resource was not found in GCP and no mutation was attempted.")
			} else {
				res.Warnings = append(res.Warnings, fmt.Sprintf("Live GCP read returned status %d and no mutation was attempted.", primaryRead.StatusCode))
			}
		}
	}

	// Optional --cai-name cross-check.
	if input.CAIName != "" {
		caiResult := CrossCheckCAIName(input.CAIName, input.Object, input.DefaultProject, input.Reads, input.BlockedWrites, primaryRead)
		res.CAICheck = caiResult
		if caiResult != nil && (caiResult.Status == CAICheckMismatch || caiResult.Status == CAICheckInvalid) {
			res.Warnings = append(res.Warnings, caiResult.Message)
		}
	}

	return res
}

func formatTargetResource(read *CapturedGCPRead) string {
	if read == nil {
		return ""
	}
	if read.Protocol == "grpc" && read.RequestBody != "" {
		var m map[string]any
		if err := json.Unmarshal([]byte(read.RequestBody), &m); err == nil {
			if name, ok := m["name"].(string); ok && name != "" {
				return fmt.Sprintf("%s (%s)", read.URL, name)
			}
		}
	}
	return read.URL
}

func findPrimaryRead(u *unstructured.Unstructured, reads []CapturedGCPRead, writes []BlockedGCPError) *CapturedGCPRead {
	if len(reads) == 0 {
		return nil
	}
	isIAMKind := u != nil && u.GroupVersionKind().Group == "iam.cnrm.cloud.google.com"
	isCRMKind := u != nil && u.GroupVersionKind().Group == "resourcemanager.cnrm.cloud.google.com"

	var candidates []*CapturedGCPRead
	for i := range reads {
		r := &reads[i]
		if isIAMKind && isAuxiliaryIAMRead(r) {
			// For IAM policy kinds targeting projects/folders/orgs (e.g. cloudresourcemanager.googleapis.com/...:getIamPolicy),
			// the IAM read itself is the primary read.
			candidates = append(candidates, r)
			continue
		}
		if !isIAMKind && isAuxiliaryIAMRead(r) {
			continue
		}
		if !isCRMKind && isAuxiliaryCRMRead(r) {
			continue
		}
		candidates = append(candidates, r)
	}
	if len(candidates) == 0 {
		return nil
	}

	// Prefer a candidate whose URL/service matches the first blocked write.
	if len(writes) > 0 {
		w := writes[0]
		wBase := stripQueryAndCustomMethod(w.URL)
		for i := len(candidates) - 1; i >= 0; i-- {
			cBase := stripQueryAndCustomMethod(candidates[i].URL)
			if cBase == wBase || (w.Method == "GRPC" && grpcServiceFromFullMethod(candidates[i].URL) == grpcServiceFromFullMethod(w.URL)) {
				return candidates[i]
			}
		}
	}

	// Prefer the last 2xx or 404 candidate.
	for i := len(candidates) - 1; i >= 0; i-- {
		sc := candidates[i].StatusCode
		if (sc >= 200 && sc < 300) || sc == http.StatusNotFound {
			return candidates[i]
		}
	}
	return candidates[len(candidates)-1]
}

func isAuxiliaryIAMRead(r *CapturedGCPRead) bool {
	urlLower := strings.ToLower(r.URL)
	for _, suffix := range []string{":getIamPolicy", ":testIamPermissions", "/GetIamPolicy", "/TestIamPermissions"} {
		if strings.Contains(urlLower, strings.ToLower(suffix)) {
			return true
		}
	}
	return false
}

func isAuxiliaryCRMRead(r *CapturedGCPRead) bool {
	urlLower := strings.ToLower(r.URL)
	if strings.Contains(urlLower, "cloudresourcemanager.googleapis.com/") {
		return true
	}
	for _, suffix := range []string{":getOrgPolicy", ":getEffectiveOrgPolicy", ":listOrgPolicies", ":getAncestry"} {
		if strings.Contains(urlLower, strings.ToLower(suffix)) {
			return true
		}
	}
	return false
}

func stripQueryAndCustomMethod(rawURL string) string {
	s := rawURL
	if q := strings.Index(s, "?"); q != -1 {
		s = s[:q]
	}
	if colon := strings.LastIndex(s, ":"); colon != -1 {
		if slash := strings.LastIndex(s, "/"); colon > slash {
			s = s[:colon]
		}
	}
	return s
}

func collectAllErrors(input AdoptionEvalInput) []error {
	var errs []error
	for _, e := range input.ReportedErrors {
		if e != nil {
			errs = append(errs, e)
		}
	}
	if input.ReconcileErr != nil {
		errs = append(errs, input.ReconcileErr)
	}
	// If reconcile returned nil (e.g. LifecycleHandler.HandleUnresolvableDeps returns nil),
	// check the final stored status.conditions for Ready=False failure reasons.
	if len(errs) == 0 && len(input.BlockedWrites) == 0 && input.FinalStoredObject != nil {
		if condErr := extractStatusConditionError(input.FinalStoredObject); condErr != nil {
			errs = append(errs, condErr)
		}
	}
	return errs
}

func extractStatusConditionError(u *unstructured.Unstructured) error {
	conditions, found, err := unstructured.NestedSlice(u.Object, "status", "conditions")
	if err != nil || !found {
		return nil
	}
	for _, rawCond := range conditions {
		cond, ok := rawCond.(map[string]any)
		if !ok {
			continue
		}
		cType, _ := cond["type"].(string)
		cStatus, _ := cond["status"].(string)
		reason, _ := cond["reason"].(string)
		msg, _ := cond["message"].(string)
		if cType == "Ready" && cStatus == "False" {
			switch reason {
			case k8s.DependencyNotFound, k8s.DependencyNotReady, k8s.DependencyInvalid,
				k8s.UpdateFailed, k8s.ManagementConflict, k8s.PreActuationTransformFailed, k8s.PostActuationTransformFailed:
				if msg != "" {
					return fmt.Errorf("%s: %s", reason, msg)
				}
				return fmt.Errorf("%s", reason)
			}
		}
	}
	return nil
}

var (
	tfImmutableListRe         = regexp.MustCompile(`cannot make changes to immutable field\(s\):\s*\[([^\]]+)\]`)
	directImmutableFieldRe    = regexp.MustCompile(`(?i)change to immutable field\s+([A-Za-z0-9_.\[\]]+)`)
	directCannotBeChangedRe   = regexp.MustCompile(`(?i)\b([A-Za-z0-9_.]+)\s+(?:is immutable|cannot be changed|cannot be updated)`)
	dclRecreateDiffFieldRe    = regexp.MustCompile(`Field Name:\s*([A-Za-z0-9_.-]+)`)
	dclRequiresRecreatePathRe = regexp.MustCompile(`(?i)field\s+([A-Za-z0-9_.]+)\s+(?:is immutable|requires recreation)`)
)

func detectImmutableConflict(liveExists bool, nonBlockedErrors []error, blockedWrites []BlockedGCPError) ([]string, bool) {
	if !liveExists {
		return nil, false
	}

	var fields []string
	conflict := false

	for _, err := range nonBlockedErrors {
		var immErr *k8s.ImmutableFieldsMutationError
		if errors.As(err, &immErr) {
			conflict = true
			fields = append(fields, parseImmutableFieldsFromMessage(immErr.Error())...)
			continue
		}

		var infeasibleErr mmdcl.ApplyInfeasibleError
		if errors.As(err, &infeasibleErr) {
			conflict = true
			fields = append(fields, parseImmutableFieldsFromMessage(infeasibleErr.Error())...)
			continue
		}
		var infeasiblePtr *mmdcl.ApplyInfeasibleError
		if errors.As(err, &infeasiblePtr) && infeasiblePtr != nil {
			conflict = true
			fields = append(fields, parseImmutableFieldsFromMessage(infeasiblePtr.Error())...)
			continue
		}

		msg := err.Error()
		lower := strings.ToLower(msg)
		if strings.Contains(lower, "change to immutable field") ||
			strings.Contains(lower, "immutable field") ||
			strings.Contains(lower, "is immutable") ||
			strings.Contains(lower, "cannot be changed") ||
			strings.Contains(lower, "cannot be updated") ||
			strings.Contains(lower, "would require recreation") {
			conflict = true
			fields = append(fields, parseImmutableFieldsFromMessage(msg)...)
		}
	}

	// Any blocked DELETE on an existing live resource signifies a destructive replace attempt.
	for _, bw := range blockedWrites {
		if isDeleteBlockedCall(bw) {
			conflict = true
			fields = append(fields, "(resource replacement via DELETE)")
		}
	}

	if !conflict {
		return nil, false
	}
	return uniqueSortedStrings(fields), true
}

func parseImmutableFieldsFromMessage(msg string) []string {
	var fields []string

	// Structured "Field Name: <field>" format used by TF ImmutableFieldsMutationError
	// (including sensitive "[redacted]" values and multi-field errors) and DCL ApplyInfeasibleError.
	for _, dm := range dclRecreateDiffFieldRe.FindAllStringSubmatch(msg, -1) {
		fields = append(fields, strings.TrimSpace(dm[1]))
	}

	// Bare TF ImmutableFieldsMutationError format without "Field Name:" entries:
	// e.g. "cannot make changes to immutable field(s): [location zone]"
	if len(fields) == 0 {
		if m := tfImmutableListRe.FindStringSubmatch(msg); len(m) == 2 {
			inner := strings.TrimSpace(m[1])
			for _, tok := range strings.Fields(inner) {
				tok = strings.Trim(tok, ",;:")
				if tok != "" {
					fields = append(fields, tok)
				}
			}
		}
	}

	// Direct greenfield format: "change to immutable field <path>"
	for _, dm := range directImmutableFieldRe.FindAllStringSubmatch(msg, -1) {
		fields = append(fields, strings.TrimSpace(dm[1]))
	}

	// DCL/Direct generic format: "field <path> is immutable / requires recreation"
	for _, dm := range dclRequiresRecreatePathRe.FindAllStringSubmatch(msg, -1) {
		fields = append(fields, strings.TrimSpace(dm[1]))
	}

	// Hand-written Direct format: "... location cannot be changed, actual: US, desired: EU"
	if len(fields) == 0 {
		for _, dm := range directCannotBeChangedRe.FindAllStringSubmatch(msg, -1) {
			candidate := strings.TrimSpace(dm[1])
			lower := strings.ToLower(candidate)
			if lower != "field" && lower != "resource" && lower != "it" && lower != "this" {
				fields = append(fields, candidate)
			}
		}
	}

	return uniqueSortedStrings(fields)
}

func isDeleteBlockedCall(bw BlockedGCPError) bool {
	if bw.Method == http.MethodDelete {
		return true
	}
	if bw.Method == "GRPC" {
		_, methodName, ok := strings.Cut(strings.TrimPrefix(bw.URL, "/"), "/")
		if ok && isASCIIPascalCase(methodName) {
			words := splitPascalCaseWords(methodName)
			if len(words) > 0 && words[0] == "Delete" {
				return true
			}
			if len(words) >= 2 && words[0] == "Batch" && words[1] == "Delete" {
				return true
			}
		}
	}
	return false
}

func hasNonDeleteBlockedCall(writes []BlockedGCPError) bool {
	for _, bw := range writes {
		if !isDeleteBlockedCall(bw) {
			return true
		}
	}
	return false
}

// computeWireDiffs compares the live GCP JSON object against a blocked mutating request payload,
// handling all three GCP mutation encodings:
// 1. JSON Merge Patch (PATCH with empty updateMask)
// 2. FieldMask partial update (PATCH or gRPC Update with non-empty updateMask)
// 3. Full replacement (PUT)
func computeWireDiffs(liveMap map[string]any, bw BlockedGCPError) []FieldDiff {
	if strings.TrimSpace(bw.Body) == "" {
		return nil
	}
	var desiredRaw map[string]any
	if err := json.Unmarshal([]byte(bw.Body), &desiredRaw); err != nil || desiredRaw == nil {
		return nil
	}

	updateMask := extractEffectiveUpdateMask(bw.UpdateMask, desiredRaw)

	// Mode 2: FieldMask-scoped partial update (REST PATCH with updateMask or gRPC Update*/PartialUpdate*)
	if len(updateMask) > 0 {
		allowBareUnwrap := bw.Method == "GRPC" || bw.Method == http.MethodPost
		desiredPayload := unwrapMutationPayload(desiredRaw, liveMap, updateMask, allowBareUnwrap)
		return diffFieldMask(liveMap, desiredPayload, updateMask)
	}

	// Mode 3: Full replacement (PUT)
	if bw.Method == http.MethodPut {
		return diffFullReplacement("", liveMap, desiredRaw)
	}

	// Mode 1: JSON Merge Patch (PATCH without updateMask, e.g. GCS StorageBucket, BigQueryDataset).
	// RFC 7396 JSON Merge Patch payloads are partial resource bodies, never gRPC Update*Request envelopes.
	if bw.Method == http.MethodPatch {
		return diffJSONMergePatch("", liveMap, desiredRaw)
	}
	if bw.Method == http.MethodPost || bw.Method == "GRPC" {
		desiredPayload := unwrapMutationPayload(desiredRaw, liveMap, nil, true)
		return diffJSONMergePatch("", liveMap, desiredPayload)
	}

	return nil
}

func extractEffectiveUpdateMask(explicitMask []string, body map[string]any) []string {
	var rawPaths []string
	for _, p := range explicitMask {
		for _, part := range strings.Split(p, ",") {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				rawPaths = append(rawPaths, trimmed)
			}
		}
	}
	if len(rawPaths) > 0 {
		return rawPaths
	}

	// Check updateMask / update_mask inside request body (common for gRPC & REST wrapper payloads).
	for _, key := range []string{"updateMask", "update_mask", "fieldMask", "field_mask"} {
		v, ok := body[key]
		if !ok || v == nil {
			continue
		}
		switch tv := v.(type) {
		case string:
			for _, part := range strings.Split(tv, ",") {
				if trimmed := strings.TrimSpace(part); trimmed != "" {
					rawPaths = append(rawPaths, trimmed)
				}
			}
		case map[string]any:
			if paths, ok := tv["paths"].([]any); ok {
				for _, p := range paths {
					if s, ok := p.(string); ok && strings.TrimSpace(s) != "" {
						rawPaths = append(rawPaths, strings.TrimSpace(s))
					}
				}
			}
		}
		if len(rawPaths) > 0 {
			return rawPaths
		}
	}
	return nil
}

func isPureRPCEnvelopeKey(k string) bool {
	switch k {
	case "updateMask", "update_mask",
		"fieldMask", "field_mask",
		"validateOnly", "validate_only",
		"requestId", "request_id",
		"allowMissing", "allow_missing":
		return true
	default:
		return false
	}
}

func isEnvelopeWrapperKey(k string) bool {
	if isPureRPCEnvelopeKey(k) {
		return true
	}
	switch k {
	case "force", "parent":
		return true
	default:
		return false
	}
}

// unwrapMutationPayload detects gRPC/GAPIC request wrappers such as
// {"topic": {...}, "updateMask": "labels"} or {"cluster": {...}, "updateMask": "serveNodes"}
// and returns the inner resource map.
func unwrapMutationPayload(body, liveMap map[string]any, updateMask []string, allowBareUnwrap bool) map[string]any {
	if len(body) == 0 {
		return body
	}
	// If any top-level key directly matches a mask path or liveMap key (excluding envelope keys),
	// body is already the resource object (e.g. {"template": {"labels": ...}}).
	hasConcreteMask := false
	for _, mp := range updateMask {
		if strings.TrimSpace(mp) == "*" {
			continue
		}
		hasConcreteMask = true
		firstSeg := strings.Split(mp, ".")[0]
		if _, _, found := lookupNormalizedKey(body, firstSeg); found {
			return body
		}
	}
	for k := range body {
		if isEnvelopeWrapperKey(k) {
			continue
		}
		if _, _, found := lookupNormalizedKey(liveMap, k); found {
			return body
		}
	}

	// Collect candidate nested resource maps excluding envelope/metadata wrapper keys
	// and exact-key user maps (labels, annotations, tags, etc.).
	// Reject unwrapping if any non-envelope, non-candidate key exists in body.
	var nestedCandidates []map[string]any
	hasPureRPCKey := false
	hasWrapperKey := false
	for k, v := range body {
		if isEnvelopeWrapperKey(k) {
			hasWrapperKey = true
			if isPureRPCEnvelopeKey(k) {
				hasPureRPCKey = true
			}
			continue
		}
		if isExactKeyMapSegment(k) {
			return body
		}
		if sub, ok := v.(map[string]any); ok {
			nestedCandidates = append(nestedCandidates, sub)
			continue
		}
		return body
	}

	if len(nestedCandidates) != 1 {
		return body
	}
	if !hasWrapperKey && !(len(body) == 1 && (allowBareUnwrap || hasConcreteMask)) {
		return body
	}

	candidate := nestedCandidates[0]
	// Confirm the nested map matches at least one concrete mask path.
	for _, mp := range updateMask {
		if strings.TrimSpace(mp) == "*" {
			continue
		}
		firstSeg := strings.Split(mp, ".")[0]
		if _, _, found := lookupNormalizedKey(candidate, firstSeg); found {
			return candidate
		}
	}
	if hasConcreteMask {
		// When concrete mask paths exist and none matched candidate, only unwrap an explicit
		// RPC envelope (e.g. {"topic": {}, "updateMask": "description"} clearing a field).
		if hasPureRPCKey {
			return candidate
		}
		return body
	}

	// No concrete mask paths (either empty updateMask on GRPC/POST, or wildcard "*").
	if hasPureRPCKey {
		return candidate
	}
	for k := range candidate {
		if _, _, found := lookupNormalizedKey(liveMap, k); found {
			return candidate
		}
	}
	return body
}

// diffJSONMergePatch computes diffs for RFC 7396 JSON Merge Patch payloads (PATCH without updateMask).
// Only keys explicitly present in desired are modified; explicit JSON null deletes existing keys.
func diffJSONMergePatch(prefix string, live, desired map[string]any) []FieldDiff {
	var diffs []FieldDiff
	exactKeys := isExactKeyMapPrefix(prefix)
	for k, desiredVal := range desired {
		if prefix == "" && ignoredServerFields[k] {
			continue
		}
		path := joinDiffPath(prefix, k)
		var liveVal any
		var liveHas bool
		if exactKeys {
			liveVal, liveHas = live[k]
		} else {
			_, liveVal, liveHas = lookupNormalizedKey(live, k)
		}

		if desiredVal == nil {
			if liveHas && liveVal != nil {
				diffs = append(diffs, FieldDiff{
					Op:   DiffOpRemove,
					Path: path,
					Old:  liveVal,
					New:  nil,
				})
			}
			continue
		}

		desiredSub, dIsMap := desiredVal.(map[string]any)
		liveSub, lIsMap := liveVal.(map[string]any)
		if dIsMap && lIsMap {
			diffs = append(diffs, diffJSONMergePatch(path, liveSub, desiredSub)...)
			continue
		}
		if dIsMap && (!liveHas || liveVal == nil) {
			// Flatten new map entries so e.g. labels added to a resource with no prior labels emit + labels.<k>.
			diffs = append(diffs, flattenAddedMap(path, desiredSub)...)
			continue
		}

		if !liveHas || liveVal == nil {
			diffs = append(diffs, FieldDiff{
				Op:   DiffOpAdd,
				Path: path,
				New:  desiredVal,
			})
			continue
		}

		if !semanticEqual(liveVal, desiredVal) {
			diffs = append(diffs, FieldDiff{
				Op:   DiffOpModify,
				Path: path,
				Old:  liveVal,
				New:  desiredVal,
			})
		}
	}
	return diffs
}

// diffFieldMask computes diffs strictly along the paths named in updateMask.
// For masked map fields (such as labels), full atomic map comparison is performed so omitted
// live keys are reported as removals ('-').
func diffFieldMask(live, desired map[string]any, updateMask []string) []FieldDiff {
	for _, maskPath := range updateMask {
		if strings.TrimSpace(maskPath) == "*" {
			return diffFullReplacement("", live, desired)
		}
	}
	var diffs []FieldDiff
	for _, maskPath := range updateMask {
		segs := splitNonEmpty(maskPath, ".")
		if len(segs) == 0 {
			continue
		}
		canonPath, liveVal, liveFound := lookupNestedNormalized(live, segs)
		desiredPath, desiredVal, desiredFound := lookupNestedNormalized(desired, segs)
		displayPath := desiredPath
		if displayPath == "" {
			displayPath = canonPath
		}
		if displayPath == "" {
			displayPath = formatStructuredFieldPath(maskPath)
		}

		liveMapVal, lIsMap := liveVal.(map[string]any)
		desiredMapVal, dIsMap := desiredVal.(map[string]any)
		if (lIsMap && liveFound) || (dIsMap && desiredFound) {
			diffs = append(diffs, diffAtomicMap(displayPath, liveMapVal, desiredMapVal)...)
			continue
		}

		switch {
		case (!liveFound || liveVal == nil) && desiredFound && desiredVal != nil:
			diffs = append(diffs, FieldDiff{Op: DiffOpAdd, Path: displayPath, New: desiredVal})
		case liveFound && liveVal != nil && (!desiredFound || desiredVal == nil):
			diffs = append(diffs, FieldDiff{Op: DiffOpRemove, Path: displayPath, Old: liveVal})
		case liveFound && desiredFound && !semanticEqual(liveVal, desiredVal):
			diffs = append(diffs, FieldDiff{Op: DiffOpModify, Path: displayPath, Old: liveVal, New: desiredVal})
		}
	}
	return diffs
}

// diffAtomicMap performs a full key-by-key comparison of a map replaced atomically (e.g., via FieldMask).
func diffAtomicMap(prefix string, live, desired map[string]any) []FieldDiff {
	var diffs []FieldDiff
	for k, dv := range desired {
		path := joinDiffPath(prefix, k)
		lv, exists := live[k]
		if dv == nil {
			if exists && lv != nil {
				diffs = append(diffs, FieldDiff{Op: DiffOpRemove, Path: path, Old: lv})
			}
			continue
		}
		if !exists || lv == nil {
			diffs = append(diffs, FieldDiff{Op: DiffOpAdd, Path: path, New: dv})
			continue
		}
		dSub, dMap := dv.(map[string]any)
		lSub, lMap := lv.(map[string]any)
		if dMap && lMap {
			diffs = append(diffs, diffAtomicMap(path, lSub, dSub)...)
			continue
		}
		if !semanticEqual(lv, dv) {
			diffs = append(diffs, FieldDiff{Op: DiffOpModify, Path: path, Old: lv, New: dv})
		}
	}
	for k, lv := range live {
		if lv == nil {
			continue
		}
		if _, exists := desired[k]; !exists {
			diffs = append(diffs, FieldDiff{Op: DiffOpRemove, Path: joinDiffPath(prefix, k), Old: lv})
		}
	}
	return diffs
}

// diffFullReplacement performs a full recursive comparison for HTTP PUT requests,
// ignoring server-generated metadata fields.
func diffFullReplacement(prefix string, live, desired map[string]any) []FieldDiff {
	var diffs []FieldDiff
	matchedLiveKeys := make(map[string]bool)
	exactKeys := isExactKeyMapPrefix(prefix)

	for k, dv := range desired {
		if prefix == "" && ignoredServerFields[k] {
			continue
		}
		path := joinDiffPath(prefix, k)
		var matchedKey string
		var lv any
		var liveHas bool
		if exactKeys {
			lv, liveHas = live[k]
			matchedKey = k
		} else {
			matchedKey, lv, liveHas = lookupNormalizedKey(live, k)
		}
		if liveHas {
			matchedLiveKeys[matchedKey] = true
		}

		if dv == nil {
			if liveHas && lv != nil {
				diffs = append(diffs, FieldDiff{Op: DiffOpRemove, Path: path, Old: lv})
			}
			continue
		}
		dSub, dIsMap := dv.(map[string]any)
		lSub, lIsMap := lv.(map[string]any)
		if dIsMap && lIsMap {
			diffs = append(diffs, diffFullReplacement(path, lSub, dSub)...)
			continue
		}
		if dIsMap && (!liveHas || lv == nil) {
			diffs = append(diffs, flattenAddedMap(path, dSub)...)
			continue
		}
		if !liveHas || lv == nil {
			diffs = append(diffs, FieldDiff{Op: DiffOpAdd, Path: path, New: dv})
			continue
		}
		if !semanticEqual(lv, dv) {
			diffs = append(diffs, FieldDiff{Op: DiffOpModify, Path: path, Old: lv, New: dv})
		}
	}

	for k, lv := range live {
		if prefix == "" && ignoredServerFields[k] {
			continue
		}
		if matchedLiveKeys[k] || lv == nil {
			continue
		}
		path := joinDiffPath(prefix, k)
		if lSub, ok := lv.(map[string]any); ok {
			diffs = append(diffs, flattenRemovedMap(path, lSub)...)
			continue
		}
		diffs = append(diffs, FieldDiff{Op: DiffOpRemove, Path: path, Old: lv})
	}
	return diffs
}

func flattenAddedMap(prefix string, m map[string]any) []FieldDiff {
	var diffs []FieldDiff
	for k, v := range m {
		if prefix == "" && ignoredServerFields[k] {
			continue
		}
		if v == nil {
			continue
		}
		path := joinDiffPath(prefix, k)
		if sub, ok := v.(map[string]any); ok && len(sub) > 0 {
			diffs = append(diffs, flattenAddedMap(path, sub)...)
			continue
		}
		diffs = append(diffs, FieldDiff{Op: DiffOpAdd, Path: path, New: v})
	}
	return diffs
}

func flattenRemovedMap(prefix string, m map[string]any) []FieldDiff {
	var diffs []FieldDiff
	for k, v := range m {
		if prefix == "" && ignoredServerFields[k] {
			continue
		}
		if v == nil {
			continue
		}
		path := joinDiffPath(prefix, k)
		if sub, ok := v.(map[string]any); ok && len(sub) > 0 {
			diffs = append(diffs, flattenRemovedMap(path, sub)...)
			continue
		}
		diffs = append(diffs, FieldDiff{Op: DiffOpRemove, Path: path, Old: v})
	}
	return diffs
}

// mergeWithStructuredDiffs combines wire-level diffs with structuredreporting.Diff fields,
// expanding map-typed Old/New values, skipping TF internal count keys (".%", ".#"),
// deduplicating normalized snake_case/camelCase paths, and sorting deterministically.
func mergeWithStructuredDiffs(wireDiffs []FieldDiff, structuredDiffs []*structuredreporting.Diff) []FieldDiff {
	seen := make(map[string]bool, len(wireDiffs))
	result := make([]FieldDiff, 0, len(wireDiffs))
	for _, wd := range wireDiffs {
		norm := normalizeDiffPathKey(wd.Path)
		if seen[norm] {
			continue
		}
		seen[norm] = true
		result = append(result, wd)
	}

	for _, sd := range structuredDiffs {
		if sd == nil {
			continue
		}
		for _, f := range sd.Fields {
			if isTerraformInternalMetaKey(f.ID) {
				continue
			}
			expanded := expandStructuredDiffField(f)
			for _, fd := range expanded {
				norm := normalizeDiffPathKey(fd.Path)
				if seen[norm] {
					continue
				}
				seen[norm] = true
				result = append(result, fd)
			}
		}
	}

	sortFieldDiffs(result)
	return result
}

func extractCreateDiffs(writes []BlockedGCPError, structuredDiffs []*structuredreporting.Diff) []FieldDiff {
	var wireAdds []FieldDiff
	for _, bw := range writes {
		if strings.TrimSpace(bw.Body) == "" {
			continue
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(bw.Body), &payload); err != nil || payload == nil {
			continue
		}
		unwrapped := unwrapCreatePayload(payload)
		wireAdds = append(wireAdds, flattenAddedMap("", unwrapped)...)
	}
	if len(wireAdds) > 0 {
		return mergeWithStructuredDiffs(wireAdds, nil)
	}
	return mergeWithStructuredDiffs(nil, structuredDiffs)
}

func isCreateWrapperMetaKey(k string) bool {
	switch k {
	case "parent", "requestId", "request_id", "validateOnly", "validate_only":
		return true
	}
	return (len(k) > 2 && strings.HasSuffix(k, "Id")) || (len(k) > 3 && strings.HasSuffix(k, "_id"))
}

func unwrapCreatePayload(payload map[string]any) map[string]any {
	// Unwrap gRPC/GAPIC Create*Request wrappers such as
	// {"parent": "...", "clusterId": "...", "cluster": {...}} or
	// {"requestId": "...", "dataset": {...}}.
	// Reject unwrapping if any non-wrapper resource field (including exact-key user maps
	// like labels/annotations/tags or top-level scalar fields like name/location) is present.
	var nestedMap map[string]any
	nestedCount := 0
	hasWrapperMeta := false
	for k, v := range payload {
		if isCreateWrapperMetaKey(k) {
			if _, isMap := v.(map[string]any); !isMap {
				hasWrapperMeta = true
				continue
			}
		}
		if isExactKeyMapSegment(k) {
			return payload
		}
		if sub, ok := v.(map[string]any); ok {
			nestedMap = sub
			nestedCount++
			continue
		}
		return payload
	}
	if hasWrapperMeta && nestedCount == 1 && nestedMap != nil {
		return nestedMap
	}
	return payload
}

func isTerraformInternalMetaKey(id string) bool {
	if id == "" || id == "%" || id == "#" {
		return true
	}
	return strings.HasSuffix(id, ".%") || strings.HasSuffix(id, ".#")
}

func expandStructuredDiffField(f structuredreporting.DiffField) []FieldDiff {
	displayPath := formatStructuredFieldPath(f.ID)
	oldVal := normalizeStructuredValue(f.Old)
	newVal := normalizeStructuredValue(f.New)

	oldMap, oldIsMap := toStringAnyMap(oldVal)
	newMap, newIsMap := toStringAnyMap(newVal)
	if oldIsMap || newIsMap {
		return diffAtomicMap(displayPath, oldMap, newMap)
	}

	oldEmpty := isEmptyStructuredValue(oldVal)
	newEmpty := isEmptyStructuredValue(newVal)
	switch {
	case oldEmpty && newEmpty:
		return nil
	case oldEmpty:
		return []FieldDiff{{Op: DiffOpAdd, Path: displayPath, New: newVal}}
	case newEmpty:
		return []FieldDiff{{Op: DiffOpRemove, Path: displayPath, Old: oldVal}}
	case !semanticEqual(oldVal, newVal):
		return []FieldDiff{{Op: DiffOpModify, Path: displayPath, Old: oldVal, New: newVal}}
	default:
		return nil
	}
}

func formatStructuredFieldPath(id string) string {
	// Preserve map keys verbatim after user-defined map segments (e.g. labels, userLabels, annotations).
	var out []string
	rest := id
	for {
		seg, after, hasDot := strings.Cut(rest, ".")
		out = append(out, snakeToLowerCamel(seg))
		if hasDot && isExactKeyMapSegment(seg) {
			return strings.Join(out, ".") + "." + after
		}
		if !hasDot {
			break
		}
		rest = after
	}
	return strings.Join(out, ".")
}

func normalizeStructuredValue(v any) any {
	if v == nil {
		return nil
	}
	rv := reflect.ValueOf(v)
	for rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil
		}
		rv = rv.Elem()
	}
	return rv.Interface()
}

func toStringAnyMap(v any) (map[string]any, bool) {
	if v == nil {
		return nil, false
	}
	switch m := v.(type) {
	case map[string]any:
		return m, true
	case map[string]string:
		out := make(map[string]any, len(m))
		for k, val := range m {
			out[k] = val
		}
		return out, true
	default:
		return nil, false
	}
}

func isEmptyStructuredValue(v any) bool {
	if v == nil {
		return true
	}
	if s, ok := v.(string); ok {
		return s == ""
	}
	return false
}

func isOnlyManagedByCNRMAdd(diffs []FieldDiff) bool {
	if len(diffs) != 1 {
		return false
	}
	d := diffs[0]
	return d.Op == DiffOpAdd && d.Path == "labels.managed-by-cnrm" && fmt.Sprintf("%v", d.New) == "true"
}

func lookupNormalizedKey(m map[string]any, targetKey string) (string, any, bool) {
	if m == nil {
		return "", nil, false
	}
	if v, ok := m[targetKey]; ok {
		return targetKey, v, true
	}
	normTarget := normalizeSegmentKey(targetKey)
	for k, v := range m {
		if normalizeSegmentKey(k) == normTarget {
			return k, v, true
		}
	}
	return "", nil, false
}

func isExactKeyMapSegment(seg string) bool {
	switch seg {
	case "labels", "userLabels", "user_labels", "resourceLabels", "resource_labels",
		"annotations", "resourceTags", "resource_tags", "tags":
		return true
	default:
		return false
	}
}

func isExactKeyMapPrefix(prefix string) bool {
	if prefix == "" {
		return false
	}
	lastSeg := prefix
	if idx := strings.LastIndex(prefix, "."); idx != -1 {
		lastSeg = prefix[idx+1:]
	}
	return isExactKeyMapSegment(lastSeg)
}

func lookupNestedNormalized(m map[string]any, segs []string) (string, any, bool) {
	if m == nil || len(segs) == 0 {
		return "", nil, false
	}
	cur := m
	matchedSegs := make([]string, 0, len(segs))
	exactNext := false
	for i, seg := range segs {
		var matchedKey string
		var val any
		var found bool
		if exactNext {
			if i < len(segs)-1 {
				fullKey := strings.Join(segs[i:], ".")
				if v, ok := cur[fullKey]; ok {
					matchedSegs = append(matchedSegs, fullKey)
					return strings.Join(matchedSegs, "."), v, true
				}
			}
			val, found = cur[seg]
			matchedKey = seg
		} else {
			matchedKey, val, found = lookupNormalizedKey(cur, seg)
		}
		if !found {
			return "", nil, false
		}
		matchedSegs = append(matchedSegs, matchedKey)
		if i == len(segs)-1 {
			return strings.Join(matchedSegs, "."), val, true
		}
		nextMap, ok := val.(map[string]any)
		if !ok {
			return "", nil, false
		}
		exactNext = isExactKeyMapSegment(matchedKey) || isExactKeyMapSegment(seg)
		cur = nextMap
	}
	return "", nil, false
}

func normalizeSegmentKey(s string) string {
	return strings.ToLower(strings.ReplaceAll(s, "_", ""))
}

// normalizeDiffPathKey normalizes paths so snake_case, camelCase, and TF single-item ".0."
// block paths deduplicate cleanly against wire JSON paths, while preserving verbatim user map keys
// under labels, userLabels, resourceLabels, annotations, resourceTags, and tags.
func normalizeDiffPathKey(path string) string {
	var out []string
	rest := path
	for {
		seg, after, hasDot := strings.Cut(rest, ".")
		if seg != "" && seg != "0" {
			out = append(out, normalizeSegmentKey(seg))
			if hasDot && isExactKeyMapSegment(seg) {
				return strings.Join(out, ".") + "." + after
			}
		}
		if !hasDot {
			break
		}
		rest = after
	}
	return strings.Join(out, ".")
}

func snakeToLowerCamel(s string) string {
	if !strings.Contains(s, "_") {
		return s
	}
	parts := strings.Split(s, "_")
	var b strings.Builder
	for i, p := range parts {
		if p == "" {
			continue
		}
		if i == 0 {
			b.WriteString(strings.ToLower(p))
		} else {
			b.WriteString(strings.ToUpper(p[:1]))
			if len(p) > 1 {
				b.WriteString(strings.ToLower(p[1:]))
			}
		}
	}
	return b.String()
}

func joinDiffPath(prefix, key string) string {
	if prefix == "" {
		return key
	}
	return prefix + "." + key
}

func semanticEqual(a, b any) bool {
	if reflect.DeepEqual(a, b) {
		return true
	}
	// Compare JSON representations to tolerate numeric type differences (e.g. int vs float64)
	// and stringified TF scalar equivalents (e.g. "true" vs true, "86400" vs 86400).
	aj, aErr := json.Marshal(a)
	bj, bErr := json.Marshal(b)
	if aErr == nil && bErr == nil && string(aj) == string(bj) {
		return true
	}
	as, aIsStr := a.(string)
	bs, bIsStr := b.(string)
	if aIsStr && !bIsStr && bErr == nil && as == string(bj) {
		return true
	}
	if bIsStr && !aIsStr && aErr == nil && bs == string(aj) {
		return true
	}
	return false
}

func sortFieldDiffs(diffs []FieldDiff) {
	sort.Slice(diffs, func(i, j int) bool {
		if diffs[i].Path != diffs[j].Path {
			return diffs[i].Path < diffs[j].Path
		}
		return diffs[i].Op < diffs[j].Op
	})
}

func uniqueSortedStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	set := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s == "" || set[s] {
			continue
		}
		set[s] = true
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

func appendUniqueString(slice []string, val string) []string {
	for _, existing := range slice {
		if existing == val {
			return slice
		}
	}
	return append(slice, val)
}
