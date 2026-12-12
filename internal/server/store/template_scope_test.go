package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"testing"
)

func TestUserTemplateFolderScopeIncludesChildren(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	designer := testTemplateUser(t, st)
	operator, err := st.CreateUser(ctx, CreateUserInput{
		Username: "dept-op", PasswordHash: "x", Roles: []string{"operator"}, PrimaryRole: "operator",
	}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	root, err := st.CreateTemplateFolder(ctx, "Department", "", "", designer.ID, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	child, err := st.CreateTemplateFolder(ctx, "Line 1", root.ID, "", designer.ID, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	other, err := st.CreateTemplateFolder(ctx, "Other", "", "", designer.ID, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	content := json.RawMessage(`{"schemaVersion":2,"name":"scope","elements":[]}`)
	inside, err := st.CreateTemplate(ctx, "Inside", "", child.ID, "", nil, content, designer.ID, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateTemplate(ctx, "Outside", "", other.ID, "", nil, content, designer.ID, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetTemplateFolderAccess(ctx, root.ID, []string{operator.ID}, designer.ID, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	allowed, restricted, err := st.UserTemplateFolderScope(ctx, operator.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !restricted || len(allowed) != 2 {
		t.Fatalf("scope = %v restricted=%v, want root + child", allowed, restricted)
	}
	list, err := st.ListTemplates(ctx, TemplateFilter{UserID: operator.ID, Restricted: true, AllowedFolderIDs: allowed})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != inside.ID {
		t.Fatalf("scoped list = %+v, want only %s", list, inside.ID)
	}
	users, err := st.TemplateFolderAccess(ctx, root.ID)
	if err != nil || len(users) != 1 || users[0] != operator.ID {
		t.Fatalf("folder access = %v, %v", users, err)
	}

	// A user with no scopes stays unrestricted.
	if _, restricted, err := st.UserTemplateFolderScope(ctx, designer.ID); err != nil || restricted {
		t.Fatalf("designer should be unrestricted: restricted=%v err=%v", restricted, err)
	}

	if err := st.DeleteTemplate(ctx, inside.ID, designer.ID, "127.0.0.1"); err != nil {
		t.Fatalf("delete template: %v", err)
	}
	if _, err := st.GetTemplate(ctx, inside.ID, ""); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("deleted template still exists: %v", err)
	}
}
