package rowstore

import (
	"context"
	"strings"
	"sync"
)

// PhysicalSchema caches successful schema inspections for one reader lifetime.
// Failed and partial inspections are retried. Transactions must use a fresh
// instance bound to their own connection, never a pooled reader's cache.
type PhysicalSchema struct {
	mu            sync.Mutex
	Tables        map[string]bool
	CatalogLoaded bool
	names         map[string][]string
	inventory     func(context.Context) ([]TableSchema, uint64, error)
	tableKey      func(string) string
	inspect       func(context.Context, string) ([]string, uint64, error)
	// Probe preserves adapters whose presence contract uses individual queries.
	// Only successful presence is cached; a suppressed error is retried.
	Probe func(context.Context, string) (bool, uint64, error)
}

func NewPhysicalSchemaInventory(tables func(context.Context) ([]TableSchema, uint64, error), columns func(context.Context, string) ([]string, uint64, error), tableKey func(string) string) *PhysicalSchema {
	return &PhysicalSchema{inventory: tables, inspect: columns, tableKey: tableKey, Tables: map[string]bool{}, names: map[string][]string{}}
}

func (s *PhysicalSchema) TableExists(ctx context.Context, table string) (bool, uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := s.tableKey(table)
	if exists, ok := s.Tables[key]; ok {
		return exists, 0, nil
	}
	if s.Probe != nil {
		exists, count, err := s.Probe(ctx, table)
		if exists && err == nil {
			s.Tables[key] = true
		}
		return exists, count, err
	}
	if s.CatalogLoaded {
		return false, 0, nil
	}
	names, count, err := s.inventory(ctx)
	if err != nil {
		return false, count, err
	}
	s.Tables = map[string]bool{}
	for _, table := range names {
		s.Tables[s.tableKey(table.Name)] = true
	}
	s.CatalogLoaded = true
	return s.Tables[key], count, nil
}

func (s *PhysicalSchema) ColumnSet(ctx context.Context, table string) (map[string]bool, uint64, error) {
	names, count, err := s.InspectColumns(ctx, table)
	columns := make(map[string]bool, len(names))
	for _, name := range names {
		columns[strings.ToUpper(name)] = true
	}
	return columns, count, err
}

// InspectColumns preserves physical spelling/order and returns independent slices.
func (s *PhysicalSchema) InspectColumns(ctx context.Context, table string) ([]string, uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := strings.ToUpper(table)
	if names, ok := s.names[key]; ok {
		return append([]string(nil), names...), 0, nil
	}
	columns, count, err := s.inspect(ctx, table)
	if err != nil {
		return nil, count, err
	}
	s.names[key] = append([]string(nil), columns...)
	return append([]string(nil), columns...), count, nil
}
