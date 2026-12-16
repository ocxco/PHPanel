package panel

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/ulikunitz/xz"
)

const maxArchiveFiles = 40000
const maxArchiveBytes = int64(4 << 30)

func safeArchiveName(raw string) (string, error) {
	name := strings.ReplaceAll(raw, "\\", "/")
	name = strings.TrimPrefix(name, "./")
	if name == "" || name == "." {
		return "", nil
	}
	if strings.HasPrefix(name, "/") || strings.ContainsAny(name, ":\x00") {
		return "", fmt.Errorf("拒绝不安全的归档条目: %s", raw)
	}
	for _, segment := range strings.Split(name, "/") {
		if segment == ".." || strings.HasSuffix(segment, ".") || strings.HasSuffix(segment, " ") {
			return "", fmt.Errorf("拒绝越界或无效的归档路径")
		}
		base := strings.ToUpper(strings.Split(segment, ".")[0])
		if base == "CON" || base == "PRN" || base == "AUX" || base == "NUL" || len(base) == 4 && ((strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '1' && base[3] <= '9') {
			return "", fmt.Errorf("拒绝 Windows 保留文件名")
		}
	}
	return name, nil
}

func archiveFileMode(mode os.FileMode, isDir bool) os.FileMode {
	perm := mode.Perm()
	if isDir {
		if perm == 0 {
			return 0700
		}
		return perm | 0700
	}
	if perm == 0 {
		perm = 0600
	}
	if perm&0111 != 0 {
		return perm | 0700
	}
	return (perm & 0666) | 0600
}

func extractZIP(archive, dest string) error {
	reader, err := zip.OpenReader(archive)
	if err != nil {
		return fmt.Errorf("无法读取 ZIP: %w", err)
	}
	defer reader.Close()
	if len(reader.File) > maxArchiveFiles {
		return fmt.Errorf("安装包包含过多文件")
	}
	var total int64
	for _, f := range reader.File {
		name, nameErr := safeArchiveName(f.Name)
		if nameErr != nil {
			return nameErr
		}
		if f.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("拒绝不安全的归档条目: %s", f.Name)
		}
		if name == "" {
			continue
		}
		target := filepath.Join(dest, filepath.FromSlash(name))
		if !within(dest, target) {
			return fmt.Errorf("归档路径越界")
		}
		if f.UncompressedSize64 > uint64(maxArchiveBytes) || total > maxArchiveBytes-int64(f.UncompressedSize64) {
			return fmt.Errorf("解压后超过 4 GiB 上限")
		}
		total += int64(f.UncompressedSize64)
		isDir := f.FileInfo().IsDir()
		if isDir {
			if err := os.MkdirAll(target, 0700); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return err
		}
		input, err := f.Open()
		if err != nil {
			return err
		}
		output, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, archiveFileMode(f.Mode(), false))
		if err != nil {
			input.Close()
			return err
		}
		_, copyErr := io.Copy(output, io.LimitReader(input, int64(f.UncompressedSize64)+1))
		inputErr := input.Close()
		outputErr := output.Close()
		if copyErr != nil {
			return copyErr
		}
		if inputErr != nil {
			return inputErr
		}
		if outputErr != nil {
			return outputErr
		}
	}
	return nil
}

func extractTarStream(reader io.Reader, dest string) error {
	archive := tar.NewReader(reader)
	count := 0
	var total int64
	for {
		header, err := archive.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("无法读取 TAR 安装包: %w", err)
		}
		count++
		if count > maxArchiveFiles {
			return fmt.Errorf("安装包包含过多文件")
		}
		if header.Typeflag == tar.TypeXGlobalHeader || header.Typeflag == tar.TypeXHeader || header.Typeflag == tar.TypeGNULongName || header.Typeflag == tar.TypeGNULongLink {
			continue
		}
		if header.Typeflag == tar.TypeSymlink || header.Typeflag == tar.TypeLink || header.Typeflag == tar.TypeChar || header.Typeflag == tar.TypeBlock || header.Typeflag == tar.TypeFifo {
			return fmt.Errorf("拒绝不安全的归档条目: %s", header.Name)
		}
		name, nameErr := safeArchiveName(header.Name)
		if nameErr != nil {
			return nameErr
		}
		if name == "" {
			continue
		}
		target := filepath.Join(dest, filepath.FromSlash(name))
		if !within(dest, target) {
			return fmt.Errorf("归档路径越界")
		}
		if header.Size < 0 || header.Size > maxArchiveBytes || total > maxArchiveBytes-header.Size {
			return fmt.Errorf("解压后超过 4 GiB 上限")
		}
		total += header.Size
		if header.Typeflag == tar.TypeDir {
			if err := os.MkdirAll(target, 0700); err != nil {
				return err
			}
			continue
		}
		if header.Typeflag != tar.TypeReg && header.Typeflag != tar.TypeRegA {
			return fmt.Errorf("拒绝不支持的归档条目: %s", header.Name)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return err
		}
		output, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, archiveFileMode(header.FileInfo().Mode(), false))
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(output, io.LimitReader(archive, header.Size+1))
		closeErr := output.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
}

func extractTar(archive, dest string) error {
	file, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer file.Close()
	buffered := bufio.NewReader(file)
	magic, _ := buffered.Peek(6)
	if len(magic) >= 2 && magic[0] == 0x1f && magic[1] == 0x8b {
		gzipReader, err := gzip.NewReader(buffered)
		if err != nil {
			return fmt.Errorf("无法读取 GZIP 安装包: %w", err)
		}
		defer gzipReader.Close()
		return extractTarStream(gzipReader, dest)
	}
	if len(magic) >= 6 && magic[0] == 0xfd && magic[1] == 0x37 && magic[2] == 0x7a && magic[3] == 0x58 && magic[4] == 0x5a && magic[5] == 0x00 {
		xzReader, err := xz.NewReader(buffered)
		if err != nil {
			return fmt.Errorf("无法读取 XZ 安装包: %w", err)
		}
		return extractTarStream(xzReader, dest)
	}
	return extractTarStream(buffered, dest)
}

func extractArchive(archive, dest string) error {
	file, err := os.Open(archive)
	if err != nil {
		return err
	}
	magic := make([]byte, 6)
	n, _ := io.ReadFull(file, magic)
	_ = file.Close()
	magic = magic[:n]
	if len(magic) >= 4 && magic[0] == 'P' && magic[1] == 'K' && (magic[2] == 3 || magic[2] == 5 || magic[2] == 7) {
		return extractZIP(archive, dest)
	}
	if len(magic) >= 2 && magic[0] == 0x1f && magic[1] == 0x8b {
		return extractTar(archive, dest)
	}
	lower := strings.ToLower(archive)
	if strings.HasSuffix(lower, ".tar.xz") || strings.HasSuffix(lower, ".txz") {
		return extractTar(archive, dest)
	}
	return extractTar(archive, dest)
}

func artifactArchiveFormat(a Artifact) string {
	if a.ArchiveFormat != "" {
		return strings.TrimPrefix(strings.ToLower(a.ArchiveFormat), ".")
	}
	for _, source := range a.Sources {
		lower := strings.ToLower(source.URL)
		if index := strings.IndexAny(lower, "?#"); index >= 0 {
			lower = lower[:index]
		}
		for _, suffix := range []string{".tar.xz", ".txz", ".tar.gz", ".tgz", ".tar", ".zip"} {
			if strings.HasSuffix(lower, suffix) {
				return strings.TrimPrefix(suffix, ".")
			}
		}
	}
	return "zip"
}

func artifactArchiveExtension(a Artifact) string {
	format := artifactArchiveFormat(a)
	if format == "tgz" {
		return ".tar.gz"
	}
	if format == "txz" {
		return ".tar.xz"
	}
	return "." + format
}

func archiveFormatSupported(format string) bool {
	switch strings.TrimPrefix(strings.ToLower(format), ".") {
	case "zip", "tar", "tar.gz", "tgz", "tar.xz", "txz":
		return true
	}
	return false
}

func archiveFormatFromPath(path string) string {
	lower := strings.ToLower(filepath.Base(path))
	switch {
	case strings.HasSuffix(lower, ".tar.gz"):
		return "tar.gz"
	case strings.HasSuffix(lower, ".tgz"):
		return "tgz"
	case strings.HasSuffix(lower, ".tar.xz"):
		return "tar.xz"
	case strings.HasSuffix(lower, ".txz"):
		return "txz"
	case strings.HasSuffix(lower, ".tar"):
		return "tar"
	case strings.HasSuffix(lower, ".zip"):
		return "zip"
	}
	return "zip"
}
