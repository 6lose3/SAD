package store

import (
	"bytes"
	"context"
	"io"
	"net/http"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"sad/be/internal/httpx"
)

type Images struct {
	client *minio.Client
	bucket string
}

func NewImages(ctx context.Context, endpoint, accessKey, secretKey, region, bucket string) (*Images, error) {
	client, err := minio.New(endpoint, &minio.Options{Creds: credentials.NewStaticV4(accessKey, secretKey, ""), Secure: false, Region: region, BucketLookup: minio.BucketLookupPath, MaxRetries: 1})
	if err != nil {
		return nil, err
	}
	exists, err := client.BucketExists(ctx, bucket)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, httpx.NewFault(503, "STORAGE_BUCKET_MISSING", "图片存储桶尚未初始化")
	}
	return &Images{client: client, bucket: bucket}, nil
}

func (s *Images) Put(ctx context.Context, key string, data []byte, contentType string) error {
	_, err := s.client.PutObject(ctx, s.bucket, key, bytes.NewReader(data), int64(len(data)), minio.PutObjectOptions{ContentType: contentType})
	return err
}

func (s *Images) Open(ctx context.Context, key string) (io.ReadCloser, string, int64, error) {
	object, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, "", 0, err
	}
	info, err := object.Stat()
	if err != nil {
		object.Close()
		if minio.ToErrorResponse(err).Code == "NoSuchKey" {
			return nil, "", 0, httpx.NewFault(http.StatusNotFound, "IMAGE_NOT_FOUND", "图片不存在")
		}
		return nil, "", 0, err
	}
	return object, info.ContentType, info.Size, nil
}
