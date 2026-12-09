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

package mockpubsub

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	pb "cloud.google.com/go/pubsub/apiv1/pubsubpb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/operations"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type testProjectStore struct {
	project *projects.ProjectData
}

func (p *testProjectStore) GetProject(name *projects.ProjectName) (*projects.ProjectData, error) {
	if name.ProjectID == p.project.ID || name.ProjectNumber == p.project.Number {
		return p.project, nil
	}
	return nil, status.Errorf(codes.NotFound, "project %q not found", name.String())
}

func (p *testProjectStore) GetProjectByID(projectID string) (*projects.ProjectData, error) {
	if projectID == p.project.ID {
		return p.project, nil
	}
	return nil, status.Errorf(codes.NotFound, "project %q not found", projectID)
}

func (p *testProjectStore) GetProjectByNumber(projectNumberAsString string) (*projects.ProjectData, error) {
	if projectNumberAsString == "1234567890" {
		return p.project, nil
	}
	return nil, status.Errorf(codes.NotFound, "project %q not found", projectNumberAsString)
}

func (p *testProjectStore) GetProjectByIDOrNumber(projectIDOrNumber string) (*projects.ProjectData, error) {
	if projectIDOrNumber == p.project.ID || projectIDOrNumber == "1234567890" {
		return p.project, nil
	}
	return nil, status.Errorf(codes.NotFound, "project %q not found", projectIDOrNumber)
}

func newTestSubscriberService() (*MockService, *subscriberService) {
	store := &testProjectStore{
		project: &projects.ProjectData{
			ID:     "test-project",
			Number: 1234567890,
		},
	}
	env := &common.MockEnvironment{
		Projects: store,
	}
	st := storage.NewInMemoryStorage()
	s := &MockService{
		MockEnvironment: env,
		storage:         st,
		operations:      operations.NewOperationsService(st),
	}
	return s, &subscriberService{MockService: s}
}

func waitForSubscription(t *testing.T, ctx context.Context, svc *subscriberService, name string) *pb.Subscription {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		sub, err := svc.GetSubscription(ctx, &pb.GetSubscriptionRequest{Subscription: name})
		if err == nil {
			return sub
		}
		if status.Code(err) != codes.NotFound {
			t.Fatalf("GetSubscription(%q) unexpected error: %v", name, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for subscription %q to become visible", name)
	return nil
}

func TestSubscriberService_CloudStorageOutputFormat(t *testing.T) {
	ctx := context.Background()
	_, svc := newTestSubscriberService()

	t.Run("CreateSubscription preserves empty AvroConfig and sets defaults", func(t *testing.T) {
		subName := "projects/test-project/subscriptions/avro-empty-create"
		created, err := svc.CreateSubscription(ctx, &pb.Subscription{
			Name:  subName,
			Topic: "projects/test-project/topics/test-topic",
			CloudStorageConfig: &pb.CloudStorageConfig{
				Bucket: "test-bucket",
				OutputFormat: &pb.CloudStorageConfig_AvroConfig_{
					AvroConfig: &pb.CloudStorageConfig_AvroConfig{},
				},
			},
		})
		if err != nil {
			t.Fatalf("CreateSubscription failed: %v", err)
		}
		if created.GetCloudStorageConfig().GetAvroConfig() == nil {
			t.Fatalf("created subscription lost AvroConfig: %+v", created.GetCloudStorageConfig())
		}
		if created.GetCloudStorageConfig().GetTextConfig() != nil {
			t.Fatalf("created subscription unexpectedly has TextConfig: %+v", created.GetCloudStorageConfig())
		}
		if created.GetCloudStorageConfig().GetMaxDuration().GetSeconds() != 300 {
			t.Errorf("MaxDuration = %v, want 300s", created.GetCloudStorageConfig().GetMaxDuration())
		}
		if created.GetAckDeadlineSeconds() != 300 {
			t.Errorf("AckDeadlineSeconds = %d, want 300", created.GetAckDeadlineSeconds())
		}

		got := waitForSubscription(t, ctx, svc, subName)
		if got.GetCloudStorageConfig().GetAvroConfig() == nil {
			t.Fatalf("persisted subscription lost AvroConfig: %+v", got.GetCloudStorageConfig())
		}
	})

	t.Run("CreateSubscription defaults unset OutputFormat to TextConfig", func(t *testing.T) {
		subName := "projects/test-project/subscriptions/text-default-create"
		created, err := svc.CreateSubscription(ctx, &pb.Subscription{
			Name:  subName,
			Topic: "projects/test-project/topics/test-topic",
			CloudStorageConfig: &pb.CloudStorageConfig{
				Bucket:      "test-bucket",
				MaxDuration: durationpb.New(300 * time.Second),
			},
		})
		if err != nil {
			t.Fatalf("CreateSubscription failed: %v", err)
		}
		if created.GetCloudStorageConfig().GetTextConfig() == nil {
			t.Fatalf("expected TextConfig default when OutputFormat is nil, got: %+v", created.GetCloudStorageConfig())
		}
		if created.GetCloudStorageConfig().GetAvroConfig() != nil {
			t.Fatalf("unexpected AvroConfig when OutputFormat was nil: %+v", created.GetCloudStorageConfig())
		}
	})

	t.Run("UpdateSubscription preserves AvroConfig when writeMetadata changes true to false", func(t *testing.T) {
		subName := "projects/test-project/subscriptions/avro-update-false"
		_, err := svc.CreateSubscription(ctx, &pb.Subscription{
			Name:               subName,
			Topic:              "projects/test-project/topics/test-topic",
			AckDeadlineSeconds: 600,
			CloudStorageConfig: &pb.CloudStorageConfig{
				Bucket:      "test-bucket-1",
				MaxDuration: durationpb.New(600 * time.Second),
				OutputFormat: &pb.CloudStorageConfig_AvroConfig_{
					AvroConfig: &pb.CloudStorageConfig_AvroConfig{WriteMetadata: true},
				},
			},
		})
		if err != nil {
			t.Fatalf("CreateSubscription failed: %v", err)
		}
		_ = waitForSubscription(t, ctx, svc, subName)

		updated, err := svc.UpdateSubscription(ctx, &pb.UpdateSubscriptionRequest{
			Subscription: &pb.Subscription{
				Name:               subName,
				Topic:              "projects/test-project/topics/test-topic",
				AckDeadlineSeconds: 300,
				CloudStorageConfig: &pb.CloudStorageConfig{
					Bucket:      "test-bucket-2",
					MaxDuration: durationpb.New(400 * time.Second),
					OutputFormat: &pb.CloudStorageConfig_AvroConfig_{
						AvroConfig: &pb.CloudStorageConfig_AvroConfig{WriteMetadata: false},
					},
				},
			},
			UpdateMask: &fieldmaskpb.FieldMask{
				Paths: []string{"ack_deadline_seconds", "cloud_storage_config"},
			},
		})
		if err != nil {
			t.Fatalf("UpdateSubscription failed: %v", err)
		}
		if updated.GetCloudStorageConfig().GetAvroConfig() == nil {
			t.Fatalf("UpdateSubscription lost AvroConfig: %+v", updated.GetCloudStorageConfig())
		}
		if updated.GetCloudStorageConfig().GetTextConfig() != nil {
			t.Fatalf("UpdateSubscription unexpectedly overwrote OutputFormat with TextConfig: %+v", updated.GetCloudStorageConfig())
		}
		if updated.GetCloudStorageConfig().GetAvroConfig().GetWriteMetadata() {
			t.Errorf("WriteMetadata = true, want false")
		}
		if updated.GetAckDeadlineSeconds() != 400 {
			t.Errorf("AckDeadlineSeconds = %d, want 400", updated.GetAckDeadlineSeconds())
		}

		// Updating an unrelated field (labels) must also preserve AvroConfig.
		updatedLabels, err := svc.UpdateSubscription(ctx, &pb.UpdateSubscriptionRequest{
			Subscription: &pb.Subscription{
				Name:   subName,
				Labels: map[string]string{"env": "test"},
			},
			UpdateMask: &fieldmaskpb.FieldMask{
				Paths: []string{"labels"},
			},
		})
		if err != nil {
			t.Fatalf("UpdateSubscription(labels) failed: %v", err)
		}
		if updatedLabels.GetCloudStorageConfig().GetAvroConfig() == nil {
			t.Fatalf("UpdateSubscription(labels) lost AvroConfig: %+v", updatedLabels.GetCloudStorageConfig())
		}

		// Updating cloud_storage_config without OutputFormat must switch to TextConfig.
		updatedText, err := svc.UpdateSubscription(ctx, &pb.UpdateSubscriptionRequest{
			Subscription: &pb.Subscription{
				Name: subName,
				CloudStorageConfig: &pb.CloudStorageConfig{
					Bucket:      "test-bucket-2",
					MaxDuration: durationpb.New(400 * time.Second),
				},
			},
			UpdateMask: &fieldmaskpb.FieldMask{
				Paths: []string{"cloud_storage_config"},
			},
		})
		if err != nil {
			t.Fatalf("UpdateSubscription(to text) failed: %v", err)
		}
		if updatedText.GetCloudStorageConfig().GetTextConfig() == nil {
			t.Fatalf("expected TextConfig when OutputFormat omitted on update, got: %+v", updatedText.GetCloudStorageConfig())
		}

		// Updating from TextConfig back to empty AvroConfig must restore AvroConfig.
		restoredAvro, err := svc.UpdateSubscription(ctx, &pb.UpdateSubscriptionRequest{
			Subscription: &pb.Subscription{
				Name: subName,
				CloudStorageConfig: &pb.CloudStorageConfig{
					Bucket:      "test-bucket-2",
					MaxDuration: durationpb.New(400 * time.Second),
					OutputFormat: &pb.CloudStorageConfig_AvroConfig_{
						AvroConfig: &pb.CloudStorageConfig_AvroConfig{},
					},
				},
			},
			UpdateMask: &fieldmaskpb.FieldMask{
				Paths: []string{"cloud_storage_config"},
			},
		})
		if err != nil {
			t.Fatalf("UpdateSubscription(restore avro) failed: %v", err)
		}
		if restoredAvro.GetCloudStorageConfig().GetAvroConfig() == nil {
			t.Fatalf("UpdateSubscription failed to restore empty AvroConfig: %+v", restoredAvro.GetCloudStorageConfig())
		}

		// Delete + Recreate with empty AvroConfig must preserve AvroConfig.
		if _, err := svc.DeleteSubscription(ctx, &pb.DeleteSubscriptionRequest{Subscription: subName}); err != nil {
			t.Fatalf("DeleteSubscription failed: %v", err)
		}
		recreated, err := svc.CreateSubscription(ctx, &pb.Subscription{
			Name:  subName,
			Topic: "projects/test-project/topics/test-topic",
			CloudStorageConfig: &pb.CloudStorageConfig{
				Bucket:      "test-bucket-2",
				MaxDuration: durationpb.New(300 * time.Second),
				OutputFormat: &pb.CloudStorageConfig_AvroConfig_{
					AvroConfig: &pb.CloudStorageConfig_AvroConfig{},
				},
			},
		})
		if err != nil {
			t.Fatalf("recreate CreateSubscription failed: %v", err)
		}
		if recreated.GetCloudStorageConfig().GetAvroConfig() == nil {
			t.Fatalf("recreated subscription lost empty AvroConfig: %+v", recreated.GetCloudStorageConfig())
		}
	})
}

func TestSubscriberService_HTTPCloudStorageAvroConfigRoundTrip(t *testing.T) {
	ctx := context.Background()
	mockSvc, _ := newTestSubscriberService()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen failed: %v", err)
	}
	grpcServer := grpc.NewServer()
	mockSvc.Register(grpcServer)
	go func() {
		_ = grpcServer.Serve(lis)
	}()
	defer grpcServer.Stop()

	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("grpc.NewClient failed: %v", err)
	}
	defer conn.Close()

	mux, err := mockSvc.NewHTTPMux(ctx, conn)
	if err != nil {
		t.Fatalf("NewHTTPMux failed: %v", err)
	}
	httpSrv := httptest.NewServer(mux)
	defer httpSrv.Close()

	subURL := httpSrv.URL + "/v1/projects/test-project/subscriptions/http-avro-sub"

	doJSON := func(method, url string, payload string) (int, map[string]any) {
		t.Helper()
		var body io.Reader
		if payload != "" {
			body = bytes.NewBufferString(payload)
		}
		req, err := http.NewRequestWithContext(ctx, method, url, body)
		if err != nil {
			t.Fatalf("NewRequest(%s %s) failed: %v", method, url, err)
		}
		if payload != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := httpSrv.Client().Do(req)
		if err != nil {
			t.Fatalf("%s %s failed: %v", method, url, err)
		}
		defer resp.Body.Close()
		respBytes, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("reading response failed: %v", err)
		}
		var out map[string]any
		if len(respBytes) > 0 {
			if err := json.Unmarshal(respBytes, &out); err != nil {
				t.Fatalf("unmarshaling JSON %q failed: %v", string(respBytes), err)
			}
		}
		return resp.StatusCode, out
	}

	// 1. PUT with empty "avroConfig": {}
	code, resp := doJSON(http.MethodPut, subURL, `{
		"topic": "projects/test-project/topics/test-topic",
		"cloudStorageConfig": {
			"bucket": "test-bucket",
			"maxDuration": "300s",
			"avroConfig": {}
		}
	}`)
	if code != http.StatusOK {
		t.Fatalf("PUT status = %d, want 200 (body: %#v)", code, resp)
	}
	csc, _ := resp["cloudStorageConfig"].(map[string]any)
	if _, hasAvro := csc["avroConfig"]; !hasAvro {
		t.Fatalf("PUT response missing avroConfig: %#v", csc)
	}
	if _, hasText := csc["textConfig"]; hasText {
		t.Fatalf("PUT response unexpectedly contains textConfig: %#v", csc)
	}

	// Wait for eventual consistency write.
	deadline := time.Now().Add(5 * time.Second)
	for {
		getCode, getResp := doJSON(http.MethodGet, subURL, "")
		if getCode == http.StatusOK {
			getCSC, _ := getResp["cloudStorageConfig"].(map[string]any)
			if _, hasAvro := getCSC["avroConfig"]; !hasAvro {
				t.Fatalf("GET response missing avroConfig: %#v", getCSC)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for GET 200 (last status %d)", getCode)
		}
		time.Sleep(50 * time.Millisecond)
	}

	// 2. PATCH with "avroConfig": {"writeMetadata": false} (Terraform style)
	code, resp = doJSON(http.MethodPatch, subURL+"?updateMask=cloudStorageConfig", `{
		"subscription": {
			"cloudStorageConfig": {
				"bucket": "test-bucket-2",
				"maxDuration": "300s",
				"avroConfig": {
					"writeMetadata": false
				}
			}
		}
	}`)
	if code != http.StatusOK {
		t.Fatalf("PATCH (writeMetadata=false) status = %d, want 200 (body: %#v)", code, resp)
	}
	csc, _ = resp["cloudStorageConfig"].(map[string]any)
	if _, hasAvro := csc["avroConfig"]; !hasAvro {
		t.Fatalf("PATCH (writeMetadata=false) response missing avroConfig: %#v", csc)
	}
	if _, hasText := csc["textConfig"]; hasText {
		t.Fatalf("PATCH (writeMetadata=false) response unexpectedly contains textConfig: %#v", csc)
	}

	// 3. PATCH with "avroConfig": {} (Direct REST client style)
	code, resp = doJSON(http.MethodPatch, subURL, `{
		"subscription": {
			"cloudStorageConfig": {
				"bucket": "test-bucket-3",
				"maxDuration": "300s",
				"avroConfig": {}
			}
		},
		"updateMask": "cloudStorageConfig"
	}`)
	if code != http.StatusOK {
		t.Fatalf("PATCH (empty avroConfig) status = %d, want 200 (body: %#v)", code, resp)
	}
	csc, _ = resp["cloudStorageConfig"].(map[string]any)
	if _, hasAvro := csc["avroConfig"]; !hasAvro {
		t.Fatalf("PATCH (empty avroConfig) response missing avroConfig: %#v", csc)
	}
	if _, hasText := csc["textConfig"]; hasText {
		t.Fatalf("PATCH (empty avroConfig) response unexpectedly contains textConfig: %#v", csc)
	}

	// 4. PATCH omitting avroConfig switches to textConfig: {}
	code, resp = doJSON(http.MethodPatch, subURL, `{
		"subscription": {
			"cloudStorageConfig": {
				"bucket": "test-bucket-3",
				"maxDuration": "300s"
			}
		},
		"updateMask": "cloudStorageConfig"
	}`)
	if code != http.StatusOK {
		t.Fatalf("PATCH (omit avroConfig) status = %d, want 200 (body: %#v)", code, resp)
	}
	csc, _ = resp["cloudStorageConfig"].(map[string]any)
	if _, hasText := csc["textConfig"]; !hasText {
		t.Fatalf("PATCH (omit avroConfig) response missing textConfig: %#v", csc)
	}
	if _, hasAvro := csc["avroConfig"]; hasAvro {
		t.Fatalf("PATCH (omit avroConfig) response unexpectedly contains avroConfig: %#v", csc)
	}
}
