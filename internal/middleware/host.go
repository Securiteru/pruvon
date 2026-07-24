package middleware

import (
	"strings"
	"time"

	"github.com/pruvon/pruvon/internal/hosts"

	"github.com/gofiber/fiber/v2"
)

// HostMiddleware resolves the selected Dokku host for each request and
// stores host + runner in Fiber Locals.
//
// Resolution order: query `host` > header X-Pruvon-Host > cookie pruvon_host > registry default.
// When the query param is set, the cookie is updated so subsequent requests stick.
func HostMiddleware(reg *hosts.Registry) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if reg == nil {
			return c.Next()
		}

		id := strings.TrimSpace(c.Query(hosts.QueryParam))
		fromQuery := id != ""
		if id == "" {
			id = strings.TrimSpace(c.Get(hosts.HeaderName))
		}
		if id == "" {
			id = strings.TrimSpace(c.Cookies(hosts.CookieName))
		}

		h := reg.Resolve(id)
		runner := reg.Runner(h.ID)
		hosts.WithHostLocals(c, h, runner)

		if fromQuery {
			c.Cookie(&fiber.Cookie{
				Name:     hosts.CookieName,
				Value:    h.ID,
				Path:     "/",
				HTTPOnly: true,
				SameSite: "Lax",
				Expires:  time.Now().Add(365 * 24 * time.Hour),
			})
		}

		return c.Next()
	}
}
