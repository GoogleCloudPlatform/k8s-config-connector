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

package binaryauthorization

import (
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/binaryauthorization/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	api "google.golang.org/api/binaryauthorization/v1"
)

func BinaryAuthorizationAttestorSpec_FromAPI(mapCtx *direct.MapContext, in *api.Attestor) *krm.BinaryAuthorizationAttestorSpec {
	if in == nil {
		return nil
	}
	out := &krm.BinaryAuthorizationAttestorSpec{}
	out.Description = direct.LazyPtr(in.Description)
	out.UserOwnedDrydockNote = AttestorUserOwnedDrydockNote_FromAPI(mapCtx, in.UserOwnedGrafeasNote)
	return out
}

func BinaryAuthorizationAttestorSpec_ToAPI(mapCtx *direct.MapContext, in *krm.BinaryAuthorizationAttestorSpec) *api.Attestor {
	if in == nil {
		return nil
	}
	out := &api.Attestor{}
	out.Description = direct.ValueOf(in.Description)
	out.UserOwnedGrafeasNote = AttestorUserOwnedDrydockNote_ToAPI(mapCtx, in.UserOwnedDrydockNote)
	return out
}

func AttestorUserOwnedDrydockNote_FromAPI(mapCtx *direct.MapContext, in *api.UserOwnedGrafeasNote) *krm.AttestorUserOwnedDrydockNote {
	if in == nil {
		return nil
	}
	out := &krm.AttestorUserOwnedDrydockNote{}
	out.NoteRef.External = in.NoteReference
	out.PublicKeys = direct.Slice_FromProto(mapCtx, in.PublicKeys, AttestorPublicKeys_FromAPI)
	return out
}

func AttestorUserOwnedDrydockNote_ToAPI(mapCtx *direct.MapContext, in *krm.AttestorUserOwnedDrydockNote) *api.UserOwnedGrafeasNote {
	if in == nil {
		return nil
	}
	out := &api.UserOwnedGrafeasNote{}
	out.NoteReference = in.NoteRef.External
	out.PublicKeys = direct.Slice_ToProto(mapCtx, in.PublicKeys, AttestorPublicKeys_ToAPI)
	return out
}

func AttestorPublicKeys_FromAPI(mapCtx *direct.MapContext, in *api.AttestorPublicKey) *krm.AttestorPublicKeys {
	if in == nil {
		return nil
	}
	out := &krm.AttestorPublicKeys{}
	out.AsciiArmoredPgpPublicKey = direct.LazyPtr(in.AsciiArmoredPgpPublicKey)
	out.Comment = direct.LazyPtr(in.Comment)
	out.Id = direct.LazyPtr(in.Id)
	out.PkixPublicKey = AttestorPkixPublicKey_FromAPI(mapCtx, in.PkixPublicKey)
	return out
}

func AttestorPublicKeys_ToAPI(mapCtx *direct.MapContext, in *krm.AttestorPublicKeys) *api.AttestorPublicKey {
	if in == nil {
		return nil
	}
	out := &api.AttestorPublicKey{}
	out.AsciiArmoredPgpPublicKey = direct.ValueOf(in.AsciiArmoredPgpPublicKey)
	out.Comment = direct.ValueOf(in.Comment)
	out.Id = direct.ValueOf(in.Id)
	out.PkixPublicKey = AttestorPkixPublicKey_ToAPI(mapCtx, in.PkixPublicKey)
	return out
}

func AttestorPkixPublicKey_FromAPI(mapCtx *direct.MapContext, in *api.PkixPublicKey) *krm.AttestorPkixPublicKey {
	if in == nil {
		return nil
	}
	out := &krm.AttestorPkixPublicKey{}
	out.PublicKeyPem = direct.LazyPtr(in.PublicKeyPem)
	out.SignatureAlgorithm = direct.LazyPtr(in.SignatureAlgorithm)
	return out
}

func AttestorPkixPublicKey_ToAPI(mapCtx *direct.MapContext, in *krm.AttestorPkixPublicKey) *api.PkixPublicKey {
	if in == nil {
		return nil
	}
	out := &api.PkixPublicKey{}
	out.PublicKeyPem = direct.ValueOf(in.PublicKeyPem)
	out.SignatureAlgorithm = direct.ValueOf(in.SignatureAlgorithm)
	return out
}

func BinaryAuthorizationAttestorStatus_FromAPI(mapCtx *direct.MapContext, in *api.Attestor) *krm.BinaryAuthorizationAttestorStatus {
	if in == nil {
		return nil
	}
	out := &krm.BinaryAuthorizationAttestorStatus{}
	out.UpdateTime = direct.LazyPtr(in.UpdateTime)
	if in.UserOwnedGrafeasNote != nil && in.UserOwnedGrafeasNote.DelegationServiceAccountEmail != "" {
		out.UserOwnedDrydockNote = &krm.AttestorUserOwnedDrydockNoteStatus{
			DelegationServiceAccountEmail: direct.LazyPtr(in.UserOwnedGrafeasNote.DelegationServiceAccountEmail),
		}
	}
	return out
}

func BinaryAuthorizationAttestorStatus_ToAPI(mapCtx *direct.MapContext, in *krm.BinaryAuthorizationAttestorStatus) *api.Attestor {
	if in == nil {
		return nil
	}
	out := &api.Attestor{}
	out.UpdateTime = direct.ValueOf(in.UpdateTime)
	if in.UserOwnedDrydockNote != nil && in.UserOwnedDrydockNote.DelegationServiceAccountEmail != nil {
		out.UserOwnedGrafeasNote = &api.UserOwnedGrafeasNote{
			DelegationServiceAccountEmail: direct.ValueOf(in.UserOwnedDrydockNote.DelegationServiceAccountEmail),
		}
	}
	return out
}
