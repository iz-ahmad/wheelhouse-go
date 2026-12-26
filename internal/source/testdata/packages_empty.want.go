package bootstrap

import laravel "go.laravel.com"

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{wheelhouse.New(panel.Configure)},
	}
}
