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

package secret_test

import (
	"context"
	"strings"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1/secret"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestNormalizedSecret(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add corev1 to scheme: %v", err)
	}

	victimSecret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "db-creds",
			Namespace: "victim-ns",
		},
		Type: corev1.SecretTypeBasicAuth,
		Data: map[string][]byte{
			"username": []byte("victim-admin"),
			"password": []byte("victim-secret-password"),
		},
	}
	attackerSecret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "db-creds",
			Namespace: "attacker-ns",
		},
		Type: corev1.SecretTypeBasicAuth,
		Data: map[string][]byte{
			"username": []byte("attacker-admin"),
			"password": []byte("attacker-secret-password"),
		},
	}

	reader := fake.NewClientBuilder().WithScheme(scheme).WithObjects(victimSecret, attackerSecret).Build()

	tests := []struct {
		name           string
		ref            *secret.BasicAuthSecretRef
		otherNamespace string
		wantErr        bool
		wantErrSubstr  string
		wantUsername   string
		wantPassword   string
	}{
		{
			name: "rejects cross-namespace secret reference",
			ref: &secret.BasicAuthSecretRef{
				Name:      "db-creds",
				Namespace: "victim-ns",
			},
			otherNamespace: "attacker-ns",
			wantErr:        true,
			wantErrSubstr:  "cross-namespace secret references are not permitted",
		},
		{
			name: "rejects cross-namespace secret reference when resource namespace is empty",
			ref: &secret.BasicAuthSecretRef{
				Name:      "db-creds",
				Namespace: "victim-ns",
			},
			otherNamespace: "",
			wantErr:        true,
			wantErrSubstr:  "cross-namespace secret references are not permitted",
		},
		{
			name: "allows same-namespace secret reference with empty ref namespace",
			ref: &secret.BasicAuthSecretRef{
				Name: "db-creds",
			},
			otherNamespace: "attacker-ns",
			wantErr:        false,
			wantUsername:   "attacker-admin",
			wantPassword:   "attacker-secret-password",
		},
		{
			name: "allows same-namespace secret reference with matching explicit namespace",
			ref: &secret.BasicAuthSecretRef{
				Name:      "db-creds",
				Namespace: "attacker-ns",
			},
			otherNamespace: "attacker-ns",
			wantErr:        false,
			wantUsername:   "attacker-admin",
			wantPassword:   "attacker-secret-password",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := secret.NormalizedSecret(ctx, tc.ref, reader, tc.otherNamespace)
			if (err != nil) != tc.wantErr {
				t.Fatalf("NormalizedSecret() error = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr {
				if tc.wantErrSubstr != "" && !strings.Contains(err.Error(), tc.wantErrSubstr) {
					t.Errorf("NormalizedSecret() error = %q, want substring %q", err.Error(), tc.wantErrSubstr)
				}
				if tc.ref.Username != "" || tc.ref.Password != "" {
					t.Errorf("NormalizedSecret() leaked credentials on error: username=%q password=%q", tc.ref.Username, tc.ref.Password)
				}
				return
			}
			if tc.ref.Username != tc.wantUsername || tc.ref.Password != tc.wantPassword {
				t.Errorf("NormalizedSecret() got (%q, %q), want (%q, %q)", tc.ref.Username, tc.ref.Password, tc.wantUsername, tc.wantPassword)
			}
		})
	}
}
