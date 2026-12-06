# 文件传输

- 上传工作目录中的文件：`atomix file upload --file report.pdf --path-name '/团队空间/附件'`，可用 --file-name 指定远端文件名。
- 下载原件：`atomix file download --code DOCUMENT --extract-is false --save-to artifacts/report.pdf`。父目录须已存在，目标文件须未创建。extract-is 为 true 时下载提取后的 Markdown。
- 获取临时链接：`atomix file link --code DOCUMENT --extract-is false`。链接仅交给本次授权的接收者，不向链接目标传递 AIS 凭据。
