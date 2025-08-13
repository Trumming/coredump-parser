package model

// TaskMetadata 任务元数据
type TaskMetadata struct {
	CoreFile        string `json:"core_file"`        // Core文件名
	SymbolFile      string `json:"symbol_file"`      // 符号文件名
	ExecutablePath  string `json:"executable_path"`  // 可执行文件路径
	TempDir         string `json:"temp_dir"`         // 临时目录
	GDBVersion      string `json:"gdb_version"`      // GDB版本
	Architecture    string `json:"architecture"`     // 架构信息
	OS              string `json:"os"`               // 操作系统
}

// ParseRequest 解析请求参数（URL方式）
type ParseRequest struct {
	CoreURL    string `json:"core_url" binding:"required"`    // Core文件URL
	SymbolURL  string `json:"symbol_url"`                     // 符号文件URL
}

// Frame 调用栈帧信息
type Frame struct {
	Frame     int               `json:"frame"`                // 帧编号
	Function  string            `json:"function"`             // 函数名
	Address   string            `json:"address"`              // 地址
	File      string            `json:"file"`                 // 文件名
	Line      int               `json:"line"`                 // 行号
	Arguments []FrameArgument   `json:"arguments,omitempty"`  // 函数参数
}

// FrameArgument 函数参数
type FrameArgument struct {
	Name  string `json:"name"`  // 参数名
	Value string `json:"value"` // 参数值
}

// Thread 线程信息
type Thread struct {
	ThreadID  int     `json:"thread_id"`  // 线程ID
	LwpID     int     `json:"lwp_id"`     // LWP ID
	Status    string  `json:"status"`     // 状态
	Backtrace []Frame `json:"backtrace"`  // 调用栈
}

// ParseResult 解析结果
type ParseResult struct {
	Backtrace []Frame  `json:"backtrace"`  // 主调用栈
	Threads   []Thread `json:"threads"`    // 线程列表
	RawOutput string   `json:"raw_output"` // GDB原始输出
}

// TaskResult 任务结果
type TaskResult struct {
	TaskID         string         `json:"task_id"`          // 任务ID
	Status         string         `json:"status"`           // 状态：processing/completed/failed
	Timestamp      string         `json:"timestamp"`        // 创建时间
	UpdatedAt      string         `json:"updated_at"`       // 更新时间
	Metadata       *TaskMetadata  `json:"metadata"`         // 元数据
	Result         *ParseResult   `json:"result,omitempty"` // 解析结果
	InteractiveURL string         `json:"interactive_url"`  // 交互式会话URL
	Error          string         `json:"error,omitempty"`  // 错误信息
}

