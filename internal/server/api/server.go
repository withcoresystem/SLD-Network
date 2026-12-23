package api

import (
	"io/fs"
	"log/slog"
	"net/http"
	"path/filepath"

	"github.com/withcoresystem/sld-network/internal/render"
	"github.com/withcoresystem/sld-network/internal/server/config"
	"github.com/withcoresystem/sld-network/internal/server/store"
	"github.com/withcoresystem/sld-network/internal/version"
	"github.com/withcoresystem/sld-network/web"
)

const Version = version.Version

type Server struct {
	store      *store.Store
	cfg        config.Config
	logger     *slog.Logger
	mux        *http.ServeMux
	webFS      fs.FS
	jobWake    chan struct{}
	notifyWake chan struct{}
}

func New(st *store.Store, cfg config.Config, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	render.RegisterFontDir(filepath.Join(cfg.DataDir, "fonts"))
	s := &Server{store: st, cfg: cfg, logger: logger, mux: http.NewServeMux(), webFS: web.FS(), jobWake: make(chan struct{}, 1)}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.withRequestID(s.withRecovery(s.withSecurity(s.withLogging(s.mux))))
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.handleHealth)
	s.mux.HandleFunc("GET /readyz", s.handleReady)
	s.mux.HandleFunc("GET /api/v1/version", s.handleVersion)

	s.mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	s.mux.Handle("POST /api/v1/client-logs", s.requireAuth(http.HandlerFunc(s.handleClientLog)))
	s.mux.Handle("POST /api/v1/auth/logout", s.requireAuth(http.HandlerFunc(s.handleLogout)))
	s.mux.Handle("GET /api/v1/auth/me", s.requireAuth(http.HandlerFunc(s.handleMe)))
	s.mux.Handle("POST /api/v1/auth/refresh", s.requireAuth(http.HandlerFunc(s.handleRefreshSession)))

	s.mux.Handle("GET /api/v1/users", s.requirePermission("user.read", http.HandlerFunc(s.handleListUsers)))
	s.mux.Handle("POST /api/v1/users", s.requirePermission("user.manage", http.HandlerFunc(s.handleCreateUser)))
	s.mux.Handle("PATCH /api/v1/users/{id}", s.requirePermission("user.manage", http.HandlerFunc(s.handleUpdateUser)))
	s.mux.Handle("DELETE /api/v1/users/{id}", s.requirePermission("user.manage", http.HandlerFunc(s.handleDeleteUser)))
	s.mux.Handle("POST /api/v1/users/{id}/password", s.requirePermission("user.manage", http.HandlerFunc(s.handleSetUserPassword)))
	s.mux.Handle("GET /api/v1/roles", s.requirePermission("user.read", http.HandlerFunc(s.handleListRoles)))
	s.mux.Handle("GET /api/v1/permissions", s.requirePermission("user.read", http.HandlerFunc(s.handleListPermissions)))

	s.mux.Handle("GET /api/v1/template-folders", s.requirePermission("template.read", http.HandlerFunc(s.handleListTemplateFolders)))
	s.mux.Handle("POST /api/v1/template-folders", s.requirePermission("template.write", http.HandlerFunc(s.handleCreateTemplateFolder)))
	s.mux.Handle("PATCH /api/v1/template-folders/{id}", s.requirePermission("template.write", http.HandlerFunc(s.handleUpdateTemplateFolder)))
	s.mux.Handle("DELETE /api/v1/template-folders/{id}", s.requirePermission("template.write", http.HandlerFunc(s.handleDeleteTemplateFolder)))
	s.mux.Handle("GET /api/v1/template-folders/{id}/access", s.requirePermission("user.manage", http.HandlerFunc(s.handleGetTemplateFolderAccess)))
	s.mux.Handle("PUT /api/v1/template-folders/{id}/access", s.requirePermission("user.manage", http.HandlerFunc(s.handleSetTemplateFolderAccess)))
	s.mux.Handle("GET /api/v1/template-tags", s.requirePermission("template.read", http.HandlerFunc(s.handleListTemplateTags)))
	s.mux.Handle("POST /api/v1/template-tags", s.requirePermission("template.write", http.HandlerFunc(s.handleCreateTemplateTag)))
	s.mux.Handle("PATCH /api/v1/template-tags/{id}", s.requirePermission("template.write", http.HandlerFunc(s.handleUpdateTemplateTag)))
	s.mux.Handle("DELETE /api/v1/template-tags/{id}", s.requirePermission("template.write", http.HandlerFunc(s.handleDeleteTemplateTag)))

	s.mux.Handle("GET /api/v1/fonts", s.requirePermission("template.read", http.HandlerFunc(s.handleListFonts)))
	s.mux.Handle("POST /api/v1/fonts", s.requirePermission("template.write", http.HandlerFunc(s.handleUploadFont)))
	s.mux.Handle("GET /api/v1/fonts/file/{name}", s.requirePermission("template.read", http.HandlerFunc(s.handleGetFontFile)))
	s.mux.Handle("DELETE /api/v1/fonts/{name}", s.requirePermission("template.write", http.HandlerFunc(s.handleDeleteFont)))
	s.mux.Handle("GET /api/v1/templates", s.requirePermission("template.read", http.HandlerFunc(s.handleListTemplates)))
	s.mux.Handle("POST /api/v1/templates", s.requirePermission("template.write", http.HandlerFunc(s.handleCreateTemplate)))
	s.mux.Handle("POST /api/v1/templates/import-printer-code", s.requirePermission("template.import", http.HandlerFunc(s.handleImportPrinterCode)))
	s.mux.Handle("GET /api/v1/templates/recent", s.requirePermission("template.read", http.HandlerFunc(s.handleRecentTemplates)))
	s.mux.Handle("GET /api/v1/templates/{id}", s.requirePermission("template.read", http.HandlerFunc(s.handleGetTemplate)))
	s.mux.Handle("PATCH /api/v1/templates/{id}", s.requirePermission("template.write", http.HandlerFunc(s.handleUpdateTemplate)))
	s.mux.Handle("POST /api/v1/templates/{id}/archive", s.requirePermission("template.publish", http.HandlerFunc(s.handleArchiveTemplate)))
	s.mux.Handle("DELETE /api/v1/templates/{id}", s.requirePermission("template.delete", http.HandlerFunc(s.handleDeleteTemplate)))
	s.mux.Handle("GET /api/v1/templates/{id}/versions", s.requirePermission("template.read", http.HandlerFunc(s.handleListTemplateVersions)))
	s.mux.Handle("GET /api/v1/templates/{id}/versions/{version}", s.requirePermission("template.read", http.HandlerFunc(s.handleGetTemplateVersion)))
	s.mux.Handle("POST /api/v1/templates/{id}/validate", s.requirePermission("template.read", http.HandlerFunc(s.handleValidateTemplate)))
	s.mux.Handle("POST /api/v1/format-data", s.requirePermission("template.read", http.HandlerFunc(s.handleFormatData)))
	s.mux.Handle("GET /api/v1/templates/{id}/draft", s.requirePermission("template.read", http.HandlerFunc(s.handleGetDraft)))
	s.mux.Handle("PUT /api/v1/templates/{id}/draft", s.requirePermission("template.write", http.HandlerFunc(s.handleSaveDraft)))
	s.mux.Handle("DELETE /api/v1/templates/{id}/draft", s.requirePermission("template.write", http.HandlerFunc(s.handleDeleteDraft)))
	s.mux.Handle("POST /api/v1/templates/{id}/publish", s.requirePermission("template.publish", http.HandlerFunc(s.handlePublishDraft)))
	s.mux.Handle("POST /api/v1/templates/{id}/thumbnail", s.requirePermission("template.write", http.HandlerFunc(s.handleUploadTemplateThumbnail)))
	s.mux.Handle("GET /api/v1/templates/{id}/thumbnail", s.requirePermission("template.read", http.HandlerFunc(s.handleGetTemplateThumbnail)))
	s.mux.Handle("GET /api/v1/templates/{id}/preview.png", s.requirePermission("template.read", http.HandlerFunc(s.handleRenderTemplatePreview)))
	s.mux.Handle("POST /api/v1/templates/{id}/page-preview", s.requirePermission("template.read", http.HandlerFunc(s.handlePagePreview)))
	s.mux.Handle("POST /api/v1/templates/{id}/export-media", s.requirePermission("template.export", http.HandlerFunc(s.handleExportMedia)))
	s.mux.Handle("GET /api/v1/templates/{id}/export", s.requirePermission("template.read", http.HandlerFunc(s.handleExportTemplate)))
	s.mux.Handle("POST /api/v1/templates/{id}/versions/{version}/restore", s.requirePermission("template.write", http.HandlerFunc(s.handleRestoreTemplateVersion)))
	s.mux.Handle("POST /api/v1/templates/{id}/assets", s.requirePermission("template.write", http.HandlerFunc(s.handleUploadTemplateAsset)))
	s.mux.Handle("GET /api/v1/notifications/settings", s.requirePermission("notification.read", http.HandlerFunc(s.handleGetNotificationSettings)))
	s.mux.Handle("PATCH /api/v1/notifications/settings", s.requirePermission("notification.manage", http.HandlerFunc(s.handleUpdateNotificationSettings)))
	s.mux.Handle("POST /api/v1/notifications/test", s.requirePermission("notification.test", http.HandlerFunc(s.handleTestNotification)))
	s.mux.Handle("GET /api/v1/notifications/outbox", s.requirePermission("notification.read", http.HandlerFunc(s.handleListNotifications)))
	s.mux.Handle("POST /api/v1/notifications/outbox/{id}/retry", s.requirePermission("notification.manage", http.HandlerFunc(s.handleRetryNotification)))
	s.mux.Handle("GET /api/v1/notifications/profiles", s.requirePermission("notification.read", http.HandlerFunc(s.handleListNotificationProfiles)))
	s.mux.Handle("POST /api/v1/notifications/profiles", s.requirePermission("notification.manage", http.HandlerFunc(s.handleCreateNotificationProfile)))
	s.mux.Handle("PATCH /api/v1/notifications/profiles/{id}", s.requirePermission("notification.manage", http.HandlerFunc(s.handleUpdateNotificationProfile)))
	s.mux.Handle("DELETE /api/v1/notifications/profiles/{id}", s.requirePermission("notification.manage", http.HandlerFunc(s.handleDeleteNotificationProfile)))
	s.mux.Handle("POST /api/v1/notifications/profiles/{id}/test", s.requirePermission("notification.test", http.HandlerFunc(s.handleTestNotificationProfile)))

	s.mux.Handle("GET /api/v1/connectors", s.requirePermission("connector.read", http.HandlerFunc(s.handleListConnectors)))
	s.mux.Handle("POST /api/v1/connectors", s.requirePermission("connector.manage", http.HandlerFunc(s.handleCreateConnector)))
	s.mux.Handle("POST /api/v1/connectors/files", s.requirePermission("connector.manage", http.HandlerFunc(s.handleUploadConnectorFile)))
	s.mux.Handle("GET /api/v1/connectors/files/{id}", s.requirePermission("connector.read", http.HandlerFunc(s.handleGetConnectorFile)))
	s.mux.Handle("POST /api/v1/connectors/test", s.requirePermission("connector.test", http.HandlerFunc(s.handleTestConnectorConfig)))
	s.mux.Handle("POST /api/v1/connectors/preview", s.requirePermission("dataset.preview", http.HandlerFunc(s.handlePreviewConnectorConfig)))
	s.mux.Handle("POST /api/v1/connectors/browse", s.requirePermission("dataset.preview", http.HandlerFunc(s.handleBrowseConnectorConfig)))
	s.mux.Handle("GET /api/v1/connectors/{id}", s.requirePermission("connector.read", http.HandlerFunc(s.handleGetConnector)))
	s.mux.Handle("PATCH /api/v1/connectors/{id}", s.requirePermission("connector.manage", http.HandlerFunc(s.handleUpdateConnector)))
	s.mux.Handle("DELETE /api/v1/connectors/{id}", s.requirePermission("connector.manage", http.HandlerFunc(s.handleDeleteConnector)))
	s.mux.Handle("POST /api/v1/connectors/{id}/test", s.requirePermission("connector.test", http.HandlerFunc(s.handleTestSavedConnector)))
	s.mux.Handle("POST /api/v1/connectors/{id}/preview", s.requirePermission("dataset.preview", http.HandlerFunc(s.handlePreviewSavedConnector)))
	s.mux.Handle("POST /api/v1/connectors/{id}/browse", s.requirePermission("dataset.preview", http.HandlerFunc(s.handleBrowseSavedConnector)))
	s.mux.Handle("POST /api/v1/connectors/{id}/schema/accept", s.requirePermission("connector.manage", http.HandlerFunc(s.handleAcceptConnectorSchema)))
	s.mux.Handle("POST /api/v1/connectors/{id}/health", s.requirePermission("connector.test", http.HandlerFunc(s.handleConnectorHealth)))
	s.mux.Handle("POST /api/v1/connectors/{id}/print", s.requirePermission("print.submit", http.HandlerFunc(s.handlePrintConnector)))

	s.mux.Handle("GET /api/v1/agents", s.requirePermission("agent.read", http.HandlerFunc(s.handleListAgents)))
	s.mux.Handle("POST /api/v1/agents", s.requirePermission("agent.manage", http.HandlerFunc(s.handleCreateAgent)))
	s.mux.Handle("PATCH /api/v1/agents/{id}", s.requirePermission("agent.manage", http.HandlerFunc(s.handleUpdateAgent)))
	s.mux.Handle("POST /api/v1/agents/{id}/revoke", s.requirePermission("agent.revoke", http.HandlerFunc(s.handleRevokeAgent)))

	s.mux.Handle("POST /api/v1/agent/heartbeat", s.requireAgent(http.HandlerFunc(s.handleAgentHeartbeat)))
	s.mux.Handle("POST /api/v1/agent/claim", s.requireAgent(http.HandlerFunc(s.handleAgentClaim)))
	s.mux.Handle("GET /api/v1/agent/jobs/{id}/payload", s.requireAgent(http.HandlerFunc(s.handleAgentJobPayload)))
	s.mux.Handle("POST /api/v1/agent/jobs/{id}/ack", s.requireAgent(http.HandlerFunc(s.handleAgentAck)))

	s.mux.Handle("GET /api/v1/printers", s.requirePermission("printer.read", http.HandlerFunc(s.handleListPrinters)))
	s.mux.Handle("POST /api/v1/printers", s.requirePermission("printer.manage", http.HandlerFunc(s.handleCreatePrinter)))
	s.mux.Handle("PATCH /api/v1/printers/{id}", s.requirePermission("printer.manage", http.HandlerFunc(s.handleUpdatePrinter)))
	s.mux.Handle("DELETE /api/v1/printers/{id}", s.requirePermission("printer.manage", http.HandlerFunc(s.handleDisablePrinter)))
	s.mux.Handle("DELETE /api/v1/printers/{id}/permanent", s.requirePermission("printer.manage", http.HandlerFunc(s.handleDeletePrinter)))
	s.mux.Handle("GET /api/v1/print-jobs", s.requirePermission("job.read", http.HandlerFunc(s.handleListPrintJobs)))
	s.mux.Handle("POST /api/v1/print-jobs", s.requirePermission("print.submit", http.HandlerFunc(s.handleCreatePrintJob)))
	s.mux.Handle("POST /api/v1/print-jobs/payload", s.requirePermission("print.submit", http.HandlerFunc(s.handlePreviewPrintPayload)))
	s.mux.Handle("GET /api/v1/print-jobs/{id}", s.requirePermission("job.read", http.HandlerFunc(s.handleGetPrintJob)))
	s.mux.Handle("GET /api/v1/print-jobs/{id}/payload", s.requirePermission("job.read", http.HandlerFunc(s.handlePrintJobPayload)))
	s.mux.Handle("POST /api/v1/print-jobs/{id}/cancel", s.requirePermission("print.cancel", http.HandlerFunc(s.handleCancelPrintJob)))
	s.mux.Handle("POST /api/v1/print-jobs/{id}/reprint", s.requirePermission("print.reprint", http.HandlerFunc(s.handleReprintPrintJob)))
	s.mux.Handle("GET /api/v1/print-batches", s.requirePermission("job.read", http.HandlerFunc(s.handleListPrintBatches)))
	s.mux.Handle("POST /api/v1/print-batches", s.requirePermission("print.submit", http.HandlerFunc(s.handleCreatePrintBatch)))
	s.mux.Handle("GET /api/v1/print-batches/{id}", s.requirePermission("job.read", http.HandlerFunc(s.handleGetPrintBatch)))
	s.mux.Handle("GET /api/v1/print-batches/{id}/jobs", s.requirePermission("job.read", http.HandlerFunc(s.handleListPrintBatchJobs)))
	s.mux.Handle("POST /api/v1/print-batches/{id}/cancel", s.requirePermission("print.cancel", http.HandlerFunc(s.handleCancelPrintBatch)))

	s.mux.Handle("GET /api/v1/print-profiles", s.requirePermission("job.read", http.HandlerFunc(s.handleListPrintProfiles)))
	s.mux.Handle("POST /api/v1/print-profiles", s.requirePermission("print.manage", http.HandlerFunc(s.handleCreatePrintProfile)))
	s.mux.Handle("GET /api/v1/print-profiles/{id}", s.requirePermission("job.read", http.HandlerFunc(s.handleGetPrintProfile)))
	s.mux.Handle("PATCH /api/v1/print-profiles/{id}", s.requirePermission("print.manage", http.HandlerFunc(s.handleUpdatePrintProfile)))
	s.mux.Handle("DELETE /api/v1/print-profiles/{id}", s.requirePermission("print.manage", http.HandlerFunc(s.handleDeletePrintProfile)))
	s.mux.Handle("POST /api/v1/print-profiles/{id}/print", s.requirePermission("print.submit", http.HandlerFunc(s.handlePrintProfile)))
	s.mux.Handle("POST /api/v1/print-profiles/{id}/preview", s.requirePermission("dataset.preview", http.HandlerFunc(s.handlePreviewPrintProfile)))
	s.mux.Handle("GET /api/v1/print-schedules", s.requirePermission("job.read", http.HandlerFunc(s.handleListPrintSchedules)))
	s.mux.Handle("POST /api/v1/print-schedules", s.requirePermission("print.manage", http.HandlerFunc(s.handleCreatePrintSchedule)))
	s.mux.Handle("PATCH /api/v1/print-schedules/{id}", s.requirePermission("print.manage", http.HandlerFunc(s.handleUpdatePrintSchedule)))
	s.mux.Handle("DELETE /api/v1/print-schedules/{id}", s.requirePermission("print.manage", http.HandlerFunc(s.handleDeletePrintSchedule)))
	s.mux.Handle("POST /api/v1/print-schedules/{id}/enabled", s.requirePermission("print.manage", http.HandlerFunc(s.handleSetPrintScheduleEnabled)))
	s.mux.Handle("POST /api/v1/print-schedules/{id}/run", s.requirePermission("print.manage", http.HandlerFunc(s.handleRunPrintSchedule)))
	s.mux.Handle("GET /api/v1/assets/{id}", s.requirePermission("template.read", http.HandlerFunc(s.handleGetAsset)))
	s.mux.Handle("GET /api/v1/audit", s.requirePermission("audit.read", http.HandlerFunc(s.handleListAudit)))
	s.mux.Handle("GET /api/v1/audit/export", s.requirePermission("audit.export", http.HandlerFunc(s.handleExportAudit)))
	s.mux.Handle("POST /api/v1/templates/{id}/favorite", s.requirePermission("template.read", http.HandlerFunc(s.handleFavoriteTemplate)))
	s.mux.Handle("DELETE /api/v1/templates/{id}/favorite", s.requirePermission("template.read", http.HandlerFunc(s.handleUnfavoriteTemplate)))

	s.mux.Handle("GET /api/v1/backups", s.requirePermission("backup.read", http.HandlerFunc(s.handleListBackups)))
	s.mux.Handle("POST /api/v1/backups/run", s.requirePermission("backup.manage", http.HandlerFunc(s.handleRunBackup)))
	s.mux.Handle("GET /api/v1/backups/restore/pending", s.requirePermission("backup.read", http.HandlerFunc(s.handlePendingRestore)))
	s.mux.Handle("DELETE /api/v1/backups/restore/pending", s.requirePermission("backup.restore", http.HandlerFunc(s.handleDiscardRestore)))
	s.mux.Handle("GET /api/v1/backups/restic/status", s.requirePermission("backup.read", http.HandlerFunc(s.handleResticStatus)))
	s.mux.Handle("POST /api/v1/backups/restic/init", s.requirePermission("backup.manage", http.HandlerFunc(s.handleInitRestic)))
	s.mux.Handle("POST /api/v1/backups/restic/prepare", s.requirePermission("backup.manage", http.HandlerFunc(s.handlePrepareResticMount)))
	s.mux.Handle("GET /api/v1/backups/restic/snapshots", s.requirePermission("backup.read", http.HandlerFunc(s.handleListResticSnapshots)))
	s.mux.Handle("POST /api/v1/backups/restic/check", s.requirePermission("backup.manage", http.HandlerFunc(s.handleCheckRestic)))
	s.mux.Handle("POST /api/v1/backups/restic/restore", s.requirePermission("backup.restore", http.HandlerFunc(s.handleRestoreRestic)))
	s.mux.Handle("GET /api/v1/role-permissions", s.requirePermission("role.manage", http.HandlerFunc(s.handleGetRolePermissions)))
	s.mux.Handle("PUT /api/v1/roles/{id}/permissions", s.requirePermission("role.manage", http.HandlerFunc(s.handleUpdateRolePermissions)))
	s.mux.Handle("GET /api/v1/features", s.requirePermission("template.read", http.HandlerFunc(s.handleGetFeatures)))
	s.mux.Handle("GET /api/v1/settings", s.requirePermission("settings.read", http.HandlerFunc(s.handleGetSystemSettings)))
	s.mux.Handle("PATCH /api/v1/settings", s.requirePermission("settings.manage", http.HandlerFunc(s.handleUpdateSystemSettings)))
	s.mux.Handle("POST /api/v1/settings/retention/run", s.requirePermission("settings.manage", http.HandlerFunc(s.handleRunRetention)))
	s.mux.HandleFunc("GET /api/v1/branding", s.handleGetBranding)
	s.mux.Handle("PATCH /api/v1/branding", s.requirePermission("branding.manage", http.HandlerFunc(s.handleUpdateBranding)))
	s.mux.Handle("POST /api/v1/branding/logo", s.requirePermission("branding.manage", http.HandlerFunc(s.handleUploadLogo)))
	s.mux.Handle("POST /api/v1/branding/favicon", s.requirePermission("branding.manage", http.HandlerFunc(s.handleUploadFavicon)))
	s.mux.HandleFunc("GET /branding/logo", s.handleBrandingLogo)
	s.mux.HandleFunc("GET /branding/favicon", s.handleBrandingFavicon)

	s.mux.HandleFunc("GET /api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "api.not_found", "API endpoint not found")
	})
	s.mux.Handle("GET /", s.handleWeb())
}
