# 属性计算规则与绑定操作参考

属性计算用于把标准设备报文中的数值按公式加工为**只读属性**，例如单位换算、倍率、差值、上次有效值比较、三元条件保护和链式派生属性。它与协议脚本是两个独立功能：协议脚本负责原始报文解析和复杂逻辑，属性计算负责数值公式，两者绑定后按优先级统一编排。

## 适用边界

- 只处理平台标准 `report` / `packReport` 属性上报；原始二进制或自定义 JSON 先用协议脚本转换为标准报文。
- 目标属性必须在产品（或设备级合并）物模型中存在，且为 `int` / `float`、`mode="r"`（只读）、`isUseShadow=false`（关闭设备影子）。
- 已建模输入须为数值属性；未建模变量可以直接写在表达式右侧，只从同一设备、同一时间组的本次 `params` 或前置协议脚本结果取值，不读历史，也不保存为属性。
- 计算结果进入标准属性链路（最新值、历史、推送、Hook、告警、场景联动）；计算目标保持只读，控制/查询下发会被拒绝，设备直接上报的目标字段会被忽略。
- 规则和绑定接口要求管理员权限（`authType: admin`），均走 `/api/v1/things/calc/rule...` 下的 POST 接口；暂无专用 Layer 2 CLI，使用 `ur api` 调用。

## 接口清单

规则接口（`/api/v1/things/calc/rule`）：

- `create`、`update`、`delete`、`get-list`、`get-one`
- `check`：按参考产品（可选设备）物模型检查公式
- `debug`：用标准 `report` / `packReport` 报文试算

绑定接口（`/api/v1/things/calc/rule/device`）：

- `create`、`update`、`delete`、`get-list`、`get-one`

HTTP JSON 中 `id`、`ruleID`、`priority`、`status`、`triggerSrc` 等 int64 字段使用**字符串**传递；`CalcFormula.decimals` 使用数字（0～6）。

## 推荐操作步骤

### 1. 检查物模型目标属性

```bash
ur things schema get-list -p <productID> -j
```

确认目标属性已存在且符合数值、只读、关闭影子要求。如缺少目标属性，先用 `ur things schema create`（或 `ur model`）创建，不要把目标属性设为 `rw`。

### 2. 检查公式

`CalcRuleCheckReq`：`productID` 必填，`deviceName` 可选（设备级合并物模型），`formulas` 为 `[{target, expr, decimals}]`。

```bash
ur api /api/v1/things/calc/rule/check --body '{
  "productID": "<productID>",
  "formulas": [
    {"target": "Voltage", "expr": "InputVoltage / 10", "decimals": 2},
    {"target": "Current", "expr": "Power / Voltage", "decimals": 2}
  ]
}'
```

返回 `valid`、逐公式 `formulas[]`（`valid`、`errors`、`variables`）和汇总 `errors`。公式、参考产品或物模型变更后需要重新检查。

### 3. 调试公式（不写入设备）

`CalcRuleDebugReq` 的 `payload` 是**JSON 字符串**，内容为平台标准报文；`deviceName` 可选。

```bash
ur api /api/v1/things/calc/rule/debug --body '{
  "productID": "<productID>",
  "formulas": [
    {"target": "Voltage", "expr": "InputVoltage / 10", "decimals": 2},
    {"target": "Current", "expr": "Power / Voltage", "decimals": 2}
  ],
  "payload": "{\"method\":\"report\",\"params\":{\"InputVoltage\":220.5,\"Power\":1000}}"
}'
```

返回 `out`（输出报文 JSON 字符串）、`logs`（逐组结果或跳过原因）和 `errors`。调试使用当前提交的公式，不要求先建规则，也不会写设备或执行其他协议脚本/绑定；可用 `latest` 对象模拟上次有效值，例如 `params` 同级的 `"latest":{"InputVoltage":210.5}`。

### 4. 创建或更新规则

```bash
ur api /api/v1/things/calc/rule/create --body '{
  "name": "电压电流换算",
  "status": "1",
  "formulas": [
    {"target": "Voltage", "expr": "InputVoltage / 10", "decimals": 2},
    {"target": "Current", "expr": "Power / Voltage", "decimals": 2}
  ]
}'
```

- 创建成功后返回规则 ID（字符串）。`status` 为 `"1"` 启用、`"2"` 停用；不传默认启用。
- 更新使用 `/api/v1/things/calc/rule/update`，`id` 必填。只改名称/描述/状态时可传 `"formulas": []`，服务端保留旧公式（含小数位）；要改公式需传完整 `formulas` 数组。
- 修改已生效规则会按产品物模型重新校验全部启用绑定，不合法会拒绝。

### 5. 创建绑定

绑定字段：`triggerSrc`（`"1"` 产品级、`"2"` 设备级）、`productID`、`ruleID`、`priority`（字符串，越小越先执行）、`status`（`"1"` 启用、`"2"` 停用）。

产品级（作用于该产品全部设备，含网关子设备）：

```bash
ur api /api/v1/things/calc/rule/device/create --body '{
  "triggerSrc": "1",
  "productID": "<productID>",
  "ruleID": "<ruleID>",
  "priority": "10",
  "status": "1"
}'
```

设备级（只作用于指定设备，增加 `deviceName`）：

```bash
ur api /api/v1/things/calc/rule/device/create --body '{
  "triggerSrc": "2",
  "productID": "<productID>",
  "deviceName": "<deviceName>",
  "ruleID": "<ruleID>",
  "priority": "20",
  "status": "1"
}'
```

更新绑定使用 `/device/update`，`id` 必填；未传的 `productID`/`ruleID`/`priority`/`status` 保留原值。将设备级绑定切回产品级时显式传 `"triggerSrc":"1"` 且 `"deviceName":""`。查询使用 `/device/get-list`（可按 `ruleID`、`productID`、`deviceName`、`triggerSrc`、`status` 过滤，`withRule=true` 带出规则）。

每条绑定都会执行；同一规则同时有产品级和设备级绑定会重复计算，通常无需重复绑定。修改优先级时编辑原绑定。

## 公式语法与限制

支持：

- 算术 `+`、`-`、`*`、`/`、括号、一元正负号
- 比较 `>`、`>=`、`<`、`<=`、`==`、`!=`
- 逻辑 `&&`、`||`、`!`
- 三元 `条件 ? 值1 : 值2`（条件必须布尔，两个分支及最终结果必须数值）
- 函数：`abs`、`min`、`max`、`round(x[,digits])`、`floor`、`ceil`、`sqrt`、`pow`
- 上次有效值：`latest(属性标识符)`（别名 `lastest(...)`），只接受已建模数值属性标识符

不支持单独 `=`、布尔字面量、`and/or/not`、`if/else`、`??`、任意自定义函数、注释、数组/对象、字符串字面量等。

限制：每条规则 1～50 条公式；表达式最多 512 字节（UTF-8）；每条公式最多 10 个不同变量；`decimals` 0～6；依赖深度最多 8 层；同规则目标不重复。保存时检查语法和规则内循环依赖，绑定/检查时按物模型校验目标和输入；产品级与设备级绑定会按设备合并检查循环依赖。

常见保护写法：

```text
InputVoltage / 10 + aaa
InputVoltage - latest(InputVoltage)
latest(TotalEnergy) > 0 && TotalEnergy >= latest(TotalEnergy) ? TotalEnergy - latest(TotalEnergy) : 0
latest(InputVoltage) != 0 ? InputVoltage / latest(InputVoltage) : 0
```

## 运行时语义

- `report`：整条 `params` 为一个时间组；`packReport`：顶层 `properties[]` 与 `subDevices[].properties[]` 分别为时间组，主设备和各子设备按各自 `productID`/`deviceName` 读取物模型和绑定。
- 已建模普通输入优先使用本组当前值；本组未提供时允许使用更早的有效值补齐。显式 `null`、非数值或质量 `BAD`/`UNCERTAIN` 不会回退旧值。同一公式同时写了 `x` 和 `latest(x)` 时 `x` 必须来自本组。
- `latest(x)` 只读取严格早于本组采样时间的最后一个 `GOOD` 有效值；首次无历史时跳过整条公式。报文中的 `latest` 只用于调试模拟。
- 任一必需输入缺失或非法时跳过该公式及依赖它的公式；除零、非有限值和越界同样跳过，并在日志/调试日志中给出原因。小数位按 `round` 舍入后按目标类型与物模型范围校验。
- `packReport` 的每个时间组独立求值、写回、入库和推送。

## 与协议脚本统一编排

- 优先用属性计算实现标准报文中的数值换算、倍率、差值和条件保护，不要再为简单公式维护 Go 协议脚本。
- 协议脚本与属性计算分别绑定；同一设备生效绑定按 `priority` 升序稳定执行，平级时**协议脚本先执行、属性计算后执行**。
- 原始报文可先由协议脚本转换为标准 `report`/`packReport`，后续属性计算读取脚本写入的同组字段；计算写回的值也能被后续协议脚本或后续计算读取。
- 查看当前产品/设备的统一执行顺序：产品详情“属性计算”页签展示产品级绑定和执行顺序；设备详情展示继承的产品级绑定与设备级绑定及统一执行顺序。规则详情展示该规则全部绑定。

## 能源预置差值规则

能耗服务启动时会幂等预置 5 条属性计算规则并绑定到预置表产品（产品级、优先级 `1`、启用、小数位 2）：

- `有功电能差值新增` → `TotalEnergy` → `TotalEnergyChange`
- `用水量差值新增` → `PostiveFlux` → `PostiveFluxChange`
- `用气量差值新增` → `TotalGas` → `TotalGasChange`
- `热量差值新增` → `TotalHeat` → `TotalHeatChange`
- `用煤量差值新增` → `TotalCoal` → `TotalCoalChange`

通用公式：`latest(total) > 0 && total >= latest(total) ? total - latest(total) : 0`。旧差值协议脚本及绑定保留；仅完全匹配旧默认种子的网关产品级旧绑定会被停用，人工修改过的保留并提示核对，避免两套同时启用重复计算。

## 验证与排障要点

- 规则/绑定写入后等待缓存刷新事件生效，再上报或模拟上报验证；用 `/device/get-list` 确认 `status` 和 `priority`。
- 计算目标控制/查询返回参数错误时，先检查目标是否属于启用绑定；读不到计算值先检查规则/绑定启用、设备/产品范围、输入缺失、历史基准与质量异常。
- 修改公式前先用 `/check` 或 `/debug` 验证；涉及能源差值时同时核对五类预置规则和旧脚本状态。
- 官网使用教程：`https://doc.unitedrhino.com/use/calc-rule/`
