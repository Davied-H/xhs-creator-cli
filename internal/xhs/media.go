package xhs

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

type ImageUploadResult struct {
	Path        string `json:"path"`
	FileID      string `json:"fileId"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	MIMEType    string `json:"mimeType"`
	SizeBytes   int64  `json:"sizeBytes"`
	UploadHost  string `json:"uploadHost"`
	StorageType int    `json:"storageType"`
}

type ImageFileInfo struct {
	Path      string `json:"path"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	MIMEType  string `json:"mimeType"`
	SizeBytes int64  `json:"sizeBytes"`
}

type uploadPermitResponse struct {
	Code    int  `json:"code"`
	Success bool `json:"success"`
	Data    struct {
		Result struct {
			Success bool `json:"success"`
		} `json:"result"`
		UploadTempPermits []UploadPermit `json:"uploadTempPermits"`
	} `json:"data"`
}

type UploadPermit struct {
	UploadAddr  string   `json:"uploadAddr"`
	Token       string   `json:"token"`
	FileIDs     []string `json:"fileIds"`
	StorageType int      `json:"storageType"`
	CloudType   int      `json:"cloudType"`
	UploadID    int      `json:"uploadId"`
	ExpireTime  int64    `json:"expireTime"`
}

func (c *Client) UploadImages(ctx context.Context, paths []string) ([]ImageUploadResult, error) {
	if len(paths) == 0 {
		return nil, fmt.Errorf("至少需要一张图片")
	}
	infos := make([]ImageFileInfo, 0, len(paths))
	for _, path := range paths {
		info, err := InspectImage(path)
		if err != nil {
			return nil, err
		}
		infos = append(infos, info)
	}
	permit, err := c.uploadPermit(ctx, len(infos))
	if err != nil {
		return nil, err
	}
	if len(permit.FileIDs) < len(infos) {
		return nil, fmt.Errorf("上传授权 fileIds 数量不足：got %d want %d", len(permit.FileIDs), len(infos))
	}
	out := make([]ImageUploadResult, 0, len(infos))
	for i, info := range infos {
		fileID := permit.FileIDs[i]
		if err := c.putImage(ctx, permit, fileID, info); err != nil {
			return nil, err
		}
		out = append(out, ImageUploadResult{
			Path:        info.Path,
			FileID:      fileID,
			Width:       info.Width,
			Height:      info.Height,
			MIMEType:    info.MIMEType,
			SizeBytes:   info.SizeBytes,
			UploadHost:  permit.UploadAddr,
			StorageType: permit.StorageType,
		})
	}
	return out, nil
}

func (c *Client) uploadPermit(ctx context.Context, count int) (*UploadPermit, error) {
	path := fmt.Sprintf("/api/media/v1/upload/creator/permit?biz_name=spectrum&scene=image&file_count=%d&version=1&source=web", count)
	var out uploadPermitResponse
	err := c.requestJSON(ctx, RequestSpec{
		Name:     "upload:image-permit",
		Method:   http.MethodGet,
		URL:      c.CreatorBaseURL + path,
		SignPath: path,
		Referer:  c.CreatorBaseURL + "/publish/publish?source=official",
		Origin:   c.CreatorBaseURL,
		Signed:   true,
	}, nil, &out)
	if err != nil {
		return nil, err
	}
	permit := PickUploadPermit(out.Data.UploadTempPermits)
	if permit == nil {
		return nil, fmt.Errorf("未获取到可用图片上传授权")
	}
	return permit, nil
}

func (c *Client) putImage(ctx context.Context, permit *UploadPermit, fileID string, info ImageFileInfo) error {
	file, err := os.Open(info.Path)
	if err != nil {
		return fmt.Errorf("读取图片失败: %w", err)
	}
	defer file.Close()
	uploadURL := fmt.Sprintf("https://%s/%s", permit.UploadAddr, fileID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, uploadURL, file)
	if err != nil {
		return err
	}
	req.ContentLength = info.SizeBytes
	req.Header.Set("Authorization", permit.Token)
	req.Header.Set("X-Cos-Security-Token", permit.Token)
	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("Content-Type", info.MIMEType)
	req.Header.Set("Referer", c.CreatorBaseURL+"/")
	req.Header.Set("User-Agent", userAgent())
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("图片上传失败 HTTP %d: %s", resp.StatusCode, RedactSensitive(string(data)))
	}
	return nil
}

func PickUploadPermit(permits []UploadPermit) *UploadPermit {
	for _, permit := range permits {
		if permit.StorageType == 5 && permit.UploadAddr != "" && permit.Token != "" && len(permit.FileIDs) > 0 {
			p := permit
			return &p
		}
	}
	for _, permit := range permits {
		if permit.UploadAddr != "" && permit.Token != "" && len(permit.FileIDs) > 0 {
			p := permit
			return &p
		}
	}
	return nil
}

func InspectImage(path string) (ImageFileInfo, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return ImageFileInfo{}, err
	}
	stat, err := os.Stat(abs)
	if err != nil {
		return ImageFileInfo{}, fmt.Errorf("图片不存在 %s: %w", path, err)
	}
	if stat.IsDir() {
		return ImageFileInfo{}, fmt.Errorf("图片路径是目录：%s", path)
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return ImageFileInfo{}, fmt.Errorf("读取图片失败 %s: %w", path, err)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return ImageFileInfo{}, fmt.Errorf("无法解析图片尺寸 %s: %w", path, err)
	}
	mimeType := mime.TypeByExtension(strings.ToLower(filepath.Ext(abs)))
	if mimeType == "" {
		mimeType = http.DetectContentType(data)
	}
	if format == "jpeg" {
		mimeType = "image/jpeg"
	} else if format != "" {
		mimeType = "image/" + format
	}
	if !strings.HasPrefix(mimeType, "image/") {
		return ImageFileInfo{}, fmt.Errorf("不支持的图片类型：%s", mimeType)
	}
	return ImageFileInfo{
		Path:      abs,
		Width:     cfg.Width,
		Height:    cfg.Height,
		MIMEType:  mimeType,
		SizeBytes: stat.Size(),
	}, nil
}

func imageExtraInfo(info ImageUploadResult) string {
	value := map[string]any{
		"mimeType": info.MIMEType,
		"image_metadata": map[string]any{
			"origin_size": float64(info.SizeBytes) / 1024,
		},
	}
	data, _ := json.Marshal(value)
	return string(data)
}
