# Cloudflare R2 静态更新源配置与历史版本补传指南

为彻底避免客户端匿名调用 `api.github.com` 触发共享出口 IP 限流（`HTTP 403 rate limit exceeded`），AsterLab 自动更新器优先读取托管在 Cloudflare R2 自定义域名上的纯静态清单：

- **主更新源**：`https://release.asterlab.party/prerelease.json` 与 `https://release.asterlab.party/stable.json`
- **版本包目录**：`https://release.asterlab.party/releases/<tag>/AsterLab-MyGo-*`
- **容灾回退**：主静态源不可达时自动回退至 GitHub Releases API。

---

## 一、Cloudflare R2 初始化（一次性，约 3 分钟）

1. 登录 Cloudflare Dashboard → **R2 Object Storage** → 创建 Bucket：`asterlab-release`。
2. 进入该 Bucket 的 **Settings → Custom Domains** → 绑定域名：`release.asterlab.party`（同账号 Cloudflare DNS 会自动签发 HTTPS 证书并开启边缘 CDN 缓存）。
3. 进入 **R2 → Manage R2 API Tokens → Create API token**：
   - 权限选择 **Object Read & Write**（仅授权给 `asterlab-release`）。
   - 记录生成的 `Access Key ID`、`Secret Access Key` 以及页面顶部的 S3 Endpoint（形如 `https://<account_id>.r2.cloudflarestorage.com`）。

---

## 二、在 GitHub 仓库配置 Secrets 与 Variables

在仓库 **Settings → Secrets and variables → Actions** 中添加以下 5 项后，每次打 `v*` tag 发版就会全自动把五端安装包 + 静态清单同步到 R2：

| 类型 | 名称 | 示例值 |
|---|---|---|
| Secret | `R2_ACCESS_KEY_ID` | R2 API Token 的 Access Key ID |
| Secret | `R2_SECRET_ACCESS_KEY` | R2 API Token 的 Secret Access Key |
| Variable | `R2_ENDPOINT` | `https://<account_id>.r2.cloudflarestorage.com` |
| Variable | `R2_BUCKET` | `asterlab-release` |
| Variable *(可选)* | `R2_PUBLIC_URL` | `https://release.asterlab.party`（默认即此值） |

---

## 三、手动将 `v0.1.14` 补传到 R2（立即可用）

配置好上面 R2 Bucket 与域名后，可在本机（需已安装 `gh` 与 AWS CLI v2 `aws`）运行一次下面脚本，把已发布的 `v0.1.14` 五端资产和 `prerelease.json` 镜像上 R2：

```bash
export AWS_ACCESS_KEY_ID="<你的 R2 Access Key ID>"
export AWS_SECRET_ACCESS_KEY="<你的 R2 Secret Access Key>"
export AWS_DEFAULT_REGION="auto"
export AWS_REQUEST_CHECKSUM_CALCULATION="when_required"
export AWS_RESPONSE_CHECKSUM_VALIDATION="when_required"
R2_ENDPOINT="https://<account_id>.r2.cloudflarestorage.com"
R2_BUCKET="asterlab-release"

rm -rf /tmp/r2-v0.1.14 && mkdir -p /tmp/r2-v0.1.14
gh release download v0.1.14 -R LLLin000/AsterLab -D /tmp/r2-v0.1.14

aws s3 cp /tmp/r2-v0.1.14/ "s3://${R2_BUCKET}/releases/v0.1.14/" \
  --recursive --endpoint-url "${R2_ENDPOINT}" \
  --cache-control "public, max-age=31536000, immutable"

aws s3 cp /tmp/r2-v0.1.14/release-manifest.json "s3://${R2_BUCKET}/prerelease.json" \
  --endpoint-url "${R2_ENDPOINT}" --content-type "application/json" \
  --cache-control "public, max-age=60, must-revalidate"
```
