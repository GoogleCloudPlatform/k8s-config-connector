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

package specdiff

import (
	"encoding/json"
	"fmt"
	"net/url"
	"reflect"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/httplogreport/classifier"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/httplogreport/fixture"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/httplogreport/logparser"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// Item represents a single field difference between create.yaml and update.yaml.
type Item struct {
	Path             string
	CreateVal        any
	UpdateVal        any
	SentInUpdateRPC  bool
	UpdateRPCDetail  string
	FinalStateMatch  bool
	FinalStateDetail string
}

// Differ computes deterministic KRM field diffs and correlates them against
// UPDATE-phase RPC requests and final GCP resource state.
type Differ struct {
	fix     *fixture.Data
	primary []*classifier.ClassifiedEntry
}

// New constructs a new Differ for the given fixture data and classified primary entries.
func New(fix *fixture.Data, primary []*classifier.ClassifiedEntry) *Differ {
	return &Differ{
		fix:     fix,
		primary: primary,
	}
}

// Compute returns the deterministic slice of spec/label diffs along with their
// update RPC coverage and final GCP state verification details.
func (d *Differ) Compute() []Item {
	if d.fix == nil || d.fix.PrimaryCreate == nil || d.fix.PrimaryUpdate == nil {
		return []Item{}
	}
	rawDiffs := DiffObjects(d.fix.PrimaryCreate.Obj, d.fix.PrimaryUpdate.Obj)
	if len(rawDiffs) == 0 {
		return []Item{}
	}

	var diffs []Item
	for _, item := range rawDiffs {
		// When a test runs with non-SSA create, omitting a field or map key in update.yaml
		// does not remove it from the Kubernetes object in kube-apiserver (it remains in GoldenObj).
		// Skip such retained fields so we do not falsely blame the controller for not clearing them.
		if item.UpdateVal == nil && d.fix.GoldenObj != nil && goldenObjectRetainsValue(d.fix.GoldenObj, item.Path, item.CreateVal) {
			continue
		}
		diffs = append(diffs, item)
	}
	if len(diffs) == 0 {
		return []Item{}
	}

	d.populateUpdateCoverage(diffs)
	d.populateFinalStateCoverage(diffs)
	return diffs
}

func goldenObjectRetainsValue(goldenObj *unstructured.Unstructured, diffPath string, createVal any) bool {
	if goldenObj == nil || createVal == nil {
		return false
	}
	val, found := lookupExactGoldenField(goldenObj.Object, diffPath)
	if !found || val == nil {
		return false
	}
	parts := strings.Split(diffPath, ".")
	if last := parts[len(parts)-1]; strings.HasSuffix(last, "Ref") {
		val = simplifyRefValue(last, val)
	}
	return ValuesMatch(val, createVal)
}

func lookupExactGoldenField(obj map[string]any, diffPath string) (any, bool) {
	if obj == nil || diffPath == "" {
		return nil, false
	}
	if strings.HasPrefix(diffPath, "metadata.labels.") {
		labelKey := strings.TrimPrefix(diffPath, "metadata.labels.")
		labels, found, err := unstructured.NestedMap(obj, "metadata", "labels")
		if err != nil || !found {
			return nil, false
		}
		v, ok := labels[labelKey]
		return v, ok
	}
	return lookupExactDottedSegments(obj, strings.Split(diffPath, "."))
}

func lookupExactDottedSegments(curr any, segments []string) (any, bool) {
	if len(segments) == 0 {
		return curr, true
	}
	m, ok := curr.(map[string]any)
	if !ok || m == nil {
		return nil, false
	}
	if joined := strings.Join(segments, "."); joined != segments[0] {
		if v, exists := m[joined]; exists {
			return v, true
		}
	}
	v, exists := m[segments[0]]
	if !exists {
		return nil, false
	}
	return lookupExactDottedSegments(v, segments[1:])
}

// DiffObjects computes the deterministic list of field changes between createObj and updateObj
// across .spec and .metadata.labels.
func DiffObjects(createObj, updateObj *unstructured.Unstructured) []Item {
	if createObj == nil || updateObj == nil {
		return []Item{}
	}
	diffs := make([]Item, 0)

	createSpec, _, _ := unstructured.NestedMap(createObj.Object, "spec")
	updateSpec, _, _ := unstructured.NestedMap(updateObj.Object, "spec")
	diffMapsRecursive(createSpec, updateSpec, "spec", &diffs)

	createLabels, _, _ := unstructured.NestedMap(createObj.Object, "metadata", "labels")
	updateLabels, _, _ := unstructured.NestedMap(updateObj.Object, "metadata", "labels")
	diffMapsRecursive(createLabels, updateLabels, "metadata.labels", &diffs)

	return diffs
}

func diffMapsRecursive(cMap, uMap map[string]any, prefix string, out *[]Item) {
	keySet := make(map[string]struct{})
	for k := range cMap {
		keySet[k] = struct{}{}
	}
	for k := range uMap {
		keySet[k] = struct{}{}
	}
	var keys []string
	for k := range keySet {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, k := range keys {
		path := prefix + "." + k
		cVal, cOk := cMap[k]
		uVal, uOk := uMap[k]

		if !cOk && uOk {
			if uSubMap, ok := uVal.(map[string]any); ok && !strings.HasSuffix(k, "Ref") {
				diffMapsRecursive(nil, uSubMap, path, out)
			} else {
				*out = append(*out, Item{Path: path, CreateVal: nil, UpdateVal: simplifyRefValue(k, uVal)})
			}
			continue
		}
		if cOk && !uOk {
			if cSubMap, ok := cVal.(map[string]any); ok && !strings.HasSuffix(k, "Ref") {
				diffMapsRecursive(cSubMap, nil, path, out)
			} else {
				*out = append(*out, Item{Path: path, CreateVal: simplifyRefValue(k, cVal), UpdateVal: nil})
			}
			continue
		}

		if strings.HasSuffix(k, "Ref") {
			cRef := simplifyRefValue(k, cVal)
			uRef := simplifyRefValue(k, uVal)
			if !ValuesMatch(cRef, uRef) {
				*out = append(*out, Item{Path: path, CreateVal: cRef, UpdateVal: uRef})
			}
			continue
		}

		cSubMap, cIsMap := cVal.(map[string]any)
		uSubMap, uIsMap := uVal.(map[string]any)
		if cIsMap && uIsMap {
			diffMapsRecursive(cSubMap, uSubMap, path, out)
			continue
		}

		if !ValuesMatch(cVal, uVal) {
			*out = append(*out, Item{Path: path, CreateVal: cVal, UpdateVal: uVal})
		}
	}
}

func simplifyRefValue(key string, val any) any {
	if !strings.HasSuffix(key, "Ref") && !strings.HasSuffix(key, "ref") {
		return val
	}
	m, ok := val.(map[string]any)
	if !ok {
		return val
	}
	if strings.EqualFold(key, "versionRef") {
		if ext, ok := m["external"].(string); ok && ext != "" {
			if idx := strings.LastIndex(ext, "/versions/"); idx != -1 {
				return ext[idx+len("/versions/"):]
			}
			return ext
		}
		if v, ok := m["version"].(string); ok && v != "" {
			return v
		}
		if name, ok := m["name"].(string); ok && name != "" {
			if strings.HasPrefix(name, "secretmanagersecretversion") {
				return "1"
			}
			return name
		}
	}
	if ext, ok := m["external"].(string); ok && ext != "" {
		return ext
	}
	if name, ok := m["name"].(string); ok && name != "" {
		return name
	}
	return val
}

func (d *Differ) populateUpdateCoverage(diffs []Item) {
	var updateMuts []*classifier.ClassifiedEntry
	for _, ce := range d.primary {
		if ce.Phase == logparser.PhaseUpdate &&
			ce.Entry.IsMutation() &&
			!ce.Entry.IsDelete() &&
			ce.Entry.Response.IsSuccess() {
			updateMuts = append(updateMuts, ce)
		}
	}

	allClientSide := true
	for _, item := range diffs {
		if !IsClientSideKRMField(item.Path) {
			allClientSide = false
			break
		}
	}
	if allClientSide {
		for i := range diffs {
			diffs[i].SentInUpdateRPC = true
			diffs[i].UpdateRPCDetail = "N/A (KCC client-side policy)"
		}
		return
	}

	if len(updateMuts) == 0 {
		for i := range diffs {
			diffs[i].SentInUpdateRPC = false
			diffs[i].UpdateRPCDetail = "No (0 Update RPCs)"
		}
		return
	}

	for i := range diffs {
		item := &diffs[i]
		if IsClientSideKRMField(item.Path) {
			item.SentInUpdateRPC = true
			item.UpdateRPCDetail = "N/A (KCC client-side policy)"
			continue
		}
		var matchedRpcs []string
		for _, mut := range updateMuts {
			body, _ := mut.Entry.Request.ParseJSONBody()
			if requestMatchesDiffItem(mut, body, *item) || d.requestMatchesRefTarget(body, *item) {
				matchedRpcs = append(matchedRpcs, fmt.Sprintf("#%d `%s`", mut.Index, mut.Entry.Request.Method))
			}
		}
		if len(matchedRpcs) > 0 {
			item.SentInUpdateRPC = true
			item.UpdateRPCDetail = fmt.Sprintf("Yes (%s)", strings.Join(matchedRpcs, ", "))
		} else {
			item.SentInUpdateRPC = false
			item.UpdateRPCDetail = "No"
		}
	}
}

func requestMatchesDiffItem(ce *classifier.ClassifiedEntry, body map[string]any, item Item) bool {
	hasValueAtPath := false
	// 1. Check JSON request body
	if body != nil {
		if foundVal, ok := findValueForDiffPath(body, item.Path); ok {
			hasValueAtPath = true
			if item.UpdateVal == nil {
				return foundVal == nil
			}
			if valuesCompatible(foundVal, item.UpdateVal, item.CreateVal, item.Path) {
				return true
			}
		} else if isZeroOrEmptyValue(item.UpdateVal) {
			return true
		}

		if !hasValueAtPath {
			if item.UpdateVal != nil && containsLeafValue(body, item.Path, item.UpdateVal) {
				return true
			}
			if item.UpdateVal != nil && !ValuesMatch(item.CreateVal, item.UpdateVal) && containsDistinctValueAnywhere(body, item.UpdateVal) {
				return true
			}
		}
	}

	// 2. Check updateMask coverage (important for cleared fields or custom/wrapped structures)
	if len(ce.UpdateMask) > 0 && updateMaskCoversPath(ce.UpdateMask, item.Path) {
		if item.UpdateVal == nil {
			return true
		}
		if body != nil && !hasValueAtPath && !containsOldValueAtPath(body, item.Path, item.CreateVal) {
			return true
		}
	}

	// 3. Check URL query parameters or custom action verb matching the field name
	uPath, query, hasQuery := strings.Cut(ce.Entry.Request.URL, "?")
	leafKey := lastMeaningfulPathSegment(item.Path)
	if colonIdx := strings.LastIndex(uPath, ":"); colonIdx != -1 {
		actionVerb := uPath[colonIdx+1:]
		if strings.Contains(normalizeKey(actionVerb), normalizeKey(leafKey)) {
			return true
		}
	}
	if hasQuery && query != "" {
		if vals, err := url.ParseQuery(query); err == nil {
			for k, vs := range vals {
				if normalizeKey(k) == normalizeKey(leafKey) && len(vs) > 0 {
					return true
				}
			}
		}
	}

	return false
}

func (d *Differ) resolvedRefValues(val any) []string {
	s, ok := val.(string)
	if !ok || s == "" {
		return nil
	}
	res := []string{s}
	if d.fix != nil {
		for _, dep := range d.fix.Dependencies {
			if dep != nil && dep.Name == s && dep.ResourceID != "" && dep.ResourceID != s {
				res = append(res, dep.ResourceID)
			}
		}
	}
	return res
}

func (d *Differ) requestMatchesRefTarget(body map[string]any, item Item) bool {
	if body == nil || !strings.HasSuffix(item.Path, "Ref") {
		return false
	}
	updateTargets := d.resolvedRefValues(item.UpdateVal)
	if len(updateTargets) == 0 {
		return false
	}
	createTargets := d.resolvedRefValues(item.CreateVal)
	return containsRefTargetAnywhere(body, updateTargets, createTargets)
}

func stringMatchesRefTargets(s string, targets []string) bool {
	for _, t := range targets {
		if s == t || strings.HasSuffix(s, "/"+t) || strings.Contains(s, "/"+t+"/") {
			return true
		}
	}
	return false
}

func containsRefTargetAnywhere(curr any, updateTargets, createTargets []string) bool {
	switch v := curr.(type) {
	case map[string]any:
		for _, child := range v {
			if containsRefTargetAnywhere(child, updateTargets, createTargets) {
				return true
			}
		}
	case []any:
		for _, elem := range v {
			if containsRefTargetAnywhere(elem, updateTargets, createTargets) {
				return true
			}
		}
	case string:
		if stringMatchesRefTargets(v, updateTargets) && !stringMatchesRefTargets(v, createTargets) {
			return true
		}
	}
	return false
}

func (d *Differ) populateFinalStateCoverage(diffs []Item) {
	finalBodies := collectFinalPhaseResponseBodies(d.primary, logparser.PhaseUpdate)
	for i := range diffs {
		item := &diffs[i]
		if IsClientSideKRMField(item.Path) {
			item.FinalStateMatch = true
			item.FinalStateDetail = "Yes"
			continue
		}
		matched, detail := responseBodiesMatchDiffItem(finalBodies, *item)
		item.FinalStateMatch = matched
		item.FinalStateDetail = detail
	}
}

func collectFinalPhaseResponseBodies(primary []*classifier.ClassifiedEntry, phase string) []map[string]any {
	var bodies []map[string]any
	if phase == logparser.PhaseUpdate {
		// Include pre-delete reads from PhaseDelete (the state right after UPDATE, before DELETE mutation).
		for i := 0; i < len(primary); i++ {
			ce := primary[i]
			if ce.Phase == logparser.PhaseDelete {
				if ce.Entry.IsMutation() || ce.Entry.IsDelete() {
					break
				}
				if b, ok := ce.Entry.Response.ParseJSONBody(); ok && b != nil {
					bodies = append(bodies, b)
				}
			}
		}
	}

	// Find the first mutation in the requested phase. Reads before the first mutation
	// are pre-mutation reads (e.g. pre-update read) that cannot reflect the final post-mutation state.
	firstMutIdx := -1
	for i, ce := range primary {
		if ce.Phase == phase && ce.Entry.IsMutation() {
			firstMutIdx = i
			break
		}
	}

	for i := len(primary) - 1; i >= 0; i-- {
		ce := primary[i]
		if ce.Phase != phase {
			continue
		}
		if firstMutIdx != -1 && i < firstMutIdx {
			continue
		}
		if ce.LRO != nil && ce.LRO.FinalResponse != nil {
			bodies = append(bodies, ce.LRO.FinalResponse)
		}
		if b, ok := ce.Entry.Response.ParseJSONBody(); ok && b != nil {
			bodies = append(bodies, b)
		}
	}
	return bodies
}

func responseBodiesMatchDiffItem(bodies []map[string]any, item Item) (bool, string) {
	if len(bodies) == 0 {
		if item.SentInUpdateRPC || isZeroOrEmptyValue(item.UpdateVal) {
			return true, "Yes"
		}
		return false, "No (mismatch)"
	}

	foundIncompatibleAtPath := false
	foundNonRedactedMismatch := false
	for _, body := range bodies {
		if foundVal, ok := findValueForDiffPath(body, item.Path); ok {
			if item.UpdateVal == nil {
				if foundVal == nil {
					return true, "Yes"
				}
				foundIncompatibleAtPath = true
				foundNonRedactedMismatch = true
				continue
			}
			if valuesCompatible(foundVal, item.UpdateVal, item.CreateVal, item.Path) {
				return true, "Yes"
			}
			foundIncompatibleAtPath = true
			if !isRedactedOrEmptySecretValue(foundVal) {
				foundNonRedactedMismatch = true
			}
		} else if isZeroOrEmptyValue(item.UpdateVal) {
			return true, "Yes"
		}

		if !foundIncompatibleAtPath && item.UpdateVal != nil && containsLeafValue(body, item.Path, item.UpdateVal) {
			return true, "Yes"
		}
	}

	if item.SentInUpdateRPC && !foundNonRedactedMismatch && isWriteOnlyFieldPath(item.Path, item.UpdateVal) {
		return true, "Yes (write-only)"
	}

	if foundIncompatibleAtPath || !item.SentInUpdateRPC {
		return false, "No (mismatch)"
	}

	return true, "Yes"
}

func findValueForDiffPath(obj map[string]any, diffPath string) (any, bool) {
	if obj == nil {
		return nil, false
	}

	var segments []string
	if strings.HasPrefix(diffPath, "spec.") {
		segments = strings.Split(strings.TrimPrefix(diffPath, "spec."), ".")
	} else if strings.HasPrefix(diffPath, "metadata.labels.") {
		labelKey := strings.TrimPrefix(diffPath, "metadata.labels.")
		for _, rootKey := range []string{"labels", "gcpLabels", "userLabels"} {
			if v, ok := lookupNormalizedSegments(obj, []string{rootKey, labelKey}); ok {
				return v, true
			}
		}
		segments = []string{"labels", labelKey}
	} else {
		segments = strings.Split(diffPath, ".")
	}

	candidateSegmentLists := [][]string{segments}
	if len(segments) >= 2 && (segments[len(segments)-1] == "value" || segments[len(segments)-1] == "valueFrom") {
		candidateSegmentLists = append(candidateSegmentLists, segments[:len(segments)-1])
	} else if len(segments) >= 3 && segments[len(segments)-2] == "valueFrom" {
		candidateSegmentLists = append(candidateSegmentLists, segments[:len(segments)-2])
	}

	for _, segs := range candidateSegmentLists {
		if v, ok := lookupNormalizedSegments(obj, segs); ok {
			return v, true
		}
		for k, v := range obj {
			if k == "metadata" || k == "error" {
				continue
			}
			if subMap, ok := v.(map[string]any); ok {
				if val, found := lookupNormalizedSegments(subMap, segs); found {
					return val, true
				}
			}
		}
	}

	return nil, false
}

func lookupNormalizedSegments(curr any, segments []string) (any, bool) {
	if len(segments) == 0 {
		return curr, true
	}
	m, ok := curr.(map[string]any)
	if !ok || m == nil {
		return nil, false
	}

	target := normalizeKey(segments[0])
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, k := range keys {
		if normalizeKey(k) == target {
			if val, found := lookupNormalizedSegments(m[k], segments[1:]); found {
				return val, true
			}
		}
	}
	if strings.HasSuffix(segments[0], "Ref") {
		for _, k := range keys {
			if refKeysMatch(target, normalizeKey(k)) {
				if val, found := lookupNormalizedSegments(m[k], segments[1:]); found {
					return val, true
				}
			}
		}
	}
	return nil, false
}

func refKeysMatch(normRefKey, normProtoKey string) bool {
	if normRefKey == "" || normProtoKey == "" {
		return false
	}
	trimAffixes := func(s string) string {
		for _, p := range []string{"kms", "gcp", "cloud"} {
			if strings.HasPrefix(s, p) && len(s)-len(p) >= 3 {
				s = strings.TrimPrefix(s, p)
			}
		}
		for _, suf := range []string{"name", "id", "uri", "url", "path"} {
			if strings.HasSuffix(s, suf) && len(s)-len(suf) >= 3 {
				s = strings.TrimSuffix(s, suf)
			}
		}
		return s
	}
	a := trimAffixes(normRefKey)
	b := trimAffixes(normProtoKey)
	return a != "" && a == b
}

func isWriteOnlyFieldPath(diffPath string, expectedVal any) bool {
	switch expectedVal.(type) {
	case bool, int, int32, int64, float32, float64:
		return false
	}
	leaf := strings.ToLower(lastMeaningfulPathSegment(diffPath))
	if leaf == "" || strings.HasSuffix(leaf, "ref") {
		return false
	}
	return strings.HasSuffix(leaf, "password") ||
		strings.HasSuffix(leaf, "passphrase") ||
		strings.HasSuffix(leaf, "privatekey") ||
		strings.HasSuffix(leaf, "secret") ||
		strings.HasSuffix(leaf, "secretkey") ||
		strings.HasSuffix(leaf, "apikey") ||
		strings.HasSuffix(leaf, "token") ||
		strings.HasSuffix(leaf, "replicaoptions")
}

func isRedactedOrEmptySecretValue(v any) bool {
	if v == nil {
		return true
	}
	s, ok := v.(string)
	if !ok {
		return false
	}
	trimmed := strings.TrimSpace(s)
	if trimmed == "" || strings.Trim(trimmed, "*") == "" {
		return true
	}
	lower := strings.ToLower(trimmed)
	return lower == "redacted" || lower == "[redacted]" || lower == "<redacted>"
}

func valuesCompatible(foundVal, expectedVal, createVal any, diffPath string) bool {
	if ValuesMatch(foundVal, expectedVal) {
		return true
	}
	if foundVal == nil || expectedVal == nil {
		return false
	}
	if createVal != nil && ValuesMatch(foundVal, createVal) {
		return false
	}
	if jsonContainsExpected(foundVal, expectedVal) {
		if createVal == nil || !jsonContainsExpected(foundVal, createVal) {
			return true
		}
		if !ValuesMatch(expectedVal, createVal) {
			return true
		}
	}
	// Allow proto enum integer encoding vs string enum name
	if isNumericValue(foundVal) && isEnumLikeString(expectedVal) {
		return true
	}
	if isNumericValue(expectedVal) && isEnumLikeString(foundVal) {
		return true
	}
	if strings.HasSuffix(diffPath, "Ref") {
		return true
	}
	if strings.HasSuffix(diffPath, "Refs") || isRefSlice(expectedVal) {
		if refsSliceMatches(foundVal, expectedVal, createVal) {
			return true
		}
	}
	fStr, fIsStr := foundVal.(string)
	eStr, eIsStr := expectedVal.(string)
	if fIsStr && eIsStr {
		if len(fStr) > 0 && strings.Trim(fStr, "*") == "" {
			return true
		}
		// Allow timestamp comparison where foundVal in HTTP log was normalized to a placeholder timestamp
		if fStr == "2024-04-01T12:34:56.123456Z" || fStr == "1970-01-01T00:00:00Z" {
			if _, err := time.Parse(time.RFC3339, eStr); err == nil {
				return true
			}
		}
		fl := strings.ToLower(fStr)
		el := strings.ToLower(eStr)
		if fl != "" && el != "" && (strings.Contains(fl, el) || strings.Contains(el, fl)) {
			return true
		}
		return false
	}
	return false
}

func unwrapKRMValue(val any) any {
	m, ok := val.(map[string]any)
	if !ok {
		return val
	}
	// Check if this map represents a KRM google.protobuf.Value
	isKRMValue := false
	for _, k := range []string{"nullValue", "numberValue", "stringValue", "boolValue", "structValue", "listValue"} {
		if _, has := m[k]; has {
			isKRMValue = true
			break
		}
	}
	if !isKRMValue {
		return val
	}
	if v, has := m["nullValue"]; has && v != nil {
		return nil
	}
	if v, has := m["numberValue"]; has && v != nil {
		return v
	}
	if v, has := m["stringValue"]; has && v != nil {
		return v
	}
	if v, has := m["boolValue"]; has && v != nil {
		return v
	}
	if v, has := m["structValue"]; has && v != nil {
		return unwrapKRMValue(v)
	}
	if v, has := m["listValue"]; has && v != nil {
		if lvMap, lvOk := v.(map[string]any); lvOk {
			if vals, hasVals := lvMap["values"].([]any); hasVals {
				unwrappedList := make([]any, len(vals))
				for i, elem := range vals {
					unwrappedList[i] = unwrapKRMValue(elem)
				}
				return unwrappedList
			}
		}
		return unwrapKRMValue(v)
	}
	return val
}

func jsonContainsExpected(actual, expected any) bool {
	expected = unwrapKRMValue(expected)
	actual = unwrapKRMValue(actual)
	if actual == nil && expected == nil {
		return true
	}
	if actual == nil || expected == nil {
		return false
	}
	if aMap, aOk := actual.(map[string]any); aOk {
		if eSlice, eIsSlice := expected.([]any); eIsSlice {
			if mapContainsKeyedSlice(aMap, eSlice) {
				return true
			}
			if len(eSlice) == 1 {
				return jsonContainsExpected(aMap, eSlice[0])
			}
			return false
		}
		eMap, eOk := expected.(map[string]any)
		if !eOk {
			return false
		}
		aNorm := make(map[string]any, len(aMap))
		for k, v := range aMap {
			aNorm[normalizeKey(k)] = v
		}
		for k, eVal := range eMap {
			nk := normalizeKey(k)
			aVal, exists := aNorm[nk]
			if !exists && strings.HasSuffix(k, "Ref") {
				stripped := normalizeKey(strings.TrimSuffix(k, "Ref"))
				aVal, exists = aNorm[stripped]
				if !exists {
					aVal, exists = aNorm[stripped+"name"]
				}
				if !exists {
					for ak, av := range aNorm {
						if refKeysMatch(nk, ak) {
							aVal = av
							exists = true
							break
						}
					}
				}
			}
			if !exists && strings.HasSuffix(nk, "s") {
				aVal, exists = aNorm[strings.TrimSuffix(nk, "s")]
			}
			if !exists {
				aVal, exists = aNorm[nk+"s"]
			}
			if !exists {
				if isOmissibleEmptyCollection(eVal) || isZeroOrEmptyValue(eVal) || isWriteOnlyFieldPath(k, eVal) {
					continue
				}
				return false
			}
			if isOmissibleEmptyCollection(eVal) {
				if !isOmissibleEmptyCollection(aVal) && !isZeroOrEmptyValue(aVal) {
					return false
				}
				continue
			}
			if strings.HasSuffix(k, "Refs") {
				if refsSliceMatches(aVal, eVal, nil) {
					continue
				}
			}
			eVal = simplifyRefValue(k, eVal)
			if strings.HasSuffix(k, "Ref") {
				if aStr, aIsStr := aVal.(string); aIsStr && aStr != "" {
					if eStr, eIsStr := eVal.(string); eIsStr && eStr != "" {
						if strings.Contains(strings.ToLower(aStr), strings.ToLower(eStr)) || containsNonUniquePlaceholder(aStr) {
							continue
						}
					}
				}
			}
			if !jsonContainsExpected(aVal, eVal) {
				return false
			}
		}
		return true
	}
	if aSlice, aOk := actual.([]any); aOk {
		if eSlice, eOk := expected.([]any); eOk {
			if len(aSlice) != len(eSlice) {
				return false
			}
			matchedInOrder := true
			for i := range aSlice {
				if !jsonContainsExpected(aSlice[i], eSlice[i]) {
					matchedInOrder = false
					break
				}
			}
			if matchedInOrder {
				return true
			}
			used := make([]bool, len(eSlice))
			for _, aElem := range aSlice {
				found := false
				for j, eElem := range eSlice {
					if !used[j] && jsonContainsExpected(aElem, eElem) {
						used[j] = true
						found = true
						break
					}
				}
				if !found {
					return false
				}
			}
			return true
		}
		if len(aSlice) == 1 {
			return jsonContainsExpected(aSlice[0], expected)
		}
		return false
	}
	if eSlice, eOk := expected.([]any); eOk {
		if len(eSlice) == 1 {
			return jsonContainsExpected(actual, eSlice[0])
		}
		return false
	}
	if isNumericValue(actual) && isEnumLikeString(expected) {
		return true
	}
	if isNumericValue(expected) && isEnumLikeString(actual) {
		return true
	}
	if aStr, aIsStr := actual.(string); aIsStr {
		if eStr, eIsStr := expected.(string); eIsStr {
			if aStr == eStr || (eStr != "" && strings.HasSuffix(aStr, "/"+eStr)) {
				return true
			}
		}
		if eMap, eIsMap := expected.(map[string]any); eIsMap {
			for k, v := range eMap {
				if (strings.HasSuffix(k, "Ref") || strings.HasSuffix(k, "ref")) && v != nil {
					if refMap, ok := v.(map[string]any); ok {
						if name, ok := refMap["name"].(string); ok && name != "" {
							if strings.Contains(strings.ToLower(aStr), strings.ToLower(name)) {
								return true
							}
						}
						if ext, ok := refMap["external"].(string); ok && ext != "" {
							if strings.Contains(strings.ToLower(aStr), strings.ToLower(ext)) {
								return true
							}
						}
					}
					if strings.Contains(aStr, "${projectNumber}") {
						return true
					}
				} else if k == "group" || k == "user" {
					if s, ok := v.(string); ok && s != "" {
						if strings.Contains(strings.ToLower(aStr), strings.ToLower(s)) {
							return true
						}
					}
				} else if k == "external" {
					if s, ok := v.(string); ok && s != "" {
						if aStr == s || (s != "" && strings.HasSuffix(aStr, "/"+s)) {
							return true
						}
					}
				}
			}
		}
	}
	return ValuesMatch(actual, expected)
}

func mapContainsKeyedSlice(actualMap map[string]any, expectedSlice []any) bool {
	if len(expectedSlice) == 0 {
		return len(actualMap) == 0
	}
	if len(actualMap) != len(expectedSlice) {
		return false
	}
	seen := make(map[string]struct{}, len(expectedSlice))
	for _, elem := range expectedSlice {
		elemMap, ok := elem.(map[string]any)
		if !ok {
			return false
		}
		var keyField, keyVal string
		for _, kField := range []string{"id", "name", "key"} {
			if s, isStr := elemMap[kField].(string); isStr && s != "" {
				keyField = kField
				keyVal = s
				break
			}
		}
		if keyVal == "" {
			return false
		}
		if _, dup := seen[keyVal]; dup {
			return false
		}
		seen[keyVal] = struct{}{}
		actualElem, exists := actualMap[keyVal]
		if !exists {
			return false
		}
		if actualElemMap, isMap := actualElem.(map[string]any); isMap {
			expectedForCompare := elemMap
			if _, hasKeyInActual := actualElemMap[keyField]; !hasKeyInActual {
				stripped := make(map[string]any, len(elemMap))
				for k, v := range elemMap {
					if k != keyField {
						stripped[k] = v
					}
				}
				expectedForCompare = stripped
			}
			if !jsonContainsExpected(actualElemMap, expectedForCompare) {
				return false
			}
			continue
		}
		if valField, hasVal := elemMap["value"]; hasVal && len(elemMap) == 2 {
			if !jsonContainsExpected(actualElem, valField) {
				return false
			}
			continue
		}
		return false
	}
	return true
}

func isNumericValue(v any) bool {
	switch v.(type) {
	case int, int32, int64, float32, float64:
		return true
	}
	return false
}

func isEnumLikeString(v any) bool {
	s, ok := v.(string)
	if !ok || s == "" {
		return false
	}
	hasLetter := false
	for _, r := range s {
		if unicode.IsLower(r) {
			return false
		}
		if unicode.IsLetter(r) {
			hasLetter = true
		}
	}
	return hasLetter
}

func containsLeafValue(curr any, diffPath string, expectedVal any) bool {
	leafKey := normalizeKey(lastMeaningfulPathSegment(diffPath))
	return searchTreeForKeyAndValue(curr, leafKey, expectedVal)
}

func searchTreeForKeyAndValue(curr any, normLeafKey string, expectedVal any) bool {
	switch v := curr.(type) {
	case map[string]any:
		for k, child := range v {
			if normalizeKey(k) == normLeafKey && ValuesMatch(child, expectedVal) {
				return true
			}
			if searchTreeForKeyAndValue(child, normLeafKey, expectedVal) {
				return true
			}
		}
	case []any:
		for _, elem := range v {
			if searchTreeForKeyAndValue(elem, normLeafKey, expectedVal) {
				return true
			}
		}
	}
	return false
}

func containsDistinctValueAnywhere(curr any, expectedVal any) bool {
	if _, isBool := expectedVal.(bool); isBool {
		return false
	}
	switch v := curr.(type) {
	case map[string]any:
		for _, child := range v {
			if ValuesMatch(child, expectedVal) {
				return true
			}
			if containsDistinctValueAnywhere(child, expectedVal) {
				return true
			}
		}
	case []any:
		if ValuesMatch(v, expectedVal) {
			return true
		}
		for _, elem := range v {
			if ValuesMatch(elem, expectedVal) || containsDistinctValueAnywhere(elem, expectedVal) {
				return true
			}
		}
	}
	return false
}

func containsOldValueAtPath(body map[string]any, diffPath string, createVal any) bool {
	if createVal == nil {
		return false
	}
	found, ok := findValueForDiffPath(body, diffPath)
	if !ok {
		return false
	}
	return ValuesMatch(found, createVal)
}

func updateMaskCoversPath(mask []string, diffPath string) bool {
	clean := strings.TrimPrefix(diffPath, "spec.")
	if strings.HasPrefix(diffPath, "metadata.labels.") {
		clean = "labels"
	}
	parts := strings.Split(clean, ".")
	if len(parts) >= 2 && (parts[len(parts)-1] == "value" || parts[len(parts)-1] == "valueFrom") {
		parts = parts[:len(parts)-1]
	}
	normParts := make([]string, len(parts))
	for i, p := range parts {
		normParts[i] = normalizeKey(p)
	}

	for _, m := range mask {
		if m == "*" {
			return true
		}
		mParts := strings.Split(m, ".")
		// A mask path with more segments than diffPath only covers a child sub-field,
		// not the target field itself (critical when checking whether a parent field was cleared).
		if len(mParts) > len(normParts) {
			continue
		}
		match := true
		for i, mp := range mParts {
			nmp := normalizeKey(mp)
			if nmp != normParts[i] && !(strings.HasSuffix(parts[i], "Ref") && refKeysMatch(normParts[i], nmp)) {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

func normalizeKey(k string) string {
	if base, ok := strings.CutSuffix(k, "Refs"); ok && base != "" {
		if !strings.HasSuffix(base, "s") {
			k = base + "s"
		} else {
			k = base
		}
	} else {
		k = strings.TrimSuffix(k, "Ref")
	}
	k = strings.ReplaceAll(k, "_", "")
	k = strings.ReplaceAll(k, "-", "")
	return strings.ToLower(k)
}

func refsSliceMatches(foundVal, expectedVal, createVal any) bool {
	fSlice, fOk := foundVal.([]any)
	eSlice, eOk := expectedVal.([]any)
	if !fOk || !eOk || len(fSlice) != len(eSlice) {
		return false
	}
	if !refsSliceElementsCompatible(fSlice, eSlice) {
		return false
	}
	if cSlice, cOk := createVal.([]any); cOk && !ValuesMatch(createVal, expectedVal) {
		if refsSliceElementsCompatible(fSlice, cSlice) && !containsPlaceholder(fSlice) {
			return false
		}
	}
	return true
}

func refsSliceElementsCompatible(fSlice, eSlice []any) bool {
	if len(fSlice) != len(eSlice) {
		return false
	}
	used := make([]bool, len(fSlice))
	for _, eElem := range eSlice {
		eStr := extractRefTargetString(eElem)
		if eStr == "" {
			return false
		}
		matched := false
		for j, fElem := range fSlice {
			if used[j] {
				continue
			}
			fStr, ok := fElem.(string)
			if !ok || fStr == "" {
				continue
			}
			if strings.Contains(strings.ToLower(fStr), strings.ToLower(eStr)) || containsNonUniquePlaceholder(fStr) {
				used[j] = true
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

func extractRefTargetString(elem any) string {
	if s, ok := elem.(string); ok {
		return s
	}
	if m, ok := elem.(map[string]any); ok {
		if ext, ok := m["external"].(string); ok && ext != "" {
			return ext
		}
		if name, ok := m["name"].(string); ok && name != "" {
			return name
		}
	}
	return ""
}

func containsPlaceholder(v any) bool {
	switch val := v.(type) {
	case string:
		return containsNonUniquePlaceholder(val)
	case map[string]any:
		for _, child := range val {
			if containsPlaceholder(child) {
				return true
			}
		}
	case []any:
		for _, elem := range val {
			if containsPlaceholder(elem) {
				return true
			}
		}
	}
	return false
}

// knownNonUniquePlaceholders lists HTTP log normalizer placeholders that erase
// the distinct resource identity from create.yaml / update.yaml references
// (unlike ${uniqueId} and ${projectId}, which appear verbatim in fixture YAML).
var knownNonUniquePlaceholders = map[string]bool{
	"projectNumber":         true,
	"networkID":             true,
	"networkAttachmentID":   true,
	"notificationChannelID": true,
}

func isRefSlice(v any) bool {
	s, ok := v.([]any)
	if !ok || len(s) == 0 {
		return false
	}
	for _, elem := range s {
		m, ok := elem.(map[string]any)
		if !ok {
			return false
		}
		if _, hasName := m["name"]; hasName {
			continue
		}
		if _, hasExt := m["external"]; hasExt {
			continue
		}
		return false
	}
	return true
}

func containsNonUniquePlaceholder(s string) bool {
	rest := s
	for {
		idx := strings.Index(rest, "${")
		if idx == -1 {
			return false
		}
		rest = rest[idx+2:]
		end := strings.Index(rest, "}")
		if end == -1 {
			return false
		}
		token := rest[:end]
		rest = rest[end+1:]
		if knownNonUniquePlaceholders[token] {
			return true
		}
	}
}

func isZeroOrEmptyValue(v any) bool {
	if v == nil {
		return true
	}
	switch val := v.(type) {
	case string:
		return val == ""
	case bool:
		return !val
	case int, int64, float64:
		return fmt.Sprintf("%v", val) == "0"
	case []any:
		return len(val) == 0
	case map[string]any:
		return len(val) == 0
	}
	return false
}

func lastMeaningfulPathSegment(path string) string {
	parts := strings.Split(path, ".")
	if len(parts) >= 3 && parts[len(parts)-2] == "valueFrom" {
		return parts[len(parts)-3]
	}
	if len(parts) >= 2 && (parts[len(parts)-1] == "value" || parts[len(parts)-1] == "valueFrom") {
		return parts[len(parts)-2]
	}
	return parts[len(parts)-1]
}

// IsClientSideKRMField returns true if path is a KCC-internal policy field not sent to GCP APIs.
func IsClientSideKRMField(path string) bool {
	switch path {
	case "spec.deletionPolicy", "spec.skipDelete", "spec.retainOnDelete", "spec.managementPolicy", "spec.resourceID", "spec.forceDelete":
		return true
	}
	return false
}

// ValuesMatch returns true if a and b represent equivalent scalar or composite JSON/YAML values.
func ValuesMatch(a, b any) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if reflect.DeepEqual(a, b) {
		return true
	}
	aStr := fmt.Sprintf("%v", a)
	bStr := fmt.Sprintf("%v", b)
	if aStr == bStr {
		return true
	}
	if aDur, errA := time.ParseDuration(aStr); errA == nil {
		if bDur, errB := time.ParseDuration(bStr); errB == nil && aDur == bDur {
			return true
		}
	}
	aj, err1 := json.Marshal(a)
	bj, err2 := json.Marshal(b)
	if err1 == nil && err2 == nil && string(aj) == string(bj) {
		return true
	}
	return jsonValuesEquivalent(a, b)
}

func jsonValuesEquivalent(a, b any) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if aMap, aOk := a.(map[string]any); aOk {
		if bMap, bOk := b.(map[string]any); bOk {
			aNorm := make(map[string]any, len(aMap))
			for k, v := range aMap {
				aNorm[normalizeKey(k)] = v
			}
			bNorm := make(map[string]any, len(bMap))
			for k, v := range bMap {
				bNorm[normalizeKey(k)] = v
			}
			for k, aVal := range aNorm {
				bVal, exists := bNorm[k]
				if !exists {
					if v, ok := bNorm[k+"ref"]; ok {
						bVal = simplifyRefValue(k+"ref", v)
						exists = true
					}
				}
				if !exists && strings.HasSuffix(k, "s") {
					if v, ok := bNorm[strings.TrimSuffix(k, "s")]; ok {
						bVal = v
						exists = true
					}
				}
				if !exists {
					if v, ok := bNorm[k+"s"]; ok {
						bVal = v
						exists = true
					}
				}
				if !exists {
					if isOmissibleEmptyCollection(aVal) {
						continue
					}
					return false
				}
				if !jsonValuesEquivalent(aVal, bVal) {
					return false
				}
			}
			for k, bVal := range bNorm {
				exists := false
				if _, ok := aNorm[k]; ok {
					exists = true
				} else if strings.HasSuffix(k, "ref") {
					if _, ok := aNorm[strings.TrimSuffix(k, "ref")]; ok {
						exists = true
					}
				} else if strings.HasSuffix(k, "s") {
					if _, ok := aNorm[strings.TrimSuffix(k, "s")]; ok {
						exists = true
					}
				} else if _, ok := aNorm[k+"s"]; ok {
					exists = true
				}
				if !exists {
					if isOmissibleEmptyCollection(bVal) {
						continue
					}
					return false
				}
			}
			return true
		}
		if name, ok := aMap["name"].(string); ok && name != "" {
			return jsonValuesEquivalent(name, b)
		}
		if ext, ok := aMap["external"].(string); ok && ext != "" {
			return jsonValuesEquivalent(ext, b)
		}
		return false
	}
	if bMap, bOk := b.(map[string]any); bOk {
		if name, ok := bMap["name"].(string); ok && name != "" {
			return jsonValuesEquivalent(a, name)
		}
		if ext, ok := bMap["external"].(string); ok && ext != "" {
			return jsonValuesEquivalent(a, ext)
		}
		return false
	}
	if aSlice, aOk := a.([]any); aOk {
		if bSlice, bOk := b.([]any); bOk {
			if len(aSlice) != len(bSlice) {
				return false
			}
			matchedInOrder := true
			for i := range aSlice {
				if !jsonValuesEquivalent(aSlice[i], bSlice[i]) {
					matchedInOrder = false
					break
				}
			}
			if matchedInOrder {
				return true
			}
			used := make([]bool, len(bSlice))
			for _, aElem := range aSlice {
				found := false
				for j, bElem := range bSlice {
					if !used[j] && jsonValuesEquivalent(aElem, bElem) {
						used[j] = true
						found = true
						break
					}
				}
				if !found {
					return false
				}
			}
			return true
		}
		if len(aSlice) == 1 {
			return jsonValuesEquivalent(aSlice[0], b)
		}
		return false
	}
	if bSlice, bOk := b.([]any); bOk {
		if len(bSlice) == 1 {
			return jsonValuesEquivalent(a, bSlice[0])
		}
		return false
	}
	if isNumericValue(a) && isEnumLikeString(b) {
		return true
	}
	if isNumericValue(b) && isEnumLikeString(a) {
		return true
	}
	aStr := fmt.Sprintf("%v", a)
	bStr := fmt.Sprintf("%v", b)
	if aStr == bStr {
		return true
	}
	if strings.HasSuffix(aStr, "/"+bStr) || strings.HasSuffix(bStr, "/"+aStr) ||
		strings.HasSuffix(aStr, ":"+bStr) || strings.HasSuffix(bStr, ":"+aStr) {
		return true
	}
	return false
}

func isOmissibleEmptyCollection(v any) bool {
	if v == nil {
		return true
	}
	switch val := v.(type) {
	case []any:
		return len(val) == 0
	case map[string]any:
		return len(val) == 0
	}
	return false
}

// FormatCompactValue renders a value as a compact backtick-wrapped JSON snippet for tables and diagnostics.
func FormatCompactValue(v any) string {
	if v == nil {
		return "*(unset)*"
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("`%v`", v)
	}
	s := formatJSONWithSpaces(string(b))
	if len(s) > 64 {
		s = s[:61] + "..."
	}
	return fmt.Sprintf("`%s`", s)
}

func formatJSONWithSpaces(s string) string {
	var out strings.Builder
	inString := false
	escaped := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		out.WriteByte(ch)
		if escaped {
			escaped = false
			continue
		}
		if ch == '\\' && inString {
			escaped = true
			continue
		}
		if ch == '"' {
			inString = !inString
			continue
		}
		if !inString && (ch == ',' || ch == ':') {
			if i+1 < len(s) && s[i+1] != ' ' {
				out.WriteByte(' ')
			}
		}
	}
	return out.String()
}
