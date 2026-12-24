package inspection

import (
	u "go-llm-inspector/internal/upstream"
	"strings"
)

type Verdict struct{ Status, Reason, Summary string }

func failed(reason, msg string) Verdict { return Verdict{"failed", reason, msg} }
func unknown(reason string) Verdict     { return Verdict{"error", reason, "没有足够的协议证据"} }
func usage(o Observation, stream bool) Verdict {
	if o.InvalidUsage {
		return failed("USAGE_INVALID", "用量字段非法")
	}
	if o.Prompt == nil && o.Completion == nil && o.Total == nil {
		if !o.Success {
			return unknown("USAGE_UNKNOWN")
		}
		return Verdict{"warning", "USAGE_MISSING", "未返回可选用量"}
	}
	if o.Prompt == nil || o.Completion == nil || o.Total == nil {
		return Verdict{"warning", "USAGE_PARTIAL", "只返回部分用量"}
	}
	if *o.Prompt < 0 || *o.Completion < 0 || *o.Total < 0 || *o.Total-*o.Completion != *o.Prompt {
		return failed("USAGE_MISMATCH", "用量统计关系不成立")
	}
	if stream && o.UsageEarly {
		return failed("USAGE_ORDER", "用量早于结束阶段")
	}
	return Verdict{"passed", "USAGE_VALID", "用量完整且一致"}
}
func finishOK(v string) bool {
	switch v {
	case "stop", "length", "content_filter":
		return true
	}
	return false
}

func Validate(code string, o Observation, slowMS int64) Verdict {
	if o.ErrorType == u.Canceled {
		return Verdict{"cancelled", "CANCELLED", "调用被取消"}
	}
	// 认证、网络和服务错误不证明响应协议不兼容。
	if !o.Success && o.ErrorType != u.Protocol && o.ErrorType != u.InvalidJSON && o.ErrorType != u.Interrupted {
		return unknown(strings.ToUpper(string(o.ErrorType)))
	}
	ok := Verdict{"passed", strings.ToUpper(code) + "_OK", "符合预期"}
	switch code {
	case "usage_basic", "usage_stream":
		return usage(o, code == "usage_stream")
	case "ttft":
		if o.TTFT == nil {
			return unknown("TTFT_UNAVAILABLE")
		}
		if *o.TTFT < 0 || *o.TTFT > o.Duration {
			return failed("TTFT_RANGE", "首字计时超出范围")
		}
	case "latency":
		if !o.Success {
			return unknown("LATENCY_UNAVAILABLE")
		}
		if o.Duration > slowMS {
			return Verdict{"warning", "SLOW", "超过慢响应阈值"}
		}
	case "stream_done":
		if o.Done {
			return ok
		}
		if o.CleanEOF {
			return failed("SSE_DONE_MISSING", "正常 EOF 前缺少结束标记")
		}
		return unknown("STREAM_INCOMPLETE")
	case "stream_finish_reason":
		if o.AfterFinish {
			return failed("SSE_AFTER_FINISH", "结束后仍有正文或重复结束")
		}
		if o.FinishReason == "" && !o.Done {
			return unknown("STREAM_INCOMPLETE")
		}
		if !finishOK(o.FinishReason) {
			return failed("SSE_FINISH_INVALID", "结束原因缺失或无效")
		}
	case "stream_delta":
		if o.ErrorType == u.InvalidJSON || o.BadDelta {
			return failed("DELTA_INVALID", "增量结构不合法")
		}
		if !o.DeltaSeen {
			return unknown("NO_DELTA")
		}
	case "stream_basic":
		if !o.Text {
			if o.ErrorType == u.Interrupted {
				return unknown("STREAM_INCOMPLETE")
			}
			return failed("STREAM_NO_TEXT", "未收到有效文本事件")
		}
	case "models_list":
		if !o.Success {
			return failed("MODELS_INVALID", "目录响应格式不合法")
		}
		if !o.Listed {
			return failed("MODEL_NOT_LISTED", "目录中未找到目标编码")
		}
	case "chat_basic", "model_available", "chat_parameters", "chat_multi_turn":
		if o.InvalidUsage {
			return unknown("INVALID_USAGE")
		}
		if !o.Success || !o.Text {
			return failed("INVALID_CHAT", "响应格式或文本不符合约定")
		}
		if code == "chat_basic" && !finishOK(o.FinishReason) {
			return failed("CHAT_FINISH_INVALID", "结束原因缺失或无效")
		}
	default:
		return unknown("UNKNOWN_CASE")
	}
	return ok
}
