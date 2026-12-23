# 已核对公众号转载导入

本命令仅处理北京日报客户端公开转载、署名为“最高人民法院微信公众号”的图文页。它不访问微信，也不会解除微信来源暂停。默认保留转载地址，只有经独立核对的单篇或清单导入才可选填微信原文链接。

## 单次自动查新

在 backend 目录运行。使用者或调度服务需要提供环境变量 ADMIN_PASSWORD。命令仅向 127.0.0.1:5173 发送认证信息，容器环境可设 REPRINT_API_PORT=8080 切换到 127.0.0.1:8080。

```sh
go run ./cmd/wechat-reprint -discover
go run ./cmd/wechat-reprint -discover -save
```

第一条为预览。第二条由本机后端 saveReprint 接口记录自动采集结果。运行一次即退出，建议每小时调度一次。程序读取[新闻滚动](https://www.bjd.com.cn/common/v2/news_scroll.shtml)，检查列表每条新闻标注的来源。仅在出现精确匹配后读取京报网详情页及其署名链接。三处署名和标题须一致。查重命中时不再下载正文。案例缺少案情、裁判结果或可能与已存在案号冲突时，只保存文章全文供核验。

这是近期转载列表，覆盖范围取决于北京日报选择转载的文章及滚动窗口。无匹配时返回零，不能据此推断公众号当天没有发文。每批最多匹配十篇，外部请求间隔五秒，出现异常停止本轮。正常退出码为 0，运行出错为 1，命令参数冲突为 2。正常或运行异常时，标准输出均提供单行 JSON，包含 scanned、matched、added、skipped、failed、message，详细日志写入标准错误。

## 批量导入

```sh
go run ./cmd/wechat-reprint -manifest ./cmd/wechat-reprint/verified-2026.json
go run ./cmd/wechat-reprint -manifest ./cmd/wechat-reprint/verified-2026.json -save
```

每份 JSON 清单可指定 1 到 50 篇，Title 是转载页标题，Source 是转载页地址，Cases 为预计提取的案例数，按普通文章导入时填写 0。使用 `-dir 目录` 可改为仅读取同名 HTML 文件，不请求网络转载页。保存前检查相同标题、相同网址，命中时跳过。任一标题或署名不匹配时停止。

## 已知微信链接的单篇导入

只有在事先核对微信原始短链归属后才使用 `-wechat`。否则请省略此参数。

在项目本地服务已启动，且确认 127.0.0.1:5173 是自己的法研服务后，在 backend 目录的 PowerShell 中运行。不要向其他监听该端口的程序提供密码。

```powershell
$env:ADMIN_PASSWORD = Get-Content "$env:LOCALAPPDATA\LawRules\keys.txt" -TotalCount 1
$params = @(
  '-source', 'https://xinwen.bjd.com.cn/content/s6a421c59e4b03fa51a8096e1.html',
  '-wechat', 'https://mp.weixin.qq.com/s/sOXFOYTUSRvSh6eGiMF8YQ',
  '-title', '最高法发布建设工程施工合同纠纷典型案例',
  '-cases', '6'
)
go run ./cmd/wechat-reprint @params
# 仅在确认预览正确且未入库后执行
go run ./cmd/wechat-reprint @params -save
Remove-Item Env:ADMIN_PASSWORD
```

若已有转载页 HTML，可追加 `-file 本地文件路径`，跳过网络下载。预览不会写入数据库。清单及单篇保存使用本地应用的人工录入接口，保留转载署名及经核对的链接，在每案原始出处记录转载页链接。发布时间为转载页时间。该记录不计入微信直接下载成功量。

示例的[北京日报客户端转载](https://xinwen.bjd.com.cn/content/s6a421c59e4b03fa51a8096e1.html)与[陕西省建筑业协会同名文章](https://www.sxjzy.org/h-nd-42411.html)交叉核对，后者标明微信原文链接。
