package main

// PDF 版面和分段规则人工确认后才入库。发布文件变化时不直接替换旧版。
var pdfDigest = map[string]string{
	"上市公司股东、董监高减持股份的若干规定": "f29652dfbb5758ffab4c8e43eee40c01886e84fafa0cc151ea6ba8a3f0f32d73",
	"证券公司融资融券业务管理办法":      "0510738f778164d57826d57765d7968cc9b7147f88e2e4c9f5d098d9d434092b",
}
