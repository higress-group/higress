# Higress


## 📋 本次发布概览

本次发布包含 **5** 项更新，涵盖了功能增强、Bug修复、性能优化等多个方面。

### 更新内容分布

- **新功能**: 2项
- **Bug修复**: 1项
- **重构优化**: 1项
- **文档更新**: 1项

---

## 📝 完整变更日志

### 🚀 新功能 (Features)

- **Related PR**: [#5467](https://github.com/higress-group/higress/pull/5467) \
  **Contributor**: @johnlanni \
  **Change Log**: 本次PR为v2.2.8元数据版本发布，更新VERSION文件、Helm Chart的appVersion字段及Chart.lock中higress-core依赖版本，同步higress-console依赖至2.2.8，并修复hmac-auth插件2.0.1引入的消费者身份断言顺序回归问题。 \
  **Feature Value**: 用户可平稳升级至v2.2.8，获得更稳定的网关身份断言能力，避免因插件执行顺序异常导致的认证失败；Helm部署体验更一致，版本信息全面同步，降低运维混淆风险。

- **Related PR**: [#5466](https://github.com/higress-group/higress/pull/5466) \
  **Contributor**: @higress-release-automation[bot] \
  **Change Log**: 该PR为插件快照2.2.8版本做发布准备，生成了包含WASM校验摘要、候选引用、网关版本、源提交哈希及完整插件快照的不可变JSON元数据文件，确保构建可复现与签名可追溯。 \
  **Feature Value**: 通过固化插件二进制哈希、版本信息与构建溯源数据，提升了插件发布的安全性与可审计性，使用户能验证下载插件的真实性与完整性，增强生产环境部署信任度。

### 🐛 Bug修复 (Bug Fixes)

- **Related PR**: [#5465](https://github.com/higress-group/higress/pull/5465) \
  **Contributor**: @johnlanni \
  **Change Log**: 修复 HMAC 认证中消费者身份断言丢失问题：调整 header 处理顺序，在 checkConsumer 中提前写入 X-Mse-Consumer 并移除后续冗余清理，确保网关断言的消费者身份在 form-body 等路径下完整保留。 \
  **Feature Value**: 保障 HMAC 认证流程中消费者身份标识的正确传递，避免因 header 被意外清除导致下游服务鉴权失败或路由错误，提升 API 网关认证链路的可靠性与兼容性。

### ♻️ 重构优化 (Refactoring)

- **Related PR**: [#5464](https://github.com/higress-group/higress/pull/5464) \
  **Contributor**: @johnlanni \
  **Change Log**: 移除了已废弃的cpp-hotfix发布路径，包括对应的工作流文件、CLI模式线程、工作流分发逻辑及临时合约流程，统一收敛至标准prepare→validate→promote→snapshot发布链，并通过snapshot history[]保留历史记录。 \
  **Feature Value**: 简化了C++插件发布流程，消除了维护两套发布逻辑的复杂性，提升构建可维护性与一致性；用户仍能获得稳定、经过验证的2.0.1候选版本及完整历史追溯能力，保障升级安全性与可靠性。

### 📚 文档更新 (Documentation)

- **Related PR**: [#5463](https://github.com/higress-group/higress/pull/5463) \
  **Contributor**: @johnlanni \
  **Change Log**: 更新 RAG MCP Server 文档，明确标注其为实验性功能、默认关闭且不推荐用于生产环境；补充最低网关版本要求、HTTPS 基础认证配置及对 MCP 端点和 Milvus 的访问限制说明。 \
  **Feature Value**: 帮助用户正确认知 RAG 功能当前成熟度，规避因误用实验性组件导致的安全与稳定性风险；指导合规部署路径，确保在满足安全前提下（如 2.2.5+、HTTPS 认证）谨慎启用。

---

## 📊 发布统计

- 🚀 新功能: 2项
- 🐛 Bug修复: 1项
- ♻️ 重构优化: 1项
- 📚 文档更新: 1项

**总计**: 5项更改

感谢所有贡献者的辛勤付出！🎉


# Higress Console


## 📋 本次发布概览

本次发布包含 **19** 项更新，涵盖了功能增强、Bug修复、性能优化等多个方面。

### 更新内容分布

- **新功能**: 8项
- **Bug修复**: 9项
- **文档更新**: 2项

---

## 📝 完整变更日志

### 🚀 新功能 (Features)

- **Related PR**: [#622](https://github.com/higress-group/higress-console/pull/622) \
  **Contributor**: @CH3CHO \
  **Change Log**: 将后端Dockerfile的基础镜像从已弃用的openjdk:21-jdk-slim切换为官方推荐的eclipse-temurin:21-jdk，仅修改一行FROM指令，确保JDK运行时符合当前安全与维护标准。 \
  **Feature Value**: 提升基础镜像安全性与长期可维护性，避免因openjdk仓库弃用导致的构建失败或漏洞风险；用户无需更改代码即可获得更稳定、合规的Java运行环境。

- **Related PR**: [#621](https://github.com/higress-group/higress-console/pull/621) \
  **Contributor**: @Thomas-Eliot \
  **Change Log**: 优化MCP Server交互能力：支持DNS后端自动重写Host头；增强直接路由场景的transport选择与完整path配置；改进DB到MCP Server场景的DSN特殊字符@解析能力。 \
  **Feature Value**: 提升MCP Server集成灵活性与健壮性，降低用户配置复杂度，避免因路径前缀混淆或DSN解析失败导致的接入问题，增强多协议、多环境下的兼容性和易用性。

- **Related PR**: [#608](https://github.com/higress-group/higress-console/pull/608) \
  **Contributor**: @Libres-coder \
  **Change Log**: 为AI路由管理页新增插件显示功能，支持展开行查看已启用插件，并在配置页展示'Enabled'标签；通过扩展PluginList组件支持AI_ROUTE查询类型，同时在route.tsx中增强i18n语言变更监听逻辑。 \
  **Feature Value**: 用户可在AI路由页面直观查看和管理已启用的插件，统一了AI路由与常规路由的插件展示体验，提升AI服务配置的可视性与操作一致性，降低运维复杂度。

- **Related PR**: [#604](https://github.com/higress-group/higress-console/pull/604) \
  **Contributor**: @CH3CHO \
  **Change Log**: 新增对正则表达式路径重写的全面支持，通过扩展higress.io/rewrite-target注解能力，在Kubernetes模型转换层增加正则匹配逻辑，并更新前后端国际化文本以支持REGULAR重写类型。 \
  **Feature Value**: 用户可通过正则表达式灵活定义路径重写规则，大幅提升路由匹配与路径转换的灵活性和表达能力，适用于复杂URL映射场景，降低定制开发成本。

- **Related PR**: [#603](https://github.com/higress-group/higress-console/pull/603) \
  **Contributor**: @CH3CHO \
  **Change Log**: 在静态服务源表单组件中定义并硬编码了固定服务端口80常量，并在UI中展示该端口，使用户明确知晓静态服务默认绑定的HTTP端口，提升配置透明度和一致性。 \
  **Feature Value**: 用户在配置静态服务源时能直观看到默认端口80，避免端口配置误解或遗漏，降低部署出错率，提升服务创建流程的可理解性和操作效率。

- **Related PR**: [#602](https://github.com/higress-group/higress-console/pull/602) \
  **Contributor**: @CH3CHO \
  **Change Log**: 在AI路由的上游服务选择组件中新增搜索功能，通过增强RouteForm组件的输入控件支持实时过滤服务列表，提升长列表下的选择效率和用户体验。 \
  **Feature Value**: 用户在配置AI路由时可快速定位目标上游服务，显著减少手动滚动查找时间，尤其在服务数量较多时大幅提升配置效率和准确性。

- **Related PR**: [#566](https://github.com/higress-group/higress-console/pull/566) \
  **Contributor**: @OuterCyrex \
  **Change Log**: 新增通义千问（Qwen）大模型服务支持，包含独立的QwenLlmProviderHandler实现，并在前端增加多语言配置项与服务表单支持，允许用户配置自定义Qwen服务地址、开启互联网搜索及文件ID上传等功能。 \
  **Feature Value**: 使Higress用户能够灵活对接私有化或定制化部署的Qwen服务，提升AI网关对国产大模型的兼容性与扩展能力，降低企业接入通义千问技术栈的集成成本，增强产品在AI原生场景下的适用性。

- **Related PR**: [#552](https://github.com/higress-group/higress-console/pull/552) \
  **Contributor**: @lcfang \
  **Change Log**: 新增VPort模型类及vport属性支持，扩展MCPBridge注册中心配置，通过KubernetesModelConverter将vport字段注入ServiceSource，实现服务虚拟端口的统一管理和路由适配。 \
  **Feature Value**: 解决Eureka/Nacos等注册中心中服务实例端口不一致导致的路由失效问题，用户可通过配置vport指定默认或虚拟端口，提升网关在动态服务发现场景下的兼容性与稳定性。

### 🐛 Bug修复 (Bug Fixes)

- **Related PR**: [#620](https://github.com/higress-group/higress-console/pull/620) \
  **Contributor**: @CH3CHO \
  **Change Log**: 修复了sortWasmPluginMatchRules方法中的拼写错误，确保WASM插件匹配规则的排序逻辑正确执行，避免因变量名或关键字误写导致的逻辑异常或运行时错误。 \
  **Feature Value**: 提升了WASM插件规则匹配的稳定性和可靠性，防止因拼写错误引发的规则排序失效问题，保障用户定义的插件策略按预期生效，减少潜在的配置不一致风险。

- **Related PR**: [#619](https://github.com/higress-group/higress-console/pull/619) \
  **Contributor**: @CH3CHO \
  **Change Log**: 修复了AiRoute转换为ConfigMap时重复保存版本信息的问题，从data JSON中移除version字段，仅保留ConfigMap metadata中的版本信息，避免数据冗余和潜在不一致。 \
  **Feature Value**: 提升了配置管理的准确性和一致性，防止因重复版本字段导致的解析异常或部署失败，使用户在使用AiRoute功能时获得更稳定可靠的Kubernetes资源配置体验。

- **Related PR**: [#618](https://github.com/higress-group/higress-console/pull/618) \
  **Contributor**: @CH3CHO \
  **Change Log**: 重构SystemController中的API认证逻辑，新增AllowAnonymous注解以精确控制匿名访问权限，并在HealthzController、LandingController和SessionController中应用该注解，消除因认证绕过导致的安全漏洞。 \
  **Feature Value**: 修复了系统控制器中潜在的未授权访问安全漏洞，提升了平台整体安全性；用户将获得更可靠的API访问控制保障，避免敏感接口被恶意调用或信息泄露风险。

- **Related PR**: [#617](https://github.com/higress-group/higress-console/pull/617) \
  **Contributor**: @CH3CHO \
  **Change Log**: 修复了前端列表渲染时缺少唯一key属性导致的React警告；修正了头像图片加载被CSP策略阻止的问题；修复了Consumer.name字段类型定义错误，由boolean改为string。 \
  **Feature Value**: 提升了前端应用的稳定性和用户体验，避免控制台报错干扰开发调试，确保头像正常显示，并使Consumer数据结构符合实际业务逻辑，防止运行时类型错误。

- **Related PR**: [#614](https://github.com/higress-group/higress-console/pull/614) \
  **Contributor**: @lc0138 \
  **Change Log**: 修正了ServiceSource类中服务来源type字段的类型定义，增加了对字典值的校验逻辑，确保仅接受预定义的合法注册中心类型，避免运行时类型错误和非法输入导致的系统异常。 \
  **Feature Value**: 提升了服务来源配置的健壮性和安全性，防止因type字段传入非法值引发的后端校验失败或服务注册异常，保障用户在配置多源服务时的稳定性和可预期行为。

- **Related PR**: [#613](https://github.com/higress-group/higress-console/pull/613) \
  **Contributor**: @lc0138 \
  **Change Log**: 修复前端Content Security Policy（CSP）配置缺失问题，在document.tsx中新增meta标签以正确设置安全策略，防止XSS等攻击，提升应用整体安全性。 \
  **Feature Value**: 有效缓解前端因CSP配置不当导致的跨站脚本（XSS）等安全风险，增强用户数据和交互安全性，提升生产环境合规性与可信度，降低被恶意注入攻击的可能性。

- **Related PR**: [#612](https://github.com/higress-group/higress-console/pull/612) \
  **Contributor**: @zhwaaaaaa \
  **Change Log**: 在DashboardServiceImpl中新增对hop-to-hop头部的忽略逻辑，特别是处理transfer-encoding: chunked等代理不应转发的头部，依据RFC 2616第13.5.1节规范修正反向代理透传行为。 \
  **Feature Value**: 修复Grafana页面因反向代理错误透传chunked编码头而无法加载的问题，提升控制台集成外部监控页面的稳定性和兼容性，改善用户可观测性体验。

- **Related PR**: [#609](https://github.com/higress-group/higress-console/pull/609) \
  **Contributor**: @CH3CHO \
  **Change Log**: 修复了Consumer接口中name字段类型定义错误的问题，将布尔类型boolean更正为字符串类型string，确保前端数据结构与后端实际返回一致，避免运行时类型错误和潜在的渲染异常。 \
  **Feature Value**: 修正类型定义可防止因字段类型不匹配导致的UI渲染失败、表单提交异常或类型检查报错，提升应用稳定性和开发体验，保障消费者信息正确展示与交互。

- **Related PR**: [#605](https://github.com/higress-group/higress-console/pull/605) \
  **Contributor**: @SaladDay \
  **Change Log**: 修正了AI路由名称的前端表单验证正则表达式，使其支持点号（.）并限制仅小写字母，同时同步更新中英文错误提示文案，确保界面提示与实际校验逻辑一致。 \
  **Feature Value**: 解决了用户创建AI路由时因名称含点号被错误拒绝的问题，提升表单体验一致性与准确性；用户 now 可以合法使用带点号的路由名（如 api.v1），符合实际命名习惯和业务需求。

### 📚 文档更新 (Documentation)

- **Related PR**: [#611](https://github.com/higress-group/higress-console/pull/611) \
  **Contributor**: @qshuai \
  **Change Log**: 修复了LlmProvidersController中@PostMapping接口的OpenAPI文档摘要描述，将错误的'Add a new route'更正为更准确的描述，确保API文档与实际功能一致，提升开发者对AI大模型提供方管理接口的理解准确性。 \
  **Feature Value**: 修正API文档标题可避免前端或第三方开发者误解该接口用途，增强控制台API文档的专业性和可信度，降低集成和调试成本，提升整体开发体验和系统可维护性。

- **Related PR**: [#610](https://github.com/higress-group/higress-console/pull/610) \
  **Contributor**: @heimanba \
  **Change Log**: 修改 frontend-gray 插件文档中 rewrite、name、backendVersion、enabled 等字段的必填性说明，更新 rules.name 关联路径为 grayDeployments[].name，并同步中英文 README 和 spec.yaml 中的字段描述与术语，提升配置说明准确性与一致性。 \
  **Feature Value**: 帮助用户更准确理解灰度配置字段的灵活性和依赖关系，降低因文档过时导致的配置错误风险；增强多语言文档一致性，提升国际化团队协作效率与插件接入体验。

---

## 📊 发布统计

- 🚀 新功能: 8项
- 🐛 Bug修复: 9项
- 📚 文档更新: 2项

**总计**: 19项更改

感谢所有贡献者的辛勤付出！🎉


