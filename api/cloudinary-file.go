package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

type FileInfo struct {
	PublicID     string `json:"public_id"`
	ResourceType string `json:"resource_type"`
	Format       string `json:"format"`
	Bytes        int64  `json:"bytes"`
	SecureURL    string `json:"secure_url"`
}

var fileClient = &http.Client{Timeout: 60 * time.Second}

func (c *Cloudinary) UploadFile(ctx context.Context, data []byte, name, folder string) (FileInfo, error) {
	body, contentType, err := c.fileForm(data, name, folder)
	if err != nil {
		return FileInfo{}, err
	}

	endpoint := fmt.Sprintf("https://api.cloudinary.com/v1_1/%s/auto/upload", c.CloudName)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, body)
	if err != nil {
		return FileInfo{}, fmt.Errorf("Error creating upload request: %w", err)
	}
	req.Header.Set("Content-Type", contentType)

	res, err := fileClient.Do(req)
	if err != nil {
		return FileInfo{}, fmt.Errorf("Error uploading file: %w", err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return FileInfo{}, &ApiError{Status: res.StatusCode, RetryAfter: retryAfter(res.Header)}
	}

	var info FileInfo
	if err := json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&info); err != nil {
		return FileInfo{}, fmt.Errorf("Error decoding upload response: %w", err)
	}
	return info, nil
}

func (c *Cloudinary) fileForm(data []byte, name, folder string) (*bytes.Buffer, string, error) {
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	toSign := "timestamp=" + ts
	if folder != "" {
		toSign = "folder=" + folder + "&" + toSign
	}

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fields := map[string]string{"api_key": c.APIKey, "timestamp": ts, "signature": c.sign(toSign)}
	if folder != "" {
		fields["folder"] = folder
	}
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			return nil, "", err
		}
	}

	part, err := w.CreateFormFile("file", name)
	if err != nil {
		return nil, "", err
	}
	if _, err := part.Write(data); err != nil {
		return nil, "", err
	}
	if err := w.Close(); err != nil {
		return nil, "", err
	}
	return &buf, w.FormDataContentType(), nil
}

func (c *Cloudinary) DeleteFile(ctx context.Context, publicID, resourceType string) error {
	headers := []map[string]string{{"Authorization": c.basicAuth()}}

	q := url.Values{}
	q.Add("public_ids[]", publicID)

	res, err := NewDelete[deleteResponse](
		ctx,
		fmt.Sprintf("https://api.cloudinary.com/v1_1/%s/resources/%s/upload?%s", c.CloudName, url.PathEscape(resourceType), q.Encode()),
		RequestOptions{Headers: &headers},
	)
	if err != nil {
		return err
	}

	status := res.Data.Deleted[publicID]
	if status != "deleted" && status != "not_found" {
		return fmt.Errorf("cloudinary delete failed for %s: %q", publicID, status)
	}
	return nil
}
