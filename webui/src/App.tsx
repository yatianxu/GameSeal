import React, { useCallback, useEffect, useState } from 'react';
import {
  Shield,
  ShieldAlert,
  ShieldCheck,
  Sparkles,
  FileLock2,
  SearchCheck,
  RotateCcw,
  Play,
  Save,
  Sun,
  Moon,
  RefreshCw,
  Download,
  CheckCircle2,
  AlertTriangle,
  XCircle,
  KeyRound,
  Lock,
  Layers,
  SlidersHorizontal,
} from 'lucide-react';
import {
  api,
  hasToken,
  initSessionToken,
  setManualToken,
  type AuditResponse,
  type ForensicsResponse,
  type LabPreviewResponse,
  type SealInspectResponse,
  type SealSummary,
  type StatusResponse,
} from './api';
import { Button, CopyChip, Dropzone, ImageComparator, SegmentedControl, ToastHost, type ToastItem, type ToastKind } from './components/ui';

type Tab = 'overview' | 'audit' | 'lab' | 'seals' | 'forensics';

const WAL_STATES = ['CLEAN', 'PREPARING', 'APPLYING', 'APPLIED', 'RESTORING'] as const;

function readFileAsBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result || ''));
    reader.onerror = () => reject(reader.error || new Error('read failed'));
    reader.readAsDataURL(file);
  });
}

export function App() {
  const [readyToken, setReadyToken] = useState(() => Boolean(initSessionToken()));
  const [manualTokenInput, setManualTokenInput] = useState('');
  const [theme, setTheme] = useState<'light' | 'dark'>('light');
  const [tab, setTab] = useState<Tab>('overview');
  const [toasts, setToasts] = useState<ToastItem[]>([]);

  // Overview & Config
  const [status, setStatus] = useState<StatusResponse | null>(null);
  const [configYAML, setConfigYAML] = useState('');
  const [loadingStatus, setLoadingStatus] = useState(false);
  const [savingConfig, setSavingConfig] = useState(false);
  const [stagingBusy, setStagingBusy] = useState<'apply' | 'restore' | null>(null);
  const [restoreConflicts, setRestoreConflicts] = useState<string[]>([]);

  // Audit
  const [auditTarget, setAuditTarget] = useState('.');
  const [auditEngine, setAuditEngine] = useState('');
  const [auditLoading, setAuditLoading] = useState(false);
  const [auditResult, setAuditResult] = useState<AuditResponse | null>(null);

  // Watermark Lab
  const [labStrength, setLabStrength] = useState(18);
  const [labJPEG, setLabJPEG] = useState(80);
  const [labCrop, setLabCrop] = useState(19);
  const [labView, setLabView] = useState<'compare_wm' | 'compare_heat' | 'heatmap'>('compare_heat');
  const [labImageB64, setLabImageB64] = useState<string | undefined>(undefined);
  const [labFilename, setLabFilename] = useState('sample_albedo.png');
  const [labLoading, setLabLoading] = useState(false);
  const [labResult, setLabResult] = useState<LabPreviewResponse | null>(null);

  // Seals
  const [seals, setSeals] = useState<SealSummary[]>([]);
  const [sealsLoading, setSealsLoading] = useState(false);
  const [selectedSeal, setSelectedSeal] = useState<SealInspectResponse | null>(null);
  const [inspectLoading, setInspectLoading] = useState(false);

  // Forensics
  const [suspectFiles, setSuspectFiles] = useState<Array<{ name: string; size: number; content_b64: string }>>([]);
  const [forensicsLoading, setForensicsLoading] = useState(false);
  const [forensicsResult, setForensicsResult] = useState<ForensicsResponse | null>(null);

  const pushToast = useCallback((kind: ToastKind, text: string) => {
    const id = Date.now() + Math.random();
    setToasts((prev) => [...prev.slice(-3), { id, kind, text }]);
    window.setTimeout(() => {
      setToasts((prev) => prev.filter((x) => x.id !== id));
    }, 3400);
  }, []);

  useEffect(() => {
    document.documentElement.setAttribute('data-theme', theme);
  }, [theme]);

  const refreshOverview = useCallback(async () => {
    if (!hasToken()) return;
    setLoadingStatus(true);
    try {
      const st = await api.getStatus();
      setStatus(st);
      if (st.config_loaded) {
        const cfg = await api.getConfig();
        setConfigYAML(cfg.yaml);
      }
    } catch (e) {
      pushToast('error', `状态加载失败: ${(e as Error).message}`);
    } finally {
      setLoadingStatus(false);
    }
  }, [pushToast]);

  const refreshSeals = useCallback(async () => {
    if (!hasToken()) return;
    setSealsLoading(true);
    try {
      const res = await api.listSeals();
      setSeals(res.seals || []);
    } catch (e) {
      pushToast('error', `加载存证列表失败: ${(e as Error).message}`);
    } finally {
      setSealsLoading(false);
    }
  }, [pushToast]);

  const runLabPreview = useCallback(
    async (opts?: { img?: string; name?: string; sample?: boolean; strength?: number; jpeg?: number; crop?: number }) => {
      if (!hasToken()) return;
      setLabLoading(true);
      try {
        const res = await api.previewWatermark({
          image_b64: opts?.sample ? undefined : opts?.img ?? labImageB64,
          filename: opts?.name ?? labFilename,
          use_sample: opts?.sample ?? (!labImageB64 && !opts?.img),
          strength: opts?.strength ?? labStrength,
          jpeg_quality: opts?.jpeg ?? labJPEG,
          crop_offset: opts?.crop ?? labCrop,
        });
        setLabResult(res);
        if (res.skipped) {
          pushToast('warn', `贴图被 4 层防破坏闸保护跳过: ${res.guard_reason}`);
        } else {
          pushToast('ok', `水印预览完成 · PSNR ${res.psnr.toFixed(2)} dB`);
        }
      } catch (e) {
        pushToast('error', `水印预览失败: ${(e as Error).message}`);
      } finally {
        setLabLoading(false);
      }
    },
    [labCrop, labFilename, labImageB64, labJPEG, labStrength, pushToast],
  );

  useEffect(() => {
    if (!readyToken) return;
    void refreshOverview();
    void refreshSeals();
  }, [readyToken, refreshOverview, refreshSeals]);

  // Keyboard shortcuts 1-5 to switch tabs quickly (when not typing in input/textarea).
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const tag = (e.target as HTMLElement | null)?.tagName;
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return;
      const map: Record<string, Tab> = { '1': 'overview', '2': 'audit', '3': 'lab', '4': 'seals', '5': 'forensics' };
      if (map[e.key]) setTab(map[e.key]);
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);

  if (!readyToken) {
    return (
      <div style={{ minHeight: '100vh', display: 'grid', placeItems: 'center', padding: 24 }}>
        <div className="card" style={{ maxWidth: 440, width: '100%' }}>
          <div className="brand" style={{ padding: 0, marginBottom: 16 }}>
            <div className="brand-mark">
              <Shield size={18} />
            </div>
            <div>
              <div className="brand-title">GameSeal 本地控制台</div>
              <div className="brand-sub">127.0.0.1 回环安全隔离</div>
            </div>
          </div>
          <p style={{ fontSize: 13.5, color: 'var(--ink-secondary)', marginTop: 0 }}>
            请通过 <code>gameseal ui</code> 启动并打开终端打印的一次性安全链接（含 <code>#token=…</code>），或在下方手动粘贴本次会话令牌：
          </p>
          <div className="stack" style={{ gap: 10 }}>
            <input
              id="manual-token-input"
              className="input"
              placeholder="输入 32 位十六进制 Session Token"
              value={manualTokenInput}
              onChange={(e) => setManualTokenInput(e.target.value)}
            />
            <Button
              id="connect-token-btn"
              variant="primary"
              onClick={() => {
                if (!manualTokenInput.trim()) return;
                setManualToken(manualTokenInput);
                setReadyToken(true);
              }}
            >
              连接本地服务
            </Button>
          </div>
        </div>
      </div>
    );
  }

  const handleSaveConfig = async () => {
    setSavingConfig(true);
    try {
      await api.putConfig(configYAML);
      pushToast('ok', 'gameseal.yaml 校验通过并已保存');
      await refreshOverview();
    } catch (e) {
      pushToast('error', `配置校验失败: ${(e as Error).message}`);
    } finally {
      setSavingConfig(false);
    }
  };

  const handleStageApply = async () => {
    setStagingBusy('apply');
    setRestoreConflicts([]);
    try {
      const r = await api.stageApply();
      pushToast('ok', `注入成功 (${r.build_id}) · 贴图 ${r.protected_images} 张 · 金丝雀 ${r.canary_files} 份`);
      await Promise.all([refreshOverview(), refreshSeals()]);
    } catch (e) {
      pushToast('error', `Stage Apply 失败: ${(e as Error).message}`);
    } finally {
      setStagingBusy(null);
    }
  };

  const handleStageRestore = async (force = false) => {
    setStagingBusy('restore');
    try {
      const r = await api.stageRestore(force);
      setRestoreConflicts(r.conflicts || []);
      if (r.conflicts && r.conflicts.length > 0) {
        pushToast('warn', `检测到 ${r.conflicts.length} 个文件被手动修改，已保留现场防止覆盖`);
      } else if (r.was_dirty) {
        pushToast('ok', `源工程已 100% 幂等还原（恢复 ${r.restored} 个文件）`);
      } else {
        pushToast('info', '工作区已处于 CLEAN 状态，无需回滚');
      }
      await refreshOverview();
    } catch (e) {
      pushToast('error', `回滚失败: ${(e as Error).message}`);
    } finally {
      setStagingBusy(null);
    }
  };

  const handleRunAudit = async () => {
    setAuditLoading(true);
    try {
      const r = await api.runAudit(auditTarget, auditEngine);
      setAuditResult(r);
      if (r.blocking) {
        pushToast('error', `发现 ${r.report.high.length} 项高危泄漏，建议立即修复`);
      } else {
        pushToast('ok', `发版体检通过（${r.report.passed.length} 项通过，${r.report.warnings.length} 项建议）`);
      }
    } catch (e) {
      pushToast('error', `体检执行失败: ${(e as Error).message}`);
    } finally {
      setAuditLoading(false);
    }
  };

  const handleInspectSeal = async (file: string) => {
    setInspectLoading(true);
    try {
      const res = await api.inspectSeal(file);
      setSelectedSeal(res);
      pushToast('ok', `AEAD 解密验签通过 · ${res.build_id}`);
    } catch (e) {
      pushToast('error', `存证解密失败: ${(e as Error).message}`);
    } finally {
      setInspectLoading(false);
    }
  };

  const handleRunForensics = async () => {
    if (suspectFiles.length === 0) {
      pushToast('warn', '请先拖入或选择至少一个疑似抄袭文件');
      return;
    }
    setForensicsLoading(true);
    try {
      const res = await api.verifyForensics(suspectFiles.map(({ name, content_b64 }) => ({ name, content_b64 })));
      setForensicsResult(res);
      if (res.report.matched_files > 0) {
        pushToast('ok', `取证命中 ${res.report.matched_files} / ${res.report.total_files} 个文件！`);
      } else {
        pushToast('warn', '未在提交素材中命中当前项目私钥的盲水印或金丝雀');
      }
    } catch (e) {
      pushToast('error', `取证失败: ${(e as Error).message}`);
    } finally {
      setForensicsLoading(false);
    }
  };

  const handleDownloadHTMLReport = () => {
    if (!forensicsResult?.html_report) return;
    const blob = new Blob([forensicsResult.html_report], { type: 'text/html;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `gameseal-forensics-${Date.now()}.html`;
    a.click();
    URL.revokeObjectURL(url);
    pushToast('ok', '已导出独立离线 HTML 维权证据报告');
  };

  const navItems: Array<{ id: Tab; label: string; icon: React.ReactNode; key: string }> = [
    { id: 'overview', label: '总览与事务', icon: <Layers size={16} />, key: '1' },
    { id: 'audit', label: '发版体检', icon: <ShieldAlert size={16} />, key: '2' },
    { id: 'lab', label: '水印实验室', icon: <Sparkles size={16} />, key: '3' },
    { id: 'seals', label: '存证保险箱', icon: <FileLock2 size={16} />, key: '4' },
    { id: 'forensics', label: '维权取证', icon: <SearchCheck size={16} />, key: '5' },
  ];

  const metaByTab: Record<Tab, { title: string; desc: string }> = {
    overview: { title: '项目总览与 WAL 事务', desc: '源工程零污染控制中心：查看脱敏私钥指纹、Staging 状态机与 gameseal.yaml 实时配置。' },
    audit: { title: '发版前防解包体检', desc: '扫描构建产物中的调试符号、明文密钥、Mono 程序集与未加密 Godot .pck，阻断高危泄漏。' },
    lab: { title: '频域盲水印实验室', desc: '实时调节 8×8 DCT 嵌入参数，预览 PSNR、20 倍差异热力图以及 JPEG 压缩与非对齐裁剪攻击盲提取。' },
    seals: { title: '加密存证保险箱', desc: '浏览本地 evidence_*.seal 存证包，校验公开 SHA-256 指纹与 RFC 3161 令牌，并用本地私钥解密审阅明细。' },
    forensics: { title: '维权取证比对', desc: '批量拖入疑似抄袭贴图与被 AI 重命名字段的 JSON，执行无原图盲提取、Level 2 统计 p-value 计算并导出报告。' },
  };

  return (
    <div className="app-shell">
      <aside className="sidebar">
        <div className="brand">
          <div className="brand-mark">
            <Shield size={18} />
          </div>
          <div>
            <div className="brand-title">GameSeal</div>
            <div className="brand-sub">离线防护 · 零污染取证</div>
          </div>
        </div>

        <nav className="nav-list" aria-label="主导航">
          {navItems.map((item) => (
            <button
              key={item.id}
              id={`nav-${item.id}`}
              type="button"
              className="nav-item"
              data-active={tab === item.id ? 'true' : 'false'}
              onClick={() => {
                setTab(item.id);
                if (item.id === 'lab' && !labResult) void runLabPreview({ sample: true });
                if (item.id === 'seals') void refreshSeals();
              }}
            >
              {item.icon}
              <span>{item.label}</span>
              <span className="nav-kbd">{item.key}</span>
            </button>
          ))}
        </nav>

        <div className="sidebar-footer">
          <div className="row" style={{ justifyContent: 'space-between' }}>
            <span style={{ color: 'var(--ink-muted)', fontWeight: 600 }}>安全边界</span>
            <span className="badge badge-ok">
              <Lock size={11} /> 127.0.0.1
            </span>
          </div>
          <div style={{ color: 'var(--ink-secondary)', lineHeight: 1.45 }}>
            私钥仅留本地，API 严禁返回原文；全界面 100% 离线零 CDN。
          </div>
        </div>
      </aside>

      <main className="main-area">
        <header className="topbar">
          <div>
            <h1 className="page-title">{metaByTab[tab].title}</h1>
            <p className="page-desc">{metaByTab[tab].desc}</p>
          </div>
          <div className="topbar-actions">
            <Button
              id="refresh-btn"
              size="sm"
              loading={loadingStatus}
              icon={<RefreshCw size={14} />}
              onClick={() => {
                void refreshOverview();
                void refreshSeals();
                pushToast('info', '已刷新本地项目状态');
              }}
            >
              刷新
            </Button>
            <Button
              id="theme-toggle-btn"
              size="sm"
              className="icon-btn"
              title={theme === 'light' ? '切换到深色外观' : '切换到浅色外观'}
              aria-label="切换主题"
              onClick={() => {
                const next = theme === 'light' ? 'dark' : 'light';
                setTheme(next);
                pushToast('info', next === 'dark' ? '已切换至深色模式' : '已切换至浅色模式');
              }}
            >
              {theme === 'light' ? <Moon size={15} /> : <Sun size={15} />}
            </Button>
          </div>
        </header>

        {/* TAB 1: OVERVIEW & STAGING */}
        {tab === 'overview' && (
          <div className="stack view-enter">
            <div className="grid-4">
              <div className="metric-tile">
                <div className="metric-label">项目标识</div>
                <div className="metric-val">{status?.project_id || '未初始化'}</div>
                <div className="metric-sub">引擎：{status?.engine || '—'}</div>
              </div>
              <div className="metric-tile">
                <div className="metric-label">本地私钥（已脱敏）</div>
                <div style={{ marginTop: 8 }}>
                  {status?.key_fingerprint ? (
                    <CopyChip value={status.key_fingerprint} onCopied={(m) => pushToast('ok', m)} />
                  ) : (
                    <span className="badge badge-danger">未检测到私钥</span>
                  )}
                </div>
                <div className="metric-sub">原文永不离开本机</div>
              </div>
              <div className="metric-tile">
                <div className="metric-label">Staging WAL 状态</div>
                <div style={{ marginTop: 8 }}>
                  <span className={`badge ${status?.staging?.dirty ? 'badge-warn' : 'badge-ok'}`}>
                    {status?.staging?.dirty ? <AlertTriangle size={12} /> : <CheckCircle2 size={12} />}
                    {status?.staging?.state || 'CLEAN'}
                  </span>
                </div>
                <div className="metric-sub">{status?.staging?.dirty ? '构建窗口已加锁，支持一键回滚' : '源工程 100% 干净'}</div>
              </div>
              <div className="metric-tile">
                <div className="metric-label">本地加密存证</div>
                <div className="metric-val">{status?.seal_count ?? 0}</div>
                <div className="metric-sub">evidence_*.seal</div>
              </div>
            </div>

            <section className="card">
              <div className="card-header">
                <h2 className="card-title">
                  <ShieldCheck size={17} color="var(--accent)" /> WAL 事务控制（Stage → Build → Restore）
                </h2>
                <div className="row">
                  <Button
                    id="stage-apply-btn"
                    variant="primary"
                    loading={stagingBusy === 'apply'}
                    disabled={status?.staging?.dirty}
                    icon={<Play size={14} />}
                    onClick={handleStageApply}
                  >
                    执行 Stage Apply
                  </Button>
                  <Button
                    id="stage-restore-btn"
                    variant={status?.staging?.dirty ? 'danger' : 'default'}
                    loading={stagingBusy === 'restore'}
                    icon={<RotateCcw size={14} />}
                    onClick={() => handleStageRestore(false)}
                  >
                    一键安全回滚
                  </Button>
                </div>
              </div>

              <div className="wal-pipeline" aria-label="WAL 状态机">
                {WAL_STATES.map((st) => (
                  <div
                    key={st}
                    className="wal-step"
                    data-current={(status?.staging?.state || 'CLEAN') === st ? 'true' : 'false'}
                    data-clean={st === 'CLEAN' ? 'true' : 'false'}
                  >
                    {st}
                  </div>
                ))}
              </div>

              {restoreConflicts.length > 0 && (
                <div
                  style={{
                    marginTop: 14,
                    padding: 12,
                    borderRadius: 10,
                    background: 'var(--warn-soft)',
                    border: '1px solid rgba(217, 119, 6, 0.3)',
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'space-between',
                    gap: 12,
                  }}
                >
                  <div style={{ fontSize: 13 }}>
                    <strong>检测到人工修改冲突：</strong> {restoreConflicts.join(', ')}。默认已保留你的改动。
                  </div>
                  <Button size="sm" variant="danger" onClick={() => handleStageRestore(true)}>
                    强制覆盖还原
                  </Button>
                </div>
              )}
            </section>

            <section className="card">
              <div className="card-header">
                <h2 className="card-title">
                  <KeyRound size={17} color="var(--accent)" /> gameseal.yaml 配置编辑器（严格 Schema 校验）
                </h2>
                <Button
                  id="save-config-btn"
                  variant="primary"
                  size="sm"
                  loading={savingConfig}
                  icon={<Save size={14} />}
                  onClick={handleSaveConfig}
                >
                  校验并保存
                </Button>
              </div>
              <textarea
                id="config-yaml-editor"
                className="textarea textarea-code"
                value={configYAML}
                onChange={(e) => setConfigYAML(e.target.value)}
                placeholder="运行 gameseal init 后此处将显示 gameseal.yaml..."
                spellCheck={false}
              />
            </section>
          </div>
        )}

        {/* TAB 2: RELEASE AUDIT */}
        {tab === 'audit' && (
          <div className="stack view-enter">
            <section className="card">
              <div className="grid-3" style={{ alignItems: 'end' }}>
                <div>
                  <label className="field-label" htmlFor="audit-target-input">
                    扫描目标目录（相对工程或绝对路径）
                  </label>
                  <input
                    id="audit-target-input"
                    className="input"
                    value={auditTarget}
                    onChange={(e) => setAuditTarget(e.target.value)}
                    placeholder="例如: . 或 ./Build"
                  />
                </div>
                <div>
                  <label className="field-label" htmlFor="audit-engine-select">
                    引擎规则集
                  </label>
                  <select
                    id="audit-engine-select"
                    className="select"
                    value={auditEngine}
                    onChange={(e) => setAuditEngine(e.target.value)}
                  >
                    <option value="">自动检测</option>
                    <option value="unity">Unity (IL2CPP / Obfuz)</option>
                    <option value="godot">Godot (PCK / GDMaim)</option>
                    <option value="generic">Generic 通用规则</option>
                  </select>
                </div>
                <div>
                  <Button
                    id="run-audit-btn"
                    variant="primary"
                    loading={auditLoading}
                    icon={<ShieldAlert size={15} />}
                    onClick={handleRunAudit}
                    style={{ width: '100%' }}
                  >
                    立即执行发版体检
                  </Button>
                </div>
              </div>
            </section>

            {auditResult && (
              <>
                <div className="grid-3">
                  <div className="metric-tile">
                    <div className="metric-label">高危阻断（退出码 10）</div>
                    <div className="metric-val" style={{ color: auditResult.report.high.length ? 'var(--danger)' : 'var(--ok)' }}>
                      {auditResult.report.high.length}
                    </div>
                  </div>
                  <div className="metric-tile">
                    <div className="metric-label">加固建议告警</div>
                    <div className="metric-val" style={{ color: 'var(--warn)' }}>
                      {auditResult.report.warnings.length}
                    </div>
                  </div>
                  <div className="metric-tile">
                    <div className="metric-label">安全通过项</div>
                    <div className="metric-val" style={{ color: 'var(--ok)' }}>
                      {auditResult.report.passed.length}
                    </div>
                  </div>
                </div>

                {auditResult.report.high.length > 0 && (
                  <section className="card">
                    <div className="card-header">
                      <h2 className="card-title" style={{ color: 'var(--danger)' }}>
                        <XCircle size={17} /> 高危泄漏（发版阻断）
                      </h2>
                    </div>
                    <div className="stack" style={{ gap: 10 }}>
                      {auditResult.report.high.map((f, i) => (
                        <div key={i} className="list-item">
                          <div>
                            <div className="row" style={{ gap: 8 }}>
                              <span className="badge badge-danger">{f.rule_id}</span>
                              {f.path && <code style={{ fontSize: 12 }}>{f.path}</code>}
                            </div>
                            <div style={{ marginTop: 6, fontSize: 13.5 }}>{f.message}</div>
                            {f.remediation && (
                              <div style={{ marginTop: 4, fontSize: 12.5, color: 'var(--ink-secondary)' }}>建议：{f.remediation}</div>
                            )}
                          </div>
                        </div>
                      ))}
                    </div>
                  </section>
                )}

                {auditResult.report.warnings.length > 0 && (
                  <section className="card">
                    <div className="card-header">
                      <h2 className="card-title" style={{ color: 'var(--warn)' }}>
                        <AlertTriangle size={17} /> 安全告警
                      </h2>
                    </div>
                    <div className="stack" style={{ gap: 10 }}>
                      {auditResult.report.warnings.map((f, i) => (
                        <div key={i} className="list-item">
                          <div>
                            <div className="row" style={{ gap: 8 }}>
                              <span className="badge badge-warn">{f.rule_id}</span>
                              {f.path && <code style={{ fontSize: 12 }}>{f.path}</code>}
                            </div>
                            <div style={{ marginTop: 6, fontSize: 13.5 }}>{f.message}</div>
                          </div>
                        </div>
                      ))}
                    </div>
                  </section>
                )}

                <section className="card">
                  <div className="card-header">
                    <h2 className="card-title" style={{ color: 'var(--ok)' }}>
                      <CheckCircle2 size={17} /> 已通过安全检查
                    </h2>
                  </div>
                  <div className="stack" style={{ gap: 8 }}>
                    {auditResult.report.passed.map((f, i) => (
                      <div key={i} className="list-item">
                        <div className="row">
                          <span className="badge badge-ok">{f.rule_id}</span>
                          <span style={{ fontSize: 13.5 }}>{f.message}</span>
                        </div>
                      </div>
                    ))}
                  </div>
                </section>
              </>
            )}
          </div>
        )}

        {/* TAB 3: WATERMARK LAB */}
        {tab === 'lab' && (
          <div className="grid-2 view-enter" style={{ alignItems: 'start' }}>
            <section className="card stack">
              <div className="card-header" style={{ marginBottom: 0 }}>
                <h2 className="card-title">
                  <SlidersHorizontal size={17} color="var(--accent)" /> 参数调节与攻击模拟
                </h2>
                <Button
                  id="lab-sample-btn"
                  size="sm"
                  onClick={() => {
                    setLabImageB64(undefined);
                    setLabFilename('sample_albedo.png');
                    void runLabPreview({ sample: true });
                  }}
                >
                  内置样本贴图
                </Button>
              </div>

              <Dropzone
                accept="image/png,image/jpeg,image/webp"
                title="拖入测试贴图（PNG / JPG / WebP）"
                subtitle={`当前测试图：${labFilename}（自动检验 4 层防破坏闸）`}
                onFiles={async (files) => {
                  const file = files[0];
                  const b64 = await readFileAsBase64(file);
                  setLabImageB64(b64);
                  setLabFilename(file.name);
                  await runLabPreview({ img: b64, name: file.name, sample: false });
                }}
              />

              <div>
                <div className="field-label">
                  <span>DCT 嵌入强度（Strength）</span>
                  <span style={{ fontFamily: 'var(--font-mono)' }}>{labStrength}</span>
                </div>
                <input
                  id="lab-strength-slider"
                  type="range"
                  className="range"
                  min={8}
                  max={28}
                  step={1}
                  value={labStrength}
                  onChange={(e) => setLabStrength(Number(e.target.value))}
                />
              </div>

              <div>
                <div className="field-label">
                  <span>模拟 JPEG 压缩质量（Quality）</span>
                  <span style={{ fontFamily: 'var(--font-mono)' }}>Q{labJPEG}</span>
                </div>
                <input
                  id="lab-jpeg-slider"
                  type="range"
                  className="range"
                  min={60}
                  max={95}
                  step={5}
                  value={labJPEG}
                  onChange={(e) => setLabJPEG(Number(e.target.value))}
                />
              </div>

              <div>
                <div className="field-label">
                  <span>模拟非 8 像素对齐裁剪偏移</span>
                  <span style={{ fontFamily: 'var(--font-mono)' }}>{labCrop}px</span>
                </div>
                <input
                  id="lab-crop-slider"
                  type="range"
                  className="range"
                  min={3}
                  max={45}
                  step={2}
                  value={labCrop}
                  onChange={(e) => setLabCrop(Number(e.target.value))}
                />
              </div>

              <Button
                id="lab-run-btn"
                variant="primary"
                loading={labLoading}
                icon={<Sparkles size={15} />}
                onClick={() => runLabPreview()}
              >
                重新渲染水印、20× 热力图与攻击提取
              </Button>

              {labResult && !labResult.skipped && (
                <div className="stack" style={{ gap: 8 }}>
                  <div className="list-item">
                    <span>画质保底 PSNR</span>
                    <span className={`badge ${labResult.psnr >= 38 ? 'badge-ok' : 'badge-warn'}`}>
                      {labResult.psnr.toFixed(2)} dB · {labResult.blocks_used} 块
                    </span>
                  </div>
                  <div className="list-item">
                    <span>原图盲提取</span>
                    <span className={`badge ${labResult.clean_extract?.matched ? 'badge-ok' : 'badge-danger'}`}>
                      {labResult.clean_extract?.matched
                        ? `命中 (${Math.round((labResult.clean_extract.confidence || 0) * 100)}%)`
                        : '未命中'}
                    </span>
                  </div>
                  <div className="list-item">
                    <span>模拟 JPEG Q{labResult.jpeg_attack?.quality} 压缩攻击</span>
                    <span className={`badge ${labResult.jpeg_attack?.result?.matched ? 'badge-ok' : 'badge-danger'}`}>
                      {labResult.jpeg_attack?.result?.matched
                        ? `抗压命中 (RS 纠错 ${labResult.jpeg_attack.result.ecc_fixed}B)`
                        : '未命中'}
                    </span>
                  </div>
                  <div className="list-item">
                    <span>非对齐裁剪 ({labResult.crop_attack?.offset_x}px 偏移)</span>
                    <span className={`badge ${labResult.crop_attack?.result?.matched ? 'badge-ok' : 'badge-danger'}`}>
                      {labResult.crop_attack?.result?.matched
                        ? `64相位命中 (φ=${labResult.crop_attack.result.phase_x},${labResult.crop_attack.result.phase_y})`
                        : '未命中'}
                    </span>
                  </div>
                </div>
              )}
            </section>

            <section className="card stack">
              <div className="card-header" style={{ marginBottom: 0 }}>
                <h2 className="card-title">视觉检验与 20× 差异热力图</h2>
                <SegmentedControl
                  value={labView}
                  onChange={setLabView}
                  options={[
                    { value: 'compare_heat', label: '原图 / 热力图' },
                    { value: 'compare_wm', label: '原图 / 水印图' },
                    { value: 'heatmap', label: '纯热力图' },
                  ]}
                />
              </div>

              {labResult?.skipped ? (
                <div style={{ padding: 28, textAlign: 'center', color: 'var(--warn)' }}>
                  <AlertTriangle size={28} style={{ marginBottom: 8 }} />
                  <div style={{ fontWeight: 600 }}>已触发游戏贴图 4 层防破坏闸</div>
                  <div style={{ fontSize: 13, marginTop: 4 }}>原因：{labResult.guard_reason}（原图已零修改透传）</div>
                </div>
              ) : labResult?.watermarked_png_b64 && labResult?.heatmap_png_b64 ? (
                <>
                  {labView === 'compare_heat' && (
                    <ImageComparator
                      leftSrc={labResult.original_png_b64}
                      rightSrc={labResult.heatmap_png_b64}
                      leftLabel="原始贴图"
                      rightLabel="20× 差异热力图"
                    />
                  )}
                  {labView === 'compare_wm' && (
                    <ImageComparator
                      leftSrc={labResult.original_png_b64}
                      rightSrc={labResult.watermarked_png_b64}
                      leftLabel="原始贴图"
                      rightLabel={`水印贴图 (${labResult.psnr.toFixed(1)} dB)`}
                    />
                  )}
                  {labView === 'heatmap' && (
                    <div className="compare-frame" style={{ cursor: 'default' }}>
                      <img src={labResult.heatmap_png_b64} alt="20倍差异热力图" className="compare-img" />
                      <span className="compare-tag" style={{ left: 10 }}>
                        20× 放大差异热力图（Alpha 透明区与平滑区自动跳过）
                      </span>
                    </div>
                  )}
                </>
              ) : (
                <div style={{ padding: 48, textAlign: 'center', color: 'var(--ink-muted)' }}>
                  点击「内置样本贴图」或拖入贴图即可启动实时水印实验室
                </div>
              )}
            </section>
          </div>
        )}

        {/* TAB 4: EVIDENCE SEALS */}
        {tab === 'seals' && (
          <div className="grid-2 view-enter" style={{ alignItems: 'start' }}>
            <section className="card">
              <div className="card-header">
                <h2 className="card-title">本地存证包列表 ({seals.length})</h2>
                <Button size="sm" loading={sealsLoading} icon={<RefreshCw size={13} />} onClick={refreshSeals}>
                  刷新
                </Button>
              </div>
              {seals.length === 0 ? (
                <div style={{ padding: 28, textAlign: 'center', color: 'var(--ink-muted)', fontSize: 13.5 }}>
                  暂无 <code>evidence_*.seal</code>。在「总览与事务」执行一次 <code>Stage Apply</code> 即可生成。
                </div>
              ) : (
                <div className="stack" style={{ gap: 10 }}>
                  {seals.map((s) => (
                    <div
                      key={s.file}
                      className="list-item list-item-clickable"
                      data-selected={selectedSeal?.file === s.file ? 'true' : 'false'}
                      onClick={() => handleInspectSeal(s.file)}
                    >
                      <div style={{ minWidth: 0, flex: 1 }}>
                        <div className="row" style={{ gap: 8 }}>
                          <strong style={{ fontSize: 13.5 }}>{s.build_id}</strong>
                          <span className={`badge ${s.public_ok ? 'badge-ok' : 'badge-danger'}`}>
                            {s.public_ok ? 'SHA-256 完整' : '完整性异常'}
                          </span>
                          {s.has_rfc3161 && <span className="badge badge-accent">RFC 3161</span>}
                        </div>
                        <div style={{ fontSize: 12, color: 'var(--ink-muted)', marginTop: 4 }}>{s.created_at}</div>
                        <div style={{ marginTop: 8 }}>
                          <CopyChip
                            value={s.seal_sha256}
                            display={`sha256:${s.seal_sha256.slice(0, 18)}…`}
                            onCopied={(m) => pushToast('ok', m)}
                          />
                        </div>
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </section>

            <section className="card">
              <div className="card-header">
                <h2 className="card-title">AEAD 解密明细</h2>
                {inspectLoading && <span className="badge badge-accent">解密校验中…</span>}
              </div>
              {!selectedSeal ? (
                <div style={{ padding: 36, textAlign: 'center', color: 'var(--ink-muted)', fontSize: 13.5 }}>
                  点击左侧任意存证包，使用本地 <code>K_seal</code> 执行 AES-256-GCM AAD 验签与解密审阅。
                </div>
              ) : (
                <div className="stack" style={{ gap: 12 }}>
                  <div className="row" style={{ justifyContent: 'space-between' }}>
                    <span className="badge badge-ok">AEAD 头部与时间绑定验证通过</span>
                    <span style={{ fontSize: 12, fontFamily: 'var(--font-mono)', color: 'var(--ink-muted)' }}>
                      build_tag={selectedSeal.payload.build_tag}
                    </span>
                  </div>
                  <table className="data-table">
                    <thead>
                      <tr>
                        <th>资产路径</th>
                        <th>Tag</th>
                        <th>PSNR</th>
                        <th>引擎</th>
                      </tr>
                    </thead>
                    <tbody>
                      {(selectedSeal.payload.assets || []).map((a, idx) => (
                        <tr key={idx}>
                          <td style={{ fontFamily: 'var(--font-mono)', fontSize: 12 }}>{a.rel_path}</td>
                          <td>#{a.asset_tag}</td>
                          <td>{a.psnr ? `${a.psnr.toFixed(1)} dB` : '—'}</td>
                          <td>
                            <span className="badge badge-neutral">{a.provider}</span>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                  {selectedSeal.payload.canaries && selectedSeal.payload.canaries.length > 0 && (
                    <div style={{ fontSize: 12.5, color: 'var(--ink-secondary)' }}>
                      已封存 <strong>{selectedSeal.payload.canaries.length}</strong> 条 JSON 受控尾数记录，用于抗 AI 改写字段的 Level 2 无键名统计举证。
                    </div>
                  )}
                </div>
              )}
            </section>
          </div>
        )}

        {/* TAB 5: FORENSICS VERIFY */}
        {tab === 'forensics' && (
          <div className="stack view-enter">
            <section className="card stack">
              <Dropzone
                accept="image/png,image/jpeg,image/webp,application/json,.json"
                multiple
                title="批量拖入疑似抄袭素材（支持重命名贴图、裁剪截图与被 AI 改键名的 JSON）"
                subtitle="支持 PNG / JPG / WebP / JSON · 所有提取与比对均在本机离线完成"
                onFiles={async (files) => {
                  const loaded = await Promise.all(
                    files.map(async (f) => ({
                      name: f.name,
                      size: f.size,
                      content_b64: await readFileAsBase64(f),
                    })),
                  );
                  setSuspectFiles((prev) => [...prev, ...loaded]);
                  pushToast('info', `已加入 ${loaded.length} 个待核验素材`);
                }}
              />

              {suspectFiles.length > 0 && (
                <div className="row" style={{ justifyContent: 'space-between' }}>
                  <div className="row" style={{ gap: 6 }}>
                    {suspectFiles.map((f, idx) => (
                      <span key={idx} className="badge badge-neutral">
                        {f.name}
                      </span>
                    ))}
                  </div>
                  <div className="row">
                    <Button size="sm" variant="ghost" onClick={() => { setSuspectFiles([]); setForensicsResult(null); }}>
                      清空
                    </Button>
                    <Button
                      id="run-forensics-btn"
                      variant="primary"
                      loading={forensicsLoading}
                      icon={<SearchCheck size={15} />}
                      onClick={handleRunForensics}
                    >
                      开始盲提取与取证比对
                    </Button>
                  </div>
                </div>
              )}
            </section>

            {forensicsResult && (
              <section className="card">
                <div className="card-header">
                  <h2 className="card-title">
                    取证结果：{forensicsResult.report.matched_files} / {forensicsResult.report.total_files} 命中（已关联{' '}
                    {forensicsResult.report.seals_loaded} 份存证）
                  </h2>
                  <Button
                    id="export-html-report-btn"
                    variant="primary"
                    size="sm"
                    icon={<Download size={14} />}
                    onClick={handleDownloadHTMLReport}
                  >
                    导出离线 HTML 维权报告
                  </Button>
                </div>

                <table className="data-table">
                  <thead>
                    <tr>
                      <th>疑似文件</th>
                      <th>检测通道</th>
                      <th>判定</th>
                      <th>证据链明细</th>
                    </tr>
                  </thead>
                  <tbody>
                    {forensicsResult.report.results.map((r, i) => (
                      <tr key={i}>
                        <td style={{ fontFamily: 'var(--font-mono)', fontSize: 12.5 }}>{r.path}</td>
                        <td>
                          <span className="badge badge-neutral">
                            {r.kind} · {r.mode}
                          </span>
                        </td>
                        <td>
                          {r.matched ? (
                            <span className="badge badge-ok">高置信命中</span>
                          ) : (
                            <span className="badge badge-neutral">未命中</span>
                          )}
                        </td>
                        <td style={{ fontSize: 12.5 }}>
                          {r.matched ? (
                            <div className="stack" style={{ gap: 4 }}>
                              {r.payload && (
                                <span>
                                  build_tag=<code>{r.payload.build_tag}</code> · asset_tag=<code>{r.payload.asset_tag}</code>
                                </span>
                              )}
                              {r.p_value !== undefined && r.p_value > 0 && (
                                <span>
                                  二项巧合概率 p = <code>{r.p_value.toExponential(2)}</code>（{r.matched_tails}/{r.total_candidates} 尾数命中）
                                </span>
                              )}
                              {r.original_asset && (
                                <span>
                                  原资产：<code>{r.original_asset}</code>（批次 <code>{r.build_id}</code>）
                                </span>
                              )}
                              {r.seal_sha256 && (
                                <CopyChip
                                  value={r.seal_sha256}
                                  display={`seal:${r.seal_sha256.slice(0, 16)}…`}
                                  onCopied={(m) => pushToast('ok', m)}
                                />
                              )}
                            </div>
                          ) : (
                            <span style={{ color: 'var(--ink-muted)' }}>—</span>
                          )}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </section>
            )}
          </div>
        )}
      </main>

      <ToastHost toasts={toasts} onDismiss={(id) => setToasts((prev) => prev.filter((x) => x.id !== id))} />
    </div>
  );
}
