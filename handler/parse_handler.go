package handler

import (
	"coredump-parser/model"
	"coredump-parser/service"
	"coredump-parser/util"
	"fmt"
	"net/http"
	"path/filepath"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// 任务存储（实际生产环境应使用Redis等分布式存储）
var taskStore = struct {
	tasks map[string]*model.TaskResult
}{
	tasks: make(map[string]*model.TaskResult),
}

// HealthCheck 健康检查接口
func HealthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// UploadCoreDump 处理文件上传并提交解析任务
func UploadCoreDump(c *gin.Context) {
	// 限制上传文件大小
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024*1024*500) // 500MB

	// 生成唯一任务ID
	taskID := uuid.New().String()
	util.Debug("创建新上传任务，ID: %s", taskID)

	// 创建临时目录
	tempDir, err := util.CreateTempDir(taskID)
	if err != nil {
		util.Error("创建临时目录失败: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建临时目录失败"})
		return
	}

	// 保存上传的coredump文件
	coreFile, err := c.FormFile("core_file")
	if err != nil {
		util.Error("获取coredump文件失败: %v", err)
		util.CleanupTempDir(taskID)
		c.JSON(http.StatusBadRequest, gin.H{"error": "获取coredump文件失败: " + err.Error()})
		return
	}

	// 保存core文件
	coreFilePath := filepath.Join(tempDir, coreFile.Filename)
	if err := c.SaveUploadedFile(coreFile, coreFilePath); err != nil {
		util.Error("保存coredump文件失败: %v", err)
		util.CleanupTempDir(taskID)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存coredump文件失败"})
		return
	}
	util.Debug("成功保存Core文件: %s", coreFilePath)

	// 保存上传的符号文件（可选）
	var symbolFilePath string
	var symbolFileName string
	symbolFile, err := c.FormFile("symbol_file")
	if err == nil && symbolFile != nil {
		symbolFileName = symbolFile.Filename
		symbolFilePath = filepath.Join(tempDir, symbolFile.Filename)
		if err := c.SaveUploadedFile(symbolFile, symbolFilePath); err != nil {
			util.Warn("保存符号文件失败: %v，将继续解析", err)
			symbolFilePath = "" // 忽略符号文件错误，继续处理
		} else {
			util.Debug("成功保存符号文件: %s", symbolFilePath)
		}
	} else {
		util.Error("未收到符号文件，继续处理Core文件")
		return
	}

	// 初始化任务结果
	taskStore.tasks[taskID] = &model.TaskResult{
		TaskID:    taskID,
		Status:    "processing",
		Timestamp: time.Now().Format(time.RFC3339),
		Metadata: &model.TaskMetadata{
			CoreFile:    coreFile.Filename,
			SymbolFile:  symbolFileName,
			TempDir:     tempDir,
		},
	}

	// 异步执行解析（使用本地文件路径）
	go func() {
		util.Info("开始处理上传任务: %s，文件: %s", taskID, coreFile.Filename)
		result, err := service.ProcessLocalCoreDump(taskID, tempDir, coreFilePath, symbolFilePath)
		if err != nil {
			util.Error("任务 %s 处理失败: %v", taskID, err)
			updateTaskStatus(taskID, "failed", nil, err.Error())
			return
		}

		// 更新任务状态为完成
		updateTaskStatus(taskID, "completed", result, "")
		util.Info("任务 %s 处理完成", taskID)
	}()

	// 立即返回任务ID
	c.JSON(http.StatusOK, gin.H{
		"task_id":               taskID,
		"message":               "文件上传成功，解析任务已启动，请轮询结果",
		"interactive_available": true,
	})
}

// ParseCoreDump 提交Coredump解析任务（URL方式）
func ParseCoreDump(c *gin.Context) {
	var req model.ParseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.Warn("无效的请求参数: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// 生成唯一任务ID
	taskID := uuid.New().String()
	util.Debug("创建新任务，ID: %s, CoreURL: %s, SymbolURL: %s", taskID, req.CoreURL, req.SymbolURL)

	// 创建临时目录
	tempDir, err := util.CreateTempDir(taskID)
	if err != nil {
		util.Error("创建临时目录失败: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建临时目录失败"})
		return
	}

	// 初始化任务结果
	taskStore.tasks[taskID] = &model.TaskResult{
		TaskID:    taskID,
		Status:    "processing",
		Timestamp: time.Now().Format(time.RFC3339),
		Metadata: &model.TaskMetadata{
			CoreFile:   req.CoreURL,
			SymbolFile: req.SymbolURL,
			TempDir:    tempDir,
		},
	}

	// 异步执行解析
	go func() {
		util.Info("开始处理任务: %s", taskID)
		result, err := service.ProcessCoreDump(taskID, tempDir, req.CoreURL, req.SymbolURL)
		if err != nil {
			util.Error("任务 %s 处理失败: %v", taskID, err)
			updateTaskStatus(taskID, "failed", nil, err.Error())
			return
		}

		// 更新任务状态为完成
		updateTaskStatus(taskID, "completed", result, "")
		util.Info("任务 %s 处理完成", taskID)
	}()

	// 立即返回任务ID
	c.JSON(http.StatusOK, gin.H{
		"task_id":               taskID,
		"message":               "解析任务已启动，请轮询结果",
		"interactive_available": true,
	})
}

// GetTaskResult 获取任务解析结果
func GetTaskResult(c *gin.Context) {
	taskID := c.Param("task_id")
	result, exists := taskStore.tasks[taskID]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "任务不存在"})
		return
	}

	c.JSON(http.StatusOK, result)
}

// StartInteractive 启动交互式GDB会话
func StartInteractive(c *gin.Context) {
	taskID := c.Param("task_id")
	task, exists := taskStore.tasks[taskID]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "任务不存在"})
		return
	}

	if task.Status != "completed" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "任务未完成，无法启动交互式会话"})
		return
	}

	// 启动Gotty提供Web终端（实际实现需补充）
	terminalURL := fmt.Sprintf("/terminal/%s", taskID)
	
	// 更新任务的交互式URL
	task.InteractiveURL = terminalURL

	c.JSON(http.StatusOK, gin.H{
		"interactive_url": terminalURL,
		"message":         "交互式会话已启动，有效期10分钟",
	})
}

// Terminal 终端代理（实际实现需结合Gotty）
func Terminal(c *gin.Context) {
	c.JSON(http.StatusNotImplemented, gin.H{"error": "终端服务未实现"})
}

// CleanupTask 清理任务临时文件
func CleanupTask(c *gin.Context) {
	taskID := c.Param("task_id")
	task, exists := taskStore.tasks[taskID]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "任务不存在"})
		return
	}

	// 清理临时目录
	if task.Metadata.TempDir != "" {
		util.CleanupTempDir(taskID)
	}

	// 从任务存储中移除
	delete(taskStore.tasks, taskID)

	c.JSON(http.StatusOK, gin.H{"message": "任务已清理"})
}

// updateTaskStatus 更新任务状态
func updateTaskStatus(taskID, status string, result *model.ParseResult, errorMsg string) {
	if task, exists := taskStore.tasks[taskID]; exists {
		task.Status = status
		task.UpdatedAt = time.Now().Format(time.RFC3339)
		task.Result = result
		if errorMsg != "" {
			task.Error = errorMsg
		}
	}
}

