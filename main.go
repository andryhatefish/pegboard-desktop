package main

import (
	"bufio"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed web/*
var embeddedWeb embed.FS

var (
	appVersion = "1.0.0"
	githubRepo = "andryhatefish/pegboard-desktop"
)

type AppSettings struct {
	Port    int    `json:"port"`
	DataDir string `json:"data_dir"`
}

type CalendarSource struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	URL   string `json:"url"`
	Color string `json:"color"`
}

type ThemeConfig struct {
	Bg         string `json:"bg,omitempty"`
	TodoBg     string `json:"todoBg,omitempty"`
	TodoText   string `json:"todoText,omitempty"`
	TodoBorder string `json:"todoBorder,omitempty"`
	CalHeader  string `json:"calHeader,omitempty"`
	CalBg      string `json:"calBg,omitempty"`
	CalText    string `json:"calText,omitempty"`
}

type AppConfig struct {
	Calendars      []CalendarSource `json:"calendars"`
	Theme          ThemeConfig      `json:"theme,omitempty"`
	MascotImage    string           `json:"mascotImage,omitempty"`
	PolaroidImages []string         `json:"polaroidImages,omitempty"`
}

type TodoItem struct {
	ID        string `json:"id"`
	Text      string `json:"text"`
	Done      bool   `json:"done"`
	Priority  string `json:"priority"` // "high" | "normal" | "low"
	CreatedAt string `json:"createdAt"`
}

type StickyNote struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	Color     string `json:"color"` // "amber" | "peach" | "sage" | "cream"
	UpdatedAt string `json:"updatedAt"`
}

type CalendarEvent struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Start        string `json:"start"` // RFC3339
	End          string `json:"end"`   // RFC3339
	AllDay       bool   `json:"allDay"`
	Location     string `json:"location,omitempty"`
	CalendarName string `json:"calendarName"`
	Color        string `json:"color"`
}

type StateResponse struct {
	Config     AppConfig         `json:"config"`
	Todos      []TodoItem        `json:"todos"`
	Notes      []StickyNote      `json:"notes"`
	Events     []CalendarEvent   `json:"events"`
	LastSync   string            `json:"lastSync"`
	SyncErrors map[string]string `json:"syncErrors"`
	DataDir    string            `json:"dataDir"`
}

type Server struct {
	exeDir     string
	dataDir    string
	mu         sync.RWMutex
	config     AppConfig
	todos      []TodoItem
	notes      []StickyNote
	events     []CalendarEvent
	lastSync   time.Time
	syncErrors map[string]string
	httpClient *http.Client
}

func main() {
	exePath, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	exeDir := filepath.Dir(exePath)

	// Saat dijalankan lewat `go run`, pakai working directory
	if strings.Contains(exePath, "go-build") {
		if wd, err := os.Getwd(); err == nil {
			exeDir = wd
		}
	}

	settings := loadOrCreateSettings(filepath.Join(exeDir, "settings.json"))

	dataDir := settings.DataDir
	if dataDir == "" {
		dataDir = "data"
	}
	if !filepath.IsAbs(dataDir) {
		dataDir = filepath.Join(exeDir, dataDir)
	}

	_ = os.MkdirAll(dataDir, 0o755)

	srv := &Server{
		exeDir:     exeDir,
		dataDir:    dataDir,
		syncErrors: make(map[string]string),
		httpClient: &http.Client{Timeout: 15 * time.Second},
	}

	srv.loadAllData()
	go srv.syncCalendars()

	// Sinkronisasi otomatis setiap 10 menit di background
	go func() {
		ticker := time.NewTicker(10 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			srv.syncCalendars()
		}
	}()

	mux := srv.routes()

	addr := fmt.Sprintf("127.0.0.1:%d", settings.Port)
	log.Printf("LofiDesk aktif di http://%s (Data: %s)\n", addr, dataDir)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}

func (s *Server) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/state", s.handleGetState)
	mux.HandleFunc("/api/config", s.handlePutConfig)
	mux.HandleFunc("/api/todos", s.handlePutTodos)
	mux.HandleFunc("/api/notes", s.handlePutNotes)
	mux.HandleFunc("/api/calendar/sync", s.handleSyncCalendar)
	mux.HandleFunc("/api/version", s.handleVersion)
	mux.HandleFunc("/api/update", s.handleUpdate)

	// Pakai folder web/ di disk jika ada (mudah diedit), jika tidak pakai embeddedWeb
	diskWeb := filepath.Join(s.exeDir, "web")
	if info, err := os.Stat(diskWeb); err == nil && info.IsDir() {
		mux.Handle("/", http.FileServer(http.Dir(diskWeb)))
	} else {
		sub, err := fs.Sub(embeddedWeb, "web")
		if err != nil {
			log.Fatal(err)
		}
		mux.Handle("/", http.FileServer(http.FS(sub)))
	}
	return mux
}

func loadOrCreateSettings(path string) AppSettings {
	def := AppSettings{Port: 4820, DataDir: "data"}
	b, err := os.ReadFile(path)
	if err != nil {
		_ = writeJSONAtomic(path, def)
		return def
	}
	var s AppSettings
	if err := json.Unmarshal(b, &s); err != nil {
		return def
	}
	if s.Port == 0 {
		s.Port = 4820
	}
	return s
}

func (s *Server) loadAllData() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.config = AppConfig{
		Calendars: []CalendarSource{},
	}
	if err := readJSON(filepath.Join(s.dataDir, "config.json"), &s.config); err != nil {
		_ = writeJSONAtomic(filepath.Join(s.dataDir, "config.json"), s.config)
	}
	if s.config.Calendars == nil {
		s.config.Calendars = []CalendarSource{}
	}

	nowStr := time.Now().Format(time.RFC3339)
	s.todos = []TodoItem{}
	if err := readJSON(filepath.Join(s.dataDir, "todos.json"), &s.todos); err != nil {
		s.todos = []TodoItem{
			{ID: "t1", Text: "Tempel link iCal Google Calendar di tombol ⚙", Done: false, Priority: "high", CreatedAt: nowStr},
			{ID: "t2", Text: "Taruh ikon app & folder Desktop di kotak kanan", Done: false, Priority: "normal", CreatedAt: nowStr},
		}
		_ = writeJSONAtomic(filepath.Join(s.dataDir, "todos.json"), s.todos)
	}

	s.notes = []StickyNote{}
	if err := readJSON(filepath.Join(s.dataDir, "notes.json"), &s.notes); err != nil {
		s.notes = []StickyNote{
			{ID: "n1", Title: "Catatan Cepat", Body: "Semua perubahan otomatis tersimpan ke file JSON lokal.", Color: "amber", UpdatedAt: nowStr},
		}
		_ = writeJSONAtomic(filepath.Join(s.dataDir, "notes.json"), s.notes)
	}
}

func readJSON(path string, target any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, target)
}

func writeJSONAtomic(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	// Retry singkat untuk menghindari lock sesaat dari Google Drive for Desktop
	var lastErr error
	for i := 0; i < 4; i++ {
		if err := os.Rename(tmp, path); err == nil {
			return nil
		} else {
			lastErr = err
			time.Sleep(80 * time.Millisecond)
		}
	}
	_ = os.Remove(tmp)
	return lastErr
}

func writeJSONResponse(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) handleGetState(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	lastSync := ""
	if !s.lastSync.IsZero() {
		lastSync = s.lastSync.Format(time.RFC3339)
	}

	writeJSONResponse(w, http.StatusOK, StateResponse{
		Config:     s.config,
		Todos:      s.todos,
		Notes:      s.notes,
		Events:     s.events,
		LastSync:   lastSync,
		SyncErrors: s.syncErrors,
		DataDir:    s.dataDir,
	})
}

func (s *Server) handlePutConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut && r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var cfg AppConfig
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if cfg.Calendars == nil {
		cfg.Calendars = []CalendarSource{}
	}

	s.mu.Lock()
	calChanged := fmt.Sprintf("%v", s.config.Calendars) != fmt.Sprintf("%v", cfg.Calendars)
	s.config = cfg
	err := writeJSONAtomic(filepath.Join(s.dataDir, "config.json"), s.config)
	s.mu.Unlock()

	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if calChanged {
		s.syncCalendars()
	}
	s.handleGetState(w, r)
}

func (s *Server) handlePutTodos(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut && r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var todos []TodoItem
	if err := json.NewDecoder(r.Body).Decode(&todos); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if todos == nil {
		todos = []TodoItem{}
	}
	s.mu.Lock()
	s.todos = todos
	err := writeJSONAtomic(filepath.Join(s.dataDir, "todos.json"), s.todos)
	s.mu.Unlock()

	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSONResponse(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handlePutNotes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut && r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var notes []StickyNote
	if err := json.NewDecoder(r.Body).Decode(&notes); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if notes == nil {
		notes = []StickyNote{}
	}
	s.mu.Lock()
	s.notes = notes
	err := writeJSONAtomic(filepath.Join(s.dataDir, "notes.json"), s.notes)
	s.mu.Unlock()

	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSONResponse(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleSyncCalendar(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.syncCalendars()
	s.handleGetState(w, r)
}

func (s *Server) syncCalendars() {
	s.mu.RLock()
	sources := append([]CalendarSource(nil), s.config.Calendars...)
	s.mu.RUnlock()

	now := time.Now()
	winStart := now.AddDate(0, -1, -7)
	winEnd := now.AddDate(0, 3, 7)

	allEvents := []CalendarEvent{}
	errs := make(map[string]string)

	for _, src := range sources {
		u := strings.TrimSpace(src.URL)
		if u == "" {
			continue
		}
		resp, err := s.httpClient.Get(u)
		if err != nil {
			errs[src.Name] = err.Error()
			continue
		}
		if resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			errs[src.Name] = fmt.Sprintf("HTTP %d", resp.StatusCode)
			continue
		}
		parsed := parseICS(resp.Body, src, winStart, winEnd)
		_ = resp.Body.Close()
		allEvents = append(allEvents, parsed...)
	}

	sort.Slice(allEvents, func(i, j int) bool {
		return allEvents[i].Start < allEvents[j].Start
	})

	s.mu.Lock()
	s.events = allEvents
	s.syncErrors = errs
	s.lastSync = time.Now()
	s.mu.Unlock()
}

// --- Lightweight RFC 5545 iCal Parser ---

type rawEvent struct {
	uid      string
	summary  string
	location string
	dtStart  string
	dtEnd    string
	rrule    string
}

func parseICS(r io.Reader, src CalendarSource, winStart, winEnd time.Time) []CalendarEvent {
	// Unfold baris panjang sesuai RFC 5545
	var lines []string
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 2*1024*1024)
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r\n")
		if len(line) > 0 && (line[0] == ' ' || line[0] == '\t') && len(lines) > 0 {
			lines[len(lines)-1] += line[1:]
		} else {
			lines = append(lines, line)
		}
	}

	var rawEvents []rawEvent
	var cur *rawEvent
	for _, line := range lines {
		switch {
		case line == "BEGIN:VEVENT":
			cur = &rawEvent{}
		case line == "END:VEVENT":
			if cur != nil {
				rawEvents = append(rawEvents, *cur)
				cur = nil
			}
		case cur != nil:
			idx := strings.IndexByte(line, ':')
			if idx < 0 {
				continue
			}
			keyFull := line[:idx]
			val := line[idx+1:]
			key := strings.SplitN(keyFull, ";", 2)[0]
			switch key {
			case "UID":
				cur.uid = val
			case "SUMMARY":
				cur.summary = unescapeICS(val)
			case "LOCATION":
				cur.location = unescapeICS(val)
			case "DTSTART":
				cur.dtStart = keyFull + ":" + val
			case "DTEND":
				cur.dtEnd = keyFull + ":" + val
			case "RRULE":
				cur.rrule = val
			}
		}
	}

	color := src.Color
	if color == "" {
		color = "#e26d52"
	}

	var out []CalendarEvent
	for _, ev := range rawEvents {
		start, allDay, ok := parseICSTime(ev.dtStart)
		if !ok {
			continue
		}
		end, _, okEnd := parseICSTime(ev.dtEnd)
		if !okEnd || end.Before(start) {
			if allDay {
				end = start.AddDate(0, 0, 1)
			} else {
				end = start.Add(time.Hour)
			}
		}
		dur := end.Sub(start)
		title := ev.summary
		if title == "" {
			title = "(Tanpa judul)"
		}

		if ev.rrule == "" {
			if end.Before(winStart) || start.After(winEnd) {
				continue
			}
			out = append(out, CalendarEvent{
				ID:           ev.uid + "_" + start.Format("20060102T1504"),
				Title:        title,
				Start:        start.Format(time.RFC3339),
				End:          end.Format(time.RFC3339),
				AllDay:       allDay,
				Location:     ev.location,
				CalendarName: src.Name,
				Color:        color,
			})
			continue
		}

		occurrences := expandRRule(start, ev.rrule, winStart, winEnd)
		for _, occ := range occurrences {
			occEnd := occ.Add(dur)
			out = append(out, CalendarEvent{
				ID:           ev.uid + "_" + occ.Format("20060102T1504"),
				Title:        title,
				Start:        occ.Format(time.RFC3339),
				End:          occEnd.Format(time.RFC3339),
				AllDay:       allDay,
				Location:     ev.location,
				CalendarName: src.Name,
				Color:        color,
			})
		}
	}
	return out
}

func unescapeICS(s string) string {
	r := strings.NewReplacer(`\,`, `,`, `\;`, `;`, `\n`, " ", `\N`, " ", `\\`, `\`)
	return r.Replace(s)
}

func parseICSTime(prop string) (time.Time, bool, bool) {
	if prop == "" {
		return time.Time{}, false, false
	}
	idx := strings.IndexByte(prop, ':')
	if idx < 0 {
		return time.Time{}, false, false
	}
	meta := prop[:idx]
	val := strings.TrimSpace(prop[idx+1:])

	// All-day date: YYYYMMDD
	if len(val) == 8 && !strings.Contains(val, "T") {
		t, err := time.ParseInLocation("20060102", val, time.Local)
		return t, true, err == nil
	}
	// UTC timestamp: YYYYMMDDTHHMMSSZ
	if strings.HasSuffix(val, "Z") {
		t, err := time.Parse("20060102T150405Z", val)
		if err != nil {
			return time.Time{}, false, false
		}
		return t.In(time.Local), false, true
	}
	// Local atau TZID timestamp: YYYYMMDDTHHMMSS
	loc := time.Local
	if strings.Contains(meta, "TZID=") {
		for _, part := range strings.Split(meta, ";") {
			if strings.HasPrefix(part, "TZID=") {
				if l, err := time.LoadLocation(strings.TrimPrefix(part, "TZID=")); err == nil {
					loc = l
				}
			}
		}
	}
	t, err := time.ParseInLocation("20060102T150405", val, loc)
	if err != nil {
		return time.Time{}, false, false
	}
	return t.In(time.Local), false, true
}

func expandRRule(start time.Time, rrule string, winStart, winEnd time.Time) []time.Time {
	parts := make(map[string]string)
	for _, p := range strings.Split(rrule, ";") {
		kv := strings.SplitN(p, "=", 2)
		if len(kv) == 2 {
			parts[kv[0]] = kv[1]
		}
	}

	freq := parts["FREQ"]
	interval := 1
	if iv, err := strconv.Atoi(parts["INTERVAL"]); err == nil && iv > 0 {
		interval = iv
	}
	maxCount := 0
	if c, err := strconv.Atoi(parts["COUNT"]); err == nil && c > 0 {
		maxCount = c
	}
	var until time.Time
	if u := parts["UNTIL"]; u != "" {
		if t, isDateOnly, ok := parseICSTime("UNTIL:" + u); ok {
			if isDateOnly {
				t = t.Add(24*time.Hour - time.Nanosecond)
			}
			until = t
		}
	}

	byDayMap := map[string]time.Weekday{
		"SU": time.Sunday, "MO": time.Monday, "TU": time.Tuesday,
		"WE": time.Wednesday, "TH": time.Thursday, "FR": time.Friday, "SA": time.Saturday,
	}
	var byDays []time.Weekday
	if bd := parts["BYDAY"]; bd != "" {
		for _, d := range strings.Split(bd, ",") {
			if wd, ok := byDayMap[strings.TrimSpace(d)]; ok {
				byDays = append(byDays, wd)
			}
		}
	}

	var res []time.Time
	generated := 0
	limitGuard := 2000

	checkAndAdd := func(t time.Time) bool {
		if !until.IsZero() && t.After(until) {
			return false
		}
		if t.After(winEnd) {
			return false
		}
		generated++
		if !t.Before(winStart) {
			res = append(res, t)
		}
		if maxCount > 0 && generated >= maxCount {
			return false
		}
		return true
	}

	if freq == "WEEKLY" && len(byDays) > 0 {
		weekStart := start.AddDate(0, 0, -int(start.Weekday()))
		for step := 0; step < limitGuard; step++ {
			curWeek := weekStart.AddDate(0, 0, step*7*interval)
			if curWeek.After(winEnd) || (!until.IsZero() && curWeek.After(until)) {
				break
			}
			for wd := time.Sunday; wd <= time.Saturday; wd++ {
				match := false
				for _, target := range byDays {
					if target == wd {
						match = true
						break
					}
				}
				if !match {
					continue
				}
				cand := time.Date(curWeek.Year(), curWeek.Month(), curWeek.Day()+int(wd), start.Hour(), start.Minute(), start.Second(), 0, start.Location())
				if cand.Before(start) {
					continue
				}
				if !checkAndAdd(cand) {
					return res
				}
			}
		}
		return res
	}

	cur := start
	for step := 0; step < limitGuard; step++ {
		if !checkAndAdd(cur) {
			break
		}
		switch freq {
		case "DAILY":
			cur = cur.AddDate(0, 0, interval)
		case "WEEKLY":
			cur = cur.AddDate(0, 0, 7*interval)
		case "MONTHLY":
			cur = cur.AddDate(0, interval, 0)
		case "YEARLY":
			cur = cur.AddDate(interval, 0, 0)
		default:
			return res
		}
	}
	return res
}

type githubRelease struct {
	TagName string `json:"tag_name"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) handleVersion(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"version": appVersion,
		"repo":    githubRepo,
	})
}

func (s *Server) handleUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if githubRepo == "" || githubRepo == "OWNER/REPO" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "githubRepo belum diatur di main.go (masih OWNER/REPO)",
		})
		return
	}

	client := &http.Client{Timeout: 30 * time.Second}
	apiURL := fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", githubRepo)
	req, err := http.NewRequest(http.MethodGet, apiURL, nil)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "LofiDesk-Updater")

	resp, err := client.Do(req)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "Gagal menghubungi GitHub: " + err.Error()})
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": fmt.Sprintf("GitHub API status %d", resp.StatusCode)})
		return
	}

	var rel githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Gagal membaca data release: " + err.Error()})
		return
	}

	latest := strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	current := strings.TrimPrefix(strings.TrimSpace(appVersion), "v")
	if latest == "" || latest == current {
		writeJSON(w, http.StatusOK, map[string]any{
			"updated": false,
			"version": appVersion,
			"message": "Sudah menggunakan versi terbaru (v" + current + ")",
		})
		return
	}

	var downloadURL string
	for _, a := range rel.Assets {
		if strings.HasSuffix(strings.ToLower(a.Name), ".exe") {
			downloadURL = a.BrowserDownloadURL
			break
		}
	}
	if downloadURL == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "File .exe tidak ditemukan di release v" + latest})
		return
	}

	exePath, err := os.Executable()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	newPath := exePath + ".new"
	oldPath := exePath + ".old"

	dlResp, err := client.Get(downloadURL)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "Gagal download update: " + err.Error()})
		return
	}
	defer dlResp.Body.Close()

	if dlResp.StatusCode != http.StatusOK {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": fmt.Sprintf("Download status %d", dlResp.StatusCode)})
		return
	}

	out, err := os.Create(newPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	_, copyErr := io.Copy(out, dlResp.Body)
	out.Close()
	if copyErr != nil {
		os.Remove(newPath)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": copyErr.Error()})
		return
	}

	_ = os.Remove(oldPath)
	if err := os.Rename(exePath, oldPath); err != nil {
		os.Remove(newPath)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Gagal mengganti file exe: " + err.Error()})
		return
	}
	if err := os.Rename(newPath, exePath); err != nil {
		_ = os.Rename(oldPath, exePath)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Gagal menerapkan exe baru: " + err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"updated": true,
		"version": latest,
		"message": "Berhasil update ke v" + latest + ". Aplikasi akan restart...",
	})

	go func() {
		time.Sleep(500 * time.Millisecond)
		_ = exec.Command(exePath).Start()
		os.Exit(0)
	}()
}
