// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0
package storage

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"google.golang.org/api/googleapi"
)

func TestLabelDiffSuppress(t *testing.T) {
	cases := map[string]struct {
		K, Old, New        string
		ExpectDiffSuppress bool
	}{
		"missing goog-dataplex-asset-id": {
			K:                  "labels.goog-dataplex-asset-id",
			Old:                "test-bucket",
			New:                "",
			ExpectDiffSuppress: true,
		},
		"explicit goog-dataplex-asset-id": {
			K:                  "labels.goog-dataplex-asset-id",
			Old:                "test-bucket",
			New:                "test-bucket-1",
			ExpectDiffSuppress: false,
		},
		"missing goog-dataplex-lake-id": {
			K:                  "labels.goog-dataplex-lake-id",
			Old:                "test-lake",
			New:                "",
			ExpectDiffSuppress: true,
		},
		"explicit goog-dataplex-lake-id": {
			K:                  "labels.goog-dataplex-lake-id",
			Old:                "test-lake",
			New:                "test-lake-1",
			ExpectDiffSuppress: false,
		},
		"missing goog-dataplex-project-id": {
			K:                  "labels.goog-dataplex-project-id",
			Old:                "test-project-12345",
			New:                "",
			ExpectDiffSuppress: true,
		},
		"explicit goog-dataplex-project-id": {
			K:                  "labels.goog-dataplex-project-id",
			Old:                "test-project-12345",
			New:                "test-project-12345-1",
			ExpectDiffSuppress: false,
		},
		"missing goog-dataplex-zone-id": {
			K:                  "labels.goog-dataplex-zone-id",
			Old:                "test-zone1",
			New:                "",
			ExpectDiffSuppress: true,
		},
		"explicit goog-dataplex-zone-id": {
			K:                  "labels.goog-dataplex-zone-id",
			Old:                "test-zone1",
			New:                "test-zone1-1",
			ExpectDiffSuppress: false,
		},
		"labels.%": {
			K:                  "labels.%",
			Old:                "5",
			New:                "1",
			ExpectDiffSuppress: true,
		},
		"deleted custom key": {
			K:                  "labels.my-label",
			Old:                "my-value",
			New:                "",
			ExpectDiffSuppress: false,
		},
		"added custom key": {
			K:                  "labels.my-label",
			Old:                "",
			New:                "my-value",
			ExpectDiffSuppress: false,
		},
	}
	for tn, tc := range cases {
		if resourceDataplexLabelDiffSuppress(tc.K, tc.Old, tc.New, nil) != tc.ExpectDiffSuppress {
			t.Errorf("bad: %s, %q: %q => %q expect DiffSuppress to return %t", tn, tc.K, tc.Old, tc.New, tc.ExpectDiffSuppress)
		}
	}
}

func TestIsIgnorableStorageObjectDeleteError(t *testing.T) {
	var typedNilGerr *googleapi.Error
	var typedNilErr error = typedNilGerr

	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{
			name:     "nil error",
			err:      nil,
			expected: false,
		},
		{
			name:     "typed nil googleapi error",
			err:      typedNilErr,
			expected: false,
		},
		{
			name:     "direct 404 error",
			err:      &googleapi.Error{Code: 404, Message: "Not Found"},
			expected: true,
		},
		{
			name:     "direct 410 error",
			err:      &googleapi.Error{Code: 410, Message: "Gone"},
			expected: true,
		},
		{
			name:     "wrapped 404 error",
			err:      fmt.Errorf("wrapped delete failure: %w", &googleapi.Error{Code: 404, Message: "Not Found"}),
			expected: true,
		},
		{
			name:     "wrapped 410 error",
			err:      fmt.Errorf("wrapped delete failure: %w", &googleapi.Error{Code: 410, Message: "Gone"}),
			expected: true,
		},
		{
			name:     "joined 404 error",
			err:      errors.Join(errors.New("other context"), &googleapi.Error{Code: 404, Message: "Not Found"}),
			expected: true,
		},
		{
			name:     "joined 410 error",
			err:      errors.Join(errors.New("other context"), &googleapi.Error{Code: 410, Message: "Gone"}),
			expected: true,
		},
		{
			name:     "400 Bad Request",
			err:      &googleapi.Error{Code: 400, Message: "Bad Request"},
			expected: false,
		},
		{
			name:     "403 Forbidden",
			err:      &googleapi.Error{Code: 403, Message: "Access Denied"},
			expected: false,
		},
		{
			name:     "409 Conflict",
			err:      &googleapi.Error{Code: 409, Message: "Conflict"},
			expected: false,
		},
		{
			name:     "412 Precondition Failed",
			err:      &googleapi.Error{Code: 412, Message: "Precondition Failed"},
			expected: false,
		},
		{
			name:     "429 Too Many Requests",
			err:      &googleapi.Error{Code: 429, Message: "Rate Limit Exceeded"},
			expected: false,
		},
		{
			name:     "500 Internal Server Error",
			err:      &googleapi.Error{Code: 500, Message: "Internal Server Error"},
			expected: false,
		},
		{
			name:     "wrapped non-ignorable googleapi error (403)",
			err:      fmt.Errorf("wrapped permission error: %w", &googleapi.Error{Code: 403, Message: "Forbidden"}),
			expected: false,
		},
		{
			name:     "generic error",
			err:      errors.New("generic network timeout"),
			expected: false,
		},
		{
			name:     "wrapped generic error",
			err:      fmt.Errorf("wrapped: %w", errors.New("something went wrong")),
			expected: false,
		},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			got := isIgnorableStorageObjectDeleteError(tc.err)
			if got != tc.expected {
				t.Errorf("isIgnorableStorageObjectDeleteError(%v) = %v; want %v", tc.err, got, tc.expected)
			}
		})
	}
}

func TestForceDestroyDeleteWorkerContract(t *testing.T) {
	t.Run("all ignorable errors leave deleteObjectError nil", func(t *testing.T) {
		var deleteObjectError error
		var errMu sync.Mutex
		var wg sync.WaitGroup

		errs := []error{
			nil,
			&googleapi.Error{Code: 404, Message: "Not Found"},
			&googleapi.Error{Code: 410, Message: "Gone"},
			fmt.Errorf("wrapped 404: %w", &googleapi.Error{Code: 404}),
			fmt.Errorf("wrapped 410: %w", &googleapi.Error{Code: 410}),
			errors.Join(errors.New("multierr"), &googleapi.Error{Code: 404}),
		}

		for i := 0; i < 60; i++ {
			wg.Add(1)
			errToReturn := errs[i%len(errs)]
			go func() {
				defer wg.Done()
				if errToReturn != nil {
					if isIgnorableStorageObjectDeleteError(errToReturn) {
						return
					}
					errMu.Lock()
					if deleteObjectError == nil {
						deleteObjectError = errToReturn
					}
					errMu.Unlock()
				}
			}()
		}
		wg.Wait()

		if deleteObjectError != nil {
			t.Fatalf("expected deleteObjectError to be nil, got: %v", deleteObjectError)
		}
	})

	t.Run("concurrent workers retain non-ignorable error amidst ignorable errors", func(t *testing.T) {
		var deleteObjectError error
		var errMu sync.Mutex
		var wg sync.WaitGroup

		expectedErr := &googleapi.Error{Code: 403, Message: "Access Denied"}

		for i := 0; i < 100; i++ {
			wg.Add(1)
			workerID := i
			go func() {
				defer wg.Done()
				var err error
				switch workerID {
				case 50:
					err = expectedErr
				case 10, 20, 30, 40, 60, 70, 80, 90:
					err = &googleapi.Error{Code: 404, Message: "Not Found"}
				case 15, 25, 35, 45, 65, 75, 85, 95:
					err = &googleapi.Error{Code: 410, Message: "Gone"}
				default:
					err = nil
				}

				if err != nil {
					if isIgnorableStorageObjectDeleteError(err) {
						return
					}
					errMu.Lock()
					if deleteObjectError == nil {
						deleteObjectError = err
					}
					errMu.Unlock()
				}
			}()
		}
		wg.Wait()

		if deleteObjectError == nil {
			t.Fatalf("expected deleteObjectError to be set, got nil")
		}
		if deleteObjectError != expectedErr {
			t.Fatalf("expected %v, got %v", expectedErr, deleteObjectError)
		}
	})

	t.Run("concurrent workers only record first non-ignorable error", func(t *testing.T) {
		var deleteObjectError error
		var errMu sync.Mutex
		var wg sync.WaitGroup

		for i := 0; i < 50; i++ {
			wg.Add(1)
			err := fmt.Errorf("error-%d", i)
			go func() {
				defer wg.Done()
				if isIgnorableStorageObjectDeleteError(err) {
					return
				}
				errMu.Lock()
				if deleteObjectError == nil {
					deleteObjectError = err
				}
				errMu.Unlock()
			}()
		}
		wg.Wait()

		if deleteObjectError == nil {
			t.Fatalf("expected deleteObjectError to be set")
		}
		if isIgnorableStorageObjectDeleteError(deleteObjectError) {
			t.Fatalf("expected deleteObjectError to not be ignorable, got %v", deleteObjectError)
		}
	})
}
