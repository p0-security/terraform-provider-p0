package installpostgresai

import (
	installresources "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install"
)

// A copy of installpostgres, for PostgreSQL (AI). It shares the postgres
// install's hosting.

const PostgresAiKey = "postgres-ai"

// All installable PostgreSQL (AI) components.
var Components = []string{installresources.IamWrite}
