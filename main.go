package main

import (
	"coredump-parser/config"
	"coredump-parser/handler"
	"coredump-parser/util"
	"context"
	"embed"
	"io/fs"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

// 嵌入前端静态资源
//go:embed web/*
var webFS embed.FS

func main() {
	// 初始化配置
	cfg := config.LoadConfig()

	// 初始化日志模块（默认Debug级别）
	if err := util.InitLogger(cfg.LogPath, util.DebugLevel); err != nil {
		util.Fatal("日志初始化失败: %v", err)
	}
	defer util.CloseLogger()

	util.Info("开始启动服务，配置: %+v", cfg)

	// 初始化Gin引擎
	if cfg.Env == "production" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.Default()

	// 配置CORS
	r.Use(cors.New(cors.Config{
		AllowOrigins:     []string{"*"},
		AllowMethods:     []string{"GET", "POST", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))

	// 注册API路由
	r.GET("/health", handler.HealthCheck)
	r.POST("/upload_coredump", handler.UploadCoreDump) // 添加文件上传路由
	r.POST("/parse_coredump", handler.ParseCoreDump)
	r.GET("/task_result/:task_id", handler.GetTaskResult)
	r.POST("/start_interactive/:task_id", handler.StartInteractive)
	r.GET("/terminal", handler.Terminal)
	r.POST("/cleanup/:task_id", handler.CleanupTask)

	// 注册前端静态资源路由
	webContent, err := fs.Sub(webFS, "web")
	if err != nil {
		util.Fatal("无法获取web资源: %v", err)
	}
	staticHandler := http.StripPrefix("/web", http.FileServer(http.FS(webContent)))
	r.GET("/web/*filepath", gin.WrapH(staticHandler))

	// 根路径重定向到web首页
	r.GET("/", func(c *gin.Context) {
		c.Redirect(http.StatusPermanentRedirect, "/web/index.html")
	})

	// 启动服务
	srv := &http.Server{
		Addr:    ":" + cfg.ServerPort,
		Handler: r,
	}

	go func() {
		util.Info("服务启动，访问地址: http://localhost:%s", cfg.ServerPort)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			util.Fatal("服务启动失败: %v", err)
		}
	}()

	// 优雅退出
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	util.Info("开始关闭服务...")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		util.Fatal("服务关闭失败: %v", err)
	}

	util.Info("服务已正常关闭")
}
