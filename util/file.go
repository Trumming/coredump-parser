package util

import (
	"os"
)

// FileExists 检查文件是否存在
func FileExists(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		// 如果错误是文件不存在，则返回false
		if os.IsNotExist(err) {
			return false
		}
		// 其他错误（如权限问题）也视为不存在
		return false
	}
	// 存在且不是目录
	return !info.IsDir()
}

// DirExists 检查目录是否存在
func DirExists(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false
		}
		return false
	}
	// 存在且是目录
	return info.IsDir()
}

// CreateDir 创建目录（包括必要的父目录）
func CreateDir(path string) error {
	if !DirExists(path) {
		return os.MkdirAll(path, 0755)
	}
	return nil
}

