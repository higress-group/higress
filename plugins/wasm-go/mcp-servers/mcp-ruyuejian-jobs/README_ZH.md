# 如约见招聘 · 招考 MCP Server（Ruyuejian Jobs & Exam Notices）

只读查询中国境内**仍在招**的职位，以及公务员 / 事业单位**招考公告**；每条结果都带回官方链接。

如约见（英文 Ruyuejian，官网 https://www.ruyuejian.com ）是 AI 求职与职场成长平台，本服务是它的只读数据入口：说出城市与岗位方向，或考试类型与省份，拿到的是真实记录，而不是一堆待翻页的链接。

- 岗位由企业官方招聘页直接采集，**非第三方岗位聚合**。
- 招考公告来自各级公务员主管部门、人社部门与用人单位官网，**非第三方聚合**；同一公告被多个官方站点转载时折叠为一条（`sourceCount` 为官方来源数）。
- 数据**按日刷新，不是实时**；每条记录同时给出官方发布时间与本站收录时间。
- **无需 API Key、无需注册**即可调用七个工具（与官方 npm 包、托管 `/api/mcp` 工具面一致）。

## 工具一览

| 工具 | 入参 | 返回内容 |
| --- | --- | --- |
| `search_jobs` | `job_title`、`location`、`company_name`、`recruitment_type`（`social` / `campus`）、`limit`（默认 20，最大 50）、`offset` | 按官方发布时间倒序的岗位：职位名、公司、城市、分类、经验/学历要求、**官方招聘页链接**、官方发布时间，以及如约见职位页与职位 `id` |
| `get_job_detail` | `id`（取自 `search_jobs` 的 UUID） | 官方页原文的职责与任职要求，以及同公司其他在招岗位、相似岗位 |
| `search_companies` | `job_title`、`location`、`recruitment_type` | 当前有在招岗位的企业，按在招职位数倒序：企业名、在招职位数、在招城市、如约见公司页 |
| `get_campus_timeline` | 无 | 当季校招总量（在招校招企业数 / 职位数 / 近 7 天新增）与各企业网申批次起止时间（含来源链接与置信度） |
| `search_exam_notices` | `exam_type`、`province`、`city`、`stage`（默认 `apply_open`）、`q`、`sort`（`deadline` / `latest` / `relevance`）、`limit`（默认 20，最大 50）、`offset` | 公务员 / 事业单位招考公告：标题、类型、地区、主办单位、招录人数、报名起止、准考证打印 / 笔试 / 面试时间、推算阶段、官方公布时的报名人数与竞争比、**官方公告链接**与报名入口，以及如约见公告页与公告 `id` |
| `get_exam_notice` | `id`（取自 `search_exam_notices` 的 UUID） | 公告正文（受来源转载策略限制）、时间线、官方附件、面试名单与汇总、相关公告、招考专题时间线、同一公告的其他官方来源、官方咨询电话 |
| `match_exam_positions` | `education`（学历）、`major`（专业）、`politicalStatus`（政治面貌）、`grassrootsYears`（基层工作年限）、`householdProvince`（户籍省）至少填一项；`scope`（`open` 默认 / `all`）、`limit`（默认 5，最大 10）、`offset`（默认 0，最大 100）、`positions_limit`（默认 20，最大 50） | 按公告分组的三态初筛（可报 / 不可报 / 需核对）与各维度原因、职位原文要求、公告官方链接与如约见公告页（`utm_source=mcp_higress`）；专业未解析时给候选 `majorSuggestions`，`truncated` 标记扫描触及上限 |

能力面刻意收窄，以保证结果可信：

- `job_title` 传短词而非整句；它同时匹配标题与描述，因此命中里可能包含仅在描述中提到该词的岗位。
- `company_name` 为子串匹配，「腾讯」也可能返回「腾讯音乐」。
- 实习岗位存放在 `campus` 下，没有独立的 `intern` 取值。
- 薪资与技能标签多数官方招聘页并不公开，因此**不提供薪资/学历筛选**，字段也常为空；字段为空不代表没有要求。
- 招考公告的 `stage` / `daysLeft` 是**本站按报名截止日推算**的辅助字段，不是官方字段；`timePrecision` 标记为 `date` 的时间只有日期有效，不要补具体时刻。
- 招录人数带来源标注：公告正文未写总数时，数字为官方职位表人数汇总（或模型抽取），渲染结果会以括号标明；转述时必须带上该说明，不得表述为公告原文引用的数字。
- 查询 `stage=apply_closed` 或 `exam_done` 的公告时须同时传 `sort=latest`；默认的截止日排序只覆盖未来 30 天内截止的公告，否则已截止公告会被过滤掉。
- `match_exam_positions` 是按职位表字面条件的初筛，不构成报考建议或官方资格判定：「可报」与「需核对」均须以官方公告原文和招录机关咨询电话为准，结果须展示免责声明；所填条件只用于本次计算、如约见不保存，至少填一项条件；专业名称未匹配到官方专业目录时会给出候选专业供用户确认，不会静默替换；`truncated=true` 时计数只是部分下限。
- 空结果表示「该条件下确实没有匹配记录」，不是接口故障。

## 反编造约束

每个工具的返回都以数据来源行开头、以明确指令结尾：只使用返回的记录、引用官方链接、原样引用日期，官方链接缺失时如实说明而不是编造。配额与错误场景返回机器可读状态（`JOBS_QUOTA_EXCEEDED` / `JOBS_CHANNEL_QUOTA_EXCEEDED` / `JOBS_ACCESS_DENIED` / `EMPTY_CRITERIA` / `OFFSET_LIMIT` / `NOT_FOUND`），并附带「请如实转述失败原因、不要改用其他来源」的提示，避免模型用记忆内容补位。已下架的招考公告只保留标题与来源壳页，工具会要求模型不得描述其原有内容。

## 调用额度

无需 API Key。`mcp-server.yaml` 中的两个 `config` 字段是如约见为 Hub 渠道签发的渠道标识，用于把这条渠道单独计量（默认 120 次/分钟、每日 10000 请求 / 100000 行），而不是与其他调用方挤同一个匿名桶。**保持默认即可，用户不需要注册、也不需要粘贴任何密钥。**

若渠道标识留空，工具同样可用，只是回落按来源 IP 计量的匿名档（每日 1000 请求 / 6000 结果行、每分钟 60 请求），高峰日可能出现 `JOBS_QUOTA_EXCEEDED`。招考公告使用独立额度，浏览公告不会挤占岗位搜索额度（错误码沿用同一套）。用户可以免费注册 https://www.ruyuejian.com/mcp 获得更高额度，或直接使用官方服务端点：

```json
{
  "mcpServers": {
    "ruyuejian-jobs": {
      "url": "https://www.ruyuejian.com/api/mcp"
    }
  }
}
```

直连端点按**每个调用者自己的 IP** 计量额度，并返回完整的数据契约（`contractVersion` / `status` / `meta` / `agentInstructions`）。另有本地形态：`npx ruyuejian-jobs-mcp`。

## 在 mcp.higress.ai 获取接入地址

1. 打开 https://mcp.higress.ai ，找到 **ruyuejian-jobs**。
2. 复制平台生成的接入地址，形如 `http://mcp.higress.ai/ruyuejian-jobs/{generated-key}`。
3. 填入自己的 MCP 客户端配置：

```json
{
  "mcpServers": {
    "ruyuejian-jobs": {
      "url": "http://mcp.higress.ai/ruyuejian-jobs/{generated-key}"
    }
  }
}
```

## 提问示例

- 「上海现在有哪些风控/安全方向的在招岗位？」
- 「国内哪些公司在招算法岗？各家在招多少个？」
- 「字节 2027 届秋招网申什么时候截止？」
- 「把这个岗位的官方投递链接给我。」
- 「广东现在有哪些公务员考试正在报名？」
- 「这条事业单位公告的官方原文和报名截止时间是什么？」
- 「我是本科计算机科学与技术，广东户籍，能报哪些正在报名的招考岗位？」

## 参考

- 产品介绍页：https://www.ruyuejian.com/mcp
- 底层接口的 OpenAPI 文档：[`api.json`](./api.json)
- MCP 配置：[`mcp-server.yaml`](./mcp-server.yaml)
- 源码仓库：https://github.com/aaron20032/ruyuejian-jobs-mcp
- npm 包：https://www.npmjs.com/package/ruyuejian-jobs-mcp

品牌消歧：如约见（Ruyuejian，域名 `ruyuejian.com`）与「如约出行」「同城约见」等同类读音产品无关。
