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
	"fmt"
	"net/url"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

const (
	// CAICheckMatch indicates the manifest's resolved GCP target matches --cai-name.
	CAICheckMatch = "MATCH"
	// CAICheckMismatch indicates the manifest's resolved GCP target differs from --cai-name.
	CAICheckMismatch = "MISMATCH"
	// CAICheckUnverifiedProjectNumber indicates service, type, location, and resource ID match,
	// but project ID vs. numeric project number equivalence could not be confirmed offline.
	CAICheckUnverifiedProjectNumber = "UNVERIFIED_PROJECT_NUMBER"
	// CAICheckInvalid indicates --cai-name failed syntax validation.
	CAICheckInvalid = "INVALID"
)

// ParsedCAIName represents a parsed Google Cloud Asset Inventory (CAI) full resource name
// following https://cloud.google.com/asset-inventory/docs/resource-name-format.
type ParsedCAIName struct {
	Raw               string
	Service           string
	ResourcePath      string
	Revision          string
	Project           string
	ProjectIsNum      bool
	Location          string
	ResourceType      string
	ResourceID        string
	CanonicalSegments []string
}

// ParseCAIName parses and validates an official Cloud Asset Inventory resource name
// of the form "//<service>.googleapis.com/<resource-path>[@<revision>]".
func ParseCAIName(raw string) (*ParsedCAIName, error) {
	if raw == "" {
		return nil, fmt.Errorf("CAI asset name must not be empty")
	}
	if strings.ContainsAny(raw, " \t\r\n?#") {
		return nil, fmt.Errorf("invalid CAI asset name %q: must not contain whitespace, query, or fragment characters", raw)
	}
	if !strings.HasPrefix(raw, "//") {
		return nil, fmt.Errorf("invalid CAI asset name %q: must start with \"//\" (e.g. //storage.googleapis.com/my-bucket)", raw)
	}

	rest := strings.TrimPrefix(raw, "//")
	host, resourcePath, ok := strings.Cut(rest, "/")
	if !ok || host == "" || resourcePath == "" {
		return nil, fmt.Errorf("invalid CAI asset name %q: must include \"//<service>.googleapis.com/<resource-path>\"", raw)
	}
	if !isValidGoogleAPIServiceHost(host) {
		return nil, fmt.Errorf("invalid CAI asset name %q: host %q must be a lowercase \"<service>.googleapis.com\" hostname", raw, host)
	}

	segs := strings.Split(resourcePath, "/")
	for _, seg := range segs {
		if seg == "" || seg == "." || seg == ".." {
			return nil, fmt.Errorf("invalid CAI asset name %q: resource path contains empty or traversal segment", raw)
		}
	}

	// Scope optional @<revision> parsing to revisioned Pub/Sub schemas so email-containing
	// resource IDs (e.g. iam.googleapis.com/.../serviceAccounts/sa@proj.iam.gserviceaccount.com/keys/k1)
	// are neither truncated nor rejected.
	var revision string
	if host == "pubsub.googleapis.com" {
		for i := 0; i < len(segs)-1; i++ {
			if segs[i] == "schemas" && i+1 < len(segs)-1 && strings.Contains(segs[i+1], "@") {
				return nil, fmt.Errorf("invalid CAI asset name %q: invalid revision suffix", raw)
			}
		}
		if len(segs) >= 2 && segs[len(segs)-2] == "schemas" {
			lastSeg := segs[len(segs)-1]
			if atIdx := strings.Index(lastSeg, "@"); atIdx != -1 {
				if strings.Count(lastSeg, "@") > 1 {
					return nil, fmt.Errorf("invalid CAI asset name %q: multiple '@' revision separators", raw)
				}
				idPart := lastSeg[:atIdx]
				revPart := lastSeg[atIdx+1:]
				if revPart == "" {
					return nil, fmt.Errorf("invalid CAI asset name %q: invalid revision suffix", raw)
				}
				if idPart == "" {
					return nil, fmt.Errorf("invalid CAI asset name %q: missing resource ID before '@'", raw)
				}
				revision = revPart
				segs[len(segs)-1] = idPart
				resourcePath = strings.Join(segs, "/")
			}
		}
	}

	parsed := &ParsedCAIName{
		Raw:          raw,
		Service:      host,
		ResourcePath: resourcePath,
		Revision:     revision,
	}

	// GCS bucket asset names use "//storage.googleapis.com/<bucket>".
	if host == "storage.googleapis.com" && len(segs) == 1 {
		parsed.ResourceType = "buckets"
		parsed.ResourceID = segs[0]
		parsed.CanonicalSegments = []string{"buckets", segs[0]}
		return parsed, nil
	}

	for i := 0; i < len(segs)-1; i++ {
		switch segs[i] {
		case "projects":
			if parsed.Project == "" && segs[i+1] != "_" && segs[i+1] != "-" {
				parsed.Project = segs[i+1]
				parsed.ProjectIsNum = isAllASCIIUnsignedDigits(parsed.Project)
			}
		case "locations", "regions", "zones":
			if parsed.Location == "" {
				parsed.Location = segs[i+1]
			}
		}
	}

	if len(segs) >= 2 {
		parsed.ResourceType = segs[len(segs)-2]
		parsed.ResourceID = segs[len(segs)-1]
	} else {
		parsed.ResourceID = segs[0]
	}
	parsed.CanonicalSegments = canonicalizeResourceSegments(segs)

	return parsed, nil
}

// ValidateCAIName validates the syntax of a --cai-name flag value.
func ValidateCAIName(raw string) error {
	_, err := ParseCAIName(raw)
	return err
}

func isValidGoogleAPIServiceHost(host string) bool {
	const suffix = ".googleapis.com"
	if !strings.HasSuffix(host, suffix) {
		return false
	}
	prefix := strings.TrimSuffix(host, suffix)
	if prefix == "" || strings.HasPrefix(prefix, ".") || strings.HasSuffix(prefix, ".") || strings.Contains(prefix, "..") {
		return false
	}
	for _, r := range prefix {
		isLower := r >= 'a' && r <= 'z'
		isDigit := r >= '0' && r <= '9'
		if !isLower && !isDigit && r != '-' && r != '.' {
			return false
		}
	}
	return true
}

func isAllASCIIUnsignedDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

type resolvedGCPTarget struct {
	RawURL            string
	Service           string
	Project           string
	ProjectIsNum      bool
	LiveProjectNumber string
	Location          string
	ResourceType      string
	ResourceID        string
	CanonicalSegments []string
	ParentSegments    []string
}

// canonicalizeResourceSegments returns the canonical resource hierarchy segments
// excluding the leading "projects/<project>" scope pair (which is verified separately
// to support project ID vs. numeric project number equivalence).
func canonicalizeResourceSegments(segs []string) []string {
	if len(segs) == 0 {
		return nil
	}
	start := 0
	if len(segs) >= 2 && segs[0] == "projects" {
		start = 2
	}
	if start >= len(segs) {
		return nil
	}
	out := make([]string, len(segs)-start)
	copy(out, segs[start:])
	return out
}

func isLocationCollectionSegment(seg string) bool {
	return strings.EqualFold(seg, "locations") ||
		strings.EqualFold(seg, "regions") ||
		strings.EqualFold(seg, "zones")
}

// canonicalSegmentsMatch compares canonical resource hierarchy segments (after stripping
// leading projects/<project>), handling singleton "global" scope segments, case-insensitive
// collection names (with locations/regions/zones aliases at collection position only),
// and exact case-sensitive resource/parent IDs.
func canonicalSegmentsMatch(expected, resolved []string) bool {
	if len(expected) != len(resolved) {
		return false
	}
	for i := 0; i < len(expected); {
		eSeg, rSeg := expected[i], resolved[i]
		if strings.EqualFold(eSeg, "global") || strings.EqualFold(rSeg, "global") {
			if !strings.EqualFold(eSeg, rSeg) {
				return false
			}
			i++
			continue
		}
		if !strings.EqualFold(eSeg, rSeg) && !(isLocationCollectionSegment(eSeg) && isLocationCollectionSegment(rSeg)) {
			return false
		}
		if i+1 < len(expected) && expected[i+1] != resolved[i+1] {
			return false
		}
		i += 2
	}
	return true
}

// CrossCheckCAIName compares a user-supplied --cai-name against the GCP target identity
// observed from intercepted GCP reads/writes, live response metadata, and manifest fallback fields.
func CrossCheckCAIName(
	rawCAI string,
	u *unstructured.Unstructured,
	defaultProject string,
	reads []CapturedGCPRead,
	writes []BlockedGCPError,
	primaryRead *CapturedGCPRead,
) *CAICheckResult {
	expected, err := ParseCAIName(rawCAI)
	if err != nil {
		return &CAICheckResult{
			ExpectedCAIName: rawCAI,
			Status:          CAICheckInvalid,
			Message:         err.Error(),
		}
	}

	resolved := resolveTargetForCAICheck(u, defaultProject, reads, writes, primaryRead)
	res := &CAICheckResult{
		ExpectedCAIName: rawCAI,
		ResolvedTarget:  resolved.RawURL,
	}

	if resolved.Service == "" && resolved.ResourceID == "" {
		res.Status = CAICheckMismatch
		res.Message = fmt.Sprintf("could not determine GCP target identity to compare against --cai-name %q", rawCAI)
		return res
	}

	if resolved.Service != "" && !caiServicesMatch(expected.Service, resolved.Service) {
		res.Status = CAICheckMismatch
		res.Message = fmt.Sprintf("--cai-name service %q does not match manifest target service %q (target: %s)", expected.Service, resolved.Service, resolved.RawURL)
		return res
	}

	if expected.ResourceID != "" && resolved.ResourceID != "" {
		expID := strings.TrimSuffix(expected.ResourceID, "/")
		resID := strings.TrimSuffix(resolved.ResourceID, "/")
		if expID != resID {
			res.Status = CAICheckMismatch
			res.Message = fmt.Sprintf("--cai-name resource ID %q does not match manifest target resource ID %q (target: %s)", expID, resID, resolved.RawURL)
			return res
		}
	}

	if expected.ResourceType != "" && resolved.ResourceType != "" && !strings.EqualFold(expected.ResourceType, resolved.ResourceType) {
		res.Status = CAICheckMismatch
		res.Message = fmt.Sprintf("--cai-name resource type %q does not match manifest target resource type %q (target: %s)", expected.ResourceType, resolved.ResourceType, resolved.RawURL)
		return res
	}

	if expected.Location != "" && resolved.Location != "" && expected.Location != resolved.Location {
		res.Status = CAICheckMismatch
		res.Message = fmt.Sprintf("--cai-name location %q does not match manifest target location %q (target: %s)", expected.Location, resolved.Location, resolved.RawURL)
		return res
	}

	if len(expected.CanonicalSegments) > 0 && len(resolved.CanonicalSegments) > 0 {
		if !canonicalSegmentsMatch(expected.CanonicalSegments, resolved.CanonicalSegments) {
			res.Status = CAICheckMismatch
			res.Message = fmt.Sprintf("--cai-name resource path %q does not match manifest target resource path %q (target: %s)",
				strings.Join(expected.CanonicalSegments, "/"),
				strings.Join(resolved.CanonicalSegments, "/"),
				resolved.RawURL)
			return res
		}
	} else if len(expected.CanonicalSegments) > 0 && len(resolved.ParentSegments) > 0 {
		if len(expected.CanonicalSegments) < len(resolved.ParentSegments) ||
			!canonicalSegmentsMatch(expected.CanonicalSegments[:len(resolved.ParentSegments)], resolved.ParentSegments) {
			res.Status = CAICheckMismatch
			res.Message = fmt.Sprintf("--cai-name parent path %q does not match manifest target parent path %q (target: %s)",
				strings.Join(expected.CanonicalSegments, "/"),
				strings.Join(resolved.ParentSegments, "/"),
				resolved.RawURL)
			return res
		}
	}

	// Project check: gracefully handle project ID vs. numeric project number equivalence.
	if expected.Project != "" {
		// If expected project is numeric and live GCP response returned projectNumber, verify authoritatively.
		if expected.ProjectIsNum && resolved.LiveProjectNumber != "" {
			if expected.Project != resolved.LiveProjectNumber {
				res.Status = CAICheckMismatch
				res.Message = fmt.Sprintf("--cai-name project number %q does not match live GCP projectNumber %q (target: %s)", expected.Project, resolved.LiveProjectNumber, resolved.RawURL)
				return res
			}
			res.Status = CAICheckMatch
			res.Message = fmt.Sprintf("manifest target matches --cai-name %q (verified live projectNumber %s)", rawCAI, resolved.LiveProjectNumber)
			return res
		}

		if resolved.Project != "" {
			if expected.ProjectIsNum == resolved.ProjectIsNum {
				if expected.Project != resolved.Project {
					res.Status = CAICheckMismatch
					res.Message = fmt.Sprintf("--cai-name project %q does not match manifest target project %q (target: %s)", expected.Project, resolved.Project, resolved.RawURL)
					return res
				}
			} else {
				// One side is a project ID and the other is a numeric project number without live projectNumber.
				res.Status = CAICheckUnverifiedProjectNumber
				res.Message = fmt.Sprintf("service, resource type, and ID match --cai-name %q, but project ID %q vs. numeric project number %q could not be verified offline", rawCAI, nonNumericOf(expected.Project, resolved.Project), numericOf(expected.Project, resolved.Project))
				return res
			}
		}
	}

	res.Status = CAICheckMatch
	res.Message = fmt.Sprintf("manifest target matches --cai-name %q", rawCAI)
	return res
}

func nonNumericOf(a, b string) string {
	if !isAllASCIIUnsignedDigits(a) {
		return a
	}
	return b
}

func numericOf(a, b string) string {
	if isAllASCIIUnsignedDigits(a) {
		return a
	}
	return b
}

func caiServicesMatch(expectedSvc, resolvedSvc string) bool {
	if expectedSvc == resolvedSvc {
		return true
	}
	normalize := func(s string) string {
		switch s {
		case "bigtable.googleapis.com", "bigtableadmin.googleapis.com":
			return "bigtableadmin.googleapis.com"
		case "sql.googleapis.com", "sqladmin.googleapis.com":
			return "sqladmin.googleapis.com"
		default:
			return s
		}
	}
	return normalize(expectedSvc) == normalize(resolvedSvc)
}

func resolveTargetForCAICheck(
	u *unstructured.Unstructured,
	defaultProject string,
	reads []CapturedGCPRead,
	writes []BlockedGCPError,
	primaryRead *CapturedGCPRead,
) resolvedGCPTarget {
	var target resolvedGCPTarget

	// 1. Primary signal: intercepted GCP read (preferred) or blocked write.
	if primaryRead == nil && len(reads) > 0 {
		primaryRead = findPrimaryRead(u, reads, writes)
	}
	if primaryRead != nil {
		if primaryRead.Protocol == "grpc" {
			target = parseGCPTargetFromGRPC(primaryRead.URL, primaryRead.RequestBody)
		} else {
			target = parseGCPTargetFromHTTPURL(primaryRead.URL)
		}
		if primaryRead.StatusCode >= 200 && primaryRead.StatusCode < 300 && primaryRead.Body != "" {
			if projNum := extractProjectNumberFromJSON(primaryRead.Body); projNum != "" {
				target.LiveProjectNumber = projNum
			}
		}
	} else if len(writes) > 0 {
		w := writes[0]
		if w.Method == "GRPC" || w.Method == "GRPC_STREAM" {
			target = parseGCPTargetFromGRPC(w.URL, w.Body)
		} else {
			target = parseGCPTargetFromHTTPURL(w.URL)
		}
	}

	// 2. Supplement missing fields from manifest metadata fallback.
	if u != nil {
		if target.Service == "" {
			group := u.GroupVersionKind().Group
			if svcPrefix, ok := strings.CutSuffix(group, ".cnrm.cloud.google.com"); ok && svcPrefix != "" {
				target.Service = svcPrefix + ".googleapis.com"
			}
		}
		if target.ResourceID == "" {
			if rid, found, _ := unstructured.NestedString(u.Object, "spec", "resourceID"); found && rid != "" {
				target.ResourceID = rid
			} else {
				target.ResourceID = u.GetName()
			}
		}
		if target.Project == "" {
			proj := extractProjectFromManifest(u, defaultProject)
			if proj != "" {
				target.Project = proj
				target.ProjectIsNum = isAllASCIIUnsignedDigits(proj)
			}
		}
		if target.RawURL == "" && target.Service != "" && target.ResourceID != "" {
			target.RawURL = fmt.Sprintf("//%s/%s", target.Service, target.ResourceID)
		}
	}

	return target
}

func extractProjectFromManifest(u *unstructured.Unstructured, defaultProject string) string {
	if ext, found, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external"); found && ext != "" {
		return strings.TrimPrefix(ext, "projects/")
	}
	if ann := u.GetAnnotations(); ann != nil {
		if p := ann[k8s.ProjectIDAnnotation]; p != "" {
			return p
		}
	}
	return defaultProject
}

func extractProjectNumberFromJSON(body string) string {
	var m map[string]any
	if err := json.Unmarshal([]byte(body), &m); err != nil {
		return ""
	}
	switch v := m["projectNumber"].(type) {
	case string:
		if isAllASCIIUnsignedDigits(v) {
			return v
		}
	case float64:
		s := fmt.Sprintf("%.0f", v)
		if isAllASCIIUnsignedDigits(s) {
			return s
		}
	}
	return ""
}

func parseGCPTargetFromHTTPURL(rawURL string) resolvedGCPTarget {
	target := resolvedGCPTarget{RawURL: rawURL}
	u, err := url.Parse(rawURL)
	if err != nil || u == nil {
		return target
	}
	host := strings.ToLower(u.Hostname())
	cleanPath := strings.TrimPrefix(u.Path, "/")
	// Strip custom method suffix like ":getIamPolicy"
	if colonIdx := strings.LastIndex(cleanPath, ":"); colonIdx != -1 {
		if lastSlash := strings.LastIndex(cleanPath, "/"); colonIdx > lastSlash {
			cleanPath = cleanPath[:colonIdx]
		}
	}
	segs := splitNonEmpty(cleanPath, "/")

	// GCS special case: /storage/v1/b/<bucket>
	if (host == "storage.googleapis.com" || host == "www.googleapis.com") && len(segs) >= 4 && segs[0] == "storage" && segs[2] == "b" {
		target.Service = "storage.googleapis.com"
		if len(segs) == 4 {
			target.ResourceType = "buckets"
			target.ResourceID = segs[3]
			target.CanonicalSegments = []string{"buckets", segs[3]}
		} else {
			target.ResourceType = segs[len(segs)-2]
			target.ResourceID = segs[len(segs)-1]
			target.CanonicalSegments = append([]string{"buckets", segs[3]}, segs[4:]...)
		}
		if proj := u.Query().Get("project"); proj != "" {
			target.Project = proj
			target.ProjectIsNum = isAllASCIIUnsignedDigits(proj)
		}
		return target
	}

	// Normalize www.googleapis.com/<api>/<version>/...
	if host == "www.googleapis.com" && len(segs) >= 2 {
		target.Service = segs[0] + ".googleapis.com"
		segs = segs[2:]
	} else {
		target.Service = host
		// Strip leading API name if duplicated in path (e.g. /bigquery/v2/..., /compute/v1/...)
		if len(segs) >= 2 && isAPIVersionSegment(segs[1]) {
			segs = segs[2:]
		} else if len(segs) >= 1 && isAPIVersionSegment(segs[0]) {
			segs = segs[1:]
		}
	}

	populateTargetFromPathSegments(&target, segs)
	if target.Project == "" {
		if proj := u.Query().Get("project"); proj != "" {
			target.Project = proj
			target.ProjectIsNum = isAllASCIIUnsignedDigits(proj)
		}
	}
	return target
}

func parseGCPTargetFromGRPC(fullMethod, reqBody string) resolvedGCPTarget {
	target := resolvedGCPTarget{RawURL: fullMethod}
	service := grpcServiceFromFullMethod(fullMethod)
	// Derive <service>.googleapis.com from protobuf package name (e.g. google.bigtable.admin.v2.BigtableInstanceAdmin).
	parts := strings.Split(service, ".")
	if len(parts) >= 2 && parts[0] == "google" {
		switch {
		case parts[1] == "cloud" && len(parts) >= 3:
			target.Service = parts[2] + ".googleapis.com"
		case parts[1] == "bigtable" && len(parts) >= 3 && parts[2] == "admin":
			target.Service = "bigtableadmin.googleapis.com"
		default:
			target.Service = parts[1] + ".googleapis.com"
		}
	}

	if reqBody != "" {
		var m map[string]any
		if err := json.Unmarshal([]byte(reqBody), &m); err == nil {
			if name := extractGRPCResourceName(m); name != "" {
				target.RawURL = fmt.Sprintf("%s (%s)", fullMethod, name)
				populateTargetFromPathSegments(&target, splitNonEmpty(name, "/"))
			} else if parent, ok := m["parent"].(string); ok && parent != "" {
				target.RawURL = fmt.Sprintf("%s (parent=%s)", fullMethod, parent)
				populateTargetFromParentSegments(&target, splitNonEmpty(parent, "/"))
			}
		}
	}
	return target
}

func extractGRPCResourceName(m map[string]any) string {
	if name, ok := m["name"].(string); ok && name != "" {
		return name
	}
	var foundName string
	for k, v := range m {
		if isEnvelopeWrapperKey(k) {
			continue
		}
		if sub, ok := v.(map[string]any); ok {
			if n, ok := sub["name"].(string); ok && n != "" {
				if foundName != "" {
					return ""
				}
				foundName = n
			}
		}
	}
	return foundName
}

func populateTargetFromParentSegments(target *resolvedGCPTarget, segs []string) {
	for i := 0; i < len(segs)-1; i++ {
		switch segs[i] {
		case "projects":
			if target.Project == "" && segs[i+1] != "_" && segs[i+1] != "-" {
				target.Project = segs[i+1]
				target.ProjectIsNum = isAllASCIIUnsignedDigits(target.Project)
			}
		case "locations", "regions", "zones":
			if target.Location == "" {
				target.Location = segs[i+1]
			}
		}
	}
	target.ParentSegments = canonicalizeResourceSegments(segs)
}

func populateTargetFromPathSegments(target *resolvedGCPTarget, segs []string) {
	for i := 0; i < len(segs)-1; i++ {
		switch segs[i] {
		case "projects":
			if target.Project == "" && segs[i+1] != "_" && segs[i+1] != "-" {
				target.Project = segs[i+1]
				target.ProjectIsNum = isAllASCIIUnsignedDigits(target.Project)
			}
		case "locations", "regions", "zones":
			if target.Location == "" {
				target.Location = segs[i+1]
			}
		}
	}
	if len(segs) >= 2 {
		target.ResourceType = segs[len(segs)-2]
		target.ResourceID = segs[len(segs)-1]
	} else if len(segs) == 1 {
		target.ResourceID = segs[0]
	}
	target.CanonicalSegments = canonicalizeResourceSegments(segs)
}

func isAPIVersionSegment(seg string) bool {
	if len(seg) < 2 || seg[0] != 'v' {
		return false
	}
	return seg[1] >= '0' && seg[1] <= '9'
}

func splitNonEmpty(s, sep string) []string {
	raw := strings.Split(s, sep)
	out := make([]string, 0, len(raw))
	for _, p := range raw {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
