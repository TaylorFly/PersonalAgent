package storage

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// OSSConfig 描述 S3/MinIO 对象存储连接配置。
type OSSConfig struct {
	Endpoint  string
	AccessKey string
	SecretKey string
	Bucket    string
	UseSSL    bool
}

// OSSStore 负责将沙箱 workspace 目录打包上传到对象存储，以及冷启动时拉取恢复。
type OSSStore struct {
	client *minio.Client
	bucket string
}

// NewOSSStore 初始化 MinIO/S3 客户端，并在 Bucket 不存在时自动创建。
func NewOSSStore(ctx context.Context, cfg OSSConfig) (*OSSStore, error) {
	client, err := minio.New(cfg.Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
		Secure: cfg.UseSSL,
	})
	if err != nil {
		return nil, fmt.Errorf("初始化 OSS 客户端失败: %w", err)
	}

	exists, err := client.BucketExists(ctx, cfg.Bucket)
	if err != nil {
		return nil, fmt.Errorf("检查 OSS Bucket %q 失败: %w", cfg.Bucket, err)
	}
	if !exists {
		if err := client.MakeBucket(ctx, cfg.Bucket, minio.MakeBucketOptions{}); err != nil {
			return nil, fmt.Errorf("创建 OSS Bucket %q 失败: %w", cfg.Bucket, err)
		}
		slog.Info("已创建 OSS Bucket", "bucket", cfg.Bucket)
	}

	return &OSSStore{client: client, bucket: cfg.Bucket}, nil
}

func objectKey(sessionID string) string {
	return fmt.Sprintf("workspaces/%s.tar.gz", sessionID)
}

// UploadDir 将 srcDir 打包为 tar.gz 后上传到 OSS。
// 先写入本地临时文件以获取准确的字节长度，避免未知长度流式上传导致服务端分片开销。
func (s *OSSStore) UploadDir(ctx context.Context, sessionID, srcDir string) error {
	tmp, err := os.CreateTemp("", "ws-archive-*.tar.gz")
	if err != nil {
		return fmt.Errorf("创建临时归档文件失败: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}()

	if err := TarDir(srcDir, tmp); err != nil {
		return fmt.Errorf("打包目录 %q 失败: %w", srcDir, err)
	}
	info, err := tmp.Stat()
	if err != nil {
		return fmt.Errorf("读取临时归档状态失败: %w", err)
	}
	if _, err := tmp.Seek(0, 0); err != nil {
		return fmt.Errorf("重置临时归档游标失败: %w", err)
	}

	key := objectKey(sessionID)
	_, err = s.client.PutObject(ctx, s.bucket, key, tmp, info.Size(), minio.PutObjectOptions{
		ContentType: "application/gzip",
	})
	if err != nil {
		return fmt.Errorf("上传归档 %q 到 OSS 失败: %w", key, err)
	}
	slog.Info("workspace 已上传至 OSS", "sessionID", sessionID, "key", key, "bytes", info.Size())
	return nil
}

// DownloadDir 从 OSS 下载并解压 sessionID 对应的工作区。
// 若对象不存在（新会话首次启动），返回 (false, nil)。
func (s *OSSStore) DownloadDir(ctx context.Context, sessionID, dstDir string) (bool, error) {
	key := objectKey(sessionID)
	obj, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return false, fmt.Errorf("获取 OSS 对象 %q 失败: %w", key, err)
	}
	defer obj.Close()

	// GetObject 是惰性请求，必须 Stat 才会触发远端校验并返回 NoSuchKey
	if _, err := obj.Stat(); err != nil {
		if minio.ToErrorResponse(err).Code == "NoSuchKey" {
			return false, nil
		}
		return false, fmt.Errorf("读取 OSS 对象 %q 元信息失败: %w", key, err)
	}

	if err := UntarDir(obj, dstDir); err != nil {
		return false, fmt.Errorf("解压 OSS 归档 %q 到 %q 失败: %w", key, dstDir, err)
	}
	slog.Info("已从 OSS 恢复 workspace", "sessionID", sessionID, "key", key, "dstDir", dstDir)
	return true, nil
}
