// Command app is the sample application the panel's browser tests run.
//
//	cp .env.example .env && go run . key:generate
//	go run . migrate --seed && go run . serve
//
// Sign in during development with POST /dev/login/admin@example.com.
package main

import (
	laravel "go.laravel.com"

	"app/bootstrap"
)

func main() {
	laravel.Run(bootstrap.Options())
}
