package model

// ParseRequest 解析请求参数
type ParseRequest struct {
	CoreURL    string `json:"core_url" binding:"required"`    // Core文件URL
	SymbolURL  string `json:"symbol_url" binding:"required"`  // 符号文件URL
}

// TaskResult 任务解析结果
type TaskResult struct {
	TaskID         string     `json:"task_id"`                // 任务ID
	Status         string     `json:"status"`                 // 状态：processing/completed/failed
	Timestamp      string     `json:"timestamp"`              // 时间戳
	Metadata       *Metadata  `json:"metadata"`               // 元数据
	Backtrace      []*StackFrame `json:"backtrace"`           // 主调用栈
	Threads        []*Thread  `json:"threads"`                // 线程信息
	RawOutput      string     `json:"raw_output"`             // GDB原始输出
	InteractiveURL string     `json:"interactive_url"`        // 交互式终端URL
}

// Metadata 解析元数据
type Metadata struct {
	CoreFile       string `json:"core_file"`                 // Core文件路径/URL
	SymbolFile     string `json:"symbol_file"`               // 符号文件路径/URL
	ExecutablePath string `json:"executable_path"`           // 可执行文件路径
	GDBVersion     string `json:"gdb_version"`               // GDB版本
}

// StackFrame 栈帧信息
type StackFrame struct {
	Frame     int         `json:"frame"`                     // 栈帧编号
	Address   string      `json:"address"`                   // 内存地址
	Function  string      `json:"function"`                  // 函数名
	File      string      `json:"file"`                      // 文件名
	Line      int         `json:"line"`                      // 行号
	Arguments []*Argument `json:"arguments"`                 // 函数参数
}

// Argument 函数参数
type Argument struct {
	Name  string `json:"name"`                              // 参数名
	Value string `json:"value"`                             // 参数值
}

// Thread 线程信息
type Thread struct {
	ThreadID  string       `json:"thread_id"`                // 线程ID
	LWPID     string       `json:"lwp_id"`                   // LWP ID
	Status    string       `json:"status"`                   // 线程状态
	Backtrace []*StackFrame `json:"backtrace"`               // 线程调用栈
}
