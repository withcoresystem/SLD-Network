package api

import (
	"testing"
	"time"

	"github.com/withcoresystem/sld-network/internal/server/store"
)

func TestAgentOperatingHours(t *testing.T) {
	agent := store.Agent{
		OperatingStart: "08:00", OperatingEnd: "17:00",
		OperatingDays: []int{1, 2, 3, 4, 5},
	}
	monday10 := time.Date(2026, 12, 7, 10, 0, 0, 0, time.Local)
	monday18 := time.Date(2026, 12, 7, 18, 0, 0, 0, time.Local)
	saturday10 := time.Date(2026, 12, 12, 10, 0, 0, 0, time.Local)
	if !agentOperatingHoursActive(agent, monday10) {
		t.Fatal("Monday 10:00 should be inside operating hours")
	}
	if agentOperatingHoursActive(agent, monday18) {
		t.Fatal("Monday 18:00 should be outside operating hours")
	}
	if agentOperatingHoursActive(agent, saturday10) {
		t.Fatal("Saturday should be outside Monday-Friday operating days")
	}
	agent.OperatingStart = "22:00"
	agent.OperatingEnd = "06:00"
	agent.OperatingDays = nil
	if !agentOperatingHoursActive(agent, time.Date(2026, 12, 7, 23, 0, 0, 0, time.Local)) {
		t.Fatal("23:00 should be inside overnight window")
	}
	if !agentOperatingHoursActive(agent, time.Date(2026, 12, 7, 5, 0, 0, 0, time.Local)) {
		t.Fatal("05:00 should be inside overnight window")
	}
	if agentOperatingHoursActive(agent, time.Date(2026, 12, 7, 12, 0, 0, 0, time.Local)) {
		t.Fatal("12:00 should be outside overnight window")
	}
	agent.OperatingStart = ""
	agent.OperatingEnd = ""
	if !agentOperatingHoursActive(agent, time.Date(2026, 12, 7, 12, 0, 0, 0, time.Local)) {
		t.Fatal("empty operating hours should mean all day")
	}
}
