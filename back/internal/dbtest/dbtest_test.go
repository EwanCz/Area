package dbtest

import (
	"testing"

	"gorm.io/gorm"
)

func TestMigratedDBLogsQueriesWithoutTheirValues(t *testing.T) {
	db := MigratedDB(t)

	// GORM asks this filter for the values to print with a failed or slow query.
	filter, ok := db.Logger.(gorm.ParamsFilter)
	if !ok {
		t.Fatalf("the logger %T cannot filter the values of a query", db.Logger)
	}
	sql, vars := filter.ParamsFilter(t.Context(), "INSERT INTO users (password_hash) VALUES ($1)", "$argon2id$secret")
	if sql != "INSERT INTO users (password_hash) VALUES ($1)" || vars != nil {
		t.Errorf("ParamsFilter() = %q, %v; want the statement alone, without its values", sql, vars)
	}
}
