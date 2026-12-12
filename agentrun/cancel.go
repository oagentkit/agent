package agentrun

import "github.com/cloudwego/eino/adk"

// newRunCancel 取 ADK 运行的取消句柄：返回（run option, cancel 函数）。
//
// 单独成文件是为了给「错误路径上是否真的叫停了后台 ADK 运行」留一个可观测
// 接缝：测试把本变量换成记录器即可断言调用与否与取消模式，而生产路径拿到的
// 仍是 eino 的真句柄（adk.WithCancel）。
//
// 语义（eino v0.9.21 adk/cancel.go）：
//   - 返回的 option 挂到 runner.Query 上，本次运行才可被取消；
//   - cancel 函数「提交取消请求后即返回」，不等运行结束（等要靠
//     CancelHandle.Wait，那是阻塞的，错误路径上不能等——会把调用方挂住）。
var newRunCancel = adk.WithCancel
