# Watcher 人际视频 P2P 与 TURN 中继回退

适用于实现、审查或排查设备 `humanCall` 人际音视频通话的 P2P 协商、ICE/TURN 与旧设备兼容。人际视频通话独立于小智 AI 语音；旧 UDP AV 与 WebRTC 中继路径必须继续可用。

## 能力与路由

- 设备在 `humanCall` 能力中可选声明：`routes: ["p2p", ...]`、`roles: ["offerer", "answerer"]`、`ice: true`、`iceModes: ["hostOnly", "stunOnly", "turnOnly"]`、`relayFallback: true`。
- 仅向明确声明 P2P 能力的设备发送新增可选字段；旧设备省略字段时仍按原平台中继邀请处理。
- 主叫创建请求可选 `route: "p2p"` / `"auto"` 与 `fallbackRequired`；被叫邀请携带 `role`、`route`、`iceMode`、`iceServers`、`mediaRevision`、`relayStatus`。
- 角色固定为：被叫接听后作为 **Offerer**，主叫作为 **Answerer**。平台把被叫的 `mediaOffer` 作为请求转发给主叫；主叫的 `mediaAnswer` 以被叫原 offer 的 `MsgToken` 作为响应返回给被叫。平台以 `requestAck(requestMethod=mediaOffer, result.state=forwarded)` 确认请求。
- 只有双方各自上报本地 ICE 与 DTLS 连通后，平台才接通呼叫组并下发 `sessionEstablished`。初始 `mediaRevision=1`；P2P 不可用时 `relayStatus` 不伪造可用。

## ICE / TURN 规则

- 平台可选下发 `hostOnly`、`stunOnly`、`turnOnly`。双方共同声明 `turnOnly` 且平台 TURN 配置合法时优先使用 TURN；配置缺失/非法或任一侧不支持时退回 `stunOnly`/`hostOnly`。
- 平台根据真实会话生成 TURN 用户名 `expires:session` 和 coturn 兼容 HMAC-SHA1 凭据，仅下发单个 `turn:host:port` UDP 服务器；凭据 TTL 为 60～3600 秒。
- 平台 TURN 配置位于 `Signaling.IPC.P2P` 下的 `TURNURLs`、`Realm`、`StaticAuthSecret`、`CredentialTTL`；密钥只写配置或环境文件，不进入日志和版本库。
- 当前已知限制：单 TURN 节点、仅 UDP、未提供 TURN over TLS/TCP；单次分配超时或网络失败时依赖既有自动回退平台中继，长通话周期刷新未实现。
- 自动中继兜底必须预留在创建期：`route: "auto"` 且 `fallbackRequired: true` 时创建期在 `selected`/邀请中返回 `relayStatus: "reserved"` 并保留会话级预留；预留缺失或失效时拒绝创建或结束原通话。

## P2P 媒体与运行期回退

- P2P SDP 必须匹配授权媒体轨：音频 Opus 双向一轨，视频 H264 双向一轨（兼容拆分 `sendonly`/`recvonly` 两条 m-line）；媒体角色固定为 `video-in`，拒绝额外媒体、数据通道、错误方向或编解码器。
- 双向视频使用双方各自本地摄像头和独立 `video-in` 接收轨；平台不把远端接收轨映射为本地摄像头。当前要求双方使用同名本地摄像头（`front`）。
- 运行期 P2P 失败（`mediaState failed`）时，平台向绑定连接下发 `mediaUpdated stage=stop`（`previousRoute=p2p`、`route=relay`、媒体代次 1→2、15 秒固定窗口），双端各自上报旧 P2P 停流后再下发 `stage=negotiate`，按代次 2 重新协商平台中继，双端连通后下发 `sessionEstablished(mediaRevision=2)`。
- 旧 UDP AV 固件与只声明 WebRTC 的新固件使用独立传输，不做跨传输混拨或媒体桥接；旧中继能力设备继续接收无扩展字段的旧邀请并走原中继。

## 验证要点

- 覆盖呼叫创建、拒接、取消，确认接听前无媒体协商；双方 host/host、STUN、TURN relay 候选与双向 Opus/H264 媒体。
- 覆盖创建期不支持 P2P、无共同 ICE 或旧 WebRTC 被叫时的显式中继选择，以及要求回退但未预留中继时拒绝创建。
- 覆盖运行期 `mediaState failed` 的停流确认、代次推进、中继重协商和释放恢复；不得把未预留平台中继当作可用的备用。
- 真机/宿主验证需区分：真实 ICE/DTLS 与双向包证明、固件真机双向画面/声音证明、旧固件中继回归不是同一层次；触屏/串口注入只能用 `sig_call failp2p` 等调试入口触发模拟失败。
- SDP/ICE 凭据与临时配对信息不得写入普通日志。
