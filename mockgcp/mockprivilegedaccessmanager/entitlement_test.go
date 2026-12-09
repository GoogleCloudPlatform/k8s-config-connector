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

package mockprivilegedaccessmanager

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/privilegedaccessmanager/v1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

func setupMockPAMService() (*MockService, *PrivilegedAccessManager) {
	env := &common.MockEnvironment{}
	st := storage.NewInMemoryStorage()
	svc := New(env, st)
	return svc, svc.v1
}

func seedEntitlement(t *testing.T, ctx context.Context, svc *MockService, parent, entitlementID string) string {
	t.Helper()
	op, err := svc.v1.CreateEntitlement(ctx, &pb.CreateEntitlementRequest{
		Parent:        parent,
		EntitlementId: entitlementID,
		Entitlement:   &pb.Entitlement{},
	})
	if err != nil {
		t.Fatalf("CreateEntitlement(%s/%s) failed: %v", parent, entitlementID, err)
	}
	doneOp, err := svc.operations.GetOperation(ctx, &longrunning.GetOperationRequest{Name: op.GetName()})
	if err != nil || !doneOp.GetDone() {
		t.Fatalf("CreateEntitlement LRO did not complete: op=%v err=%v", doneOp, err)
	}
	return parent + "/entitlements/" + entitlementID
}

func seedGrant(t *testing.T, ctx context.Context, svc *MockService, entitlementFQN, grantID string, state pb.Grant_State) string {
	t.Helper()
	grantFQN := entitlementFQN + "/grants/" + grantID
	grant := &pb.Grant{
		Name:  grantFQN,
		State: state,
	}
	if err := svc.storage.Create(ctx, grantFQN, grant); err != nil {
		t.Fatalf("seeding grant %s failed: %v", grantFQN, err)
	}
	return grantFQN
}

func assertGrantExists(t *testing.T, ctx context.Context, svc *MockService, grantFQN string) {
	t.Helper()
	got := &pb.Grant{}
	if err := svc.storage.Get(ctx, grantFQN, got); err != nil {
		t.Errorf("expected grant %s to exist, got err: %v", grantFQN, err)
	}
}

func assertGrantNotFound(t *testing.T, ctx context.Context, svc *MockService, grantFQN string) {
	t.Helper()
	got := &pb.Grant{}
	err := svc.storage.Get(ctx, grantFQN, got)
	if status.Code(err) != codes.NotFound {
		t.Errorf("expected grant %s to be NotFound, got err: %v", grantFQN, err)
	}
}

func assertEntitlementState(t *testing.T, ctx context.Context, svc *MockService, fqn string, wantState pb.Entitlement_State) {
	t.Helper()
	ent, err := svc.v1.GetEntitlement(ctx, &pb.GetEntitlementRequest{Name: fqn})
	if err != nil {
		t.Fatalf("GetEntitlement(%s) failed: %v", fqn, err)
	}
	if ent.GetState() != wantState {
		t.Errorf("entitlement %s state = %v, want %v", fqn, ent.GetState(), wantState)
	}
}

func assertEntitlementNotFound(t *testing.T, ctx context.Context, svc *MockService, fqn string) {
	t.Helper()
	_, err := svc.v1.GetEntitlement(ctx, &pb.GetEntitlementRequest{Name: fqn})
	if status.Code(err) != codes.NotFound {
		t.Errorf("expected entitlement %s to be NotFound, got err: %v", fqn, err)
	}
}

func TestDeleteEntitlement_NoGrants(t *testing.T) {
	ctx := context.Background()
	for _, force := range []bool{false, true} {
		name := "force=false"
		if force {
			name = "force=true"
		}
		t.Run(name, func(t *testing.T) {
			svc, server := setupMockPAMService()
			fqn := seedEntitlement(t, ctx, svc, "projects/p1/locations/global", "ent-1")

			op, err := server.DeleteEntitlement(ctx, &pb.DeleteEntitlementRequest{
				Name:  fqn,
				Force: force,
			})
			if err != nil {
				t.Fatalf("DeleteEntitlement(force=%v) unexpected error: %v", force, err)
			}
			doneOp, err := svc.operations.GetOperation(ctx, &longrunning.GetOperationRequest{Name: op.GetName()})
			if err != nil || !doneOp.GetDone() {
				t.Fatalf("DeleteEntitlement LRO did not complete: op=%v err=%v", doneOp, err)
			}
			assertEntitlementNotFound(t, ctx, svc, fqn)
		})
	}
}

func TestDeleteEntitlement_NotFound(t *testing.T) {
	ctx := context.Background()
	_, server := setupMockPAMService()

	_, err := server.DeleteEntitlement(ctx, &pb.DeleteEntitlementRequest{
		Name:  "projects/p1/locations/global/entitlements/missing",
		Force: true,
	})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("DeleteEntitlement(missing) code = %v, want NotFound (err=%v)", status.Code(err), err)
	}
}

func TestDeleteEntitlement_TerminalGrants(t *testing.T) {
	ctx := context.Background()
	terminalStates := []pb.Grant_State{
		pb.Grant_DENIED,
		pb.Grant_ACTIVATION_FAILED,
		pb.Grant_EXPIRED,
		pb.Grant_REVOKED,
		pb.Grant_ENDED,
		pb.Grant_WITHDRAWN,
	}

	for _, state := range terminalStates {
		t.Run(state.String(), func(t *testing.T) {
			svc, server := setupMockPAMService()
			parent := "projects/p1/locations/global"
			fqn := seedEntitlement(t, ctx, svc, parent, "ent-1")
			siblingFQN := seedEntitlement(t, ctx, svc, parent, "ent-1-other")

			grantFQN := seedGrant(t, ctx, svc, fqn, "grant-1", state)
			siblingGrantFQN := seedGrant(t, ctx, svc, siblingFQN, "grant-sibling", state)

			// Without force=true, deletion fails with FailedPrecondition and preserves resources.
			_, err := server.DeleteEntitlement(ctx, &pb.DeleteEntitlementRequest{
				Name:  fqn,
				Force: false,
			})
			if status.Code(err) != codes.FailedPrecondition {
				t.Fatalf("DeleteEntitlement(force=false) code = %v, want FailedPrecondition (err=%v)", status.Code(err), err)
			}
			if !strings.Contains(err.Error(), "has nested resources") {
				t.Errorf("DeleteEntitlement(force=false) error = %q, want substring %q", err.Error(), "has nested resources")
			}
			assertEntitlementState(t, ctx, svc, fqn, pb.Entitlement_AVAILABLE)
			assertGrantExists(t, ctx, svc, grantFQN)

			// With force=true, deletion cascades terminal child grants without touching sibling grants.
			op, err := server.DeleteEntitlement(ctx, &pb.DeleteEntitlementRequest{
				Name:  fqn,
				Force: true,
			})
			if err != nil {
				t.Fatalf("DeleteEntitlement(force=true) unexpected error: %v", err)
			}
			doneOp, err := svc.operations.GetOperation(ctx, &longrunning.GetOperationRequest{Name: op.GetName()})
			if err != nil || !doneOp.GetDone() {
				t.Fatalf("DeleteEntitlement LRO did not complete: op=%v err=%v", doneOp, err)
			}
			if doneOp.GetError() != nil {
				t.Fatalf("DeleteEntitlement LRO returned error: %v", doneOp.GetError())
			}

			assertEntitlementNotFound(t, ctx, svc, fqn)
			assertGrantNotFound(t, ctx, svc, grantFQN)
			assertEntitlementState(t, ctx, svc, siblingFQN, pb.Entitlement_AVAILABLE)
			assertGrantExists(t, ctx, svc, siblingGrantFQN)
		})
	}
}

func TestDeleteEntitlement_OpenGrantsRejectedEvenWithForce(t *testing.T) {
	ctx := context.Background()
	openStates := []pb.Grant_State{
		pb.Grant_APPROVAL_AWAITED,
		pb.Grant_SCHEDULED,
		pb.Grant_ACTIVATING,
		pb.Grant_ACTIVE,
		pb.Grant_REVOKING,
		pb.Grant_WITHDRAWING,
	}

	for _, state := range openStates {
		t.Run(state.String(), func(t *testing.T) {
			svc, server := setupMockPAMService()
			fqn := seedEntitlement(t, ctx, svc, "projects/p1/locations/global", "ent-1")
			openGrantFQN := seedGrant(t, ctx, svc, fqn, "grant-open", state)
			expiredGrantFQN := seedGrant(t, ctx, svc, fqn, "grant-expired", pb.Grant_EXPIRED)

			// force=false reports nested resources.
			_, err := server.DeleteEntitlement(ctx, &pb.DeleteEntitlementRequest{
				Name:  fqn,
				Force: false,
			})
			if status.Code(err) != codes.FailedPrecondition {
				t.Fatalf("DeleteEntitlement(force=false) code = %v, want FailedPrecondition (err=%v)", status.Code(err), err)
			}
			if !strings.Contains(err.Error(), "has nested resources") {
				t.Errorf("DeleteEntitlement(force=false) error = %q, want substring %q", err.Error(), "has nested resources")
			}

			// force=true still rejects deletion when any open grant exists.
			_, err = server.DeleteEntitlement(ctx, &pb.DeleteEntitlementRequest{
				Name:  fqn,
				Force: true,
			})
			if status.Code(err) != codes.FailedPrecondition {
				t.Fatalf("DeleteEntitlement(force=true) code = %v, want FailedPrecondition (err=%v)", status.Code(err), err)
			}
			if !strings.Contains(err.Error(), "open Grants") {
				t.Errorf("DeleteEntitlement(force=true) error = %q, want substring %q", err.Error(), "open Grants")
			}

			assertEntitlementState(t, ctx, svc, fqn, pb.Entitlement_AVAILABLE)
			assertGrantExists(t, ctx, svc, openGrantFQN)
			assertGrantExists(t, ctx, svc, expiredGrantFQN)
		})
	}
}

func TestDeleteEntitlement_HTTPRoundTripAllContainers(t *testing.T) {
	ctx := context.Background()
	svc, _ := setupMockPAMService()

	grpcServer := grpc.NewServer()
	svc.Register(grpcServer)
	svc.operations.RegisterGRPCServices(grpcServer)

	lis := bufconn.Listen(1024 * 1024)
	go func() {
		_ = grpcServer.Serve(lis)
	}()
	t.Cleanup(func() {
		grpcServer.Stop()
		_ = lis.Close()
	})

	conn, err := grpc.DialContext(ctx, "",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
			return lis.Dial()
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("failed to dial bufconn: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	handler, err := svc.NewHTTPMux(ctx, conn)
	if err != nil {
		t.Fatalf("NewHTTPMux() failed: %v", err)
	}

	type errorBody struct {
		Error struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
			Status  string `json:"status"`
		} `json:"error"`
	}

	containers := []struct {
		name   string
		parent string
	}{
		{name: "project", parent: "projects/p1/locations/global"},
		{name: "folder", parent: "folders/123/locations/global"},
		{name: "organization", parent: "organizations/456/locations/global"},
	}

	for _, container := range containers {
		t.Run(container.name, func(t *testing.T) {
			// 1. Terminal grant: omitted force -> 400, force=false -> 400, force=true -> 200 LRO.
			fqn := seedEntitlement(t, ctx, svc, container.parent, "e1")
			expiredGrant := seedGrant(t, ctx, svc, fqn, "g-expired", pb.Grant_EXPIRED)

			for _, query := range []string{
				"?%24alt=json%3Benum-encoding%3Dint",
				"?%24alt=json%3Benum-encoding%3Dint&force=false",
			} {
				req := httptest.NewRequest(http.MethodDelete, "/v1/"+fqn+query, nil)
				rec := httptest.NewRecorder()
				handler.ServeHTTP(rec, req)

				if rec.Code != http.StatusBadRequest {
					t.Fatalf("DELETE %s status = %d, want 400; body: %s", query, rec.Code, rec.Body.String())
				}
				var eb errorBody
				if err := json.Unmarshal(rec.Body.Bytes(), &eb); err != nil {
					t.Fatalf("unmarshaling error response: %v (body: %s)", err, rec.Body.String())
				}
				if eb.Error.Status != "FAILED_PRECONDITION" {
					t.Errorf("error.status = %q, want FAILED_PRECONDITION", eb.Error.Status)
				}
				if !strings.Contains(eb.Error.Message, "has nested resources") {
					t.Errorf("error.message = %q, want substring %q", eb.Error.Message, "has nested resources")
				}
				assertEntitlementState(t, ctx, svc, fqn, pb.Entitlement_AVAILABLE)
				assertGrantExists(t, ctx, svc, expiredGrant)
			}

			reqForce := httptest.NewRequest(http.MethodDelete, "/v1/"+fqn+"?%24alt=json%3Benum-encoding%3Dint&force=true", nil)
			recForce := httptest.NewRecorder()
			handler.ServeHTTP(recForce, reqForce)
			if recForce.Code != http.StatusOK {
				t.Fatalf("DELETE force=true status = %d, want 200; body: %s", recForce.Code, recForce.Body.String())
			}

			var opResp struct {
				Name string `json:"name"`
			}
			if err := json.Unmarshal(recForce.Body.Bytes(), &opResp); err != nil {
				t.Fatalf("unmarshaling LRO response: %v (body: %s)", err, recForce.Body.String())
			}
			if opResp.Name == "" {
				t.Fatalf("expected non-empty LRO name in body: %s", recForce.Body.String())
			}

			pollReq := httptest.NewRequest(http.MethodGet, "/v1/"+opResp.Name, nil)
			pollRec := httptest.NewRecorder()
			handler.ServeHTTP(pollRec, pollReq)
			if pollRec.Code != http.StatusOK {
				t.Fatalf("GET LRO %s status = %d, want 200; body: %s", opResp.Name, pollRec.Code, pollRec.Body.String())
			}
			var pollBody struct {
				Done bool `json:"done"`
			}
			if err := json.Unmarshal(pollRec.Body.Bytes(), &pollBody); err != nil {
				t.Fatalf("unmarshaling poll response: %v", err)
			}
			if !pollBody.Done {
				t.Errorf("expected LRO done=true, body: %s", pollRec.Body.String())
			}

			assertEntitlementNotFound(t, ctx, svc, fqn)
			assertGrantNotFound(t, ctx, svc, expiredGrant)

			// 2. Open grant: force=true -> 400 FAILED_PRECONDITION ("open Grants").
			fqnOpen := seedEntitlement(t, ctx, svc, container.parent, "e-open")
			activeGrant := seedGrant(t, ctx, svc, fqnOpen, "g-active", pb.Grant_ACTIVE)

			reqOpen := httptest.NewRequest(http.MethodDelete, "/v1/"+fqnOpen+"?%24alt=json%3Benum-encoding%3Dint&force=true", nil)
			recOpen := httptest.NewRecorder()
			handler.ServeHTTP(recOpen, reqOpen)
			if recOpen.Code != http.StatusBadRequest {
				t.Fatalf("DELETE with active grant status = %d, want 400; body: %s", recOpen.Code, recOpen.Body.String())
			}
			var ebOpen errorBody
			if err := json.Unmarshal(recOpen.Body.Bytes(), &ebOpen); err != nil {
				t.Fatalf("unmarshaling open-grant error response: %v", err)
			}
			if ebOpen.Error.Status != "FAILED_PRECONDITION" {
				t.Errorf("error.status = %q, want FAILED_PRECONDITION", ebOpen.Error.Status)
			}
			if !strings.Contains(ebOpen.Error.Message, "open Grants") {
				t.Errorf("error.message = %q, want substring %q", ebOpen.Error.Message, "open Grants")
			}
			assertEntitlementState(t, ctx, svc, fqnOpen, pb.Entitlement_AVAILABLE)
			assertGrantExists(t, ctx, svc, activeGrant)

			// 3. Missing entitlement -> 404 NOT_FOUND.
			reqMissing := httptest.NewRequest(http.MethodDelete, "/v1/"+container.parent+"/entitlements/nonexistent?%24alt=json%3Benum-encoding%3Dint&force=true", nil)
			recMissing := httptest.NewRecorder()
			handler.ServeHTTP(recMissing, reqMissing)
			if recMissing.Code != http.StatusNotFound {
				t.Fatalf("DELETE missing status = %d, want 404; body: %s", recMissing.Code, recMissing.Body.String())
			}
		})
	}
}
