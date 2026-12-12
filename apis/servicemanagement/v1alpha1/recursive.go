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

package v1alpha1

// +kcc:proto=google.api.BackendRule
type BackendRule struct {
	// Selects the methods to which this rule applies.
	//
	//  Refer to [selector][google.api.DocumentationRule.selector] for syntax
	//  details.
	// +kcc:proto:field=google.api.BackendRule.selector
	Selector *string `json:"selector,omitempty"`

	// The address of the API backend.
	//
	//  The scheme is used to determine the backend protocol and security.
	//  The following schemes are accepted:
	//
	//     SCHEME        PROTOCOL    SECURITY
	//     http://       HTTP        None
	//     https://      HTTP        TLS
	//     grpc://       gRPC        None
	//     grpcs://      gRPC        TLS
	//
	//  It is recommended to explicitly include a scheme. Leaving out the scheme
	//  may cause constrasting behaviors across platforms.
	//
	//  If the port is unspecified, the default is:
	//  - 80 for schemes without TLS
	//  - 443 for schemes with TLS
	//
	//  For HTTP backends, use [protocol][google.api.BackendRule.protocol]
	//  to specify the protocol version.
	// +kcc:proto:field=google.api.BackendRule.address
	Address *string `json:"address,omitempty"`

	// The number of seconds to wait for a response from a request. The default
	//  varies based on the request protocol and deployment environment.
	// +kcc:proto:field=google.api.BackendRule.deadline
	Deadline *float64 `json:"deadline,omitempty"`

	// Deprecated, do not use.
	// +kcc:proto:field=google.api.BackendRule.min_deadline
	MinDeadline *float64 `json:"minDeadline,omitempty"`

	// The number of seconds to wait for the completion of a long running
	//  operation. The default is no deadline.
	// +kcc:proto:field=google.api.BackendRule.operation_deadline
	OperationDeadline *float64 `json:"operationDeadline,omitempty"`

	// +kcc:proto:field=google.api.BackendRule.path_translation
	PathTranslation *string `json:"pathTranslation,omitempty"`

	// The JWT audience is used when generating a JWT ID token for the backend.
	//  This ID token will be added in the HTTP "authorization" header, and sent
	//  to the backend.
	// +kcc:proto:field=google.api.BackendRule.jwt_audience
	JwtAudience *string `json:"jwtAudience,omitempty"`

	// When disable_auth is true, a JWT ID token won't be generated and the
	//  original "Authorization" HTTP header will be preserved. If the header is
	//  used to carry the original token and is expected by the backend, this
	//  field must be set to true to preserve the header.
	// +kcc:proto:field=google.api.BackendRule.disable_auth
	DisableAuth *bool `json:"disableAuth,omitempty"`

	// The protocol used for sending a request to the backend.
	//  The supported values are "http/1.1" and "h2".
	//
	//  The default value is inferred from the scheme in the
	//  [address][google.api.BackendRule.address] field:
	//
	//     SCHEME        PROTOCOL
	//     http://       http/1.1
	//     https://      http/1.1
	//     grpc://       h2
	//     grpcs://      h2
	//
	//  For secure HTTP backends (https://) that support HTTP/2, set this field
	//  to "h2" for improved performance.
	//
	//  Configuring this field to non-default values is only supported for secure
	//  HTTP backends. This field will be ignored for all other backends.
	//
	//  See
	//  https://www.iana.org/assignments/tls-extensiontype-values/tls-extensiontype-values.xhtml#alpn-protocol-ids
	//  for more details on the supported values.
	// +kcc:proto:field=google.api.BackendRule.protocol
	Protocol *string `json:"protocol,omitempty"`

	// The map between request protocol and the backend address.
	// +kcc:proto:field=google.api.BackendRule.overrides_by_request_protocol
	// +kubebuilder:pruning:PreserveUnknownFields
	// +kubebuilder:validation:Schemaless
	// +kubebuilder:validation:XPreserveUnknownFields
	// +kubebuilder:validation:Type=object
	OverridesByRequestProtocol map[string]BackendRule `json:"overridesByRequestProtocol,omitempty"`
}

// +kcc:proto=google.api.HttpRule
type HTTPRule struct {
	// Selects a method to which this rule applies.
	//
	//  Refer to [selector][google.api.DocumentationRule.selector] for syntax
	//  details.
	// +kcc:proto:field=google.api.HttpRule.selector
	Selector *string `json:"selector,omitempty"`

	// Maps to HTTP GET. Used for listing and getting information about
	//  resources.
	// +kcc:proto:field=google.api.HttpRule.get
	Get *string `json:"get,omitempty"`

	// Maps to HTTP PUT. Used for replacing a resource.
	// +kcc:proto:field=google.api.HttpRule.put
	Put *string `json:"put,omitempty"`

	// Maps to HTTP POST. Used for creating a resource or performing an action.
	// +kcc:proto:field=google.api.HttpRule.post
	Post *string `json:"post,omitempty"`

	// Maps to HTTP DELETE. Used for deleting a resource.
	// +kcc:proto:field=google.api.HttpRule.delete
	Delete *string `json:"delete,omitempty"`

	// Maps to HTTP PATCH. Used for updating a resource.
	// +kcc:proto:field=google.api.HttpRule.patch
	Patch *string `json:"patch,omitempty"`

	// The custom pattern is used for specifying an HTTP method that is not
	//  included in the `pattern` field, such as HEAD, or "*" to leave the
	//  HTTP method unspecified for this rule. The wild-card rule is useful
	//  for services that provide content to Web (HTML) clients.
	// +kcc:proto:field=google.api.HttpRule.custom
	Custom *CustomHTTPPattern `json:"custom,omitempty"`

	// The name of the request field whose value is mapped to the HTTP request
	//  body, or `*` for mapping all request fields not captured by the path
	//  pattern to the HTTP body, or omitted for not having any HTTP request body.
	//
	//  NOTE: the referred field must be present at the top-level of the request
	//  message type.
	// +kcc:proto:field=google.api.HttpRule.body
	Body *string `json:"body,omitempty"`

	// Optional. The name of the response field whose value is mapped to the HTTP
	//  response body. When omitted, the entire response message will be used
	//  as the HTTP response body.
	//
	//  NOTE: The referred field must be present at the top-level of the response
	//  message type.
	// +kcc:proto:field=google.api.HttpRule.response_body
	ResponseBody *string `json:"responseBody,omitempty"`

	// Additional HTTP bindings for the selector. Nested bindings must
	//  not contain an `additional_bindings` field themselves (that is,
	//  the nesting may only be one level deep).
	// +kcc:proto:field=google.api.HttpRule.additional_bindings
	// +kubebuilder:validation:items:XPreserveUnknownFields
	// +kubebuilder:validation:items:Type=object
	AdditionalBindings []HTTPRule `json:"additionalBindings,omitempty"`
}

// +kcc:proto=google.api.Page
type Page struct {
	// The name of the page. It will be used as an identity of the page to
	//  generate URI of the page, text of the link to this page in navigation,
	//  etc. The full page name (start from the root page name to this page
	//  concatenated with `.`) can be used as reference to the page in your
	//  documentation. For example:
	//  <pre><code>pages:
	//  - name: Tutorial
	//    content: &#40;== include tutorial.md ==&#41;
	//    subpages:
	//    - name: Java
	//      content: &#40;== include tutorial_java.md ==&#41;
	//  </code></pre>
	//  You can reference `Java` page using Markdown reference link syntax:
	//  `[Java][Tutorial.Java]`.
	// +kcc:proto:field=google.api.Page.name
	Name *string `json:"name,omitempty"`

	// The Markdown content of the page. You can use ```(== include {path}
	//  ==)``` to include content from a Markdown file. The content can be used
	//  to produce the documentation page such as HTML format page.
	// +kcc:proto:field=google.api.Page.content
	Content *string `json:"content,omitempty"`

	// Subpages of this page. The order of subpages specified here will be
	//  honored in the generated docset.
	// +kcc:proto:field=google.api.Page.subpages
	// +kubebuilder:validation:items:XPreserveUnknownFields
	// +kubebuilder:validation:items:Type=object
	Subpages []Page `json:"subpages,omitempty"`
}
