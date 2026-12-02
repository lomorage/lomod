package dbx

import "strings"

// ForEachInBatch builds bounded IN clauses, leaving room for other bindings
// below SQLite's traditional limit of 999 variables per statement.
func ForEachInBatch[T any](values []T, query func(string, []interface{}) error) error {
	const batchSize = 500
	for len(values) > 0 {
		n := len(values)
		if n > batchSize {
			n = batchSize
		}
		args := make([]interface{}, n)
		for i, value := range values[:n] {
			args[i] = value
		}
		placeholders := strings.Repeat("?,", n-1) + "?"
		if err := query(placeholders, args); err != nil {
			return err
		}
		values = values[n:]
	}
	return nil
}
