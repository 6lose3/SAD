package api

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	_ "golang.org/x/image/webp"

	"sad/be/internal/httpx"
	"sad/be/internal/store"
)

func (s *Server) saveProfile(w http.ResponseWriter, r *http.Request) {
	user := s.browser(w, r)
	if user == nil {
		return
	}
	var input struct {
		Name       string `json:"name"`
		Department string `json:"department"`
		Grade      string `json:"grade"`
	}
	if !httpx.Decode(w, r, &input, 2048) {
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	input.Department = strings.TrimSpace(input.Department)
	grades := map[string]bool{"": true, "2026 级": true, "2025 级": true, "2024 级": true, "2023 级": true, "研究生": true, "其他": true}
	if input.Name == "" || utf8.RuneCountInString(input.Name) > 20 || utf8.RuneCountInString(input.Department) > 50 || !grades[input.Grade] {
		httpx.Fail(w, r, httpx.NewFault(400, "INVALID_PROFILE", "昵称应为 1–20 字，院系不超过 50 字，请选择有效年级"))
		return
	}
	if err := s.state.SaveProfile(r.Context(), user.Identity.StudentID, input.Name, input.Department, input.Grade); err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, r, input)
}

func (s *Server) savePreferences(w http.ResponseWriter, r *http.Request) {
	user := s.browser(w, r)
	if user == nil {
		return
	}
	var input store.Preferences
	if !httpx.Decode(w, r, &input, 1024) {
		return
	}
	if err := s.state.SavePreferences(r.Context(), user.Identity.StudentID, input); err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, r, input)
}

func (s *Server) saveUsageThreshold(w http.ResponseWriter, r *http.Request) {
	user := s.browser(w, r)
	if user == nil {
		return
	}
	var input struct {
		UsageThreshold int `json:"usageThreshold"`
	}
	if !httpx.Decode(w, r, &input, 1024) {
		return
	}
	if input.UsageThreshold < 1 || input.UsageThreshold > 100 {
		httpx.Fail(w, r, httpx.NewFault(400, "INVALID_THRESHOLD", "额度预警阈值应为 1–100 的整数"))
		return
	}
	if err := s.state.SaveUsageThreshold(r.Context(), user.Identity.StudentID, input.UsageThreshold); err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, r, input)
}

const maxAvatarSize = 2 << 20

var imageName = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.(jpg|png|webp)$`)

func (s *Server) uploadAvatar(w http.ResponseWriter, r *http.Request) {
	user := s.browser(w, r)
	if user == nil {
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxAvatarSize))
	if err != nil {
		httpx.Fail(w, r, httpx.NewFault(413, "IMAGE_TOO_LARGE", "请选择 2 MB 以内的图片"))
		return
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	contentTypes := map[string]string{"jpeg": "image/jpeg", "png": "image/png", "webp": "image/webp"}
	if err != nil || contentTypes[format] == "" || cfg.Width > 4096 || cfg.Height > 4096 {
		httpx.Fail(w, r, httpx.NewFault(400, "INVALID_IMAGE", "请选择有效的 JPG、PNG 或 WebP 图片，宽高不超过 4096 像素"))
		return
	}
	if _, _, err := image.Decode(bytes.NewReader(data)); err != nil {
		httpx.Fail(w, r, httpx.NewFault(400, "INVALID_IMAGE", "图片文件不完整或已损坏"))
		return
	}
	ext := format
	if ext == "jpeg" {
		ext = "jpg"
	}
	name := uuid.NewString() + "." + ext
	if err := s.images.Put(r.Context(), user.Identity.StudentID+"/"+name, data, contentTypes[format]); err != nil {
		s.fail(w, r, err)
		return
	}
	url := "/api/images/" + name
	if err := s.state.SaveAvatar(r.Context(), user.Identity.StudentID, url); err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, r, map[string]string{"avatar": url})
}

func (s *Server) image(w http.ResponseWriter, r *http.Request) {
	user := s.browser(w, r)
	if user == nil {
		return
	}
	name := r.PathValue("name")
	if !imageName.MatchString(name) {
		httpx.Fail(w, r, httpx.NewFault(404, "IMAGE_NOT_FOUND", "图片不存在"))
		return
	}
	body, contentType, size, err := s.images.Open(r.Context(), user.Identity.StudentID+"/"+name)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	defer body.Close()
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", fmt.Sprint(size))
	w.Header().Set("Cache-Control", "private, no-store")
	if _, err := io.Copy(w, body); err != nil {
		s.logger.Error("image response failed", "requestId", httpx.ID(r.Context()))
	}
}
