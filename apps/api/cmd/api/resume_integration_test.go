package main

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"montara-mail-agent/api/internal/app"
	"montara-mail-agent/api/internal/dtos"
	"montara-mail-agent/api/internal/lib/markitdown"
)

func postResume(call callFunc, token, name, file string) (int, map[string]any) {
	var form bytes.Buffer
	w := multipart.NewWriter(&form)
	part, _ := w.CreateFormFile("file", name)
	_, _ = part.Write([]byte(file))
	w.Close()
	return call(http.MethodPost, "/v1/me/resumes", token, form.Bytes(), "Content-Type", w.FormDataContentType())
}

func uploadResume(t *testing.T, call callFunc, token, name, file string) (id string) {
	t.Helper()
	status, out := postResume(call, token, name, file)
	if status != http.StatusCreated {
		t.Fatalf("upload %s: %d %v", name, status, out)
	}
	return data(out)["id"].(string)
}

// testResumes covers the CVs of the signed-in user: upload, limits, correcting
// the text, and that nobody else reaches them. It returns one CV of userToken's.
func testResumes(t *testing.T, call callFunc, application *app.Application, userToken, superToken string) string {
	t.Helper()
	const path = "/v1/me/resumes"
	must := func(what string, status, want int, out map[string]any) {
		t.Helper()
		if status != want {
			t.Fatalf("%s: %d %v, want %d", what, status, out, want)
		}
	}

	status, out := postResume(call, userToken, "cv.pdf", "%PDF-1.7 cv")
	must("upload without a converter", status, http.StatusServiceUnavailable, out)

	// The container's answers: apps/markitdown/server.py.
	var second int
	converter := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		file, _ := io.ReadAll(r.Body)
		switch {
		case bytes.Contains(file, []byte("broken")):
			w.WriteHeader(http.StatusUnprocessableEntity)
		case bytes.Contains(file, []byte("complex")):
			w.WriteHeader(http.StatusGatewayTimeout)
		case bytes.Contains(file, []byte("twice")):
			// The same user uploads another one while this one is converted.
			second, _ = postResume(call, userToken, "cv.pdf", "%PDF-1.7 cv")
			w.WriteHeader(http.StatusUnprocessableEntity)
		case bytes.Contains(file, []byte("busy")):
			w.WriteHeader(http.StatusServiceUnavailable)
		case bytes.Contains(file, []byte("scan")):
			_, _ = w.Write([]byte("\n \f"))
		case bytes.Contains(file, []byte("novel")):
			_, _ = w.Write([]byte(strings.Repeat("a", dtos.MaxResumeLen+1)))
		default:
			_, _ = w.Write([]byte("# Three years of Go\n"))
		}
	}))
	t.Cleanup(converter.Close)
	application.Markitdown = markitdown.New(converter.URL)

	for _, tc := range []struct {
		what, name, file string
		want             int
	}{
		{"a web page", "cv.html", "<html>", http.StatusBadRequest},
		{"an old Word file", "cv.doc", "\xd0\xcf\x11\xe0", http.StatusBadRequest},
		{"a page named PDF", "cv.pdf", "<html>", http.StatusBadRequest},
		{"a broken file", "cv.pdf", "%PDF-1.7 broken", http.StatusBadRequest},
		{"a file that is too complex", "cv.pdf", "%PDF-1.7 complex", http.StatusBadRequest},
		{"two files at once", "cv.pdf", "%PDF-1.7 twice", http.StatusBadRequest},
		{"a scan", "cv.pdf", "%PDF-1.7 scan", http.StatusBadRequest},
		{"too much text", "cv.pdf", "%PDF-1.7 novel", http.StatusBadRequest},
		{"too large a file", "cv.pdf", "%PDF-1.7" + strings.Repeat(" ", dtos.MaxResumeBytes), http.StatusBadRequest},
		{"a busy converter", "cv.pdf", "%PDF-1.7 busy", http.StatusBadGateway},
	} {
		status, out = postResume(call, userToken, tc.name, tc.file)
		must("upload "+tc.what, status, tc.want, out)
	}
	if _, out = call(http.MethodGet, path, userToken, nil); len(list(out)) != 0 {
		t.Fatalf("CVs after refused uploads: %v", out)
	}

	if second != http.StatusTooManyRequests {
		t.Fatalf("upload during another one: %d", second)
	}

	id := uploadResume(t, call, userToken, ".pdf", "%PDF-1.7 cv")
	if _, out = call(http.MethodGet, path+"/"+id, userToken, nil); data(out)["name"] != "CV" {
		t.Fatalf("CV without a file name: %v", out)
	}
	status, out = call(http.MethodDelete, path+"/"+id, userToken, nil)
	must("delete the nameless CV", status, http.StatusOK, out)

	id = uploadResume(t, call, userToken, "../My CV.docx", "PK\x03\x04 cv")
	_, out = call(http.MethodGet, path, userToken, nil)
	if rows := list(out); len(rows) != 1 {
		t.Fatalf("CVs: %v", out)
	} else if row := rows[0].(map[string]any); row["name"] != "My CV" || row["file_name"] != "My CV.docx" || row["file_size"] != float64(7) || row["content"] != nil {
		t.Fatalf("listed CV: %v", row)
	}
	if _, out = call(http.MethodGet, path+"/"+id, userToken, nil); data(out)["content"] != "# Three years of Go" {
		t.Fatalf("converted CV: %v", out)
	}

	status, out = call(http.MethodPut, path+"/"+id, userToken, map[string]string{"name": "Go", "content": " "})
	must("empty a CV", status, http.StatusBadRequest, out)
	status, out = call(http.MethodPut, path+"/"+id, userToken, map[string]string{"name": "Go", "content": strings.Repeat("a", dtos.MaxResumeLen+1)})
	must("CV over the limit", status, http.StatusUnprocessableEntity, out)
	status, out = call(http.MethodPut, path+"/"+id, userToken, map[string]string{"name": "Go", "content": "# Five years of Go\n"})
	must("correct a CV", status, http.StatusOK, out)
	if _, out = call(http.MethodGet, path+"/"+id, userToken, nil); data(out)["content"] != "# Five years of Go" || data(out)["name"] != "Go" {
		t.Fatalf("corrected CV: %v", out)
	}

	// Another user, a super user included, finds none of it.
	edit := map[string]string{"name": "Mine", "content": "Mine"}
	for _, request := range [][2]string{{http.MethodGet, ""}, {http.MethodGet, "/file"}, {http.MethodPut, ""}, {http.MethodDelete, ""}} {
		status, out = call(request[0], path+"/"+id+request[1], superToken, edit)
		must(request[0]+" another user's CV"+request[1], status, http.StatusNotFound, out)
	}
	if _, out = call(http.MethodGet, path, superToken, nil); len(list(out)) != 0 {
		t.Fatalf("another user's list: %v", out)
	}

	// The limit counts what is kept, not what was ever uploaded.
	extra := make([]string, dtos.MaxResumes-1)
	for i := range extra {
		extra[i] = uploadResume(t, call, userToken, "cv.pdf", "%PDF-1.7 cv")
	}
	status, out = postResume(call, userToken, "cv.pdf", "%PDF-1.7 cv")
	must("upload one CV too many", status, http.StatusConflict, out)
	for _, other := range extra {
		status, out = call(http.MethodDelete, path+"/"+other, userToken, nil)
		must("delete a CV", status, http.StatusOK, out)
	}
	return id
}
