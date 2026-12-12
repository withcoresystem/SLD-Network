package store

import (
	"context"
	"testing"
)

func TestAgentDepartmentScope(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	user := testTemplateUser(t, st)
	folderA, err := st.CreateTemplateFolder(ctx, "Agent Dept A", "", "", user.ID, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	folderB, err := st.CreateTemplateFolder(ctx, "Agent Dept B", "", "", user.ID, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	a, _, err := st.CreateAgent(ctx, CreateAgentInput{Name: "Agent A", FolderID: folderA.ID}, user.ID, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.CreateAgent(ctx, CreateAgentInput{Name: "Agent B", FolderID: folderB.ID}, user.ID, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	operator, err := st.CreateUser(ctx, CreateUserInput{
		Username: "agent-scope-op", PasswordHash: "x", Roles: []string{"operator"}, PrimaryRole: "operator",
	}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetTemplateFolderAccess(ctx, folderA.ID, []string{operator.ID}, user.ID, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	allowed, restricted, err := st.UserTemplateFolderScope(ctx, operator.ID)
	if err != nil || !restricted {
		t.Fatalf("scope: %v %v", restricted, err)
	}
	agents, err := st.ListAgentsScoped(ctx, allowed, restricted)
	if err != nil {
		t.Fatal(err)
	}
	if len(agents) != 1 || agents[0].ID != a.ID || agents[0].FolderID != folderA.ID {
		t.Fatalf("scoped agents = %+v, want only %s", agents, a.ID)
	}
}

func TestAgentOperatingHoursAndOfflineMarker(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	user := testTemplateUser(t, st)
	alerts := true
	agent, _, err := st.CreateAgent(ctx, CreateAgentInput{
		Name: "Shift agent", OperatingStart: "08:00", OperatingEnd: "17:00",
		OperatingDays: []int{1, 2, 3, 4, 5}, OfflineAlerts: &alerts, HeartbeatSeconds: 30,
	}, user.ID, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if agent.OperatingStart != "08:00" || len(agent.OperatingDays) != 5 || !agent.OfflineAlerts || agent.HeartbeatSeconds != 30 {
		t.Fatalf("operating hours not stored: %+v", agent)
	}
	if err := st.MarkAgentOfflineAlerted(ctx, agent.ID); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetAgent(ctx, agent.ID)
	if err != nil || got.LastOfflineAlertAt == "" {
		t.Fatalf("offline marker: %v %+v", err, got)
	}
	if _, err := st.HeartbeatAgent(ctx, agent.ID, "linux", "host1", "1.0", 30); err != nil {
		t.Fatal(err)
	}
	got, _ = st.GetAgent(ctx, agent.ID)
	if got.LastOfflineAlertAt != "" || got.HeartbeatSeconds != 30 {
		t.Fatalf("heartbeat should clear offline marker and keep interval: %+v", got)
	}
	off := false
	updated, err := st.UpdateAgent(ctx, agent.ID, CreateAgentInput{
		Name: "Shift agent updated", OperatingStart: "22:00", OperatingEnd: "06:00",
		OperatingDays: []int{0, 6}, OfflineAlerts: &off,
	}, user.ID, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "Shift agent updated" || updated.OperatingStart != "22:00" || updated.OfflineAlerts {
		t.Fatalf("agent update failed: %+v", updated)
	}
}
