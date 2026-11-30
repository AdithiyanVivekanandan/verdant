package api

import (
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	"verdant/api/internal/models"
	"verdant/api/internal/services"
)

func (a *App) CreateVisionUploadURL(c *fiber.Ctx) error {
	profile, ok := c.Locals("profile").(*models.Profile)
	if !ok || profile == nil {
		return unauthorized(c, "Unauthorized")
	}
	var body struct {
		Filename  string `json:"filename"`
		MimeType  string `json:"mime_type"`
		FileBytes int    `json:"file_bytes"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Invalid upload metadata payload")
	}
	if body.FileBytes <= 0 {
		body.FileBytes = 1024
	}
	out, err := a.VisionSvc.CreateSignedUploadURL(c.Context(), profile.ID, body.Filename, body.MimeType, body.FileBytes)
	if err != nil {
		if errors.Is(err, services.ErrImageTooLarge) {
			return fail(c, fiber.StatusRequestEntityTooLarge, err.Error())
		}
		if errors.Is(err, services.ErrUnsupportedImageType) {
			return fail(c, fiber.StatusUnsupportedMediaType, err.Error())
		}
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	return c.JSON(out)
}

func (a *App) DiagnoseCropPhoto(c *fiber.Ctx) error {
	profile, ok := c.Locals("profile").(*models.Profile)
	if !ok || profile == nil {
		return unauthorized(c, "Unauthorized")
	}

	fh, err := c.FormFile("image")
	if err != nil || fh == nil {
		fh, err = c.FormFile("file")
	}
	if err != nil || fh == nil {
		return fail(c, fiber.StatusBadRequest, "Missing multipart image file field 'image'")
	}
	if fh.Size > services.MaxVisionUploadBytes {
		return fail(c, fiber.StatusRequestEntityTooLarge, services.ErrImageTooLarge.Error())
	}

	f, err := fh.Open()
	if err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not open uploaded image")
	}
	defer f.Close()

	limited := io.LimitReader(f, services.MaxVisionUploadBytes+1)
	raw, err := io.ReadAll(limited)
	if err != nil {
		return fail(c, fiber.StatusBadRequest, "Failed to read uploaded image")
	}
	if len(raw) > services.MaxVisionUploadBytes {
		return fail(c, fiber.StatusRequestEntityTooLarge, services.ErrImageTooLarge.Error())
	}

	var fieldIDPtr *int
	if rawFID := strings.TrimSpace(c.FormValue("field_id")); rawFID != "" {
		fid, convErr := strconv.Atoi(rawFID)
		if convErr != nil || fid <= 0 {
			return fail(c, fiber.StatusBadRequest, "Invalid field_id")
		}
		fieldIDPtr = &fid
	}
	cropHint := c.FormValue("crop")
	lang := c.FormValue("language")
	if strings.TrimSpace(lang) == "" {
		lang = profile.PreferredLanguage
	}

	res, err := a.VisionSvc.Diagnose(c.Context(), profile.ID, fh.Filename, cropHint, lang, raw, fieldIDPtr)
	if err != nil {
		if errors.Is(err, services.ErrUnsupportedImageType) {
			return fail(c, fiber.StatusUnsupportedMediaType, err.Error())
		}
		if errors.Is(err, services.ErrImageTooLarge) {
			return fail(c, fiber.StatusRequestEntityTooLarge, err.Error())
		}
		if errors.Is(err, services.ErrEmptyImage) {
			return fail(c, fiber.StatusBadRequest, err.Error())
		}
		if errors.Is(err, services.ErrFieldNotOwned) {
			return fail(c, fiber.StatusNotFound, err.Error())
		}
		return fail(c, fiber.StatusInternalServerError, err.Error())
	}
	return c.Status(fiber.StatusCreated).JSON(res)
}

func (a *App) ListDiagnoses(c *fiber.Ctx) error {
	profile, ok := c.Locals("profile").(*models.Profile)
	if !ok || profile == nil {
		return unauthorized(c, "Unauthorized")
	}
	var fieldIDPtr *int
	if rawFID := strings.TrimSpace(c.Query("field_id")); rawFID != "" {
		fid, err := strconv.Atoi(rawFID)
		if err != nil || fid <= 0 {
			return fail(c, fiber.StatusBadRequest, "Invalid field_id")
		}
		fieldIDPtr = &fid
	}
	limit := 20
	if rawLim := strings.TrimSpace(c.Query("limit")); rawLim != "" {
		if v, err := strconv.Atoi(rawLim); err == nil && v > 0 {
			limit = v
		}
	}
	items, err := a.VisionSvc.ListDiagnoses(c.Context(), profile.ID, fieldIDPtr, limit)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to list diagnoses")
	}
	return c.JSON(fiber.Map{"diagnoses": items})
}
