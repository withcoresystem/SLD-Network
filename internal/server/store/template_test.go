package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"testing"
)

func testTemplateUser(t *testing.T, st *Store) User {
	t.Helper()
	u, err := st.CreateUser(context.Background(), CreateUserInput{
		Username: "designer", PasswordHash: "x", Roles: []string{"designer"}, PrimaryRole: "designer",
	}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestTemplateDraftPublishSearch(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	user := testTemplateUser(t, st)
	folder, err := st.CreateTemplateFolder(ctx, "IT Assets", "", "", user.ID, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	content := json.RawMessage(`{"schemaVersion":2,"name":"asset","elements":[]}`)
	tpl, err := st.CreateTemplate(ctx, "IT Asset Tag", "Asset label for warehouse",
		folder.ID, "", []string{"it", "asset"}, content, user.ID, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if tpl.DraftRevision != 1 || tpl.LatestVersion != 0 {
		t.Fatalf("unexpected template: %+v", tpl)
	}
	list, err := st.ListTemplates(ctx, TemplateFilter{UserID: user.ID, Query: "asset"})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != tpl.ID {
		t.Fatalf("search result: %+v", list)
	}
	list, err = st.ListTemplates(ctx, TemplateFilter{UserID: user.ID, Tag: "it"})
	if err != nil || len(list) != 1 {
		t.Fatalf("tag filter: %v %+v", err, list)
	}
	draft, err := st.GetDraft(ctx, tpl.ID)
	if err != nil || draft.Revision != 1 {
		t.Fatalf("draft: %v %+v", err, draft)
	}
	next := json.RawMessage(`{"schemaVersion":2,"name":"asset-v2","elements":[]}`)
	draft, err = st.SaveDraft(ctx, tpl.ID, next, 0, 1, user.ID)
	if err != nil || draft.Revision != 2 {
		t.Fatalf("save draft: %v %+v", err, draft)
	}
	if _, err := st.SaveDraft(ctx, tpl.ID, next, 0, 1, user.ID); !errors.Is(err, ErrRevisionConflict) {
		t.Fatalf("expected revision conflict, got %v", err)
	}
	v1, err := st.PublishDraft(ctx, tpl.ID, "first", user.ID, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if v1.Version != 1 || v1.ContentHash == "" {
		t.Fatalf("version: %+v", v1)
	}
	published, err := st.GetTemplate(ctx, tpl.ID, user.ID)
	if err != nil || published.LatestVersion != 1 || published.Status != "published" {
		t.Fatalf("published: %v %+v", err, published)
	}
	if _, err := st.GetDraft(ctx, tpl.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("draft should be deleted, got %v", err)
	}
	if _, err := st.SaveDraft(ctx, tpl.ID, next, 1, 0, user.ID); err != nil {
		t.Fatal(err)
	}
	v2, err := st.PublishDraft(ctx, tpl.ID, "second", user.ID, "127.0.0.1")
	if err != nil || v2.Version != 2 {
		t.Fatalf("version 2: %v %+v", err, v2)
	}
	versions, err := st.ListTemplateVersions(ctx, tpl.ID)
	if err != nil || len(versions) != 2 || versions[0].Version != 2 {
		t.Fatalf("versions: %v %+v", err, versions)
	}
	if err := st.SetFavorite(ctx, user.ID, tpl.ID, true); err != nil {
		t.Fatal(err)
	}
	favs, err := st.ListTemplates(ctx, TemplateFilter{UserID: user.ID, Favorite: true})
	if err != nil || len(favs) != 1 {
		t.Fatalf("favorites: %v %+v", err, favs)
	}
	if err := st.RecordRecent(ctx, user.ID, tpl.ID); err != nil {
		t.Fatal(err)
	}
	recent, err := st.ListRecentTemplates(ctx, user.ID, 10)
	if err != nil || len(recent) != 1 {
		t.Fatalf("recent: %v %+v", err, recent)
	}
}
