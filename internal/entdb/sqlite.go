// Package entdb 提供 Ent 客户端与数据库驱动的装配。
package entdb

import (
	"database/sql"

	"shadmin/ent"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	_ "modernc.org/sqlite"
)

// OpenSQLiteDB 打开纯 Go 实现的 SQLite 连接，DSN 可携带 modernc.org/sqlite 的查询参数。
func OpenSQLiteDB(dsn string) (*sql.DB, error) {
	return sql.Open("sqlite", dsn)
}

// OpenSQLiteClient 以 SQLite 方言创建 Ent 客户端。
func OpenSQLiteClient(dsn string) (*ent.Client, error) {
	db, err := OpenSQLiteDB(dsn)
	if err != nil {
		return nil, err
	}
	return ent.NewClient(ent.Driver(entsql.OpenDB(dialect.SQLite, db))), nil
}
