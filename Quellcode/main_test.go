package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestBatchUploadProcessAndDownloads(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a small POSIX test stub for OCRmyPDF")
	}

	stubDir := t.TempDir()
	stub := filepath.Join(stubDir, "ocrmypdf")
	script := "#!/bin/sh\nprev=''\nlast=''\nfor arg in \"$@\"; do prev=\"$last\"; last=\"$arg\"; done\ncp \"$prev\" \"$last\"\necho 'test OCR complete' >&2\n"
	if err := os.WriteFile(stub, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	oldPath := os.Getenv("PATH")
	if err := os.Setenv("PATH", stubDir+string(os.PathListSeparator)+oldPath); err != nil {
		t.Fatal(err)
	}
	defer os.Setenv("PATH", oldPath)

	app := &App{token: "secret-test-token", hostPort: "127.0.0.1:7777", jobs: make(map[string]*Job), engineSem: make(chan struct{}, 1)}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	filePart, err := writer.CreateFormFile("files", "sample.pdf")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = filePart.Write([]byte("%PDF-1.4\n% OCR test fixture\n"))
	_ = writer.WriteField("language", "eng")
	_ = writer.WriteField("mode", "skip")
	_ = writer.Close()

	req := httptest.NewRequest("POST", "http://127.0.0.1:7777/api/jobs", &body)
	req.Host = app.hostPort
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("X-Session-Token", app.token)
	recorder := httptest.NewRecorder()
	app.authorize(app.handleCreateJob)(recorder, req)
	if recorder.Code != 202 {
		t.Fatalf("expected 202, got %d: %s", recorder.Code, recorder.Body.String())
	}
	var created map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	jobID := created["id"]
	if jobID == "" {
		t.Fatal("missing job ID")
	}

	deadline := time.Now().Add(5 * time.Second)
	var snapshot *Job
	for time.Now().Before(deadline) {
		var ok bool
		snapshot, ok = app.snapshotJob(jobID)
		if ok && (snapshot.Status == "done" || snapshot.Status == "error" || snapshot.Status == "partial") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if snapshot == nil || snapshot.Status != "done" || snapshot.Completed != 1 {
		t.Fatalf("job did not finish successfully: %#v", snapshot)
	}

	fileID := snapshot.Files[0].ID
	downloadReq := httptest.NewRequest("GET", "http://127.0.0.1:7777/api/jobs/"+jobID+"/download/"+fileID, nil)
	downloadReq.Host = app.hostPort
	downloadReq.Header.Set("X-Session-Token", app.token)
	downloadResponse := httptest.NewRecorder()
	app.authorize(app.handleJobRoutes)(downloadResponse, downloadReq)
	if downloadResponse.Code != 200 || !strings.Contains(downloadResponse.Body.String(), "%PDF-") {
		t.Fatalf("single download failed: status=%d body=%q", downloadResponse.Code, downloadResponse.Body.String())
	}

	zipReq := httptest.NewRequest("GET", "http://127.0.0.1:7777/api/jobs/"+jobID+"/download-all", nil)
	zipReq.Host = app.hostPort
	zipReq.Header.Set("X-Session-Token", app.token)
	zipResponse := httptest.NewRecorder()
	app.authorize(app.handleJobRoutes)(zipResponse, zipReq)
	if zipResponse.Code != 200 {
		t.Fatalf("zip download failed: status=%d", zipResponse.Code)
	}
	zr, err := zip.NewReader(bytes.NewReader(zipResponse.Body.Bytes()), int64(zipResponse.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if len(zr.File) != 1 {
		t.Fatalf("expected one file in zip, got %d", len(zr.File))
	}
	zFile, err := zr.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	zipContent, _ := io.ReadAll(zFile)
	_ = zFile.Close()
	if !bytes.Contains(zipContent, []byte("%PDF-")) {
		t.Fatalf("unexpected zip content: %q", zipContent)
	}
	app.cleanup()
}

func TestMergeJobPDFIncludesSuccessfulFilesInQueueOrder(t *testing.T) {
	workDir := t.TempDir()
	first := filepath.Join(workDir, "first.pdf")
	second := filepath.Join(workDir, "second.pdf")
	if err := os.WriteFile(first, []byte("FIRST-PDF"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(second, []byte("SECOND-PDF"), 0600); err != nil {
		t.Fatal(err)
	}

	app := &App{
		token:    "secret-test-token",
		hostPort: "127.0.0.1:7777",
		jobs:     make(map[string]*Job),
		mergeSem: make(chan struct{}, 1),
		mergeRunner: func(_ context.Context, outputPath string, inputs []string) error {
			var content strings.Builder
			for _, input := range inputs {
				data, err := os.ReadFile(input)
				if err != nil {
					return err
				}
				content.Write(data)
				content.WriteByte('|')
			}
			return os.WriteFile(outputPath, []byte(content.String()), 0600)
		},
	}
	app.jobs["job-merge"] = &Job{
		ID: "job-merge", Status: "partial", workDir: workDir,
		Files: []*FileResult{
			{ID: "one", Name: "first.pdf", Status: "done", outputPath: first},
			{ID: "two", Name: "failed.pdf", Status: "error", Error: "test failure"},
			{ID: "three", Name: "second.pdf", Status: "done", outputPath: second},
		},
	}

	mergeReq := httptest.NewRequest("POST", "http://127.0.0.1:7777/api/jobs/job-merge/merge", nil)
	mergeReq.Host = app.hostPort
	mergeReq.Header.Set("X-Session-Token", app.token)
	mergeRec := httptest.NewRecorder()
	app.authorize(app.handleJobRoutes)(mergeRec, mergeReq)
	if mergeRec.Code != 200 {
		t.Fatalf("merge request failed: status=%d body=%s", mergeRec.Code, mergeRec.Body.String())
	}
	var mergeResult struct {
		DownloadURL  string `json:"downloadUrl"`
		FilesMerged  int    `json:"filesMerged"`
		FilesSkipped int    `json:"filesSkipped"`
	}
	if err := json.Unmarshal(mergeRec.Body.Bytes(), &mergeResult); err != nil {
		t.Fatal(err)
	}
	if mergeResult.FilesMerged != 2 || mergeResult.FilesSkipped != 1 {
		t.Fatalf("unexpected merge counts: %#v", mergeResult)
	}

	downloadReq := httptest.NewRequest("GET", "http://127.0.0.1:7777"+mergeResult.DownloadURL, nil)
	downloadReq.Host = app.hostPort
	downloadReq.Header.Set("X-Session-Token", app.token)
	downloadRec := httptest.NewRecorder()
	app.authorize(app.handleJobRoutes)(downloadRec, downloadReq)
	if downloadRec.Code != 200 {
		t.Fatalf("merged download failed: status=%d body=%s", downloadRec.Code, downloadRec.Body.String())
	}
	got := downloadRec.Body.String()
	if got != "FIRST-PDF|SECOND-PDF|" {
		t.Fatalf("merge input order/content mismatch: %q", got)
	}
	if !strings.Contains(downloadRec.Header().Get("Content-Disposition"), "OCR-PDF-Sammeldokument.pdf") {
		t.Fatalf("unexpected download filename: %q", downloadRec.Header().Get("Content-Disposition"))
	}
}

func TestMergeJobPDFRejectsEmptySuccessSet(t *testing.T) {
	app := &App{token: "secret-test-token", hostPort: "127.0.0.1:7777", jobs: map[string]*Job{
		"job-empty": {ID: "job-empty", Status: "error", workDir: t.TempDir(), Files: []*FileResult{{ID: "bad", Status: "error"}}},
	}, mergeSem: make(chan struct{}, 1)}
	req := httptest.NewRequest("POST", "http://127.0.0.1:7777/api/jobs/job-empty/merge", nil)
	req.Host = app.hostPort
	req.Header.Set("X-Session-Token", app.token)
	rec := httptest.NewRecorder()
	app.authorize(app.handleJobRoutes)(rec, req)
	if rec.Code != 409 {
		t.Fatalf("expected conflict when no OCR file succeeded, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestNormalizeTesseractLanguage(t *testing.T) {
	for input, expected := range map[string]string{
		"deu":                "deu",
		"tessdata\\deu":      "deu",
		"tessdata/eng":       "eng",
		"  ./tessdata/deu  ": "deu",
	} {
		if got := normalizeTesseractLanguage(input); got != expected {
			t.Errorf("normalizeTesseractLanguage(%q) = %q, want %q", input, got, expected)
		}
	}
}

func TestIsSupportedResolution(t *testing.T) {
	for _, dpi := range []int{96, 120, 144, 150, 200, 240, 300} {
		if !isSupportedResolution(dpi) {
			t.Errorf("expected %d PPI to be supported", dpi)
		}
	}
	for _, dpi := range []int{-1, 0, 72, 100, 180, 600} {
		if isSupportedResolution(dpi) {
			t.Errorf("expected %d PPI to be rejected", dpi)
		}
	}
}
