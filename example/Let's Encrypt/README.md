# Let's Encrypt 证书管理服务

自动化申请、托管、部署和续期 Let's Encrypt 免费 SSL/TLS 证书的服务。

## 功能特性

- **自动签发**：通过 ACME DNS-01 挑战申请证书，支持通配符（`*.example.com`）
- **多 DNS 服务商**：工厂模式设计，当前支持阿里云 Alidns，预留 dnspod/cloudflare 扩展
- **安全托管**：证书与私钥上传到阿里云数字证书管理服务（CAS），私钥由阿里云加密存储
- **多目标部署**：
  - 阿里云 CDN（`SetCdnDomainSSLCertificate`）
  - 阿里云 SLB（`SetServerCertificate` + 监听器绑定）
  - ECS 上的 Nginx（云助手下载 Go agent → agent 通过 RAM 角色从 CAS 直读证书并部署）
  - OSS Bucket 静态网站（PutCname + CAS CertId，支持泛域名 `*.example.com` 绑定）
- **自动续期**：ARI（ACME Renewal Information）优先，降级按有效期 1/3 动态计算，应对证书生命周期缩短
- **管理界面**：Vue3 单文件 SPA，提供概览、申请、证书管理、操作日志
- **SQLite 持久化**：证书元数据、部署目标、操作日志

## 架构

```
签发(lego + DNS-01) → 托管(CAS) → 部署(CDN/SLB/Nginx API) → 定时续期(ARI) → 删除旧证书
```

```
┌─────────────┐    ┌──────────────┐    ┌─────────────┐
│  Vue3 Web   │───▶│  HTTP API    │───▶│ CertService │
└─────────────┘    │   (gin)      │    │  (编排核心)  │
                   └──────────────┘    └──────┬──────┘
                                              │
              ┌───────────────┬───────────────┼───────────────┐
              ▼               ▼               ▼               ▼
        ┌──────────┐    ┌──────────┐    ┌──────────┐    ┌──────────┐
        │ ACME     │    │ CAS      │    │ Deploy   │    │ Scheduler│
        │ (lego)   │    │ (托管)    │    │ CDN/SLB/ │    │ (续期)    │
        │ alidns   │    │          │    │ Nginx    │    │          │
        └──────────┘    └──────────┘    └──────────┘    └──────────┘
```

## 快速开始

### 1. 准备阿里云 RAM 子账户

创建一个专用 RAM 用户，授予以下最小权限：

| 服务 | 权限（Action） |
|---|---|
| DNS | `alidns:AddDomainRecord`, `alidns:DeleteDomainRecord`, `alidns:DescribeDomainRecords` |
| CAS | `cas:UploadUserCertificate`, `cas:DeleteUserCertificate`, `cas:ListUserCertificateOrder`, `cas:GetUserCertificateDetail` |
| CDN | `cdn:SetCdnDomainSSLCertificate`, `cdn:DescribeDomainCertificateInfo` |
| SLB | `slb:SetServerCertificate`, `slb:SetLoadBalancerHTTPSListenerAttribute`, `slb:DescribeServerCertificates` |
| ECS | `ecs:RunCommand`, `ecs:InvokeCommand`, `ecs:DescribeInvocations`, `ecs:DescribeInvocationResults` |
| CAS 读取（ECS agent） | `cas:GetUserCertificateDetail`（由 ECS 实例 RAM 角色持有） |
| OSS CNAME 绑定 | `oss:PutCname`, `oss:ListCname`, `oss:GetCnameToken`（绑定证书时另需 `yundun-cert:DescribeSSLCertificatePrivateKey`、`yundun-cert:DescribeSSLCertificatePublicKeyDetail`、`yundun-cert:CreateSSLCertificate`） |

> **重要**：证书私钥不经过 OSS。ECS 上的 Go agent 通过实例 RAM 角色直接从 CAS 读取证书（含私钥），私钥只在 CAS 与 ECS 磁盘（权限 0600）中流转。agent 二进制本身非敏感，可放公共 OSS 供云助手下载。

### 2. 配置

```bash
cp config.example.yaml config.yaml
# 编辑 config.yaml，填入域名、DNS 配置、阿里云配置
```

敏感信息建议用环境变量注入：

```bash
export LETS_ALIYUN_AK_ID=your_ak_id
export LETS_ALIYUN_AK_SECRET=your_ak_secret
export LETS_DNS_ALIDNS_AK_ID=your_dns_ak_id
export LETS_DNS_ALIDNS_AK_SECRET=your_dns_ak_secret
export LETS_ACME_EMAIL=admin@example.com
```

### 3. 测试环境（staging）

默认使用 Let's Encrypt staging 环境（不限速）。配置 `acme.ca_dir: staging`。

```bash
go run ./cmd/server --config config.yaml
```

打开 http://localhost:8080 访问管理界面。

### 4. 生产环境

测试通过后切换生产环境：

```bash
export LETS_CA_DIR=production
```

> **注意**：Let's Encrypt 生产环境有速率限制（每周每注册域名约 50 张证书），请务必先在 staging 验证。

## API 接口

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/api/cert/apply` | 申请证书 |
| POST | `/api/cert/renew` | 手动续期 |
| GET | `/api/cert/list` | 证书列表 |
| GET | `/api/cert/:domain` | 证书详情 |
| DELETE | `/api/cert/:domain` | 删除证书 |
| GET | `/api/logs` | 操作日志 |
| GET | `/api/dns/providers` | 已配置 DNS 服务商 |
| GET | `/health` | 健康检查 |

### 申请示例

```bash
curl -X POST http://localhost:8080/api/cert/apply \
  -H "Content-Type: application/json" \
  -d '{
    "domain": "example.com",
    "wildcard": true,
    "dns_provider": "alidns",
    "deploy_targets": [
      {"type": "cdn", "resource_id": "cdn.example.com"},
      {"type": "nginx", "resource_id": "i-bp1xxx", "region_id": "cn-hangzhou", "nginx_path": "/etc/nginx/ssl/example.com"},
      {"type": "oss", "resource_id": "my-static-bucket", "extra": "{\"domain\":\"example.com\",\"wildcard\":true}"}
    ]
  }'
```

### OSS Bucket 部署说明

OSS 静态网站通过自定义域名启用 HTTPS，使用 `PutCname` 接口绑定证书：

- `resource_id`：Bucket 名称
- `extra.domain`：自定义域名；**泛域名传基础域**（如 `example.com`，不要写 `*.example.com`）
- `extra.wildcard`：设为 `true` 时 SDK 自动设置 `IsWildCard=true`，证书 CN/SAN 必须匹配 `*.example.com`
- `extra.previous_cert_id`：续期时传入旧证书 ID 实现平滑替换；不传时接口要求 `Force=true`（代码已自动处理）

一个证书可以同时部署到多个 Bucket——每个 Bucket 一个 `oss` 类型的 DeployTarget。

## Nginx 部署前置条件

1. **编译并上传 agent 二进制**（二进制非敏感，可放公共 OSS / 任意 HTTP 地址）：
   ```bash
   GOOS=linux GOARCH=amd64 go build -o cert-agent ./cmd/agent
   # 上传到 OSS 公共读 bucket，得到 agent_binary_url
   ```
2. 配置 `aliyun.ecs.agent_binary_url` 为 agent 下载地址
3. ECS 实例已安装并运行云助手（cloudAssistant）
4. ECS 实例已绑定 RAM 角色（默认名 `cert-manager-role`），角色授权 `cas:GetUserCertificateDetail`
5. ECS 实例已安装 `nginx`（agent 会执行 `nginx -t` 和 reload）
6. 部署目录可写（默认 `/etc/nginx/ssl/<domain>`）

**Nginx 部署工作流**：云助手下发脚本 → 从 `agent_binary_url` 下载 agent → agent 用 ECS RAM 角色从 CAS 读取证书（含私钥）→ `tls.X509KeyPair` 校验匹配 → 备份旧证书 → 原子替换（私钥 0600）→ `nginx -t` → reload，任一步失败自动回滚。

> **安全要点**：私钥不落 OSS、不进云助手命令参数。云助手只传入非敏感的 `cert-id`、`region`、路径等参数，agent 自行用实例角色换取凭证读取 CAS。

## 续期策略

1. 定时任务每 6 小时扫描所有 active 证书
2. 优先查询 ARI 获取 CA 建议的续期时间
3. CA 不支持 ARI 时，按 `NotAfter - 有效期×0.33` 计算
4. 续期流程：重新签发 → 上传 CAS（新 CertId）→ 重新部署到所有目标 → 全部成功后删除 CAS 旧证书
5. 部署失败时保留旧证书，保证服务不中断，并记录日志告警

## 目录结构

```
├── cmd/server/main.go          # 服务端入口
├── cmd/agent/main.go           # ECS agent 入口（从 CAS 读证书部署到 Nginx）
├── internal/
│   ├── acme/                   # lego 封装：签发/续期/ARI/账户管理
│   ├── api/                    # gin handlers + router
│   ├── cas/                    # 阿里云 CAS 托管（含 ECS RAM 角色客户端）
│   ├── certop/                 # 证书校验/部署/回滚（服务端与 agent 共享）
│   ├── config/                 # 配置加载
│   ├── deploy/                 # CDN/SLB/Nginx/OSS 部署器
│   ├── dns/                    # DNS 服务商工厂 + alidns
│   ├── model/                  # 数据模型
│   ├── scheduler/              # 定时续期
│   ├── service/                # 核心编排
│   └── storage/                # SQLite 持久化
├── web/index.html              # Vue3 管理界面
└── config.example.yaml         # 配置模板
```

## 技术栈

- Go 1.27.4
- [go-acme/lego v4](https://github.com/go-acme/lego) - ACME 客户端
- [阿里云 SDK](https://github.com/aliyun/alibaba-cloud-sdk-go) - CAS/CDN/SLB/ECS API
- 阿里云 ECS 云助手 - 远程下发 agent 部署命令
- Gin - HTTP 框架
- modernc.org/sqlite - 纯 Go SQLite 驱动
- Vue3 (CDN) - 管理界面
