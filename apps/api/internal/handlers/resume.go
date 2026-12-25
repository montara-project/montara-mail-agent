package handlers

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"montara-mail-agent/api/internal/app"
	"montara-mail-agent/api/internal/dtos"
	"montara-mail-agent/api/internal/lib"
	"montara-mail-agent/api/internal/lib/anydoc"
	"montara-mail-agent/api/internal/lib/apperr"
	"montara-mail-agent/api/internal/lib/constant"
	"montara-mail-agent/api/internal/models"
)

const (
	typePDF  = "application/pdf"
	typeDOCX = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
)

// resumeHandler serves the signed-in user's CVs, which job applications are
// written from. Nobody else reads them, members of their organizations included.
type resumeHandler struct {
	app *app.Application
	// converting holds the users whose upload is being converted. The server
	// converts two files at a time: one user must not take both places.
	// ponytail: per API process; count in PostgreSQL if several of them run.
	converting sync.Map
}

func (h *resumeHandler) List(c fiber.Ctx) error {
	uid, err := lib.ContextGetUID(c)
	if err != nil {
		return apperr.ErrUnauthorized
	}
	resumes, err := h.app.Repositories.Resume.List(c.Context(), uid)
	if err != nil {
		return err
	}
	return dtos.List(c, resumes, dtos.ListMeta(len(resumes), 0, len(resumes)))
}

func (h *resumeHandler) Get(c fiber.Ctx) error {
	uid, id, err := h.path(c)
	if err != nil {
		return err
	}
	resume, err := h.app.Repositories.Resume.Get(c.Context(), uid, id)
	if err != nil {
		return err
	}
	return dtos.OK(c, resume)
}

// Create converts an uploaded PDF or DOCX to Markdown and keeps both.
func (h *resumeHandler) Create(c fiber.Ctx) error {
	uid, err := lib.ContextGetUID(c)
	if err != nil {
		return apperr.ErrUnauthorized
	}
	header, err := c.FormFile("file")
	if err != nil {
		return apperr.New(apperr.KindBadRequest, "choose a PDF or DOCX file")
	}
	if header.Size > dtos.MaxResumeBytes {
		return apperr.New(apperr.KindBadRequest, "the file may be at most %d MB", dtos.MaxResumeBytes>>20)
	}
	upload, err := header.Open()
	if err != nil {
		return err
	}
	defer upload.Close()
	file, err := io.ReadAll(upload)
	if err != nil {
		return err
	}
	fileName := attachmentName(header.Filename)
	contentType, err := resumeType(fileName, file)
	if err != nil {
		return err
	}

	if _, busy := h.converting.LoadOrStore(uid, true); busy {
		return apperr.New(apperr.KindTooManyRequests, "your other CV is still being read, try again in a moment")
	}
	defer h.converting.Delete(uid)
	content, err := h.app.Anydoc.Convert(c.Context(), strings.ToLower(strings.TrimPrefix(path.Ext(fileName), ".")), file)
	if errors.Is(err, anydoc.ErrUnreadable) || errors.Is(err, anydoc.ErrTooComplex) {
		// The file's fault, unless it happens to every file.
		h.app.Logger.Warn("resume: file refused", "size", len(file), "type", contentType, "error", err)
	}
	switch {
	case errors.Is(err, anydoc.ErrNotInstalled):
		return apperr.New(apperr.KindUnavailable, "CV upload is not set up on this server")
	case errors.Is(err, anydoc.ErrUnreadable):
		return apperr.New(apperr.KindBadRequest, "this file could not be read: it may be damaged or protected with a password")
	case errors.Is(err, anydoc.ErrNeedsOCR):
		return apperr.New(apperr.KindBadRequest, "this file has a page without text, such as a scan or a picture: remove that page, or upload the CV as DOCX")
	case errors.Is(err, anydoc.ErrBusy):
		return apperr.New(apperr.KindUnavailable, "too many CVs are being read, try again in a moment")
	case errors.Is(err, anydoc.ErrTooComplex):
		return apperr.New(apperr.KindBadRequest, "this file is too complex to read: export a simpler version")
	case err != nil:
		h.app.Logger.Error("resume: conversion failed", "error", err)
		return apperr.New(apperr.KindBadGateway, "the file could not be converted, try again")
	case content == "":
		return apperr.New(apperr.KindBadRequest, "no text found in this file: export it again from the program it was written in")
	case utf8.RuneCountInString(content) > dtos.MaxResumeLen:
		return apperr.New(apperr.KindBadRequest, "this file holds more than %d characters of text, too long for a CV", dtos.MaxResumeLen)
	}

	resume := models.Resume{
		UserID:      uid,
		Name:        cmp.Or(strings.TrimSpace(strings.TrimSuffix(fileName, path.Ext(fileName))), "CV"),
		Content:     content,
		FileName:    fileName,
		ContentType: contentType,
	}
	if err := h.app.Repositories.Resume.Insert(c.Context(), &resume, file, dtos.MaxResumes); err != nil {
		return err
	}
	h.record(c, "Added the CV %q", resume.Name)
	return dtos.Created(c, resume, "CV added")
}

func (h *resumeHandler) Update(c fiber.Ctx) error {
	uid, id, err := h.path(c)
	if err != nil {
		return err
	}
	var body dtos.ResumeBody
	if err := lib.ValidateRequestBody(c, &body); err != nil {
		return err
	}
	name, content := strings.TrimSpace(body.Name), strings.TrimSpace(body.Content)
	if name == "" || content == "" {
		return apperr.New(apperr.KindBadRequest, "a CV needs a name and text")
	}
	resume, err := h.app.Repositories.Resume.Update(c.Context(), uid, id, name, content)
	if err != nil {
		return err
	}
	h.record(c, "Updated the CV %q", resume.Name)
	return dtos.OK(c, resume)
}

func (h *resumeHandler) Delete(c fiber.Ctx) error {
	uid, id, err := h.path(c)
	if err != nil {
		return err
	}
	if err := h.app.Repositories.Resume.Delete(c.Context(), uid, id); err != nil {
		return err
	}
	h.record(c, "Deleted a CV")
	return dtos.OK(c, fiber.Map{"id": id})
}

// File downloads a CV as it was uploaded.
func (h *resumeHandler) File(c fiber.Ctx) error {
	uid, id, err := h.path(c)
	if err != nil {
		return err
	}
	name, contentType, file, err := h.app.Repositories.Resume.File(c.Context(), uid, id)
	if err != nil {
		return err
	}
	// Downloaded, never shown on the API's own origin.
	c.Attachment(name)
	c.Set(fiber.HeaderContentType, contentType)
	c.Set(fiber.HeaderXContentTypeOptions, "nosniff")
	c.Set(fiber.HeaderCacheControl, "private, no-store")
	return c.Send(file)
}

// path is the caller and the CV id in the path.
func (h *resumeHandler) path(c fiber.Ctx) (uid, id uuid.UUID, err error) {
	if uid, err = lib.ContextGetUID(c); err != nil {
		return uid, id, apperr.ErrUnauthorized
	}
	id, err = pathID(c, "CV")
	return uid, id, err
}

func (h *resumeHandler) record(c fiber.Ctx, format string, args ...any) {
	recordActivity(c, h.app, uuid.Nil, constant.ActivityProfileUpdated, fmt.Sprintf(format, args...), nil)
}

// resumeType is the media type of an uploaded CV, from its name and its first
// bytes. What the browser says about the file is not used.
func resumeType(name string, file []byte) (string, error) {
	switch strings.ToLower(path.Ext(name)) {
	case ".pdf":
		// Readers accept a few stray bytes before the header.
		if bytes.Contains(file[:min(len(file), 1024)], []byte("%PDF-")) {
			return typePDF, nil
		}
	case ".docx":
		if bytes.HasPrefix(file, []byte("PK\x03\x04")) {
			return typeDOCX, nil
		}
	case ".doc":
		return "", apperr.New(apperr.KindBadRequest, "old Word files (.doc) are not supported: save it as .docx or PDF")
	default:
		return "", apperr.New(apperr.KindBadRequest, "upload a PDF or DOCX file")
	}
	return "", apperr.New(apperr.KindBadRequest, "this is not a valid %s file", strings.ToUpper(strings.TrimPrefix(path.Ext(name), ".")))
}
