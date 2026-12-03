package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWriteJSONAtomicAndRead(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "todos.json")

	want := []TodoItem{
		{ID: "1", Text: "Rapikan workspace", Done: false, Priority: "high", CreatedAt: "2026-11-28T10:00:00Z"},
	}
	if err := writeJSONAtomic(path, want); err != nil {
		t.Fatalf("writeJSONAtomic failed: %v", err)
	}

	var got []TodoItem
	if err := readJSON(path, &got); err != nil {
		t.Fatalf("readJSON failed: %v", err)
	}
	if len(got) != 1 || got[0].Text != want[0].Text || got[0].Priority != "high" {
		t.Fatalf("unexpected data: %+v", got)
	}
}

func TestParseICSAndRRule(t *testing.T) {
	ics := strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"BEGIN:VEVENT",
		"UID:evt-allday",
		"SUMMARY:Libur\\, Nasional",
		"DTSTART;VALUE=DATE:20261128",
		"DTEND;VALUE=DATE:20261129",
		"END:VEVENT",
		"BEGIN:VEVENT",
		"UID:evt-weekly",
		"SUMMARY:Standup Tim",
		"LOCATION:Google Meet",
		"DTSTART:20261123T090000",
		"DTEND:20261123T093000",
		"RRULE:FREQ=WEEKLY;BYDAY=MO,WE,FR;COUNT=4",
		"END:VEVENT",
		"BEGIN:VEVENT",
		"UID:evt-folded",
		"SUMMARY:Meeting Panjang ",
		" Sekali",
		"DTSTART:20261130T140000Z",
		"DTEND:20261130T150000Z",
		"END:VEVENT",
		"END:VCALENDAR",
	}, "\r\n")

	winStart := time.Date(2026, 11, 20, 0, 0, 0, 0, time.Local)
	winEnd := time.Date(2026, 12, 10, 23, 59, 59, 0, time.Local)
	src := CalendarSource{ID: "c1", Name: "Kerja", Color: "#e26d52"}

	events := parseICS(strings.NewReader(ics), src, winStart, winEnd)
	if len(events) != 6 {
		t.Fatalf("expected 6 events (1 all-day + 4 weekly + 1 folded), got %d: %+v", len(events), events)
	}
	if events[0].Title != "Libur, Nasional" || !events[0].AllDay {
		t.Fatalf("unexpected first event: %+v", events[0])
	}
	if events[1].Location != "Google Meet" {
		t.Fatalf("expected location Google Meet, got %q", events[1].Location)
	}
	if events[5].Title != "Meeting Panjang Sekali" {
		t.Fatalf("expected unfolded summary, got %q", events[5].Title)
	}
}

func TestAPIRoutesCRUD(t *testing.T) {
	dir := t.TempDir()
	srv := &Server{
		exeDir:     dir,
		dataDir:    dir,
		syncErrors: make(map[string]string),
		httpClient: &http.Client{Timeout: 2 * time.Second},
	}
	srv.loadAllData()
	mux := srv.routes()

	// 1. GET /api/state
	req := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/state status = %d", rec.Code)
	}
	var st StateResponse
	if err := json.NewDecoder(rec.Body).Decode(&st); err != nil {
		t.Fatalf("decode state: %v", err)
	}

	// 2. PUT /api/todos
	todosPayload := `[{"id":"x1","text":"Test task","done":true,"priority":"low","createdAt":"2026-11-28T10:00:00Z"}]`
	req = httptest.NewRequest(http.MethodPut, "/api/todos", bytes.NewBufferString(todosPayload))
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/todos status = %d", rec.Code)
	}

	// 3. PUT /api/notes
	notesPayload := `[{"id":"n1","title":"Note","body":"Hello","color":"sage","updatedAt":"2026-11-28T10:00:00Z"}]`
	req = httptest.NewRequest(http.MethodPut, "/api/notes", bytes.NewBufferString(notesPayload))
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/notes status = %d", rec.Code)
	}

	// 4. PUT /api/config
	cfgPayload := `{"calendars":[{"id":"c1","name":"Kerja","url":"","color":"#e26d52"}]}`
	req = httptest.NewRequest(http.MethodPut, "/api/config", bytes.NewBufferString(cfgPayload))
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/config status = %d", rec.Code)
	}
	if err := json.NewDecoder(rec.Body).Decode(&st); err != nil {
		t.Fatalf("decode updated state: %v", err)
	}
	if len(st.Config.Calendars) != 1 || len(st.Todos) != 1 || len(st.Notes) != 1 {
		t.Fatalf("unexpected state after updates: %+v", st)
	}
}
