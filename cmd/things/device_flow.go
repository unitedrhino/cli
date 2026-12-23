// device_flow.go 提供设备流转管理命令，复用现有鉴权和应用上下文。
package things

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"gitee.com/unitedrhino/cli/internal/client"
	"gitee.com/unitedrhino/cli/internal/notice"
	"github.com/spf13/cobra"
)

// deviceFlowAction 按服务端路径列出必填 JSON 字段和可单独输入的简单参数。
// 复杂配置只接受完整 JSON，避免局部选项无意覆盖整个来源、行为或连接配置。
type deviceFlowAction struct {
	path, title, required, flags string
}

// deviceFlowActions 与设备流转的 18 个管理接口一一对应。
var deviceFlowActions = []deviceFlowAction{
	{"rule/create", "创建停用规则", "name", "name description"},
	{"rule/get-one", "查看规则及修订号", "ruleID", "rule-id"},
	{"rule/get-list", "筛选规则", "page", "page size keyword enabled project-id area-id"},
	{"rule/update", "修改停用规则，来源和行为请用 --body-file", "ruleID expectedRevision", "rule-id expected-revision name description"},
	{"rule/start", "启用规则并开始转发新消息", "ruleID expectedRevision", "rule-id expected-revision"},
	{"rule/stop", "停用规则", "ruleID expectedRevision", "rule-id expected-revision"},
	{"rule/delete", "删除停用规则", "ruleID expectedRevision", "rule-id expected-revision"},
	{"rule/debug-run", "用 --body-file 提交含 sampleMessage 的样例，仅预览不投递", "ruleID expectedRevision sampleMessage", ""},
	{"rule/get-debug-history", "查询调试历史", "ruleID page", "rule-id page size"},
	{"target/create", "创建接收方，请用 --body-file - 安全输入配置", "name type enabled configVersion config", ""},
	{"target/get-one", "查看接收方及目的地修订号", "targetID", "target-id"},
	{"target/get-list", "筛选接收方", "page", "page size keyword type enabled"},
	{"target/get-references", "查询引用此接收方的规则", "targetID page", "target-id page size"},
	{"target/test", "实际连接接收方，不投递业务消息", "targetID expectedRevision", "target-id expected-revision timeout-ms"},
	{"target/update", "修改接收方，连接配置请用 --body-file -", "targetID expectedRevision", "target-id expected-revision name description enabled"},
	{"target/delete", "删除无引用的接收方", "targetID expectedRevision", "target-id expected-revision"},
	{"monitor/summary", "查询指定区间内的运行统计", "ruleID from to", "rule-id from to action-id"},
	{"monitor/get-runs", "查询运行采样与投递结果", "ruleID page from to", "rule-id page size from to action-id status failure-code"},
}

// deviceFlowFlags 将命令行参数映射为 JSON 字段名、默认值和帮助文案。
var deviceFlowFlags = map[string]struct{ key, def, help string }{
	"rule-id":           {"ruleID", "", "规则 ID"},
	"target-id":         {"targetID", "", "接收方 ID"},
	"expected-revision": {"expectedRevision", "", "最近一次查询的 revision"},
	"name":              {"name", "", "名称"},
	"description":       {"description", "", "说明，可传空字符串清除"},
	"page":              {"page", "1", "页码"},
	"size":              {"size", "20", "每页条数，最大 200"},
	"keyword":           {"keyword", "", "搜索关键词"},
	"type":              {"type", "", "http、mqtt、postgres、mysql 或 tdengine"},
	"enabled":           {"enabled", "", "启用状态，显式传 true 或 false"},
	"project-id":        {"projectID", "", "来源项目 ID"},
	"area-id":           {"areaID", "", "来源区域 ID，需同时指定项目"},
	"timeout-ms":        {"timeoutMs", "", "连接测试超时毫秒数，1 至 10000"},
	"from":              {"from", "", "起始 Unix 毫秒时间戳，包含"},
	"to":                {"to", "", "截止 Unix 毫秒时间戳，不包含"},
	"action-id":         {"actionID", "", "行为 ID"},
	"status":            {"status", "", "运行状态"},
	"failure-code":      {"failureCode", "", "失败分类"},
}

func init() { ThingsCmd.AddCommand(newDeviceFlowCommand()) }

// newDeviceFlowCommand 生成独立的命令树，避免不同操作之间共享请求参数。
func newDeviceFlowCommand() *cobra.Command {
	root := &cobra.Command{Use: "device-flow", Short: "设备流转规则、接收方与运行监控"}
	groups := map[string]*cobra.Command{}
	for key, title := range map[string]string{"rule": "规则管理与调试", "target": "接收方管理与连接测试", "monitor": "运行统计与投递记录"} {
		groups[key] = &cobra.Command{Use: key, Short: title}
		root.AddCommand(groups[key])
	}
	for _, a := range deviceFlowActions {
		group, name, _ := strings.Cut(a.path, "/")
		cmd := &cobra.Command{Use: name, Short: a.title, Args: cobra.NoArgs, RunE: a.run}
		cmd.Flags().Bool("json", false, "输出包含 code、msg 和 data 的 JSON")
		cmd.Flags().String("body-file", "", "完整 JSON 请求文件，- 从标准输入读取，不可与业务参数混用")
		if group != "target" {
			cmd.Flags().String("body", "", "完整的非敏感 JSON 请求，敏感数据请用 --body-file -")
		}
		for _, key := range strings.Fields(a.flags) {
			f := deviceFlowFlags[key]
			cmd.Flags().String(key, f.def, f.help)
		}
		groups[group].AddCommand(cmd)
	}
	return root
}

// run 发送一次管理请求。网关解码错误可能携带原文，连接配置的失败响应也可能回显凭证。
func (a deviceFlowAction) run(cmd *cobra.Command, _ []string) error {
	payload, err := a.request(cmd)
	if err != nil {
		return err
	}
	if err = a.validate(payload); err != nil {
		return err
	}
	resp, err := client.DoAPI(cmd.Context(), client.APIRequest{Path: "/api/v1/things/device-flow/" + a.path, Body: payload})
	if err != nil {
		return fmt.Errorf("设备流转请求失败，请检查登录状态、平台地址和网络")
	}
	if resp.Code != 200 && (a.path == "target/create" || a.path == "target/update") {
		resp.Msg = "接收方保存失败，已隐藏可能包含凭证的响应详情"
		resp.Data = nil
	}
	asJSON, _ := cmd.Flags().GetBool("json")
	var out []byte
	if asJSON {
		out, err = notice.MarshalJSON(resp, true)
	} else if resp.Code == 200 {
		out, err = json.MarshalIndent(resp.Data, "", "  ")
	}
	if err != nil {
		return err
	}
	if len(out) > 0 {
		if _, err = fmt.Fprintln(cmd.OutOrStdout(), string(out)); err != nil {
			return err
		}
	}
	if resp.Code != 200 {
		return fmt.Errorf("设备流转操作失败（%d）%s", resp.Code, resp.Msg)
	}
	return nil
}

// request 分开处理完整请求与简单参数。只有参数模式会填充默认页码和大小。
func (a deviceFlowAction) request(cmd *cobra.Command) (map[string]any, error) {
	flags := cmd.Flags()
	fromFile, inline := flags.Changed("body-file"), flags.Changed("body")
	params := strings.Fields(a.flags)
	if fromFile || inline {
		if fromFile && inline {
			return nil, fmt.Errorf("--body 和 --body-file 不可同时指定")
		}
		for _, k := range params {
			if flags.Changed(k) {
				return nil, fmt.Errorf("完整 JSON 不可与 --%s 混用", k)
			}
		}
		if inline {
			s, _ := flags.GetString("body")
			return readDeviceFlowBody(strings.NewReader(s))
		}
		file, _ := flags.GetString("body-file")
		if file == "-" {
			return readDeviceFlowBody(cmd.InOrStdin())
		}
		f, err := os.Open(file)
		if err != nil {
			return nil, fmt.Errorf("无法打开请求文件")
		}
		defer f.Close()
		return readDeviceFlowBody(f)
	}
	if len(params) == 0 {
		return nil, fmt.Errorf("请用 --body-file 提交完整请求")
	}
	m := map[string]any{}
	page := map[string]any{}
	for _, k := range params {
		v, _ := flags.GetString(k)
		if k == "page" || k == "size" {
			page[k] = v
			continue
		}
		if !flags.Changed(k) {
			continue
		}
		switch k {
		case "enabled":
			if v != "true" && v != "false" {
				return nil, fmt.Errorf("--enabled 只能是 true 或 false")
			}
			m["enabled"] = v == "true"
		case "timeout-ms":
			m["timeoutMs"] = json.Number(v)
		default:
			m[deviceFlowFlags[k].key] = v
		}
	}
	if len(page) > 0 {
		m["page"] = page
	}
	return m, nil
}

// validate 对两种输入统一校验必填项、修订号、时间范围与分页。嵌套业务配置由服务端校验。
func (a deviceFlowAction) validate(m map[string]any) error {
	for _, k := range strings.Fields(a.required) {
		if m[k] == nil {
			return fmt.Errorf("缺少必填字段 %s", k)
		}
	}
	for _, k := range []string{"ruleID", "targetID", "expectedRevision", "actionID", "projectID", "areaID", "from", "to"} {
		if v, ok := m[k]; ok && flowPositive(v) == 0 {
			return fmt.Errorf("%s 必须是正十进制整数字符串", k)
		}
	}
	if m["from"] != nil && flowPositive(m["from"]) >= flowPositive(m["to"]) {
		return fmt.Errorf("截止时间必须晚于起始时间")
	}
	if m["areaID"] != nil && m["projectID"] == nil {
		return fmt.Errorf("指定区域时必须同时提供项目 ID")
	}
	if v, ok := m["page"]; ok {
		p, _ := v.(map[string]any)
		size := flowPositive(p["size"])
		if flowPositive(p["page"]) == 0 || size == 0 || size > 200 {
			return fmt.Errorf("page 和 size 必须是正整数字符串，size 最大为 200")
		}
	}
	if v, ok := m["timeoutMs"]; ok {
		n, _ := v.(json.Number)
		i, err := n.Int64()
		if err != nil || i < 1 || i > 10000 {
			return fmt.Errorf("timeoutMs 必须为 1 到 10000 的整数")
		}
	}
	if v, ok := m["name"]; ok {
		s, _ := v.(string)
		if strings.TrimSpace(s) == "" {
			return fmt.Errorf("名称不能为空")
		}
	}
	if v, ok := m["enabled"]; ok {
		if _, valid := v.(bool); !valid {
			return fmt.Errorf("enabled 必须为布尔值")
		}
	}
	if a.path == "rule/update" || a.path == "target/update" {
		fields := "name description source actions"
		if a.path == "target/update" {
			fields = "name description enabled config"
		}
		for _, key := range strings.Fields(fields) {
			if _, ok := m[key]; ok {
				return nil
			}
		}
		return fmt.Errorf("请至少提供一个更新字段")
	}
	return nil
}

// flowPositive 将正十进制字符串转换为整数用于比较，非法值返回零。
func flowPositive(v any) int64 {
	s, _ := v.(string)
	i, err := strconv.ParseUint(s, 10, 63)
	if err != nil {
		return 0
	}
	return int64(i)
}

// readDeviceFlowBody 只接受单个 JSON 对象，按服务端 1 MiB 上限读取并保留数字精度。
func readDeviceFlowBody(r io.Reader) (map[string]any, error) {
	const maxBytes = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil || len(raw) > maxBytes || !utf8.Valid(raw) {
		return nil, fmt.Errorf("请求必须为不超过 1 MiB 的 UTF-8 JSON")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var m map[string]any
	if d.Decode(&m) != nil || m == nil || d.Decode(new(any)) != io.EOF {
		return nil, fmt.Errorf("请求必须是单个 JSON 对象")
	}
	d = json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if err := checkFlowKeys(d, 0); err != nil {
		return nil, err
	}
	return m, nil
}

// checkFlowKeys 逐层检查重复键，避免解码器悄悄覆盖目标地址或修订号。
func checkFlowKeys(d *json.Decoder, depth int) error {
	if depth > 32 {
		return fmt.Errorf("请求嵌套超过 32 层")
	}
	token, err := d.Token()
	if err != nil {
		return err
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	seen := map[string]bool{}
	for d.More() {
		if delim == '{' {
			k, err := d.Token()
			if err != nil {
				return err
			}
			key, _ := k.(string)
			if seen[key] {
				return fmt.Errorf("JSON 中存在重复字段")
			}
			seen[key] = true
		}
		if err := checkFlowKeys(d, depth+1); err != nil {
			return err
		}
	}
	_, err = d.Token()
	return err
}
