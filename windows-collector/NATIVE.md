# Windows 微信专用窗口适配

仅用于已登录的、独立 Windows 桌面会话中已打开的最高人民法院公众号历史文章列表。启动前由本人完成微信登录或访问验证，关闭私人聊天窗口和无关弹窗，保持桌面解锁、微信历史窗口置于前台。不要在同一会话中同时执行其他操作，特别是剪贴板操作。脚本不登录、不读聊天记录、不查找微信数据库，不访问未公开接口。

## 运行环境

建议 Python 3.10 以上。使用项目虚拟环境安装依赖。

```powershell
python -m pip install pywinauto pywin32 psutil
```

网页解析器 article.py 仅依赖 Python 标准库和本目录的链接校验函数。以下命令只运行模拟测试，不启动或操作真实微信。

```powershell
python -m unittest test_native test_article -v
```

适配器只检查前台进程 Weixin.exe、WeChat.exe，及位于腾讯微信目录且父进程链可追溯到可信主进程的 WeChatAppEx.exe。默认检查 Program Files、Program Files (x86) 和当前用户 LocalAppData 下的 Tencent/WeChat、Tencent/Weixin 目录。网页插件也可位于用户 AppData 下的 Tencent/WeChat、Tencent/Weixin、Tencent/xwechat 子目录。主程序若安装在其他位置，请仅将 WECHAT_INSTALL_DIR 设置到自己的微信安装文件夹，例如：

```powershell
$env:WECHAT_INSTALL_DIR = 'D:\Apps\Weixin'
```

进程名、路径与父进程链属于界面防误操作检查，不是数字签名验证。不会枚举其他窗口、启动微信、置顶微信、发送系统按键或按固定坐标点击。

## 所需界面

- 微信须通过 UI Automation 提供独立前台网页窗口，标题为目标公众号名、历史消息、历史文章、全部文章或受支持的组合，允许“ - 微信”等应用后缀。通用微信主窗口会被拒绝。网页中需有准确的公众号名、历史标识和逐篇可见的 Hyperlink 标题。存在重名或页面变化时暂停。
- 点击文章后前台标题须与列表标题一致，网页内仍要有准确公众号名。仅在唯一明确标注“文章正文”“正文内容”或“公众号文章正文”的区域支持 TextPattern 时提供 last_text。该值是界面文本，可能缺少插图、发布日期和 HTML 格式。无法确认时返回空字符串，由上层决定如何处理链接。
- 复制流程要求同一窗口暴露带 InvokePattern 的“更多”“复制链接”“返回”控件。复制会替换 Windows 剪贴板内容。仅在复制事件后、剪贴板所有者属于当前文章进程时才读取本次文本，并严格检查微信文章 HTTPS 链接。不会预读或恢复旧剪贴板。返回后须重新确认历史窗口和同一批可见标题。
- 翻页和回顶均要求网页 Document 暴露垂直 ScrollPattern。下一页须出现新标题并与原页有重叠。只有明确显示列表已到底且滚动进度到达底部才返回 False。进度或末尾不可确认时暂停。

若微信版本没有提供这些无障碍控件、使用应用内标签页或单独菜单窗口，或系统出现验证、锁屏、切换窗口等情况，采集器会暂停。仅在模拟控件和本地合成 HTML 上验证，未用真实微信试点，不能保证当前已安装的客户端版本满足这些条件。
