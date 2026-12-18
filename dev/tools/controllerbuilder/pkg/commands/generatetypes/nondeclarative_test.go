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

package generatetypes

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/dev/tools/controllerbuilder/pkg/options"
	"github.com/GoogleCloudPlatform/k8s-config-connector/dev/tools/controllerbuilder/pkg/protoapi"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestNonDeclarativePatternReason(t *testing.T) {
	for _, tc := range []struct {
		pattern    string
		wantMatch  bool
		wantSubstr string
	}{
		// Declarative control-plane patterns
		{
			pattern:   "projects/{project}/locations/{location}/widgets/{widget}",
			wantMatch: false,
		},
		{
			// "versions" is an ancestor segment, not the leaf collection ("specs")
			pattern:   "projects/{project}/locations/{location}/apis/{api}/versions/{version}/specs/{spec}",
			wantMatch: false,
		},
		{
			// Wildcard "*" segments are ignored just like "{param}" segments
			pattern:   "projects/*/locations/*/apis/*/versions/*/specs/*",
			wantMatch: false,
		},
		{
			pattern:    "projects/*/locations/*/agents/*/versions/*",
			wantMatch:  true,
			wantSubstr: `version snapshot leaf collection "versions"`,
		},
		{
			pattern:   "projects/{project}/locations/{location}/backupPolicies/{backup_policy}",
			wantMatch: false,
		},
		{
			pattern:   "projects/{project}/locations/{location}/backupVaults/{backup_vault}",
			wantMatch: false,
		},
		// Criterion 2: Ephemeral runtime parent / leaf segments
		{
			pattern:    "projects/{project}/locations/{location}/reasoningEngines/{reasoning_engine}/sessions/{session}",
			wantMatch:  true,
			wantSubstr: `ephemeral runtime collection "sessions"`,
		},
		{
			pattern:    "projects/{project}/locations/{location}/sessions/{session}/events/{event}",
			wantMatch:  true,
			wantSubstr: `ephemeral runtime collection "sessions"`,
		},
		{
			pattern:    "projects/{project}/deviceSessions/{session}",
			wantMatch:  true,
			wantSubstr: `ephemeral runtime collection "deviceSessions"`,
		},
		{
			pattern:    "projects/{project}/locations/{location}/channels/{channel}/dvrSessions/{dvr_session}",
			wantMatch:  true,
			wantSubstr: `ephemeral window collection "dvrSessions"`,
		},
		{
			pattern:    "projects/{project}/locations/{location}/conversations/{conversation}/participants/{participant}",
			wantMatch:  true,
			wantSubstr: `ephemeral runtime collection "conversations"`,
		},
		{
			pattern:    "projects/{project}/locations/{location}/processes/{process}/runs/{run}",
			wantMatch:  true,
			wantSubstr: `ephemeral execution collection "runs"`,
		},
		{
			pattern:    "projects/{project}/locations/{location}/imageImports/{job}",
			wantMatch:  true,
			wantSubstr: `ephemeral execution collection "imageImports"`,
		},
		{
			pattern:    "projects/{project}/locations/{location}/repositories/{repository}/workflowInvocations/{workflow_invocation}",
			wantMatch:  true,
			wantSubstr: `ephemeral execution collection "workflowInvocations"`,
		},
		{
			pattern:    "projects/{project}/locations/{location}/trainingPipelines/{training_pipeline}",
			wantMatch:  true,
			wantSubstr: `ephemeral execution collection "trainingPipelines"`,
		},
		{
			pattern:    "projects/{project}/locations/{location}/migrationJobs/{migration_job}",
			wantMatch:  true,
			wantSubstr: `ephemeral execution collection "migrationJobs"`,
		},
		{
			pattern:    "projects/{project}/locations/{location}/repositories/{repository}/pullRequests/{pull_request}/pullRequestComments/{pull_request_comment}",
			wantMatch:  true,
			wantSubstr: `ephemeral activity collection "pullRequests"`,
		},
		{
			pattern:    "projects/{project}/locations/{location}/unitOperations/{unitOperation}",
			wantMatch:  true,
			wantSubstr: `ephemeral execution collection "unitOperations"`,
		},
		{
			pattern:    "projects/{project}/locations/{location}/repositories/{repository}/issues/{issue}/issueComments/{issue_comment}",
			wantMatch:  true,
			wantSubstr: `ephemeral activity collection "issues"`,
		},
		// Criterion 3.1: High-cardinality data-plane records / documents / SKUs / telemetry
		{
			pattern:    "projects/{project}/locations/{location}/instances/{instance}/dataTables/{data_table}/dataTableRows/{data_table_row}",
			wantMatch:  true,
			wantSubstr: `data-plane record leaf collection "dataTableRows"`,
		},
		{
			pattern:    "projects/{project}/locations/{location}/collections/{collection}/dataStores/{data_store}/branches/{branch}/documents/{document}",
			wantMatch:  true,
			wantSubstr: `data-plane document leaf collection "documents"`,
		},
		{
			pattern:    "projects/{project}/locations/{location}/ragCorpora/{rag_corpus}/ragFiles/{rag_file}",
			wantMatch:  true,
			wantSubstr: `data-plane document leaf collection "ragFiles"`,
		},
		{
			pattern:    "projects/{project}/locations/{location}/catalogs/{catalog}/branches/{branch}/products/{product}",
			wantMatch:  true,
			wantSubstr: `data-plane catalog item leaf collection "products"`,
		},
		{
			pattern:    "projects/{project}/occurrences/{occurrence}",
			wantMatch:  true,
			wantSubstr: `data-plane telemetry leaf collection "occurrences"`,
		},
		{
			pattern:    "projects/{project}/locations/{location}/metadataStores/{metadata_store}/artifacts/{artifact}",
			wantMatch:  true,
			wantSubstr: `data-plane lineage leaf collection "artifacts"`,
		},
		// Criterion 3.2: Version snapshots, tags, experiments, test cases & examples
		{
			pattern:    "projects/{project}/locations/{location}/datasets/{dataset}/datasetVersions/{dataset_version}",
			wantMatch:  true,
			wantSubstr: `version snapshot leaf collection "datasetVersions"`,
		},
		{
			pattern:    "projects/{project}/locations/{location}/agents/{agent}/versions/{version}",
			wantMatch:  true,
			wantSubstr: `version snapshot leaf collection "versions"`,
		},
		{
			pattern:    "projects/{project}/locations/{location}/repositories/{repository}/packages/{package}/tags/{tag}",
			wantMatch:  true,
			wantSubstr: `artifact tag leaf collection "tags"`,
		},
		{
			pattern:    "projects/{project}/locations/{location}/agents/{agent}/environments/{environment}/experiments/{experiment}",
			wantMatch:  true,
			wantSubstr: `evaluation/experiment leaf collection "experiments"`,
		},
		{
			pattern:    "projects/{project}/locations/{location}/agents/{agent}/testCases/{test_case}",
			wantMatch:  true,
			wantSubstr: `evaluation/test-case leaf collection "testCases"`,
		},
		{
			pattern:    "projects/{project}/locations/{location}/agents/{agent}/playbooks/{playbook}/examples/{example}",
			wantMatch:  true,
			wantSubstr: `training/evaluation example leaf collection "examples"`,
		},
		// Criterion 3.3: Point-in-time backups & snapshots
		{
			pattern:    "projects/{project}/locations/{location}/backupVaults/{backup_vault}/backups/{backup}",
			wantMatch:  true,
			wantSubstr: `point-in-time backup leaf collection "backups"`,
		},
		{
			pattern:    "projects/{project}/locations/{location}/sources/{source}/utilizationReports/{utilization_report}",
			wantMatch:  true,
			wantSubstr: `point-in-time snapshot leaf collection "utilizationReports"`,
		},
		{
			pattern:    "projects/{project}/snoozes/{snooze}",
			wantMatch:  true,
			wantSubstr: `ephemeral window collection "snoozes"`,
		},
		{
			pattern:    "projects/{project}/locations/{location}/replays/{replay}",
			wantMatch:  true,
			wantSubstr: `ephemeral execution collection "replays"`,
		},
		{
			pattern:    "projects/{project}/locations/{location}/entitlements/{entitlement}/grants/{grant}",
			wantMatch:  true,
			wantSubstr: `ephemeral execution collection "grants"`,
		},
		{
			pattern:    "projects/{project}/cases/{case}/comments/{comment}",
			wantMatch:  true,
			wantSubstr: `ephemeral activity collection "cases"`,
		},
		{
			pattern:    "projects/{project}/locations/{location}/liveSessions/{live_session}",
			wantMatch:  true,
			wantSubstr: `ephemeral runtime collection "liveSessions"`,
		},
		{
			pattern:    "projects/{project}/locations/{location}/glossaries/{glossary}/glossaryEntries/{glossary_entry}",
			wantMatch:  true,
			wantSubstr: `data-plane glossary entry leaf collection "glossaryEntries"`,
		},
		{
			pattern:    "projects/{project}/locations/{location}/productSets/{product_set}",
			wantMatch:  true,
			wantSubstr: `data-plane catalog leaf collection "productSets"`,
		},
		{
			pattern:    "projects/{project}/locations/{location}/products/{product}/referenceImages/{reference_image}",
			wantMatch:  true,
			wantSubstr: `data-plane catalog item leaf collection "referenceImages"`,
		},
		{
			pattern:    "projects/{project}/locations/{location}/sources/{source}/diskMigrationJobs/{disk_migration_job}",
			wantMatch:  true,
			wantSubstr: `ephemeral execution collection "diskMigrationJobs"`,
		},
		{
			pattern:    "projects/{project}/locations/{location}/volumes/{volume}/snapshots/{snapshot}",
			wantMatch:  true,
			wantSubstr: `point-in-time snapshot leaf collection "snapshots"`,
		},
	} {
		reason, ok := nonDeclarativePatternReason(tc.pattern)
		if ok != tc.wantMatch {
			t.Errorf("nonDeclarativePatternReason(%q) ok = %v, want %v (reason: %q)", tc.pattern, ok, tc.wantMatch, reason)
			continue
		}
		if tc.wantMatch && !strings.Contains(reason, tc.wantSubstr) {
			t.Errorf("nonDeclarativePatternReason(%q) = %q, want substring %q", tc.pattern, reason, tc.wantSubstr)
		}
	}
}

func TestNonDeclarativeRPCReason(t *testing.T) {
	for _, tc := range []struct {
		name       string
		methods    []string
		wantMatch  bool
		wantSubstr string
	}{
		{
			name:      "declarative CRUD resource",
			methods:   []string{"CreateWidget", "GetWidget", "UpdateWidget", "DeleteWidget"},
			wantMatch: false,
		},
		{
			name:      "declarative immutable resource with Create + Get + Delete",
			methods:   []string{"CreateWidget", "GetWidget", "DeleteWidget"},
			wantMatch: false,
		},
		{
			name:      "declarative destroy-protected resource with Create + Get + Update",
			methods:   []string{"CreateWidget", "GetWidget", "UpdateWidget"},
			wantMatch: false,
		},
		{
			name:       "read-only discovered resource (Get only)",
			methods:    []string{"GetWidget", "ListWidgets"},
			wantMatch:  true,
			wantSubstr: "read-only/discovered resource",
		},
		{
			name:       "one-shot execution (Create + Get only, no Update or Delete)",
			methods:    []string{"CreateWidget", "GetWidget"},
			wantMatch:  true,
			wantSubstr: "one-shot execution",
		},
		{
			name:       "one-shot execution with Cancel RPC and no Update",
			methods:    []string{"CreateWidget", "GetWidget", "DeleteWidget", "CancelWidget"},
			wantMatch:  true,
			wantSubstr: "one-shot execution",
		},
		{
			name:      "declarative resource with optional Purge helper alongside single-resource CRUD",
			methods:   []string{"CreateWidget", "GetWidget", "UpdateWidget", "DeleteWidget", "PurgeWidgets"},
			wantMatch: false,
		},
		{
			name:      "declarative resource with optional BulkCreate helper alongside single-resource CRUD",
			methods:   []string{"CreateWidget", "GetWidget", "UpdateWidget", "DeleteWidget", "BulkCreateWidgets"},
			wantMatch: false,
		},
		{
			name:      "declarative resource with BatchCreate and single-resource Update + Delete",
			methods:   []string{"BatchCreateWidgets", "GetWidget", "UpdateWidget", "DeleteWidget"},
			wantMatch: false,
		},
		{
			name:       "bulk-only collection with BatchCreate/BatchUpdate/BatchDelete and Get",
			methods:    []string{"BatchCreateWidgets", "BatchUpdateWidgets", "BatchDeleteWidgets", "GetWidget"},
			wantMatch:  true,
			wantSubstr: "bulk/purge data-plane RPCs [BatchCreateWidgets BatchUpdateWidgets BatchDeleteWidgets] on \"widgets\" without single-resource Create/Update/Delete",
		},
		{
			name:       "bulk-only collection with Purge and Get",
			methods:    []string{"PurgeWidgets", "GetWidget"},
			wantMatch:  true,
			wantSubstr: "bulk/purge data-plane RPCs [PurgeWidgets] on \"widgets\" without single-resource Create/Update/Delete",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pbPath := writeWidgetServiceProtoWithMethods(t, t.TempDir(), "projects/{project}/locations/{location}/widgets/{widget}", tc.methods)
			api, err := protoapi.LoadProto(pbPath, "")
			if err != nil {
				t.Fatalf("LoadProto: %v", err)
			}
			d, err := api.Files().FindDescriptorByName(protoreflect.FullName("google.cloud.example.v1.Widget"))
			if err != nil {
				t.Fatalf("FindDescriptorByName: %v", err)
			}
			msg := d.(protoreflect.MessageDescriptor)
			reason, ok := nonDeclarativeResourceReason(api, msg)
			if ok != tc.wantMatch {
				t.Fatalf("nonDeclarativeResourceReason() ok = %v, want %v (reason: %q)", ok, tc.wantMatch, reason)
			}
			if tc.wantMatch && !strings.Contains(reason, tc.wantSubstr) {
				t.Errorf("nonDeclarativeResourceReason() = %q, want substring %q", reason, tc.wantSubstr)
			}
		})
	}
}

func TestRunGenerateCRDRejectsNewNonDeclarativeResourceWithoutFlag(t *testing.T) {
	apiDir := t.TempDir()
	pbPath := writeSessionWidgetProto(t, t.TempDir())

	baseOpts := func() *GenerateCRDOptions {
		return &GenerateCRDOptions{
			GenerateOptions: &options.GenerateOptions{
				ProtoSourcePath: pbPath,
				APIVersion:      "example.cnrm.cloud.google.com/v1alpha1",
			},
			ServiceName:         "google.cloud.example.v1",
			OutputAPIDirectory:  apiDir,
			Resources:           options.ResourceList{{Kind: "ExampleSession", ProtoName: "Session"}},
			PrepopulateResource: true,
		}
	}

	// 1. Scaffolding a new non-declarative resource fails without --allow-non-declarative.
	err := RunGenerateCRD(context.Background(), baseOpts())
	if err == nil || !strings.Contains(err.Error(), "--allow-non-declarative") {
		t.Fatalf("expected --allow-non-declarative error, got: %v", err)
	}
	typeFile := filepath.Join(apiDir, "example/v1alpha1/examplesession_types.go")
	if _, statErr := os.Stat(typeFile); !os.IsNotExist(statErr) {
		t.Fatalf("expected %s not to be created on failure", typeFile)
	}

	// 2. Passing --allow-non-declarative succeeds and creates <kind>_types.go.
	allowed := baseOpts()
	allowed.AllowNonDeclarative = true
	if err := RunGenerateCRD(context.Background(), allowed); err != nil {
		t.Fatalf("RunGenerateCRD with AllowNonDeclarative: %v", err)
	}
	if _, statErr := os.Stat(typeFile); statErr != nil {
		t.Fatalf("expected %s to exist after AllowNonDeclarative: %v", typeFile, statErr)
	}

	// 3. Re-running when <kind>_types.go already exists succeeds even without --allow-non-declarative.
	if err := RunGenerateCRD(context.Background(), baseOpts()); err != nil {
		t.Fatalf("RunGenerateCRD on existing resource without AllowNonDeclarative: %v", err)
	}
}

func TestRunGenerateCRDReportsAllRejectedResources(t *testing.T) {
	str := descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()
	sessionOpts := &descriptorpb.MessageOptions{}
	proto.SetExtension(sessionOpts, annotations.E_Resource, &annotations.ResourceDescriptor{
		Type:    "example.googleapis.com/Session",
		Pattern: []string{"projects/{project}/locations/{location}/sessions/{session}"},
	})
	productOpts := &descriptorpb.MessageOptions{}
	proto.SetExtension(productOpts, annotations.E_Resource, &annotations.ResourceDescriptor{
		Type:    "example.googleapis.com/Product",
		Pattern: []string{"projects/{project}/locations/{location}/catalogs/{catalog}/products/{product}"},
	})
	fds := &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{
		{
			Name:    proto.String("google/cloud/example/v1/resources.proto"),
			Package: proto.String("google.cloud.example.v1"),
			Syntax:  proto.String("proto3"),
			MessageType: []*descriptorpb.DescriptorProto{
				{
					Name:    proto.String("Session"),
					Options: sessionOpts,
					Field:   []*descriptorpb.FieldDescriptorProto{{Name: proto.String("name"), Number: proto.Int32(1), Type: str}},
				},
				{
					Name:    proto.String("Product"),
					Options: productOpts,
					Field:   []*descriptorpb.FieldDescriptorProto{{Name: proto.String("name"), Number: proto.Int32(1), Type: str}},
				},
			},
		},
		{
			Name:    proto.String("google/cloud/example/v1beta/beta.proto"),
			Package: proto.String("google.cloud.example.v1beta"),
			Syntax:  proto.String("proto3"),
			MessageType: []*descriptorpb.DescriptorProto{
				{
					Name:  proto.String("AlphaWidget"),
					Field: []*descriptorpb.FieldDescriptorProto{{Name: proto.String("name"), Number: proto.Int32(1), Type: str}},
				},
				{
					Name:  proto.String("BetaGadget"),
					Field: []*descriptorpb.FieldDescriptorProto{{Name: proto.String("name"), Number: proto.Int32(1), Type: str}},
				},
			},
		},
	}}
	b, err := proto.Marshal(fds)
	if err != nil {
		t.Fatalf("marshalling descriptor set: %v", err)
	}
	pbPath := filepath.Join(t.TempDir(), "multi.pb")
	writeFile(t, pbPath, string(b))

	// 1. Multiple non-GA resources are all listed in the error report.
	nonGAErr := RunGenerateCRD(context.Background(), &GenerateCRDOptions{
		GenerateOptions: &options.GenerateOptions{
			ProtoSourcePath: pbPath,
			APIVersion:      "example.cnrm.cloud.google.com/v1alpha1",
		},
		ServiceName:        "google.cloud.example.v1beta",
		OutputAPIDirectory: t.TempDir(),
		Resources: options.ResourceList{
			{Kind: "ExampleAlphaWidget", ProtoName: "AlphaWidget"},
			{Kind: "ExampleBetaGadget", ProtoName: "BetaGadget"},
		},
		PrepopulateResource: true,
	})
	if nonGAErr == nil {
		t.Fatalf("expected non-GA rejection error, got nil")
	}
	for _, want := range []string{"rejected 2 non-GA resource(s)", "ExampleAlphaWidget", "ExampleBetaGadget", "--allow-non-ga-proto"} {
		if !strings.Contains(nonGAErr.Error(), want) {
			t.Errorf("expected non-GA error %q to contain %q", nonGAErr.Error(), want)
		}
	}

	// 2. Multiple non-declarative resources are all listed in the error report.
	nonDeclErr := RunGenerateCRD(context.Background(), &GenerateCRDOptions{
		GenerateOptions: &options.GenerateOptions{
			ProtoSourcePath: pbPath,
			APIVersion:      "example.cnrm.cloud.google.com/v1alpha1",
		},
		ServiceName:        "google.cloud.example.v1",
		OutputAPIDirectory: t.TempDir(),
		Resources: options.ResourceList{
			{Kind: "ExampleSession", ProtoName: "Session"},
			{Kind: "ExampleProduct", ProtoName: "Product"},
		},
		PrepopulateResource: true,
	})
	if nonDeclErr == nil {
		t.Fatalf("expected non-declarative rejection error, got nil")
	}
	for _, want := range []string{"rejected 2 suspected non-declarative resource(s)", "ExampleSession", "ExampleProduct", "--allow-non-declarative"} {
		if !strings.Contains(nonDeclErr.Error(), want) {
			t.Errorf("expected non-declarative error %q to contain %q", nonDeclErr.Error(), want)
		}
	}
}

func writeSessionWidgetProto(t *testing.T, dir string) string {
	t.Helper()
	str := descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()
	msgOpts := &descriptorpb.MessageOptions{}
	proto.SetExtension(msgOpts, annotations.E_Resource, &annotations.ResourceDescriptor{
		Type:    "example.googleapis.com/Session",
		Pattern: []string{"projects/{project}/locations/{location}/sessions/{session}"},
	})
	fds := &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{{
		Name:    proto.String("google/cloud/example/v1/session.proto"),
		Package: proto.String("google.cloud.example.v1"),
		Syntax:  proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{{
			Name:    proto.String("Session"),
			Options: msgOpts,
			Field: []*descriptorpb.FieldDescriptorProto{
				{Name: proto.String("name"), Number: proto.Int32(1), Type: str},
				{Name: proto.String("display_name"), Number: proto.Int32(2), Type: str},
			},
		}},
	}}}
	b, err := proto.Marshal(fds)
	if err != nil {
		t.Fatalf("marshalling descriptor set: %v", err)
	}
	path := filepath.Join(dir, "session.pb")
	writeFile(t, path, string(b))
	return path
}

func writeWidgetServiceProtoWithMethods(t *testing.T, dir, pattern string, methodNames []string) string {
	t.Helper()
	str := descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()
	msgOpts := &descriptorpb.MessageOptions{}
	proto.SetExtension(msgOpts, annotations.E_Resource, &annotations.ResourceDescriptor{
		Type:    "example.googleapis.com/Widget",
		Pattern: []string{pattern},
	})
	var methods []*descriptorpb.MethodDescriptorProto
	for _, m := range methodNames {
		methods = append(methods, &descriptorpb.MethodDescriptorProto{
			Name:       proto.String(m),
			InputType:  proto.String(".google.cloud.example.v1.Widget"),
			OutputType: proto.String(".google.cloud.example.v1.Widget"),
		})
	}
	fds := &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{{
		Name:    proto.String("google/cloud/example/v1/widget.proto"),
		Package: proto.String("google.cloud.example.v1"),
		Syntax:  proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{{
			Name:    proto.String("Widget"),
			Options: msgOpts,
			Field: []*descriptorpb.FieldDescriptorProto{
				{Name: proto.String("name"), Number: proto.Int32(1), Type: str},
			},
		}},
		Service: []*descriptorpb.ServiceDescriptorProto{{
			Name:   proto.String("WidgetService"),
			Method: methods,
		}},
	}}}
	b, err := proto.Marshal(fds)
	if err != nil {
		t.Fatalf("marshalling descriptor set: %v", err)
	}
	path := filepath.Join(dir, "widget_service.pb")
	writeFile(t, path, string(b))
	return path
}

func checkResourceTypeNonDeclarative(t *testing.T, filename, pkg, msgName, resType, pattern string) (string, bool) {
	t.Helper()
	str := descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()
	msgOpts := &descriptorpb.MessageOptions{}
	proto.SetExtension(msgOpts, annotations.E_Resource, &annotations.ResourceDescriptor{
		Type:    resType,
		Pattern: []string{pattern},
	})
	fds := &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{{
		Name:    proto.String(filename),
		Package: proto.String(pkg),
		Syntax:  proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{{
			Name:    proto.String(msgName),
			Options: msgOpts,
			Field: []*descriptorpb.FieldDescriptorProto{
				{Name: proto.String("name"), Number: proto.Int32(1), Type: str},
			},
		}},
	}}}
	b, err := proto.Marshal(fds)
	if err != nil {
		t.Fatalf("marshalling descriptor set: %v", err)
	}
	path := filepath.Join(t.TempDir(), msgName+".pb")
	writeFile(t, path, string(b))
	api, err := protoapi.LoadProto(path, "")
	if err != nil {
		t.Fatalf("LoadProto(%s): %v", resType, err)
	}
	d, err := api.Files().FindDescriptorByName(protoreflect.FullName(pkg + "." + msgName))
	if err != nil {
		t.Fatalf("FindDescriptorByName(%s): %v", msgName, err)
	}
	return nonDeclarativeResourceReason(api, d.(protoreflect.MessageDescriptor))
}

func TestNonDeclarativeDataPlaneResourceTypes(t *testing.T) {
	reason, got := checkResourceTypeNonDeclarative(
		t,
		"google/cloud/bigquery/storage/v1/stream.proto",
		"google.cloud.bigquery.storage.v1",
		"WriteStream",
		"bigquerystorage.googleapis.com/WriteStream",
		"projects/{project}/datasets/{dataset}/tables/{table}/streams/{stream}",
	)
	if !got || !strings.Contains(reason, "data-plane stream") {
		t.Fatalf("WriteStream: got (%q, %v), want match containing 'data-plane stream'", reason, got)
	}

	if reason, got := checkResourceTypeNonDeclarative(
		t,
		"google/cloud/datastream/v1/datastream_resources.proto",
		"google.cloud.datastream.v1",
		"Stream",
		"datastream.googleapis.com/Stream",
		"projects/{project}/locations/{location}/streams/{stream}",
	); got {
		t.Fatalf("datastream.googleapis.com/Stream unexpectedly flagged: %q", reason)
	}

	if reason, got := checkResourceTypeNonDeclarative(
		t,
		"google/devtools/artifactregistry/v1/file.proto",
		"google.devtools.artifactregistry.v1",
		"File",
		"artifactregistry.googleapis.com/File",
		"projects/{project}/locations/{location}/repositories/{repository}/files/{file}",
	); !got || !strings.Contains(reason, "data-plane artifact file") {
		t.Fatalf("artifactregistry.googleapis.com/File: got (%q, %v), want match containing 'data-plane artifact file'", reason, got)
	}

	if reason, got := checkResourceTypeNonDeclarative(
		t,
		"google/devtools/artifactregistry/v1/package.proto",
		"google.devtools.artifactregistry.v1",
		"Package",
		"artifactregistry.googleapis.com/Package",
		"projects/{project}/locations/{location}/repositories/{repository}/packages/{package}",
	); !got || !strings.Contains(reason, "data-plane artifact package") {
		t.Fatalf("artifactregistry.googleapis.com/Package: got (%q, %v), want match containing 'data-plane artifact package'", reason, got)
	}

	if reason, got := checkResourceTypeNonDeclarative(
		t,
		"google/cloud/commerce/consumer/procurement/v1/order.proto",
		"google.cloud.commerce.consumer.procurement.v1",
		"Order",
		"cloudcommerceconsumerprocurement.googleapis.com/Order",
		"billingAccounts/{billing_account}/orders/{order}",
	); !got || !strings.Contains(reason, "commercial marketplace order") {
		t.Fatalf("cloudcommerceconsumerprocurement.googleapis.com/Order: got (%q, %v), want match containing 'commercial marketplace order'", reason, got)
	}

	if reason, got := checkResourceTypeNonDeclarative(
		t,
		"google/cloud/translation/v3/adaptive_mt.proto",
		"google.cloud.translation.v3",
		"AdaptiveMtFile",
		"translate.googleapis.com/AdaptiveMtFile",
		"projects/{project}/locations/{location}/adaptiveMtDatasets/{dataset}/adaptiveMtFiles/{file}",
	); !got || !strings.Contains(reason, "data-plane training file") {
		t.Fatalf("translate.googleapis.com/AdaptiveMtFile: got (%q, %v), want match containing 'data-plane training file'", reason, got)
	}

	if reason, got := checkResourceTypeNonDeclarative(
		t,
		"google/cloud/retail/v2/generative_question.proto",
		"google.cloud.retail.v2",
		"GenerativeQuestionConfig",
		"retail.googleapis.com/GenerativeQuestionConfig",
		"projects/{project}/locations/{location}/catalogs/{catalog}/generativeQuestions/{question}",
	); !got || !strings.Contains(reason, "data-plane catalog facet question") {
		t.Fatalf("retail.googleapis.com/GenerativeQuestionConfig: got (%q, %v), want match containing 'data-plane catalog facet question'", reason, got)
	}

	if reason, got := checkResourceTypeNonDeclarative(
		t,
		"google/cloud/dialogflow/v2/answer_record.proto",
		"google.cloud.dialogflow.v2",
		"AnswerRecord",
		"dialogflow.googleapis.com/AnswerRecord",
		"projects/{project}/locations/{location}/answerRecords/{answer_record}",
	); !got || !strings.Contains(reason, "data-plane feedback record") {
		t.Fatalf("dialogflow.googleapis.com/AnswerRecord: got (%q, %v), want match containing 'data-plane feedback record'", reason, got)
	}

	if reason, got := checkResourceTypeNonDeclarative(
		t,
		"google/cloud/talent/v4/job.proto",
		"google.cloud.talent.v4",
		"Job",
		"jobs.googleapis.com/Job",
		"projects/{project}/tenants/{tenant}/jobs/{job}",
	); !got || !strings.Contains(reason, "data-plane job posting") {
		t.Fatalf("jobs.googleapis.com/Job: got (%q, %v), want match containing 'data-plane job posting'", reason, got)
	}

	if reason, got := checkResourceTypeNonDeclarative(
		t,
		"google/cloud/migrationcenter/v1/migrationcenter.proto",
		"google.cloud.migrationcenter.v1",
		"Asset",
		"migrationcenter.googleapis.com/Asset",
		"projects/{project}/locations/{location}/assets/{asset}",
	); !got || !strings.Contains(reason, "data-plane discovered asset inventory") {
		t.Fatalf("migrationcenter.googleapis.com/Asset: got (%q, %v), want match containing 'data-plane discovered asset inventory'", reason, got)
	}

	if reason, got := checkResourceTypeNonDeclarative(
		t,
		"google/cloud/vectorsearch/v1/data_object.proto",
		"google.cloud.vectorsearch.v1",
		"DataObject",
		"vectorsearch.googleapis.com/DataObject",
		"projects/{project}/locations/{location}/collections/{collection}/dataObjects/{dataObject}",
	); !got || !strings.Contains(reason, "data-plane record") {
		t.Fatalf("vectorsearch.googleapis.com/DataObject: got (%q, %v), want match containing 'data-plane record'", reason, got)
	}

	if reason, got := checkResourceTypeNonDeclarative(
		t,
		"google/devtools/cloudprofiler/v2/profiler.proto",
		"google.devtools.cloudprofiler.v2",
		"Profile",
		"cloudprofiler.googleapis.com/Profile",
		"projects/{project}/profiles/{profile}",
	); !got || !strings.Contains(reason, "data-plane cumulative records") {
		t.Fatalf("cloudprofiler.googleapis.com/Profile: got (%q, %v), want match containing 'data-plane cumulative records'", reason, got)
	}

	if reason, got := checkResourceTypeNonDeclarative(
		t,
		"google/cloud/securitycenter/v2/finding.proto",
		"google.cloud.securitycenter.v2",
		"Finding",
		"securitycenter.googleapis.com/Finding",
		"organizations/{organization}/sources/{source}/findings/{finding}",
	); !got || !strings.Contains(reason, "data-plane cumulative records") {
		t.Fatalf("securitycenter.googleapis.com/Finding: got (%q, %v), want match containing 'data-plane cumulative records'", reason, got)
	}

	if reason, got := checkResourceTypeNonDeclarative(
		t,
		"google/cloud/agentregistry/v1/skill.proto",
		"google.cloud.agentregistry.v1",
		"SkillRevision",
		"agentregistry.googleapis.com/SkillRevision",
		"projects/{project}/locations/{location}/skills/{skill}/revisions/{revision}",
	); !got || !strings.Contains(reason, "data-plane skill archive revision") {
		t.Fatalf("agentregistry.googleapis.com/SkillRevision: got (%q, %v), want match containing 'data-plane skill archive revision'", reason, got)
	}

	if reason, got := checkResourceTypeNonDeclarative(
		t,
		"google/cloud/dataform/v1/dataform.proto",
		"google.cloud.dataform.v1",
		"CompilationResult",
		"dataform.googleapis.com/CompilationResult",
		"projects/{project}/locations/{location}/repositories/{repository}/compilationResults/{compilation_result}",
	); !got || !strings.Contains(reason, "data-plane compilation output") {
		t.Fatalf("dataform.googleapis.com/CompilationResult: got (%q, %v), want match containing 'data-plane compilation output'", reason, got)
	}

	if reason, got := checkResourceTypeNonDeclarative(
		t,
		"google/cloud/security/privateca/v1/resources.proto",
		"google.cloud.security.privateca.v1",
		"CertificateRevocationList",
		"privateca.googleapis.com/CertificateRevocationList",
		"projects/{project}/locations/{location}/caPools/{ca_pool}/certificateAuthorities/{certificate_authority}/certificateRevocationLists/{certificate_revocation_list}",
	); !got || !strings.Contains(reason, "CA-generated certificate revocation artifact") {
		t.Fatalf("privateca.googleapis.com/CertificateRevocationList: got (%q, %v), want match containing 'CA-generated certificate revocation artifact'", reason, got)
	}
}

func TestNonDeclarativeEphemeralResourceTypes(t *testing.T) {
	reason, got := checkResourceTypeNonDeclarative(
		t,
		"google/cloud/video/transcoder/v1/resources.proto",
		"google.cloud.video.transcoder.v1",
		"Job",
		"transcoder.googleapis.com/Job",
		"projects/{project}/locations/{location}/jobs/{job}",
	)
	if !got || !strings.Contains(reason, "ephemeral execution") {
		t.Fatalf("transcoder.googleapis.com/Job: got (%q, %v), want match containing 'ephemeral execution'", reason, got)
	}

	if reason, got := checkResourceTypeNonDeclarative(
		t,
		"google/cloud/run/v2/job.proto",
		"google.cloud.run.v2",
		"Job",
		"run.googleapis.com/Job",
		"projects/{project}/locations/{location}/jobs/{job}",
	); got {
		t.Fatalf("run.googleapis.com/Job unexpectedly flagged: %q", reason)
	}

	if reason, got := checkResourceTypeNonDeclarative(
		t,
		"google/cloud/tasks/v2/task.proto",
		"google.cloud.tasks.v2",
		"Task",
		"cloudtasks.googleapis.com/Task",
		"projects/{project}/locations/{location}/queues/{queue}/tasks/{task}",
	); !got || !strings.Contains(reason, "ephemeral queued task") {
		t.Fatalf("cloudtasks.googleapis.com/Task: got (%q, %v), want match containing 'ephemeral queued task'", reason, got)
	}

	if reason, got := checkResourceTypeNonDeclarative(
		t,
		"google/cloud/dataplex/v1/tasks.proto",
		"google.cloud.dataplex.v1",
		"Task",
		"dataplex.googleapis.com/Task",
		"projects/{project}/locations/{location}/lakes/{lake}/tasks/{task}",
	); got {
		t.Fatalf("dataplex.googleapis.com/Task unexpectedly flagged: %q", reason)
	}

	if reason, got := checkResourceTypeNonDeclarative(
		t,
		"google/cloud/cloudsecuritycompliance/v1/audit.proto",
		"google.cloud.cloudsecuritycompliance.v1",
		"FrameworkAudit",
		"cloudsecuritycompliance.googleapis.com/FrameworkAudit",
		"organizations/{organization}/locations/{location}/frameworkAudits/{framework_audit}",
	); !got || !strings.Contains(reason, "one-shot audit execution") {
		t.Fatalf("cloudsecuritycompliance.googleapis.com/FrameworkAudit: got (%q, %v), want match containing 'one-shot audit execution'", reason, got)
	}

	if reason, got := checkResourceTypeNonDeclarative(
		t,
		"google/cloud/dialogflow/v2/conversation_model.proto",
		"google.cloud.dialogflow.v2",
		"ConversationModelEvaluation",
		"dialogflow.googleapis.com/ConversationModelEvaluation",
		"projects/{project}/locations/{location}/conversationModels/{conversation_model}/evaluations/{evaluation}",
	); !got || !strings.Contains(reason, "one-shot ML evaluation run") {
		t.Fatalf("dialogflow.googleapis.com/ConversationModelEvaluation: got (%q, %v), want match containing 'one-shot ML evaluation run'", reason, got)
	}

	if reason, got := checkResourceTypeNonDeclarative(
		t,
		"google/cloud/compute/v1/compute.proto",
		"google.cloud.compute.v1",
		"InstanceGroupManagerResizeRequest",
		"compute.googleapis.com/InstanceGroupManagerResizeRequest",
		"projects/{project}/zones/{zone}/instanceGroupManagers/{instance_group_manager}/resizeRequests/{resize_request}",
	); !got || !strings.Contains(reason, "one-shot queued VM resize execution") {
		t.Fatalf("compute.googleapis.com/InstanceGroupManagerResizeRequest: got (%q, %v), want match containing 'one-shot queued VM resize execution'", reason, got)
	}
}

func TestNonDeclarativeCrossResourceSideEffectsResourceTypes(t *testing.T) {
	if reason, got := checkResourceTypeNonDeclarative(
		t,
		"google/cloud/backupdr/v1/autoprotectionpolicybinding.proto",
		"google.cloud.backupdr.v1",
		"AutoProtectionPolicyBinding",
		"backupdr.googleapis.com/AutoProtectionPolicyBinding",
		"projects/{project}/locations/{location}/autoProtectionPolicies/{auto_protection_policy}/bindings/{binding}",
	); !got || !strings.Contains(reason, "cross-resource protection workflow") {
		t.Fatalf("backupdr.googleapis.com/AutoProtectionPolicyBinding: got (%q, %v), want match containing 'cross-resource protection workflow'", reason, got)
	}

	if reason, got := checkResourceTypeNonDeclarative(
		t,
		"google/cloud/kms/v1/hsm_management.proto",
		"google.cloud.kms.v1",
		"SingleTenantHsmInstance",
		"cloudkms.googleapis.com/SingleTenantHsmInstance",
		"projects/{project}/locations/{location}/singleTenantHsmInstances/{single_tenant_hsm_instance}",
	); !got || !strings.Contains(reason, "cross-resource quorum workflow") {
		t.Fatalf("cloudkms.googleapis.com/SingleTenantHsmInstance: got (%q, %v), want match containing 'cross-resource quorum workflow'", reason, got)
	}

	if reason, got := checkResourceTypeNonDeclarative(
		t,
		"google/cloud/kms/v1/hsm_management.proto",
		"google.cloud.kms.v1",
		"SingleTenantHsmInstanceProposal",
		"cloudkms.googleapis.com/SingleTenantHsmInstanceProposal",
		"projects/{project}/locations/{location}/singleTenantHsmInstances/{single_tenant_hsm_instance}/proposals/{proposal}",
	); !got || !strings.Contains(reason, "cross-resource quorum action proposal") {
		t.Fatalf("cloudkms.googleapis.com/SingleTenantHsmInstanceProposal: got (%q, %v), want match containing 'cross-resource quorum action proposal'", reason, got)
	}
}
