package middleware

import (
	"log"
	"net/http"
	"time"

	"nasnet-panel/internal/auth"
	ctxpkg "nasnet-panel/internal/context"
	"nasnet-panel/internal/graph"
	"nasnet-panel/pkg/routeros"

	"github.com/labstack/echo/v4"
)

func RouterOSAuth(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		authHeader := c.Request().Header.Get("Authorization")

		token, err := auth.ExtractBearerToken(authHeader)
		if err != nil {
			return unauthorized(c, err)
		}

		credentials, err := auth.CredentialsFromToken(token)
		if err != nil {
			return unauthorized(c, err)
		}

		ctxpkg.SetCredentials(c, credentials)

		startTrafficMonitoring(credentials)

		return next(c)
	}
}

// RouterOSAuthOrBasic accepts the legacy Basic credentials of panel versions that predate the
// token login, and falls back to RouterOSAuth for everything else.
func RouterOSAuthOrBasic(next echo.HandlerFunc) echo.HandlerFunc {
	bearer := RouterOSAuth(next)
	return func(c echo.Context) error {
		authHeader := c.Request().Header.Get("Authorization")
		if !auth.IsBasicAuth(authHeader) {
			return bearer(c)
		}

		credentials, err := auth.ExtractBasicAuth(authHeader)
		if err != nil {
			return unauthorized(c, err)
		}
		credentials.RouterOSHost, err = auth.ExtractRouterOSHost(c.Request().Header.Get(auth.RouterOSHostHeader))
		if err != nil {
			return unauthorized(c, err)
		}

		if _, err := routeros.GetOrCreateClient(routeros.ConnectionConfig{
			Address: credentials.RouterOSHost, Username: credentials.Username, Password: credentials.Password,
		}); err != nil {
			return unauthorized(c, err)
		}

		ctxpkg.SetCredentials(c, credentials)
		startTrafficMonitoring(credentials)

		return next(c)
	}
}

func startTrafficMonitoring(credentials *auth.Credentials) {
	go func() {
		routerCreds := graph.RouterCredentials{
			IP:       credentials.RouterOSHost,
			Username: credentials.Username,
			Password: credentials.Password,
			Port:     8728,
		}

		err := graph.StartMonitoring(routerCreds, 10*time.Second, 30)
		if err != nil {
			log.Printf("Failed to start monitoring for router %s: %v", credentials.RouterOSHost, err)
		}
	}()
}

func unauthorized(c echo.Context, err error) error {
	return c.JSON(http.StatusUnauthorized, map[string]interface{}{
		"status":  http.StatusUnauthorized,
		"message": "Authentication failed",
		"error":   err.Error(),
	})
}
