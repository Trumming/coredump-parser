package service

import (
	"bufio"
	"coredump-parser/model"
	"coredump-parser/util"
	"errors"
	"fmt"
	"time"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
)
// ProcessLocalCoreDump 处理本地上传的Core文件解析
func ProcessLocalCoreDump(taskID, tempDir, coreFilePath, symbolFilePath string) (*model.ParseResult, error) {
	util.Info("开始解析本地文件，任务ID: %s, Core文件: %s", taskID, coreFilePath)
	
	// 记录开始时间
	startTime := time.Now()
	
	// 1. 验证文件是否存在
	if !util.FileExists(coreFilePath) {
		return nil, fmt.Errorf("core文件不存在: %s", coreFilePath)
	}
	
	// 2. 如果提供了符号文件，检查是否存在
	if symbolFilePath != "" && !util.FileExists(symbolFilePath) {
		util.Warn("符号文件不存在: %s，将继续解析", symbolFilePath)
		symbolFilePath = ""
	}
	
	// 3. 提取二进制文件路径（从core文件中）
	// executablePath, err := extractExecutablePath(coreFilePath)
	// if err != nil {
	// 	util.Warn("提取可执行文件路径失败: %v，尝试使用默认值", err)
	// 	executablePath = "a.out" // 使用默认值
	// }
	executablePath := symbolFilePath
	
	// 4. 执行GDB解析
	rawOutput, backtrace, threads, err := runGDBCommands(coreFilePath, executablePath, symbolFilePath)
	if err != nil {
		return nil, fmt.Errorf("GDB解析失败: %v", err)
	}
	
	// 5. 构建解析结果
	result := &model.ParseResult{
		Backtrace: backtrace,
		Threads:   threads,
		RawOutput: rawOutput,
	}
	
	util.Info("本地文件解析完成，任务ID: %s，耗时: %v", taskID, time.Since(startTime))
	return result, nil
}

// ProcessCoreDump 处理Coredump解析的主流程
func ProcessCoreDump(taskID, tempDir, coreURL, symbolURL string) (*model.ParseResult, error) {
	// 下载core文件
	coreFilePath, err := DownloadFile(coreURL, tempDir)
	if err != nil {
		return nil, fmt.Errorf("下载core文件失败: %v", err)
	}

	// 下载符号文件
	symbolFilePath, err := DownloadFile(symbolURL, tempDir)
	if err != nil {
		return nil, fmt.Errorf("下载符号文件失败: %v", err)
	}

	// 解压符号文件
	symbolDir := filepath.Join(tempDir, "symbols")
	if err := ExtractSymbols(symbolFilePath, symbolDir); err != nil {
		return nil, fmt.Errorf("解压符号文件失败: %v", err)
	}

	// 查找可执行文件
	executablePath, err := FindExecutable(symbolDir)
	if err != nil {
		return nil, fmt.Errorf("查找可执行文件失败: %v", err)
	}

	// 执行GDB解析
	rawOutput, backtrace, threads, err := runGDBCommands(coreFilePath, executablePath, symbolFilePath)
	if err != nil {
		return nil, fmt.Errorf("GDB解析失败: %v", err)
	}

	// 5. 构建解析结果
	result := &model.ParseResult{
		Backtrace: backtrace,
		Threads:   threads,
		RawOutput: rawOutput,
	}
	util.Info("处理URL解析任务: %s, CoreURL: %s", taskID, coreURL)
	return result, nil
}

// runGDBCommands 执行GDB命令并解析结果
// 返回值：原始输出、主调用栈、线程列表、错误信息
func runGDBCommands(coreFilePath, executablePath, symbolFilePath string) (string, []model.Frame, []model.Thread, error) {
	// 检查GDB是否存在
	if err := checkGDBExists(); err != nil {
		return "", nil, nil, err
	}

	// 构建GDB命令
	cmd := buildGDBCommand(coreFilePath, executablePath, symbolFilePath)
	util.Debug("执行GDB命令: %s", strings.Join(cmd.Args, " "))

	// 执行命令并捕获输出
	output, err := executeGDBCommand(cmd)
	if err != nil {
		return output, nil, nil, fmt.Errorf("GDB执行失败: %w", err)
	}

	// 解析线程信息
	threads, err := parseThreads(output)
	if err != nil {
		util.Warn("线程解析警告: %v", err)
		// 不中断执行，继续尝试解析其他信息
	}

	// 解析主调用栈（通常是第一个线程的调用栈）
	mainBacktrace := parseMainBacktrace(output, threads)

	return output, mainBacktrace, threads, nil
}

// 检查GDB是否安装
func checkGDBExists() error {
	_, err := exec.LookPath("gdb")
	if err != nil {
		return errors.New("未找到GDB，请先安装GDB调试工具")
	}
	return nil
}

// 从core文件中提取可执行文件路径
func extractExecutablePath(coreFilePath string) (string, error) {
	cmd := exec.Command("file", coreFilePath)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("执行file命令失败: %v, 输出: %s", err, string(output))
	}
	
	// 解析file命令输出，提取可执行文件路径
	outputStr := string(output)
	if strings.Contains(outputStr, "from '") {
		parts := strings.Split(outputStr, "from '")
		if len(parts) > 1 {
			execPath := strings.Split(parts[1], "'")[0]
			return execPath, nil
		}
	}
	
	return "", fmt.Errorf("无法从core文件中提取可执行文件路径")
}

// 获取GDB版本
// func getGDBVersion() (string, error) {
//         cmd := exec.Command("gdb", "--version")
//         output, err := cmd.CombinedOutput()
//         if err != nil {
//                 return "", err
//         }

//         // 提取版本信息
//         versionRegex := regexp.MustCompile(`GNU gdb\s+(.*?)\s+`)
//         matches := versionRegex.FindStringSubmatch(string(output))
//         if len(matches) >= 2 {
//                 return matches[1], nil
//         }

//         return string(output), nil
// }

// 构建GDB命令
func buildGDBCommand(coreFilePath, executablePath, symbolFilePath string) *exec.Cmd {
	// GDB命令参数
	args := []string{
		"--batch", // 批处理模式，执行完命令后退出
		"-ex", "set pagination off", // 关闭分页
		"-ex", "set print thread-events off", // 关闭线程事件打印
	}

	// 添加可执行文件（如果提供）
	if executablePath != "" {
		args = append(args, executablePath)
	}

	// 添加core文件
	args = append(args, coreFilePath)

	// 添加符号文件（如果提供）
	if symbolFilePath != "" {
		args = append(args, "-ex", fmt.Sprintf("symbol-file %s", symbolFilePath))
	}

	// 需要执行的GDB命令序列
	gdbCommands := []string{
		"info threads",          // 获取线程列表
		"thread apply all bt",   // 获取所有线程的调用栈
		"quit",                  // 退出GDB
	}

	// 添加命令到参数
	for _, cmd := range gdbCommands {
		args = append(args, "-ex", cmd)
	}

	return exec.Command("gdb", args...)
}

// 执行GDB命令并捕获输出
func executeGDBCommand(cmd *exec.Cmd) (string, error) {
	// 捕获标准输出和错误输出
	output, err := cmd.CombinedOutput()
	outputStr := string(output)

	// 记录原始输出（调试用）
	util.Debug("GDB原始输出:\n%s", outputStr)

	if err != nil {
		// GDB执行错误时也返回输出，便于调试
		return outputStr, fmt.Errorf("命令执行错误: %v, 输出: %s", err, outputStr)
	}

	return outputStr, nil
}

// parseThreads 仅使用info threads和thread apply all bt的输出特征分割
func parseThreads(output string) ([]model.Thread, error) {
	// 1. 定位info threads的输出范围
	// info threads输出的起始特征：包含"Thread"和"Id"或"LWP"的行（线程列表标题或首行）
	infoThreadsStartRegex := regexp.MustCompile(`\s+Target\s+(Id|ID|LWP)`)
	// info threads输出的结束特征：thread apply all bt输出的起始（首个线程的调用栈）
	threadApplyStartRegex := regexp.MustCompile(`Thread\s+\d+\s+(?:\(LWP\s+\d+\))?\s+#0\s+0x[0-9a-f]`)

	// 查找线程信息的起始位置
	startLoc := infoThreadsStartRegex.FindStringIndex(output)
	if startLoc == nil {
		return nil, errors.New("未找到线程列表起始标记")
	}
	startIdx := startLoc[0]

	// 查找线程信息的结束位置（调用栈开始前）
	endLoc := threadApplyStartRegex.FindStringIndex(output[startIdx:])
	endIdx := len(output)
	if endLoc != nil {
		endIdx = startIdx + endLoc[0]
	}

	// 提取线程信息块
	threadsBlock := output[startIdx:endIdx]
        util.Debug("GDB线程信息块原始输出:\n%s", string(threadsBlock))

	// 2. 解析线程信息块中的线程
	var threads []model.Thread
	scanner := bufio.NewScanner(strings.NewReader(threadsBlock))
	threadLineRegex := regexp.MustCompile(
	`^\s*` +                  // 可能的前导空格
	`(\*?)\s+` +              // 可选的*号(当前线程标记)，后跟空格
	`(\d+)\s+` +              // 线程ID(数字)，后跟空格
	`Thread\s+` +             // "Thread"关键字，后跟空格
	`0x[0-9a-f]+\s+` +        // 线程地址(0x开头的十六进制)，后跟空格
	`(?:\(LWP\s+(\d+)\)\s+)?` + // 可选的(LWP 数字)部分，后跟空格
	`(0x[0-9a-f]+\s+.*)`)      // 剩余部分(内存地址和状态信息)
	
	mu := sync.Mutex{}

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		// 匹配线程行
		matches := threadLineRegex.FindStringSubmatch(line)
		if len(matches) >= 4 {
			threadID, _ := strconv.Atoi(matches[1])
			lwpID, _ := strconv.Atoi(matches[2])
			status := matches[3]

			mu.Lock()
			threads = append(threads, model.Thread{
				ThreadID:  threadID,
				LwpID:     lwpID,
				Status:    status,
				Backtrace: []model.Frame{},
			})
			mu.Unlock()
		}
	}

	if err := scanner.Err(); err != nil {
		return threads, fmt.Errorf("扫描线程信息失败: %w", err)
	}

	// if len(threads) == 0 {
	// 	util.Warn("未解析到线程信息，尝试全局搜索线程特征")
	// 	threads = globalSearchThreads(output)
	// 	if len(threads) == 0 {
	// 		return nil, errors.New("未找到任何线程信息")
	// 	}
	// }

        // util.Debug("GDB线程提取信息输出:\n%s", string(threads.ThreadID))
	// 3. 解析调用栈
	threads = parseThreadBacktraces(output, threads)
	return threads, nil
}

// parseThreadBacktraces 基于thread apply all bt的输出特征解析调用栈
func parseThreadBacktraces(output string, threads []model.Thread) []model.Thread {
	// 1. 定位thread apply all bt的输出范围
	threadApplyStartRegex := regexp.MustCompile(
	`Thread\s+(\d+)\s+` +                // 线程ID: Thread 1
	`\(Thread\s+0x[0-9a-f]+\s+` +        // 线程地址: (Thread 0x7fb7d03a20
	`\(LWP\s+(\d+)\)\)\s*:`)              // LWP信息: (LWP 18153)):

	startLoc := threadApplyStartRegex.FindStringIndex(output)
	if startLoc == nil {
		util.Warn("未找到调用栈起始标记")
		return threads
	}
	btBlock := output[startLoc[0]:]
	util.Debug("GDB线程堆栈信息块原始输出:\n%s", string(btBlock))

	// 2. 构建线程ID映射表
	threadMap := make(map[int]*model.Thread)
	for i := range threads {
		threadMap[threads[i].ThreadID] = &threads[i]
	}

	// 3. 解析调用栈块
	var currentThreadID int
	scanner := bufio.NewScanner(strings.NewReader(btBlock))
	// 线程切换特征："Thread X (LWP Y)" 后跟栈帧
	threadSwitchRegex := regexp.MustCompile(
	`Thread\s+(\d+)\s+` +                // 线程ID: Thread 1
	`\(Thread\s+0x[0-9a-f]+\s+` +        // 线程地址: (Thread 0x7fb7d03a20
	`\(LWP\s+(\d+)\)\)\s*:`)              // LWP信息: (LWP 18153)):

	// 栈帧特征：#数字 0x地址 ...
	frameRegex := regexp.MustCompile(
	`^#(\d+)\s+` +                       // 帧编号: #0
	`0x[0-9a-f]+\s+` +                   // 内存地址: 0x000000556e0f0864
	`(?:in\s+)?` +                       // 可选的"in "前缀
	`([^()]+?)\s*` +                     // 函数名: main
	`(?:\(\))?\s*` +                     // 可选的空参数: ()
	`(?:at\s+([^:]+):(\d+))?$`)           // 可选的文件和行号: at test.cpp:7

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		// 检测线程切换
		switchMatches := threadSwitchRegex.FindStringSubmatch(line)
		if len(switchMatches) >= 2 {
			threadID, err := strconv.Atoi(switchMatches[1])
			if err == nil {
				currentThreadID = threadID
			}
			continue
		}

		// 解析栈帧
		if currentThreadID > 0 {
			thread, exists := threadMap[currentThreadID]
			if !exists {
				continue
			}

			frameMatches := frameRegex.FindStringSubmatch(line)
			if len(frameMatches) >= 3 {
				frameNum, _ := strconv.Atoi(frameMatches[1])
				address := frameMatches[2]
				function := frameMatches[4]
				if function == "" {
					function = frameMatches[3]
				}
				file := frameMatches[5]
				lineNum, _ := strconv.Atoi(frameMatches[6])

				thread.Backtrace = append(thread.Backtrace, model.Frame{
					Frame:    frameNum,
					Address:  fmt.Sprintf("0x%s", address),
					Function: function,
					File:     file,
					Line:     lineNum,
				})
			}
		}
	}
	// util.Debug("GDB线程堆栈提取信息输出:\n%s", string(threads))

	return threads
}

// 解析主调用栈（第一个线程的调用栈）
func parseMainBacktrace(output string, threads []model.Thread) []model.Frame {
	if len(threads) > 0 && len(threads[0].Backtrace) > 0 {
		return threads[0].Backtrace
	}

	// 如果没有解析到线程，尝试直接从输出中解析主调用栈
	var mainBacktrace []model.Frame
	frameRegex := regexp.MustCompile(`^#(\d+)\s+0x([0-9a-fA-F]+)\s+(.*?)\s+(?:in\s+(.*?)\s+)?(?:\(.*?\))?(?:\s+at\s+(.*?):(\d+))?$`)
	
	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		frameMatches := frameRegex.FindStringSubmatch(line)
		if len(frameMatches) >= 7 {
			frameNum, _ := strconv.Atoi(frameMatches[1])
			address := frameMatches[2]
			function := frameMatches[4]
			if function == "" {
				function = frameMatches[3]
			}
			file := frameMatches[5]
			
			// 修复：将字符串行号转换为int
			lineNum, _ := strconv.Atoi(frameMatches[6])

			mainBacktrace = append(mainBacktrace, model.Frame{
				Frame:    frameNum,
				Address:  fmt.Sprintf("0x%s", address),
				Function: function,
				File:     file,
				Line:     lineNum,  // 修复：使用int类型
			})
		}
	}

	return mainBacktrace
}

/* StartGottySession 启动Gotty会话提供Web终端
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
        // logFile, err := os.Create(filepath.Join(util.GetTempDir(taskID), "gotty.log"))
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
}*/
