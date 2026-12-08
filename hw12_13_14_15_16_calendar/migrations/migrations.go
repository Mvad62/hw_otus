// Package migrations встраивает SQL-файлы миграций, чтобы их можно было
// применять и через goose CLI (`make migrate`), и программно на старте сервиса.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
