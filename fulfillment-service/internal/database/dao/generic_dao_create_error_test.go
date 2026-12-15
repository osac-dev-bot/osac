/*
Copyright (c) 2026 Red Hat Inc.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

  http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package dao

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5/pgconn"

	privatev1 "github.com/osac-project/osac/proto/gen/osac/private/v1"
)

func TestCreateRequestTranslateClusterVersionVersionUniqueViolation(t *testing.T) {
	create := &CreateRequest[*privatev1.ClusterVersion]{
		request: request[*privatev1.ClusterVersion]{
			dao: &GenericDAO[*privatev1.ClusterVersion]{kind: "cluster version"},
		},
	}

	err := create.translateError(context.Background(), "attempted-id", "shared", "", "attempted-name",
		&pgconn.PgError{
			Code:           pgerrcode.UniqueViolation,
			ConstraintName: "cluster_versions_unique_spec_version",
		},
	)

	var alreadyExists *ErrAlreadyExists
	if !errors.As(err, &alreadyExists) {
		t.Fatalf("expected ErrAlreadyExists, got %T: %v", err, err)
	}
	if got, want := alreadyExists.Error(), "cluster version with spec.version already exists"; got != want {
		t.Errorf("error message = %q, want %q", got, want)
	}
	if alreadyExists.ID != "" || alreadyExists.Name != "" {
		t.Errorf("error must not claim the attempted object exists: ID=%q Name=%q", alreadyExists.ID, alreadyExists.Name)
	}
	if got, want := alreadyExists.ConstraintName, "cluster_versions_unique_spec_version"; got != want {
		t.Errorf("constraint name = %q, want %q", got, want)
	}
}
