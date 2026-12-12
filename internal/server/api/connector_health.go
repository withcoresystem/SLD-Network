package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	connectorpkg "github.com/withcoresystem/sld-network/internal/server/connector"
	"github.com/withcoresystem/sld-network/internal/server/store"
)

const connectorHealthInterval = 5 * time.Minute

// StartConnectorHealth runs periodic read-only health checks for active
// connectors. The first pass starts after one minute so server startup stays
// fast even with many connectors.
func (s *Server) StartConnectorHealth(ctx context.Context) {
	go func() {
		timer := time.NewTimer(time.Minute)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				checked := s.runConnectorHealth(ctx)
				if checked > 0 {
					s.logger.Info("connector health checked", "count", checked)
				}
				timer.Reset(connectorHealthInterval)
			}
		}
	}()
}

func (s *Server) runConnectorHealth(ctx context.Context) int {
	items, err := s.store.ListConnectors(ctx)
	if err != nil {
		s.logger.Warn("connector health list failed", "error", err)
		return 0
	}
	checked := 0
	for _, item := range items {
		if ctx.Err() != nil {
			return checked
		}
		if item.Status != "active" {
			continue
		}
		if _, err := s.checkConnectorHealth(ctx, item.ID); err != nil {
			s.logger.Warn("connector health failed", "connector", item.ID, "error", err)
		}
		checked++
	}
	return checked
}

func (s *Server) checkConnectorHealth(ctx context.Context, id string) (store.Connector, error) {
	before, err := s.store.GetConnector(ctx, id)
	if err != nil {
		return store.Connector{}, err
	}
	finish := func(status, message string) (store.Connector, error) {
		_ = s.store.RecordConnectorHealth(ctx, id, status, message)
		after, getErr := s.store.GetConnector(ctx, id)
		if getErr == nil {
			s.notifyConnectorHealthTransition(ctx, before, after)
		}
		return after, getErr
	}
	cfg, query, err := s.store.ConnectorConfig(ctx, id)
	if err != nil {
		return finish("failed", err.Error())
	}
	if strings.TrimSpace(query) == "" {
		return finish("unknown", "query is empty")
	}
	if err := connectorpkg.Test(ctx, cfg); err != nil {
		return finish("failed", err.Error())
	}
	preview, err := connectorpkg.RunPreview(ctx, cfg, query, 1)
	if err != nil {
		return finish("failed", err.Error())
	}
	drift, err := s.recordConnectorDrift(ctx, id, preview.Fingerprint, "", "")
	if err != nil {
		return finish("failed", err.Error())
	}
	status := "ok"
	if drift {
		status = "drift"
	}
	return finish(status, "")
}

func (s *Server) handleConnectorHealth(w http.ResponseWriter, r *http.Request) {
	item, err := s.checkConnectorHealth(r.Context(), r.PathValue("id"))
	if err != nil {
		writeConnectorError(w, err, "connector.health_failed", "Could not check connector health")
		return
	}
	writeJSON(w, http.StatusOK, item)
}
