package util

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// 日志级别定义
type LogLevel int

const (
	DebugLevel LogLevel = iota
	InfoLevel
	WarnLevel
	ErrorLevel
	FatalLevel
)

// 日志级别名称映射
var levelNames = map[LogLevel]string{
	DebugLevel: "DEBUG",
	InfoLevel:  "INFO",
	WarnLevel:  "WARN",
	ErrorLevel: "ERROR",
	FatalLevel: "FATAL",
}

// 全局日志配置
var (
	logger      *log.Logger
	currentLevel LogLevel
	logFile      *os.File
)

// InitLogger 初始化日志模块
func InitLogger(logPath string, level LogLevel) error {
	currentLevel = level

	// 创建日志目录
	if logPath != "" {
		if err := os.MkdirAll(filepath.Dir(logPath), 0755); err != nil {
			return fmt.Errorf("创建日志目录失败: %v", err)
		}

		// 打开日志文件（追加模式，带创建）
		f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
		if err != nil {
			return fmt.Errorf("打开日志文件失败: %v", err)
		}
		logFile = f
		logger = log.New(f, "", 0) // 禁用默认前缀，我们自定义格式
	} else {
		// 无文件路径则输出到控制台
		logger = log.New(os.Stdout, "", 0)
	}

	Info("日志模块初始化完成，日志级别: %s", levelNames[currentLevel])
	return nil
}

// CloseLogger 关闭日志文件
func CloseLogger() {
	if logFile != nil {
		logFile.Close()
	}
}

// 格式化日志输出
func formatLog(level LogLevel, message string) string {
	// 获取调用者信息
	_, file, line, ok := runtime.Caller(2) // 跳过当前函数和日志函数
	if !ok {
		file = "???"
		line = 0
	} else {
		// 简化文件路径，只保留最后两个目录和文件名
		parts := strings.Split(file, "/")
		if len(parts) > 2 {
			file = strings.Join(parts[len(parts)-2:], "/")
		}
	}

	// 格式化时间
	timestamp := time.Now().Format("2006-01-02 15:04:05.000")

	// 构建日志格式: [时间] [级别] [文件:行号] 消息
	return fmt.Sprintf("[%s] [%s] [%s:%d] %s",
		timestamp, levelNames[level], file, line, message)
}

// Debug 级别日志
func Debug(format string, v ...interface{}) {
	if currentLevel > DebugLevel {
		return
	}
	message := fmt.Sprintf(format, v...)
	logger.Println(formatLog(DebugLevel, message))
}

// Info 级别日志
func Info(format string, v ...interface{}) {
	if currentLevel > InfoLevel {
		return
	}
	message := fmt.Sprintf(format, v...)
	logger.Println(formatLog(InfoLevel, message))
}

// Warn 级别日志
func Warn(format string, v ...interface{}) {
	if currentLevel > WarnLevel {
		return
	}
	message := fmt.Sprintf(format, v...)
	logger.Println(formatLog(WarnLevel, message))
}

// Error 级别日志
func Error(format string, v ...interface{}) {
	if currentLevel > ErrorLevel {
		return
	}
	message := fmt.Sprintf(format, v...)
	logger.Println(formatLog(ErrorLevel, message))
}

// Fatal 级别日志（输出后退出程序）
func Fatal(format string, v ...interface{}) {
	message := fmt.Sprintf(format, v...)
	logger.Println(formatLog(FatalLevel, message))
	os.Exit(1)
}

// GetCurrentTime 获取当前时间字符串
func GetCurrentTime() string {
	return time.Now().Format(time.RFC3339)
}
