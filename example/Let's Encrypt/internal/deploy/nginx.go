package deploy

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/aliyun/alibaba-cloud-sdk-go/sdk"
	"github.com/aliyun/alibaba-cloud-sdk-go/sdk/requests"

	"lets/internal/config"
	"lets/internal/model"
)

// NginxDeployer ECS 上的 Nginx 部署：云助手下载 agent → agent 用 RAM 角色从 CAS 读证书 → 部署
// 私钥不经过 OSS 中转，只在 CAS 与 ECS 内存/磁盘（0600）中流转。
type NginxDeployer struct {
	cfg       *config.Config
	ecsClient *sdk.Client
}

func NewNginxDeployer(cfg *config.Config) (*NginxDeployer, error) {
	ecsClient, err := sdk.NewClientWithAccessKey(cfg.Aliyun.Region, cfg.Aliyun.AccessKeyID, cfg.Aliyun.AccessKeySecret)
	if err != nil {
		return nil, fmt.Errorf("create ECS sdk client: %w", err)
	}
	return &NginxDeployer{cfg: cfg, ecsClient: ecsClient}, nil
}

func (d *NginxDeployer) Type() string { return model.DeployNginx }

func (d *NginxDeployer) Deploy(ctx context.Context, target *model.DeployTarget, cert *CertPayload) error {
	if d.cfg.Aliyun.ECS.AgentBinaryURL == "" {
		return fmt.Errorf("ECS agent_binary_url not configured")
	}
	if cert.CASCertID == "" {
		return fmt.Errorf("CAS cert ID required for nginx deploy (agent fetches from CAS)")
	}
	regionID := target.RegionID
	if regionID == "" {
		regionID = d.cfg.Aliyun.Region
	}
	nginxPath := target.NginxPath
	if nginxPath == "" {
		nginxPath = fmt.Sprintf("/etc/nginx/ssl/%s", cert.Domain)
	}

	// 通过云助手下发脚本：下载 agent → 执行 agent（agent 从 CAS 读证书并部署）
	script := d.buildDeployScript(cert.CASCertID, nginxPath, regionID)
	invID, err := d.runCommand(ctx, target.ResourceID, regionID, script)
	if err != nil {
		return err
	}
	return d.waitForInvocation(ctx, regionID, invID, target.ResourceID)
}

// buildDeployScript 生成 ECS 上执行的脚本：下载 agent 二进制并执行。
// agent 二进制本身非敏感，可放在公共 OSS/任意 HTTP 地址；证书私钥由 agent 通过 RAM 角色直接从 CAS 拉取。
func (d *NginxDeployer) buildDeployScript(certID, nginxPath, region string) string {
	agentURL := d.cfg.Aliyun.ECS.AgentBinaryURL
	roleName := d.cfg.Aliyun.ECS.RamRoleName
	nginxCmd := d.cfg.Aliyun.ECS.NginxCmd
	agentBin := "/tmp/cert-agent"

	return fmt.Sprintf(`#!/bin/bash
set -euo pipefail

AGENT_URL="%s"
AGENT_BIN="%s"
CERT_ID="%s"
REGION="%s"
ROLE="%s"
NGINX_PATH="%s"
NGINX_CMD="%s"

# 1. 下载 agent 二进制（非敏感，公共地址）
curl -fsSL "$AGENT_URL" -o "$AGENT_BIN.tmp" || { echo "ERROR: download agent failed"; exit 1; }
chmod +x "$AGENT_BIN.tmp"
mv "$AGENT_BIN.tmp" "$AGENT_BIN"

# 2. 执行 agent：用 ECS RAM 角色从 CAS 读证书并部署（含备份/回滚）
"$AGENT_BIN" \
  -cert-id "$CERT_ID" \
  -region "$REGION" \
  -role "$ROLE" \
  -nginx-path "$NGINX_PATH" \
  -nginx-cmd "$NGINX_CMD"

echo "SUCCESS: certificate %s deployed via agent"
`, agentURL, agentBin, certID, region, roleName, nginxPath, nginxCmd, certID)
}

func (d *NginxDeployer) runCommand(ctx context.Context, instanceID, regionID, script string) (string, error) {
	req := requests.NewCommonRequest()
	req.Method = "POST"
	req.Scheme = "HTTPS"
	req.Domain = "ecs.aliyuncs.com"
	req.Version = "2014-05-26"
	req.ApiName = "RunCommand"
	req.QueryParams["InstanceId.1"] = instanceID
	req.QueryParams["Type"] = "RunShellScript"
	req.QueryParams["CommandContent"] = base64.StdEncoding.EncodeToString([]byte(script))
	req.QueryParams["RegionId"] = regionID
	req.QueryParams["Timeout"] = "120"

	resp, err := d.ecsClient.ProcessCommonRequest(req)
	if err != nil {
		return "", fmt.Errorf("run ECS command: %w", err)
	}
	if !resp.IsSuccess() {
		return "", fmt.Errorf("run ECS command failed: HTTP %d - %s",
			resp.GetHttpStatus(), resp.GetHttpContentString())
	}
	var result struct {
		InvocationId string `json:"InvocationId"`
	}
	if err = jsonUnmarshalECS(resp.GetHttpContentBytes(), &result); err != nil {
		return "", err
	}
	return result.InvocationId, nil
}

func (d *NginxDeployer) waitForInvocation(ctx context.Context, regionID, invID, instanceID string) error {
	deadline := time.Now().Add(3 * time.Minute)
	for time.Now().Before(deadline) {
		req := requests.NewCommonRequest()
		req.Method = "POST"
		req.Scheme = "HTTPS"
		req.Domain = "ecs.aliyuncs.com"
		req.Version = "2014-05-26"
		req.ApiName = "DescribeInvocationResults"
		req.QueryParams["InvocationId"] = invID
		req.QueryParams["InstanceId"] = instanceID
		req.QueryParams["RegionId"] = regionID

		resp, err := d.ecsClient.ProcessCommonRequest(req)
		if err != nil {
			return fmt.Errorf("describe ECS invocation: %w", err)
		}
		if !resp.IsSuccess() {
			return fmt.Errorf("describe ECS invocation failed: HTTP %d", resp.GetHttpStatus())
		}
		var result struct {
			InvocationResults struct {
				InvocationResult []struct {
					Status   string `json:"Status"`
					Output   string `json:"Output"`
					ExitCode int    `json:"ExitCode"`
				} `json:"InvocationResult"`
			} `json:"InvocationResults"`
		}
		if err = jsonUnmarshalECS(resp.GetHttpContentBytes(), &result); err != nil {
			return err
		}
		results := result.InvocationResults.InvocationResult
		if len(results) > 0 {
			r := results[0]
			switch r.Status {
			case "Success":
				if r.ExitCode != 0 || strings.Contains(r.Output, "ERROR") {
					return fmt.Errorf("nginx deploy failed: exit=%d output=%s", r.ExitCode, r.Output)
				}
				return nil
			case "Failed", "Cancelled":
				return fmt.Errorf("nginx deploy invocation %s: %s output=%s", invID, r.Status, r.Output)
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(3 * time.Second):
		}
	}
	return fmt.Errorf("timeout waiting for ECS invocation %s", invID)
}
