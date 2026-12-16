package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const MaxUpdateSize int64 = 512 << 20

// Progress receives throttled byte counts while a verified update is downloaded.
type Progress func(downloaded, total int64)

// Download stores the release asset atomically after validating its size and SHA-256.
func Download(ctx context.Context, client *http.Client, release Release, directory string, progress Progress) (string, error) {
	if !release.Compatible || release.SHA256 == "" || release.AssetName == "" {
		return "", fmt.Errorf("更新包信息不完整")
	}
	expected, err := hex.DecodeString(release.SHA256)
	if err != nil || len(expected) != sha256.Size {
		return "", fmt.Errorf("更新包摘要无效")
	}
	if filepath.Base(release.AssetName) != release.AssetName || filepath.Base(release.ChecksumName) != release.ChecksumName {
		return "", fmt.Errorf("更新文件名无效")
	}
	if client == nil {
		client = http.DefaultClient
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		return "", err
	}
	target := filepath.Join(directory, release.AssetName)
	part := target + ".part"
	_ = os.Remove(part)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, release.AssetURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", RepoName)
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("下载更新失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("下载更新失败: HTTP %d", resp.StatusCode)
	}
	limit := release.Size
	if limit <= 0 || limit > MaxUpdateSize {
		limit = MaxUpdateSize
	}
	if resp.ContentLength > MaxUpdateSize {
		return "", fmt.Errorf("更新包超过大小限制")
	}
	file, err := os.OpenFile(part, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	success := false
	defer func() {
		if !success {
			_ = os.Remove(part)
		}
	}()
	hash := sha256.New()
	buffer := make([]byte, 64<<10)
	var downloaded int64
	lastReport := time.Time{}
	for {
		n, readErr := resp.Body.Read(buffer)
		if n > 0 {
			downloaded += int64(n)
			if downloaded > limit {
				_ = file.Close()
				return "", fmt.Errorf("更新包大小与发行信息不符")
			}
			if _, err = file.Write(buffer[:n]); err != nil {
				_ = file.Close()
				return "", err
			}
			_, _ = hash.Write(buffer[:n])
			if progress != nil && (lastReport.IsZero() || time.Since(lastReport) >= 100*time.Millisecond) {
				progress(downloaded, release.Size)
				lastReport = time.Now()
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			_ = file.Close()
			return "", fmt.Errorf("下载更新中断: %w", readErr)
		}
	}
	if err = file.Sync(); err != nil {
		_ = file.Close()
		return "", err
	}
	if err = file.Close(); err != nil {
		return "", err
	}
	if release.Size > 0 && downloaded != release.Size {
		return "", fmt.Errorf("更新包不完整：收到 %d 字节，应为 %d 字节", downloaded, release.Size)
	}
	actual := hash.Sum(nil)
	if !equalDigest(actual, expected) {
		return "", fmt.Errorf("更新包 SHA-256 校验失败")
	}
	if progress != nil {
		progress(downloaded, release.Size)
	}
	_ = os.Remove(target)
	if err = os.Rename(part, target); err != nil {
		return "", err
	}
	success = true
	return target, nil
}

func equalDigest(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	var diff byte
	for i := range a {
		diff |= a[i] ^ b[i]
	}
	return diff == 0
}

// FileDigest validates a staged update before it is handed to the installer.
func FileDigest(path, expectedHex string) (int64, error) {
	expected, err := hex.DecodeString(expectedHex)
	if err != nil || len(expected) != sha256.Size {
		return 0, fmt.Errorf("更新包摘要无效")
	}
	file, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return 0, err
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > MaxUpdateSize {
		return 0, fmt.Errorf("更新包文件无效")
	}
	hash := sha256.New()
	if _, err = io.Copy(hash, file); err != nil {
		return 0, err
	}
	if !equalDigest(hash.Sum(nil), expected) {
		return 0, fmt.Errorf("待安装更新包的 SHA-256 校验失败")
	}
	return info.Size(), nil
}
