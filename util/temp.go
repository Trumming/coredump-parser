package util

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
)

// 临时目录基础路径
var baseTempDir = "/tmp/coredump_parser"

// CreateTempDir 为任务创建临时目录
func CreateTempDir(taskID string) (string, error) {
	tempDir := filepath.Join(baseTempDir, taskID)
	if err := os.MkdirAll(tempDir, 0755); err != nil {
		return "", fmt.Errorf("创建临时目录失败: %v", err)
	}
	Debug("为任务 %s 创建临时目录: %s", taskID, tempDir)
	return tempDir, nil
}

// GetTempDir 获取任务的临时目录
func GetTempDir(taskID string) string {
	return filepath.Join(baseTempDir, taskID)
}

// CleanupTempDir 清理任务的临时目录
func CleanupTempDir(taskID string) error {
	tempDir := GetTempDir(taskID)
	if err := os.RemoveAll(tempDir); err != nil {
		return fmt.Errorf("删除临时目录失败: %v", err)
	}
	Info("已清理任务 %s 的临时目录: %s", taskID, tempDir)
	return nil
}

// GetFreePort 获取一个空闲端口
func GetFreePort() (int, error) {
	listener, err := net.Listen("tcp", ":0")
	if err != nil {
		return 0, err
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port, nil
}
