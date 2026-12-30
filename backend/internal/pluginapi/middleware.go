package pluginapi

import (
	"errors"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"nasnet-panel/internal/auth"
	"nasnet-panel/internal/config"
	"nasnet-panel/internal/db"
	"nasnet-panel/internal/handler/common"

	"github.com/jmoiron/sqlx"
	"github.com/labstack/echo/v4"
	"golang.org/x/time/rate"
)

// Caller is the plugin behind a request, with the database of the router it runs on.
type Caller struct {
	PluginID   string
	PluginName string
	DB         *sqlx.DB
}

const callerKey = "pluginCaller"

// Writes land on the router's flash, so they are held much tighter than reads.
const (
	readInterval  = time.Second
	readBurst     = 20
	writeInterval = 10 * time.Second
	writeBurst    = 20
)

// containerNetwork is the management network of the containers bridge, BRIDGE_NET in
// scripts/install.sh. Every plugin has its first address there.
var containerNetwork = netip.MustParsePrefix("192.168.50.0/24")

var (
	limiters   = map[string]*rate.Limiter{}
	limitersMu sync.Mutex
)

// RequireContainerNetwork turns away callers outside the containers' network. It looks at the
// connection and not at forwarding headers, which a caller can set to anything. A development
// panel runs off the router, where plugins reach it from other addresses.
func RequireContainerNetwork(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if config.IsProduction() && !fromContainerNetwork(c.Request().RemoteAddr) {
			return common.ErrorResponse(c, http.StatusForbidden, "Only plugins on this router can use this endpoint", nil)
		}
		return next(c)
	}
}

func fromContainerNetwork(remoteAddr string) bool {
	addr, err := netip.ParseAddrPort(remoteAddr)
	return err == nil && containerNetwork.Contains(addr.Addr().Unmap())
}

// Require lets a request through when it carries the token of a plugin with the permission and
// comes from that plugin's own address, and puts the plugin in the context for GetCaller. Like the
// containers' network, the address is not checked by a development panel.
func Require(permission string) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			token, err := auth.ExtractBearerToken(c.Request().Header.Get(echo.HeaderAuthorization))
			if err != nil {
				return common.ErrorResponse(c, http.StatusUnauthorized, "Authentication failed", err)
			}

			caller, stored, err := authenticate(c, token)
			if errors.Is(err, errInvalidToken) {
				return common.ErrorResponse(c, http.StatusUnauthorized, "Authentication failed", err)
			}
			if err != nil {
				return common.ErrorResponse(c, http.StatusInternalServerError, "Failed to check the plugin token", err)
			}
			if config.IsProduction() && !fromOneOf(c.Request().RemoteAddr, stored.Addresses) {
				return common.ErrorResponse(c, http.StatusForbidden, "The token belongs to a plugin at another address", nil)
			}
			if !slices.Contains(strings.Split(stored.Permissions, ","), permission) {
				return common.ErrorResponse(c, http.StatusForbidden, "The plugin does not have the permission "+permission, nil)
			}
			if !limiterFor(token, c.Request().Method).Allow() {
				return common.ErrorResponse(c, http.StatusTooManyRequests, "Too many requests, try again later", nil)
			}

			c.Set(callerKey, caller)
			return next(c)
		}
	}
}

func fromOneOf(remoteAddr, addresses string) bool {
	addr, err := netip.ParseAddrPort(remoteAddr)
	return err == nil && slices.Contains(strings.Split(addresses, ","), addr.Addr().Unmap().String())
}

// GetCaller returns the plugin Require let through.
func GetCaller(c echo.Context) (*Caller, bool) {
	caller, ok := c.Get(callerKey).(*Caller)
	return caller, ok && caller != nil
}

func authenticate(c echo.Context, token string) (*Caller, *db.PluginToken, error) {
	router, err := tokenRouter(token)
	if err != nil {
		return nil, nil, err
	}
	registry := common.AppDatabases
	if registry == nil {
		return nil, nil, errors.New("the router database is not available")
	}

	ctx := c.Request().Context()
	conn, err := registry.ForRouterRef(ctx, router)
	if errors.Is(err, db.ErrUnknownRouter) {
		return nil, nil, errInvalidToken
	}
	if err != nil {
		return nil, nil, err
	}

	stored, err := db.PluginTokenByHash(ctx, conn, hashToken(token))
	if errors.Is(err, db.ErrPluginTokenNotFound) {
		return nil, nil, errInvalidToken
	}
	if err != nil {
		return nil, nil, err
	}

	return &Caller{PluginID: stored.PluginID, PluginName: stored.PluginName, DB: conn}, stored, nil
}

// limiterFor returns the limiter of a token that has been checked, so the map only grows with
// the tokens the panel issues.
func limiterFor(token, method string) *rate.Limiter {
	kind, interval, burst := "write ", writeInterval, writeBurst
	if method == http.MethodGet {
		kind, interval, burst = "read ", readInterval, readBurst
	}
	key := kind + hashToken(token)

	limitersMu.Lock()
	defer limitersMu.Unlock()
	limiter, ok := limiters[key]
	if !ok {
		limiter = rate.NewLimiter(rate.Every(interval), burst)
		limiters[key] = limiter
	}
	return limiter
}
