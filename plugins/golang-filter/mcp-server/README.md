# MCP Server
[English](./README_en.md) | 简体中文

## 概述

MCP Server 是一个基于 Envoy 的 Golang Filter 插件，提供了统一的 MCP (Model Context Protocol) 服务接口。它支持多种后端服务的集成，包括：

- 数据库服务：通过 GORM 支持多种数据库的访问和管理
- 配置中心：支持 Nacos 配置中心的集成
- 可扩展性：支持自定义服务器实现，方便集成其他服务

> **注意**：MCP Server 需要 Higress 2.1.0 或更高版本才能使用。

## 数据库 MCP 服务的访问认证

数据库账号只用于 `dsn`。请在 Console 的数据库 MCP 服务中另设一组 MCP 用户名和密码。升级后，已有服务如果缺少这两个字段，需要编辑并保存一次。之后编辑时保持用户名不变，密码留空可保留原密码。修改用户名时需要重新输入密码。

手工配置时，请在 `higress-config` 的 `higress` 字段中为每个数据库服务填入独立凭据。以下占位符需要替换。请限制对该 ConfigMap 的读取权限。

```yaml
mcpServer:
  enable: true
  sse_path_suffix: /sse
  servers:
    - name: inventory
      type: database
      path: /mcp-servers/inventory
      domain_list: [mcp.example.com]
      config:
        dbType: mysql
        dsn: "<database DSN>"
        username: "<MCP username>"
        password: "<MCP password>"
```

客户端通过 HTTPS 访问，在 POST 和 SSE 握手请求中都发送 `Authorization: Basic <base64(MCP用户名:MCP密码)>`。SSE 还需要匹配的会话路由和 Redis。若同时启用消费者 Key Auth，请把 API Key 配置到单独的请求头，例如 `X-API-Key`。

加载失败的服务在匹配的域名和路径上返回 503。检查网关的 `mcp-server` 日志并补齐配置。已加载的服务在 Basic 凭据缺失或错误时返回 401。请同时升级控制器和网关，以启用 SSE 校验和 Console 数据库路由的本地 503 兜底。

## MCP Server 开发指南

```go
// 在init函数中注册你的服务器
// 参数1: 服务器名称
// 参数2: 配置结构体实例
func init() {
	common.GlobalRegistry.RegisterServer("demo", &DemoConfig{})
}

// 服务器配置结构体
type DemoConfig struct {
	helloworld string
}

// 解析配置方法
// 从配置map中解析并验证配置项
func (c *DBConfig) ParseConfig(config map[string]any) error {
	helloworld, ok := config["helloworld"].(string)
	if !ok { return errors.New("missing helloworld")}
	c.helloworld = helloworld
	return nil
}

// 创建新的MCP服务器实例
// serverName: 服务器名称
// 返回值: MCP服务器实例和可能的错误
func (c *DBConfig) NewServer(serverName string) (*common.MCPServer, error) {
	mcpServer := common.NewMCPServer(serverName, Version)
    
	// 添加工具方法到服务器
	// mcpServer.AddTool()	
	
	// 添加资源到服务器
	// mcpServer.AddResource()
	
	return mcpServer, nil
}
```

**Note**: 
需要在config.go里面使用下划线导入以执行包的init函数
```go
import (
	_ "github.com/alibaba/higress/plugins/golang-filter/mcp-server/servers/gorm"
)
```
