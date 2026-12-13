package admin

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

const announcementMediaMaxBytes int64 = 150 << 20

var announcementMediaTypes = map[string]string{
	".mp4": "video/mp4", ".webm": "video/webm",
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp",
}

func announcementMediaDir() string { return filepath.Join("data", "public", "announcements") }

// UploadMedia stores a bounded announcement image/video outside the embedded frontend bundle.
func (h *AnnouncementHandler) UploadMedia(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, announcementMediaMaxBytes+(1<<20))
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		response.BadRequest(c, "请选择图片或视频文件（最大 150 MiB）")
		return
	}
	defer file.Close()
	ext := strings.ToLower(filepath.Ext(filepath.Base(header.Filename)))
	contentType, ok := announcementMediaTypes[ext]
	if !ok || header.Size <= 0 || header.Size > announcementMediaMaxBytes {
		response.BadRequest(c, "仅支持 PNG/JPEG/GIF/WebP 图片及 MP4/WebM 视频，文件最大 150 MiB")
		return
	}

	var randomName [16]byte
	if _, err = rand.Read(randomName[:]); err != nil {
		response.Error(c, http.StatusInternalServerError, "无法生成媒体文件名")
		return
	}
	if err = os.MkdirAll(announcementMediaDir(), 0755); err != nil {
		response.Error(c, http.StatusInternalServerError, "无法创建媒体目录")
		return
	}
	name := hex.EncodeToString(randomName[:]) + ext
	tmp, err := os.CreateTemp(announcementMediaDir(), ".upload-*")
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "无法保存媒体文件")
		return
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err = tmp.Chmod(0644); err != nil {
		_ = tmp.Close()
		response.Error(c, 500, "无法保存媒体文件")
		return
	}
	size, err := io.Copy(tmp, io.LimitReader(file, announcementMediaMaxBytes+1))
	if err == nil && size <= announcementMediaMaxBytes {
		var signature [12]byte
		_, _ = tmp.Seek(0, io.SeekStart)
		_, err = io.ReadFull(tmp, signature[:])
		if err == nil && !validAnnouncementMedia(ext, signature[:]) {
			err = errors.New("媒体文件内容与扩展名不匹配")
		}
	}
	closeErr := tmp.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil || size == 0 || size > announcementMediaMaxBytes {
		response.BadRequest(c, "媒体文件无效或超过 150 MiB")
		return
	}
	if err = os.Rename(tmpPath, filepath.Join(announcementMediaDir(), name)); err != nil {
		response.Error(c, 500, "无法完成媒体文件保存")
		return
	}
	response.Success(c, gin.H{"url": "/api/v1/announcement-media/" + name, "filename": name, "size": size, "content_type": contentType})
}

func validAnnouncementMedia(ext string, b []byte) bool {
	switch ext {
	case ".mp4":
		return len(b) >= 8 && string(b[4:8]) == "ftyp"
	case ".webm":
		return len(b) >= 4 && b[0] == 0x1a && b[1] == 0x45 && b[2] == 0xdf && b[3] == 0xa3
	case ".png":
		return len(b) >= 8 && string(b[:8]) == "\x89PNG\r\n\x1a\n"
	case ".jpg", ".jpeg":
		return len(b) >= 3 && b[0] == 0xff && b[1] == 0xd8 && b[2] == 0xff
	case ".gif":
		return len(b) >= 6 && (string(b[:6]) == "GIF87a" || string(b[:6]) == "GIF89a")
	case ".webp":
		return len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP"
	default:
		return false
	}
}

// ServeMedia serves only generated flat filenames and supports HTTP byte ranges for video seeking.
func (h *AnnouncementHandler) ServeMedia(c *gin.Context) {
	name := filepath.Base(c.Param("filename"))
	if name != c.Param("filename") || strings.HasPrefix(name, ".") {
		http.NotFound(c.Writer, c.Request)
		return
	}
	ext := strings.ToLower(filepath.Ext(name))
	contentType, ok := announcementMediaTypes[ext]
	if !ok {
		http.NotFound(c.Writer, c.Request)
		return
	}
	f, err := os.Open(filepath.Join(announcementMediaDir(), name))
	if err != nil {
		http.NotFound(c.Writer, c.Request)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(c.Writer, c.Request)
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "public, max-age=31536000, immutable")
	c.Header("Content-Disposition", fmt.Sprintf("inline; filename=%q", name))
	c.Header("Content-Type", contentType)
	http.ServeContent(c.Writer, c.Request, name, info.ModTime(), f)
}
