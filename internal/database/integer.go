package database

import (
	"database/sql"
	"fmt"
	"strconv"
)

// LegacyIntegerValue converts the scanner representations a driver returns for
// an integer column, keeping NULL, Boolean and text values as the repository
// previews read them; it is not a catalog-typed integer decoder. RowStore
// adapters validate catalog kinds and ranges separately.
func LegacyIntegerValue(v any) (int64, error) {
	switch value := v.(type) {
	case int64:
		return value, nil
	case int:
		return int64(value), nil
	case int32:
		// alexbrainman/odbc exposes SQL INTEGER/SMALLINT as int32.
		return int64(value), nil
	case int16:
		return int64(value), nil
	case int8:
		return int64(value), nil
	case bool:
		if value {
			return 1, nil
		}
		return 0, nil
	case string:
		return strconv.ParseInt(value, 10, 64)
	case []byte:
		return strconv.ParseInt(string(value), 10, 64)
	case sql.NullInt64:
		if value.Valid {
			return value.Int64, nil
		}
	}
	return 0, fmt.Errorf("expected integer, got %T", v)
}
