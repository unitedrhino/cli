// device_flow_test.go 验证设备流转请求的精度、修订约束、凭证保护与错误输出。
package things

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestDeviceFlowRequest 验证同一命令在参数和完整 JSON 模式下的线格式与失败边界。
func TestDeviceFlowRequest(t *testing.T) {
	// 固定的回显标记用于确保网关错误和接收方配置不会出现在 CLI 输出中。
	const marker = "fixture-sensitive-value"
	for _, tc := range []struct {
		name, args, stdin, path, body, reply string
		fail                                 bool
	}{
		{"显式关闭与大整数", "target update --target-id 9007199254740993 --expected-revision 3 --enabled=false", "", "target/update", `{"enabled":false,"expectedRevision":"3","targetID":"9007199254740993"}`, `{"code":200}`, false},
		{"默认分页", "rule get-list", "", "rule/get-list", `{"page":{"page":"1","size":"20"}}`, `{"code":200}`, false},
		{"大数样例", "rule debug-run --body-file -", `{"ruleID":"7","expectedRevision":"1","sampleMessage":{"x":9007199254740993}}`, "rule/debug-run", `{"expectedRevision":"1","ruleID":"7","sampleMessage":{"x":9007199254740993}}`, `{"code":200}`, false},
		{"禁止重复键", "rule debug-run --body-file -", `{"ruleID":"7","expectedRevision":"1","sampleMessage":{"x":1,"x":2}}`, "", "", "", true},
		{"缺少修订号", "rule start --rule-id 2", "", "", "", "", true},
		{"禁止混用", "rule stop --body-file - --rule-id 7", `{"ruleID":"8","expectedRevision":"1"}`, "", "", "", true},
		{"禁止反向时间", "monitor summary --rule-id 7 --from 20 --to 10", "", "", "", "", true},
		{"业务错误隐藏凭证", "target update --body-file -", `{"name":"new","expectedRevision":"1","targetID":"7"}`, "target/update", `{"expectedRevision":"1","name":"new","targetID":"7"}`, `{"code":409,"msg":"` + marker + `","data":"` + marker + `"}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// 仅接收本机请求，拒绝越过参数校验的非法操作。
			calls := make(chan string, 2)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				b, _ := io.ReadAll(r.Body)
				calls <- string(b)
				if tc.path == "" || r.Method != "POST" || r.URL.Path != "/api/v1/things/device-flow/"+tc.path {
					t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
				}
				io.WriteString(w, tc.reply)
			}))
			defer srv.Close()
			t.Setenv("UR_BASE_URL", srv.URL)
			t.Setenv("UR_APP_ID", "200")
			t.Setenv("UR_TENANT_CODE", "test")
			t.Setenv("UR_TOKEN", "test-token")
			var out, stderr bytes.Buffer
			cmd := newDeviceFlowCommand()
			cmd.SilenceUsage = true
			cmd.SetArgs(append(strings.Fields(tc.args), "--json"))
			cmd.SetIn(strings.NewReader(tc.stdin))
			cmd.SetOut(&out)
			cmd.SetErr(&stderr)
			err := cmd.Execute()
			if (err != nil) != tc.fail || strings.Contains(out.String()+stderr.String(), marker) {
				t.Fatal("命令退出状态错误或回显了敏感字段")
			}
			if tc.path != "" {
				if len(calls) != 1 || <-calls != tc.body || !json.Valid(out.Bytes()) {
					t.Fatal("请求次数、请求体或 JSON 输出不符")
				}
			} else if len(calls) != 0 {
				t.Fatal("非法输入不应发出请求")
			}
		})
	}
}
