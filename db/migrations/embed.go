package migrations

import _ "embed"

//go:embed 001_catalog.up.sql
var CatalogUp string

//go:embed 001_catalog.down.sql
var CatalogDown string
