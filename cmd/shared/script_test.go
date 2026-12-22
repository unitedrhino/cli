// script_test.go — 验证协议脚本手工命令的帮助路径、参数合并与请求体类型。
package shared

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// TestScriptCommandHelpUsesNestedPaths 验证子命令帮助给出可直接执行的完整路径。
func TestScriptCommandHelpUsesNestedPaths(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "列表", args: []string{"get-list", "--help"}, want: "Usage: ur things script get-list [options]"},
		{name: "调试", args: []string{"debug", "--help"}, want: "Usage: ur things script debug [options]"},
		{name: "绑定列表", args: []string{"device", "get-list", "--help"}, want: "Usage: ur things script device get-list [options]"},
		{name: "创建绑定", args: []string{"device", "create", "--help"}, want: "Usage: ur things script device create [options]"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout bytes.Buffer
			if code := runScript(tc.args, &stdout, io.Discard); code != 0 {
				t.Fatalf("exit=%d", code)
			}
			if !bytes.Contains(stdout.Bytes(), []byte(tc.want)) {
				t.Fatalf("help=%q, want %q", stdout.String(), tc.want)
			}
		})
	}
}

// TestScriptCreateMergesBodyAndFlags 验证脚本创建时字段选项覆盖请求体，
// 且 `,string` 数值字段统一按字符串发送。
func TestScriptCreateMergesBodyAndFlags(t *testing.T) {
	var got map[string]any
	var gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if got := r.Header.Get("app-id"); got != "200" {
			t.Errorf("app-id=%q", got)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode body: %v", err)
		}
		_, _ = io.WriteString(w, `{"code":200,"data":{"id":"12"}}`)
	}))
	defer server.Close()
	setDeviceCommandTestEnv(t, server.URL)

	var stdout, stderr bytes.Buffer
	code := runScript([]string{
		"create",
		"--body", `{"name":"旧名称","desc":"保留描述"}`,
		"--name", "新名称",
		"--trigger-dir", "1",
		"--trigger-timer", "2",
		"--trigger-handle", "thing",
		"--trigger-type", "property",
		"--status", "1",
		"--tenant-code", "tenant-a",
		"--json",
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit=%d stderr=%s", code, stderr.String())
	}
	if gotPath != "/api/v1/things/protocol/script/create" {
		t.Fatalf("path=%q", gotPath)
	}
	if got["name"] != "新名称" || got["desc"] != "保留描述" {
		t.Fatalf("body=%#v", got)
	}
	for field, want := range map[string]string{
		"triggerDir": "1", "triggerTimer": "2", "status": "1",
		"triggerHandle": "thing", "triggerType": "property", "tenantCode": "tenant-a",
	} {
		if got[field] != want {
			t.Fatalf("%s=%#v, want %q", field, got[field], want)
		}
	}
}

// TestScriptUpdateUsesScriptFile 验证更新脚本时从文件读取完整脚本内容并附带脚本 ID。
func TestScriptUpdateUsesScriptFile(t *testing.T) {
	var got map[string]any
	var gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode body: %v", err)
		}
		_, _ = io.WriteString(w, `{"code":200,"data":null}`)
	}))
	defer server.Close()
	setDeviceCommandTestEnv(t, server.URL)

	scriptFile := filepath.Join(t.TempDir(), "script.go")
	scriptContent := "import \"log\"\nfunc Handle() {}\n"
	if err := os.WriteFile(scriptFile, []byte(scriptContent), 0644); err != nil {
		t.Fatal(err)
	}

	code := runScript([]string{"update", "--id", "42", "--script-file", scriptFile, "--json"}, io.Discard, io.Discard)
	if code != 0 {
		t.Fatalf("exit=%d", code)
	}
	if gotPath != "/api/v1/things/protocol/script/update" {
		t.Fatalf("path=%q", gotPath)
	}
	if got["id"] != "42" || got["script"] != scriptContent {
		t.Fatalf("body=%#v", got)
	}
}

// TestScriptDebugUsesFilesAndStringFields 验证调试命令加载脚本与请求文件并按字符串发送上下文字段。
func TestScriptDebugUsesFilesAndStringFields(t *testing.T) {
	var got map[string]any
	var gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode body: %v", err)
		}
		_, _ = io.WriteString(w, `{"code":200,"data":{"logs":[],"out":null}}`)
	}))
	defer server.Close()
	setDeviceCommandTestEnv(t, server.URL)

	dir := t.TempDir()
	scriptFile := filepath.Join(dir, "debug.go")
	if err := os.WriteFile(scriptFile, []byte("func Handle() {}\n"), 0644); err != nil {
		t.Fatal(err)
	}
	reqFile := filepath.Join(dir, "req.json")
	if err := os.WriteFile(reqFile, []byte(`{"handle":"thing","type":"property","payload":"e30="}`), 0644); err != nil {
		t.Fatal(err)
	}

	code := runScript([]string{
		"debug",
		"--trigger-dir", "2",
		"--trigger-timer", "1",
		"--script-file", scriptFile,
		"--req-file", reqFile,
		"--json",
	}, io.Discard, io.Discard)
	if code != 0 {
		t.Fatalf("exit=%d", code)
	}
	if gotPath != "/api/v1/things/protocol/script/debug" {
		t.Fatalf("path=%q", gotPath)
	}
	if got["triggerDir"] != "2" || got["triggerTimer"] != "1" {
		t.Fatalf("body=%#v", got)
	}
	if got["script"] != "func Handle() {}\n" {
		t.Fatalf("script=%#v", got["script"])
	}
	req, ok := got["req"].(map[string]any)
	if !ok || req["handle"] != "thing" || req["type"] != "property" {
		t.Fatalf("req=%#v", got["req"])
	}
}

// TestScriptDeviceListAndDeleteContracts 验证绑定列表的字符串分页/过滤字段以及删除请求的字符串 ID。
func TestScriptDeviceListAndDeleteContracts(t *testing.T) {
	var gotBody map[string]any
	var gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode body: %v", err)
		}
		_, _ = io.WriteString(w, `{"code":200,"data":{}}`)
	}))
	defer server.Close()
	setDeviceCommandTestEnv(t, server.URL)

	code := runScript([]string{
		"device", "get-list",
		"--page", "2", "--size", "50",
		"--trigger-src", "1",
		"-p", "product-a",
		"-d", "device-a",
		"--script-id", "7",
		"--status", "1",
		"--with-script", "--with-device",
		"--json",
	}, io.Discard, io.Discard)
	if code != 0 {
		t.Fatalf("get-list exit=%d", code)
	}
	if gotPath != "/api/v1/things/protocol/script/device/get-list" {
		t.Fatalf("path=%q", gotPath)
	}
	page, ok := gotBody["page"].(map[string]any)
	if !ok || page["page"] != "2" || page["size"] != "50" {
		t.Fatalf("page=%#v", gotBody["page"])
	}
	if gotBody["triggerSrc"] != "1" || gotBody["scriptID"] != "7" || gotBody["status"] != "1" {
		t.Fatalf("body=%#v", gotBody)
	}
	if gotBody["productID"] != "product-a" || gotBody["deviceName"] != "device-a" {
		t.Fatalf("body=%#v", gotBody)
	}
	if gotBody["withScript"] != true || gotBody["withDevice"] != true {
		t.Fatalf("body=%#v", gotBody)
	}

	code = runScript([]string{"device", "delete", "--id", "99", "--json"}, io.Discard, io.Discard)
	if code != 0 {
		t.Fatalf("delete exit=%d", code)
	}
	if gotPath != "/api/v1/things/protocol/script/device/delete" || gotBody["id"] != "99" {
		t.Fatalf("path=%q body=%#v", gotPath, gotBody)
	}
}

// TestScriptBatchAndValidation 验证批量导出/导入请求格式及缺少必填 ID 时不发请求。
func TestScriptBatchAndValidation(t *testing.T) {
	var gotBody map[string]any
	var gotPath string
	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		gotPath = r.URL.Path
		gotBody = nil
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode body: %v", err)
		}
		_, _ = io.WriteString(w, `{"code":200,"data":{}}`)
	}))
	defer server.Close()
	setDeviceCommandTestEnv(t, server.URL)

	if code := runScript([]string{"batch-export", "--ids", "1, 2", "--json"}, io.Discard, io.Discard); code != 0 {
		t.Fatalf("export exit=%d", code)
	}
	if gotPath != "/api/v1/things/protocol/script/batch-export" {
		t.Fatalf("path=%q", gotPath)
	}
	ids, ok := gotBody["ids"].([]any)
	if !ok || len(ids) != 2 || ids[0] != "1" || ids[1] != "2" {
		t.Fatalf("ids=%#v", gotBody["ids"])
	}

	if code := runScript([]string{"batch-import", "--scripts-file", "oss://scripts.zip", "--json"}, io.Discard, io.Discard); code != 0 {
		t.Fatalf("import exit=%d", code)
	}
	if gotPath != "/api/v1/things/protocol/script/batch-import" || gotBody["scriptsFile"] != "oss://scripts.zip" {
		t.Fatalf("path=%q body=%#v", gotPath, gotBody)
	}

	before := requestCount
	for _, args := range [][]string{
		{"update", "--name", "缺 ID"},
		{"device", "update", "--priority", "1"},
		{"get-list", "--trigger-dir", "not-int"},
		{"create", "--script-file", "/tmp/not-used.go"},
		{"update", "--id", "1", "--trigger-timer", "2"},
		{"debug", "--body", `{"triggerDir":"1","triggerTimer":"2","script":"func Handle(){}","req":{}}`},
	} {
		if code := runScript(args, io.Discard, io.Discard); code == 0 {
			t.Fatalf("args %v 应返回参数错误", args)
		}
	}
	if requestCount != before {
		t.Fatalf("参数错误不应发送请求: before=%d after=%d", before, requestCount)
	}
}
