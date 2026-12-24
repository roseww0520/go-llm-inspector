export type N = number | null;
export interface ApiResponse<T> {
  code: number;
  message: string;
  request_id: string;
  data: T;
}
export interface PageResult<T> {
  items: T[];
  total: number;
  page: number;
  page_size: number;
}
export interface User {
  id: number;
  username: string;
  nickname: string;
  role: "admin" | "user";
  status: string;
  last_login_at: string | null;
}
export interface Provider {
  id: number;
  name: string;
  protocol: string;
  base_url: string;
  is_mock: boolean;
  enabled: boolean;
  timeout_ms: number;
  priority: number;
  description: string;
}
export interface Model {
  external?: boolean;
  fixed_temperature?: number;
  can_chat?: boolean;
  can_inspect?: boolean;
  id: number;
  code: string;
  display_name: string;
  support_stream: boolean;
  context_window: number;
  max_output_tokens: number;
  provider_id?: number;
}
// /models 只暴露可用模型，管理接口才包含目录与开关字段。
export interface AdminModel extends Model {
  provider_id: number;
  name: string;
  enabled: boolean;
  description: string;
}
export interface Usage {
  prompt_tokens: N;
  completion_tokens: N;
  total_tokens: N;
}
export interface Timing {
  duration_ms: number;
  ttft_ms: N;
}
export interface ChatRequest {
  allow_external?: boolean;
  model_id: number;
  messages: { role: string; content: string }[];
  stream: boolean;
  temperature: number;
  max_tokens: number;
  timeout_ms: number;
}
export interface ChatResponse {
  content: string;
  finish_reason: string;
  metrics: Timing;
  usage: Usage;
  model: string;
}
export interface CallLog extends Timing, Usage {
  id: number;
  user_id: number;
  model_id: number;
  request_id: string;
  model_code: string;
  provider_id: number;
  stream: boolean;
  status: string;
  http_status: number;
  upstream_http_status: N;
  error_code: N;
  error_message: string | null;
  started_at: string;
  finished_at: string;
  created_at: string;
}
export interface InspectionCase {
  code: string;
  name: string;
  category: string;
  description: string;
  required: boolean;
  supports_stream: boolean;
  enabled: boolean;
  version: number;
  execution_type: string;
}
interface Counts {
  total_count: number;
  completed_count: number;
  passed_count: number;
  failed_count: number;
  warning_count: number;
  error_count: number;
  skipped_count: number;
  cancelled_count: number;
}
interface Timestamps {
  started_at: string | null;
  finished_at: string | null;
  created_at: string;
  updated_at: string;
}
export interface InspectionTask extends Counts, Timestamps {
  id: number;
  name: string;
  status: string;
  user_id: number;
  task_no: string;
  concurrency: number;
  timeout_ms: number;
  task_timeout_ms: number;
  estimated_requests: number;
  error_code: string;
  task_id?: number;
  progress?: number;
}
interface ExecutionRef extends Timestamps {
  id: number;
  task_id: number;
  provider_id: number;
  execution_id: string;
  model_id: number;
  model_code: string;
  status: string;
}
export interface InspectionResult extends ExecutionRef {
  case_code: string;
  case_name: string;
  case_version: number;
  is_required: boolean;
  category: string;
  expected_summary: string;
  actual_summary: string;
  reason_code: string;
}
export interface InspectionExecution extends Usage, ExecutionRef {
  provider_name: string;
  model_name: string;
  execution_type: string;
  stream: boolean;
  attempted: boolean;
  upstream_http_status: N;
  error_code: string;
  duration_ms: N;
  ttft_ms: N;
}
export interface Stats extends Counts {
  compatibility_score: N;
  coverage_rate: N;
  execution_success_rate: N;
  total_tokens: N;
  avg_ttft_ms: N;
  avg_duration_ms: N;
  p50_ms: N;
  p95_ms: N;
  successful_requests: number;
  total_prompt_tokens: N;
  total_completion_tokens: N;
  min_ttft_ms: N;
  max_ttft_ms: N;
  actual_request_count: number;
  small_sample: boolean;
  limited_coverage: boolean;
  usage_incomplete: boolean;
  duration_samples: number;
  ttft_samples: number;
  required_failed: number;
  required_unverified: number;
  uncertain_requests: number;
  protocol_count: number;
  judged_count: number;
}
export interface ModelComparison extends Stats {
  model_id: number;
  model_code: string;
  model_name: string;
  provider_id: number;
  provider_name: string;
  issues: InspectionResult[];
}
export interface InspectionReport extends Stats {
  task_no: string;
  task_name: string;
  task_id: number;
  status: string;
  error_code: string;
  total_models: number;
  total_cases: number;
  progress: number;
  provisional: boolean;
  started_at: string | null;
  finished_at: string | null;
  duration_ms: N;
  models: ModelComparison[];
  results: InspectionResult[];
  executions: InspectionExecution[];
}
