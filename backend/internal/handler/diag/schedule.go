package diag

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	"nasnet-panel/internal/auth"
	"nasnet-panel/internal/handler/common"
	"nasnet-panel/internal/troubleshoot"
	"nasnet-panel/pkg/routeros"
)

const (
	// The first check waits until a login has loaded the panel.
	firstCheckDelay = 5 * time.Minute
	checkInterval   = time.Hour
	// A problem counts when it is still there after this time, so a short dropout raises no alarm.
	confirmDelay  = 2 * time.Minute
	notifyTimeout = 30 * time.Second
)

// schedule checks routers every hour. It keeps their credentials in memory only, so after a restart the
// checks of a router start again at the next login.
type schedule struct {
	mu      sync.Mutex
	routers map[string]routeros.ConnectionConfig
	first   time.Duration
	every   time.Duration
	// check checks a router once. It fails with a credential error when the router refuses the login.
	check func(config routeros.ConnectionConfig) error
}

var hourlyChecks = &schedule{
	routers: map[string]routeros.ConnectionConfig{}, first: firstCheckDelay, every: checkInterval, check: scheduledCheck,
}

// WatchRouter starts the hourly checks of the router, or gives the running ones the new credentials.
func WatchRouter(creds *auth.Credentials) {
	hourlyChecks.watch(routeros.ConnectionConfig{
		Address: creds.RouterOSHost, Username: creds.Username, Password: creds.Password,
	})
}

func (s *schedule) watch(config routeros.ConnectionConfig) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, running := s.routers[config.Address]
	s.routers[config.Address] = config
	if !running {
		go s.run(config.Address)
	}
}

func (s *schedule) run(address string) {
	for delay := s.first; ; delay = s.every {
		time.Sleep(delay)
		s.mu.Lock()
		config := s.routers[address]
		s.mu.Unlock()

		err := s.check(config)
		if err == nil {
			continue
		}
		log.Printf("Failed to run the scheduled check of router %s: %v", address, err)
		if common.IsCredentialError(err) && s.forget(config) {
			return
		}
	}
}

// forget stops the checks of a router that refused the credentials, unless a login replaced them meanwhile.
func (s *schedule) forget(refused routeros.ConnectionConfig) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.routers[refused.Address] != refused {
		return false
	}
	delete(s.routers, refused.Address)
	return true
}

// scheduledCheck checks the router, and once more when it found something, and tells about the problems that
// were there both times. It never fixes anything.
func scheduledCheck(config routeros.ConnectionConfig) error {
	client, err := routeros.GetOrCreateClient(config)
	if err != nil {
		return err
	}
	report, err := runChecks(context.Background(), client)
	if errors.Is(err, errBusy) {
		return nil
	}
	if err != nil {
		return err
	}

	var news []troubleshoot.Finding
	if len(report.Findings) > 0 {
		time.Sleep(confirmDelay)
		again, err := runChecks(context.Background(), client)
		if errors.Is(err, errBusy) {
			return nil
		}
		if err != nil {
			return err
		}
		news = again.Confirmed(report)
		report = again
	}

	ctx, cancel := context.WithTimeout(context.Background(), notifyTimeout)
	defer cancel()
	notifyProblems(ctx, client, report, news)
	return nil
}
