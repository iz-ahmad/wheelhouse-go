// Package bootstrap configures the application.
package bootstrap

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/db/sqlite"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"

	"app/models"
	"app/panel"
	"app/routes"
)
