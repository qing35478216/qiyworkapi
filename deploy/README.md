# 服务器部署（systemd）

适用：Linux 服务器，站点与本网关同机（`127.0.0.1` 调用）。Docker 部署见仓库根 `docker-compose.yml`。

## 1. 放置文件

```bash
sudo useradd -r -s /usr/sbin/nologin qiyworkapi
sudo mkdir -p /opt/qiyworkapi/{auths,data,logs}
sudo cp qiyworkapi-linux-amd64 /opt/qiyworkapi/qiyworkapi   # arm64 换对应文件
sudo cp deploy/config.server.example.json /opt/qiyworkapi/config.json
sudo cp deploy/qiyworkapi.service /etc/systemd/system/
sudo chown -R qiyworkapi:qiyworkapi /opt/qiyworkapi
sudo chmod 600 /opt/qiyworkapi/config.json
```

## 2. 改配置（至少四处）

| 字段 | 说明 |
|---|---|
| `api_key` | 主密钥（面板/运维用）。站点不要用它 |
| `api_keys[].key` | 每个站点一把，`name` 写站点标识，`max_in_flight` 限该站点并发 |
| `panel.api_key` | 面板独立密钥；站点 key 打不开面板 |
| `upstream.host_platform` | `darwin` 或 `windows`，必须与账号签发平台一致；不要留 `auto`（Linux 宿主会产生官方分发包不存在的指纹） |

`deploy.mode: "server"` 会在启动时强制关闭 `activity / travel / blackcat / growth`，并打一行日志确认；模板里已显式写 `false`，是为了让配置文件自解释。

其他建议：`logging.request_client_info` 保持 `false`（本机调用全是同一个 IP）；`passthrough_ip` 保持 `false`。

## 3. 启动

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now qiyworkapi
journalctl -u qiyworkapi -f
curl -s -H "Authorization: Bearer <panel-key>" http://127.0.0.1:7863/panel/api/overview >/dev/null && echo panel-ok
```

## 4. 验证隔离

```bash
# 站点 key 能调 /v1
curl -s -o /dev/null -w '%{http_code}\n' -H "Authorization: Bearer <site-a-key>" http://127.0.0.1:7863/v1/models
# 站点 key 打不开面板（应 401）
curl -s -o /dev/null -w '%{http_code}\n' -H "Authorization: Bearer <site-a-key>" http://127.0.0.1:7863/panel/api/overview
# 错 key（应 401）
curl -s -o /dev/null -w '%{http_code}\n' -H "Authorization: Bearer wrong" http://127.0.0.1:7863/v1/models
```

## 5. 升级

```bash
sudo systemctl stop qiyworkapi
sudo cp qiyworkapi-linux-amd64 /opt/qiyworkapi/qiyworkapi
sudo systemctl start qiyworkapi
```

## 已知限制

- 单实例：会话粘性在进程内存，多实例会各自分配；`data/` 也是本地文件，不能共享写。要横向扩展必须接 Redis（`upstash`）并拆存储。
- 并发上限 ≈ 账号数 × `pool.max_in_flight`；站点侧仍应设自己的超时（网关首字节 60s、`MaxRotate=3`，最坏约 3 分钟）。
- 多用户共享账号池的上游风控风险无法靠代码消除，部署前自行评估。
