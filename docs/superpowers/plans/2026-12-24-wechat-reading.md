# 公众号阅读版 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 过滤公众号尾注、保留章节结构并在现有服务器安全重建历史阅读版。

**Architecture:** 两个采集入口保留结构，后端生成检索纯文本及独立阅读版，前端仅渲染受限格式。重建复用相同规则。

**Tech Stack:** Go、Python、Vue、MySQL、systemd。

**Spec:** docs/superpowers/specs/2026-12-24-wechat-reading-design.md

## Global Constraints

不改原文、不覆盖人工编辑，不向外部服务发送资料。Go 代码按仓库规范展开并运行 gofmt。

## Review Focus

- 一审判决与编辑署名同现。
- 积分领取是案件事实。
- 页面伪造脚本和链接。
- 纯文本缺失标题层级。
- 重复重建或人工修改。

### Task 1: 清洗与采集

- [ ] 在 backend/parse_test.go 加 TestWechatFooter，断言用户样例尾部清空而“一审：驳回诉请”和“扫码领取积分被骗”保留；windows-collector/test_article.py 验证嵌套 h2 与加粗。
- [ ] 分别在对应目录执行 `go test ./...`、`python3 -m unittest`，确认新断言失败。
- [ ] 在 backend/parse.go 实现 `trimWechatFooter(lines []string) []string`，仅处理文尾组合；windows-collector/article.py 和 backend/wechat_ingest.go 增加可选结构字段，兼容旧客户端。
- [ ] 重跑两套测试确认通过，检查 diff。

### Task 2: 存储和阅读

- [ ] 在 frontend/reading.test.js 增加纯文本“基本案情”识别、标题分级和脚本不执行用例，运行 `node --test reading.test.js` 确认失败。
- [ ] backend/schema.sql、backend/store.go 为旧库兼容保存 Article.Formatted 字符串；backend/parse.go 将 HTML 白名单转为受限 Markdown，保持 Cleaned 不含标记。
- [ ] frontend/reading.js 解析阅读块，frontend/Reader.vue 用 Vue 文本节点及固定元素渲染，保留案例定位、法条链接和高亮；无格式则回退章节识别。
- [ ] 运行 `node --test`、`npm run build` 和后端全套测试，确认通过。

### Task 3: 历史重建和发布

- [ ] backend/repair_test.go 增加 TestReadingRebuild，断言二次运行零变更、人工修改及已审核数据跳过，先运行 `go test ./...` 确认失败。
- [ ] backend/main.go、backend/repair.go 增加 `-rebuild-reading` 默认预演，显式 `-apply` 才更新；按版本保护并刷新索引，保留案例 ID、法条关联和原文。重跑测试。
- [ ] 核对 lawrules.service 路径、磁盘空间和线上版本，备份旧程序、静态文件与数据库，使用 /etc/lawrules/verify-backup.sh 恢复演练。
- [ ] 在副本检查变更计数和抽样，停写后做最终备份，切换应用和前端，执行重建，检查二次预演零变更、服务健康和检索。异常则停写并回退匹配的程序和数据库，保留备份。
