# 文件传输

## 上传

Standalone 和 Managed 使用同一个命令。将示例中的工作区编码、目录和文件名替换为实际值。

```sh
atomix file upload --file artifacts/report.pdf --path-name '/WORKSPACE_CODE/附件' --file-name '报告.pdf'
```

CLI 将本地文件作为 multipart 的 `file`，将目标文件名传入 `fileName` 并用作该文件 part 的文件名。省略 `--file-name` 时使用本地文件名。`pathName` 是远端目标目录。

Managed 要求路径首段为当前 Run 工作区的编码或名称。上传到根目录时使用 `/WORKSPACE_CODE`。子目录须已存在，每段均须有编辑权限。服务端检查知识写权限、文件限制、容量以及目标目录同名冲突。

1. 首次提交后，服务端创建审批。HTTP 409、CLI 退出码 5 和 JSON 中的 `data.approvalId` 表示审批待处理，此时文件尚未写入。
2. 等待对应审批返回 ALLOW。在同一有效 Run 中，使用同一目标目录、文件名和相同字节重新执行上传命令。服务端按 Run、目标父目录编码、文件名和内容 SHA-256 关联审批；改变其中任何一项均需重新审批。
3. 成功时退出码为 0，文档编码位于 `data.code`。相同请求在成功后重试会返回已有编码。拒绝审批后停止该上传。

## 下载和链接

- 下载原件：`atomix file download --code DOCUMENT --extract-is false --save-to artifacts/report.pdf`。父目录须已存在，目标文件须未创建。省略 extract-is 或传 true 时下载提取内容。
- 查看下载地址：`atomix file link --code DOCUMENT --extract-is false`。Standalone 返回临时链接。Managed 的 `data.downloadUrl` 是受保护的本站相对路径，每次访问都需要有效 Run 身份及文件权限。需要保存文件时使用 download 命令。
