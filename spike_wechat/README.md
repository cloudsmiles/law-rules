# 微信公众号采集可行性 Spike

这是针对“最高人民法院”公众号的临时验证工具，不是正式网站代码。

## 运行测试

```bash
python3 -m unittest discover -s tests -v
```

## 验证单篇文章

```bash
python3 fetch.py 'https://mp.weixin.qq.com/s/NRNSA48fAUXDua-I8oKHBA'
```

工具会输出最终跳转地址、是否触发访问验证、标题、作者和正文长度。返回码为 `2` 表示当前页面无法作为正常文章解析，通常需要人工登录或处理验证码。
