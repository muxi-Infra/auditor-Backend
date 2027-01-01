# 这是木犀审核的后端仓库

## 如何使用？

#### 请先安装mise，使用mise中所指定的tool来管理代码:
```bash
winget install jdx.mise
curl https://mise.run | sh
brew install mise
```
#### Install dependencies (including Go)
```shell
mise install
```

#### Trust the mise configuration (required on first setup)
```shell
mise trust
```

你可以通过mise的相关指令便捷操作：
```bash
# 直接构建应用 -- 您需要预先完善好config.yaml和.env文件
mise run build
mise run build-prod 
# 这会在dist目录生成可执行文件 （windows和linux支持），请保证env文件和可执行文件在同级目录

#如果您是mac用户，或者有云部署的需求
mise run deploy
```



项目架构：

```go
main :---APP -{
			config
			server // 核心，所有相关服务的入口，内置http server
				}

server : {
    router // 具体的http.Server实例，如gin.router
    close()  // 服务关闭函数，负责调度需要在shutdown前处理的事情
}

router : {
    rgs : //具体服务的路由
    {
        middlewares  //  统一处理请求前，请求中，请求后需要执行的逻辑的中间件
    	controllers // 具体服务的控制器，根据不同路径处理请求体并执行相关核心逻辑
    } 
}

controller {
    service  // 服务的核心逻辑
    api_code  // 统一返回的具体的响应码
    api_error // 若有错误，统一封装并返回的错误
}

service {
    middlewares // 需要使用的各类中间件，如数据库，日志，消息队列
}


// 最后的所有都通过wire依赖注入串联
```

不足之处：

```go
sdk (方便外部服务使用的包) 与 langchain 部分都根据领域原则独立成包，但审核的具体服务如user、project等都不独立，model、service等写在了一起，亟待优化。
```

## Nacos SDK v2

配置仍通过 `NACOS_DSN` 读取，DSN 格式、用户名/密码、namespace、group 和 dataId 不变；未指定 namespace 或指定 `public` 时读取公共命名空间。
SDK v2.3.6 使用 gRPC；部署时除了 Nacos HTTP 端口，还要确认应用容器可连接其对应 gRPC 端口（默认 HTTP 端口 + 1000，例如 8848/9848）。
原 SDK snapshot/cache 与应用本地配置后备路径保留；空或不存在的配置视为读取失败，避免 Viper 读取出零值配置。

使用隔离在回环地址上的 Nacos 2.5.2 / 3.2.0 实例进行闭环验证（需预先创建专用非 public namespace；凭据通过环境变量提供）：

```bash
export NACOS_TEST_ADDR=127.0.0.1:18848
export NACOS_TEST_NAMESPACE=your-test-namespace
# 按测试实例设置 NACOS_TEST_USERNAME、NACOS_TEST_PASSWORD
go test ./pkg/viperx -run TestNacosConfigIntegration -count=1
```

测试仅发布/读取/清理唯一 group 中的合成配置，不启动业务进程或访问生产服务。
