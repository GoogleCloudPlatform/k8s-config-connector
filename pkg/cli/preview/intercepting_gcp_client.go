// Copyright 2025 Google LLC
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
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"

	"golang.org/x/oauth2"
	"golang.org/x/time/rate"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"k8s.io/klog/v2"
)

const maxCapturedResponseBodyBytes = 10 << 20 // 10 MiB cap for recorded read response bodies

// CapturedGCPRead records a read-only GCP API request and response observed during preview.
type CapturedGCPRead struct {
	Protocol    string     // "http" or "grpc"
	Method      string     // HTTP method (e.g. "GET", "POST") or "GRPC"
	URL         string     // Full HTTP URL or gRPC fullMethod ("/<service>/<method>")
	RequestBody string     // Optional serialized request body (e.g. protojson for gRPC reads)
	StatusCode  int        // HTTP status code (or HTTP-equivalent status for gRPC)
	GRPCCode    codes.Code // gRPC status code when Protocol == "grpc"
	Body        string     // Response body (truncated to maxCapturedResponseBodyBytes if larger)
}

// GCPCallRecorder captures allowed read-only GCP API responses and blocked mutating GCP calls
// at the transport layer during a preview reconciliation pass.
type GCPCallRecorder struct {
	mu            sync.Mutex
	reads         []CapturedGCPRead
	blockedWrites []BlockedGCPError
}

// NewGCPCallRecorder creates a new thread-safe GCPCallRecorder.
func NewGCPCallRecorder() *GCPCallRecorder {
	return &GCPCallRecorder{}
}

// RecordRead records an allowed read-only GCP API response.
func (r *GCPCallRecorder) RecordRead(read CapturedGCPRead) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reads = append(r.reads, read)
}

// RecordBlockedWrite records a blocked mutating GCP API request.
func (r *GCPCallRecorder) RecordBlockedWrite(blocked BlockedGCPError) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.blockedWrites = append(r.blockedWrites, blocked)
}

// Reads returns a copy of all captured read-only GCP responses.
func (r *GCPCallRecorder) Reads() []CapturedGCPRead {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]CapturedGCPRead, len(r.reads))
	copy(out, r.reads)
	return out
}

// BlockedWrites returns a copy of all captured blocked mutating GCP calls.
func (r *GCPCallRecorder) BlockedWrites() []BlockedGCPError {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]BlockedGCPError, len(r.blockedWrites))
	copy(out, r.blockedWrites)
	return out
}

// Reset clears all recorded reads and blocked writes.
func (r *GCPCallRecorder) Reset() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reads = nil
	r.blockedWrites = nil
}

// BlockedGCPError is an error that occurs when a GCP API call is blocked.
type BlockedGCPError struct {
	Method     string
	URL        string
	Body       string
	UpdateMask []string
}

var _ error = &BlockedGCPError{}

// Error implements the error interface.
func (e BlockedGCPError) Error() string {
	// encode in json so that we can unwrap even if this is (incorrectly) wrapped as a string (terraform)
	j, _ := json.Marshal(e)
	return fmt.Sprintf("call to GCP blocked (method=%v, url=%v) [jsonstart:BlockedGCPError:%v:jsonend]", e.Method, e.URL, string(j))
}

// ExtractBlockedGCPError will unwrap a BlockedGCPError.
// To tolerate terraform using string-wrapping of error messages, we also parse a json-encoded form.
func ExtractBlockedGCPError(err error) (*BlockedGCPError, bool) {
	if err == nil {
		return nil, false
	}
	var ptr *BlockedGCPError
	if errors.As(err, &ptr) {
		return ptr, true
	}
	var val BlockedGCPError
	if errors.As(err, &val) {
		return &val, true
	}

	// Look for a string-wrapped message
	s := err.Error()
	for {
		_, tail, ok := strings.Cut(s, " [jsonstart:BlockedGCPError:")
		if !ok {
			break
		}
		body, tail, ok := strings.Cut(tail, ":jsonend]")
		if !ok {
			break
		}

		s = tail
		var e BlockedGCPError
		if err := json.Unmarshal([]byte(body), &e); err != nil {
			klog.Warningf("error parsing json-encoded error %q: %v", body, err)
			continue
		} else {
			return &e, true
		}
	}
	return nil, false
}

// IsBlockedError returns true if the error was caused by preview mode intentionally blocking a GCP or Kubernetes write operation.
func IsBlockedError(err error) bool {
	if err == nil {
		return false
	}
	if _, ok := ExtractBlockedGCPError(err); ok {
		return true
	}
	msg := err.Error()
	if strings.Contains(msg, "blocked in preview mode") {
		return true
	}
	if strings.Contains(msg, "GRPC method blocked by InterceptingGCPClient") {
		return true
	}
	if strings.Contains(msg, "call to GCP blocked") {
		return true
	}
	if strings.Contains(msg, "Writes are not allowed in preview mode") {
		return true
	}
	return false
}

// interceptingGCPClient is a GCP client that intercepts GCP API calls.
// It forwards read-only operations "upstream" to real GCP.
// It returns a BlockedGCPError on any write operations.
type interceptingGCPClient struct {
	upstreamGCPClient *http.Client
	upstreamGRPCConn  *grpc.ClientConn
	authorization     oauth2.TokenSource
	allowGRPCReads    atomic.Bool
	// qps and burst are the rate limiter settings.
	qps   float64
	burst int
	// rateLimiterMutex is a mutex for rate limiters.
	rateLimiterMutex *sync.Mutex
	// rateLimiters is a map of rate limiters, keyed by host or gRPC service.
	rateLimiters map[string]*rate.Limiter

	recorderMu   sync.RWMutex
	callRecorder *GCPCallRecorder
}

// newInterceptingGCPClient creates a new interceptingGCPClient.
func newInterceptingGCPClient(upstreamGCPClient *http.Client, authorization oauth2.TokenSource, qps float64, burst int) *interceptingGCPClient {
	return &interceptingGCPClient{
		upstreamGCPClient: upstreamGCPClient,
		authorization:     authorization,
		qps:               qps,
		burst:             burst,
		rateLimiterMutex:  &sync.Mutex{},
		rateLimiters:      make(map[string]*rate.Limiter),
	}
}

// SetAllowGRPCReads controls whether allowlisted read-only gRPC unary calls are
// forwarded upstream. Defaults to false to preserve cluster-mode PreviewInstance
// backward compatibility (where kccConfig.GCPAccessToken is "dummytoken" and all
// gRPC calls return "GRPC method blocked by InterceptingGCPClient").
// Local-manifest adoption mode explicitly enables this after wiring real gRPC auth.
func (c *interceptingGCPClient) SetAllowGRPCReads(allow bool) {
	c.allowGRPCReads.Store(allow)
}

// SetUpstreamGRPCConn configures an optional downstream gRPC ClientConn (used in MockGCP tests).
func (c *interceptingGCPClient) SetUpstreamGRPCConn(conn *grpc.ClientConn) {
	c.upstreamGRPCConn = conn
}

// SetCallRecorder sets or clears the optional transport-level call recorder.
func (c *interceptingGCPClient) SetCallRecorder(rec *GCPCallRecorder) {
	c.recorderMu.Lock()
	defer c.recorderMu.Unlock()
	c.callRecorder = rec
}

func (c *interceptingGCPClient) getCallRecorder() *GCPCallRecorder {
	c.recorderMu.RLock()
	defer c.recorderMu.RUnlock()
	return c.callRecorder
}

func effectiveURLPort(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return "443"
	case "http":
		return "80"
	default:
		return ""
	}
}

// rejectCrossHostRedirect refuses cross-host, cross-port, and HTTPS-to-HTTP downgrade
// redirects so OAuth2 bearer tokens injected by RoundTrip are never sent to a different
// host or over plaintext HTTP. Same-host redirects proceed into RoundTrip where
// checkGCPRequestIsAllowed still blocks any mutating destination.
func rejectCrossHostRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	if len(via) == 0 || req == nil || req.URL == nil || via[0] == nil || via[0].URL == nil {
		return errors.New("refusing redirect with missing URL")
	}
	origURL := via[0].URL
	if !strings.EqualFold(req.URL.Hostname(), origURL.Hostname()) {
		return fmt.Errorf("cross-host redirect from %q to %q refused to protect OAuth2 credentials", origURL.Hostname(), req.URL.Hostname())
	}
	if effectiveURLPort(req.URL) != effectiveURLPort(origURL) {
		return fmt.Errorf("cross-port redirect from %q to %q refused to protect OAuth2 credentials", origURL.Host, req.URL.Host)
	}
	if strings.EqualFold(origURL.Scheme, "https") && !strings.EqualFold(req.URL.Scheme, "https") {
		return fmt.Errorf("scheme downgrade redirect from %q to %q refused to protect OAuth2 credentials", origURL.Scheme, req.URL.Scheme)
	}
	return nil
}

// HTTPClient is the HTTP client that should be used for GCP API calls.
func (c *interceptingGCPClient) HTTPClient() *http.Client {
	return &http.Client{
		Transport:     c.HTTPRoundTripper(),
		CheckRedirect: rejectCrossHostRedirect,
	}
}

// HTTPRoundTripper is the round tripper that should be used for GCP API calls.
func (c *interceptingGCPClient) HTTPRoundTripper() http.RoundTripper {
	return c
}

func closeRequestBody(req *http.Request) {
	if req != nil && req.Body != nil {
		_ = req.Body.Close()
	}
}

// blockedHTTPMethod is called when a write operation is attempted.
// It returns a BlockedGCPError.
func (c *interceptingGCPClient) blockedHTTPMethod(req *http.Request) (*http.Response, error) {
	ctx := req.Context()
	log := klog.FromContext(ctx)
	var body []byte
	if req.Body != nil {
		defer func() {
			_ = req.Body.Close()
		}()
		b, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, fmt.Errorf("error reading body: %w", err)
		}
		body = b
	}

	// Try to format the body as JSON
	var formattedBody bytes.Buffer
	if err := json.Indent(&formattedBody, body, "", "  "); err == nil {
		body = formattedBody.Bytes()
	}

	var reqURL string
	updateMask := []string{}
	if req.URL != nil {
		reqURL = req.URL.String()
		// url.Parse automatically handles URL decoding (e.g., %2C -> ,)
		rawUpdateMask := req.URL.Query().Get("updateMask")
		if rawUpdateMask != "" {
			updateMask = strings.Split(rawUpdateMask, ",")
		}
	}

	log.V(2).Info("blockedHTTPMethod", "req.method", req.Method, "req.url", reqURL)
	blockedErr := BlockedGCPError{
		Method:     req.Method,
		URL:        reqURL,
		Body:       string(body),
		UpdateMask: updateMask,
	}
	c.getCallRecorder().RecordBlockedWrite(blockedErr)
	return nil, blockedErr
}

type compositeReadCloser struct {
	io.Reader
	io.Closer
}

// RoundTrip is the round tripper that implements the http.RoundTripper interface.
func (c *interceptingGCPClient) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx := req.Context()
	log := klog.FromContext(ctx)

	requestIsAllowed := c.checkGCPRequestIsAllowed(req)
	if !requestIsAllowed {
		return c.blockedHTTPMethod(req)
	}

	if c.qps > 0 {
		limiter, err := c.getOrCreateRateLimiter(req.URL)
		if err != nil {
			closeRequestBody(req)
			return nil, err
		}
		if err := limiter.Wait(ctx); err != nil {
			closeRequestBody(req)
			return nil, err
		}
	}

	// Clone the request to avoid mutating the caller's *http.Request headers in place.
	cloned := req.Clone(ctx)
	if c.authorization != nil {
		token, err := c.authorization.Token()
		if err != nil {
			closeRequestBody(req)
			return nil, err
		}
		cloned.Header.Set("Authorization", "Bearer "+token.AccessToken)
	}

	// Invoke Transport.RoundTrip directly instead of http.Client.Do so that HTTP 307/308
	// redirects can never bypass checkGCPRequestIsAllowed.
	var transport http.RoundTripper
	if c.upstreamGCPClient != nil {
		transport = c.upstreamGCPClient.Transport
	}
	if transport == nil {
		transport = http.DefaultTransport
	}

	response, err := transport.RoundTrip(cloned)
	if response != nil {
		log.V(2).Info("forwarded request", "req.method", req.Method, "req.url", req.URL, "response.status", response.Status)
		if rec := c.getCallRecorder(); rec != nil {
			capturedBody := captureHTTPResponseBody(response)
			rec.RecordRead(CapturedGCPRead{
				Protocol:   "http",
				Method:     req.Method,
				URL:        req.URL.String(),
				StatusCode: response.StatusCode,
				Body:       capturedBody,
			})
		}
	} else if err != nil {
		log.V(0).Error(err, "error forwarding request", "req.method", req.Method, "req.url", req.URL)
	}

	return response, err
}

func captureHTTPResponseBody(resp *http.Response) string {
	if resp == nil || resp.Body == nil {
		return ""
	}
	origBody := resp.Body
	buf, err := io.ReadAll(io.LimitReader(origBody, maxCapturedResponseBodyBytes+1))
	if err != nil {
		// Restore whatever bytes were already read along with the remaining body.
		resp.Body = compositeReadCloser{
			Reader: io.MultiReader(bytes.NewReader(buf), origBody),
			Closer: origBody,
		}
		return ""
	}
	if len(buf) <= maxCapturedResponseBodyBytes {
		_ = origBody.Close()
		resp.Body = io.NopCloser(bytes.NewReader(buf))
		return string(buf)
	}
	// Response exceeded the capture cap; keep full stream readable for the caller.
	resp.Body = compositeReadCloser{
		Reader: io.MultiReader(bytes.NewReader(buf), origBody),
		Closer: origBody,
	}
	return string(buf[:maxCapturedResponseBodyBytes])
}

var allowedReadOnlyHTTPPostMethods = map[string]bool{
	"getIamPolicy":             true,
	"getOrgPolicy":             true,
	"getEffectiveOrgPolicy":    true,
	"listOrgPolicies":          true,
	"testIamPermissions":       true,
	"getAncestry":              true,
	"queryTestablePermissions": true,
	"searchAll":                true,
	"fetchStaticIps":           true,
	"batchGet":                 true,
}

func hasMethodOverrideHeader(h http.Header) bool {
	for k, vals := range h {
		if !strings.EqualFold(k, "X-HTTP-Method-Override") &&
			!strings.EqualFold(k, "X-HTTP-Method") &&
			!strings.EqualFold(k, "X-Method-Override") {
			continue
		}
		for _, v := range vals {
			if strings.TrimSpace(v) != "" {
				return true
			}
		}
	}
	return false
}

func containsASCIIControl(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return true
		}
	}
	return false
}

func isHexDigit(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

func hexVal(b byte) byte {
	switch {
	case b >= '0' && b <= '9':
		return b - '0'
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10
	default:
		return b - 'A' + 10
	}
}

// containsEncodedControlOrDotOrBackslash checks percent-encoded sequences for
// ASCII control bytes (%00-%1f, %7f), encoded dot (%2e), or encoded backslash (%5c).
func containsEncodedControlOrDotOrBackslash(s string) bool {
	for i := 0; i+2 < len(s); i++ {
		if s[i] != '%' {
			continue
		}
		if !isHexDigit(s[i+1]) || !isHexDigit(s[i+2]) {
			continue
		}
		val := (hexVal(s[i+1]) << 4) | hexVal(s[i+2])
		if val < 0x20 || val == 0x7f || val == '.' || val == '\\' {
			return true
		}
	}
	return false
}

func hasDotDotSegment(path string) bool {
	for _, seg := range strings.Split(path, "/") {
		if seg == ".." {
			return true
		}
	}
	return false
}

// hasUnsafeURLPath rejects opaque URLs, control bytes, raw/encoded backslashes,
// encoded dots (%2e), and ".." traversal segments across all HTTP methods.
// Legitimate %2f/%2F inside resource IDs (e.g. LoggingLogMetric on GET) is allowed
// provided it does not hide a ".." segment; POST custom-method parsing additionally
// rejects %2f/%5c/%3a unconditionally.
func hasUnsafeURLPath(u *url.URL) bool {
	if u == nil || u.Opaque != "" {
		return true
	}
	if containsASCIIControl(u.Path) || containsASCIIControl(u.RawPath) {
		return true
	}
	if strings.ContainsRune(u.Path, '\\') || strings.ContainsRune(u.RawPath, '\\') {
		return true
	}
	if hasDotDotSegment(u.Path) || hasDotDotSegment(u.RawPath) {
		return true
	}
	if u.RawPath != "" {
		rawSlashes := strings.ReplaceAll(strings.ReplaceAll(u.RawPath, "%2f", "/"), "%2F", "/")
		if hasDotDotSegment(rawSlashes) {
			return true
		}
	}
	escaped := u.EscapedPath()
	if containsEncodedControlOrDotOrBackslash(u.RawPath) || containsEncodedControlOrDotOrBackslash(escaped) {
		return true
	}
	return false
}

// checkGCPRequestIsAllowed determines if an outgoing HTTP request to the GCP API is permitted.
// In preview mode, we allow strictly read-only operations and block any modifications.
func (c *interceptingGCPClient) checkGCPRequestIsAllowed(req *http.Request) bool {
	if req == nil || req.URL == nil {
		return false
	}
	if hasMethodOverrideHeader(req.Header) {
		return false
	}
	if hasUnsafeURLPath(req.URL) {
		return false
	}

	// Allow GET requests as they are read-only.
	if req.Method == http.MethodGet {
		return true
	}

	// POST requests are blocked by default, unless they are specific read-only custom methods.
	if req.Method == http.MethodPost {
		rawLower := strings.ToLower(req.URL.RawPath)
		escapedLower := strings.ToLower(req.URL.EscapedPath())
		// Reject encoded slash (%2f), backslash (%5c), or colon (%3a) on POST so custom-method
		// parsing cannot be confused by delimiter encoding.
		for _, encoded := range []string{"%2f", "%5c", "%3a"} {
			if strings.Contains(rawLower, encoded) || strings.Contains(escapedLower, encoded) {
				return false
			}
		}
		if req.URL.RawPath != "" && strings.Count(req.URL.RawPath, ":") != 1 {
			return false
		}
		// Ensure there is only one colon in the path to avoid ambiguity in parsing.
		if strings.Count(req.URL.Path, ":") != 1 {
			return false
		}
		lastSeg := req.URL.Path
		if slashIdx := strings.LastIndex(lastSeg, "/"); slashIdx != -1 {
			lastSeg = lastSeg[slashIdx+1:]
		}
		colonIdx := strings.LastIndex(lastSeg, ":")
		if colonIdx <= 0 {
			return false
		}
		customMethod := lastSeg[colonIdx+1:]
		if allowedReadOnlyHTTPPostMethods[customMethod] {
			return true
		}
	}
	return false
}

// unconditionalMutatingGRPCWords contains lowercase mutating verbs denied anywhere in a
// gRPC method name (e.g. ReadModifyWriteRow, ReadAndWriteRow, CheckAndCreateItem,
// GetOrInsertItem, GetDeleteItem, PartialUpdateCluster). Empirically audited across
// all KCC gRPC Direct controllers with zero false positives on read methods.
var unconditionalMutatingGRPCWords = map[string]bool{
	"acknowledge": true, "add": true, "apply": true, "approve": true, "attach": true,
	"cancel": true, "commit": true, "copy": true, "create": true,
	"decrypt": true, "delete": true, "demote": true, "destroy": true, "detach": true, "disable": true,
	"enable": true, "encrypt": true, "execute": true,
	"failover": true, "insert": true, "invoke": true,
	"modify": true, "move": true, "mutate": true,
	"pause": true, "promote": true, "publish": true, "purge": true, "put": true,
	"reject": true, "remove": true, "rename": true, "replace": true, "reset": true,
	"restart": true, "resume": true, "revoke": true, "rollback": true, "rotate": true,
	"seek": true, "sign": true, "start": true, "stop": true, "switchover": true,
	"unbind": true, "undelete": true, "undeploy": true, "unlock": true, "update": true, "upsert": true,
	"write": true,
}

// nounHomonymMutatingGRPCWords contains verbs that are mutating actions when used as
// the leading verb (word 0), after a conjunction (And/Or, e.g. GetAndPatchItem), under
// Read* (e.g. ReadPatchRow), or as word 1 for "set" (GetSetPolicy), while legitimately
// appearing as resource nouns in real GCP read RPCs (e.g. BigtableBackup GetBackup,
// GetRestoreVerificationPlan, GetPatchDeployment, GetBuildTrigger, GetResourceRecordSet,
// GetImportJob, GetDeployPolicy, GetRun, GetGrant, GetBigQueryExport, GetCloneJob,
// GetDnsBindPermission, CheckLock).
var nounHomonymMutatingGRPCWords = map[string]bool{
	"backup": true, "bind": true, "clone": true, "deploy": true, "export": true, "grant": true,
	"import": true, "lock": true, "patch": true, "restore": true, "run": true, "set": true, "trigger": true,
}

var allowedReadOnlyGRPCExactMethods = map[string]bool{
	"GetIamPolicy":          true,
	"GetIAMPolicy":          true,
	"TestIamPermissions":    true,
	"TestIAMPermissions":    true,
	"GetOrgPolicy":          true,
	"GetEffectiveOrgPolicy": true,
	"ListOrgPolicies":       true,
	"GetAncestry":           true,
}

var allowedReadOnlyGRPCFirstWords = map[string]bool{
	"Get":      true,
	"List":     true,
	"Describe": true,
	"Check":    true,
	"Validate": true,
	"Search":   true,
	"Query":    true,
	"Lookup":   true,
	"Fetch":    true,
	"Inspect":  true,
	"Read":     true,
}

func isValidGRPCService(s string) bool {
	if s == "" || s[0] == '.' || s[len(s)-1] == '.' || strings.Contains(s, "..") {
		return false
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if !((ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '.' || ch == '_') {
			return false
		}
	}
	return true
}

// isASCIIPascalCase returns true iff s matches ^[A-Z][A-Za-z0-9]*$ strictly in ASCII.
func isASCIIPascalCase(s string) bool {
	if len(s) == 0 || s[0] < 'A' || s[0] > 'Z' {
		return false
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if !((ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9')) {
			return false
		}
	}
	return true
}

// splitPascalCaseWords splits an ASCII PascalCase identifier into words while keeping
// uppercase acronyms intact (e.g. "GetIAMPolicy" -> ["Get", "IAM", "Policy"],
// "GetSACRealm" -> ["Get", "SAC", "Realm"], "ListURLMaps" -> ["List", "URL", "Maps"],
// "ReadModifyWriteRow" -> ["Read", "Modify", "Write", "Row"]).
func splitPascalCaseWords(s string) []string {
	var words []string
	n := len(s)
	i := 0
	for i < n {
		start := i
		i++
		if i < n && s[start] >= 'A' && s[start] <= 'Z' && s[i] >= 'A' && s[i] <= 'Z' {
			for i < n && s[i] >= 'A' && s[i] <= 'Z' {
				if i+1 < n && s[i+1] >= 'a' && s[i+1] <= 'z' {
					break
				}
				i++
			}
			for i < n && s[i] >= '0' && s[i] <= '9' {
				i++
			}
		} else {
			for i < n && ((s[i] >= 'a' && s[i] <= 'z') || (s[i] >= '0' && s[i] <= '9')) {
				i++
			}
		}
		words = append(words, s[start:i])
	}
	return words
}

// checkGCPGRPCMethodIsAllowed enforces a strict default-deny read-only allowlist on gRPC fullMethod names.
func checkGCPGRPCMethodIsAllowed(fullMethod string) bool {
	if !strings.HasPrefix(fullMethod, "/") || strings.Count(fullMethod, "/") != 2 {
		return false
	}
	rest := fullMethod[1:]
	service, methodName, ok := strings.Cut(rest, "/")
	if !ok || !isValidGRPCService(service) || !isASCIIPascalCase(methodName) {
		return false
	}
	words := splitPascalCaseWords(methodName)
	if len(words) == 0 {
		return false
	}

	// Step 1: Hard-deny mutating verbs at word 0, unconditional mutating verbs anywhere
	// in methodName (case-insensitive, stripping trailing digits to defeat Delete2/DELETE),
	// and noun-homonym mutating verbs after And/Or, under Read*, or Set at word 1.
	firstNorm := strings.TrimRight(strings.ToLower(words[0]), "0123456789")
	if unconditionalMutatingGRPCWords[firstNorm] || nounHomonymMutatingGRPCWords[firstNorm] {
		return false
	}
	seenConjunction := false
	for idx, w := range words[1:] {
		wordPos := idx + 1
		norm := strings.TrimRight(strings.ToLower(w), "0123456789")
		if unconditionalMutatingGRPCWords[norm] {
			return false
		}
		if norm == "and" || norm == "or" {
			seenConjunction = true
			continue
		}
		if nounHomonymMutatingGRPCWords[norm] {
			if seenConjunction || words[0] == "Read" || (wordPos == 1 && norm == "set") {
				return false
			}
		}
	}

	// Step 2: Strict default-deny allowlist for read-only methods only.
	if allowedReadOnlyGRPCExactMethods[methodName] {
		return true
	}
	if allowedReadOnlyGRPCFirstWords[words[0]] {
		return true
	}
	if len(words) >= 2 && words[0] == "Batch" && words[1] == "Get" {
		return true
	}
	return false
}

func grpcServiceFromFullMethod(fullMethod string) string {
	trimmed := strings.TrimPrefix(fullMethod, "/")
	service, _, ok := strings.Cut(trimmed, "/")
	if !ok || service == "" {
		return fullMethod
	}
	return service
}

func marshalProtoToPrettyJSON(msg any) string {
	pm, ok := msg.(proto.Message)
	if !ok || pm == nil {
		return ""
	}
	raw, err := (protojson.MarshalOptions{}).Marshal(pm)
	if err != nil {
		return ""
	}
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, raw, "", "  "); err == nil {
		return pretty.String()
	}
	return string(raw)
}

func extractGRPCUpdateMask(req any) []string {
	pm, ok := req.(proto.Message)
	if !ok || pm == nil {
		return nil
	}
	var paths []string
	pm.ProtoReflect().Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		if fd.Kind() != protoreflect.MessageKind || fd.IsList() || fd.IsMap() {
			return true
		}
		if fd.Message().FullName() == "google.protobuf.FieldMask" {
			fmMsg := v.Message()
			pathsField := fmMsg.Descriptor().Fields().ByName("paths")
			if pathsField != nil && pathsField.IsList() {
				list := fmMsg.Get(pathsField).List()
				for i := 0; i < list.Len(); i++ {
					paths = append(paths, list.Get(i).String())
				}
			}
		}
		return true
	})
	return paths
}

func grpcCodeToHTTPStatus(code codes.Code) int {
	switch code {
	case codes.OK:
		return http.StatusOK
	case codes.NotFound:
		return http.StatusNotFound
	case codes.PermissionDenied:
		return http.StatusForbidden
	case codes.Unauthenticated:
		return http.StatusUnauthorized
	case codes.InvalidArgument:
		return http.StatusBadRequest
	case codes.AlreadyExists, codes.FailedPrecondition, codes.Aborted:
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}

// GRPCUnaryClientInterceptor intercepts GCP gRPC unary API calls.
// By default (allowGRPCReads == false), all gRPC calls return "GRPC method blocked by InterceptingGCPClient"
// to preserve cluster-mode PreviewInstance backward compatibility. When allowGRPCReads is enabled
// (local-manifest adoption mode), a strict default-deny read-only allowlist is enforced.
func (c *interceptingGCPClient) GRPCUnaryClientInterceptor() grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		if !c.allowGRPCReads.Load() {
			return fmt.Errorf("GRPC method blocked by InterceptingGCPClient")
		}
		log := klog.FromContext(ctx)
		reqBody := marshalProtoToPrettyJSON(req)

		if !checkGCPGRPCMethodIsAllowed(method) {
			updateMask := extractGRPCUpdateMask(req)
			log.V(2).Info("blockedGRPCMethod", "grpc.method", method)
			blockedErr := BlockedGCPError{
				Method:     "GRPC",
				URL:        method,
				Body:       reqBody,
				UpdateMask: updateMask,
			}
			c.getCallRecorder().RecordBlockedWrite(blockedErr)
			return blockedErr
		}

		if c.qps > 0 {
			limiter := c.getOrCreateRateLimiterForKey(grpcServiceFromFullMethod(method))
			if err := limiter.Wait(ctx); err != nil {
				return err
			}
		}

		if c.upstreamGRPCConn != nil {
			cc = c.upstreamGRPCConn
		}

		err := invoker(ctx, method, req, reply, cc, opts...)
		code := status.Code(err)
		if rec := c.getCallRecorder(); rec != nil {
			var replyBody string
			if err == nil {
				replyBody = marshalProtoToPrettyJSON(reply)
			}
			rec.RecordRead(CapturedGCPRead{
				Protocol:    "grpc",
				Method:      "GRPC",
				URL:         method,
				RequestBody: reqBody,
				StatusCode:  grpcCodeToHTTPStatus(code),
				GRPCCode:    code,
				Body:        replyBody,
			})
		}
		if err != nil {
			log.V(2).Info("forwarded gRPC read returned error", "grpc.method", method, "code", code, "err", err)
		} else {
			log.V(2).Info("forwarded gRPC read", "grpc.method", method, "code", code)
		}
		return err
	}
}

// GRPCStreamClientInterceptor returns a grpc.StreamClientInterceptor that unconditionally
// blocks all GCP gRPC streaming API calls. Provided for future ControllerConfig stream
// interceptor wiring (no current KCC Direct controllers invoke streaming gRPC RPCs).
func (c *interceptingGCPClient) GRPCStreamClientInterceptor() grpc.StreamClientInterceptor {
	return func(ctx context.Context, desc *grpc.StreamDesc, cc *grpc.ClientConn, method string, streamer grpc.Streamer, opts ...grpc.CallOption) (grpc.ClientStream, error) {
		log := klog.FromContext(ctx)
		log.V(2).Info("blockedGRPCStreamMethod", "grpc.method", method)
		blockedErr := BlockedGCPError{
			Method: "GRPC_STREAM",
			URL:    method,
		}
		c.getCallRecorder().RecordBlockedWrite(blockedErr)
		return nil, blockedErr
	}
}
