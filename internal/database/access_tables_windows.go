//go:build windows && (386 || amd64)

package database

import (
	"context"
	"fmt"
	"runtime"
	"sort"
	"syscall"
	"unsafe"

	"github.com/alexbrainman/odbc/api"
)

var sqlTablesW = syscall.NewLazyDLL("odbc32.dll").NewProc("SQLTablesW")

func listAccessODBCTables(ctx context.Context, dsn string) ([]TableInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var rawEnvironment api.SQLHANDLE
	if ret := api.SQLAllocHandle(api.SQLSMALLINT(api.SQL_HANDLE_ENV), api.SQLHANDLE(api.SQL_NULL_HANDLE), &rawEnvironment); !odbcSuccess(ret) {
		return nil, fmt.Errorf("allocate ODBC metadata environment: return code %d", ret)
	}
	environment := api.SQLHENV(rawEnvironment)
	defer api.SQLFreeHandle(api.SQLSMALLINT(api.SQL_HANDLE_ENV), rawEnvironment)
	if ret := api.SQLSetEnvUIntPtrAttr(environment, api.SQLINTEGER(api.SQL_ATTR_ODBC_VERSION), api.SQL_OV_ODBC3, 0); !odbcSuccess(ret) {
		return nil, fmt.Errorf("set ODBC metadata version: return code %d", ret)
	}

	var rawConnection api.SQLHANDLE
	if ret := api.SQLAllocHandle(api.SQLSMALLINT(api.SQL_HANDLE_DBC), rawEnvironment, &rawConnection); !odbcSuccess(ret) {
		return nil, fmt.Errorf("allocate ODBC metadata connection: return code %d", ret)
	}
	connection := api.SQLHDBC(rawConnection)
	defer api.SQLFreeHandle(api.SQLSMALLINT(api.SQL_HANDLE_DBC), rawConnection)
	connectionString := api.StringToUTF16(dsn)
	ret := api.SQLDriverConnect(connection, 0, (*api.SQLWCHAR)(unsafe.Pointer(&connectionString[0])), api.SQLSMALLINT(api.SQL_NTS), nil, 0, nil, api.SQLUSMALLINT(api.SQL_DRIVER_NOPROMPT))
	runtime.KeepAlive(connectionString)
	if !odbcSuccess(ret) {
		return nil, odbcMetadataError("connect ODBC metadata session", api.SQLSMALLINT(api.SQL_HANDLE_DBC), rawConnection, ret)
	}
	defer api.SQLDisconnect(connection)
	return listAccessODBCConnectionTables(ctx, connection)
}

// Only the statement is owned here. Never allocate, connect, disconnect or
// free a DBC: this handle belongs to the active pooled connection.
func listAccessODBCConnectionTables(ctx context.Context, connection api.SQLHDBC) ([]TableInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rawConnection := api.SQLHANDLE(connection)
	var rawStatement api.SQLHANDLE
	if ret := api.SQLAllocHandle(api.SQLSMALLINT(api.SQL_HANDLE_STMT), rawConnection, &rawStatement); !odbcSuccess(ret) {
		return nil, odbcMetadataError("allocate ODBC metadata statement", api.SQLSMALLINT(api.SQL_HANDLE_DBC), rawConnection, ret)
	}
	statement := api.SQLHSTMT(rawStatement)
	defer api.SQLFreeHandle(api.SQLSMALLINT(api.SQL_HANDLE_STMT), rawStatement)
	tableTypes := api.StringToUTF16("TABLE,VIEW")
	nameLength := api.SQLSMALLINT(api.SQL_NTS)
	result, _, callErr := sqlTablesW.Call(
		uintptr(rawStatement),
		0, 0, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(&tableTypes[0])), uintptr(uint16(nameLength)),
	)
	runtime.KeepAlive(tableTypes)
	if !odbcSuccess(api.SQLRETURN(result)) {
		return nil, fmt.Errorf("enumerate Access tables through ODBC SQLTables: return code %d: %w", api.SQLRETURN(result), callErr)
	}

	tables := make([]TableInfo, 0, 264)
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		ret := api.SQLFetch(statement)
		if ret == api.SQLRETURN(api.SQL_NO_DATA) {
			break
		}
		if !odbcSuccess(ret) {
			return nil, odbcMetadataError("read Access table metadata", api.SQLSMALLINT(api.SQL_HANDLE_STMT), rawStatement, ret)
		}
		name, err := odbcMetadataText(statement, 3)
		if err != nil {
			return nil, err
		}
		tableType, err := odbcMetadataText(statement, 4)
		if err != nil {
			return nil, err
		}
		if name != "" && (tableType == "TABLE" || tableType == "VIEW") {
			tables = append(tables, TableInfo{Name: name, Type: tableType})
		}
	}
	sort.Slice(tables, func(i, j int) bool {
		if tables[i].Name != tables[j].Name {
			return tables[i].Name < tables[j].Name
		}
		return tables[i].Type < tables[j].Type
	})
	return tables, nil
}

func odbcMetadataText(statement api.SQLHSTMT, column api.SQLUSMALLINT) (string, error) {
	buffer := make([]api.SQLWCHAR, 256)
	var length api.SQLLEN
	ret := api.SQLGetData(statement, column, api.SQLSMALLINT(api.SQL_C_WCHAR), api.SQLPOINTER(unsafe.Pointer(&buffer[0])), api.SQLLEN(len(buffer)*2), &length)
	runtime.KeepAlive(buffer)
	if !odbcSuccess(ret) {
		return "", odbcMetadataError("read ODBC table metadata column", api.SQLSMALLINT(api.SQL_HANDLE_STMT), api.SQLHANDLE(statement), ret)
	}
	if length == api.SQLLEN(api.SQL_NULL_DATA) {
		return "", nil
	}
	return odbcUTF16String(buffer), nil
}

func odbcMetadataError(operation string, handleType api.SQLSMALLINT, handle api.SQLHANDLE, result api.SQLRETURN) error {
	var state [6]api.SQLWCHAR
	var message [api.SQL_MAX_MESSAGE_LENGTH + 1]api.SQLWCHAR
	var native api.SQLINTEGER
	var messageLength api.SQLSMALLINT
	ret := api.SQLGetDiagRec(handleType, handle, 1, &state[0], &native, &message[0], api.SQLSMALLINT(len(message)), &messageLength)
	if odbcSuccess(ret) {
		return fmt.Errorf("%s: %s (SQLSTATE %s, native %d, return code %d)", operation, odbcUTF16String(message[:]), odbcUTF16String(state[:]), native, result)
	}
	return fmt.Errorf("%s: ODBC return code %d", operation, result)
}

func odbcUTF16String(value []api.SQLWCHAR) string {
	units := make([]uint16, len(value))
	for index, unit := range value {
		units[index] = uint16(unit)
	}
	return api.UTF16ToString(units)
}

func odbcSuccess(result api.SQLRETURN) bool {
	return result == api.SQLRETURN(api.SQL_SUCCESS) || result == api.SQLRETURN(api.SQL_SUCCESS_WITH_INFO)
}
