package api

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/withcoresystem/sld-network/internal/server/store"
)

type createTemplateFolderRequest struct {
	Name      string `json:"name"`
	ParentID  string `json:"parentId"`
	SiteID    string `json:"siteId"`
	SortOrder int    `json:"sortOrder"`
}

type updateTemplateFolderRequest struct {
	Name      string `json:"name"`
	SortOrder int    `json:"sortOrder"`
}

func (s *Server) handleListTemplateFolders(w http.ResponseWriter, r *http.Request) {
	out, err := s.store.ListTemplateFolders(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "template.folder_list_failed", "Could not list folders")
		return
	}
	set, restricted, err := s.allowedFolderSet(r.Context(), principal(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "template.access_failed", "Could not check folder access")
		return
	}
	if restricted {
		filtered := make([]store.TemplateFolder, 0, len(out))
		for _, folder := range out {
			if set[folder.ID] {
				filtered = append(filtered, folder)
			}
		}
		out = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (s *Server) handleCreateTemplateFolder(w http.ResponseWriter, r *http.Request) {
	var req createTemplateFolderRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	p := principal(r)
	if !s.guardTemplateFolder(w, r, req.ParentID) {
		return
	}
	f, err := s.store.CreateTemplateFolder(r.Context(), req.Name, req.ParentID, req.SiteID, p.User.ID, clientIP(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, "template.folder_create_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, f)
}

func (s *Server) handleUpdateTemplateFolder(w http.ResponseWriter, r *http.Request) {
	if !s.guardTemplateFolder(w, r, r.PathValue("id")) {
		return
	}
	var req updateTemplateFolderRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	p := principal(r)
	f, err := s.store.UpdateTemplateFolder(r.Context(), r.PathValue("id"), req.Name, req.SortOrder, p.User.ID, clientIP(r))
	if err != nil {
		writeTemplateError(w, err, "template.folder_update_failed", "Could not update folder")
		return
	}
	writeJSON(w, http.StatusOK, f)
}

func (s *Server) handleDeleteTemplateFolder(w http.ResponseWriter, r *http.Request) {
	if !s.guardTemplateFolder(w, r, r.PathValue("id")) {
		return
	}
	p := principal(r)
	err := s.store.DeleteTemplateFolder(r.Context(), r.PathValue("id"), p.User.ID, clientIP(r))
	if err != nil {
		writeTemplateError(w, err, "template.folder_delete_failed", "Could not delete folder")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListTemplateTags(w http.ResponseWriter, r *http.Request) {
	out, err := s.store.ListTemplateTags(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "template.tag_list_failed", "Could not list tags")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

type templateTagRequest struct {
	Name string `json:"name"`
}

func (s *Server) handleCreateTemplateTag(w http.ResponseWriter, r *http.Request) {
	var req templateTagRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	p := principal(r)
	tag, err := s.store.CreateTemplateTag(r.Context(), req.Name, p.User.ID, clientIP(r))
	if err != nil {
		writeTemplateError(w, err, "template.tag_create_failed", "Could not create tag")
		return
	}
	writeJSON(w, http.StatusCreated, tag)
}

func (s *Server) handleUpdateTemplateTag(w http.ResponseWriter, r *http.Request) {
	var req templateTagRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	p := principal(r)
	tag, err := s.store.UpdateTemplateTag(r.Context(), r.PathValue("id"), req.Name, p.User.ID, clientIP(r))
	if err != nil {
		writeTemplateError(w, err, "template.tag_update_failed", "Could not update tag")
		return
	}
	writeJSON(w, http.StatusOK, tag)
}

func (s *Server) handleDeleteTemplateTag(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	if err := s.store.DeleteTemplateTag(r.Context(), r.PathValue("id"), p.User.ID, clientIP(r)); err != nil {
		writeTemplateError(w, err, "template.tag_delete_failed", "Could not delete tag")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListTemplates(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	favorite, _ := strconv.ParseBool(q.Get("favorite"))
	p := principal(r)
	allowed, restricted, err := s.templateScope(r.Context(), p)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "template.access_failed", "Could not check template access")
		return
	}
	out, err := s.store.ListTemplates(r.Context(), store.TemplateFilter{
		UserID: p.User.ID, Query: q.Get("q"), FolderID: q.Get("folder"),
		Tag: q.Get("tag"), Status: q.Get("status"), Favorite: favorite,
		Limit: limit, Offset: offset,
		Restricted: restricted, AllowedFolderIDs: allowed,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "template.list_failed", "Could not list templates")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (s *Server) handleRecentTemplates(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	p := principal(r)
	out, err := s.store.ListRecentTemplates(r.Context(), p.User.ID, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "template.recent_failed", "Could not list recent templates")
		return
	}
	set, restricted, err := s.allowedFolderSet(r.Context(), p)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "template.access_failed", "Could not check template access")
		return
	}
	if restricted {
		filtered := make([]store.TemplateSummary, 0, len(out))
		for _, tpl := range out {
			if set[tpl.FolderID] {
				filtered = append(filtered, tpl)
			}
		}
		out = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

type createTemplateRequest struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	FolderID    string          `json:"folderId"`
	SiteID      string          `json:"siteId"`
	Tags        []string        `json:"tags"`
	Content     json.RawMessage `json:"content"`
}

func (s *Server) handleCreateTemplate(w http.ResponseWriter, r *http.Request) {
	var req createTemplateRequest
	if err := decodeJSON(w, r, &req, 4<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	p := principal(r)
	if !s.guardTemplateFolder(w, r, req.FolderID) {
		return
	}
	t, err := s.store.CreateTemplate(r.Context(), req.Name, req.Description, req.FolderID,
		req.SiteID, req.Tags, req.Content, p.User.ID, clientIP(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, "template.create_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

func (s *Server) handleGetTemplate(w http.ResponseWriter, r *http.Request) {
	if !s.guardTemplate(w, r) {
		return
	}
	p := principal(r)
	id := r.PathValue("id")
	t, err := s.store.GetTemplate(r.Context(), id, p.User.ID)
	if err != nil {
		writeTemplateError(w, err, "template.read_failed", "Could not read template")
		return
	}
	_ = s.store.RecordRecent(r.Context(), p.User.ID, id)
	writeJSON(w, http.StatusOK, t)
}

type updateTemplateRequest struct {
	Name        *string   `json:"name"`
	Description *string   `json:"description"`
	FolderID    *string   `json:"folderId"`
	SiteID      *string   `json:"siteId"`
	Tags        *[]string `json:"tags"`
}

func (s *Server) handleUpdateTemplate(w http.ResponseWriter, r *http.Request) {
	var req updateTemplateRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	if !s.guardTemplate(w, r) {
		return
	}
	if req.FolderID != nil && !s.guardTemplateFolder(w, r, *req.FolderID) {
		return
	}
	p := principal(r)
	t, err := s.store.UpdateTemplateMetadata(r.Context(), r.PathValue("id"), store.UpdateTemplateInput{
		Name: req.Name, Description: req.Description, FolderID: req.FolderID,
		SiteID: req.SiteID, Tags: req.Tags,
	}, p.User.ID, clientIP(r))
	if err != nil {
		writeTemplateError(w, err, "template.update_failed", "Could not update template")
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) handleArchiveTemplate(w http.ResponseWriter, r *http.Request) {
	if !s.guardTemplate(w, r) {
		return
	}
	p := principal(r)
	if err := s.store.ArchiveTemplate(r.Context(), r.PathValue("id"), p.User.ID, clientIP(r)); err != nil {
		writeTemplateError(w, err, "template.archive_failed", "Could not archive template")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type folderAccessRequest struct {
	UserIDs []string `json:"userIds"`
}

func (s *Server) handleGetTemplateFolderAccess(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.store.GetTemplateFolder(r.Context(), id); err != nil {
		writeTemplateError(w, err, "template.folder_not_found", "Folder not found")
		return
	}
	ids, err := s.store.TemplateFolderAccess(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "template.folder_access_failed", "Could not read folder access")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"userIds": ids})
}

func (s *Server) handleSetTemplateFolderAccess(w http.ResponseWriter, r *http.Request) {
	var req folderAccessRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	p := principal(r)
	if err := s.store.SetTemplateFolderAccess(r.Context(), r.PathValue("id"), req.UserIDs, p.User.ID, clientIP(r)); err != nil {
		writeError(w, http.StatusBadRequest, "template.folder_access_save_failed", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleDeleteTemplate(w http.ResponseWriter, r *http.Request) {
	if !s.guardTemplate(w, r) {
		return
	}
	p := principal(r)
	if err := s.store.DeleteTemplate(r.Context(), r.PathValue("id"), p.User.ID, clientIP(r)); err != nil {
		writeTemplateError(w, err, "template.delete_failed", "Could not delete template")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListTemplateVersions(w http.ResponseWriter, r *http.Request) {
	if !s.guardTemplate(w, r) {
		return
	}
	out, err := s.store.ListTemplateVersions(r.Context(), r.PathValue("id"))
	if err != nil {
		writeTemplateError(w, err, "template.versions_failed", "Could not list versions")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (s *Server) handleGetTemplateVersion(w http.ResponseWriter, r *http.Request) {
	if !s.guardTemplate(w, r) {
		return
	}
	version, err := strconv.Atoi(r.PathValue("version"))
	if err != nil || version < 1 {
		writeError(w, http.StatusBadRequest, "template.version_invalid", "Invalid version")
		return
	}
	v, err := s.store.GetTemplateVersion(r.Context(), r.PathValue("id"), version)
	if err != nil {
		writeTemplateError(w, err, "template.version_failed", "Could not read version")
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleGetDraft(w http.ResponseWriter, r *http.Request) {
	if !s.guardTemplate(w, r) {
		return
	}
	d, err := s.store.GetDraft(r.Context(), r.PathValue("id"))
	if err != nil {
		writeTemplateError(w, err, "template.draft_failed", "Could not read draft")
		return
	}
	writeJSON(w, http.StatusOK, d)
}

type saveDraftRequest struct {
	Content     json.RawMessage `json:"content"`
	BaseVersion int             `json:"baseVersion"`
	Revision    int             `json:"revision"`
}

func (s *Server) handleSaveDraft(w http.ResponseWriter, r *http.Request) {
	var req saveDraftRequest
	if err := decodeJSON(w, r, &req, 8<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	if !s.guardTemplate(w, r) {
		return
	}
	p := principal(r)
	d, err := s.store.SaveDraft(r.Context(), r.PathValue("id"), req.Content,
		req.BaseVersion, req.Revision, p.User.ID)
	if err != nil {
		writeTemplateError(w, err, "template.draft_save_failed", "Could not save draft")
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) handleDeleteDraft(w http.ResponseWriter, r *http.Request) {
	if !s.guardTemplate(w, r) {
		return
	}
	if err := s.store.DeleteDraft(r.Context(), r.PathValue("id")); err != nil {
		writeError(w, http.StatusInternalServerError, "template.draft_delete_failed", "Could not delete draft")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type publishDraftRequest struct {
	Changelog string `json:"changelog"`
}

func (s *Server) handlePublishDraft(w http.ResponseWriter, r *http.Request) {
	var req publishDraftRequest
	if r.ContentLength > 0 {
		if err := decodeJSON(w, r, &req, 1<<20); err != nil {
			writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
			return
		}
	}
	if !s.guardTemplate(w, r) {
		return
	}
	p := principal(r)
	v, err := s.store.PublishDraft(r.Context(), r.PathValue("id"), req.Changelog, p.User.ID, clientIP(r))
	if err != nil {
		writeTemplateError(w, err, "template.publish_failed", "Could not publish template")
		return
	}
	s.generateCanonicalThumbnail(r.Context(), v.TemplateID, v.Content, p.User.ID)
	writeJSON(w, http.StatusCreated, v)
}

func (s *Server) handleFavoriteTemplate(w http.ResponseWriter, r *http.Request) {
	if !s.guardTemplate(w, r) {
		return
	}
	p := principal(r)
	if err := s.store.SetFavorite(r.Context(), p.User.ID, r.PathValue("id"), true); err != nil {
		writeError(w, http.StatusInternalServerError, "template.favorite_failed", "Could not set favorite")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleUnfavoriteTemplate(w http.ResponseWriter, r *http.Request) {
	if !s.guardTemplate(w, r) {
		return
	}
	p := principal(r)
	if err := s.store.SetFavorite(r.Context(), p.User.ID, r.PathValue("id"), false); err != nil {
		writeError(w, http.StatusInternalServerError, "template.favorite_failed", "Could not remove favorite")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeTemplateError(w http.ResponseWriter, err error, code, message string) {
	switch {
	case errors.Is(err, sql.ErrNoRows):
		writeError(w, http.StatusNotFound, "template.not_found", "Template or folder not found")
	case errors.Is(err, store.ErrRevisionConflict):
		writeError(w, http.StatusConflict, "template.revision_conflict", "Draft was changed by another session")
	case errors.Is(err, store.ErrFolderNotEmpty):
		writeError(w, http.StatusConflict, "template.folder_not_empty", "Folder still contains templates or subfolders")
	case errors.Is(err, store.ErrTemplateInUse):
		writeError(w, http.StatusConflict, "template.in_use", "Template has print history and must be archived instead of deleted")
	default:
		if strings.TrimSpace(err.Error()) != "" {
			message = err.Error()
		}
		writeError(w, http.StatusBadRequest, code, message)
	}
}

func slugFilename(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case b.Len() > 0 && !dash:
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func (s *Server) handleExportTemplate(w http.ResponseWriter, r *http.Request) {
	if !s.guardTemplate(w, r) {
		return
	}
	id := r.PathValue("id")
	draft := r.URL.Query().Get("draft") == "1"
	version := 0
	if !draft {
		if value := r.URL.Query().Get("version"); value != "" {
			parsed, err := strconv.Atoi(value)
			if err != nil || parsed < 1 {
				writeError(w, http.StatusBadRequest, "template.version_invalid", "Invalid version")
				return
			}
			version = parsed
		}
	}
	tpl, err := s.store.GetTemplate(r.Context(), id, "")
	if err != nil {
		writeTemplateError(w, err, "template.not_found", "Template not found")
		return
	}
	raw, resolved, err := s.loadTemplateContent(r.Context(), id, version, draft)
	if err != nil {
		writeTemplateContentError(w, err)
		return
	}
	var out bytes.Buffer
	if err := json.Indent(&out, raw, "", "  "); err != nil {
		out.Write(raw)
	}
	out.WriteByte('\n')
	slug := slugFilename(tpl.Name)
	if slug == "" {
		slug = id
	}
	suffix := "-draft"
	if resolved > 0 {
		suffix = fmt.Sprintf("-v%d", resolved)
	}
	filename := slug + suffix + ".sld"
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(out.Bytes())
}

func (s *Server) handleRestoreTemplateVersion(w http.ResponseWriter, r *http.Request) {
	version, err := strconv.Atoi(r.PathValue("version"))
	if err != nil || version < 1 {
		writeError(w, http.StatusBadRequest, "template.version_invalid", "Invalid version")
		return
	}
	if !s.guardTemplate(w, r) {
		return
	}
	p := principal(r)
	draft, err := s.store.RestoreVersion(r.Context(), r.PathValue("id"), version, p.User.ID, clientIP(r))
	if err != nil {
		writeTemplateError(w, err, "template.version_restore_failed", "Could not restore version")
		return
	}
	writeJSON(w, http.StatusOK, draft)
}
