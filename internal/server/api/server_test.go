package api

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/withcoresystem/sld-network/internal/server/auth"
	"github.com/withcoresystem/sld-network/internal/server/config"
	"github.com/withcoresystem/sld-network/internal/server/store"
)

type testServer struct {
	url    string
	client *http.Client
	csrf   string
	server *Server
}

func newTestServer(t *testing.T) (*testServer, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "sld-network.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := context.Background()
	if err := st.SeedRBAC(ctx); err != nil {
		t.Fatal(err)
	}
	hash, err := auth.HashPassword("TestPassword123!")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateUser(ctx, store.CreateUserInput{
		Username: "admin", DisplayName: "Administrator", PasswordHash: hash,
		Roles: []string{"admin"}, PrimaryRole: "admin",
	}, "", ""); err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := config.Config{CookieSecure: false, SessionTTL: time.Hour}
	app := New(st, cfg, logger)
	workerCtx, stopWorker := context.WithCancel(context.Background())
	app.StartPrintWorker(workerCtx)
	t.Cleanup(stopWorker)
	hs := httptest.NewServer(app.Handler())
	t.Cleanup(hs.Close)
	jar, _ := cookiejar.New(nil)
	ts := &testServer{url: hs.URL, client: &http.Client{Jar: jar}, server: app}
	ts.login(t, "admin", "TestPassword123!")
	return ts, st
}

func (ts *testServer) request(t *testing.T, method, path string, body any, csrf bool) (*http.Response, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, ts.url+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if csrf {
		req.Header.Set("X-CSRF-Token", ts.csrf)
	}
	resp, err := ts.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp, data
}

func (ts *testServer) login(t *testing.T, username, password string) {
	t.Helper()
	resp, data := ts.request(t, http.MethodPost, "/api/v1/auth/login",
		map[string]string{"username": username, "password": password}, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login %s: %d %s", username, resp.StatusCode, data)
	}
	var out meResponse
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	ts.csrf = out.CSRFToken
}

func TestHealthAndBrandingPublic(t *testing.T) {
	ts, _ := newTestServer(t)
	resp, data := ts.request(t, http.MethodGet, "/healthz", nil, false)
	if resp.StatusCode != http.StatusOK || !bytes.Contains(data, []byte(`"ok"`)) {
		t.Fatalf("health: %d %s", resp.StatusCode, data)
	}
	resp, data = ts.request(t, http.MethodGet, "/api/v1/branding", nil, false)
	if resp.StatusCode != http.StatusOK || !bytes.Contains(data, []byte("SLD-Network")) {
		t.Fatalf("branding: %d %s", resp.StatusCode, data)
	}
}

func TestMultiRoleUserAndPermissions(t *testing.T) {
	ts, _ := newTestServer(t)
	resp, data := ts.request(t, http.MethodPost, "/api/v1/users", map[string]any{
		"username": "multi", "displayName": "Multi Role", "password": "Multi!234567",
		"roles": []string{"operator", "designer"}, "primaryRole": "operator",
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create user: %d %s", resp.StatusCode, data)
	}

	jar, _ := cookiejar.New(nil)
	other := &testServer{url: ts.url, client: &http.Client{Jar: jar}}
	other.login(t, "multi", "Multi!234567")
	resp, data = other.request(t, http.MethodGet, "/api/v1/auth/me", nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("me: %d %s", resp.StatusCode, data)
	}
	var me meResponse
	if err := json.Unmarshal(data, &me); err != nil {
		t.Fatal(err)
	}
	has := map[string]bool{}
	for _, p := range me.Permissions {
		has[p] = true
	}
	if !has["print.submit"] || !has["template.write"] {
		t.Fatalf("missing union permissions: %v", me.Permissions)
	}
	if has["user.manage"] {
		t.Fatal("multi-role operator/designer unexpectedly has user.manage")
	}
	resp, _ = other.request(t, http.MethodGet, "/api/v1/users", nil, false)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("GET users should be forbidden, got %d", resp.StatusCode)
	}
}

func TestCSRFAndBrandingUpload(t *testing.T) {
	ts, _ := newTestServer(t)
	resp, data := ts.request(t, http.MethodPatch, "/api/v1/branding", map[string]any{
		"displayName": "Acme", "primaryColor": "#1d4ed8",
	}, false)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("missing CSRF: %d %s", resp.StatusCode, data)
	}
	resp, data = ts.request(t, http.MethodPatch, "/api/v1/branding", map[string]any{
		"displayName": "Acme Factory", "loginMessage": "Welcome",
	}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("branding update: %d %s", resp.StatusCode, data)
	}

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, _ := mw.CreateFormFile("file", "logo.png")
	_, _ = part.Write([]byte("\x89PNG\r\n\x1a\nfake-png"))
	_ = mw.Close()
	req, _ := http.NewRequest(http.MethodPost, ts.url+"/api/v1/branding/logo", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-CSRF-Token", ts.csrf)
	resp, err := ts.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(resp.Body)
		t.Fatalf("logo upload: %d %s", resp.StatusCode, raw)
	}
	resp2, data := ts.request(t, http.MethodGet, "/branding/logo", nil, false)
	if resp2.StatusCode != http.StatusOK || !bytes.HasPrefix(data, []byte("\x89PNG")) {
		t.Fatalf("logo serve: %d % x", resp2.StatusCode, data)
	}
}

func TestLoginFailureAudit(t *testing.T) {
	ts, st := newTestServer(t)
	resp, _ := ts.request(t, http.MethodPost, "/api/v1/auth/login",
		map[string]string{"username": "admin", "password": "wrong"}, false)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong password status = %d", resp.StatusCode)
	}
	n, err := st.AuditCount(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("expected audit events")
	}
}

func TestSVGBrandingUploadAndSanitize(t *testing.T) {
	ts, _ := newTestServer(t)
	upload := func(svg string) *http.Response {
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		part, _ := mw.CreateFormFile("file", "logo.svg")
		_, _ = part.Write([]byte(svg))
		_ = mw.Close()
		req, _ := http.NewRequest(http.MethodPost, ts.url+"/api/v1/branding/favicon", &body)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("X-CSRF-Token", ts.csrf)
		resp, err := ts.client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	resp := upload(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect width="10" height="10" fill="#0f766e"/></svg>`)
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		t.Fatalf("valid SVG rejected: %d %s", resp.StatusCode, raw)
	}
	resp.Body.Close()
	resp = upload(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
	if resp.StatusCode != http.StatusBadRequest {
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		t.Fatalf("dangerous SVG accepted: %d %s", resp.StatusCode, raw)
	}
	resp.Body.Close()
}

func TestTemplateManagerFlow(t *testing.T) {
	ts, _ := newTestServer(t)
	resp, data := ts.request(t, http.MethodPost, "/api/v1/template-folders", map[string]any{
		"name": "IT Assets",
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create folder: %d %s", resp.StatusCode, data)
	}
	var folder store.TemplateFolder
	if err := json.Unmarshal(data, &folder); err != nil {
		t.Fatal(err)
	}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/templates", map[string]any{
		"name": "IT Asset Tag", "description": "Warehouse asset label",
		"folderId": folder.ID, "tags": []string{"it", "asset"},
		"content": json.RawMessage(`{"schemaVersion":2,"name":"asset","elements":[]}`),
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create template: %d %s", resp.StatusCode, data)
	}
	var tpl store.TemplateSummary
	if err := json.Unmarshal(data, &tpl); err != nil {
		t.Fatal(err)
	}
	if tpl.DraftRevision != 1 {
		t.Fatalf("draft revision = %d", tpl.DraftRevision)
	}
	resp, data = ts.request(t, http.MethodGet, "/api/v1/templates?q=asset", nil, false)
	if resp.StatusCode != http.StatusOK || !bytes.Contains(data, []byte(tpl.ID)) {
		t.Fatalf("search: %d %s", resp.StatusCode, data)
	}
	resp, data = ts.request(t, http.MethodPut, "/api/v1/templates/"+tpl.ID+"/draft", map[string]any{
		"content":  json.RawMessage(`{"schemaVersion":2,"name":"asset-v2","elements":[]}`),
		"revision": 1,
	}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("save draft: %d %s", resp.StatusCode, data)
	}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/templates/"+tpl.ID+"/publish",
		map[string]any{"changelog": "first"}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("publish: %d %s", resp.StatusCode, data)
	}
	var version store.TemplateVersion
	if err := json.Unmarshal(data, &version); err != nil {
		t.Fatal(err)
	}
	if version.Version != 1 {
		t.Fatalf("version = %d", version.Version)
	}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/templates/"+tpl.ID+"/favorite", nil, true)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("favorite: %d %s", resp.StatusCode, data)
	}
	resp, data = ts.request(t, http.MethodGet, "/api/v1/templates?favorite=true", nil, false)
	if resp.StatusCode != http.StatusOK || !bytes.Contains(data, []byte(tpl.ID)) {
		t.Fatalf("favorite list: %d %s", resp.StatusCode, data)
	}
	resp, data = ts.request(t, http.MethodGet, "/api/v1/templates/recent", nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("recent: %d %s", resp.StatusCode, data)
	}
}

func TestTemplateThumbnailWebP(t *testing.T) {
	ts, _ := newTestServer(t)
	resp, data := ts.request(t, http.MethodPost, "/api/v1/templates", map[string]any{
		"name": "Thumb Test", "content": json.RawMessage(`{"schemaVersion":2,"name":"thumb","elements":[]}`),
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create template: %d %s", resp.StatusCode, data)
	}
	var tpl store.TemplateSummary
	if err := json.Unmarshal(data, &tpl); err != nil {
		t.Fatal(err)
	}

	img := image.NewRGBA(image.Rect(0, 0, 900, 1200))
	for y := 0; y < 1200; y++ {
		for x := 0; x < 900; x++ {
			img.Set(x, y, color.RGBA{uint8(x % 255), uint8(y % 255), 160, 255})
		}
	}
	var source bytes.Buffer
	if err := png.Encode(&source, img); err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, _ := mw.CreateFormFile("file", "thumb.png")
	_, _ = part.Write(source.Bytes())
	_ = mw.Close()
	req, _ := http.NewRequest(http.MethodPost, ts.url+"/api/v1/templates/"+tpl.ID+"/thumbnail", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-CSRF-Token", ts.csrf)
	resp, err := ts.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("thumbnail upload: %d %s", resp.StatusCode, raw)
	}
	var out thumbnailResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if out.MIME != "image/webp" || out.Width > 360 || out.Height > 240 {
		t.Fatalf("thumbnail response: %+v", out)
	}
	resp2, imgData := ts.request(t, http.MethodGet, "/api/v1/templates/"+tpl.ID+"/thumbnail", nil, false)
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("thumbnail get: %d %s", resp2.StatusCode, imgData)
	}
	if resp2.Header.Get("Content-Type") != "image/webp" || !bytes.HasPrefix(imgData, []byte("RIFF")) {
		t.Fatalf("unexpected thumbnail content: %s", resp2.Header.Get("Content-Type"))
	}
}

func TestTemplateAssetUpload(t *testing.T) {
	ts, _ := newTestServer(t)
	resp, data := ts.request(t, http.MethodPost, "/api/v1/templates", map[string]any{
		"name": "Asset Test", "content": json.RawMessage(`{"schemaVersion":2,"name":"asset","elements":[]}`),
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create template: %d %s", resp.StatusCode, data)
	}
	var tpl store.TemplateSummary
	if err := json.Unmarshal(data, &tpl); err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, _ := mw.CreateFormFile("file", "image.png")
	_, _ = part.Write([]byte("\x89PNG\r\n\x1a\nfake-image"))
	_ = mw.Close()
	req, _ := http.NewRequest(http.MethodPost, ts.url+"/api/v1/templates/"+tpl.ID+"/assets", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-CSRF-Token", ts.csrf)
	upload, err := ts.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer upload.Body.Close()
	raw, _ := io.ReadAll(upload.Body)
	if upload.StatusCode != http.StatusCreated {
		t.Fatalf("asset upload: %d %s", upload.StatusCode, raw)
	}
	var out assetResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if out.MIME != "image/png" || out.URL == "" {
		t.Fatalf("asset response: %+v", out)
	}
	resp2, img := ts.request(t, http.MethodGet, out.URL, nil, false)
	if resp2.StatusCode != http.StatusOK || !bytes.HasPrefix(img, []byte("\x89PNG")) {
		t.Fatalf("asset get: %d % x", resp2.StatusCode, img)
	}
}

func TestTemplateCanonicalRenderAndThumbnail(t *testing.T) {
	ts, _ := newTestServer(t)

	// Small real PNG so the renderer exercises asset URL inlining.
	srcImg := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			srcImg.Set(x, y, color.RGBA{20, 120, 90, 255})
		}
	}
	var srcBuf bytes.Buffer
	if err := png.Encode(&srcBuf, srcImg); err != nil {
		t.Fatal(err)
	}
	resp, data := ts.request(t, http.MethodPost, "/api/v1/templates", map[string]any{
		"name": "Render Test", "content": json.RawMessage(`{"schemaVersion":2,"name":"render","size":{"widthMm":50,"heightMm":30},"dpi":203,"elements":[]}`),
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create template: %d %s", resp.StatusCode, data)
	}
	var tpl store.TemplateSummary
	if err := json.Unmarshal(data, &tpl); err != nil {
		t.Fatal(err)
	}

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, _ := mw.CreateFormFile("file", "logo.png")
	_, _ = part.Write(srcBuf.Bytes())
	_ = mw.Close()
	req, _ := http.NewRequest(http.MethodPost, ts.url+"/api/v1/templates/"+tpl.ID+"/assets", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-CSRF-Token", ts.csrf)
	upload, err := ts.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer upload.Body.Close()
	raw, _ := io.ReadAll(upload.Body)
	if upload.StatusCode != http.StatusCreated {
		t.Fatalf("asset upload: %d %s", upload.StatusCode, raw)
	}
	var asset assetResponse
	if err := json.Unmarshal(raw, &asset); err != nil {
		t.Fatal(err)
	}

	content := map[string]any{
		"schemaVersion": 2, "name": "render", "dpi": 203,
		"size": map[string]any{"widthMm": 50, "heightMm": 30},
		"elements": []any{
			map[string]any{"id": "t1", "type": "text", "x": 2, "y": 2, "w": 46, "h": 8, "rotation": 0, "z": 1,
				"style": map[string]any{"fontFamily": "Noto Sans", "fontSizePt": 10, "color": "#111827"}, "text": "Hello SLD"},
			map[string]any{"id": "b1", "type": "barcode", "x": 2, "y": 12, "w": 30, "h": 10, "rotation": 0, "z": 2,
				"style": map[string]any{}, "barcode": map[string]any{"symbology": "code128", "data": "123456", "showText": true}},
			map[string]any{"id": "i1", "type": "image", "x": 34, "y": 12, "w": 10, "h": 10, "rotation": 0, "z": 3,
				"style": map[string]any{"imageFit": "contain"}, "src": asset.URL},
		},
	}
	resp, data = ts.request(t, http.MethodPut, "/api/v1/templates/"+tpl.ID+"/draft", map[string]any{
		"content": content, "revision": tpl.DraftRevision,
	}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("save draft: %d %s", resp.StatusCode, data)
	}

	resp, draftPNG := ts.request(t, http.MethodGet, "/api/v1/templates/"+tpl.ID+"/preview.png?draft=1", nil, false)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("draft preview: %d %s %s", resp.StatusCode, resp.Header.Get("Content-Type"), draftPNG)
	}
	if _, err := png.Decode(bytes.NewReader(draftPNG)); err != nil {
		t.Fatalf("draft preview decode: %v", err)
	}

	resp, data = ts.request(t, http.MethodPost, "/api/v1/templates/"+tpl.ID+"/publish",
		map[string]any{"changelog": "render"}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("publish: %d %s", resp.StatusCode, data)
	}

	resp, publishedPNG := ts.request(t, http.MethodGet, "/api/v1/templates/"+tpl.ID+"/preview.png", nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("published preview: %d %s", resp.StatusCode, publishedPNG)
	}
	shot, err := png.Decode(bytes.NewReader(publishedPNG))
	if err != nil {
		t.Fatalf("published preview decode: %v", err)
	}
	if shot.Bounds().Dx() < 100 || shot.Bounds().Dy() < 60 {
		t.Fatalf("preview size = %v", shot.Bounds())
	}

	resp, thumb := ts.request(t, http.MethodGet, "/api/v1/templates/"+tpl.ID+"/thumbnail", nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("canonical thumbnail: %d %s", resp.StatusCode, thumb)
	}
	if resp.Header.Get("Content-Type") != "image/webp" || !bytes.HasPrefix(thumb, []byte("RIFF")) {
		t.Fatalf("canonical thumbnail: %s", resp.Header.Get("Content-Type"))
	}
}

func TestTemplateExportAndRestoreVersion(t *testing.T) {
	ts, _ := newTestServer(t)
	first := map[string]any{
		"schemaVersion": 2, "name": "Export v1", "size": map[string]any{"widthMm": 50, "heightMm": 30},
		"dpi": 203, "elements": []any{
			map[string]any{"id": "t1", "type": "text", "x": 2, "y": 2, "w": 40, "h": 8, "rotation": 0, "z": 1,
				"style": map[string]any{"fontSizePt": 10}, "text": "First version"},
		},
	}
	resp, data := ts.request(t, http.MethodPost, "/api/v1/templates", map[string]any{
		"name": "Export Test", "content": first,
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create: %d %s", resp.StatusCode, data)
	}
	var tpl store.TemplateSummary
	if err := json.Unmarshal(data, &tpl); err != nil {
		t.Fatal(err)
	}

	resp, data = ts.request(t, http.MethodGet, "/api/v1/templates/"+tpl.ID+"/export", nil, false)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("export without publish: %d %s", resp.StatusCode, data)
	}

	resp, data = ts.request(t, http.MethodGet, "/api/v1/templates/"+tpl.ID+"/export?draft=1", nil, false)
	if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Disposition"), ".sld") {
		t.Fatalf("export draft: %d %q %s", resp.StatusCode, resp.Header.Get("Content-Disposition"), data)
	}
	var exported map[string]any
	if err := json.Unmarshal(data, &exported); err != nil {
		t.Fatalf("export json: %v", err)
	}
	if exported["name"] != "Export v1" {
		t.Fatalf("exported name = %v", exported["name"])
	}

	resp, data = ts.request(t, http.MethodPost, "/api/v1/templates/"+tpl.ID+"/publish", map[string]any{"changelog": "v1"}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("publish v1: %d %s", resp.StatusCode, data)
	}

	second := map[string]any{
		"schemaVersion": 2, "name": "Export v2", "size": map[string]any{"widthMm": 50, "heightMm": 30},
		"dpi": 203, "elements": []any{},
	}
	resp, data = ts.request(t, http.MethodPut, "/api/v1/templates/"+tpl.ID+"/draft", map[string]any{
		"content": second, "revision": 0,
	}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("save draft v2: %d %s", resp.StatusCode, data)
	}

	resp, data = ts.request(t, http.MethodPost, "/api/v1/templates/"+tpl.ID+"/versions/1/restore", nil, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("restore: %d %s", resp.StatusCode, data)
	}
	var draft store.TemplateDraft
	if err := json.Unmarshal(data, &draft); err != nil {
		t.Fatal(err)
	}
	var restored map[string]any
	if err := json.Unmarshal(draft.Content, &restored); err != nil {
		t.Fatal(err)
	}
	if restored["name"] != "Export v1" {
		t.Fatalf("restored name = %v", restored["name"])
	}

	resp, data = ts.request(t, http.MethodGet, "/api/v1/templates/"+tpl.ID+"/export?version=1", nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("export v1: %d %s", resp.StatusCode, data)
	}
	if got := resp.Header.Get("Content-Disposition"); !strings.Contains(got, "-v1.sld") {
		t.Fatalf("version filename = %q", got)
	}
}

func TestPrintersJobsAndWorker(t *testing.T) {
	ts, _ := newTestServer(t)
	resp, data := ts.request(t, http.MethodPost, "/api/v1/templates", map[string]any{
		"name": "Print Worker", "content": json.RawMessage(`{"schemaVersion":2,"name":"print","size":{"widthMm":50,"heightMm":30},"dpi":203,"elements":[{"id":"t1","type":"text","x":2,"y":2,"w":40,"h":8,"rotation":0,"z":1,"style":{"fontSizePt":10},"text":"Hello"}]}`),
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create template: %d %s", resp.StatusCode, data)
	}
	var tpl store.TemplateSummary
	if err := json.Unmarshal(data, &tpl); err != nil {
		t.Fatal(err)
	}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/templates/"+tpl.ID+"/publish", map[string]any{"changelog": "print"}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("publish: %d %s", resp.StatusCode, data)
	}

	jobPath := filepath.Join(t.TempDir(), "label.zpl")
	resp, data = ts.request(t, http.MethodPost, "/api/v1/printers", map[string]any{
		"name": "Test Zebra", "protocol": "zpl", "mode": "raster",
		"address": "file:" + jobPath, "dpi": 203, "enabled": true,
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create printer: %d %s", resp.StatusCode, data)
	}
	var printer store.Printer
	if err := json.Unmarshal(data, &printer); err != nil {
		t.Fatal(err)
	}
	if !printer.Enabled {
		t.Fatalf("printer not enabled: %+v", printer)
	}
	resp, data = ts.request(t, http.MethodGet, "/api/v1/printers", nil, false)
	if resp.StatusCode != http.StatusOK || !bytes.Contains(data, []byte(printer.ID)) {
		t.Fatalf("list printers: %d %s", resp.StatusCode, data)
	}

	resp, payload := ts.request(t, http.MethodPost, "/api/v1/print-jobs/payload", map[string]any{
		"templateId": tpl.ID, "printerId": printer.ID, "copies": 1,
	}, true)
	if resp.StatusCode != http.StatusOK || !bytes.Contains(payload, []byte("^XA")) {
		t.Fatalf("preview payload: %d %s", resp.StatusCode, payload)
	}
	if resp.Header.Get("X-Payload-SHA256") == "" {
		t.Fatal("missing payload sha header")
	}

	resp, data = ts.request(t, http.MethodPost, "/api/v1/print-jobs", map[string]any{
		"templateId": tpl.ID, "printerId": printer.ID, "copies": 1,
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create job: %d %s", resp.StatusCode, data)
	}
	var job store.PrintJob
	if err := json.Unmarshal(data, &job); err != nil {
		t.Fatal(err)
	}
	if job.Status != "queued" {
		t.Fatalf("job status = %s", job.Status)
	}

	deadline := time.Now().Add(5 * time.Second)
	for {
		resp, data = ts.request(t, http.MethodGet, "/api/v1/print-jobs/"+job.ID, nil, false)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("get job: %d %s", resp.StatusCode, data)
		}
		var detail struct {
			Job    store.PrintJob        `json:"job"`
			Events []store.PrintJobEvent `json:"events"`
		}
		if err := json.Unmarshal(data, &detail); err != nil {
			t.Fatal(err)
		}
		if detail.Job.Status == "sent" {
			if len(detail.Events) != 3 || detail.Job.Bytes == 0 || detail.Job.PayloadSHA256 == "" {
				t.Fatalf("sent job: %+v events=%d", detail.Job, len(detail.Events))
			}
			break
		}
		if detail.Job.Status == "failed" {
			t.Fatalf("job failed: %+v", detail.Job)
		}
		if time.Now().After(deadline) {
			t.Fatalf("job did not finish: %+v", detail.Job)
		}
		time.Sleep(100 * time.Millisecond)
	}
	written, err := os.ReadFile(jobPath)
	if err != nil {
		t.Fatalf("read printed payload: %v", err)
	}
	if !bytes.Contains(written, []byte("^XA")) {
		t.Fatalf("printed payload is not ZPL: %s", written[:min(len(written), 80)])
	}
	resp, regenerated := ts.request(t, http.MethodGet, "/api/v1/print-jobs/"+job.ID+"/payload", nil, false)
	if resp.StatusCode != http.StatusOK || !bytes.Contains(regenerated, []byte("^XA")) {
		t.Fatalf("job payload: %d %s", resp.StatusCode, regenerated[:min(len(regenerated), 80)])
	}
	payloadSHA := resp.Header.Get("X-Payload-SHA256")
	resp, data = ts.request(t, http.MethodGet, "/api/v1/print-jobs/"+job.ID, nil, false)
	var detail struct {
		Job store.PrintJob `json:"job"`
	}
	if err := json.Unmarshal(data, &detail); err != nil {
		t.Fatal(err)
	}
	if payloadSHA != detail.Job.PayloadSHA256 || detail.Job.PayloadSHA256 == "" {
		t.Fatalf("payload sha mismatch: header=%s job=%s", payloadSHA, detail.Job.PayloadSHA256)
	}
}

func TestPrintSchedulesAndScheduler(t *testing.T) {
	ts, st := newTestServer(t)
	resp, data := ts.request(t, http.MethodPost, "/api/v1/templates", map[string]any{
		"name": "Scheduled Worker", "content": json.RawMessage(`{"schemaVersion":2,"name":"sched","size":{"widthMm":50,"heightMm":30},"dpi":203,"elements":[]}`),
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create template: %d %s", resp.StatusCode, data)
	}
	var tpl store.TemplateSummary
	if err := json.Unmarshal(data, &tpl); err != nil {
		t.Fatal(err)
	}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/templates/"+tpl.ID+"/publish", map[string]any{"changelog": "sched"}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("publish: %d %s", resp.StatusCode, data)
	}
	jobPath := filepath.Join(t.TempDir(), "scheduled.zpl")
	resp, data = ts.request(t, http.MethodPost, "/api/v1/printers", map[string]any{
		"name": "Scheduled Zebra", "protocol": "zpl", "mode": "raster",
		"address": "file:" + jobPath, "dpi": 203, "enabled": true,
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create printer: %d %s", resp.StatusCode, data)
	}
	var printer store.Printer
	if err := json.Unmarshal(data, &printer); err != nil {
		t.Fatal(err)
	}

	resp, data = ts.request(t, http.MethodPost, "/api/v1/print-schedules", map[string]any{
		"name": "Morning run", "templateId": tpl.ID, "printerId": printer.ID,
		"copies": 1, "scheduleType": "interval", "intervalMinutes": 30, "enabled": true,
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create schedule: %d %s", resp.StatusCode, data)
	}
	var sch store.PrintSchedule
	if err := json.Unmarshal(data, &sch); err != nil {
		t.Fatal(err)
	}
	if sch.NextRunAt == "" || !sch.Enabled || sch.PrinterName != "Scheduled Zebra" {
		t.Fatalf("schedule: %+v", sch)
	}
	resp, data = ts.request(t, http.MethodGet, "/api/v1/print-schedules", nil, false)
	if resp.StatusCode != http.StatusOK || !bytes.Contains(data, []byte(sch.ID)) {
		t.Fatalf("list schedules: %d %s", resp.StatusCode, data)
	}

	// Force the schedule due, then run the scheduler loop directly.
	if _, err := st.DB().ExecContext(context.Background(),
		`UPDATE print_schedules SET next_run_at = ? WHERE id = ?`,
		time.Now().UTC().Add(-time.Minute).Format(time.RFC3339), sch.ID); err != nil {
		t.Fatal(err)
	}
	if fired := ts.server.runDuePrintSchedules(context.Background()); fired != 1 {
		t.Fatalf("scheduler fired %d schedules", fired)
	}
	resp, data = ts.request(t, http.MethodGet, "/api/v1/print-jobs", nil, false)
	if resp.StatusCode != http.StatusOK || !bytes.Contains(data, []byte(`"source":"schedule"`)) {
		t.Fatalf("scheduled job list: %d %s", resp.StatusCode, data)
	}

	resp, data = ts.request(t, http.MethodPost, "/api/v1/print-schedules/"+sch.ID+"/run", nil, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("run now: %d %s", resp.StatusCode, data)
	}
	var manual store.PrintJob
	if err := json.Unmarshal(data, &manual); err != nil {
		t.Fatal(err)
	}
	if manual.Source != "schedule" || manual.ScheduleID != sch.ID {
		t.Fatalf("run-now job: %+v", manual)
	}

	resp, data = ts.request(t, http.MethodPost, "/api/v1/print-schedules/"+sch.ID+"/enabled",
		map[string]any{"enabled": false}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("disable schedule: %d %s", resp.StatusCode, data)
	}
	var disabled store.PrintSchedule
	if err := json.Unmarshal(data, &disabled); err != nil || disabled.Enabled {
		t.Fatalf("disabled: %v %+v", err, disabled)
	}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/print-schedules/"+sch.ID+"/enabled",
		map[string]any{"enabled": true}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("enable schedule: %d %s", resp.StatusCode, data)
	}
	resp, data = ts.request(t, http.MethodDelete, "/api/v1/print-schedules/"+sch.ID, nil, true)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete schedule: %d %s", resp.StatusCode, data)
	}
}

func TestPrintBatchCSVWorker(t *testing.T) {
	ts, _ := newTestServer(t)
	resp, data := ts.request(t, http.MethodPost, "/api/v1/templates", map[string]any{
		"name": "Batch Worker", "content": json.RawMessage(`{"schemaVersion":2,"name":"batch","size":{"widthMm":50,"heightMm":30},"dpi":203,"elements":[{"id":"t1","type":"text","x":2,"y":2,"w":40,"h":8,"rotation":0,"z":1,"style":{"fontSizePt":10},"text":"{{name}}"}]}`),
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create template: %d %s", resp.StatusCode, data)
	}
	var tpl store.TemplateSummary
	if err := json.Unmarshal(data, &tpl); err != nil {
		t.Fatal(err)
	}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/templates/"+tpl.ID+"/publish", map[string]any{"changelog": "batch"}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("publish: %d %s", resp.StatusCode, data)
	}
	batchPath := filepath.Join(t.TempDir(), "batch.zpl")
	resp, data = ts.request(t, http.MethodPost, "/api/v1/printers", map[string]any{
		"name": "Batch Zebra", "protocol": "zpl", "mode": "native",
		"address": "file:" + batchPath, "dpi": 203, "enabled": true,
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create printer: %d %s", resp.StatusCode, data)
	}
	var printer store.Printer
	if err := json.Unmarshal(data, &printer); err != nil {
		t.Fatal(err)
	}

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("name", "CSV batch")
	_ = mw.WriteField("templateId", tpl.ID)
	_ = mw.WriteField("printerId", printer.ID)
	_ = mw.WriteField("copies", "1")
	part, _ := mw.CreateFormFile("file", "assets.csv")
	_, _ = part.Write([]byte("name,asset_tag\nalpha,A-1\nbeta,A-2\n"))
	_ = mw.Close()
	req, _ := http.NewRequest(http.MethodPost, ts.url+"/api/v1/print-batches", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-CSRF-Token", ts.csrf)
	upload, err := ts.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer upload.Body.Close()
	raw, _ := io.ReadAll(upload.Body)
	if upload.StatusCode != http.StatusCreated {
		t.Fatalf("create batch: %d %s", upload.StatusCode, raw)
	}
	var batch store.PrintBatch
	if err := json.Unmarshal(raw, &batch); err != nil {
		t.Fatal(err)
	}
	if batch.Total != 2 || batch.Status != "queued" || batch.DatasetName != "assets.csv" {
		t.Fatalf("batch: %+v", batch)
	}

	deadline := time.Now().Add(5 * time.Second)
	for {
		resp, data = ts.request(t, http.MethodGet, "/api/v1/print-batches/"+batch.ID, nil, false)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("get batch: %d %s", resp.StatusCode, data)
		}
		var detail struct {
			Batch store.PrintBatch `json:"batch"`
			Jobs  []store.PrintJob `json:"jobs"`
		}
		if err := json.Unmarshal(data, &detail); err != nil {
			t.Fatal(err)
		}
		if detail.Batch.Status == "done" {
			if detail.Batch.Completed != 2 || len(detail.Jobs) != 2 {
				t.Fatalf("done batch: %+v jobs=%d", detail.Batch, len(detail.Jobs))
			}
			for _, job := range detail.Jobs {
				if job.Status != "sent" || job.BatchID != batch.ID || job.Source != "batch" {
					t.Fatalf("batch job: %+v", job)
				}
			}
			break
		}
		if detail.Batch.Status == "failed" {
			t.Fatalf("batch failed: %+v", detail.Batch)
		}
		if time.Now().After(deadline) {
			t.Fatalf("batch did not finish: %+v", detail.Batch)
		}
		time.Sleep(100 * time.Millisecond)
	}
	written, err := os.ReadFile(batchPath)
	if err != nil {
		t.Fatalf("read batch payload: %v", err)
	}
	if !bytes.Contains(written, []byte("beta")) {
		t.Fatalf("last batch label did not resolve dataset row: %s", written[:min(len(written), 160)])
	}

	resp, data = ts.request(t, http.MethodGet, "/api/v1/print-batches", nil, false)
	if resp.StatusCode != http.StatusOK || !bytes.Contains(data, []byte(batch.ID)) {
		t.Fatalf("list batches: %d %s", resp.StatusCode, data)
	}
}

func TestParseBatchDataset(t *testing.T) {
	rows, err := parseBatchDataset("x.csv", []byte("\ufeffname;qty\nalpha;2\nbeta;3\n"))
	if err != nil || len(rows) != 2 || rows[0]["qty"] != "2" || rows[1]["name"] != "beta" {
		t.Fatalf("semicolon csv: %v %+v", err, rows)
	}
	rows, err = parseBatchDataset("x.json", []byte(`{"rows":[{"name":"a"},{"name":"b"}]}`))
	if err != nil || len(rows) != 2 {
		t.Fatalf("json: %v %+v", err, rows)
	}
	if _, err := parseBatchDataset("x.csv", []byte("name,name\na,b\n")); err == nil {
		t.Fatal("expected duplicate header error")
	}
	if _, err := parseBatchDataset("x.csv", []byte("name\n")); err == nil {
		t.Fatal("expected empty dataset error")
	}
}

func TestPrintRetryAndReprint(t *testing.T) {
	ts, _ := newTestServer(t)
	resp, data := ts.request(t, http.MethodPost, "/api/v1/templates", map[string]any{
		"name": "Retry Worker", "content": json.RawMessage(`{"schemaVersion":2,"name":"retry","size":{"widthMm":50,"heightMm":30},"dpi":203,"elements":[]}`),
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create template: %d %s", resp.StatusCode, data)
	}
	var tpl store.TemplateSummary
	if err := json.Unmarshal(data, &tpl); err != nil {
		t.Fatal(err)
	}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/templates/"+tpl.ID+"/publish", map[string]any{"changelog": "retry"}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("publish: %d %s", resp.StatusCode, data)
	}
	brokenPath := filepath.Join(t.TempDir(), "missing", "out.zpl")
	resp, data = ts.request(t, http.MethodPost, "/api/v1/printers", map[string]any{
		"name": "Retry Zebra", "protocol": "zpl", "mode": "raster",
		"address": "file:" + brokenPath, "dpi": 203, "enabled": true,
		"retryLimit": 1, "retryDelaySeconds": 0,
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create printer: %d %s", resp.StatusCode, data)
	}
	var printer store.Printer
	if err := json.Unmarshal(data, &printer); err != nil {
		t.Fatal(err)
	}
	if printer.RetryLimit != 1 {
		t.Fatalf("printer retry: %+v", printer)
	}

	resp, data = ts.request(t, http.MethodPost, "/api/v1/print-jobs", map[string]any{
		"templateId": tpl.ID, "printerId": printer.ID, "copies": 1,
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create job: %d %s", resp.StatusCode, data)
	}
	var job store.PrintJob
	if err := json.Unmarshal(data, &job); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		resp, data = ts.request(t, http.MethodGet, "/api/v1/print-jobs/"+job.ID, nil, false)
		var detail struct {
			Job    store.PrintJob        `json:"job"`
			Events []store.PrintJobEvent `json:"events"`
		}
		if err := json.Unmarshal(data, &detail); err != nil {
			t.Fatal(err)
		}
		if detail.Job.Status == "failed" {
			if detail.Job.Attempts != 2 {
				t.Fatalf("attempts = %d, want 2", detail.Job.Attempts)
			}
			foundRetry := false
			for _, event := range detail.Events {
				if event.Status == "retry" {
					foundRetry = true
				}
			}
			if !foundRetry {
				t.Fatalf("missing retry event: %+v", detail.Events)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("job did not fail after retries: %+v", detail.Job)
		}
		time.Sleep(100 * time.Millisecond)
	}

	goodPath := filepath.Join(t.TempDir(), "reprint.zpl")
	resp, data = ts.request(t, http.MethodPatch, "/api/v1/printers/"+printer.ID, map[string]any{
		"name": "Retry Zebra", "protocol": "zpl", "mode": "raster",
		"address": "file:" + goodPath, "dpi": 203, "enabled": true,
		"retryLimit": 0, "retryDelaySeconds": 0,
	}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update printer: %d %s", resp.StatusCode, data)
	}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/print-jobs/"+job.ID+"/reprint", nil, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("reprint: %d %s", resp.StatusCode, data)
	}
	var reprint store.PrintJob
	if err := json.Unmarshal(data, &reprint); err != nil {
		t.Fatal(err)
	}
	if reprint.Source != "reprint" || reprint.ReprintOf != job.ID {
		t.Fatalf("reprint job: %+v", reprint)
	}
	deadline = time.Now().Add(5 * time.Second)
	for {
		resp, data = ts.request(t, http.MethodGet, "/api/v1/print-jobs/"+reprint.ID, nil, false)
		var detail struct {
			Job store.PrintJob `json:"job"`
		}
		if err := json.Unmarshal(data, &detail); err != nil {
			t.Fatal(err)
		}
		if detail.Job.Status == "sent" {
			if _, err := os.Stat(goodPath); err != nil {
				t.Fatalf("reprint payload file: %v", err)
			}
			return
		}
		if detail.Job.Status == "failed" {
			t.Fatalf("reprint failed: %+v", detail.Job)
		}
		if time.Now().After(deadline) {
			t.Fatalf("reprint did not finish: %+v", detail.Job)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (ts *testServer) agentRequest(t *testing.T, method, path, token string, body any) (*http.Response, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, ts.url+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := ts.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp, data
}

func TestAgentJobFlow(t *testing.T) {
	ts, st := newTestServer(t)
	resp, data := ts.request(t, http.MethodPost, "/api/v1/templates", map[string]any{
		"name": "Agent Worker", "content": json.RawMessage(`{"schemaVersion":2,"name":"agent","size":{"widthMm":50,"heightMm":30},"dpi":203,"elements":[{"id":"t1","type":"text","x":2,"y":2,"w":40,"h":8,"rotation":0,"z":1,"style":{"fontSizePt":10},"text":"agent"}]}`),
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create template: %d %s", resp.StatusCode, data)
	}
	var tpl store.TemplateSummary
	if err := json.Unmarshal(data, &tpl); err != nil {
		t.Fatal(err)
	}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/templates/"+tpl.ID+"/publish", map[string]any{"changelog": "agent"}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("publish: %d %s", resp.StatusCode, data)
	}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/agents", map[string]any{"name": "Line 1 host", "platform": "linux"}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create agent: %d %s", resp.StatusCode, data)
	}
	var created struct {
		Agent store.Agent `json:"agent"`
		Token string      `json:"token"`
	}
	if err := json.Unmarshal(data, &created); err != nil {
		t.Fatal(err)
	}
	if created.Token == "" || created.Agent.ID == "" {
		t.Fatalf("agent response: %+v", created)
	}
	agentPath := filepath.Join(t.TempDir(), "agent.zpl")
	resp, data = ts.request(t, http.MethodPost, "/api/v1/printers", map[string]any{
		"name": "Agent Zebra", "protocol": "zpl", "mode": "raster",
		"address": "file:" + agentPath, "dpi": 203, "enabled": true,
		"agentId": created.Agent.ID,
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create printer: %d %s", resp.StatusCode, data)
	}
	var printer store.Printer
	if err := json.Unmarshal(data, &printer); err != nil {
		t.Fatal(err)
	}
	if printer.AgentID != created.Agent.ID {
		t.Fatalf("printer agent: %+v", printer)
	}

	resp, data = ts.request(t, http.MethodPost, "/api/v1/print-jobs", map[string]any{
		"templateId": tpl.ID, "printerId": printer.ID, "copies": 1,
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create job: %d %s", resp.StatusCode, data)
	}
	var job store.PrintJob
	if err := json.Unmarshal(data, &job); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	resp, data = ts.request(t, http.MethodGet, "/api/v1/print-jobs/"+job.ID, nil, false)
	var detail struct {
		Job store.PrintJob `json:"job"`
	}
	if err := json.Unmarshal(data, &detail); err != nil {
		t.Fatal(err)
	}
	if detail.Job.Status != "queued" {
		t.Fatalf("server worker must not claim agent jobs: %+v", detail.Job)
	}

	resp, data = ts.agentRequest(t, http.MethodPost, "/api/v1/agent/heartbeat", created.Token,
		map[string]string{"platform": "linux", "hostname": "print-01", "version": "0.1.0"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("heartbeat: %d %s", resp.StatusCode, data)
	}
	resp, data = ts.agentRequest(t, http.MethodPost, "/api/v1/agent/claim", created.Token, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("claim: %d %s", resp.StatusCode, data)
	}
	var claim struct {
		Job        store.PrintJob `json:"job"`
		Printer    store.Printer  `json:"printer"`
		PayloadURL string         `json:"payloadUrl"`
	}
	if err := json.Unmarshal(data, &claim); err != nil {
		t.Fatal(err)
	}
	if claim.Job.ID != job.ID || claim.Printer.Address != printer.Address {
		t.Fatalf("claim: %+v", claim)
	}
	resp, payload := ts.agentRequest(t, http.MethodGet, claim.PayloadURL, created.Token, nil)
	if resp.StatusCode != http.StatusOK || !bytes.Contains(payload, []byte("^XA")) {
		t.Fatalf("payload: %d %s", resp.StatusCode, payload[:min(len(payload), 80)])
	}
	sha := resp.Header.Get("X-Payload-SHA256")
	resp, data = ts.agentRequest(t, http.MethodPost, "/api/v1/agent/jobs/"+job.ID+"/ack", created.Token,
		map[string]any{"status": "sent", "bytes": len(payload), "sha256": sha})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("ack: %d %s", resp.StatusCode, data)
	}
	resp, data = ts.request(t, http.MethodGet, "/api/v1/print-jobs/"+job.ID, nil, false)
	if err := json.Unmarshal(data, &detail); err != nil {
		t.Fatal(err)
	}
	if detail.Job.Status != "sent" || detail.Job.Bytes != len(payload) {
		t.Fatalf("acked job: %+v", detail.Job)
	}

	// Second job: claim then let the lease expire -> uncertain.
	resp, data = ts.request(t, http.MethodPost, "/api/v1/print-jobs", map[string]any{
		"templateId": tpl.ID, "printerId": printer.ID, "copies": 1,
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create second job: %d %s", resp.StatusCode, data)
	}
	var second store.PrintJob
	if err := json.Unmarshal(data, &second); err != nil {
		t.Fatal(err)
	}
	resp, data = ts.agentRequest(t, http.MethodPost, "/api/v1/agent/claim", created.Token, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("claim second: %d %s", resp.StatusCode, data)
	}
	if _, err := st.DB().ExecContext(context.Background(),
		`UPDATE print_jobs SET lease_until = ? WHERE id = ?`,
		time.Now().UTC().Add(-time.Minute).Format(time.RFC3339), second.ID); err != nil {
		t.Fatal(err)
	}
	if expired, err := st.ExpireAgentLeases(context.Background()); err != nil || expired != 1 {
		t.Fatalf("expire leases: %v %d", err, expired)
	}
	resp, data = ts.request(t, http.MethodGet, "/api/v1/print-jobs/"+second.ID, nil, false)
	if err := json.Unmarshal(data, &detail); err != nil {
		t.Fatal(err)
	}
	if detail.Job.Status != "uncertain" {
		t.Fatalf("expired job: %+v", detail.Job)
	}

	resp, data = ts.request(t, http.MethodPost, "/api/v1/agents/"+created.Agent.ID+"/revoke", nil, true)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("revoke: %d %s", resp.StatusCode, data)
	}
	resp, data = ts.agentRequest(t, http.MethodPost, "/api/v1/agent/heartbeat", created.Token,
		map[string]string{"platform": "linux"})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("revoked heartbeat: %d %s", resp.StatusCode, data)
	}
}

func TestConnectorSQLitePreviewAndPrint(t *testing.T) {
	ts, _ := newTestServer(t)
	sourcePath := filepath.Join(t.TempDir(), "source.db")
	source, err := sql.Open("sqlite", "file:"+sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := source.Exec(`CREATE TABLE assets(name TEXT, asset_tag TEXT); INSERT INTO assets VALUES ('alpha', 'A-1'), ('beta', 'A-2')`); err != nil {
		t.Fatal(err)
	}
	_ = source.Close()

	resp, data := ts.request(t, http.MethodPost, "/api/v1/connectors", map[string]any{
		"name": "SQLite assets", "kind": "sqlite", "path": sourcePath,
		"query": "SELECT name, asset_tag FROM assets ORDER BY rowid", "status": "active",
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create connector: %d %s", resp.StatusCode, data)
	}
	var con store.Connector
	if err := json.Unmarshal(data, &con); err != nil {
		t.Fatal(err)
	}
	if con.Kind != "sqlite" || con.QueryLimit != 100 || con.TimeoutSeconds != 15 {
		t.Fatalf("connector: %+v", con)
	}
	if bytes.Contains(data, []byte(`"password"`)) {
		t.Fatalf("connector response leaked password field: %s", data)
	}
	resp, data = ts.request(t, http.MethodPatch, "/api/v1/connectors/"+con.ID, map[string]any{
		"name": "SQLite assets", "kind": "sqlite", "path": sourcePath,
		"query": "SELECT name, asset_tag FROM assets ORDER BY rowid", "status": "active",
		"fieldMap": map[string]string{"tag": "asset_tag"},
	}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update connector mapping: %d %s", resp.StatusCode, data)
	}
	var mapped store.Connector
	if err := json.Unmarshal(data, &mapped); err != nil || mapped.FieldMap["tag"] != "asset_tag" {
		t.Fatalf("field map: %v %+v", err, mapped)
	}

	// A saved Postgres connector may carry a secret, but only hasSecret is exposed.
	resp, data = ts.request(t, http.MethodPost, "/api/v1/connectors", map[string]any{
		"name": "Secret connector", "kind": "postgres", "host": "127.0.0.1",
		"database": "demo", "username": "reader", "password": "super-secret",
	}, true)
	if resp.StatusCode != http.StatusCreated || !bytes.Contains(data, []byte(`"hasSecret":true`)) {
		t.Fatalf("secret connector: %d %s", resp.StatusCode, data)
	}
	if bytes.Contains(data, []byte("super-secret")) {
		t.Fatal("connector response leaked password")
	}

	resp, data = ts.request(t, http.MethodPost, "/api/v1/connectors/"+con.ID+"/test", nil, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("test connector: %d %s", resp.StatusCode, data)
	}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/connectors/"+con.ID+"/preview",
		map[string]any{"limit": 2}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("preview: %d %s", resp.StatusCode, data)
	}
	var preview connectorPreview
	if err := json.Unmarshal(data, &preview); err != nil {
		t.Fatal(err)
	}
	if preview.RowCount != 2 || len(preview.Columns) != 2 || preview.Rows[1]["name"] != "beta" {
		t.Fatalf("preview: %+v", preview)
	}
	if preview.Fingerprint == "" {
		t.Fatal("missing schema fingerprint")
	}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/connectors/"+con.ID+"/browse", nil, true)
	if resp.StatusCode != http.StatusOK || !bytes.Contains(data, []byte(`"name":"assets"`)) || !bytes.Contains(data, []byte(`"asset_tag"`)) {
		t.Fatalf("browse: %d %s", resp.StatusCode, data)
	}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/connectors/preview", map[string]any{
		"kind": "sqlite", "path": sourcePath, "query": "DELETE FROM assets",
	}, true)
	if resp.StatusCode == http.StatusOK {
		t.Fatalf("query validation should reject delete: %s", data)
	}

	// Batch print from the connector preview.
	resp, data = ts.request(t, http.MethodPost, "/api/v1/templates", map[string]any{
		"name": "Connector Label", "content": json.RawMessage(`{"schemaVersion":2,"name":"conn","size":{"widthMm":50,"heightMm":30},"dpi":203,"elements":[{"id":"t1","type":"text","x":2,"y":2,"w":40,"h":8,"rotation":0,"z":1,"style":{"fontSizePt":10},"text":"{{name}} {{asset_tag}} {{tag}}"}]}`),
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create template: %d %s", resp.StatusCode, data)
	}
	var tpl store.TemplateSummary
	if err := json.Unmarshal(data, &tpl); err != nil {
		t.Fatal(err)
	}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/templates/"+tpl.ID+"/publish", map[string]any{"changelog": "connector"}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("publish: %d %s", resp.StatusCode, data)
	}
	printPath := filepath.Join(t.TempDir(), "connector.zpl")
	resp, data = ts.request(t, http.MethodPost, "/api/v1/printers", map[string]any{
		"name": "Connector Printer", "protocol": "zpl", "mode": "native",
		"address": "file:" + printPath, "dpi": 203, "enabled": true,
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create printer: %d %s", resp.StatusCode, data)
	}
	var printer store.Printer
	if err := json.Unmarshal(data, &printer); err != nil {
		t.Fatal(err)
	}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/connectors/"+con.ID+"/print", map[string]any{
		"templateId": tpl.ID, "printerId": printer.ID, "copies": 1, "limit": 2,
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("connector print: %d %s", resp.StatusCode, data)
	}
	var batch store.PrintBatch
	if err := json.Unmarshal(data, &batch); err != nil {
		t.Fatal(err)
	}
	if batch.Total != 2 {
		t.Fatalf("batch: %+v", batch)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		resp, data = ts.request(t, http.MethodGet, "/api/v1/print-batches/"+batch.ID, nil, false)
		var detail struct {
			Batch store.PrintBatch `json:"batch"`
		}
		if err := json.Unmarshal(data, &detail); err != nil {
			t.Fatal(err)
		}
		if detail.Batch.Status == "done" {
			if detail.Batch.Completed != 2 {
				t.Fatalf("batch not complete: %+v", detail.Batch)
			}
			break
		}
		if detail.Batch.Status == "failed" {
			t.Fatalf("batch failed: %+v", detail.Batch)
		}
		if time.Now().After(deadline) {
			t.Fatalf("batch timed out: %+v", detail.Batch)
		}
		time.Sleep(100 * time.Millisecond)
	}
	payload, err := os.ReadFile(printPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(payload, []byte("beta")) || !bytes.Contains(payload, []byte("A-2")) {
		t.Fatalf("connector batch did not resolve dataset: %s", payload[:min(len(payload), 120)])
	}
	if bytes.Contains(payload, []byte("{{tag}}")) {
		t.Fatalf("field mapping did not apply: %s", payload[:min(len(payload), 160)])
	}
}

type connectorPreview struct {
	Columns []struct {
		Name string `json:"name"`
		Type string `json:"type"`
	} `json:"columns"`
	Rows        []map[string]any `json:"rows"`
	RowCount    int              `json:"rowCount"`
	Truncated   bool             `json:"truncated"`
	Fingerprint string           `json:"fingerprint"`
	SchemaDrift bool             `json:"schemaDrift"`
}

func TestConnectorSchemaDrift(t *testing.T) {
	ts, _ := newTestServer(t)
	sourcePath := filepath.Join(t.TempDir(), "drift.db")
	source, err := sql.Open("sqlite", "file:"+sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := source.Exec(`CREATE TABLE items(id INTEGER PRIMARY KEY, name TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := source.Exec(`INSERT INTO items(name) VALUES ('alpha')`); err != nil {
		t.Fatal(err)
	}
	resp, data := ts.request(t, http.MethodPost, "/api/v1/connectors", map[string]any{
		"name": "Drift source", "kind": "sqlite", "path": sourcePath,
		"query": "SELECT * FROM items", "status": "active",
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create connector: %d %s", resp.StatusCode, data)
	}
	var con store.Connector
	if err := json.Unmarshal(data, &con); err != nil {
		t.Fatal(err)
	}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/connectors/"+con.ID+"/preview",
		map[string]any{}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("baseline preview: %d %s", resp.StatusCode, data)
	}
	var baseline connectorPreview
	if err := json.Unmarshal(data, &baseline); err != nil {
		t.Fatal(err)
	}
	if baseline.SchemaDrift {
		t.Fatal("first preview must establish baseline, not drift")
	}
	health, err := ts.server.checkConnectorHealth(context.Background(), con.ID)
	if err != nil {
		t.Fatal(err)
	}
	if health.HealthStatus != "ok" || health.SchemaDrift {
		t.Fatalf("baseline health: %+v", health)
	}
	if _, err := source.Exec(`ALTER TABLE items ADD COLUMN asset_tag TEXT`); err != nil {
		t.Fatal(err)
	}
	health, err = ts.server.checkConnectorHealth(context.Background(), con.ID)
	if err != nil {
		t.Fatal(err)
	}
	if health.HealthStatus != "drift" || !health.SchemaDrift || health.DriftDetectedAt == "" {
		t.Fatalf("drift health: %+v", health)
	}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/connectors/"+con.ID+"/preview",
		map[string]any{}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("drift preview: %d %s", resp.StatusCode, data)
	}
	var drifted connectorPreview
	if err := json.Unmarshal(data, &drifted); err != nil {
		t.Fatal(err)
	}
	if !drifted.SchemaDrift || drifted.Fingerprint == baseline.Fingerprint {
		t.Fatalf("expected schema drift: %+v", drifted)
	}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/connectors/"+con.ID+"/schema/accept",
		map[string]any{"fingerprint": drifted.Fingerprint}, true)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("accept schema: %d %s", resp.StatusCode, data)
	}
	resp, data = ts.request(t, http.MethodGet, "/api/v1/connectors/"+con.ID, nil, false)
	var accepted store.Connector
	if err := json.Unmarshal(data, &accepted); err != nil {
		t.Fatal(err)
	}
	if accepted.SchemaDrift || accepted.SchemaFingerprint != drifted.Fingerprint {
		t.Fatalf("accepted connector: %+v", accepted)
	}
	health, err = ts.server.checkConnectorHealth(context.Background(), con.ID)
	if err != nil {
		t.Fatal(err)
	}
	if health.HealthStatus != "ok" || health.SchemaDrift || health.DriftDetectedAt != "" {
		t.Fatalf("accepted health: %+v", health)
	}
}

func TestNotificationWebhookAndConnectorAlerts(t *testing.T) {
	ts, st := newTestServer(t)
	events := make(chan map[string]any, 10)
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)
		events <- payload
		w.WriteHeader(http.StatusNoContent)
	}))
	defer hook.Close()

	resp, data := ts.request(t, http.MethodPatch, "/api/v1/notifications/settings", map[string]any{
		"enabled": true, "provider": "webhook", "webhookUrl": hook.URL,
		"notifyHealthFailed": true, "notifyDrift": true, "notifyRecovered": true,
	}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("save notifications: %d %s", resp.StatusCode, data)
	}
	resp, data = ts.request(t, http.MethodGet, "/api/v1/notifications/settings", nil, false)
	if resp.StatusCode != http.StatusOK || !bytes.Contains(data, []byte(`"enabled":true`)) ||
		!bytes.Contains(data, []byte(`"hasApiKey":false`)) {
		t.Fatalf("settings: %d %s", resp.StatusCode, data)
	}

	sourcePath := filepath.Join(t.TempDir(), "notify.db")
	source, err := sql.Open("sqlite", "file:"+sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := source.Exec(`CREATE TABLE items(id INTEGER PRIMARY KEY, name TEXT); INSERT INTO items(name) VALUES ('alpha')`); err != nil {
		t.Fatal(err)
	}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/connectors", map[string]any{
		"name": "Notify source", "kind": "sqlite", "path": sourcePath,
		"query": "SELECT * FROM items", "status": "active",
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create connector: %d %s", resp.StatusCode, data)
	}
	var con store.Connector
	if err := json.Unmarshal(data, &con); err != nil {
		t.Fatal(err)
	}
	// Establish baseline without notifying.
	if _, err := ts.server.checkConnectorHealth(context.Background(), con.ID); err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Fatalf("baseline should not notify: %d", len(events))
	}

	// Drift alert.
	if _, err := source.Exec(`ALTER TABLE items ADD COLUMN asset_tag TEXT`); err != nil {
		t.Fatal(err)
	}
	drifted, err := ts.server.checkConnectorHealth(context.Background(), con.ID)
	if err != nil || !drifted.SchemaDrift {
		t.Fatalf("drift health: %v %+v", err, drifted)
	}
	ts.server.processNotifications(context.Background())
	assertNotificationEvent(t, events, "connector.drift")
	if drifted.SchemaFingerprint == "" {
		t.Fatal("missing baseline fingerprint")
	}
	// Force health failure with a valid SELECT that fails at runtime.
	resp, data = ts.request(t, http.MethodPatch, "/api/v1/connectors/"+con.ID, map[string]any{
		"name": "Notify source", "kind": "sqlite", "path": sourcePath,
		"query": "SELECT missing_column FROM items", "status": "active",
	}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("bad query update: %d %s", resp.StatusCode, data)
	}
	failed, err := ts.server.checkConnectorHealth(context.Background(), con.ID)
	if err != nil || failed.HealthStatus != "failed" {
		t.Fatalf("failed health: %v %+v", err, failed)
	}
	ts.server.processNotifications(context.Background())
	assertNotificationEvent(t, events, "connector.health_failed")

	// Fix query -> recovered alert.
	resp, data = ts.request(t, http.MethodPatch, "/api/v1/connectors/"+con.ID, map[string]any{
		"name": "Notify source", "kind": "sqlite", "path": sourcePath,
		"query": "SELECT * FROM items", "status": "active",
	}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("fix query: %d %s", resp.StatusCode, data)
	}
	// Accept the drifted schema so the health check can become ok.
	resp, data = ts.request(t, http.MethodPost, "/api/v1/connectors/"+con.ID+"/preview",
		map[string]any{}, true)
	var current connectorPreview
	if err := json.Unmarshal(data, &current); err != nil {
		t.Fatal(err)
	}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/connectors/"+con.ID+"/schema/accept",
		map[string]any{"fingerprint": current.Fingerprint}, true)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("accept schema: %d %s", resp.StatusCode, data)
	}
	recovered, err := ts.server.checkConnectorHealth(context.Background(), con.ID)
	if err != nil || recovered.HealthStatus != "ok" {
		t.Fatalf("recovered health: %v %+v", err, recovered)
	}
	ts.server.processNotifications(context.Background())
	assertNotificationEvent(t, events, "connector.health_recovered")

	// Outbox should be sent.
	resp, data = ts.request(t, http.MethodGet, "/api/v1/notifications/outbox", nil, false)
	if resp.StatusCode != http.StatusOK || !bytes.Contains(data, []byte(`"status":"sent"`)) {
		t.Fatalf("outbox: %d %s", resp.StatusCode, data)
	}

	// Test notification sends synchronously.
	resp, data = ts.request(t, http.MethodPost, "/api/v1/notifications/test", nil, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("test notification: %d %s", resp.StatusCode, data)
	}
	assertNotificationEvent(t, events, "notification.test")

	// SMTP password is stored encrypted and never returned.
	resp, data = ts.request(t, http.MethodPatch, "/api/v1/notifications/settings", map[string]any{
		"enabled": true, "provider": "smtp", "fromAddress": "alerts@example.com",
		"recipients": "ops@example.com", "smtpHost": "127.0.0.1", "smtpPort": 2525,
		"smtpUsername": "alerts@example.com", "smtpAuth": "password", "smtpTls": "none",
		"smtpPassword": "smtp-secret", "notifyHealthFailed": true,
		"notifyDrift": true, "notifyRecovered": true,
	}, true)
	if resp.StatusCode != http.StatusOK || bytes.Contains(data, []byte("smtp-secret")) ||
		!bytes.Contains(data, []byte(`"hasSmtpPassword":true`)) {
		t.Fatalf("smtp settings: %d %s", resp.StatusCode, data)
	}
	var cipher string
	if err := st.DB().QueryRow(`SELECT COALESCE(smtp_password_cipher,'') FROM notification_settings WHERE id = 1`).Scan(&cipher); err != nil {
		t.Fatal(err)
	}
	if cipher == "" || cipher == "smtp-secret" {
		t.Fatalf("smtp password not encrypted: %q", cipher)
	}

	// OAuth2 client secret + refresh token are encrypted as well.
	resp, data = ts.request(t, http.MethodPatch, "/api/v1/notifications/settings", map[string]any{
		"enabled": true, "provider": "smtp", "fromAddress": "alerts@example.com",
		"recipients": "ops@example.com", "smtpHost": "smtp.office365.com", "smtpPort": 587,
		"smtpUsername": "alerts@example.com", "smtpAuth": "oauth2", "smtpTls": "starttls",
		"oauthProvider": "microsoft", "oauthClientId": "client-id", "oauthTenant": "common",
		"oauthClientSecret": "client-secret", "oauthRefreshToken": "refresh-token",
		"notifyHealthFailed": true, "notifyDrift": true, "notifyRecovered": true,
	}, true)
	if resp.StatusCode != http.StatusOK || bytes.Contains(data, []byte("client-secret")) ||
		!bytes.Contains(data, []byte(`"hasOAuthClientSecret":true`)) ||
		!bytes.Contains(data, []byte(`"hasOAuthRefreshToken":true`)) {
		t.Fatalf("oauth settings: %d %s", resp.StatusCode, data)
	}
}

func assertNotificationEvent(t *testing.T, events <-chan map[string]any, want string) {
	t.Helper()
	select {
	case event := <-events:
		if event["event"] != want {
			t.Fatalf("event = %v, want %s", event["event"], want)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("no notification event %s", want)
	}
}

func TestTemplateFolderTagCRUD(t *testing.T) {
	ts, _ := newTestServer(t)
	resp, data := ts.request(t, http.MethodPost, "/api/v1/template-folders", map[string]any{"name": "Old folder"}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create folder: %d %s", resp.StatusCode, data)
	}
	var folder store.TemplateFolder
	if err := json.Unmarshal(data, &folder); err != nil {
		t.Fatal(err)
	}
	resp, data = ts.request(t, http.MethodPatch, "/api/v1/template-folders/"+folder.ID,
		map[string]any{"name": "Assets", "sortOrder": 2}, true)
	if resp.StatusCode != http.StatusOK || !bytes.Contains(data, []byte(`"name":"Assets"`)) {
		t.Fatalf("rename folder: %d %s", resp.StatusCode, data)
	}

	resp, data = ts.request(t, http.MethodPost, "/api/v1/templates", map[string]any{
		"name": "Tagged label", "folderId": folder.ID, "tags": []string{"IT"},
		"content": json.RawMessage(`{"schemaVersion":2,"name":"tagged","elements":[]}`),
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create template: %d %s", resp.StatusCode, data)
	}
	var tpl store.TemplateSummary
	if err := json.Unmarshal(data, &tpl); err != nil {
		t.Fatal(err)
	}
	resp, data = ts.request(t, http.MethodGet, "/api/v1/template-tags", nil, false)
	var tagList struct {
		Items []store.TemplateTag `json:"items"`
	}
	if err := json.Unmarshal(data, &tagList); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || len(tagList.Items) != 1 || tagList.Items[0].Count != 1 {
		t.Fatalf("tags: %d %+v", resp.StatusCode, tagList)
	}
	tagID := tagList.Items[0].ID
	resp, data = ts.request(t, http.MethodPatch, "/api/v1/template-tags/"+tagID, map[string]any{"name": "Assets tag"}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("rename tag: %d %s", resp.StatusCode, data)
	}
	resp, data = ts.request(t, http.MethodGet, "/api/v1/templates/"+tpl.ID, nil, false)
	if resp.StatusCode != http.StatusOK || !bytes.Contains(data, []byte("Assets tag")) {
		t.Fatalf("template tag after rename: %d %s", resp.StatusCode, data)
	}
	resp, data = ts.request(t, http.MethodGet, "/api/v1/templates?tag=Assets%20tag", nil, false)
	if resp.StatusCode != http.StatusOK || !bytes.Contains(data, []byte(tpl.ID)) {
		t.Fatalf("tag search after rename: %d %s", resp.StatusCode, data)
	}
	resp, data = ts.request(t, http.MethodDelete, "/api/v1/template-tags/"+tagID, nil, true)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete tag: %d %s", resp.StatusCode, data)
	}
	resp, data = ts.request(t, http.MethodGet, "/api/v1/templates/"+tpl.ID, nil, false)
	if bytes.Contains(data, []byte("Assets tag")) {
		t.Fatalf("tag remained after delete: %s", data)
	}
	resp, data = ts.request(t, http.MethodDelete, "/api/v1/template-folders/"+folder.ID, nil, true)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("non-empty folder delete should conflict: %d %s", resp.StatusCode, data)
	}
}

func TestValidateTemplateEndpoint(t *testing.T) {
	ts, _ := newTestServer(t)
	content := json.RawMessage(`{"schemaVersion":2,"name":"validate","size":{"widthMm":50,"heightMm":30},"elements":[
		{"id":"t","type":"text","x":1,"y":1,"w":8,"h":3,"text":"Hi {{name}}","style":{"fontSizePt":20}},
		{"id":"b","type":"barcode","x":1,"y":8,"w":40,"h":12,"barcode":{"symbology":"ean13","data":"123"}}
	]}`)
	resp, data := ts.request(t, http.MethodPost, "/api/v1/templates", map[string]any{
		"name": "Validate", "content": content,
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create template: %d %s", resp.StatusCode, data)
	}
	var tpl store.TemplateSummary
	if err := json.Unmarshal(data, &tpl); err != nil {
		t.Fatal(err)
	}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/templates/"+tpl.ID+"/validate", map[string]any{
		"content": content, "data": map[string]any{"other": "x"}, "index": 0,
	}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("validate: %d %s", resp.StatusCode, data)
	}
	for _, want := range []string{"field_missing", "text_overflow", "barcode_invalid"} {
		if !bytes.Contains(data, []byte(want)) {
			t.Fatalf("missing %s in %s", want, data)
		}
	}
	// Without content the endpoint validates the stored draft.
	resp, data = ts.request(t, http.MethodPost, "/api/v1/templates/"+tpl.ID+"/validate", map[string]any{}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("validate draft: %d %s", resp.StatusCode, data)
	}
	var result struct {
		Issues []struct {
			Code string `json:"code"`
		} `json:"issues"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Issues) == 0 {
		t.Fatalf("expected draft validation issues: %s", data)
	}
}

func TestPagePreviewAndMediaExport(t *testing.T) {
	ts, _ := newTestServer(t)
	content := json.RawMessage(`{"schemaVersion":2,"name":"Media Export","size":{"widthMm":50,"heightMm":30},"dpi":203,"layout":{"media":"custom","mediaWidthMm":120,"mediaHeightMm":80,"columns":2,"rows":2,"gapXmm":2,"gapYmm":2},"elements":[{"id":"t","type":"text","x":3,"y":3,"w":40,"h":8,"text":"SLD-000123","style":{"fontSizePt":10}}]}`)
	resp, data := ts.request(t, http.MethodPost, "/api/v1/templates", map[string]any{
		"name": "Media Export", "content": content,
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create template: %d %s", resp.StatusCode, data)
	}
	var tpl store.TemplateSummary
	if err := json.Unmarshal(data, &tpl); err != nil {
		t.Fatal(err)
	}
	body := map[string]any{"content": content, "data": map[string]any{}, "index": 0, "dpi": 203}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/templates/"+tpl.ID+"/page-preview", body, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("page preview: %d %s", resp.StatusCode, data)
	}
	var preview struct {
		DataURL string `json:"dataUrl"`
		Columns int    `json:"columns"`
		Rows    int    `json:"rows"`
	}
	if err := json.Unmarshal(data, &preview); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(preview.DataURL, "data:image/png;base64,") || preview.Columns != 2 || preview.Rows != 2 {
		t.Fatalf("unexpected preview: %s", data)
	}

	formats := []struct {
		format string
		mime   string
		magic  []byte
	}{
		{"png", "image/png", []byte{0x89, 'P', 'N', 'G'}},
		{"jpeg", "image/jpeg", []byte{0xFF, 0xD8}},
		{"pdf", "application/pdf", []byte("%PDF")},
	}
	for _, tc := range formats {
		body["format"] = tc.format
		resp, data = ts.request(t, http.MethodPost, "/api/v1/templates/"+tpl.ID+"/export-media", body, true)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("export %s: %d %s", tc.format, resp.StatusCode, data)
		}
		if got := resp.Header.Get("Content-Type"); got != tc.mime {
			t.Fatalf("export %s content-type = %q", tc.format, got)
		}
		if !bytes.HasPrefix(data, tc.magic) {
			t.Fatalf("export %s does not start with %q", tc.format, tc.magic)
		}
	}
}

func TestImportPrinterCode(t *testing.T) {
	ts, _ := newTestServer(t)
	code := "SIZE 60 mm,40 mm\nGAP 2 mm,0\nCLS\nTEXT 20,20,\"0\",0,1,1,\"Hello, TSPL\"\nBARCODE 20,60,\"128\",50,1,0,2,2,\"ABC123\"\nBOX 10,10,460,300,2"
	resp, data := ts.request(t, http.MethodPost, "/api/v1/templates/import-printer-code", map[string]any{
		"code": code, "format": "tspl", "name": "Imported from printer code",
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("import printer code: %d %s", resp.StatusCode, data)
	}
	var result struct {
		Template store.TemplateSummary `json:"template"`
		Format   string                `json:"format"`
		Warnings []string              `json:"warnings"`
		Content  struct {
			Elements []struct {
				Type string `json:"type"`
			} `json:"elements"`
		} `json:"content"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	if result.Template.ID == "" || result.Format != "tspl" || len(result.Content.Elements) == 0 {
		t.Fatalf("unexpected import result: %s", data)
	}
	resp, data = ts.request(t, http.MethodGet, "/api/v1/templates/"+result.Template.ID+"/draft", nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("imported draft: %d %s", resp.StatusCode, data)
	}
	if !bytes.Contains(data, []byte(`"elements"`)) {
		t.Fatalf("imported draft has no elements: %s", data)
	}
}

func TestPagePreviewInlinesAssetURLs(t *testing.T) {
	ts, _ := newTestServer(t)
	content := map[string]any{
		"schemaVersion": 2, "name": "Asset Preview",
		"size": map[string]any{"widthMm": 40, "heightMm": 30}, "dpi": 203,
		"elements": []any{},
	}
	resp, data := ts.request(t, http.MethodPost, "/api/v1/templates", map[string]any{
		"name": "Asset Preview", "content": content,
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create template: %d %s", resp.StatusCode, data)
	}
	var tpl store.TemplateSummary
	if err := json.Unmarshal(data, &tpl); err != nil {
		t.Fatal(err)
	}

	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.RGBA{R: 220, G: 30, B: 30, A: 255})
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	var upload bytes.Buffer
	mw := multipart.NewWriter(&upload)
	part, _ := mw.CreateFormFile("file", "asset.png")
	_, _ = part.Write(pngBuf.Bytes())
	_ = mw.Close()
	req, _ := http.NewRequest(http.MethodPost, ts.url+"/api/v1/templates/"+tpl.ID+"/assets", &upload)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-CSRF-Token", ts.csrf)
	assetResp, err := ts.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer assetResp.Body.Close()
	raw, _ := io.ReadAll(assetResp.Body)
	if assetResp.StatusCode != http.StatusCreated {
		t.Fatalf("asset upload: %d %s", assetResp.StatusCode, raw)
	}
	var asset assetResponse
	if err := json.Unmarshal(raw, &asset); err != nil {
		t.Fatal(err)
	}

	content["elements"] = []any{map[string]any{
		"id": "img", "type": "image", "x": 2, "y": 2, "w": 20, "h": 20, "src": asset.URL,
		"style": map[string]any{"imageFit": "contain"},
	}}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/templates/"+tpl.ID+"/page-preview", map[string]any{
		"content": content, "data": map[string]any{}, "index": 0, "dpi": 203,
	}, true)
	if resp.StatusCode != http.StatusOK || !bytes.Contains(data, []byte("data:image/png;base64,")) {
		t.Fatalf("page preview with asset: %d %s", resp.StatusCode, data)
	}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/templates/"+tpl.ID+"/export-media", map[string]any{
		"content": content, "data": map[string]any{}, "index": 0, "dpi": 203, "format": "png",
	}, true)
	if resp.StatusCode != http.StatusOK || !bytes.HasPrefix(data, []byte{0x89, 'P', 'N', 'G'}) {
		t.Fatalf("export with asset: %d %s", resp.StatusCode, data)
	}
}

func TestTemplateFolderScopeIsolation(t *testing.T) {
	ts, _ := newTestServer(t)
	content := json.RawMessage(`{"schemaVersion":2,"name":"scope","size":{"widthMm":50,"heightMm":30},"elements":[]}`)
	mkFolder := func(name string) store.TemplateFolder {
		resp, data := ts.request(t, http.MethodPost, "/api/v1/template-folders", map[string]any{"name": name}, true)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("create folder %s: %d %s", name, resp.StatusCode, data)
		}
		var f store.TemplateFolder
		if err := json.Unmarshal(data, &f); err != nil {
			t.Fatal(err)
		}
		return f
	}
	mkTemplate := func(name string, folder store.TemplateFolder) store.TemplateSummary {
		resp, data := ts.request(t, http.MethodPost, "/api/v1/templates", map[string]any{
			"name": name, "folderId": folder.ID, "content": content,
		}, true)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("create template %s: %d %s", name, resp.StatusCode, data)
		}
		var tpl store.TemplateSummary
		if err := json.Unmarshal(data, &tpl); err != nil {
			t.Fatal(err)
		}
		return tpl
	}
	folderA := mkFolder("Department A")
	folderB := mkFolder("Department B")
	tplA := mkTemplate("Label A", folderA)
	tplB := mkTemplate("Label B", folderB)

	resp, data := ts.request(t, http.MethodPost, "/api/v1/users", map[string]any{
		"username": "opscope", "displayName": "Operator Scope", "password": "Operator!234567",
		"roles": []string{"operator"}, "primaryRole": "operator",
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create operator: %d %s", resp.StatusCode, data)
	}
	var op store.User
	if err := json.Unmarshal(data, &op); err != nil {
		t.Fatal(err)
	}
	resp, data = ts.request(t, http.MethodPut, "/api/v1/template-folders/"+folderA.ID+"/access",
		map[string]any{"userIds": []string{op.ID}}, true)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("set folder access: %d %s", resp.StatusCode, data)
	}

	ts.login(t, "opscope", "Operator!234567")
	resp, data = ts.request(t, http.MethodGet, "/api/v1/templates", nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list templates: %d %s", resp.StatusCode, data)
	}
	var list struct {
		Items []store.TemplateSummary `json:"items"`
	}
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 1 || list.Items[0].ID != tplA.ID {
		t.Fatalf("scoped template list = %+v, want only %s", list.Items, tplA.ID)
	}
	resp, data = ts.request(t, http.MethodGet, "/api/v1/templates/"+tplB.ID, nil, false)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("hidden template should be 404, got %d %s", resp.StatusCode, data)
	}
	resp, data = ts.request(t, http.MethodGet, "/api/v1/template-folders", nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list folders: %d %s", resp.StatusCode, data)
	}
	var folders struct {
		Items []store.TemplateFolder `json:"items"`
	}
	if err := json.Unmarshal(data, &folders); err != nil {
		t.Fatal(err)
	}
	if len(folders.Items) != 1 || folders.Items[0].ID != folderA.ID {
		t.Fatalf("scoped folders = %+v, want only %s", folders.Items, folderA.ID)
	}
}

func TestDeleteTemplateEndpoint(t *testing.T) {
	ts, _ := newTestServer(t)
	content := json.RawMessage(`{"schemaVersion":2,"name":"delete","size":{"widthMm":50,"heightMm":30},"elements":[]}`)
	resp, data := ts.request(t, http.MethodPost, "/api/v1/templates", map[string]any{
		"name": "Delete Me", "content": content,
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create template: %d %s", resp.StatusCode, data)
	}
	var tpl store.TemplateSummary
	if err := json.Unmarshal(data, &tpl); err != nil {
		t.Fatal(err)
	}
	resp, data = ts.request(t, http.MethodDelete, "/api/v1/templates/"+tpl.ID, nil, true)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete template: %d %s", resp.StatusCode, data)
	}
	resp, data = ts.request(t, http.MethodGet, "/api/v1/templates/"+tpl.ID, nil, false)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("deleted template should be 404, got %d %s", resp.StatusCode, data)
	}
}

func TestConnectorFileUploadAndPreview(t *testing.T) {
	ts, _ := newTestServer(t)
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, _ := mw.CreateFormFile("file", "data.csv")
	_, _ = part.Write([]byte("id,name,qty\n1,Widget,10\n2,Bolt,007\n"))
	_ = mw.Close()
	req, _ := http.NewRequest(http.MethodPost, ts.url+"/api/v1/connectors/files", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-CSRF-Token", ts.csrf)
	resp, err := ts.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("upload connector file: %d %s", resp.StatusCode, raw)
	}
	var file connectorFileResponse
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if file.Path == "" || file.MIME != "text/csv" {
		t.Fatalf("unexpected upload response: %+v", file)
	}
	resp, data := ts.request(t, http.MethodPost, "/api/v1/connectors", map[string]any{
		"name": "CSV source", "kind": "csv", "path": file.Path, "status": "active",
		"options": map[string]any{"fileName": file.Name, "delimiter": ","},
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create csv connector: %d %s", resp.StatusCode, data)
	}
	var con store.Connector
	if err := json.Unmarshal(data, &con); err != nil {
		t.Fatal(err)
	}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/connectors/"+con.ID+"/preview",
		map[string]any{"query": "", "limit": 10}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("preview csv connector: %d %s", resp.StatusCode, data)
	}
	var preview struct {
		RowCount int              `json:"rowCount"`
		Rows     []map[string]any `json:"rows"`
	}
	if err := json.Unmarshal(data, &preview); err != nil {
		t.Fatal(err)
	}
	if preview.RowCount != 2 || preview.Rows[1]["qty"] != "007" {
		t.Fatalf("unexpected csv preview: %s", data)
	}
}

func TestPrinterDepartmentScope(t *testing.T) {
	ts, _ := newTestServer(t)
	mkFolder := func(name string) store.TemplateFolder {
		resp, data := ts.request(t, http.MethodPost, "/api/v1/template-folders", map[string]any{"name": name}, true)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("create folder %s: %d %s", name, resp.StatusCode, data)
		}
		var f store.TemplateFolder
		if err := json.Unmarshal(data, &f); err != nil {
			t.Fatal(err)
		}
		return f
	}
	folderA := mkFolder("Print Department A")
	folderB := mkFolder("Print Department B")
	mkPrinter := func(name string, folder store.TemplateFolder) store.Printer {
		resp, data := ts.request(t, http.MethodPost, "/api/v1/printers", map[string]any{
			"name": name, "address": "192.168.1.50:9100", "protocol": "zpl",
			"dpi": 203, "enabled": true, "folderId": folder.ID,
		}, true)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("create printer %s: %d %s", name, resp.StatusCode, data)
		}
		var p store.Printer
		if err := json.Unmarshal(data, &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	printerA := mkPrinter("Dept A printer", folderA)
	mkPrinter("Dept B printer", folderB)

	resp, data := ts.request(t, http.MethodPost, "/api/v1/users", map[string]any{
		"username": "prnscope", "displayName": "Printer Scope", "password": "Operator!234567",
		"roles": []string{"operator"}, "primaryRole": "operator",
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create operator: %d %s", resp.StatusCode, data)
	}
	var op store.User
	if err := json.Unmarshal(data, &op); err != nil {
		t.Fatal(err)
	}
	resp, data = ts.request(t, http.MethodPut, "/api/v1/template-folders/"+folderA.ID+"/access",
		map[string]any{"userIds": []string{op.ID}}, true)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("set folder access: %d %s", resp.StatusCode, data)
	}

	ts.login(t, "prnscope", "Operator!234567")
	resp, data = ts.request(t, http.MethodGet, "/api/v1/printers", nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list printers: %d %s", resp.StatusCode, data)
	}
	var list struct {
		Items []store.Printer `json:"items"`
	}
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 1 || list.Items[0].ID != printerA.ID {
		t.Fatalf("scoped printers = %+v, want only %s", list.Items, printerA.ID)
	}
}

func TestNotificationProfileCRUDAndTest(t *testing.T) {
	ts, _ := newTestServer(t)
	resp, data := ts.request(t, http.MethodPatch, "/api/v1/notifications/settings", map[string]any{
		"enabled": true, "provider": "webhook", "webhookUrl": "http://example.invalid/hook",
		"recipients": "fallback@example.com", "notifyHealthFailed": true,
		"notifyDrift": true, "notifyRecovered": true,
	}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("save notification settings: %d %s", resp.StatusCode, data)
	}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/notifications/profiles", map[string]any{
		"name": "IT operations", "enabled": true, "recipients": "it@example.com",
		"events": []string{"connector.health_failed"}, "subjectTemplate": "ALERT {{event}}",
		"bodyTemplate": "{{body}}",
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create profile: %d %s", resp.StatusCode, data)
	}
	var profile store.NotificationProfile
	if err := json.Unmarshal(data, &profile); err != nil {
		t.Fatal(err)
	}
	resp, data = ts.request(t, http.MethodGet, "/api/v1/notifications/profiles", nil, false)
	if resp.StatusCode != http.StatusOK || !bytes.Contains(data, []byte("IT operations")) {
		t.Fatalf("list profiles: %d %s", resp.StatusCode, data)
	}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/notifications/profiles/"+profile.ID+"/test", nil, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("test profile: %d %s", resp.StatusCode, data)
	}
	resp, data = ts.request(t, http.MethodGet, "/api/v1/notifications/outbox", nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("outbox: %d %s", resp.StatusCode, data)
	}
	var outbox struct {
		Items []store.NotificationOutbox `json:"items"`
	}
	if err := json.Unmarshal(data, &outbox); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range outbox.Items {
		if item.ProfileID == profile.ID && item.Recipients == "it@example.com" {
			found = true
		}
	}
	if !found {
		t.Fatalf("profile test not routed: %s", data)
	}
	resp, data = ts.request(t, http.MethodDelete, "/api/v1/notifications/profiles/"+profile.ID, nil, true)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete profile: %d %s", resp.StatusCode, data)
	}
}

func TestNotificationWebhookAuthSettings(t *testing.T) {
	ts, _ := newTestServer(t)
	resp, data := ts.request(t, http.MethodPatch, "/api/v1/notifications/settings", map[string]any{
		"enabled": true, "provider": "webhook", "webhookUrl": "https://hooks.example.com/sld",
		"webhookAuth": "bearer", "webhookSecret": "tok-123",
		"webhookHmacSecret": "hmac-123", "webhookHmacHeader": "X-SLD-Signature",
		"notifyHealthFailed": true, "notifyDrift": true, "notifyRecovered": true,
	}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("save webhook auth: %d %s", resp.StatusCode, data)
	}
	var settings struct {
		WebhookAuth          string `json:"webhookAuth"`
		HasWebhookSecret     bool   `json:"hasWebhookSecret"`
		HasWebhookHMACSecret bool   `json:"hasWebhookHmacSecret"`
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatal(err)
	}
	if settings.WebhookAuth != "bearer" || !settings.HasWebhookSecret || !settings.HasWebhookHMACSecret {
		t.Fatalf("webhook auth not saved: %s", data)
	}
	resp, data = ts.request(t, http.MethodPatch, "/api/v1/notifications/settings", map[string]any{
		"enabled": true, "provider": "webhook", "webhookUrl": "https://hooks.example.com/sld",
		"webhookAuth": "none", "clearWebhookSecret": true, "clearWebhookHmacSecret": true,
		"notifyHealthFailed": true, "notifyDrift": true, "notifyRecovered": true,
	}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("clear webhook auth: %d %s", resp.StatusCode, data)
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatal(err)
	}
	if settings.HasWebhookSecret || settings.HasWebhookHMACSecret {
		t.Fatalf("webhook secrets should be cleared: %s", data)
	}
}

func TestAuditListAndExport(t *testing.T) {
	ts, _ := newTestServer(t)
	// Generate a few audit-worthy events.
	resp, data := ts.request(t, http.MethodPost, "/api/v1/template-folders", map[string]any{"name": "Audit Dept"}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create folder: %d %s", resp.StatusCode, data)
	}
	resp, data = ts.request(t, http.MethodGet, "/api/v1/audit?limit=20", nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list audit: %d %s", resp.StatusCode, data)
	}
	var list struct {
		Items []store.AuditRecord `json:"items"`
		Total int                 `json:"total"`
	}
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatal(err)
	}
	if list.Total == 0 || len(list.Items) == 0 || list.Items[0].EventHash == "" {
		t.Fatalf("unexpected audit list: %s", data)
	}
	resp, data = ts.request(t, http.MethodGet, "/api/v1/audit?action=template.&limit=20", nil, false)
	if resp.StatusCode != http.StatusOK || !bytes.Contains(data, []byte("template.")) {
		t.Fatalf("filtered audit: %d %s", resp.StatusCode, data)
	}
	resp, data = ts.request(t, http.MethodGet, "/api/v1/audit/export?action=template.", nil, false)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "application/x-ndjson; charset=utf-8" {
		t.Fatalf("export audit: %d %s %s", resp.StatusCode, resp.Header.Get("Content-Type"), data)
	}
	if !bytes.Contains(data, []byte(`"action":"template.`)) {
		t.Fatalf("export missing template audit: %s", data)
	}
}
