package bootstrap

import laravel "go.laravel.com"

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{
			mail.New(), // sends the receipts
			wheelhouse.New(panel.Configure),
		},
	}
}
