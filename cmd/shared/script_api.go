// script_api.go — 协议脚本服务端管理命令（API 请求、参数解析与帮助信息）
package shared

import (
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"gitee.com/unitedrhino/cli/internal/client"
)

const (
	// scriptAPIPrefix 协议脚本接口统一前缀。
	scriptAPIPrefix = "/api/v1/things/protocol/script"
	// scriptDeviceAPIPrefix 协议脚本产品/设备绑定接口前缀。
	scriptDeviceAPIPrefix = scriptAPIPrefix + "/device"
)

// scriptBodyInput 保存 --body 与 --body-file 输入，加载时校验二者互斥。
type scriptBodyInput struct {
	raw     string // --body 传入的 JSON 文本
	file    string // --body-file 传入的文件路径
	rawSet  bool   // 是否显式传入 --body
	fileSet bool   // 是否显式传入 --body-file
}

// setRaw 记录 --body 参数。
func (in *scriptBodyInput) setRaw(raw string) {
	in.raw = raw
	in.rawSet = true
}

// setFile 记录 --body-file 参数。
func (in *scriptBodyInput) setFile(file string) {
	in.file = file
	in.fileSet = true
}

// load 读取并解析请求体 JSON 对象；未提供时返回空对象。
func (in scriptBodyInput) load() (map[string]any, error) {
	if in.rawSet && in.fileSet {
		return nil, fmt.Errorf("--body 与 --body-file 不能同时使用")
	}
	if in.fileSet {
		raw, err := os.ReadFile(in.file)
		if err != nil {
			return nil, fmt.Errorf("读取请求体文件失败: %w", err)
		}
		return parseBodyArg(string(raw))
	}
	if in.rawSet {
		return parseBodyArg(in.raw)
	}
	return map[string]any{}, nil
}

// scriptHelpRequested 判断协议脚本子命令是否请求帮助；只识别独立的 help/--help/-h，
// 避免把 --name help 等选项值误判为帮助请求。
func scriptHelpRequested(args []string) bool {
	if len(args) > 0 && args[0] == "help" {
		return true
	}
	for _, arg := range args {
		if arg == "--help" || arg == "-h" {
			return true
		}
	}
	return false
}

// scriptFlagError 输出参数错误并返回统一的参数错误退出码。
func scriptFlagError(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "Error: %v\n", err)
	return 2
}

// takeScriptFlagValue 读取当前选项后的参数值并返回下一个待处理索引。
func takeScriptFlagValue(args []string, i int, flag string) (string, int, error) {
	if i+1 >= len(args) {
		return "", i, fmt.Errorf("%s 缺少参数值", flag)
	}
	return args[i+1], i + 1, nil
}

// parseScriptIntFlag 将整数选项解析为十进制字符串，匹配后端 json ",string" 字段格式。
func parseScriptIntFlag(args []string, i int, flag string) (string, int, error) {
	raw, next, err := takeScriptFlagValue(args, i, flag)
	if err != nil {
		return "", i, err
	}
	n, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil {
		return "", i, fmt.Errorf("%s 需要整数，收到 %q", flag, raw)
	}
	return strconv.FormatInt(n, 10), next, nil
}

// parseScriptPositiveIntFlag 解析分页等必须为正整数的选项。
func parseScriptPositiveIntFlag(args []string, i int, flag string) (int64, int, error) {
	raw, next, err := takeScriptFlagValue(args, i, flag)
	if err != nil {
		return 0, i, err
	}
	n, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || n <= 0 {
		return 0, i, fmt.Errorf("%s 需要正整数，收到 %q", flag, raw)
	}
	return n, next, nil
}

// readScriptTextFile 读取脚本内容文件，保留原始换行与空格。
func readScriptTextFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("读取脚本文件失败: %w", err)
	}
	return string(data), nil
}

// readScriptJSONObjectFile 读取并解析 JSON 对象文件（用于调试消息）。
func readScriptJSONObjectFile(path, label string) (map[string]any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取%s失败: %w", label, err)
	}
	obj, err := parseBodyArg(string(data))
	if err != nil {
		return nil, fmt.Errorf("%s不是合法 JSON 对象: %w", label, err)
	}
	return obj, nil
}

// doScriptAPI 调用协议脚本接口，并复用统一的响应输出与业务错误判断。
func doScriptAPI(ctx context.Context, path string, body map[string]any, jsonOutput bool, stdout, stderr io.Writer) int {
	resp, err := client.DoAPI(ctx, client.APIRequest{Path: path, Body: body})
	if err != nil {
		fmt.Fprintf(stderr, "API error: %v\n", err)
		return 1
	}
	return outputResult(resp, jsonOutput, stdout, stderr)
}

// pagedScriptBody 构造协议脚本接口使用的分页请求体（分页字段按后端口径传字符串）。
func pagedScriptBody(page, size int64) map[string]any {
	return map[string]any{
		"page": map[string]any{
			"page": strconv.FormatInt(page, 10),
			"size": strconv.FormatInt(size, 10),
		},
	}
}

// runScriptGetList 查询协议脚本列表。
func runScriptGetList(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if scriptHelpRequested(args) {
		printScriptGetListHelp(stdout)
		return 0
	}

	page, size := int64(1), int64(20)
	jsonOutput := false
	filters := map[string]any{}

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--json", "-j":
			jsonOutput = true
		case "--page":
			value, next, err := parseScriptPositiveIntFlag(args, i, "--page")
			if err != nil {
				return scriptFlagError(stderr, err)
			}
			page = value
			i = next
		case "--size":
			value, next, err := parseScriptPositiveIntFlag(args, i, "--size")
			if err != nil {
				return scriptFlagError(stderr, err)
			}
			size = value
			i = next
		case "--trigger-dir", "--trigger-timer", "--status":
			value, next, err := parseScriptIntFlag(args, i, args[i])
			if err != nil {
				return scriptFlagError(stderr, err)
			}
			switch args[i] {
			case "--trigger-dir":
				filters["triggerDir"] = value
			case "--trigger-timer":
				filters["triggerTimer"] = value
			case "--status":
				filters["status"] = value
			}
			i = next
		default:
			if field, ok := scriptListStringFields[args[i]]; ok {
				value, next, err := takeScriptFlagValue(args, i, args[i])
				if err != nil {
					return scriptFlagError(stderr, err)
				}
				filters[field] = value
				i = next
				continue
			}
			return scriptFlagError(stderr, fmt.Errorf("未知选项: %s", args[i]))
		}
	}

	reqBody := pagedScriptBody(page, size)
	for key, value := range filters {
		reqBody[key] = value
	}
	return doScriptAPI(ctx, scriptAPIPrefix+"/get-list", reqBody, jsonOutput, stdout, stderr)
}

// scriptListStringFields 映射协议脚本列表的字符串过滤选项到请求字段。
var scriptListStringFields = map[string]string{
	"--name":           "name",
	"--trigger-handle": "triggerHandle",
	"--trigger-type":   "triggerType",
}

// runScriptGetOne 查询单个协议脚本详情。
func runScriptGetOne(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return runScriptIDRequest(ctx, scriptAPIPrefix+"/get-one", args, printScriptGetOneHelp, stdout, stderr)
}

// runScriptDelete 删除协议脚本。
func runScriptDelete(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return runScriptIDRequest(ctx, scriptAPIPrefix+"/delete", args, printScriptDeleteHelp, stdout, stderr)
}

// runScriptIDRequest 执行只接收 --id 与 --json 的协议脚本接口调用。
func runScriptIDRequest(ctx context.Context, path string, args []string, help func(io.Writer), stdout, stderr io.Writer) int {
	if scriptHelpRequested(args) {
		help(stdout)
		return 0
	}

	id := ""
	jsonOutput := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--id":
			value, next, err := takeScriptFlagValue(args, i, "--id")
			if err != nil {
				return scriptFlagError(stderr, err)
			}
			id = value
			i = next
		case "--json", "-j":
			jsonOutput = true
		default:
			return scriptFlagError(stderr, fmt.Errorf("未知选项: %s", args[i]))
		}
	}
	if id == "" {
		return scriptFlagError(stderr, fmt.Errorf("--id 是必填参数"))
	}

	return doScriptAPI(ctx, path, map[string]any{"id": id}, jsonOutput, stdout, stderr)
}

// 创建/更新协议脚本时，字符串选项与请求字段的映射。
var scriptUpsertStringFields = map[string]string{
	"--name":           "name",
	"--desc":           "desc",
	"--trigger-handle": "triggerHandle",
	"--trigger-type":   "triggerType",
	"--tenant-code":    "tenantCode",
}

// 创建/更新协议脚本时，整数选项与请求字段的映射（值按后端 `,string` 约定发送字符串）。
var scriptUpsertIntFields = map[string]string{
	"--trigger-dir":   "triggerDir",
	"--trigger-timer": "triggerTimer",
	"--status":        "status",
}

// runScriptCreate 创建协议脚本。
func runScriptCreate(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return runScriptUpsert(ctx, "create", false, args, stdout, stderr)
}

// runScriptUpdate 更新协议脚本。
func runScriptUpdate(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return runScriptUpsert(ctx, "update", true, args, stdout, stderr)
}

// runScriptUpsert 处理协议脚本创建/更新的参数合并与接口调用。
func runScriptUpsert(ctx context.Context, action string, requireID bool, args []string, stdout, stderr io.Writer) int {
	if scriptHelpRequested(args) {
		printScriptUpsertHelp(stdout, action)
		return 0
	}

	var bodyInput scriptBodyInput
	overrides := map[string]any{}
	jsonOutput := false
	id := ""
	idSet := false
	scriptFile := ""
	scriptFileSet := false
	scriptValueSet := false

	for i := 0; i < len(args); i++ {
		opt := args[i]
		switch opt {
		case "--json", "-j":
			jsonOutput = true
		case "--body":
			value, next, err := takeScriptFlagValue(args, i, opt)
			if err != nil {
				return scriptFlagError(stderr, err)
			}
			bodyInput.setRaw(value)
			i = next
		case "--body-file":
			value, next, err := takeScriptFlagValue(args, i, opt)
			if err != nil {
				return scriptFlagError(stderr, err)
			}
			bodyInput.setFile(value)
			i = next
		case "--id":
			if !requireID {
				return scriptFlagError(stderr, fmt.Errorf("create 命令请使用 --body 传入 id（如确需指定）"))
			}
			value, next, err := takeScriptFlagValue(args, i, opt)
			if err != nil {
				return scriptFlagError(stderr, err)
			}
			id = value
			idSet = true
			i = next
		case "--script":
			if !requireID {
				return scriptFlagError(stderr, fmt.Errorf("create 接口使用服务端内置脚本模板，请创建后使用 update --id <ID> --script-file <文件> 设置自定义脚本"))
			}
			value, next, err := takeScriptFlagValue(args, i, opt)
			if err != nil {
				return scriptFlagError(stderr, err)
			}
			overrides["script"] = value
			scriptValueSet = true
			i = next
		case "--script-file":
			if !requireID {
				return scriptFlagError(stderr, fmt.Errorf("create 接口使用服务端内置脚本模板，请创建后使用 update --id <ID> --script-file <文件> 设置自定义脚本"))
			}
			value, next, err := takeScriptFlagValue(args, i, opt)
			if err != nil {
				return scriptFlagError(stderr, err)
			}
			scriptFile = value
			scriptFileSet = true
			i = next
		default:
			if field, ok := scriptUpsertStringFields[opt]; ok {
				value, next, err := takeScriptFlagValue(args, i, opt)
				if err != nil {
					return scriptFlagError(stderr, err)
				}
				overrides[field] = value
				i = next
				continue
			}
			if field, ok := scriptUpsertIntFields[opt]; ok {
				if requireID && (field == "triggerDir" || field == "triggerTimer") {
					return scriptFlagError(stderr, fmt.Errorf("update 不支持修改 triggerDir/triggerTimer（以创建时配置为准）"))
				}
				value, next, err := parseScriptIntFlag(args, i, opt)
				if err != nil {
					return scriptFlagError(stderr, err)
				}
				overrides[field] = value
				i = next
				continue
			}
			return scriptFlagError(stderr, fmt.Errorf("未知选项: %s", opt))
		}
	}

	if scriptValueSet && scriptFileSet {
		return scriptFlagError(stderr, fmt.Errorf("--script 与 --script-file 不能同时使用"))
	}
	if scriptFileSet {
		content, err := readScriptTextFile(scriptFile)
		if err != nil {
			return scriptFlagError(stderr, err)
		}
		overrides["script"] = content
	}

	body, err := bodyInput.load()
	if err != nil {
		return scriptFlagError(stderr, err)
	}
	for field, value := range overrides {
		body[field] = value
	}
	if requireID {
		if idSet {
			body["id"] = id
		} else if _, ok := body["id"]; !ok {
			return scriptFlagError(stderr, fmt.Errorf("--id 是必填参数（也可在 --body 中提供 id）"))
		}
	}

	return doScriptAPI(ctx, scriptAPIPrefix+"/"+action, body, jsonOutput, stdout, stderr)
}

// runScriptDebug 在服务端隔离环境调试协议脚本。
func runScriptDebug(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if scriptHelpRequested(args) {
		printScriptDebugHelp(stdout)
		return 0
	}

	var bodyInput scriptBodyInput
	overrides := map[string]any{}
	jsonOutput := false
	scriptFile := ""
	scriptFileSet := false
	scriptValueSet := false
	reqRaw, reqFile := "", ""
	reqRawSet, reqFileSet := false, false
	respRaw, respFile := "", ""
	respRawSet, respFileSet := false, false

	for i := 0; i < len(args); i++ {
		opt := args[i]
		switch opt {
		case "--json", "-j":
			jsonOutput = true
		case "--body":
			value, next, err := takeScriptFlagValue(args, i, opt)
			if err != nil {
				return scriptFlagError(stderr, err)
			}
			bodyInput.setRaw(value)
			i = next
		case "--body-file":
			value, next, err := takeScriptFlagValue(args, i, opt)
			if err != nil {
				return scriptFlagError(stderr, err)
			}
			bodyInput.setFile(value)
			i = next
		case "--trigger-dir", "--trigger-timer":
			value, next, err := parseScriptIntFlag(args, i, opt)
			if err != nil {
				return scriptFlagError(stderr, err)
			}
			if opt == "--trigger-dir" {
				overrides["triggerDir"] = value
			} else {
				overrides["triggerTimer"] = value
			}
			i = next
		case "--script":
			value, next, err := takeScriptFlagValue(args, i, opt)
			if err != nil {
				return scriptFlagError(stderr, err)
			}
			overrides["script"] = value
			scriptValueSet = true
			i = next
		case "--script-file":
			value, next, err := takeScriptFlagValue(args, i, opt)
			if err != nil {
				return scriptFlagError(stderr, err)
			}
			scriptFile = value
			scriptFileSet = true
			i = next
		case "--req":
			value, next, err := takeScriptFlagValue(args, i, opt)
			if err != nil {
				return scriptFlagError(stderr, err)
			}
			reqRaw = value
			reqRawSet = true
			i = next
		case "--req-file":
			value, next, err := takeScriptFlagValue(args, i, opt)
			if err != nil {
				return scriptFlagError(stderr, err)
			}
			reqFile = value
			reqFileSet = true
			i = next
		case "--resp":
			value, next, err := takeScriptFlagValue(args, i, opt)
			if err != nil {
				return scriptFlagError(stderr, err)
			}
			respRaw = value
			respRawSet = true
			i = next
		case "--resp-file":
			value, next, err := takeScriptFlagValue(args, i, opt)
			if err != nil {
				return scriptFlagError(stderr, err)
			}
			respFile = value
			respFileSet = true
			i = next
		default:
			return scriptFlagError(stderr, fmt.Errorf("未知选项: %s", opt))
		}
	}

	if scriptValueSet && scriptFileSet {
		return scriptFlagError(stderr, fmt.Errorf("--script 与 --script-file 不能同时使用"))
	}
	if scriptFileSet {
		content, err := readScriptTextFile(scriptFile)
		if err != nil {
			return scriptFlagError(stderr, err)
		}
		overrides["script"] = content
	}

	body, err := bodyInput.load()
	if err != nil {
		return scriptFlagError(stderr, err)
	}
	for field, value := range overrides {
		body[field] = value
	}

	if reqRawSet && reqFileSet {
		return scriptFlagError(stderr, fmt.Errorf("--req 与 --req-file 不能同时使用"))
	}
	if reqFileSet {
		obj, err := readScriptJSONObjectFile(reqFile, "--req 文件")
		if err != nil {
			return scriptFlagError(stderr, err)
		}
		body["req"] = obj
	} else if reqRawSet {
		obj, err := parseBodyArg(reqRaw)
		if err != nil {
			return scriptFlagError(stderr, fmt.Errorf("--req 需要 JSON 对象: %w", err))
		}
		body["req"] = obj
	}

	if respRawSet && respFileSet {
		return scriptFlagError(stderr, fmt.Errorf("--resp 与 --resp-file 不能同时使用"))
	}
	if respFileSet {
		obj, err := readScriptJSONObjectFile(respFile, "--resp 文件")
		if err != nil {
			return scriptFlagError(stderr, err)
		}
		body["resp"] = obj
	} else if respRawSet {
		obj, err := parseBodyArg(respRaw)
		if err != nil {
			return scriptFlagError(stderr, fmt.Errorf("--resp 需要 JSON 对象: %w", err))
		}
		body["resp"] = obj
	}

	for _, field := range []string{"triggerDir", "triggerTimer", "script", "req"} {
		if _, ok := body[field]; !ok {
			return scriptFlagError(stderr, fmt.Errorf("%s 是必填字段（可通过对应选项或 --body 提供）", field))
		}
	}
	// 与服务端调试参数合同保持一致：up-after 分支必须同时提供 Req 与 Resp。
	if fmt.Sprint(body["triggerDir"]) == "1" && fmt.Sprint(body["triggerTimer"]) == "2" {
		if _, ok := body["resp"]; !ok {
			return scriptFlagError(stderr, fmt.Errorf("triggerDir=1 且 triggerTimer=2（上行后处理）时必须提供 resp（可用 --resp、--resp-file 或 --body 提供）"))
		}
	}

	return doScriptAPI(ctx, scriptAPIPrefix+"/debug", body, jsonOutput, stdout, stderr)
}

// runScriptBatchExport 批量导出协议脚本，返回包含 ZIP 的 OSS 地址。
func runScriptBatchExport(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if scriptHelpRequested(args) {
		printScriptBatchExportHelp(stdout)
		return 0
	}

	ids := make([]string, 0)
	idsSet := false
	jsonOutput := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--json", "-j":
			jsonOutput = true
		case "--ids":
			value, next, err := takeScriptFlagValue(args, i, "--ids")
			if err != nil {
				return scriptFlagError(stderr, err)
			}
			parts := strings.Split(value, ",")
			parsed := make([]string, 0, len(parts))
			for _, part := range parts {
				id := strings.TrimSpace(part)
				if id == "" {
					return scriptFlagError(stderr, fmt.Errorf("--ids 不能包含空 ID"))
				}
				parsed = append(parsed, id)
			}
			ids = parsed
			idsSet = true
			i = next
		default:
			return scriptFlagError(stderr, fmt.Errorf("未知选项: %s", args[i]))
		}
	}

	body := map[string]any{}
	if idsSet {
		body["ids"] = ids
	}
	return doScriptAPI(ctx, scriptAPIPrefix+"/batch-export", body, jsonOutput, stdout, stderr)
}

// runScriptBatchImport 通过 OSS ZIP 地址批量导入协议脚本。
func runScriptBatchImport(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if scriptHelpRequested(args) {
		printScriptBatchImportHelp(stdout)
		return 0
	}

	scriptsFile := ""
	scriptsFileSet := false
	jsonOutput := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--json", "-j":
			jsonOutput = true
		case "--scripts-file":
			value, next, err := takeScriptFlagValue(args, i, "--scripts-file")
			if err != nil {
				return scriptFlagError(stderr, err)
			}
			scriptsFile = value
			scriptsFileSet = true
			i = next
		default:
			return scriptFlagError(stderr, fmt.Errorf("未知选项: %s", args[i]))
		}
	}
	if !scriptsFileSet || strings.TrimSpace(scriptsFile) == "" {
		return scriptFlagError(stderr, fmt.Errorf("--scripts-file 是必填参数（协议脚本 ZIP 的 OSS 地址）"))
	}

	return doScriptAPI(ctx, scriptAPIPrefix+"/batch-import", map[string]any{"scriptsFile": scriptsFile}, jsonOutput, stdout, stderr)
}

// runScriptDevice 处理协议脚本产品/设备绑定子命令。
func runScriptDevice(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printScriptDeviceHelp(stdout)
		return 0
	}

	switch args[0] {
	case "get-list":
		return runScriptDeviceGetList(ctx, args[1:], stdout, stderr)
	case "get-one":
		return runScriptDeviceGetOne(ctx, args[1:], stdout, stderr)
	case "create":
		return runScriptDeviceCreate(ctx, args[1:], stdout, stderr)
	case "update":
		return runScriptDeviceUpdate(ctx, args[1:], stdout, stderr)
	case "delete":
		return runScriptDeviceDelete(ctx, args[1:], stdout, stderr)
	case "help", "--help", "-h":
		printScriptDeviceHelp(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "未知的 script device 子命令: %s\n", args[0])
		printScriptDeviceHelp(stderr)
		return 2
	}
}

// runScriptDeviceGetList 查询协议脚本绑定关系列表。
func runScriptDeviceGetList(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if scriptHelpRequested(args) {
		printScriptDeviceGetListHelp(stdout)
		return 0
	}

	page, size := int64(1), int64(20)
	jsonOutput := false
	filters := map[string]any{}
	for i := 0; i < len(args); i++ {
		opt := args[i]
		switch opt {
		case "--json", "-j":
			jsonOutput = true
		case "--page":
			value, next, err := parseScriptPositiveIntFlag(args, i, opt)
			if err != nil {
				return scriptFlagError(stderr, err)
			}
			page = value
			i = next
		case "--size":
			value, next, err := parseScriptPositiveIntFlag(args, i, opt)
			if err != nil {
				return scriptFlagError(stderr, err)
			}
			size = value
			i = next
		case "--with-script":
			filters["withScript"] = true
		case "--with-device":
			filters["withDevice"] = true
		case "--trigger-src", "--status":
			value, next, err := parseScriptIntFlag(args, i, opt)
			if err != nil {
				return scriptFlagError(stderr, err)
			}
			if opt == "--trigger-src" {
				filters["triggerSrc"] = value
			} else {
				filters["status"] = value
			}
			i = next
		default:
			if field, ok := scriptDeviceListStringFields[opt]; ok {
				value, next, err := takeScriptFlagValue(args, i, opt)
				if err != nil {
					return scriptFlagError(stderr, err)
				}
				filters[field] = value
				i = next
				continue
			}
			return scriptFlagError(stderr, fmt.Errorf("未知选项: %s", opt))
		}
	}

	reqBody := pagedScriptBody(page, size)
	for key, value := range filters {
		reqBody[key] = value
	}
	return doScriptAPI(ctx, scriptDeviceAPIPrefix+"/get-list", reqBody, jsonOutput, stdout, stderr)
}

// scriptDeviceListStringFields 映射绑定列表的字符串过滤选项到请求字段。
var scriptDeviceListStringFields = map[string]string{
	"--product-id":  "productID",
	"-p":            "productID",
	"--device-name": "deviceName",
	"-d":            "deviceName",
	"--script-id":   "scriptID",
}

// runScriptDeviceGetOne 查询单条协议脚本绑定详情。
func runScriptDeviceGetOne(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return runScriptIDRequest(ctx, scriptDeviceAPIPrefix+"/get-one", args, printScriptDeviceGetOneHelp, stdout, stderr)
}

// runScriptDeviceCreate 创建协议脚本产品/设备绑定。
func runScriptDeviceCreate(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return runScriptDeviceUpsert(ctx, "create", false, args, stdout, stderr)
}

// runScriptDeviceUpdate 更新协议脚本产品/设备绑定。
func runScriptDeviceUpdate(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return runScriptDeviceUpsert(ctx, "update", true, args, stdout, stderr)
}

// scriptDeviceUpsertStringFields 映射绑定创建/更新的字符串选项到请求字段。
var scriptDeviceUpsertStringFields = map[string]string{
	"--product-id":  "productID",
	"-p":            "productID",
	"--device-name": "deviceName",
	"-d":            "deviceName",
	"--script-id":   "scriptID",
	"--tenant-code": "tenantCode",
}

// scriptDeviceUpsertIntFields 映射绑定创建/更新的整数选项到请求字段（按 `,string` 发送字符串）。
var scriptDeviceUpsertIntFields = map[string]string{
	"--trigger-src": "triggerSrc",
	"--priority":    "priority",
	"--status":      "status",
}

// runScriptDeviceUpsert 处理绑定创建/更新的参数合并与接口调用。
func runScriptDeviceUpsert(ctx context.Context, action string, requireID bool, args []string, stdout, stderr io.Writer) int {
	if scriptHelpRequested(args) {
		printScriptDeviceUpsertHelp(stdout, action)
		return 0
	}

	var bodyInput scriptBodyInput
	overrides := map[string]any{}
	jsonOutput := false
	id := ""
	idSet := false
	for i := 0; i < len(args); i++ {
		opt := args[i]
		switch opt {
		case "--json", "-j":
			jsonOutput = true
		case "--body":
			value, next, err := takeScriptFlagValue(args, i, opt)
			if err != nil {
				return scriptFlagError(stderr, err)
			}
			bodyInput.setRaw(value)
			i = next
		case "--body-file":
			value, next, err := takeScriptFlagValue(args, i, opt)
			if err != nil {
				return scriptFlagError(stderr, err)
			}
			bodyInput.setFile(value)
			i = next
		case "--id":
			if !requireID {
				return scriptFlagError(stderr, fmt.Errorf("device create 请使用 --body 传入 id（如确需指定）"))
			}
			value, next, err := takeScriptFlagValue(args, i, opt)
			if err != nil {
				return scriptFlagError(stderr, err)
			}
			id = value
			idSet = true
			i = next
		default:
			if field, ok := scriptDeviceUpsertStringFields[opt]; ok {
				value, next, err := takeScriptFlagValue(args, i, opt)
				if err != nil {
					return scriptFlagError(stderr, err)
				}
				overrides[field] = value
				i = next
				continue
			}
			if field, ok := scriptDeviceUpsertIntFields[opt]; ok {
				value, next, err := parseScriptIntFlag(args, i, opt)
				if err != nil {
					return scriptFlagError(stderr, err)
				}
				overrides[field] = value
				i = next
				continue
			}
			return scriptFlagError(stderr, fmt.Errorf("未知选项: %s", opt))
		}
	}

	body, err := bodyInput.load()
	if err != nil {
		return scriptFlagError(stderr, err)
	}
	for field, value := range overrides {
		body[field] = value
	}
	if requireID {
		if idSet {
			body["id"] = id
		} else if _, ok := body["id"]; !ok {
			return scriptFlagError(stderr, fmt.Errorf("--id 是必填参数（也可在 --body 中提供 id）"))
		}
	}

	return doScriptAPI(ctx, scriptDeviceAPIPrefix+"/"+action, body, jsonOutput, stdout, stderr)
}

// runScriptDeviceDelete 解除协议脚本与产品/设备的绑定。
func runScriptDeviceDelete(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return runScriptIDRequest(ctx, scriptDeviceAPIPrefix+"/delete", args, printScriptDeviceDeleteHelp, stdout, stderr)
}

// printScriptHelp 输出协议脚本命令总帮助。
func printScriptHelp(w io.Writer) {
	fmt.Fprintln(w, "Usage: ur things script <subcommand> [options]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "协议脚本管理与本地工具（调用服务端接口时请使用 --app iot 上下文）")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  template <type>     生成脚本模板（本地）")
	fmt.Fprintln(w, "  validate <file|->   校验协议脚本（本地）")
	fmt.Fprintln(w, "  get-list            查询协议脚本列表")
	fmt.Fprintln(w, "  get-one             查询协议脚本详情")
	fmt.Fprintln(w, "  create              创建协议脚本")
	fmt.Fprintln(w, "  update              更新协议脚本")
	fmt.Fprintln(w, "  delete              删除协议脚本")
	fmt.Fprintln(w, "  debug               调试协议脚本")
	fmt.Fprintln(w, "  batch-export        批量导出协议脚本")
	fmt.Fprintln(w, "  batch-import        批量导入协议脚本")
	fmt.Fprintln(w, "  device              产品/设备绑定管理（get-list/get-one/create/update/delete）")
	fmt.Fprintln(w, "  help                显示帮助")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Run 'ur things script <subcommand> --help' for command options.")
}

// printScriptGetListHelp 输出协议脚本列表帮助。
func printScriptGetListHelp(w io.Writer) {
	fmt.Fprintln(w, "Usage: ur things script get-list [options]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Options:")
	fmt.Fprintln(w, "  --name string             脚本名称过滤")
	fmt.Fprintln(w, "  --trigger-dir string      触发方向: 1=上行 2=下行")
	fmt.Fprintln(w, "  --trigger-timer string    触发时机: 1=前处理 2=后处理")
	fmt.Fprintln(w, "  --trigger-handle string   触发 handle，如 thing/ota/config")
	fmt.Fprintln(w, "  --trigger-type string     触发类型，如 property/event/action")
	fmt.Fprintln(w, "  --status string           状态过滤")
	fmt.Fprintln(w, "  --page int                页码（默认 1）")
	fmt.Fprintln(w, "  --size int                每页大小（默认 20）")
	fmt.Fprintln(w, "  -j, --json                输出完整 JSON 响应")
}

// printScriptGetOneHelp 输出协议脚本详情帮助。
func printScriptGetOneHelp(w io.Writer) {
	fmt.Fprintln(w, "Usage: ur things script get-one --id <ID> [--json]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Options:")
	fmt.Fprintln(w, "  --id string   协议脚本 ID（必填）")
	fmt.Fprintln(w, "  -j, --json    输出完整 JSON 响应")
}

// printScriptDeleteHelp 输出协议脚本删除帮助。
func printScriptDeleteHelp(w io.Writer) {
	fmt.Fprintln(w, "Usage: ur things script delete --id <ID> [--json]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Options:")
	fmt.Fprintln(w, "  --id string   协议脚本 ID（必填）")
	fmt.Fprintln(w, "  -j, --json    输出完整 JSON 响应")
}

// printScriptUpsertHelp 输出协议脚本创建/更新帮助。
func printScriptUpsertHelp(w io.Writer, action string) {
	if action == "update" {
		fmt.Fprintln(w, "Usage: ur things script update --id <ID> [options]")
	} else {
		fmt.Fprintln(w, "Usage: ur things script create [options]")
	}
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Options:")
	if action == "update" {
		fmt.Fprintln(w, "  --id string               协议脚本 ID（必填，也可在 --body 中提供）")
	}
	fmt.Fprintln(w, "  --body string             完整请求体 JSON（与 --body-file 二选一）")
	fmt.Fprintln(w, "  --body-file string        从文件读取完整请求体 JSON")
	fmt.Fprintln(w, "  --name string             脚本名称")
	fmt.Fprintln(w, "  --desc string             描述")
	if action == "create" {
		fmt.Fprintln(w, "  --trigger-dir string      触发方向: 1=上行 2=下行")
		fmt.Fprintln(w, "  --trigger-timer string    触发时机: 1=前处理 2=后处理")
	} else {
		fmt.Fprintln(w, "  --script string           脚本内容（yaegi Go 脚本）")
		fmt.Fprintln(w, "  --script-file string      从文件读取脚本内容（与 --script 二选一）")
	}
	fmt.Fprintln(w, "  --trigger-handle string   触发 handle，如 thing/ota/config")
	fmt.Fprintln(w, "  --trigger-type string     触发类型，如 property/event/action")
	fmt.Fprintln(w, "  --status string           状态值")
	fmt.Fprintln(w, "  --tenant-code string      租户号（common 等按接口约定）")
	fmt.Fprintln(w, "  -j, --json                输出完整 JSON 响应")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "字段选项与 --body/--body-file 合并，显式选项覆盖请求体中的同名字段。")
	if action == "create" {
		fmt.Fprintln(w, "创建接口会写入服务端内置脚本模板；自定义脚本请在创建后通过 update --id <ID> --script-file <文件> 设置。")
	} else {
		fmt.Fprintln(w, "更新接口不修改 triggerDir/triggerTimer（以创建时配置为准）。")
	}
}

// printScriptDebugHelp 输出协议脚本调试帮助。
func printScriptDebugHelp(w io.Writer) {
	fmt.Fprintln(w, "Usage: ur things script debug [options]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "必填字段: triggerDir、triggerTimer、script、req；triggerDir=1 且 triggerTimer=2（上行后处理）时 resp 也必填")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Options:")
	fmt.Fprintln(w, "  --body string             完整调试请求体 JSON（与 --body-file 二选一）")
	fmt.Fprintln(w, "  --body-file string        从文件读取完整调试请求体 JSON")
	fmt.Fprintln(w, "  --trigger-dir string      触发方向: 1=上行 2=下行")
	fmt.Fprintln(w, "  --trigger-timer string    触发时机: 1=前处理 2=后处理")
	fmt.Fprintln(w, "  --script string           脚本内容")
	fmt.Fprintln(w, "  --script-file string      从文件读取脚本内容（与 --script 二选一）")
	fmt.Fprintln(w, "  --req string              模拟请求消息 PublishMsg JSON（与 --req-file 二选一）")
	fmt.Fprintln(w, "  --req-file string         从文件读取模拟请求消息 JSON")
	fmt.Fprintln(w, "  --resp string             模拟响应消息 PublishMsg JSON（上行后处理时必填，与 --resp-file 二选一）")
	fmt.Fprintln(w, "  --resp-file string        从文件读取模拟响应消息 JSON（上行后处理时必填）")
	fmt.Fprintln(w, "  -j, --json                输出完整 JSON 响应")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Example:")
	fmt.Fprintln(w, "  ur --app iot things script debug --trigger-dir 1 --trigger-timer 1 --script-file ./script.go --req-file ./req.json")
}

// printScriptBatchExportHelp 输出协议脚本批量导出帮助。
func printScriptBatchExportHelp(w io.Writer) {
	fmt.Fprintln(w, "Usage: ur things script batch-export [options]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Options:")
	fmt.Fprintln(w, "  --ids string   要导出的脚本 ID，逗号分隔（省略时按接口默认范围导出）")
	fmt.Fprintln(w, "  -j, --json     输出完整 JSON 响应（包含 scriptsFile OSS 地址）")
}

// printScriptBatchImportHelp 输出协议脚本批量导入帮助。
func printScriptBatchImportHelp(w io.Writer) {
	fmt.Fprintln(w, "Usage: ur things script batch-import --scripts-file <OSS-URL> [--json]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Options:")
	fmt.Fprintln(w, "  --scripts-file string   协议脚本 ZIP 的 OSS 地址（必填）")
	fmt.Fprintln(w, "  -j, --json              输出完整 JSON 响应")
}

// printScriptDeviceHelp 输出协议脚本绑定管理帮助。
func printScriptDeviceHelp(w io.Writer) {
	fmt.Fprintln(w, "Usage: ur things script device <subcommand> [options]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "协议脚本产品/设备绑定管理")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  get-list   查询绑定关系列表")
	fmt.Fprintln(w, "  get-one    查询绑定关系详情")
	fmt.Fprintln(w, "  create     创建绑定关系")
	fmt.Fprintln(w, "  update     更新绑定关系")
	fmt.Fprintln(w, "  delete     解除绑定关系")
	fmt.Fprintln(w, "  help       显示帮助")
}

// printScriptDeviceGetListHelp 输出绑定列表帮助。
func printScriptDeviceGetListHelp(w io.Writer) {
	fmt.Fprintln(w, "Usage: ur things script device get-list [options]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Options:")
	fmt.Fprintln(w, "  --trigger-src string      触发源: 1=产品级 2=设备级")
	fmt.Fprintln(w, "  -p, --product-id string   产品 ID 过滤")
	fmt.Fprintln(w, "  -d, --device-name string  设备名称过滤")
	fmt.Fprintln(w, "  --script-id string        协议脚本 ID 过滤")
	fmt.Fprintln(w, "  --status string           状态过滤")
	fmt.Fprintln(w, "  --with-script             返回关联脚本详情")
	fmt.Fprintln(w, "  --with-device             返回关联产品/设备详情")
	fmt.Fprintln(w, "  --page int                页码（默认 1）")
	fmt.Fprintln(w, "  --size int                每页大小（默认 20）")
	fmt.Fprintln(w, "  -j, --json                输出完整 JSON 响应")
}

// printScriptDeviceGetOneHelp 输出绑定详情帮助。
func printScriptDeviceGetOneHelp(w io.Writer) {
	fmt.Fprintln(w, "Usage: ur things script device get-one --id <ID> [--json]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Options:")
	fmt.Fprintln(w, "  --id string   绑定记录 ID（必填）")
	fmt.Fprintln(w, "  -j, --json    输出完整 JSON 响应")
}

// printScriptDeviceDeleteHelp 输出解除绑定帮助。
func printScriptDeviceDeleteHelp(w io.Writer) {
	fmt.Fprintln(w, "Usage: ur things script device delete --id <ID> [--json]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Options:")
	fmt.Fprintln(w, "  --id string   绑定记录 ID（必填）")
	fmt.Fprintln(w, "  -j, --json    输出完整 JSON 响应")
}

// printScriptDeviceUpsertHelp 输出绑定创建/更新帮助。
func printScriptDeviceUpsertHelp(w io.Writer, action string) {
	if action == "update" {
		fmt.Fprintln(w, "Usage: ur things script device update --id <ID> [options]")
	} else {
		fmt.Fprintln(w, "Usage: ur things script device create [options]")
	}
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Options:")
	if action == "update" {
		fmt.Fprintln(w, "  --id string               绑定记录 ID（必填，也可在 --body 中提供）")
	}
	fmt.Fprintln(w, "  --body string             完整请求体 JSON（与 --body-file 二选一）")
	fmt.Fprintln(w, "  --body-file string        从文件读取完整请求体 JSON")
	fmt.Fprintln(w, "  --trigger-src string      触发源: 1=产品级 2=设备级")
	fmt.Fprintln(w, "  -p, --product-id string   产品 ID")
	fmt.Fprintln(w, "  -d, --device-name string  设备名称（设备级绑定时使用）")
	fmt.Fprintln(w, "  --script-id string        协议脚本 ID")
	fmt.Fprintln(w, "  --priority string         执行优先级")
	fmt.Fprintln(w, "  --status string           状态值")
	fmt.Fprintln(w, "  --tenant-code string      租户号（common 等按接口约定）")
	fmt.Fprintln(w, "  -j, --json                输出完整 JSON 响应")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "字段选项与 --body/--body-file 合并，显式选项覆盖请求体中的同名字段。")
}
