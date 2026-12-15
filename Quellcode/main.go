package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed web/index.html
var webFiles embed.FS

//go:embed tools/rasterize_pdf.py
var rasterizePDFScript string

const maxBatchBytes int64 = 30 << 30 // 30 GiB per batch; streamed to disk, not held in RAM.

type FileResult struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	OutputName string `json:"outputName"`
	InputSize  int64  `json:"inputSize"`
	OutputSize int64  `json:"outputSize"`
	Status     string `json:"status"`
	Error      string `json:"error,omitempty"`
	inputPath  string
	outputPath string
}

type Job struct {
	ID            string        `json:"id"`
	Status        string        `json:"status"`
	Language      string        `json:"language"`
	Mode          string        `json:"mode"`
	Resolution    int           `json:"resolution"`
	Total         int           `json:"total"`
	Completed     int           `json:"completed"`
	Files         []*FileResult `json:"files"`
	CreatedAt     time.Time     `json:"createdAt"`
	workDir       string
	MergedPath    string `json:"-"`
	MergedSize    int64  `json:"mergedSize,omitempty"`
	MergedFiles   int    `json:"mergedFiles,omitempty"`
	MergedSkipped int    `json:"mergedSkipped,omitempty"`
}

type App struct {
	token       string
	hostPort    string
	jobs        map[string]*Job
	jobsMu      sync.RWMutex
	engineSem   chan struct{}
	server      *http.Server
	lastPing    atomic.Int64
	mergeSem    chan struct{}
	mergeRunner func(context.Context, string, []string) error // injectable runner for tests
}

type healthReply struct {
	Ready         bool     `json:"ready"`
	OCRmyPDF      bool     `json:"ocrmypdf"`
	Tesseract     bool     `json:"tesseract"`
	Languages     []string `json:"languages"`
	OCRVersion    string   `json:"ocrVersion,omitempty"`
	TessVersion   string   `json:"tessVersion,omitempty"`
	OCRPath       string   `json:"ocrPath,omitempty"`
	TesseractPath string   `json:"tesseractPath,omitempty"`
	Message       string   `json:"message,omitempty"`
}

func main() {
	logFile := openLogFile()
	if logFile != nil {
		defer logFile.Close()
		log.SetOutput(logFile)
	}

	token, err := randomHex(24)
	if err != nil {
		log.Fatalf("session token: %v", err)
	}

	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		log.Fatalf("local listener: %v", err)
	}
	defer listener.Close()

	app := &App{
		token:     token,
		hostPort:  listener.Addr().String(),
		jobs:      make(map[string]*Job),
		engineSem: make(chan struct{}, 1),
		mergeSem:  make(chan struct{}, 1),
	}
	app.lastPing.Store(time.Now().Unix())

	mux := http.NewServeMux()
	mux.HandleFunc("/", app.handleIndex)
	mux.HandleFunc("/api/health", app.authorize(app.handleHealth))
	mux.HandleFunc("/api/ping", app.authorize(app.handlePing))
	mux.HandleFunc("/api/jobs", app.authorize(app.handleCreateJob))
	mux.HandleFunc("/api/jobs/", app.authorize(app.handleJobRoutes))
	mux.HandleFunc("/api/quit", app.authorize(app.handleQuit))

	app.server = &http.Server{
		Handler:           securityHeaders(mux),
		ReadHeaderTimeout: 15 * time.Second,
		IdleTimeout:       90 * time.Second,
	}

	url := fmt.Sprintf("http://%s/?token=%s", app.hostPort, token)
	log.Printf("OCR PDF Studio listening on %s", app.hostPort)
	log.Printf("OCRmyPDF path: %s", findOCRmyPDF())

	if os.Getenv("OCRPDF_NO_BROWSER") != "1" {
		if err := openBrowser(url); err != nil {
			log.Printf("Could not open browser automatically: %v", err)
		}
	}

	go app.idleMonitor()
	if err := app.server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Printf("HTTP server stopped: %v", err)
	}
	app.cleanup()
}

func openLogFile() *os.File {
	base, err := os.UserConfigDir()
	if err != nil {
		return nil
	}
	dir := filepath.Join(base, "OCR-PDF-Studio")
	if os.MkdirAll(dir, 0700) != nil {
		return nil
	}
	f, err := os.OpenFile(filepath.Join(dir, "app.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return nil
	}
	return f
}

func randomHex(bytesLen int) (string, error) {
	b := make([]byte, bytesLen)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func (a *App) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if r.Host != a.hostPort || r.URL.Query().Get("token") != a.token {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	content, err := webFiles.ReadFile("web/index.html")
	if err != nil {
		http.Error(w, "UI unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(content)
}

func (a *App) authorize(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Host != a.hostPort {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		provided := r.Header.Get("X-Session-Token")
		if provided == "" {
			provided = r.URL.Query().Get("token")
		}
		if provided != a.token {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			if !strings.EqualFold(origin, "http://"+a.hostPort) {
				http.Error(w, "origin rejected", http.StatusForbidden)
				return
			}
		}
		next(w, r)
	}
}

func (a *App) handlePing(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	a.lastPing.Store(time.Now().Unix())
	w.WriteHeader(http.StatusNoContent)
}

// idleMonitor exits the local server after the browser has been closed.
// This releases the EXE and its working directory so Windows can delete or move them.
func (a *App) idleMonitor() {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		last := time.Unix(a.lastPing.Load(), 0)
		if time.Since(last) < 2*time.Minute || a.hasActiveJobs() {
			continue
		}
		log.Printf("No browser heartbeat for two minutes; shutting down")
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = a.server.Shutdown(ctx)
		cancel()
		return
	}
}

func (a *App) hasActiveJobs() bool {
	a.jobsMu.RLock()
	defer a.jobsMu.RUnlock()
	for _, job := range a.jobs {
		if job.Status == "uploading" || job.Status == "queued" || job.Status == "processing" {
			return true
		}
	}
	return false
}

func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	ocr := findOCRmyPDF()
	tess := findTesseract()
	reply := healthReply{
		OCRmyPDF:      ocr != "",
		Tesseract:     tess != "",
		Languages:     []string{},
		OCRPath:       ocr,
		TesseractPath: tess,
	}
	if ocr != "" {
		if out, err := exec.Command(ocr, "--version").CombinedOutput(); err == nil {
			reply.OCRVersion = strings.TrimSpace(string(out))
			reply.Ready = true
		} else {
			reply.Message = "OCRmyPDF wurde gefunden, kann aber nicht gestartet werden: " + shortError(out, err)
		}
	}
	if tess != "" {
		env := ocrChildEnv(tess)
		cmd := exec.Command(tess, "--list-langs")
		cmd.Env = env
		if out, runErr := cmd.CombinedOutput(); runErr == nil {
			lines := strings.Split(string(out), "\n")
			for _, line := range lines {
				line = normalizeTesseractLanguage(line)
				if line == "deu" || line == "eng" {
					if !contains(reply.Languages, line) {
						reply.Languages = append(reply.Languages, line)
					}
				}
			}
		}
		cmd = exec.Command(tess, "--version")
		cmd.Env = env
		if out, runErr := cmd.CombinedOutput(); runErr == nil {
			lines := strings.Split(string(out), "\n")
			if len(lines) > 0 {
				reply.TessVersion = strings.TrimSpace(lines[0])
			}
		}
	}

	switch {
	case ocr == "":
		reply.Ready = false
		reply.Message = "OCRmyPDF wurde nicht gefunden. Bitte zuerst Setup-OCR.bat im selben Ordner wie die EXE ausführen und danach die Anwendung neu starten."
	case tess == "":
		reply.Ready = false
		reply.Message = "Tesseract OCR wurde nicht gefunden. Bitte zuerst Setup-OCR.bat im selben Ordner wie die EXE ausführen und danach die Anwendung neu starten."
	case !contains(reply.Languages, "deu"):
		reply.Message = "OCRmyPDF und Tesseract sind gefunden, aber das deutsche Sprachpaket (deu) fehlt. Bitte Setup-OCR.bat erneut ausführen."
	default:
		reply.Message = "OCR-Engine bereit. Verarbeitung erfolgt ausschließlich lokal."
	}
	writeJSON(w, http.StatusOK, reply)
}

func shortError(output []byte, err error) string {
	message := strings.TrimSpace(string(output))
	if message == "" && err != nil {
		message = err.Error()
	}
	if len(message) > 500 {
		message = message[:500]
	}
	return message
}

func (a *App) handleCreateJob(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBatchBytes)
	mr, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, "Bitte PDF-Dateien auswählen.")
		return
	}

	id, err := randomHex(12)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Sitzung konnte nicht angelegt werden.")
		return
	}
	workDir, err := os.MkdirTemp("", "ocr-pdf-studio-"+id+"-")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Temporärer Arbeitsordner konnte nicht angelegt werden.")
		return
	}

	job := &Job{ID: id, Status: "uploading", Language: "deu+eng", Mode: "skip", CreatedAt: time.Now(), workDir: workDir}
	var uploaded int64
	for {
		part, nextErr := mr.NextPart()
		if errors.Is(nextErr, io.EOF) {
			break
		}
		if nextErr != nil {
			_ = os.RemoveAll(workDir)
			writeError(w, http.StatusBadRequest, "Upload konnte nicht gelesen werden: "+nextErr.Error())
			return
		}

		field := part.FormName()
		filename := part.FileName()
		if filename == "" {
			value, readErr := io.ReadAll(io.LimitReader(part, 4096))
			_ = part.Close()
			if readErr != nil {
				_ = os.RemoveAll(workDir)
				writeError(w, http.StatusBadRequest, "Formularoption konnte nicht gelesen werden.")
				return
			}
			switch field {
			case "language":
				lang := strings.TrimSpace(string(value))
				if lang == "deu" || lang == "eng" || lang == "deu+eng" {
					job.Language = lang
				}
			case "mode":
				if strings.TrimSpace(string(value)) == "redo" {
					job.Mode = "redo"
				}
			case "resolution":
				if dpi, parseErr := strconv.Atoi(strings.TrimSpace(string(value))); parseErr == nil && isSupportedResolution(dpi) {
					job.Resolution = dpi
				}
			}
			continue
		}

		if !strings.EqualFold(filepath.Ext(filename), ".pdf") {
			_ = part.Close()
			continue
		}
		index := len(job.Files) + 1
		inputPath := filepath.Join(workDir, fmt.Sprintf("input-%04d.pdf", index))
		f, createErr := os.OpenFile(inputPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if createErr != nil {
			_ = part.Close()
			_ = os.RemoveAll(workDir)
			writeError(w, http.StatusInternalServerError, "Eine Upload-Datei konnte nicht gespeichert werden.")
			return
		}
		n, copyErr := io.Copy(f, part)
		closeErr := f.Close()
		_ = part.Close()
		if copyErr != nil || closeErr != nil {
			_ = os.RemoveAll(workDir)
			writeError(w, http.StatusBadRequest, "Eine PDF-Datei wurde nicht vollständig übertragen.")
			return
		}
		uploaded += n
		if uploaded > maxBatchBytes {
			_ = os.RemoveAll(workDir)
			writeError(w, http.StatusRequestEntityTooLarge, "Der Batch überschreitet das Limit von 30 GB.")
			return
		}
		cleanName := safeFilename(filepath.Base(filename))
		if cleanName == "" {
			cleanName = fmt.Sprintf("Dokument-%04d.pdf", index)
		}
		outName := uniqueOutputName(cleanName, job.Files)
		fileID, idErr := randomHex(8)
		if idErr != nil {
			_ = os.RemoveAll(workDir)
			writeError(w, http.StatusInternalServerError, "Datei-ID konnte nicht erzeugt werden.")
			return
		}
		job.Files = append(job.Files, &FileResult{
			ID: fileID, Name: cleanName, OutputName: outName,
			InputSize: n, Status: "queued", inputPath: inputPath,
			outputPath: filepath.Join(workDir, "out-"+fileID+".pdf"),
		})
	}

	if len(job.Files) == 0 {
		_ = os.RemoveAll(workDir)
		writeError(w, http.StatusBadRequest, "Keine PDF-Dateien im Upload gefunden.")
		return
	}
	job.Total = len(job.Files)
	job.Status = "queued"
	a.jobsMu.Lock()
	a.jobs[job.ID] = job
	a.jobsMu.Unlock()

	go a.processJob(job.ID)
	writeJSON(w, http.StatusAccepted, map[string]string{"id": job.ID})
}

func (a *App) processJob(jobID string) {
	a.jobsMu.Lock()
	job := a.jobs[jobID]
	if job == nil {
		a.jobsMu.Unlock()
		return
	}
	job.Status = "processing"
	files := append([]*FileResult(nil), job.Files...)
	lang, mode, resolution := job.Language, job.Mode, job.Resolution
	a.jobsMu.Unlock()

	ocr := findOCRmyPDF()
	tess := findTesseract()
	if ocr == "" {
		a.failRemaining(jobID, "OCRmyPDF wurde nicht gefunden. Bitte zuerst Setup-OCR.bat im selben Ordner wie die EXE ausführen und danach die Anwendung neu starten.")
		return
	}
	if tess == "" {
		a.failRemaining(jobID, "Tesseract OCR wurde nicht gefunden. Bitte zuerst Setup-OCR.bat im selben Ordner wie die EXE ausführen und danach die Anwendung neu starten.")
		return
	}

	var rasterizerPython, rasterizerScriptPath string
	if resolution > 0 {
		rasterizerPython = findOCRPython()
		if rasterizerPython == "" {
			a.failRemaining(jobID, "Für die PPI-Umwandlung wurde die lokale Python-Umgebung nicht gefunden. Bitte die OCR-Installation reparieren.")
			return
		}
		rasterizerScriptPath = filepath.Join(job.workDir, "rasterize_pdf.py")
		if err := os.WriteFile(rasterizerScriptPath, []byte(rasterizePDFScript), 0600); err != nil {
			a.failRemaining(jobID, "Das PPI-Konvertierungsskript konnte nicht vorbereitet werden: "+err.Error())
			return
		}
	}

	for _, file := range files {
		a.engineSem <- struct{}{}
		a.updateFile(jobID, file.ID, "processing", "")

		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Hour)
		var output bytes.Buffer
		ocrInputPath := file.inputPath
		if resolution > 0 {
			renderedPath := filepath.Join(job.workDir, "rendered-"+file.ID+".pdf")
			renderCmd := exec.CommandContext(ctx, rasterizerPython, rasterizerScriptPath, file.inputPath, renderedPath, strconv.Itoa(resolution))
			renderCmd.Env = ocrChildEnv(tess)
			renderCmd.Stdout = &output
			renderCmd.Stderr = &output
			if renderErr := renderCmd.Run(); renderErr != nil {
				contextErr := ctx.Err()
				cancel()
				<-a.engineSem
				message := strings.TrimSpace(output.String())
				if contextErr == context.DeadlineExceeded {
					message = "Zeitlimit bei der PPI-Umwandlung überschritten. " + message
				}
				if message == "" {
					message = "PPI-Umwandlung fehlgeschlagen: " + renderErr.Error()
				}
				if len(message) > 256*1024 {
					message = message[len(message)-(256*1024):]
				}
				a.updateFile(jobID, file.ID, "error", message)
				continue
			}
			info, statErr := os.Stat(renderedPath)
			if statErr != nil || info.Size() == 0 {
				cancel()
				<-a.engineSem
				message := "Die PPI-Umwandlung hat keine gültige PDF-Datei erzeugt."
				if statErr != nil {
					message += " " + statErr.Error()
				}
				a.updateFile(jobID, file.ID, "error", message)
				continue
			}
			ocrInputPath = renderedPath
		}

		args := []string{"--output-type", "pdf", "--optimize", "0", "--jobs", "2", "-l", lang}
		if mode == "redo" {
			args = append(args, "--redo-ocr")
		} else {
			args = append(args, "--skip-text")
		}
		args = append(args, ocrInputPath, file.outputPath)
		cmd := exec.CommandContext(ctx, ocr, args...)
		cmd.Env = ocrChildEnv(tess)
		cmd.Stdout = &output
		cmd.Stderr = &output
		err := cmd.Run()
		contextErr := ctx.Err()
		cancel()
		<-a.engineSem

		if err == nil {
			info, statErr := os.Stat(file.outputPath)
			if statErr == nil && info.Size() > 0 {
				a.jobsMu.Lock()
				if current := a.jobs[jobID]; current != nil {
					for _, f := range current.Files {
						if f.ID == file.ID {
							f.OutputSize = info.Size()
							f.Status = "done"
							break
						}
					}
					current.Completed++
				}
				a.jobsMu.Unlock()
				continue
			}
			if statErr != nil {
				err = fmt.Errorf("Ausgabedatei fehlt: %w", statErr)
			} else {
				err = errors.New("OCRmyPDF hat eine leere Ausgabedatei erzeugt")
			}
		}

		message := strings.TrimSpace(output.String())
		if errors.Is(contextErr, context.DeadlineExceeded) {
			message = "Zeitlimit überschritten. " + message
		}
		if message == "" {
			message = err.Error()
		} else if len(message) > 256*1024 {
			message = message[len(message)-(256*1024):]
		}
		a.updateFile(jobID, file.ID, "error", message)
	}

	a.jobsMu.Lock()
	if current := a.jobs[jobID]; current != nil {
		failed := false
		for _, file := range current.Files {
			if file.Status == "error" {
				failed = true
				break
			}
		}
		if failed && current.Completed > 0 {
			current.Status = "partial"
		} else if failed {
			current.Status = "error"
		} else {
			current.Status = "done"
		}
	}
	a.jobsMu.Unlock()
}

func (a *App) failRemaining(jobID, message string) {
	a.jobsMu.Lock()
	defer a.jobsMu.Unlock()
	if job := a.jobs[jobID]; job != nil {
		for _, file := range job.Files {
			if file.Status == "queued" {
				file.Status = "error"
				file.Error = message
			}
		}
		job.Status = "error"
	}
}

func (a *App) updateFile(jobID, fileID, status, message string) {
	a.jobsMu.Lock()
	defer a.jobsMu.Unlock()
	if job := a.jobs[jobID]; job != nil {
		for _, file := range job.Files {
			if file.ID == fileID {
				file.Status = status
				file.Error = message
				return
			}
		}
	}
}

func (a *App) handleJobRoutes(w http.ResponseWriter, r *http.Request) {
	path := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/jobs/"), "/")
	parts := strings.Split(path, "/")
	if len(parts) == 0 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	jobID := parts[0]
	if len(parts) == 1 && r.Method == http.MethodGet {
		job, ok := a.snapshotJob(jobID)
		if !ok {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, http.StatusOK, job)
		return
	}
	if len(parts) == 3 && parts[1] == "download" && r.Method == http.MethodGet {
		a.downloadOne(w, r, jobID, parts[2])
		return
	}
	if len(parts) == 2 && parts[1] == "download-all" && r.Method == http.MethodGet {
		a.downloadAll(w, r, jobID)
		return
	}
	if len(parts) == 2 && parts[1] == "merge" && r.Method == http.MethodPost {
		a.mergeJobPDF(w, r, jobID)
		return
	}
	if len(parts) == 2 && parts[1] == "merged-download" && r.Method == http.MethodGet {
		a.downloadMergedPDF(w, r, jobID)
		return
	}
	http.NotFound(w, r)
}

func (a *App) snapshotJob(jobID string) (*Job, bool) {
	a.jobsMu.RLock()
	defer a.jobsMu.RUnlock()
	job := a.jobs[jobID]
	if job == nil {
		return nil, false
	}
	copyJob := &Job{
		ID: job.ID, Status: job.Status, Language: job.Language, Mode: job.Mode,
		Total: job.Total, Completed: job.Completed, CreatedAt: job.CreatedAt,
		Files: make([]*FileResult, 0, len(job.Files)),
	}
	for _, f := range job.Files {
		copyJob.Files = append(copyJob.Files, &FileResult{
			ID: f.ID, Name: f.Name, OutputName: f.OutputName,
			InputSize: f.InputSize, OutputSize: f.OutputSize, Status: f.Status, Error: f.Error,
		})
	}
	return copyJob, true
}

func (a *App) downloadOne(w http.ResponseWriter, r *http.Request, jobID, fileID string) {
	a.jobsMu.RLock()
	job := a.jobs[jobID]
	var selected *FileResult
	if job != nil {
		for _, file := range job.Files {
			if file.ID == fileID && file.Status == "done" {
				selected = &FileResult{ID: file.ID, OutputName: file.OutputName, outputPath: file.outputPath}
				break
			}
		}
	}
	a.jobsMu.RUnlock()
	if selected == nil {
		http.NotFound(w, r)
		return
	}
	serveDownload(w, r, selected.outputPath, selected.OutputName, "application/pdf")
}

func (a *App) downloadAll(w http.ResponseWriter, r *http.Request, jobID string) {
	a.jobsMu.RLock()
	job := a.jobs[jobID]
	var files []FileResult
	if job != nil {
		for _, f := range job.Files {
			if f.Status == "done" {
				files = append(files, FileResult{OutputName: f.OutputName, outputPath: f.outputPath})
			}
		}
	}
	a.jobsMu.RUnlock()
	if len(files) == 0 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="OCR-PDF-Ergebnisse.zip"`)
	zw := zip.NewWriter(w)
	for _, file := range files {
		f, err := os.Open(file.outputPath)
		if err != nil {
			continue
		}
		header := &zip.FileHeader{Name: file.OutputName, Method: zip.Store}
		entry, err := zw.CreateHeader(header)
		if err == nil {
			_, _ = io.Copy(entry, f)
		}
		_ = f.Close()
	}
	_ = zw.Close()
}

// mergeJobPDF creates one combined PDF from all successfully OCR-processed files.
// Input order is the order in which the user added the PDFs to the batch. Failed
// files are skipped and their count is reported to the UI.
func (a *App) mergeJobPDF(w http.ResponseWriter, r *http.Request, jobID string) {
	select {
	case a.mergeSem <- struct{}{}:
		defer func() { <-a.mergeSem }()
	case <-r.Context().Done():
		return
	}

	a.jobsMu.RLock()
	job := a.jobs[jobID]
	if job == nil {
		a.jobsMu.RUnlock()
		http.NotFound(w, r)
		return
	}
	if job.Status != "done" && job.Status != "partial" && job.Status != "error" {
		a.jobsMu.RUnlock()
		writeError(w, http.StatusConflict, "Bitte warte, bis die OCR-Verarbeitung abgeschlossen ist.")
		return
	}
	workDir := job.workDir
	var inputs []string
	skipped := 0
	for _, file := range job.Files {
		if file.Status == "done" {
			inputs = append(inputs, file.outputPath)
		} else if file.Status == "error" {
			skipped++
		}
	}
	a.jobsMu.RUnlock()

	if len(inputs) == 0 {
		writeError(w, http.StatusConflict, "Es gibt keine erfolgreich verarbeiteten PDFs zum Zusammenführen.")
		return
	}

	randomID, err := randomHex(6)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Temporärer Dateiname konnte nicht erstellt werden.")
		return
	}
	outputPath := filepath.Join(workDir, "merged-"+randomID+".pdf")
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Hour)
	defer cancel()
	if err := a.runPDFMerge(ctx, outputPath, inputs); err != nil {
		_ = os.Remove(outputPath)
		log.Printf("PDF merge failed for job %s: %v", jobID, err)
		writeError(w, http.StatusUnprocessableEntity, "Das Sammel-PDF konnte nicht erstellt werden: "+err.Error())
		return
	}
	info, err := os.Stat(outputPath)
	if err != nil || info.Size() == 0 {
		_ = os.Remove(outputPath)
		writeError(w, http.StatusUnprocessableEntity, "Der PDF-Merger hat keine gültige Ausgabedatei erzeugt.")
		return
	}

	a.jobsMu.Lock()
	if current := a.jobs[jobID]; current != nil {
		current.MergedPath = outputPath
		current.MergedSize = info.Size()
		current.MergedFiles = len(inputs)
		current.MergedSkipped = skipped
	}
	a.jobsMu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"downloadUrl":  "/api/jobs/" + jobID + "/merged-download",
		"fileName":     "OCR-PDF-Sammeldokument.pdf",
		"size":         info.Size(),
		"filesMerged":  len(inputs),
		"filesSkipped": skipped,
	})
}

func (a *App) downloadMergedPDF(w http.ResponseWriter, r *http.Request, jobID string) {
	a.jobsMu.RLock()
	job := a.jobs[jobID]
	path := ""
	if job != nil {
		path = job.MergedPath
	}
	a.jobsMu.RUnlock()
	if path == "" {
		http.NotFound(w, r)
		return
	}
	serveDownload(w, r, path, "OCR-PDF-Sammeldokument.pdf", "application/pdf")
}

func (a *App) runPDFMerge(ctx context.Context, outputPath string, inputPaths []string) error {
	if a.mergeRunner != nil {
		return a.mergeRunner(ctx, outputPath, inputPaths)
	}
	python := findOCRPython()
	if python == "" {
		return errors.New("die lokale Python-Umgebung wurde nicht gefunden. Bitte prüfe die OCRmyPDF-Installation unter %LOCALAPPDATA%\\OCR-PDF-Studio.")
	}
	// pikepdf is installed as an OCRmyPDF dependency. It joins PDF page objects
	// directly; no page is rendered, rasterized, or OCR-processed again.
	const script = `import sys
import pikepdf
output_path = sys.argv[1]
source_paths = sys.argv[2:]
if not source_paths:
    raise SystemExit("No input PDFs provided")
with pikepdf.Pdf.new() as merged:
    for source_path in source_paths:
        with pikepdf.Pdf.open(source_path) as source:
            # Keep document-level structures such as outlines, links and layers.
            merged.add_pages_from(source)
    merged.save(output_path)
`
	args := append([]string{"-c", script, outputPath}, inputPaths...)
	cmd := exec.CommandContext(ctx, python, args...)
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err := cmd.Run(); err != nil {
		message := strings.TrimSpace(output.String())
		if message == "" {
			message = err.Error()
		}
		if len(message) > 6000 {
			message = message[len(message)-6000:]
		}
		return fmt.Errorf("PDF-Zusammenführung fehlgeschlagen: %s", message)
	}
	return nil
}

func findOCRPython() string {
	ocr := findOCRmyPDF()
	if ocr != "" {
		candidate := filepath.Join(filepath.Dir(ocr), "python.exe")
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
		candidate = filepath.Join(filepath.Dir(ocr), "python")
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}

func isSupportedResolution(dpi int) bool {
	switch dpi {
	case 96, 120, 144, 150, 200, 240, 300:
		return true
	default:
		return false
	}
}

func normalizeTesseractLanguage(line string) string {
	line = strings.TrimSpace(line)
	line = strings.ReplaceAll(line, "\\", "/")
	line = strings.TrimPrefix(line, "./")
	line = strings.TrimPrefix(line, "tessdata/")
	return strings.TrimSpace(line)
}

func serveDownload(w http.ResponseWriter, r *http.Request, path, filename, contentType string) {
	f, err := os.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", fmt.Sprintf("%d", info.Size()))
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
	http.ServeContent(w, r, filename, info.ModTime(), f)
}

func (a *App) handleQuit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "stopping"})
	go func() {
		time.Sleep(250 * time.Millisecond)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = a.server.Shutdown(ctx)
	}()
}

func (a *App) cleanup() {
	a.jobsMu.Lock()
	defer a.jobsMu.Unlock()
	for _, job := range a.jobs {
		_ = os.RemoveAll(job.workDir)
	}
}

func executableDirectory() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Dir(exe)
}

func findOCRmyPDF() string {
	candidates := []string{}
	if configured := strings.TrimSpace(os.Getenv("OCRPDF_OCRMYPDF")); configured != "" {
		candidates = append(candidates, configured)
	}
	if dir := executableDirectory(); dir != "" {
		// The setup writes the resolved executable path here. This keeps the app
		// independent of PATH and allows its Python environment to live outside
		// the download/extraction folder.
		if raw, err := os.ReadFile(filepath.Join(dir, "ocrmypdf-path.txt")); err == nil {
			if configured := strings.TrimSpace(string(raw)); configured != "" {
				candidates = append(candidates, configured)
			}
		}
		candidates = append(candidates,
			filepath.Join(dir, ".ocr-env", "Scripts", "ocrmypdf.exe"),
			filepath.Join(dir, "ocr-env", "Scripts", "ocrmypdf.exe"),
			filepath.Join(dir, "runtime", "Scripts", "ocrmypdf.exe"),
		)
	}
	for _, name := range []string{"ocrmypdf.exe", "ocrmypdf"} {
		if p, err := exec.LookPath(name); err == nil {
			candidates = append(candidates, p)
		}
	}

	user := os.Getenv("USERPROFILE")
	appData := os.Getenv("APPDATA")
	localAppData := os.Getenv("LOCALAPPDATA")
	for _, bin := range []string{
		os.Getenv("UV_TOOL_BIN_DIR"),
		os.Getenv("XDG_BIN_HOME"),
		filepath.Join(user, ".local", "bin"),
		filepath.Join(appData, "uv", "bin"),
		filepath.Join(localAppData, "uv", "bin"),
	} {
		if bin != "" {
			candidates = append(candidates, filepath.Join(bin, "ocrmypdf.exe"), filepath.Join(bin, "ocrmypdf"))
		}
	}

	// uv allows a user-defined tool binary directory. Ask uv for the effective
	// location as a fallback instead of assuming one Windows-specific path.
	uvCandidates := []string{}
	if uv, err := exec.LookPath("uv"); err == nil {
		uvCandidates = append(uvCandidates, uv)
	}
	for _, uv := range []string{
		filepath.Join(localAppData, "Programs", "uv", "uv.exe"),
		filepath.Join(localAppData, "Microsoft", "WinGet", "Links", "uv.exe"),
		filepath.Join(user, ".local", "bin", "uv.exe"),
	} {
		if uv != "" {
			uvCandidates = append(uvCandidates, uv)
		}
	}
	for _, uv := range uvCandidates {
		if info, statErr := os.Stat(uv); statErr == nil && !info.IsDir() {
			if out, runErr := exec.Command(uv, "tool", "dir", "--bin").CombinedOutput(); runErr == nil {
				binDir := strings.TrimSpace(string(out))
				if binDir != "" {
					candidates = append([]string{filepath.Join(binDir, "ocrmypdf.exe"), filepath.Join(binDir, "ocrmypdf")}, candidates...)
				}
			}
			break
		}
	}

	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}

func findTesseract() string {
	if dir := executableDirectory(); dir != "" {
		if raw, err := os.ReadFile(filepath.Join(dir, "tesseract-path.txt")); err == nil {
			candidate := strings.TrimSpace(string(raw))
			if info, statErr := os.Stat(candidate); statErr == nil && !info.IsDir() {
				return candidate
			}
		}
	}
	if p, err := exec.LookPath("tesseract.exe"); err == nil {
		return p
	}
	if p, err := exec.LookPath("tesseract"); err == nil {
		return p
	}
	programFiles := os.Getenv("ProgramFiles")
	programFilesX86 := os.Getenv("ProgramFiles(x86)")
	localAppData := os.Getenv("LOCALAPPDATA")
	candidates := []string{
		filepath.Join(programFiles, "Tesseract-OCR", "tesseract.exe"),
		filepath.Join(programFilesX86, "Tesseract-OCR", "tesseract.exe"),
		filepath.Join(localAppData, "Programs", "Tesseract-OCR", "tesseract.exe"),
	}
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}

func ocrChildEnv(tesseractPath string) []string {
	env := append([]string(nil), os.Environ()...)
	if tesseractPath == "" {
		return env
	}
	paths := []string{filepath.Dir(tesseractPath)}
	for _, path := range env {
		if strings.HasPrefix(strings.ToUpper(path), "PATH=") {
			paths = append(paths, strings.SplitN(path[5:], string(os.PathListSeparator), -1)...)
			break
		}
	}
	joined := strings.Join(uniqueStrings(paths), string(os.PathListSeparator))
	found := false
	for i, item := range env {
		if strings.HasPrefix(strings.ToUpper(item), "PATH=") {
			env[i] = "PATH=" + joined
			found = true
			break
		}
	}
	if !found {
		env = append(env, "PATH="+joined)
	}
	// TESSDATA_PREFIX points directly to the directory containing the .traineddata files.
	tessDataPrefix := filepath.Dir(tesseractPath)
	if dir := executableDirectory(); dir != "" {
		if raw, err := os.ReadFile(filepath.Join(dir, "tessdata-path.txt")); err == nil {
			if configured := strings.TrimSpace(string(raw)); configured != "" {
				// Older setup versions stored the parent folder. Prefer its tessdata
				// child when that is where the traineddata files actually reside.
				if info, statErr := os.Stat(filepath.Join(configured, "deu.traineddata")); statErr == nil && !info.IsDir() {
					tessDataPrefix = configured
				} else if info, statErr := os.Stat(filepath.Join(configured, "tessdata", "deu.traineddata")); statErr == nil && !info.IsDir() {
					tessDataPrefix = filepath.Join(configured, "tessdata")
				} else {
					tessDataPrefix = configured
				}
			}
		}
	}
	if info, err := os.Stat(tessDataPrefix); err == nil && info.IsDir() {
		setEnvValue(&env, "TESSDATA_PREFIX", tessDataPrefix)
	}
	return env
}

func setEnvValue(env *[]string, key, value string) {
	prefix := strings.ToUpper(key) + "="
	for i, item := range *env {
		if strings.HasPrefix(strings.ToUpper(item), prefix) {
			(*env)[i] = key + "=" + value
			return
		}
	}
	*env = append(*env, key+"="+value)
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]bool)
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[strings.ToLower(value)] {
			continue
		}
		seen[strings.ToLower(value)] = true
		result = append(result, value)
	}
	return result
}

func uniqueOutputName(input string, files []*FileResult) string {
	ext := filepath.Ext(input)
	stem := strings.TrimSuffix(input, ext)
	candidate := stem + "_OCR.pdf"
	used := func(name string) bool {
		for _, file := range files {
			if strings.EqualFold(file.OutputName, name) {
				return true
			}
		}
		return false
	}
	if !used(candidate) {
		return candidate
	}
	for i := 2; ; i++ {
		candidate = fmt.Sprintf("%s_OCR_%02d.pdf", stem, i)
		if !used(candidate) {
			return candidate
		}
	}
}

func safeFilename(name string) string {
	name = strings.TrimSpace(name)
	name = strings.ReplaceAll(name, "\\", "_")
	name = strings.ReplaceAll(name, "/", "_")
	name = strings.ReplaceAll(name, ":", "_")
	name = strings.ReplaceAll(name, "*", "_")
	name = strings.ReplaceAll(name, "?", "_")
	name = strings.ReplaceAll(name, `"`, "_")
	name = strings.ReplaceAll(name, "<", "_")
	name = strings.ReplaceAll(name, ">", "_")
	name = strings.ReplaceAll(name, "|", "_")
	if len(name) > 180 {
		name = name[:180]
	}
	if !strings.EqualFold(filepath.Ext(name), ".pdf") {
		return ""
	}
	return name
}

func contains(items []string, value string) bool {
	for _, item := range items {
		if item == value {
			return true
		}
	}
	return false
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
