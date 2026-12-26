package wheelhouse

import (
	laravel "go.laravel.com"
	"go.laravel.com/console"
)

func (p *Panel[U]) commands() []laravel.Command {
	return []laravel.Command{&makeUser[U]{panel: p}, &makeResource[U]{panel: p}, &doctorCommand[U]{panel: p}}
}

// fail says why on standard error and ends the command with status 1.
func fail(c *console.Console, message string) error {
	c.Error(message)

	return console.Exit(1)
}
