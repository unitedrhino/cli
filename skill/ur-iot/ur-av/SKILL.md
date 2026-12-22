---
name: ur-av
description: "联犀音视频（AV）与视觉识别：设备/通道接入、实时预览、云台与对讲喊话、云录像、GB28181 设备录像、H.264/H.265 播放转码、算法模型与分析任务及权限边界。"
metadata:
  hermes:
    tags: [av, camera, video, vision, gb28181, recording, algorithm]
---

# ur-av — 音视频与视觉识别

音视频（AV）由 `things` 域 `avsvr` 承载，前端入口在 IoT 控制台「音视频」；IoT 控制台音视频菜单下的“算法管理”和企业的“分析任务/识别结果”使用 AV/视觉接口。摄像头接入大屏展示见 [ur-view](../../ur-view/SKILL.md)。

## 接口与权限约束

- 统一基址为 `POST /api/v1/av`，要求联犀用户令牌与 `app-id: 200`；当前没有完整的专用 Layer 2 CLI，使用 `ur --app iot api /api/v1/av/... --body '<JSON>'`（或 `--body-file`）。所有接口均为 POST。
- 设备账号密码、GB28181 认证信息、访问令牌、SDP/ICE 凭据只通过受限文件、环境变量或 stdin 提供；不要写入聊天、命令参数、日志、截图或技能文件。`ur api` 大体积请求可用 `--body-file`。
- 平台权限与企业项目权限分开：模型与运行节点由平台管理员维护；项目摄像头、分析任务、识别结果与项目权限绑定。切换企业后重新核对菜单和项目范围，不沿用原身份的项目或事件参数。

## 设备、通道与接入

- 协议：GB28181、ONVIF、RTSP/RTMP。通用接口：
  - 设备：`/api/v1/av/device/info/get-list`、`create`
  - 通道：`/api/v1/av/device/channel/get-list`、`create`
  - 媒体节点：`/api/v1/av/media/server/get-list`
  - IoT 设备与通道绑定：`/api/v1/av/device/iot-bind/get-one`、`save`（保存会替换旧绑定，先核对）
- ONVIF 先 `/onvif/discover`（局域网发现），再 `/onvif/probe` 获取设备信息和可用 Profile，用户显式选择 Profile 后调用 `/onvif/import`；服务端会重新探测，不接受前端自报的 StreamURI 或元数据。跨网段组播失败不代表手动探测失败。
- GB28181 通道在线状态以目录上报为准，不能因父录像机在线就认定全部下级通道在线；离线录像机不沿用残留的通道在线快照。重复通道/设备身份先查找已有记录，不靠换名称绕过冲突。
- 通道来源 URL、账号密码和设备归属以现场为准；修改配置前备份当前值，不把示例 IP、密码或项目 ID 写入技能和公开文档。

## 实时预览、云台与对讲

- 实时播放：`POST /api/v1/av/play/live/start`（如 `channelID` + `protocol: "ws_flv"`），响应返回 `app`、`stream`、`sessionID` 和多协议地址 `items[]`（WS-FLV/HTTP-FLV/HLS/RTMP/RTSP/WebRTC）。核对实际播放帧与音轨后才算成功；HTTP 200 或地址返回不等于出画面。
- 同一会话切换协议优先用 `/play/resolve`，不要为切换协议反复建立新的设备会话；停止使用同一 `channelID`、`streamID`、`sessionID` 调用 `stop`，避免误停其他观看者。浏览器缓冲追赶、低延迟首帧等页面策略由前端播放器处理。
- 云台：`/ptz/control`（GB28181 与 ONVIF 通用；`action` 含 continuous/stop/preset 等），ONVIF 预置位使用 `/onvif/preset/{list,add,goto,delete}`，`presetID` 取摄像机返回的实际 Token；操作前确认通道支持的能力与当前视角。
- 对讲/喊话：先 `/talk/capability` 查询 `talkSupported`（双向对讲）、`broadcastSupported`（单向喊话/广播）和发送/接收能力；使用 `/talk/start`（`mode`: `talk` 默认或 `broadcast`，浏览器对讲携带音频 `offerSDP`）、`/talk/keepalive`、`/talk/stop`。浏览器精确停止需传同一会话 `sessionID`；旧国标调用可省略。级联平台的 `allowTalk`/`allowBroadcast` 默认关闭，需平台和共享通道同时授权。
- H.264/H.265 及转码：H.265 只有在目标浏览器支持或媒体服务转码可用时才可播放；根据源流核对是否有音轨，源无音频不得声称有声音。核对编码族、分辨率、帧率与硬件/软件转码路径，区分接口成功、媒体首帧与真实浏览器解码呈现。

## 录像与回放

### 云录像与录像文件

- 录像列表 `/api/v1/av/record/get-list`；云录像回放 `/api/v1/av/record/play/start`（`recordID`、可选 `offset`、`scale`、浏览器能力 `clientMp4H264` / `clientMp4Hevc`），返回播放地址与 `playbackID`；停止按响应中的 `playbackID` 调用 `/playback/stop`，不要只按通道停止而误伤其他会话。
- 录像倍速支持 `0.25/0.5/1/2/4`；浏览器直放需真实声明 MP4+MSE 与对应编码能力，未声明时走原回放路径。视频、音频、字幕/无音轨情况分别核对，不能由接口定义推定目标浏览器可播放。
- 平台侧手动录像、录像模式与录像计划不会开启设备本地录像；停止预览不会自动停止独立的录制任务。任务显示完成仍需核对实际文件存在、时间范围与可播放性。

### GB28181 设备端录像

- 录像位置为设备端（NVR/摄像机）时使用 `/api/v1/av/record/nvr/query` 检索片段；时间字段按接口约定为秒级 UNIX 时间（信令侧按国标 UTC ISO8601），主机与设备时区分别核对。
- 回放：`/playback/start` → 返回 `app/stream/items/playbackID`；`/playback/control` 支持 `pause`/`resume`/`seek`（秒偏移）/`scale`；`/playback/stop` 按 `playbackID` 精确停止。多会话时不可使用旧“仅通道”语义推断唯一回放。
- 下载：`/playback/download/start`（`speed` 默认 4 倍）→ `/playback/download/progress`（`startTime/endTime` 必须与启动一致）；`progress=1` 且 `finished=true` 才算完成，若 `savedRangeUnconfirmed=true` 表示已有文件但无法证明覆盖全部请求范围，不得报告完成或交给用户当完整录像。完整性以真实落盘文件校验为准，短于请求区间或空文件标失败。
- 共享缓存下载：网页从片头缓存放映时沿用当前播放器，下载认领当前缓存并保持源速；停止观看只释放观看会话，不终止已认领下载。不同时间段或不具备片头缓存时明确拒绝复用，不重新发送第二次 INVITE。

## 视觉识别与算法能力

- 入口：平台管理员在「算法管理」维护模型；企业用户在「分析任务 / 识别结果」按项目使用。治理目录、业务绑定、运行记录与治理审核入口已从视觉页面移除，后端治理接口与历史数据保留，不影响其他能力中心页面。
- 模型管理：支持按名称/编码、类型和格式筛选，查看模型详情/版本/执行契约/制品；上传模型（ONNX 可解析元数据，缺失项人工补全；其他格式按契约校验），手动登记 ZIP/ONNX/RKNN 制品，执行启用/停用/软删除。不得伪称格式转换或运行验证已通过。
- 运行节点：可查看推理能力、资源使用和最近心跳（页面可按 30 秒刷新）；控制面添加节点并复制一次性派生密钥，平台不保存明文；已有 `NodeSecrets` 管理的节点不返回明文。节点不在线或未部署独立 Worker 时，不要仅凭任务记录宣称推理可用。
- 项目视觉 API（基址 `/api/v1/av`）：
  - 可选模型：`POST /api/v1/av/vision/model/get-list`
  - 任务：`POST /api/v1/av/vision/task/create`、`task-group/create`、`task-group/create-selected`、`task/start`、`task/stop`、`task/get-list`、`task/get-one`、`task/update`、`task/delete`、`task/copy`、`task/logs`、`task/metrics`
  - 视觉节点回传接口 `/api/v1/av/analysis/worker/*` 仅供节点使用，需节点短期身份令牌，不作为普通用户操作入口。
- 任务约束：创建任务先选择项目和摄像头（仅当前项目可见、已启用且已绑定 IoT 设备的项目摄像头；直连 RTSP/RTMP 使用“直连视频流”），默认创建为停止状态，「创建并启动」才启动；编辑保存不会启动或停止任务。摄像头或项目权限变化后重新核对，不假设直连任务会自动成为项目摄像头。
- 配置与证据：推理/抽帧/排序/空间区域/事件聚合/证据/通知分组配置；抽帧支持固定 FPS、采样间隔、采样倍率、关键帧（GOP）等；证据默认关闭但仍保存受控原始截图，开启后可选 `original_stream` 或 `frame_synthesis`、`pre_post` 或 `full_event`。证据截图仅保存在受控私有存储，不写入事件 JSON；截图/录像以外链短时鉴权读取，不暴露内嵌图片或长期地址。
- 通知：当前仅支持 Webhook 模板；按名称选择模板，不在任务里填写 URL、请求头或密钥。模板、变量、JPEG 证据、重试幂等与接收示例以视觉识别 Webhook 对接文档为准。
- 结果：识别结果默认正式记录，可切换“进行中与中断的观察”；观察记录不可复核，正式记录才可复核。分页仅影响当前页，待处理统计只统计当前页；切换项目/筛选/重置回到第一页。证据上传失败保留重试状态，不以空快照或历史旧截图冒充留存证据。

## 常见排障顺序

1. 设备/通道：核对接入协议、身份、在线状态、目录同步和通道启用；父网关在线不代表下级通道在线。
2. 实时播放：媒体节点健康 → 拉流/信令 → 转码/编码协商 → 浏览器实际帧与音轨 → 播放会话释放。
3. 录像：确认录制来源（云录像/设备端）、时间与时区、任务状态、真实文件/范围校验；下载未确认范围不能算完成。
4. 视觉识别：项目权限与项目摄像头绑定 → 模型/节点状态 → 任务配置与运行日志 → 正式事件/证据；独立 Worker 未启用时不伪造推理结果。
5. 对讲/喊话：能力接口 → 平台与级联通道授权 → 实际麦克风权限与可听声音；能打开按钮不代表设备出声。
