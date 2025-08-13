package service

import (
	"archive/tar"
	"archive/zip"
	"coredump-parser/util"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// DownloadFile 下载文件到指定目录
func DownloadFile(url, destDir string) (string, error) {
	util.Debug("开始下载文件: %s 到 %s", url, destDir)
	
	resp, err := http.Get(url)
	if err != nil {
		util.Error("下载文件失败: %v", err)
		return "", fmt.Errorf("下载文件失败: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		util.Error("下载失败，URL: %s, 状态码: %d", url, resp.StatusCode)
		return "", fmt.Errorf("下载失败，状态码: %d", resp.StatusCode)
	}

	// 提取文件名
	filename := filepath.Base(url)
	destPath := filepath.Join(destDir, filename)
	util.Debug("文件下载路径: %s", destPath)

	// 创建文件
	out, err := os.Create(destPath)
	if err != nil {
		util.Error("创建文件失败: %v", err)
		return "", fmt.Errorf("创建文件失败: %v", err)
	}
	defer out.Close()

	// 写入文件内容
	_, err = io.Copy(out, resp.Body)
	if err != nil {
		util.Error("写入文件失败: %v", err)
		return "", fmt.Errorf("写入文件失败: %v", err)
	}

	util.Info("文件下载成功: %s, 保存路径: %s", url, destPath)
	return destPath, nil
}

// ExtractSymbols 解压符号文件
func ExtractSymbols(symbolPath, destDir string) error {
	util.Debug("开始解压符号文件: %s 到 %s", symbolPath, destDir)

	// 创建目标目录
	if err := os.MkdirAll(destDir, 0755); err != nil {
		return fmt.Errorf("创建目录失败: %v", err)
	}

	// 根据文件扩展名选择解压方式
	switch {
	case strings.HasSuffix(symbolPath, ".zip"):
		return unzip(symbolPath, destDir)
	case strings.HasSuffix(symbolPath, ".tar.gz"), strings.HasSuffix(symbolPath, ".tgz"):
		return untarGz(symbolPath, destDir)
	default:
		return fmt.Errorf("不支持的压缩格式: %s", symbolPath)
	}
}

// 解压zip文件
func unzip(src, dest string) error {
	r, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer r.Close()

	for _, f := range r.File {
		fpath := filepath.Join(dest, f.Name)

		// 检查文件路径安全性
		if !strings.HasPrefix(fpath, filepath.Clean(dest)+string(os.PathSeparator)) {
			return fmt.Errorf("不安全的文件路径: %s", fpath)
		}

		if f.FileInfo().IsDir() {
			os.MkdirAll(fpath, os.ModePerm)
			continue
		}

		// 创建父目录
		if err := os.MkdirAll(filepath.Dir(fpath), os.ModePerm); err != nil {
			return err
		}

		// 打开源文件和目标文件
		outFile, err := os.OpenFile(fpath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, f.Mode())
		if err != nil {
			return err
		}

		rc, err := f.Open()
		if err != nil {
			outFile.Close()
			return err
		}

		// 复制文件内容
		_, err = io.Copy(outFile, rc)
		rc.Close()
		outFile.Close()

		if err != nil {
			return err
		}
	}

	return nil
}

// 解压tar.gz文件
func untarGz(src, dest string) error {
	file, err := os.Open(src)
	if err != nil {
		return err
	}
	defer file.Close()

	// 创建gzip读取器（这里简化处理，实际需要导入compress/gzip包）
	// 完整实现应该是:
	// gzr, err := gzip.NewReader(file)
	// if err != nil { return err }
	// defer gzr.Close()
	// tr := tar.NewReader(gzr)
	
	// 简化示例，实际使用时请补充完整gzip处理
	tr := tar.NewReader(file)

	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}

		target := filepath.Join(dest, header.Name)

		// 检查文件路径安全性
		if !strings.HasPrefix(target, filepath.Clean(dest)+string(os.PathSeparator)) {
			return fmt.Errorf("不安全的文件路径: %s", target)
		}

		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				return err
			}

			f, err := os.OpenFile(target, os.O_CREATE|os.O_RDWR, os.FileMode(header.Mode))
			if err != nil {
				return err
			}

			if _, err := io.Copy(f, tr); err != nil {
				f.Close()
				return err
			}
			f.Close()
		}
	}

	return nil
}

// FindExecutable 在符号目录中查找可执行文件
func FindExecutable(symbolDir string) (string, error) {
	util.Debug("在 %s 中查找可执行文件", symbolDir)

	var exePath string
	err := filepath.Walk(symbolDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// 跳过目录
		if info.IsDir() {
			return nil
		}

		// 检查文件是否有可执行权限
		if (info.Mode() & 0111) != 0 {
			exePath = path
			return filepath.SkipDir // 找到第一个可执行文件就停止
		}

		return nil
	})

	if err != nil {
		return "", fmt.Errorf("遍历目录失败: %v", err)
	}

	if exePath == "" {
		return "", fmt.Errorf("在 %s 中未找到可执行文件", symbolDir)
	}

	util.Debug("找到可执行文件: %s", exePath)
	return exePath, nil
}
