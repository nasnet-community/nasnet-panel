package diag

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"strings"

	"nasnet-panel/internal/db"
	"nasnet-panel/internal/handler/common"
	"nasnet-panel/internal/pluginapi"
	"nasnet-panel/internal/troubleshoot"
	"nasnet-panel/pkg/routeros"

	"github.com/jmoiron/sqlx"
)

// problemPrefix starts the code and key of a notification about a finding. The frontend knows them by it.
const problemPrefix = "check."

// notifyProblems resolves the notifications of the problems the report shows are gone, and adds one for each
// finding in news. A problem that is still open keeps its notification.
func notifyProblems(ctx context.Context, client *routeros.Client, report *troubleshoot.Report, news []troubleshoot.Finding) {
	common.PersistInRouterDB(ctx, log.Printf, client, "save the problems of the router",
		func(ctx context.Context, conn *sqlx.DB) error {
			return errors.Join(resolveGone(ctx, conn, report), addProblems(ctx, conn, news))
		})
}

func resolveGone(ctx context.Context, conn *sqlx.DB, report *troubleshoot.Report) error {
	notifications, err := db.ListNotifications(ctx, conn)
	if err != nil {
		return err
	}
	var errs []error
	for i := range notifications {
		n := &notifications[i]
		code, isProblem := strings.CutPrefix(n.Code, problemPrefix)
		if !isProblem || n.Source != pluginapi.PanelSource || n.ResolvedAt != nil {
			continue
		}
		var params map[string]string
		if err := json.Unmarshal([]byte(n.Params), &params); err != nil {
			errs = append(errs, err)
			continue
		}
		if report.Gone(code, params["link"], params["check"]) {
			_, err := db.ResolveNotification(ctx, conn, n.Source, n.Key)
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func addProblems(ctx context.Context, conn *sqlx.DB, findings []troubleshoot.Finding) error {
	var errs []error
	for i := range findings {
		finding := &findings[i]
		// A router that was never set up is not a problem that came up.
		if finding.Code == troubleshoot.CodeNotConfigured {
			continue
		}
		params, err := json.Marshal(map[string]string{
			"link": finding.Link, "check": finding.Check, "items": strings.Join(finding.Items, ", "),
		})
		if err != nil {
			errs = append(errs, err)
			continue
		}
		title, message := finding.Text()
		_, err = db.AddNotification(ctx, conn, &db.Notification{
			Source: pluginapi.PanelSource, Key: problemPrefix + finding.Code + "." + finding.Link, Severity: finding.Severity,
			Title: title, Message: message, Code: problemPrefix + finding.Code, Params: string(params),
		})
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}
