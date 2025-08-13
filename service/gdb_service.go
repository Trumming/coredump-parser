package service

import (
	"coredump-parser/model"
	"coredump-parser/util"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// ProcessCoreDump 处理Coredump解析的主流程
func ProcessCoreDump(taskID, tempDir, coreURL, symbolURL string) (*model.TaskResult, error) {
	// 下载core文件
	corePath, err := DownloadFile(coreURL, tempDir)
	if err != nil {
		return nil, fmt.Errorf("下载core文件失败: %v", err)
	}

	// 下载符号文件
	symbolPath, err := DownloadFile(symbolURL, tempDir)
	if err != nil {
		return nil, fmt.Errorf("下载符号文件失败: %v", err)
	}

	// 解压符号文件
	symbolDir := filepath.Join(tempDir, "symbols")
	if err := ExtractSymbols(symbolPath, symbolDir); err != nil {
		return nil, fmt.Errorf("解压符号文件失败: %v", err)
	}

	// 查找可执行文件
	exePath, err := FindExecutable(symbolDir)
	if err != nil {
		return nil, fmt.Errorf("查找可执行文件失败: %v", err)
	}

	// 执行GDB解析
	gdbOutput, backtrace, threads, err := RunGDBCommands(corePath, exePath)
	if err != nil {
		return nil, fmt.Errorf("GDB解析失败: %v", err)
	}

	// 获取GDB版本
	gdbVersion, err := getGDBVersion()
	if err != nil {
		util.Warn("获取GDB版本失败: %v", err)
		gdbVersion = "unknown"
	}

	// 构建结果
	return &model.TaskResult{
		TaskID:    taskID,
		Status:    "completed",
		Timestamp: util.GetCurrentTime(),
		Metadata: &model.Metadata{
			CoreFile:        coreURL,
			SymbolFile:      symbolURL,
			ExecutablePath:  exePath,
			GDBVersion:      gdbVersion,
		},
		Backtrace: backtrace,
		Threads:   threads,
		RawOutput: gdbOutput,
	}, nil
}

// RunGDBCommands 执行GDB命令并解析结果
func RunGDBCommands(corePath, exePath string) (string, []*model.StackFrame, []*model.Thread, error) {
	util.Debug("开始执行GDB解析，core文件: %s, 可执行文件: %s", corePath, exePath)

	// 启动GDB进程
	cmd := exec.Command("gdb", exePath, corePath, "-batch", 
		"-ex", "set pagination off",
		"-ex", "info threads",
		"-ex", "thread apply all bt full",
		"-ex", "quit")
	
	output, err := cmd.CombinedOutput()
	if err != nil {
		util.Error("GDB执行失败: %v, 输出: %s", err, string(output))
		return string(output), nil, nil, err
	}

	rawOutput := string(output)
	util.Debug("GDB输出: %s", rawOutput)

	// 解析调用栈
	backtrace := parseBacktrace(rawOutput)
	
	// 解析线程信息
	threads := parseThreads(rawOutput)

	return rawOutput, backtrace, threads, nil
}

// 解析主调用栈
func parseBacktrace(output string) []*model.StackFrame {
	var backtrace []*model.StackFrame
	// 匹配栈帧的正则表达式
	frameRegex := regexp.MustCompile(`#(\d+)\s+0x([0-9a-fA-F]+)\s+in\s+(.+?)\s+(?:at\s+(.+?):(\d+))?`)
	
	lines := strings.Split(output, "\n")
	for _, line := range lines {
		matches := frameRegex.FindStringSubmatch(line)
		if len(matches) >= 3 {
			frameNum, _ := strconv.Atoi(matches[1])
			frame := &model.StackFrame{
				Frame:    frameNum,
				Address:  "0x" + matches[2],
				Function: matches[3],
			}
			
			if len(matches) >= 5 && matches[4] != "" {
				frame.File = matches[4]
				if num, err := strconv.Atoi(matches[5]); err == nil {
					frame.Line = num
				}
			}
			
			// 简单解析函数参数（实际场景可能需要更复杂的逻辑）
			frame.Arguments = parseArguments(line)
			
			backtrace = append(backtrace, frame)
		}
	}
	
	return backtrace
}

// 解析线程信息
func parseThreads(output string) []*model.Thread {
	var threads []*model.Thread
	// 匹配线程信息的正则表达式
	threadRegex := regexp.MustCompile(`Thread\s+(\d+)\s+\(LWP\s+(\d+)\):\s*(\S.*)?`)
	
	lines := strings.Split(output, "\n")
	for _, line := range lines {
		matches := threadRegex.FindStringSubmatch(line)
		if len(matches) >= 3 {
			status := "Unknown"
			if len(matches) >= 4 && matches[3] != "" {
				status = matches[3]
			}
			
			// 简单判断是否为崩溃线程
			if strings.Contains(status, "SIGSEGV") || strings.Contains(status, "Segmentation fault") {
				status = "Crashing"
			} else if strings.Contains(status, "running") {
				status = "Running"
			}
			
			thread := &model.Thread{
				ThreadID: matches[1],
				LWPID:    matches[2],
				Status:   status,
				// 实际场景中需要解析每个线程的调用栈
				Backtrace: []*model.StackFrame{},
			}
			
			threads = append(threads, thread)
		}
	}
	
	return threads
}

// 解析函数参数（简化版）
func parseArguments(line string) []*model.Argument {
	var args []*model.Argument
	// 简单匹配函数参数的正则表达式
	argRegex := regexp.MustCompile(`(\w+)\s*=\s*([^,)]+)`)
	
	// 提取函数括号内的参数部分
	start := strings.Index(line, "(")
	end := strings.Index(line, ")")
	if start == -1 || end == -1 || start >= end {
		return args
	}
	
	argPart := line[start+1:end]
	matches := argRegex.FindAllStringSubmatch(argPart, -1)
	
	for _, match := range matches {
		if len(match) >= 3 {
			args = append(args, &model.Argument{
				Name:  match[1],
				Value: match[2],
			})
		}
	}
	
	return args
}

// 获取GDB版本
func getGDBVersion() (string, error) {
	cmd := exec.Command("gdb", "--version")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", err
	}
	
	// 提取版本信息
	versionRegex := regexp.MustCompile(`GNU gdb\s+(.*?)\s+`)
	matches := versionRegex.FindStringSubmatch(string(output))
	if len(matches) >= 2 {
		return matches[1], nil
	}
	
	return string(output), nil
}

// StartGottySession 启动Gotty会话提供Web终端
func StartGottySession(taskID, exePath, corePath string) (string, error) {
	// 检查Gotty是否安装
	if _, err := exec.LookPath("gotty"); err != nil {
		return "", fmt.Errorf("gotty未安装，请先安装: %v", err)
	}
	
	// 生成随机端口
	port, err := util.GetFreePort()
	if err != nil {
		return "", fmt.Errorf("获取空闲端口失败: %v", err)
	}
	
	// 构建GDB命令
	gdbCmd := fmt.Sprintf("gdb %s %s", exePath, corePath)
	
	// 启动Gotty，--once确保会话结束后退出
	cmd := exec.Command("gotty", 
		"--port", strconv.Itoa(port), 
		"--once", 
		"--permit-write",
		"sh", "-c", gdbCmd)
	
	// 将输出重定向到日志
	logFile, err := os.Create(filepath.Join(util.GetTempDir(taskID), "gotty.log"))
	if err != nil {
		return "", err
	}
	
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	
	if err := cmd.Start(); err != nil {
		logFile.Close()
		return "", fmt.Errorf("启动gotty失败: %v", err)
	}
	
	// 启动后台协程等待命令完成
	go func() {
		cmd.Wait()
		logFile.Close()
		util.Info("Gotty会话结束，任务ID: %s", taskID)
	}()
	
	// 返回终端URL
	return fmt.Sprintf("/terminal?port=%d", port), nil
}
