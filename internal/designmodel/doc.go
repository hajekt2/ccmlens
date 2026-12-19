// Package designmodel owns typed, catalog-backed design entities and the
// shared read and selection rules. It does not own SQL or driver mechanics,
// public CLI DTOs, or output presentation.
//
// The kind identity registry maps public object kinds to catalog identities.
// The relation-owner registry
// describes reader-specific owner tables and labels; it does not redefine
// structural edges or change stored data. The selected-version registry records
// each family's read shape and transport; it does not widen key rules or
// change stored data.
package designmodel
