package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"GoFLE/pkg/config"
	"GoFLE/pkg/remote"

	"github.com/gorilla/websocket"
)

// runWebServer starts the HTTP+WebSocket server that serves the same frontend
// as the desktop app and exposes the App API over REST.
func runWebServer(addr string) int {
	app, err := NewApp()
	if err != nil {
		slog.Error("failed to initialize app", "err", err)
		return 1
	}
	app.webMode = true

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	app.Startup(ctx)
	defer app.Shutdown(ctx)

	token, err := newWebToken()
	if err != nil {
		slog.Error("failed to create web access token", "err", err)
		return 1
	}

	mux := http.NewServeMux()
	api := &webAPI{app: app}
	api.register(mux)
	mux.Handle("/", http.FileServer(webAssets()))

	srv := &http.Server{
		Addr:              addr,
		Handler:           newWebGuard(token, addr).wrap(limitBody(mux)),
		ReadHeaderTimeout: 10 * time.Second,
		// IdleTimeout reaps keep-alive connections the client abandoned
		// without a close (C4). A blanket ReadTimeout/WriteTimeout is
		// deliberately NOT set: it would kill the 512 MB multipart uploads
		// and the long-lived streaming exports; ReadHeaderTimeout already
		// bounds header reads, and bodies/exports are long-lived by design.
		IdleTimeout: 120 * time.Second,
	}

	slog.Info("GoFLE web UI listening", "addr", addr)
	fmt.Fprintf(os.Stderr, "GoFLE web UI: %s\n", webDisplayURL(addr, token))
	if !isLoopbackAddr(addr) {
		fmt.Fprintf(os.Stderr, "WARNING: %s is reachable from the network. Traffic is plain HTTP, "+
			"so the access token and log contents can be read by anyone on the path.\n", addr)
	}

	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("web server failed", "err", err)
		return 1
	}
	return 0
}

func webAssets() http.FileSystem {
	sub, err := fs.Sub(assets, "frontend/dist")
	if err != nil {
		return http.FS(assets)
	}
	return http.FS(sub)
}

type webAPI struct {
	app *App
}

func (api *webAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("/api/version", api.handleVersion)
	mux.HandleFunc("/api/files/open", api.handleOpenFile)
	mux.HandleFunc("/api/files/open-multiple", api.handleOpenFiles)
	mux.HandleFunc("/api/files/upload", api.handleUpload)
	mux.HandleFunc("/api/files/upload-multiple", api.handleUploadMultiple)
	mux.HandleFunc("/api/remote/open", api.handleRemoteOpen)
	mux.HandleFunc("/api/remote/list", api.handleRemoteList)
	mux.HandleFunc("/api/ssh/accept-host", api.handleAcceptSSHHost)
	mux.HandleFunc("/api/ftp/accept-cert", api.handleAckFTPCert)
	mux.HandleFunc("/api/validate-regex", api.handleValidateRegex)
	mux.HandleFunc("/api/recent", api.handleRecent)
	mux.HandleFunc("/api/session", api.handleSession)
	mux.HandleFunc("/api/session/restore", api.handleRestoreTab)
	mux.HandleFunc("/api/settings", api.handleSettings)
	mux.HandleFunc("/api/ui/search-pane", api.handleSearchPane)
	mux.HandleFunc("/api/ui/font-size", api.handleFontSize)
	mux.HandleFunc("/api/ui/window", api.handleWindow)
	mux.HandleFunc("/api/history/", api.handleHistory)
	mux.HandleFunc("/api/tabs/", api.handleTabs)
	mux.HandleFunc("/ws", api.handleWS)
}

// upgrader keeps gorilla's default CheckOrigin: a browser Origin must match
// the request Host, so other sites cannot open the event stream.
var upgrader = websocket.Upgrader{}

// wsWriteDeadline / wsPongWait / wsPingPeriod bound the WebSocket write and
// keepalive cadence (W3): writes get a short deadline so a stalled client
// cannot park the writer forever, and the 45 s ping keeps the 60 s pong
// deadline refreshed on idle connections.
const (
	wsWriteDeadline = 10 * time.Second
	wsPongWait      = 60 * time.Second
	wsPingPeriod    = 45 * time.Second
)

// wsWriterPump is the single writer goroutine: gorilla/websocket permits
// exactly one concurrent writer, so event pushes and pings are serialized
// through outbox and drained here (the previous code wrote directly from the
// dispatch loop; adding pings would have violated the rule). Exits on write
// error or when outbox closes; closing writerDone signals both.
func wsWriterPump(conn *websocket.Conn, outbox <-chan []byte, writerDone chan struct{}) {
	defer close(writerDone)

	ticker := time.NewTicker(wsPingPeriod)
	defer ticker.Stop()

	for {
		select {
		case msg, ok := <-outbox:
			if !ok {
				return
			}

			_ = conn.SetWriteDeadline(time.Now().Add(wsWriteDeadline))

			if err := conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			_ = conn.SetWriteDeadline(time.Now().Add(wsWriteDeadline))

			if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// wsDispatch forwards hub events into the client's outbox. A stalled client
// fills the 64-slot outbox; further events are DROPPED (not queued) so the
// hub never blocks on one slow consumer, and every drop is counted (W3) —
// silent loss made a slow client look like a frozen live view. When the
// writer exits early (a write error), writerDone also stops this loop so it
// never sends on the closed outbox.
func (api *webAPI) wsDispatch(hub *EventHub, ch <-chan []byte, outbox chan<- []byte, done, writerDone chan struct{}) {
	for {
		select {
		case <-done:
			return
		case <-writerDone:
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}

			select {
			case outbox <- msg:
			default:
				hub.recordDrop()
			}
		}
	}
}

func (api *webAPI) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		slog.Warn("websocket upgrade failed", "err", err)
		return
	}

	defer func() { _ = conn.Close() }()

	ch := api.app.hub.Subscribe()

	defer api.app.hub.Unsubscribe(ch)

	done := make(chan struct{})

	// W3: without a read deadline + pong handshake, a half-open client (a
	// network drop with no RST/FIN) left ReadMessage blocked until the OS
	// TCP keepalive noticed — hours — leaking this handler goroutine and its
	// subscriber channel. The pong handler refreshes the deadline, and the
	// server-side ping in the writer below prompts an answer even when no
	// events flow.
	_ = conn.SetReadDeadline(time.Now().Add(wsPongWait))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(wsPongWait))
	})

	// Reader: any read error (client gone, pong deadline passed) ends the
	// session.
	go func() {
		defer close(done)

		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()

	outbox := make(chan []byte, 64)

	writerDone := make(chan struct{})

	go wsWriterPump(conn, outbox, writerDone)

	// Runs until the client disconnects (done), the writer fails
	// (writerDone) or the hub unsubscribes us (ch closed); the deferred
	// close+wait below then drains the writer before conn.Close.
	defer func() {
		close(outbox)
		<-writerDone
	}()

	api.wsDispatch(api.app.hub, ch, outbox, done, writerDone)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

// maxUploadBytes bounds every request body served by the web API. It must
// cover the largest legitimate upload (512 MB per file, a few files per
// multi-upload) with headroom; JSON/state endpoints use a tiny fraction of it.
// Without a cap, a client could stream an unbounded body to ParseMultipartForm
// (which spools to disk) or io.ReadAll (which does not) (W1).
const maxUploadBytes = 1 << 30 // 1 GiB

// limitBody bounds the request body before any handler reads it. WebSocket
// upgrades carry no body, so the wrapper is a no-op for /ws.
func limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
		next.ServeHTTP(w, r)
	})
}

func (api *webAPI) handleVersion(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, 200, api.app.GetVersion())
}

func (api *webAPI) handleOpenFile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, 400, err)
		return
	}
	res, err := api.app.OpenFile(body.Path)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 200, res)
}

func (api *webAPI) handleOpenFiles(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Paths []string `json:"paths"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, 400, err)
		return
	}
	res, err := api.app.OpenFiles(body.Paths)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 200, res)
}

func saveUpload(file io.Reader, name string) (string, error) {
	// The filename arrives from the client. Reject anything containing a
	// separator BEFORE basenaming: on Linux filepath.Base would silently
	// flatten "../etc/evil.log" and "sub/dir/x.log" to "x.log" (safe but
	// surprising), while "..\\evil.log" keeps its backslashes entirely —
	// and that same string IS traversal on Windows. A clean rejection is
	// deterministic on every platform (W2).
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return "", fmt.Errorf("invalid upload filename %q", name)
	}
	name = filepath.Base(name)

	// Each upload gets its own private (0700) directory, so the original
	// name is kept for the tab title without overwriting a file of the same
	// name in the shared temp dir or racing another upload.
	dir, err := os.MkdirTemp("", uploadDirPrefix+"*")
	if err != nil {
		return "", err
	}

	dest := filepath.Join(dir, name)
	//nolint:gosec // G304: dest is a fresh private dir plus a separator-free basename
	f, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}

	if _, err := io.Copy(f, file); err != nil {
		_ = f.Close()
		_ = os.RemoveAll(dir)
		return "", err
	}

	if err := f.Close(); err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}

	return dest, nil
}

// uploadDirPrefix names the private per-upload directories under os.TempDir.
const uploadDirPrefix = "gofle-upload-"

// uploadDirOf returns the private directory saveUpload created for path, or
// false when path is not a web upload.
func uploadDirOf(path string) (string, bool) {
	dir := filepath.Dir(path)
	if !strings.HasPrefix(filepath.Base(dir), uploadDirPrefix) ||
		filepath.Clean(filepath.Dir(dir)) != filepath.Clean(os.TempDir()) {
		return "", false
	}

	return dir, true
}

// removeUploadDir deletes the upload directory behind path, if path is a web
// upload. Errors are logged: the file is already closed and unused.
func removeUploadDir(path string) {
	dir, ok := uploadDirOf(path)
	if !ok {
		return
	}

	if err := os.RemoveAll(dir); err != nil {
		slog.Warn("failed to remove uploaded file", "dir", dir, "err", err)
	}
}

func (api *webAPI) handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	// maxMemory is deliberately SMALL (W1): parts larger than it spill to
	// disk-backed temp files that saveUpload then streams via io.Copy. The
	// previous 512 MB memory cap meant a whole upload was held in RAM per
	// request (five concurrent clients ≈ 2.5 GB resident) only to be written
	// back out to a temp file anyway.
	const uploadMaxMemory = 8 << 20

	//nolint:gosec // G120: bodies are already bounded by limitBody's MaxBytesReader (1 GiB); gosec's taint analysis cannot see the middleware
	if err := r.ParseMultipartForm(uploadMaxMemory); err != nil {
		writeErr(w, 400, err)
		return
	}

	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	defer func() { _ = file.Close() }()
	path, err := saveUpload(file, hdr.Filename)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	res, err := api.app.OpenFile(path)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 200, res)
}

func (api *webAPI) handleUploadMultiple(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	// Same W1 rationale as handleUpload: small maxMemory, large parts spill
	// to disk (see handleUpload).
	const uploadMaxMemory = 8 << 20

	//nolint:gosec // G120: bodies are already bounded by limitBody's MaxBytesReader (1 GiB); gosec's taint analysis cannot see the middleware
	if err := r.ParseMultipartForm(uploadMaxMemory); err != nil {
		writeErr(w, 400, err)
		return
	}

	files := r.MultipartForm.File["files"]
	paths := make([]string, 0, len(files))
	for _, hdr := range files {
		f, err := hdr.Open()
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		path, err := saveUpload(f, hdr.Filename)
		_ = f.Close()
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		paths = append(paths, path)
	}
	res, err := api.app.OpenFiles(paths)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 200, res)
}

func (api *webAPI) handleRemoteOpen(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var cfg remote.Config
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		writeErr(w, 400, err)
		return
	}
	res, err := api.app.OpenRemoteFile(cfg)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 200, res)
}

func (api *webAPI) handleRemoteList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		remote.Config
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, 400, err)
		return
	}
	res, err := api.app.ListRemoteFiles(body.Config, body.Path)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 200, res)
}

func (api *webAPI) handleAcceptSSHHost(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Host string `json:"host"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, 400, err)
		return
	}
	res, err := api.app.AcceptSSHHost(body.Host)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 200, res)
}

func (api *webAPI) handleAckFTPCert(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Host string `json:"host"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, 400, err)
		return
	}
	if err := api.app.AckFTPCert(body.Host); err != nil {
		writeErr(w, 400, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (api *webAPI) handleValidateRegex(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Pattern string `json:"pattern"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, 400, err)
		return
	}
	res, err := api.app.ValidateRegex(body.Pattern)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 200, res)
}

func (api *webAPI) handleRecent(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		res, err := api.app.GetRecentFiles()
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, res)
	case http.MethodDelete:
		ok, err := api.app.ClearRecentFiles()
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, map[string]bool{"success": ok})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (api *webAPI) handleSession(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		res, err := api.app.GetSavedSession()
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, res)
	case http.MethodPost:
		body, err := io.ReadAll(r.Body)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		var s config.SavedSession
		if err := json.Unmarshal(body, &s); err != nil {
			writeErr(w, 400, err)
			return
		}
		if err := api.app.SaveSession(s); err != nil {
			writeErr(w, 400, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case http.MethodDelete:
		if err := api.app.ClearSavedSession(); err != nil {
			writeErr(w, 500, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (api *webAPI) handleRestoreTab(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	var item config.SavedTabItem
	if err := json.Unmarshal(body, &item); err != nil {
		writeErr(w, 400, err)
		return
	}
	res, err := api.app.RestoreTab(item)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 200, res)
}

func (api *webAPI) handleSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		res, err := api.app.GetSettings()
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, res)
	case http.MethodPost:
		body, err := io.ReadAll(r.Body)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		var wrap struct {
			Settings map[string]any `json:"settings"`
		}
		_ = json.Unmarshal(body, &wrap)
		settings := wrap.Settings
		if settings == nil {
			settings = map[string]any{}
			_ = json.Unmarshal(body, &settings)
		}
		if err := api.app.SaveAppSettings(settings); err != nil {
			writeErr(w, 400, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (api *webAPI) handleSearchPane(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		h, _ := api.app.GetSearchPaneHeight()
		wd, _ := api.app.GetSearchPaneWidth()
		layout, _ := api.app.GetSearchPaneLayout()
		ori, side := "", ""
		if layout != nil {
			ori = layout["orientation"]
			side = layout["side"]
		}
		writeJSON(w, 200, map[string]any{
			"height": h, "width": wd, "orientation": ori, "side": side,
		})
	case http.MethodPost:
		var body struct {
			Height      int    `json:"height"`
			Width       int    `json:"width"`
			Orientation string `json:"orientation"`
			Side        string `json:"side"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, 400, err)
			return
		}
		_ = api.app.SaveSearchPaneHeight(body.Height)
		_ = api.app.SaveSearchPaneWidth(body.Width)
		_ = api.app.SaveSearchPaneLayout(body.Orientation, body.Side)
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (api *webAPI) handleFontSize(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Size int `json:"size"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, 400, err)
		return
	}
	if err := api.app.SaveLogFontSize(body.Size); err != nil {
		writeErr(w, 400, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (api *webAPI) handleWindow(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	ww, hh, maxed := api.app.GetWindowGeometry()
	writeJSON(w, 200, map[string]any{"width": ww, "height": hh, "maximized": maxed})
}

func (api *webAPI) handleHistory(w http.ResponseWriter, r *http.Request) {
	key := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/history/"), "/")
	if key == "" {
		http.Error(w, "missing key", http.StatusBadRequest)
		return
	}
	switch r.Method {
	case http.MethodGet:
		h, err := api.app.GetInputHistory(key)
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, map[string]any{"history": h})
	case http.MethodPost:
		var body struct {
			Value string `json:"value"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, 400, err)
			return
		}
		if err := api.app.AddInputHistory(key, body.Value); err != nil {
			writeErr(w, 400, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case http.MethodDelete:
		if err := api.app.ClearInputHistory(key); err != nil {
			writeErr(w, 400, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (api *webAPI) handleTabs(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/tabs/")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		http.Error(w, "missing tab id", http.StatusBadRequest)
		return
	}
	tabID := parts[0]
	action := ""
	if len(parts) > 1 {
		action = parts[1]
	}

	switch {
	case action == "" && r.Method == http.MethodDelete:
		ok, err := api.app.CloseTab(tabID)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, map[string]bool{"success": ok})

	case action == "" && r.Method == http.MethodPatch:
		var body struct {
			NewName string `json:"new_name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, 400, err)
			return
		}
		ok, err := api.app.RenameTab(tabID, body.NewName)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, map[string]bool{"success": ok})

	case action == "activate" && r.Method == http.MethodPost:
		ok, err := api.app.SetActiveTab(tabID)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, map[string]bool{"success": ok})

	case action == "lines" && r.Method == http.MethodGet:
		start, _ := strconv.ParseInt(r.URL.Query().Get("start"), 10, 64)
		count, _ := strconv.ParseInt(r.URL.Query().Get("count"), 10, 64)
		res, err := api.app.GetLogLines(tabID, start, count)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, res)

	case action == "filtered" && r.Method == http.MethodGet:
		start, _ := strconv.ParseInt(r.URL.Query().Get("start"), 10, 64)
		count, _ := strconv.ParseInt(r.URL.Query().Get("count"), 10, 64)
		res, err := api.app.GetFilteredLines(tabID, start, count)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, res)

	case action == "search" && r.Method == http.MethodPost:
		var body struct {
			Query         string `json:"query"`
			IsRegex       bool   `json:"is_regex"`
			CaseSensitive bool   `json:"case_sensitive"`
			InvertMatch   bool   `json:"invert_match"`
			Secondary     string `json:"secondary"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, 400, err)
			return
		}
		n, err := api.app.SearchLines(tabID, body.Query, body.IsRegex, body.CaseSensitive, body.InvertMatch, body.Secondary)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, map[string]int64{"count": n})

	case action == "search-advanced" && r.Method == http.MethodPost:
		var body struct {
			Query         string `json:"query"`
			IsRegex       bool   `json:"is_regex"`
			CaseSensitive bool   `json:"case_sensitive"`
			InvertMatch   bool   `json:"invert_match"`
			Secondary     string `json:"secondary"`
			FilterJSON    string `json:"filter_json"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, 400, err)
			return
		}
		n, err := api.app.SearchLinesAdvanced(tabID, body.Query, body.IsRegex, body.CaseSensitive, body.InvertMatch, body.Secondary, body.FilterJSON)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, map[string]int64{"count": n})

	case action == "autoscroll" && r.Method == http.MethodPost:
		var body struct {
			Enabled bool `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, 400, err)
			return
		}
		api.app.SetAutoScroll(tabID, body.Enabled)
		w.WriteHeader(http.StatusNoContent)

	case action == "level-stats" && r.Method == http.MethodGet:
		res, err := api.app.GetLevelStats(tabID)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, res)

	case action == "export-search" && r.Method == http.MethodPost:
		api.handleExportSearch(w, tabID)
	case action == "export-full" && r.Method == http.MethodPost:
		api.handleExportFull(w, tabID)
	default:
		http.Error(w, "not found", http.StatusNotFound)
	}
}

// handleExportSearch streams the current search matches to the client, one
// output line per match in the desktop export's format ("%d: %s\n" with the
// 1-based line number).
//
// It ports the desktop export's bulk approach (exports.go SaveSearchResults)
// (C3): the (ascending) match list is walked in contiguous runs, each run is
// read with one bulk ScanLinesRetry pass instead of one pread+string per
// match, and output is buffered through a bufio.Writer instead of fmt.Fprintf
// straight into the ResponseWriter (one unbuffered syscall per line). A run
// whose bulk read fails (e.g. it raced a rotation) falls back to per-line
// reads for exactly that run, so lines unreadable by ScanLines are skipped the
// same way the previous per-line path always did. Write errors (the client
// went away mid-stream) stop the export; the status cannot be changed after
// the first byte is written, so the failure is only logged.
func (api *webAPI) handleExportSearch(w http.ResponseWriter, tabID string) {
	api.app.mu.RLock()
	tab, exists := api.app.tabs[tabID]
	api.app.mu.RUnlock()
	if !exists {
		writeErr(w, 404, ErrTabNotFound)
		return
	}
	tab.mu.RLock()
	matched := append([]int64(nil), tab.MatchedLines...)
	fileName := tab.FileName
	tab.mu.RUnlock()

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"search_results_%s.log\"", fileName))

	// Buffer through bufio: an unbuffered Fprintf per match issued one syscall
	// per line, which dominated the export on large match sets. Line numbers
	// go through one reusable scratch buffer instead of fmt.Fprintf per line
	// (H1: interface boxing + reflection per row).
	writer := bufio.NewWriter(w)
	num := make([]byte, 0, 32)

	var writeErr error

	// Export via bulk ScanLines over contiguous runs of the (ascending) match
	// list instead of one pread+string per match — the same measured ~15x path
	// as the desktop export. Matches beyond the live total (snapshot raced a
	// rotation) are skipped, matching what GetLine would have reported.
	total := tab.Indexer.TotalLines()

	i := 0
	for i < len(matched) && writeErr == nil {
		if matched[i] >= total {
			i++

			continue
		}

		runEnd := i + 1
		for runEnd < len(matched) && matched[runEnd] == matched[runEnd-1]+1 && matched[runEnd] < total {
			runEnd++
		}

		start, count := matched[i], int64(runEnd-i)

		serr := tab.Indexer.ScanLinesRetry(start, count, func(idx int64, line []byte) bool {
			num = strconv.AppendInt(num[:0], idx+1, 10)
			num = append(num, ':', ' ')
			num = append(num, line...)

			if _, e := writer.Write(num); e != nil {
				writeErr = e

				return false
			}

			if e := writer.WriteByte('\n'); e != nil {
				writeErr = e

				return false
			}

			return true
		})

		if writeErr != nil {
			break
		}

		if serr != nil {
			// Chunk read failed (e.g. raced a rotation): fall back to per-line
			// reads for exactly this run; lines that still fail to read are
			// skipped, matching the previous per-line export.
			for k := i; k < runEnd; k++ {
				content, gerr := tab.Indexer.GetLine(matched[k])
				if gerr != nil {
					continue
				}

				num = strconv.AppendInt(num[:0], matched[k]+1, 10)
				num = append(num, ':', ' ')
				num = append(num, content...)

				if _, e := writer.Write(num); e != nil {
					writeErr = e

					break
				}

				if e := writer.WriteByte('\n'); e != nil {
					writeErr = e

					break
				}
			}

			if writeErr != nil {
				break
			}
		}

		i = runEnd
	}

	if ferr := writer.Flush(); ferr != nil && writeErr == nil {
		writeErr = ferr
	}

	if writeErr != nil {
		// The client disconnected or the connection broke mid-stream; the
		// status is already committed, so there is nothing to report to it.
		slog.Warn("web export-search ended with a write error", "tab", tabID, "err", writeErr)
	}
}

func (api *webAPI) handleExportFull(w http.ResponseWriter, tabID string) {
	api.app.mu.RLock()
	tab, exists := api.app.tabs[tabID]
	api.app.mu.RUnlock()
	if !exists {
		writeErr(w, 404, ErrTabNotFound)
		return
	}
	tab.mu.RLock()
	fileName := tab.FileName
	path := tab.FilePath
	tab.mu.RUnlock()

	f, err := os.Open(path) //nolint:gosec // path from internal tab state, validated on open
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	defer func() { _ = f.Close() }()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", fileName))
	_, _ = io.Copy(w, f)
}
