package catalog

import "fmt"

// validateSourceMetadata checks the catalog source schema version.
func validateSourceMetadata(catalog *Catalog) error {
	if catalog.sourceSchemaVersion != daoSourceSchemaVersion {
		return fmt.Errorf("catalog source schema version = %d, want %d", catalog.sourceSchemaVersion, daoSourceSchemaVersion)
	}
	return nil
}
