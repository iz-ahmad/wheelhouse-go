// Command app is the sample application the panel's browser tests run.
//
//	cp .env.example .env && go run . key:generate
//	go run . migrate --seed && go run . serve
//
// Then sign in at http://127.0.0.1:8000/admin as admin@example.com with the
// password "password".
package main

import (
	laravel "go.laravel.com"

	"app/bootstrap"
)

func main() {
	laravel.Run(bootstrap.Options())
}
