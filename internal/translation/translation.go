package translation

import (
	"embed"

	"github.com/open-cmi/gobase/essential/i18n"
)

//go:embed locales/*.json
var localesFS embed.FS

func init() {
	i18n.MustRegisterFS(localesFS, -100)
}
