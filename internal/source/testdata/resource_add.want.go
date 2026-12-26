package panel

func Configure(cfg *wheelhouse.Config[models.User]) {
	cfg.Resources = []resource.Resource{
		resource.Of[models.PostTag](),
		resource.Of[models.Post]().
			Except("body").
			Only("title"),
		resource.Of[models.User](),
		Posts{},
	}
}
