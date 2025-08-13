package handler

import (
	"coredump-parser/model"
	"coredump-parser/service"
	"coredump-parser/util"
	"net/http"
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

// ParseCoreDump 提交Coredump解析任务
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

	// 初始化任务结果
	taskStore.tasks[taskID] = &model.TaskResult{
		TaskID:    taskID,
		Status:    "processing",
		Timestamp: time.Now().Format(time.RFC3339),
	}

	// 创建临时目录
	tempDir, err := util.CreateTempDir(taskID)
	if err != nil {
		util.Error("创建临时目录失败: %v", err)
		updateTaskStatus(taskID, "failed", nil)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建临时目录失败"})
		return
	}

	// 异步执行解析
	go func() {
		util.Info("开始处理任务: %s", taskID)
		result, err := service.ProcessCoreDump(taskID, tempDir, req.CoreURL, req.SymbolURL)
		if err != nil {
			util.Error("任务 %s 处理失败: %v", taskID, err)
			updateTaskStatus(taskID, "failed", nil)
			return
		}

		// 更新任务状态为完成
		updateTaskStatus(taskID, "completed", result)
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

	// 启动Gotty提供Web终端
	terminalURL, err := service.StartGottySession(taskID, task.Metadata.ExecutablePath, task.Metadata.CoreFile)
	if err != nil {
		util.Error("启动交互式会话失败: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "启动交互式会话失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"interactive_url": terminalURL,
		"message":         "交互式会话已启动，有效期10分钟",
	})
}

// Terminal 终端代理（实际实现需结合Gotty）
func Terminal(c *gin.Context) {
	// 实际项目中这里应该代理到Gotty服务
	c.JSON(http.StatusNotImplemented, gin.H{"error": "终端服务未实现"})
}

// CleanupTask 清理任务资源
func CleanupTask(c *gin.Context) {
	taskID := c.Param("task_id")
	util.Info("开始清理任务 %s 的资源", taskID)

	// 清理临时文件
	if err := util.CleanupTempDir(taskID); err != nil {
		util.Warn("清理任务 %s 资源失败: %v", taskID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "清理资源失败"})
		return
	}

	// 从任务存储中移除
	delete(taskStore.tasks, taskID)

	c.JSON(http.StatusOK, gin.H{"message": "任务资源已清理"})
}

// 更新任务状态
func updateTaskStatus(taskID, status string, result *model.TaskResult) {
	if existing, ok := taskStore.tasks[taskID]; ok {
		existing.Status = status
		existing.Timestamp = time.Now().Format(time.RFC3339)
		if result != nil {
			existing.Backtrace = result.Backtrace
			existing.Threads = result.Threads
			existing.Metadata = result.Metadata
			existing.RawOutput = result.RawOutput
			existing.InteractiveURL = result.InteractiveURL
		}
	}
}
