package records

import (
	"context"
	"fmt"

	"go.laravel.com/db"
)

// Indexing is how a database uses the indexes a list needs.
type Indexing struct {
	// Behind: an index that leads with deleted_at serves a sort by the column
	// after it. PostgreSQL filters on deleted_at before it looks further.
	Behind bool
	// Empties: a plain index serves a sort by a column that can be empty. A
	// list puts those values where PostgreSQL's plain index doesn't.
	Empties bool
	// Trash: an index on deleted_at alone helps the trash and does no harm.
	// SQLite picks it over the sort's and then sorts the whole table.
	Trash bool
}

// IndexingOn is how that database uses them.
func IndexingOn(dialect db.Dialect) Indexing {
	return Indexing{
		Behind:  dialect != db.Postgres,
		Empties: dialect != db.Postgres,
		Trash:   dialect == db.Postgres || dialect == db.MySQL,
	}
}

// IndexingOf is how the database in ctx uses them.
func IndexingOf(ctx context.Context) Indexing {
	return IndexingOn(db.From(ctx).Dialect())
}

// The B-tree indexes over every row of a table, a column a row. The column is
// null for an expression or a prefix.
const (
	sqliteIndexes = `select l.name as index_name, x.name as column_name
from pragma_index_list(?) l, pragma_index_xinfo(l.name) x
where l.partial = 0 and x.key = 1
order by l.name, x.seqno`

	postgresIndexes = `select i.relname as index_name, a.attname as column_name
from pg_index x
join pg_class t on t.oid = x.indrelid
join pg_namespace n on n.oid = t.relnamespace
join pg_class i on i.oid = x.indexrelid
join pg_am m on m.oid = i.relam
cross join lateral unnest(x.indkey::int2[]) with ordinality as k(attnum, position)
left join pg_attribute a on a.attrelid = t.oid and a.attnum = k.attnum
where t.relname = ? and n.nspname = current_schema() and m.amname = 'btree'
	and x.indisvalid and x.indpred is null and k.position <= x.indnkeyatts
order by i.relname, k.position`

	mysqlIndexes = `select index_name as index_name, case when sub_part is null then column_name end as column_name
from information_schema.statistics
where table_schema = database() and table_name = ? and index_type = 'BTREE' and is_visible = 'YES'
order by index_name, seq_in_index`

	mariadbIndexes = `select index_name as index_name, case when sub_part is null then column_name end as column_name
from information_schema.statistics
where table_schema = database() and table_name = ? and index_type = 'BTREE'
order by index_name, seq_in_index`
)

type indexPart struct {
	Index  string  `db:"index_name"`
	Column *string `db:"column_name"`
}

// IndexedColumns are the columns a list can use of each index of a table, in
// order. They end where the index holds an expression or a prefix, and an index
// of some rows, or of another kind, is left out.
func IndexedColumns(ctx context.Context, table string) ([][]string, error) {
	query := mysqlIndexes
	switch db.From(ctx).Dialect() {
	case db.SQLite:
		query = sqliteIndexes
	case db.Postgres:
		query = postgresIndexes
	case db.MariaDB:
		query = mariadbIndexes
	}
	parts, err := db.Select[indexPart](ctx, query, table)
	if err != nil {
		return nil, fmt.Errorf("wheelhouse: reading the indexes of %s: %w", table, err)
	}
	var out [][]string
	last, ended := "", false
	for _, part := range parts {
		if part.Index != last {
			out, last, ended = append(out, []string{}), part.Index, false
		}
		if ended = ended || part.Column == nil; !ended {
			out[len(out)-1] = append(out[len(out)-1], *part.Column)
		}
	}

	return out, nil
}

// MoreRows reports whether the table has more than n rows, reading no more. It
// tells a size, never a row, so no scope applies.
func MoreRows(ctx context.Context, table string, n int) (bool, error) {
	rows, err := db.Table(table).Limit(n + 1).Count(ctx)
	if err != nil {
		return false, fmt.Errorf("wheelhouse: counting %s: %w", table, err)
	}

	return rows > n, nil
}
