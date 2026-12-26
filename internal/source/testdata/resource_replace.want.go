package panel

func Configure(cfg *wheelhouse.Config[models.User]) {
	cfg.Resources = []resource.Resource{
		resource.Of[models.PostTag](),
		Posts{},
		resource.Of[models.User](),
	}
}
