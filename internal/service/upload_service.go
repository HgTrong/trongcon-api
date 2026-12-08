package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"trongcon-api/internal/config"

	"github.com/aliyun/aliyun-oss-go-sdk/oss"
	"github.com/google/uuid"
)

// ErrOSSNotConfigured trả về khi thiếu credentials/bucket OSS.
var ErrOSSNotConfigured = errors.New("oss not configured: set OSS_BUCKET_NAME, OSS_ACCESS_KEY_ID and OSS_ACCESS_KEY_SECRET")

// UploadService lưu file lên Alibaba Cloud OSS (thay cho AWS S3).
type UploadService struct {
	cfg    config.OSSConfig
	bucket *oss.Bucket
}

func NewUploadService(cfg config.OSSConfig) *UploadService {
	s := &UploadService{cfg: cfg}
	if cfg.Bucket == "" || cfg.AccessKeyID == "" || cfg.AccessKeySecret == "" {
		return s
	}
	client, err := oss.New(cfg.Endpoint, cfg.AccessKeyID, cfg.AccessKeySecret)
	if err != nil {
		return s
	}
	bucket, err := client.Bucket(cfg.Bucket)
	if err != nil {
		return s
	}
	s.bucket = bucket
	return s
}

// Upload đưa file lên OSS, trả về URL public.
// folder là basePath của object (vd: public/posts, public/categories) do controller dựng sẵn.
// Object không set ACL riêng -> kế thừa ACL bucket (bucket phải public-read thì URL mới mở được).
func (s *UploadService) Upload(ctx context.Context, folder, filename string, body io.Reader, contentType string) (string, error) {
	if s.bucket == nil {
		return "", ErrOSSNotConfigured
	}
	ext := path.Ext(filename)
	if ext == "" {
		ext = ".bin"
	}
	folder = strings.Trim(folder, "/")
	key := folder + "/" + uuid.New().String() + ext

	ct := contentType
	if ct == "" {
		ct = "application/octet-stream"
	}
	if err := s.bucket.PutObject(key, body, oss.ContentType(ct), oss.WithContext(ctx)); err != nil {
		return "", fmt.Errorf("upload to OSS failed: %w", err)
	}
	return s.publicURL(key), nil
}

// publicURL dựng URL public cho object. Ưu tiên PublicDomain (CDN/custom domain),
// fallback về virtual-hosted style: https://<bucket>.<endpoint>/<key>.
func (s *UploadService) publicURL(key string) string {
	key = strings.TrimPrefix(key, "/")
	if s.cfg.PublicDomain != "" {
		domain := strings.TrimRight(s.cfg.PublicDomain, "/")
		domain = strings.TrimPrefix(strings.TrimPrefix(domain, "https://"), "http://")
		return fmt.Sprintf("https://%s/%s", domain, key)
	}
	return fmt.Sprintf("https://%s.%s/%s", s.cfg.Bucket, s.cfg.Endpoint, key)
}
