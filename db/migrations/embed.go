package migrations

import _ "embed"

//go:embed 001_catalog.up.sql
var CatalogUp string

//go:embed 001_catalog.down.sql
var CatalogDown string

//go:embed 002_seal_manifest.up.sql
var SealUp string

//go:embed 002_seal_manifest.down.sql
var SealDown string

//go:embed 003_search.up.sql
var SearchUp string

//go:embed 003_search.down.sql
var SearchDown string
