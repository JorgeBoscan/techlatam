package store

import "embed"

// Migrations is every goose migration the build knows. Commands that must refuse a database at another schema version
// (cmd/admin restore-replay) compare it with the version the database reports; the deploy still runs goose on the
// directory itself.
//
//go:embed migrations/*.sql
var Migrations embed.FS
