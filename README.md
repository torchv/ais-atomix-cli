# AIS Atomix CLI

在当前工作目录运行独立二进制。默认将 AIS Result 原样输出到 stdout，成功码为 8200，执行命令还需 data.success 为 true。调用方应同时检查退出码和业务数据。

```sh
atomix help
atomix config validate
atomix kb help
atomix kb search --query '信贷审批' --mode hybrid
atomix kb cat --code DOCUMENT
atomix kb edit --help
atomix run --command-file command.txt
atomix file upload --file report.pdf --path-name '/团队空间/附件'
atomix file download --code DOCUMENT --save-to report.pdf
atomix file link --code DOCUMENT --extract-is false
atomix capabilities list
atomix capabilities search '知识治理'
atomix capabilities schema kb.search
printf '%s' '{"query":"审批权限"}' | atomix execute kb.search --stdin
```

全局参数放在命令之前。默认超时 60 秒，使用 `--timeout 30s` 调整。默认 JSON 保留分页和错误详情。`--format raw` 仅提取无后续分页、截断或提示信息的 cat 正文。使用稳定 code 消歧，编辑前读取最新编辑态。写操作断连后根据请求 ID 查询服务端状态，避免重复提交。

Standalone 默认为 KB_EXECUTE_URL（站点根或 /kb/atomix/execute）及 KB_TOKEN。可传 KB_APP_ID、KB_THREAD_ID、KB_TASK_ID、KB_ATOMIX_SCOPE_ID，与 Java 公开入口对应。Managed 设置 ATOMIX_MODE=managed、DSH_AIS_GATEWAY_URL、DSH_AIS_EXECUTION_TOKEN，目标固定为内部接口，忽略业务身份头，拒绝混合凭据及重定向。两种模式均可设置 ATOMIX_CA_FILE。文件传输使用工作目录内的相对路径，下载目标父目录需存在，最大 256 MiB，默认拒绝覆盖。

当前 Java 的 Catalog 与结构化执行通过 Managed 入口提供。Managed 使用 capabilities list 查看授权命令，Standalone 使用 kb help。托管文件上传遇到 HTTP 409 时，默认 JSON 输出保留 data.approvalId，退出码为 5。审批允许后按同一 Run、目标目录、文件名和文件内容重新上传。

退出码 2 表示参数或输出格式错误，3 配置错误，4 认证失败，5 无权限，6 业务失败或部分完成，7 HTTP/网络错误，8 超时，9 协议不兼容，10 文件错误，130 中断。

## 离线制品

使用 Go 1.25.4 执行 `make test release VERSION=<版本>`，dist 包含 Linux、macOS、Windows 的 amd64/arm64 二进制及 SHA256SUMS。在制品目录运行 `shasum -a 256 -c SHA256SUMS`。CLI 仅依赖 Go 标准库。需要交叉验证 argv 时，将 ATOMIX_TOKENIZER_SOURCE 指向 ais-parent 的真实 CommandLineTokenizer.java，运行 go test -v ./...。

```sh
docker build --platform linux/arm64 --build-arg TARGETARCH=arm64 -t ais-atomix-cli:local-arm64 .
docker run --network none --rm ais-atomix-cli:local-arm64 version
```

Runtime 同架构镜像可用 `COPY --from=ais-atomix-cli:local-arm64 /atomix /usr/local/bin/atomix`。也可校验后复制 dist 中对应架构的二进制。发布时使用制品镜像 digest 或校验过的版本制品。

制品镜像同时提供 /skills/ais-atomix。独立 Skill 压缩包 dist/ais-atomix-skill.tar.gz 包含读、写、编辑与文件传输说明，来源版本和许可见包内 NOTICE 与 LICENSE。
