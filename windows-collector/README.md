# 最高人民法院公众号 · Windows 采集端

此程序只处理最高人民法院微信公众号原文。官网、转载、法规、手工资料和本机法研数据库不参与传输。服务端继续独立处理原有的其他来源。首次安装可在本目录运行以下命令。

```powershell
.\setup.cmd
.\run.cmd --configure
.\run.cmd --status
```

需要 Windows、uv 或 Python 3.10 以上。配置时填写站点地址和独立随机密钥，勿填写 SSH 密码、管理员密码或微信凭据。密钥使用当前 Windows 用户的 DPAPI 加密。无配置时只保存在本机。队列和已处理记录存放于 `%LOCALAPPDATA%\LawRules\wechat`，正文保存在本地 SQLite 中。改用新站点会向新站点补传该队列的文章。控制台按 Ctrl+C 可停止。

## 选择一个入口

- 有已授权的 RSS 或 Atom 订阅时，推荐使用 `run.cmd --feed C:\private\wechat.url --loop`。文件仅写一行 HTTPS 订阅地址，放在仓库外。每小时检查最多 300 个条目，仅跟进微信原文链接。无需微信前台。
- 只有微信客户端时，先本人登录，在独立桌面打开最高人民法院的历史消息窗口。双击 `run.cmd`，在 12 秒内切回该窗口。采集器会尝试点击文章、复制链接、返回和滚动，覆盖剪贴板。需保持桌面解锁、窗口在前台。每轮最多 5 篇、8 屏，确认到底后隔一小时回顶检查。重复标题可能跳过，可用链接清单补齐。不同微信版本的无障碍控件可能不兼容，详见 [窗口要求](NATIVE.md)。
- 已有原文链接时使用 `run.cmd --links C:\private\links.txt --loop`，UTF-8 文件每行一条。也可运行 `run.cmd --html C:\private\post.html` 导入已保存且含微信原文地址和署名的 UTF-8 网页。
- 用 `run.cmd --status` 查看进度。遇到登录、访问验证、署名不符或无法识别页面时暂停，检查后用原启动参数附加 `--resume` 恢复。默认双击模式对应 `run.cmd --scan --loop`。已缓存正文照常补传。网页请求至少间隔 120 秒，上送失败按 1 至 60 分钟退避。原文链接保留文章标识，去掉其他参数。
- `run.cmd --local --loop` 仅用于与本机 start.cmd 启动的知识库联调。运行 `run.cmd --loop` 可持续处理已有队列，不启动窗口扫描。

## 接收端

复用现有 Nginx 时可填写 `http://主机/law/`，使用 80 端口。实际接收路径为 `/law/api/collector/wechat`。HTTP 会明文传输上送密钥和文章。其他 HTTPS 站点可填写根地址或 `/law/` 地址。微信原文及订阅源仍要求 HTTPS。

在 Linux 服务端设置 `WECHAT_RECEIVE_ONLY=1` 和 `WECHAT_UPLOAD_TOKEN`，可用 `openssl rand -hex 32` 生成密钥。使用 Docker Compose 时写入仓库外的部署环境或受保护的 .env，再重建服务。只接收模式会关闭服务端公众号原文下载和订阅，旧任务可补录或删除。只配置密钥则同时允许服务端拉取。

`POST /api/collector/wechat` 使用独立 Bearer 密钥。JSON 只包含 Account、URL、Title、Published 和 Original。客户端通过署名或微信窗口确认来源，服务端信任专用采集端，校验公众号名和微信链接，不另行访问微信。按清理后的 URL 去重，已入库的文章不覆盖，已删除的同链接任务不恢复。没有正文、图片内容、发布日期的情形分别处理为暂停、仅收文字、日期留空。

验证命令为 `.\.venv\Scripts\python.exe -X utf8 -m unittest`，使用模拟界面和合成文章，无需打开微信。
