package api

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/url"
	"strconv"
	"time"
)

type Cloudinary struct {
	CloudName string
	APIKey    string
	APISecret string
}

type ImageInfo struct {
	AssetID   string `json:"asset_id"`
	PublicID  string `json:"public_id"`
	Format    string `json:"format"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Bytes     int    `json:"bytes"`
	SecureURL string `json:"secure_url"`
}

type uploadBody struct {
	File      string `json:"file"`
	APIKey    string `json:"api_key"`
	Timestamp int64  `json:"timestamp"`
	Signature string `json:"signature"`
	Folder    string `json:"folder,omitempty"`
}

type deleteResponse struct {
	Deleted map[string]string `json:"deleted"`
}

func NewCloudinary(CloudName string,
	APIKey string,
	APISecret string) *Cloudinary {
	return &Cloudinary{CloudName: CloudName, APIKey: APIKey, APISecret: APISecret}
}

func (c *Cloudinary) sign(signed string) string {
	sum := sha1.Sum([]byte(signed + c.APISecret))
	return hex.EncodeToString(sum[:])
}

func (c *Cloudinary) basicAuth() string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(c.APIKey+":"+c.APISecret))
}

func (c *Cloudinary) UploadImage(ctx context.Context, data []byte, mime, folder string) (ImageInfo, error) {
	ts := time.Now().Unix()

	toSign := "timestamp=" + strconv.FormatInt(ts, 10)
	if folder != "" {
		toSign = "folder=" + folder + "&" + toSign
	}

	body := uploadBody{
		File:      "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data),
		APIKey:    c.APIKey,
		Timestamp: ts,
		Signature: c.sign(toSign),
		Folder:    folder,
	}

	headers := []map[string]string{{"Content-Type": "application/json"}}

	res, err := NewPost[ImageInfo](
		ctx,
		fmt.Sprintf("https://api.cloudinary.com/v1_1/%s/image/upload", c.CloudName),
		body,
		RequestOptions{Headers: &headers},
	)
	if err != nil {
		return ImageInfo{}, err
	}
	return res.Data, nil
}

func (c *Cloudinary) GetImage(ctx context.Context, publicID string) (ImageInfo, error) {
	headers := []map[string]string{{"Authorization": c.basicAuth()}}

	res, err := NewGet[ImageInfo](
		ctx,
		fmt.Sprintf("https://api.cloudinary.com/v1_1/%s/resources/image/upload/%s",
			c.CloudName, url.PathEscape(publicID)),
		RequestOptions{Headers: &headers},
	)
	if err != nil {
		return ImageInfo{}, err
	}
	return res.Data, nil
}

func (c *Cloudinary) DeleteImage(ctx context.Context, publicID string) error {
	headers := []map[string]string{{"Authorization": c.basicAuth()}}

	q := url.Values{}
	q.Add("public_ids[]", publicID)

	res, err := NewDelete[deleteResponse](
		ctx,
		fmt.Sprintf("https://api.cloudinary.com/v1_1/%s/resources/image/upload?%s", c.CloudName, q.Encode()),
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
