package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Config 应用配置
type Config struct {
	ServerPort string `json:"server_port"` // 服务端口
	Env        string `json:"env"`         // 环境（development/production）
	LogPath    string `json:"log_path"`    // 日志文件路径
	TempDir    string `json:"temp_dir"`    // 临时文件目录
}

// LoadConfig 加载配置（优先环境变量，其次JSON配置文件，最后默认值）
func LoadConfig() *Config {
	// 1. 加载默认配置
	defaultConfig := &Config{
		ServerPort: "5008",
		Env:        "dev",
		LogPath:    "", // 默认为空（输出到控制台）
		TempDir:    "/tmp/coredump-parser",
	}

	// 2. 从JSON配置文件加载（如果存在）
	jsonConfig := loadFromJSON()
	if jsonConfig != nil {
		// 合并JSON配置到默认配置（只覆盖非空值）
		if jsonConfig.ServerPort != "" {
			defaultConfig.ServerPort = jsonConfig.ServerPort
		}
		if jsonConfig.Env != "" {
			defaultConfig.Env = jsonConfig.Env
		}
		if jsonConfig.LogPath != "" {
			defaultConfig.LogPath = jsonConfig.LogPath
		}
		if jsonConfig.TempDir != "" {
			defaultConfig.TempDir = jsonConfig.TempDir
		}
	}

	// 3. 从环境变量加载（覆盖已有配置）
	return &Config{
		ServerPort: getEnv("SERVER_PORT", defaultConfig.ServerPort),
		Env:        getEnv("ENV", defaultConfig.Env),
		LogPath:    getEnv("LOG_PATH", defaultConfig.LogPath),
		TempDir:    getEnv("TEMP_DIR", defaultConfig.TempDir),
	}
}

// 从JSON配置文件加载配置
func loadFromJSON() *Config {
	// 配置文件路径：优先从环境变量获取，默认使用当前目录的config.json
	configPath := getEnv("CONFIG_PATH", "config.json")
	absPath, err := filepath.Abs(configPath)
	if err != nil {
		return nil
	}

	// 检查文件是否存在
	if _, err := os.Stat(absPath); os.IsNotExist(err) {
		return nil // 配置文件不存在，使用默认值
	}

	// 读取文件内容
	data, err := os.ReadFile(absPath)
	if err != nil {
		return nil
	}

	// 解析JSON
	var config Config
	if err := json.Unmarshal(data, &config); err != nil {
		return nil
	}

	return &config
}

// getEnv 获取环境变量，不存在则返回默认值
func getEnv(key, defaultValue string) string {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	return value
}
