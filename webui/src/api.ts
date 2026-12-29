// Typed REST client for GameSeal local loopback API (/api/v1/*).
// Session token is extracted once from URL hash and immediately scrubbed
// from window.location so it never lingers in browser history.

let sessionToken = '';

export function initSessionToken(): string {
  if (sessionToken) return sessionToken;
  const hash = new URLSearchParams(window.location.hash.replace(/^#/, ''));
  const t = hash.get('token') || '';
  if (t) {
    sessionToken = t;
    window.history.replaceState(null, '', window.location.pathname + window.location.search);
  }
  return sessionToken;
}

export function setManualToken(token: string): void {
  sessionToken = token.trim();
}

export function hasToken(): boolean {
  return sessionToken.length > 0;
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = {
    'X-GameSeal-Token': sessionToken,
  };
  if (body !== undefined) {
    headers['Content-Type'] = 'application/json';
  }
  const res = await fetch(path, {
    method,
    headers,
    body: body !== undefined ? JSON.stringify(body) : undefined,
  });
  const text = await res.text();
  let parsed: unknown = {};
  if (text) {
    try {
      parsed = JSON.parse(text);
    } catch {
      parsed = { error: text };
    }
  }
  if (!res.ok) {
    const errMsg = (parsed as { error?: string })?.error || `HTTP ${res.status}`;
    throw new Error(errMsg);
  }
  return parsed as T;
}

export interface StagingLock {
  state: string;
  build_id: string;
  pid: number;
  created_at: string;
}

export interface StatusResponse {
  project_dir: string;
  project_id?: string;
  engine?: string;
  config_loaded: boolean;
  key_configured: boolean;
  key_fingerprint?: string;
  staging: {
    dir: string;
    state: 'CLEAN' | 'PREPARING' | 'APPLYING' | 'APPLIED' | 'RESTORING';
    dirty: boolean;
    lock?: StagingLock;
  };
  seal_count: number;
  log_file?: string;
}

export interface LogEntry {
  id: number;
  time: string;
  level: 'info' | 'warn' | 'error';
  source: string;
  message: string;
  detail?: string;
}

export interface LogsResponse {
  log_file?: string;
  entries: LogEntry[];
}

export interface ConfigResponse {
  yaml: string;
  config: Record<string, unknown>;
}

export interface ApplyResult {
  build_id: string;
  build_tag: number;
  evidence_path: string;
  seal_sha256: string;
  protected_images: number;
  skipped_images: number;
  canary_files: number;
  canary_records: number;
  warnings?: string[];
}

export interface RestoreResult {
  was_dirty: boolean;
  restored: number;
  unchanged: number;
  conflicts: string[];
}

export interface AuditFinding {
  rule_id: string;
  severity: 'high' | 'warning' | 'pass';
  path?: string;
  message: string;
  remediation?: string;
}

export interface AuditResponse {
  blocking: boolean;
  report: {
    target: string;
    engine: string;
    high: AuditFinding[];
    warnings: AuditFinding[];
    passed: AuditFinding[];
  };
}

export interface WatermarkExtractResult {
  matched: boolean;
  confidence: number;
  phase_x: number;
  phase_y: number;
  ecc_fixed: number;
  provider: string;
  payload: {
    version: number;
    author_tag: number;
    build_tag: number;
    asset_tag: number;
  };
}

export interface LabPreviewResponse {
  filename: string;
  width: number;
  height: number;
  skipped: boolean;
  guard_reason?: string;
  psnr: number;
  blocks_used: number;
  original_png_b64: string;
  watermarked_png_b64?: string;
  heatmap_png_b64?: string;
  clean_extract?: WatermarkExtractResult;
  jpeg_attack?: { quality: number; result: WatermarkExtractResult };
  crop_attack?: { offset_x: number; offset_y: number; width: number; height: number; result: WatermarkExtractResult };
}

export interface SealSummary {
  file: string;
  project_id: string;
  build_id: string;
  created_at: string;
  seal_sha256: string;
  public_ok: boolean;
  has_rfc3161: boolean;
}

export interface SealInspectResponse {
  file: string;
  project_id: string;
  build_id: string;
  created_at: string;
  seal_sha256: string;
  tsr_verified: boolean;
  payload: {
    git_commit?: string;
    key_fingerprint: string;
    build_tag: number;
    assets: Array<{
      rel_path: string;
      asset_tag: number;
      original_sha256: string;
      protected_sha256: string;
      psnr?: number;
      provider: string;
    }>;
    canaries?: Array<{
      json_path: string;
      original: number;
      watermarked: number;
      controlled_tail: string;
    }>;
  };
}

export interface ForensicsMatch {
  path: string;
  kind: string;
  mode: string;
  matched: boolean;
  confidence?: number;
  p_value?: number;
  matched_tails?: number;
  total_candidates?: number;
  phase_x?: number;
  phase_y?: number;
  ecc_fixed?: number;
  payload?: { version: number; author_tag: number; build_tag: number; asset_tag: number };
  build_id?: string;
  original_asset?: string;
  original_sha256?: string;
  seal_sha256?: string;
  created_at?: string;
}

export interface ForensicsResponse {
  report: {
    project_id: string;
    key_fingerprint: string;
    generated_at: string;
    seals_loaded: number;
    total_files: number;
    matched_files: number;
    results: ForensicsMatch[];
  };
  html_report: string;
}

export const api = {
  getStatus: () => request<StatusResponse>('GET', '/api/v1/status'),
  initProject: (projectId: string, engine: string) =>
    request<{ config_path: string; key_fingerprint: string }>('POST', '/api/v1/init', { project_id: projectId, engine }),
  getConfig: () => request<ConfigResponse>('GET', '/api/v1/config'),
  putConfig: (yaml: string) => request<{ ok: boolean; yaml: string }>('PUT', '/api/v1/config', { yaml }),
  stageApply: (buildId?: string) => request<ApplyResult>('POST', '/api/v1/staging/apply', { build_id: buildId || '' }),
  stageRestore: (force = false) => request<RestoreResult>('POST', '/api/v1/staging/restore', { force }),
  runAudit: (target: string, engine: string) => request<AuditResponse>('POST', '/api/v1/audit/run', { target, engine }),
  previewWatermark: (payload: {
    image_b64?: string;
    filename?: string;
    strength?: number;
    min_psnr?: number;
    jpeg_quality?: number;
    crop_offset?: number;
    use_sample?: boolean;
  }) => request<LabPreviewResponse>('POST', '/api/v1/lab/watermark-preview', payload),
  listSeals: () => request<{ seals: SealSummary[] }>('GET', '/api/v1/seals'),
  inspectSeal: (file: string) => request<SealInspectResponse>('POST', '/api/v1/seals/inspect', { file }),
  verifyForensics: (files: Array<{ name: string; content_b64: string }>) =>
    request<ForensicsResponse>('POST', '/api/v1/forensics/verify', { files }),
  getLogs: () => request<LogsResponse>('GET', '/api/v1/logs'),
  clearLogs: () => request<{ ok: boolean }>('DELETE', '/api/v1/logs'),
  reportClientLog: (level: 'info' | 'warn' | 'error', message: string, detail = '') =>
    request<{ ok: boolean }>('POST', '/api/v1/logs/client', { level, message, detail }).catch(() => ({ ok: false })),
};
