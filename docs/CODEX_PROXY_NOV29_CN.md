# 2026-11-29 上游更新移植

本次审查覆盖北京时间 11 月 29 日的 20 个主线提交，包含 v3.59.0、v3.60.0、v3.60.1 和最后一次界面调整。源码范围见[当日差异](https://github.com/zyycn/codex-proxy-rs/compare/e6def7b634cf848a312593720dd6ef3ba7488e2e...0db3c6a215eeff2ade276d27ac34dc8e9f579719)。

| 上游更新 | CPA 对应行为 |
|---|---|
| 系统提示词前缀和正则改写 | 管理页「Payload 配置 → 系统提示词改写」支持命名、平台范围、排序、删除和预览。规则保存在 `requests.payload.prompt-rewrite`，初始为空。生成和输入计数复用最终请求处理。只处理首段系统指令，第一条匹配即停止。正则支持捕获组，空替换可删除前缀。已有 Payload 文本替换仍沿用原有目标与顺序。 |
| 账号图标、用量热点 | 凭证文件可设置 `platform_icon`，配置型上游密钥可设置 `platform-icon`。默认采用平台图标。用量维度按实际筛选出的请求汇总平台，账号展示可解析的品牌图标。未知平台显示名称。 |
| 请求记录 | 失败记录展示 HTTP 状态和已识别的结构化错误码，按界面语言显示原因。保留错误来源。未记录推理强度的表格单元格留空。历史记录仅展示已有证据。 |
| 配额预测、密钥配置和控件 | 额度时间线将账号、周/会话周期和日期导航放在同一区域。客户端配置示例使用 Linux/macOS 路径，复制按钮位于可滚动代码区外。登录字段间距、平台图标、热点列宽、排序箭头和展开输入框同步调整。CPA 的密钥账号组授权使用自己的规则，上游预算对齐弹窗没有对应的计费写入接口。 |
| 模型目录和写入量 | CPA 的模型列表和详情由同一协议判断分派，单独使用 x-api-key 不会切换为 Messages。保留既有 Claude CLI 客户端兼容。相同目录内容跳过重复发布，Codex/Devin 目录跳过重复解析和复制。上游 PostgreSQL 0051/0052 的统计、制品和计费表不属于 CPA 的存储结构。 |
| UI 依赖、验收和版本提交 | CPA 使用 React、自有组件和 Bun 锁文件。弹窗滚动锁已有引用计数，登录表单已有键盘操作和错误提示。上游版本标签和渠道提交仅作为来源记录，CPA 的前后端各自发布。 |

示例规则将系统指令开头的 `Environment: dev` 替换为 `Environment: staging`。平台填写执行器名称。省略平台列表时适用于全部平台。

```yaml
requests:
  payload:
    prompt-rewrite:
      - name: 测试环境
        providers: [codex]
        mode: regex
        pattern: 'Environment: (dev|test)'
        replacement: 'Environment: staging'
```
