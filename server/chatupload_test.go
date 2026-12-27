package server

import (
	"bytes"
	"errors"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

type failingUploadReader struct{}

func (failingUploadReader) Read(p []byte) (int, error) {
	if len(p) > 0 {
		p[0] = 'x'
		return 1, errors.New("injected copy failure")
	}
	return 0, io.EOF
}

func TestSaveUploadDoesNotOverwriteExistingFile(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "report.txt")
	if err := os.WriteFile(dest, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "report.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("replacement")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/api/chat/upload", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if err := req.ParseMultipartForm(1 << 20); err != nil {
		t.Fatal(err)
	}
	hdr := req.MultipartForm.File["file"][0]

	if err := saveUpload(hdr, dest); !os.IsExist(err) {
		t.Fatalf("saveUpload should reject an existing destination, got %v", err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "original" {
		t.Fatalf("existing upload was overwritten: %q", got)
	}
}

func TestSaveUploadReaderRemovesPartialFile(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "partial.txt")
	err := saveUploadReader(failingUploadReader{}, dest)
	if err == nil {
		t.Fatal("saveUploadReader should return the copy failure")
	}
	if _, statErr := os.Stat(dest); !os.IsNotExist(statErr) {
		t.Fatalf("partial upload file should be removed, stat error = %v", statErr)
	}
}

func TestSaveWorkspaceUploadReplacesExistingFile(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "report.txt")
	if err := os.WriteFile(dest, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := saveWorkspaceUploadReader(bytes.NewReader([]byte("replacement")), dest); err != nil {
		t.Fatalf("saveWorkspaceUpload failed: %v", err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "replacement" {
		t.Fatalf("workspace upload was not replaced: %q", got)
	}
}

func TestFailedWorkspaceUploadPreservesExistingFile(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "report.txt")
	if err := os.WriteFile(dest, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := saveWorkspaceUploadReader(failingUploadReader{}, dest); err == nil {
		t.Fatal("saveWorkspaceUploadReader should return the copy failure")
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "original" {
		t.Fatalf("failed upload changed existing file: %q", got)
	}
}
