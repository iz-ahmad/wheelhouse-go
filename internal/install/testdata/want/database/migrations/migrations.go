// Package migrations holds the application's database migrations.
package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "2026_01_02_030405_add_is_admin_to_users_table", Run: addIsAdminToUsersTable},
}
