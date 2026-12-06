# 文件传输

- Standalone 模式上传工作目录中的文件：`atomix file upload --file report.pdf --path-name '/团队空间/附件'`，可用 --file-name 指定远端文件名。
- 下载原件：`atomix file download --code DOCUMENT --extract-is false --save-to artifacts/report.pdf`。父目录须已存在，目标文件须未创建。extract-is 为 true 时下载提取后的 Markdown。
- 查看下载地址：`atomix file link --code DOCUMENT --extract-is false`。Standalone 返回服务端生成的临时链接。Managed 返回本站内部下载路径，每次访问都需要当前 Run 的有效身份和文件权限。需要文件时使用上面的 download 命令。
