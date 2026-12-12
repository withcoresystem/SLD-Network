package api

import (
	"context"
	"database/sql"
	"errors"
	"net/http"

	"github.com/withcoresystem/sld-network/internal/server/store"
)

// templateScope returns the folders a principal may use and whether folder
// restrictions apply. Admin/IT and users without scope rows are unrestricted.
func (s *Server) templateScope(ctx context.Context, p *store.Principal) ([]string, bool, error) {
	if p == nil {
		return nil, false, nil
	}
	return s.store.UserTemplateFolderScope(ctx, p.User.ID)
}

func folderInScope(allowed []string, folderID string) bool {
	if folderID == "" {
		return false
	}
	for _, id := range allowed {
		if id == folderID {
			return true
		}
	}
	return false
}

func (s *Server) canAccessTemplate(ctx context.Context, p *store.Principal, templateID string) (bool, error) {
	allowed, restricted, err := s.templateScope(ctx, p)
	if err != nil || !restricted {
		return err == nil, err
	}
	folderID, err := s.store.TemplateFolderID(ctx, templateID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return folderInScope(allowed, folderID), nil
}

// guardTemplate writes a 404 for templates outside the caller's folder scope.
// Returning 404 avoids leaking the existence of other departments' templates.
func (s *Server) guardTemplate(w http.ResponseWriter, r *http.Request) bool {
	ok, err := s.canAccessTemplate(r.Context(), principal(r), r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "template.access_failed", "Could not check template access")
		return false
	}
	if !ok {
		writeError(w, http.StatusNotFound, "template.not_found", "Template not found")
		return false
	}
	return true
}

// guardTemplateFolder checks that a restricted user may create or move a
// template into the requested folder.
func (s *Server) guardTemplateFolder(w http.ResponseWriter, r *http.Request, folderID string) bool {
	allowed, restricted, err := s.templateScope(r.Context(), principal(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "template.access_failed", "Could not check folder access")
		return false
	}
	if restricted && !folderInScope(allowed, folderID) {
		writeError(w, http.StatusForbidden, "template.folder_forbidden", "You do not have access to that template folder")
		return false
	}
	return true
}

func (s *Server) canAccessPrinter(ctx context.Context, p *store.Principal, printerID string) (bool, error) {
	allowed, restricted, err := s.templateScope(ctx, p)
	if err != nil || !restricted {
		return err == nil, err
	}
	printer, err := s.store.GetPrinter(ctx, printerID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return folderInScope(allowed, printer.FolderID), nil
}

func (s *Server) guardPrinter(w http.ResponseWriter, r *http.Request, printerID string) bool {
	ok, err := s.canAccessPrinter(r.Context(), principal(r), printerID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "printer.access_failed", "Could not check printer access")
		return false
	}
	if !ok {
		writeError(w, http.StatusNotFound, "printer.not_found", "Printer not found")
		return false
	}
	return true
}

func (s *Server) allowedPrinterIDs(ctx context.Context, p *store.Principal) ([]string, bool, error) {
	allowed, restricted, err := s.templateScope(ctx, p)
	if err != nil || !restricted {
		return nil, restricted, err
	}
	printers, err := s.store.ListPrintersScoped(ctx, allowed, true)
	if err != nil {
		return nil, true, err
	}
	ids := make([]string, 0, len(printers))
	for _, printer := range printers {
		ids = append(ids, printer.ID)
	}
	return ids, true, nil
}

func (s *Server) canAccessAgent(ctx context.Context, p *store.Principal, agentID string) (bool, error) {
	allowed, restricted, err := s.templateScope(ctx, p)
	if err != nil || !restricted {
		return err == nil, err
	}
	agent, err := s.store.GetAgent(ctx, agentID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return folderInScope(allowed, agent.FolderID), nil
}

func (s *Server) guardAgent(w http.ResponseWriter, r *http.Request, agentID string) bool {
	ok, err := s.canAccessAgent(r.Context(), principal(r), agentID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "agent.access_failed", "Could not check agent access")
		return false
	}
	if !ok {
		writeError(w, http.StatusNotFound, "agent.not_found", "Agent not found")
		return false
	}
	return true
}

func (s *Server) canAccessAsset(ctx context.Context, p *store.Principal, assetID string) (bool, error) {
	allowed, restricted, err := s.templateScope(ctx, p)
	if err != nil || !restricted {
		return err == nil, err
	}
	return s.store.AssetUsedByFolders(ctx, assetID, allowed)
}

func (s *Server) allowedFolderSet(ctx context.Context, p *store.Principal) (map[string]bool, bool, error) {
	allowed, restricted, err := s.templateScope(ctx, p)
	if err != nil || !restricted {
		return nil, restricted, err
	}
	set := make(map[string]bool, len(allowed))
	for _, id := range allowed {
		set[id] = true
	}
	return set, true, nil
}
