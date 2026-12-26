package migrations

import "go.laravel.com/db"

// All is every migration, in order.
var All = []db.Migration{
	createUsersTable,
	addIsAdminToUsersTable,
}
