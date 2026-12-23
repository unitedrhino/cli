# 设备流转 CLI 指南（v0.9.9）

设备流转按一类消息来源和条件筛选，再投递到 HTTP、MQTT、PostgreSQL、MySQL 或 TDengine。以下命令只作配置示例；不要对生产目标做测试或发送真实消息。启用规则、扩大范围、改接收地址前先取得用户授权。

## CLI 与 API

命令根：`ur things device-flow {rule,target,monitor} <接口末段>`。18 个接口均支持 `--json` 和 `--body-file <file|->`；`-` 从 stdin 读完整 JSON，使用时不能再混用业务字段 flag。专用命令可用 `--rule-id`、`--target-id`、`--expected-revision`、`--page`、`--size`、`--name`、`--description`、`--keyword`、`--type`、`--enabled`、`--project-id`、`--area-id`、`--timeout-ms`、`--from`、`--to`、`--action-id`、`--status`、`--failure-code`，只传当前接口支持的选项。布尔筛选写 `--enabled=true`。分页默认 page=1、size=20，上限 200；时间为 Unix 毫秒。

| 命令 | 接口末段 |
|---|---|
| `rule create`、`rule get-one`、`rule get-list`、`rule update` | `rule/create`、`rule/get-one`、`rule/get-list`、`rule/update` |
| `rule start`、`rule stop`、`rule delete` | `rule/start`、`rule/stop`、`rule/delete` |
| `rule debug-run`、`rule get-debug-history` | `rule/debug-run`、`rule/get-debug-history` |
| `target create`、`target get-one`、`target get-list`、`target get-references` | `target/create`、`target/get-one`、`target/get-list`、`target/get-references` |
| `target test`、`target update`、`target delete` | `target/test`、`target/update`、`target/delete` |
| `monitor summary`、`monitor get-runs` | `monitor/summary`、`monitor/get-runs` |

完整嵌套请求用 `--body-file`。这些路径是 `/api/v1/things/device-flow/` 后的末段；通用 `ur api` 不带 `--json`。

## 来源、范围和条件

每条规则只选一种 kind。范围字段不属于所选来源时会被拒绝；`filter` 必填，空 `rules` 表示范围内全部消息。

| kind | 必填字段 | 约束 |
|---|---|---|
| `property` | `productID`、`deviceNames` | `deviceNames: []` 表示产品范围全部设备；属性路径取决于物模型，标准路径如 `params.temperature` |
| `event` | `productID`、`deviceNames` | 可用 `identifier` 精确限定事件；不要再用 `$.identifier` 作条件 |
| `status` | `productID`、`deviceNames` | `status` 是数值字段 |
| `alarm` | `projectID`、`alarmRuleIDs` | `projectID` 必填；`alarmRuleIDs: []` 表示项目内全部告警规则 |
| `avEvent` | `eventSource`、`channelIDs` | `eventSource` 为 `all`/`device`/`vision`；`device` 必须有 `avDeviceID`，`all` 还需 `projectID`。`vision` 必须有 `projectID`，并且 `taskID` 与 `avDeviceID` 二选一。空 `channelIDs` 表示全部通道 |

`areaIDs` 只能与 `projectID` 一起传，且必须是非空、不重复的数字字符串 ID 数组。其余设备/告警/通道 ID 数组不得重复。过滤器最多 20 条，`logic` 为 `and`/`or`；路径必须以 `$.` 开头且存在于当前来源字段白名单。操作符为 `exists`、`eq`、`ne`、`gt`、`gte`、`lt`、`lte`、`contains`、`prefix`、`suffix`。数值比较只用于 number；字符串操作只用于 string。缺失或 null 对所有操作符都不命中，包含 `ne`。

### 冷库属性：温度大于 8

先用 `ur check --json` 确认登录企业和物联网应用，再核对当前账号的规则管理、调试及接收方执行权限。已有同名规则时先查看详情，避免重复创建。确认需要新建后执行以下创建命令。

```bash
ur things device-flow rule get-list --keyword '冷库温度' --json
ur things device-flow target get-list --type http --enabled=true --json
ur things device-flow rule create --name '冷库温度转发' --json
```

假设新规则 ID 为 `601`、HTTP 接收方 ID 为 `501`，接收方详情显示 `destinationRevision` 为 `1`。执行前将示例编号、修订号、产品和设备标识换成实际值。`source` 与 `actions` 提交后各自整体替换，编辑已有行为要保留 `actionID`。设备须属于示例项目，调试消息不能自行指定设备的项目归属。

```bash
cat <<'JSON' | ur things device-flow rule update --body-file - --json
{
  "ruleID":"601",
  "expectedRevision":"1",
  "source":{
    "kind":"property",
    "productID":"P-1001",
    "projectID":"12",
    "deviceNames":["COLD-A03"],
    "filter":{"logic":"and","rules":[
      {"path":"$.params.temperature","op":"gt","value":8}
    ]}
  },
  "actions":[{
    "name":"冷库温度转发",
    "targetID":"501",
    "destinationRevision":"1",
    "config":{
      "method":"POST",
      "path":"/cold/reports",
      "bodyMode":"template",
      "bodyTemplate":{
        "sn":"${device.deviceName}",
        "time":"${timestamp}",
        "temp":"${params.temperature}"
      }
    }
  }]
}
JSON
```

模板变量必须用 `${path}`，路径不带 `$.`；完整占位符保留原值类型，`temperature` 仍是 JSON number。模板必须是 JSON 对象，至少有一个当前来源可用的变量。更新响应是规则详情，读取其新 `revision`（例如 `2`）再调试；不能继续使用旧 revision。

```bash
cat <<'JSON' | ur things device-flow rule debug-run --body-file - --json
{
  "ruleID":"601",
  "expectedRevision":"2",
  "sampleMessage":{
    "device":{"productID":"P-1001","deviceName":"COLD-A03"},
    "timestamp":"1796221928000",
    "receivedTime":"1796221928100",
    "origin":"device",
    "params":{"temperature":9.4,"humidity":62},
    "quality":{"temperature":"GOOD","humidity":"GOOD"}
  },
  "timeoutMs":3000
}
JSON
```

调试响应含 `dryRun:true`、`ruleID`、`revision`、`filterMatched`、`filterReason`、`durationMs`、`behaviors`。命中时 HTTP 预览应含 `method`、`path`、`bodyPreview`，其中正文类似 `{"sn":"COLD-A03","time":"1796221928000","temp":9.4}`。这是离线预览，不发送请求，也不增加运行统计。若没有 `params.temperature`，不会命中。

## 目标与凭证

创建目标返回 `targetID`、`revision`、`destinationRevision`、`credentialState`；详情不返回凭证。创建后 type 不可变。HTTP config 必须含 `baseURL`、1–60000 的 `timeoutMs`、`auth`；行为 config 必须含 POST/PUT/PATCH 的 `method` 和固定相对 `path`。MQTT config 必须含 `brokerURL`、`clientIDPrefix`、`auth`；行为必须含固定 `topic`、`qos:1`。数据库 config 必须含 `host`、`port`、`database`、`tlsMode`、`auth`；PostgreSQL 行为还必须含 `schema`。

认证模式：HTTP 可用 `none`、`basic`、`bearer`、`header`；MQTT 可用 `none` 或账号密码，数据库必须用 `password`（数据库必须认证）。`basic` 需 username 与 password；`bearer` 需 secret；`header` 需 headerName 与 secret；`password` 需 username 与 password。凭证仅在写请求中提交，详情不会回传。通过安全 stdin 输入，不把秘密写在 shell 参数、普通文件、历史记录或日志里。

```bash
python3 - <<'PY' | ur things device-flow target create --body-file - --json
import getpass, json
secret = getpass.getpass("Bearer token: ")
print(json.dumps({
  "name":"冷库 HTTP 接收端", "description":"示例目标", "type":"http",
  "enabled":True, "configVersion":"v1",
  "config":{"baseURL":"https://api.example.com","timeoutMs":3000,
             "auth":{"mode":"bearer","secret":secret}},
  "riskAck":{"plainTransport":False,"plainAuth":False}
}))
PY
```

这是配置示例，不要对真实外部目标执行连接测试。明文链路创建/更新须在 riskAck 中确认 `plainTransport:true`；使用明文认证时还要确认 `plainAuth:true`。HTTPS 的认证值仍不能放在 URL。数据库 TLS 模式使用 `verifyFull`。目标更新带 `expectedRevision`；若目的地身份变化且存在引用，先查 `target get-references`，保证所有引用规则已停用并同步，再传 `confirmAffectedRules:true`。返回新 `revision` 和 `destinationRevision` 后，规则 action 必须更新为新 destinationRevision。

## MQTT、数据库、告警与视觉片段

MQTT 行为使用固定主题和 QoS 1；`bodyMode` 省略时默认为 standard，也可设为 template。

```json
{"topic":"cold/temperature","qos":1,"bodyMode":"standard"}
```

数据库表必须预先创建。列名/表名/schema 为 ASCII 标识符、最多 63 字符且不能以数字开头；列映射不重复。`source` 用标准消息 `$.path`，只有 `dataType:"json"` 可以用 `$` 表示完整标准消息。`timestamp` 类型只接受 `$.timestamp`；TDengine 必须至少有此时间列。

```json
{"schema":"public","table":"cold_readings","columns":[
 {"name":"device_id","source":"$.device.deviceName","dataType":"string"},
 {"name":"reported_at","source":"$.timestamp","dataType":"timestamp"},
 {"name":"temp_c","source":"$.params.temperature","dataType":"float64"}
]}
```

告警来源要求项目 ID：

```json
{"kind":"alarm","projectID":"12","alarmRuleIDs":["41"],"filter":{"logic":"and","rules":[{"path":"$.change","op":"eq","value":"trigger"}]}}
```

视觉识别来源中 taskID 与 avDeviceID 二选一，字段大小写为 `avDeviceID`。截图变量 `${evidence}` 仅可用于纯 vision 来源的 HTTP/MQTT 模板，不可用于 all/device 来源或数据库；debug 只显示 `{ "imageIncluded": false, "reason": "dryRun" }` 占位。

```json
{"kind":"avEvent","eventSource":"vision","projectID":"12","taskID":"701","channelIDs":["801"],"filter":{"logic":"and","rules":[{"path":"$.confidence","op":"gte","value":0.9}]}}
```

标准视觉字段含 `source`、`eventID`、`timestamp`、`avDeviceID`、`channelID`、`eventType`、`confidence`、`projectID`、`taskID` 等；实际使用前以平台生成样例为准。`confidence` 是 0–1 的 number。

## 修订、启停与监控

规则 create 返回详情，初始停用，`revision` 为字符串。update 至少更新一个区块；source/actions 提交即整体替换，空 actions 会清空行为。规则 update 只允许停用且 syncState 为 synced。update 返回新详情和 revision；start/stop 返回 `ruleID`、`revision`、`enabled`、`syncState`、可选 `runEpoch`、`runtimeGrant`。start 需要企业运行授权。target update/delete 也需 expectedRevision；删除有引用的目标会失败。delete 规则要求停用且已同步。

```bash
ur things device-flow rule get-one --rule-id=601 --json
ur things device-flow target get-one --target-id=501 --json
ur things device-flow target get-references --target-id=501 --page=1 --size=20 --json
ur things device-flow target test --target-id=501 --expected-revision=1 --timeout-ms=3000 --json
```

`target test` 只检查连接，不发业务数据。debug 和 target test 的 timeoutMs 范围为 1–10000，只能缩短服务端预算。

监控查询 `from`、`to` 是十进制毫秒字符串，左闭右开且 `to > from`。summary 返回 received/matched/dropped/processingFailed、dropReasons、actions、分钟 buckets、queueDepth、queueHighWater 和 incomplete。runs 返回采样列表、total、sampled、truncated；run status 为 `success`、`partial`、`failed`、`dropped`、`pending`，行为投递状态为 `succeeded`、`failed`、`unknown`、`pending`。计数可能超过安全整数范围，按字符串读取；incomplete/sampled/truncated 都意味着样本不完整。

```bash
ur things device-flow monitor summary --rule-id=601 --from=1796221928000 --to=1796225528000 --json
ur things device-flow monitor get-runs --rule-id=601 --from=1796221928000 --to=1796225528000 --status=failed --page=1 --size=20 --json
```

## 启用后收不到数据时

1. 经授权启用前，重新查询规则，用最新 `revision` 执行 `ur things device-flow rule start --rule-id 601 --expected-revision 2 --json`。回读 `enabled` 和 `syncState`，等待 `synced`。停用用 `rule stop` 并重新读取修订号。停用期间的历史消息不会补发。
2. `received` 为零时先核实查询时间、产品、项目、区域和设备范围。监控不统计 dry-run。`received` 增加但 `matched` 不变时，用同一条消息检查 `filterReason`，多次上报不会拼接。
3. 已命中时查看行为的 `failureCode`，对照接收方启用状态、目的地修订号、认证和列类型。凭证变更使用安全输入，切换到匿名认证时按接口要求传 `clearCredentials:true`。
4. 调试预览只说明渲染结果。对照接收端日志或数据库记录核验实收。状态为 `unknown` 时先查接收端，避免重复写入。更多示例见[官网教程](https://doc.unitedrhino.com/use/device-flow/)。
