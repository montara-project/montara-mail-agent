package handlers

import (
	"strings"
	"testing"
)

func TestResumeType(t *testing.T) {
	for _, tc := range []struct{ name, file, want string }{
		{"cv.pdf", "%PDF-1.7", typePDF},
		{"CV.PDF", "\xef\xbb\xbf%PDF-1.7", typePDF},
		{"cv.docx", "PK\x03\x04", typeDOCX},
		{"cv.docx", "%PDF-1.7", ""},
		{"cv.pdf", "PK\x03\x04", ""},
		{"cv.pdf", strings.Repeat(" ", 2000) + "%PDF-1.7", ""},
		{"cv.pdf", "", ""},
		{"cv.doc", "\xd0\xcf\x11\xe0", ""},
		{"cv.html", "<html>", ""},
		{"cv", "%PDF-1.7", ""},
	} {
		if got, err := resumeType(tc.name, []byte(tc.file)); got != tc.want || (err == nil) != (tc.want != "") {
			t.Errorf("%s %.10q: %q, %v", tc.name, tc.file, got, err)
		}
	}
}
