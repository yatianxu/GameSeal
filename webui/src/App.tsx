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
  Languages,
  ScrollText,
  Trash2,
  Copy,
  Rocket,
} from 'lucide-react';
import {
  api,
  hasToken,
  initSessionToken,
  setManualToken,
  type AuditResponse,
  type ForensicsResponse,
  type LabPreviewResponse,
  type LogEntry,
  type SealInspectResponse,
  type SealSummary,
  type StatusResponse,
} from './api';
import {
  Button,
  CopyChip,
  Dropzone,
  ImageComparator,
  SegmentedControl,
  ToastHost,
  type ToastItem,
  type ToastKind,
} from './components/ui';
import { useI18n } from './i18n';

type Tab = 'overview' | 'audit' | 'lab' | 'seals' | 'forensics' | 'logs';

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
  const { locale, toggleLocale, t } = useI18n();
  const [readyToken, setReadyToken] = useState(() => Boolean(initSessionToken()));
  const [manualTokenInput, setManualTokenInput] = useState('');
  const [theme, setTheme] = useState<'light' | 'dark'>('light');
  const [tab, setTab] = useState<Tab>('overview');
  const [toasts, setToasts] = useState<ToastItem[]>([]);

  // Overview, Quick Init & Config
  const [status, setStatus] = useState<StatusResponse | null>(null);
  const [initProjectID, setInitProjectID] = useState('');
  const [initEngine, setInitEngine] = useState('unity');
  const [initLoading, setInitLoading] = useState(false);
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

  // Startup & Error Logs
  const [logEntries, setLogEntries] = useState<LogEntry[]>([]);
  const [logFile, setLogFile] = useState('');
  const [logsLoading, setLogsLoading] = useState(false);
  const [logFilter, setLogFilter] = useState<'all' | 'errors'>('all');

  const pushToast = useCallback((kind: ToastKind, text: string) => {
    const id = Date.now() + Math.random();
    setToasts((prev) => [...prev.slice(-3), { id, kind, text }]);
    window.setTimeout(() => {
      setToasts((prev) => prev.filter((x) => x.id !== id));
    }, 3800);
  }, []);

  const handleUnavailable = useCallback(
    (reason: string) => {
      pushToast('warn', reason);
    },
    [pushToast],
  );

  useEffect(() => {
    document.documentElement.setAttribute('data-theme', theme);
  }, [theme]);

  // Capture uncaught frontend errors into the server persistent log file.
  useEffect(() => {
    if (!readyToken) return;
    const onErr = (ev: ErrorEvent) => {
      void api.reportClientLog('error', ev.message || 'Unhandled UI error', `${ev.filename}:${ev.lineno}`);
    };
    const onRej = (ev: PromiseRejectionEvent) => {
      void api.reportClientLog('error', 'Unhandled promise rejection', String(ev.reason || ''));
    };
    window.addEventListener('error', onErr);
    window.addEventListener('unhandledrejection', onRej);
    return () => {
      window.removeEventListener('error', onErr);
      window.removeEventListener('unhandledrejection', onRej);
    };
  }, [readyToken]);

  const refreshLogs = useCallback(async () => {
    if (!hasToken()) return;
    setLogsLoading(true);
    try {
      const res = await api.getLogs();
      setLogEntries(res.entries || []);
      setLogFile(res.log_file || '');
    } catch (e) {
      pushToast('error', t('logs.toastLoadFail', { err: (e as Error).message }));
    } finally {
      setLogsLoading(false);
    }
  }, [pushToast, t]);

  const refreshOverview = useCallback(async () => {
    if (!hasToken()) return;
    setLoadingStatus(true);
    try {
      const st = await api.getStatus();
      setStatus(st);
      if (st.log_file) setLogFile(st.log_file);
      if (st.config_loaded) {
        const cfg = await api.getConfig();
        setConfigYAML(cfg.yaml);
      } else {
        setConfigYAML('');
      }
    } catch (e) {
      pushToast('error', t('status.loadFail', { err: (e as Error).message }));
    } finally {
      setLoadingStatus(false);
    }
  }, [pushToast, t]);

  const refreshSeals = useCallback(async () => {
    if (!hasToken()) return;
    setSealsLoading(true);
    try {
      const res = await api.listSeals();
      setSeals(res.seals || []);
    } catch (e) {
      pushToast('error', t('seals.toastListFail', { err: (e as Error).message }));
    } finally {
      setSealsLoading(false);
    }
  }, [pushToast, t]);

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
          pushToast('warn', t('lab.toastSkipped', { reason: res.guard_reason || '' }));
        } else {
          pushToast('ok', t('lab.toastOk', { psnr: res.psnr.toFixed(2) }));
        }
      } catch (e) {
        pushToast('error', t('lab.toastFailed', { err: (e as Error).message }));
      } finally {
        setLabLoading(false);
        void refreshLogs();
      }
    },
    [labCrop, labFilename, labImageB64, labJPEG, labStrength, pushToast, refreshLogs, t],
  );

  useEffect(() => {
    if (!readyToken) return;
    void refreshOverview();
    void refreshSeals();
    void refreshLogs();
  }, [readyToken, refreshOverview, refreshSeals, refreshLogs]);

  // Keyboard shortcuts 1-6 to switch tabs quickly (when not typing in inputs).
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const tag = (e.target as HTMLElement | null)?.tagName;
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return;
      const map: Record<string, Tab> = {
        '1': 'overview',
        '2': 'audit',
        '3': 'lab',
        '4': 'seals',
        '5': 'forensics',
        '6': 'logs',
      };
      if (map[e.key]) setTab(map[e.key]);
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);

  const handleToggleLanguage = () => {
    const next = toggleLocale();
    // Show confirmation in the newly selected language immediately.
    pushToast('info', next === 'zh-CN' ? '界面语言已切换为简体中文' : 'Interface language switched to English');
  };

  if (!readyToken) {
    const tokenEmptyReason = !manualTokenInput.trim() ? t('token.emptyReason') : undefined;
    return (
      <div style={{ minHeight: '100vh', display: 'grid', placeItems: 'center', padding: 24 }}>
        <div className="card" style={{ maxWidth: 460, width: '100%' }}>
          <div className="row" style={{ justifyContent: 'space-between', marginBottom: 16 }}>
            <div className="brand" style={{ padding: 0 }}>
              <div className="brand-mark">
                <Shield size={18} />
              </div>
              <div>
                <div className="brand-title">{t('brand.console')}</div>
                <div className="brand-sub">{t('brand.loopback')}</div>
              </div>
            </div>
            <Button id="token-lang-btn" size="sm" icon={<Languages size={14} />} onClick={handleToggleLanguage}>
              {locale === 'zh-CN' ? 'EN' : '中文'}
            </Button>
          </div>
          <p style={{ fontSize: 13.5, color: 'var(--ink-secondary)', marginTop: 0 }}>{t('token.desc')}</p>
          <div className="stack" style={{ gap: 10 }}>
            <input
              id="manual-token-input"
              className="input"
              placeholder={t('token.placeholder')}
              value={manualTokenInput}
              onChange={(e) => setManualTokenInput(e.target.value)}
            />
            <Button
              id="connect-token-btn"
              variant="primary"
              disabledReason={tokenEmptyReason}
              onUnavailableClick={handleUnavailable}
              onClick={() => {
                setManualToken(manualTokenInput);
                setReadyToken(true);
              }}
            >
              {t('token.connect')}
            </Button>
          </div>
        </div>
        <ToastHost
          toasts={toasts}
          dismissHint={t('toast.dismissHint')}
          onDismiss={(id) => setToasts((prev) => prev.filter((x) => x.id !== id))}
        />
      </div>
    );
  }

  const handleQuickInit = async () => {
    setInitLoading(true);
    try {
      const r = await api.initProject(initProjectID.trim(), initEngine);
      pushToast('ok', t('overview.initSuccess', { fp: r.key_fingerprint }));
      await Promise.all([refreshOverview(), refreshLogs()]);
    } catch (e) {
      pushToast('error', t('overview.initFailed', { err: (e as Error).message }));
      void refreshLogs();
    } finally {
      setInitLoading(false);
    }
  };

  const handleSaveConfig = async () => {
    setSavingConfig(true);
    try {
      await api.putConfig(configYAML);
      pushToast('ok', t('config.saveOk'));
      await Promise.all([refreshOverview(), refreshLogs()]);
    } catch (e) {
      pushToast('error', t('config.saveFailed', { err: (e as Error).message }));
      void refreshLogs();
    } finally {
      setSavingConfig(false);
    }
  };

  const handleStageApply = async () => {
    setStagingBusy('apply');
    setRestoreConflicts([]);
    try {
      const r = await api.stageApply();
      pushToast(
        'ok',
        t('wal.applyOk', { buildId: r.build_id, images: r.protected_images, canaries: r.canary_files }),
      );
      await Promise.all([refreshOverview(), refreshSeals(), refreshLogs()]);
    } catch (e) {
      pushToast('error', t('wal.applyFailed', { err: (e as Error).message }));
      void refreshLogs();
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
        pushToast('warn', t('wal.restoreConflict', { count: r.conflicts.length }));
      } else if (r.was_dirty) {
        pushToast('ok', t('wal.restoreOk', { count: r.restored }));
      } else {
        pushToast('info', t('wal.restoreAlreadyClean'));
      }
      await Promise.all([refreshOverview(), refreshLogs()]);
    } catch (e) {
      pushToast('error', t('wal.restoreFailed', { err: (e as Error).message }));
      void refreshLogs();
    } finally {
      setStagingBusy(null);
    }
  };

  const handleRunAudit = async () => {
    setAuditLoading(true);
    try {
      const r = await api.runAudit(auditTarget.trim(), auditEngine);
      setAuditResult(r);
      if (r.blocking) {
        pushToast('error', t('audit.toastBlocked', { count: r.report.high.length }));
      } else {
        pushToast('ok', t('audit.toastPassed', { passed: r.report.passed.length, warnings: r.report.warnings.length }));
      }
      void refreshLogs();
    } catch (e) {
      pushToast('error', t('audit.toastFailed', { err: (e as Error).message }));
      void refreshLogs();
    } finally {
      setAuditLoading(false);
    }
  };

  const handleInspectSeal = async (file: string) => {
    setInspectLoading(true);
    try {
      const res = await api.inspectSeal(file);
      setSelectedSeal(res);
      pushToast('ok', t('seals.toastInspectOk', { buildId: res.build_id }));
      void refreshLogs();
    } catch (e) {
      pushToast('error', t('seals.toastInspectFail', { err: (e as Error).message }));
      void refreshLogs();
    } finally {
      setInspectLoading(false);
    }
  };

  const handleRunForensics = async () => {
    setForensicsLoading(true);
    try {
      const res = await api.verifyForensics(suspectFiles.map(({ name, content_b64 }) => ({ name, content_b64 })));
      setForensicsResult(res);
      if (res.report.matched_files > 0) {
        pushToast('ok', t('forensics.toastHit', { matched: res.report.matched_files, total: res.report.total_files }));
      } else {
        pushToast('warn', t('forensics.toastNoHit'));
      }
      void refreshLogs();
    } catch (e) {
      pushToast('error', t('forensics.toastFail', { err: (e as Error).message }));
      void refreshLogs();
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
    pushToast('ok', t('forensics.toastExported'));
  };

  const handleClearLogs = async () => {
    await api.clearLogs();
    pushToast('info', t('logs.toastCleared'));
    await refreshLogs();
  };

  const handleCopyAllLogs = async () => {
    const text = logEntries
      .map((e) => `[${e.time}] [${e.level.toUpperCase()}] [${e.source}] ${e.message}${e.detail ? ' | ' + e.detail : ''}`)
      .join('\n');
    try {
      await navigator.clipboard.writeText(text);
      pushToast('ok', t('toast.copied'));
    } catch {
      pushToast('warn', t('toast.copyFailed'));
    }
  };

  // Explicit disabledReason calculations so EVERY unavailable button tells the user WHY.
  const isInitialized = Boolean(status?.config_loaded && status?.key_configured);
  const isDirty = Boolean(status?.staging?.dirty);

  const initDisabledReason =
    initProjectID.trim().length < 3 ? t('overview.initDisabledEmpty') : undefined;

  const stageApplyDisabledReason = !isInitialized
    ? t('wal.applyDisabledNoInit')
    : isDirty
      ? t('wal.applyDisabledDirty', { state: status?.staging?.state || 'APPLIED' })
      : undefined;

  const stageRestoreDisabledReason = !isDirty ? t('wal.restoreDisabledClean') : undefined;

  const saveConfigDisabledReason = !status?.config_loaded
    ? t('config.disabledNoInit')
    : !configYAML.trim()
      ? t('config.disabledEmpty')
      : undefined;

  const auditDisabledReason = !auditTarget.trim() ? t('audit.disabledNoTarget') : undefined;

  const forensicsRunDisabledReason = !isInitialized
    ? t('forensics.disabledNoInit')
    : suspectFiles.length === 0
      ? t('forensics.disabledNoFiles')
      : undefined;

  const forensicsClearDisabledReason =
    suspectFiles.length === 0 && !forensicsResult ? t('forensics.disabledClearEmpty') : undefined;

  const forensicsExportDisabledReason = !forensicsResult?.html_report ? t('forensics.exportDisabled') : undefined;

  const warnErrorCount = logEntries.filter((e) => e.level === 'warn' || e.level === 'error').length;
  const visibleLogs =
    logFilter === 'errors' ? logEntries.filter((e) => e.level === 'warn' || e.level === 'error') : logEntries;

  const navItems: Array<{ id: Tab; label: string; icon: React.ReactNode; key: string; badge?: number }> = [
    { id: 'overview', label: t('nav.overview'), icon: <Layers size={16} />, key: '1' },
    { id: 'audit', label: t('nav.audit'), icon: <ShieldAlert size={16} />, key: '2' },
    { id: 'lab', label: t('nav.lab'), icon: <Sparkles size={16} />, key: '3' },
    { id: 'seals', label: t('nav.seals'), icon: <FileLock2 size={16} />, key: '4' },
    { id: 'forensics', label: t('nav.forensics'), icon: <SearchCheck size={16} />, key: '5' },
    { id: 'logs', label: t('nav.logs'), icon: <ScrollText size={16} />, key: '6', badge: warnErrorCount },
  ];

  const metaByTab: Record<Tab, { title: string; desc: string }> = {
    overview: { title: t('page.overview.title'), desc: t('page.overview.desc') },
    audit: { title: t('page.audit.title'), desc: t('page.audit.desc') },
    lab: { title: t('page.lab.title'), desc: t('page.lab.desc') },
    seals: { title: t('page.seals.title'), desc: t('page.seals.desc') },
    forensics: { title: t('page.forensics.title'), desc: t('page.forensics.desc') },
    logs: { title: t('page.logs.title'), desc: t('page.logs.desc') },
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
            <div className="brand-sub">{t('brand.subtitle')}</div>
          </div>
        </div>

        <nav className="nav-list" aria-label={t('nav.aria')}>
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
                if (item.id === 'logs') void refreshLogs();
              }}
            >
              {item.icon}
              <span>{item.label}</span>
              {item.badge && item.badge > 0 ? (
                <span className="nav-badge">{item.badge}</span>
              ) : (
                <span className="nav-kbd">{item.key}</span>
              )}
            </button>
          ))}
        </nav>

        <div className="sidebar-footer">
          <div className="row" style={{ justifyContent: 'space-between' }}>
            <span style={{ color: 'var(--ink-muted)', fontWeight: 600 }}>{t('sidebar.securityTitle')}</span>
            <span className="badge badge-ok">
              <Lock size={11} /> 127.0.0.1
            </span>
          </div>
          <div style={{ color: 'var(--ink-secondary)', lineHeight: 1.45 }}>{t('sidebar.securityNote')}</div>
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
              id="lang-toggle-btn"
              size="sm"
              title={t('action.langSwitch')}
              icon={<Languages size={14} />}
              onClick={handleToggleLanguage}
            >
              {locale === 'zh-CN' ? 'EN' : '中文'}
            </Button>
            <Button
              id="refresh-btn"
              size="sm"
              loading={loadingStatus}
              icon={<RefreshCw size={14} />}
              onClick={() => {
                void refreshOverview();
                void refreshSeals();
                void refreshLogs();
                pushToast('info', t('toast.refreshed'));
              }}
            >
              {t('action.refresh')}
            </Button>
            <Button
              id="theme-toggle-btn"
              size="sm"
              className="icon-btn"
              title={theme === 'light' ? t('action.themeToDark') : t('action.themeToLight')}
              aria-label={theme === 'light' ? t('action.themeToDark') : t('action.themeToLight')}
              onClick={() => {
                const next = theme === 'light' ? 'dark' : 'light';
                setTheme(next);
                pushToast('info', next === 'dark' ? t('toast.themeDark') : t('toast.themeLight'));
              }}
            >
              {theme === 'light' ? <Moon size={15} /> : <Sun size={15} />}
            </Button>
          </div>
        </header>

        {/* TAB 1: OVERVIEW & STAGING */}
        {tab === 'overview' && (
          <div className="stack view-enter">
            {status && !status.config_loaded && (
              <section className="card" style={{ borderColor: 'var(--accent)' }}>
                <div className="card-header" style={{ marginBottom: 8 }}>
                  <h2 className="card-title">
                    <Rocket size={17} color="var(--accent)" /> {t('overview.initBannerTitle')}
                  </h2>
                </div>
                <p style={{ margin: '0 0 12px', fontSize: 13.5, color: 'var(--ink-secondary)' }}>
                  {t('overview.initBannerDesc')}
                </p>
                <div className="grid-3" style={{ alignItems: 'end' }}>
                  <div>
                    <input
                      id="quick-init-id"
                      className="input"
                      placeholder={t('overview.initProjectPlaceholder')}
                      value={initProjectID}
                      onChange={(e) => setInitProjectID(e.target.value)}
                    />
                  </div>
                  <div>
                    <select
                      id="quick-init-engine"
                      className="select"
                      value={initEngine}
                      onChange={(e) => setInitEngine(e.target.value)}
                    >
                      <option value="unity">Unity</option>
                      <option value="godot">Godot</option>
                      <option value="generic">Generic</option>
                    </select>
                  </div>
                  <div>
                    <Button
                      id="quick-init-btn"
                      variant="primary"
                      loading={initLoading}
                      disabledReason={initDisabledReason}
                      onUnavailableClick={handleUnavailable}
                      icon={<Rocket size={14} />}
                      onClick={handleQuickInit}
                      style={{ width: '100%' }}
                    >
                      {t('overview.initBtn')}
                    </Button>
                  </div>
                </div>
              </section>
            )}

            <div className="grid-4">
              <div className="metric-tile">
                <div className="metric-label">{t('overview.projectId')}</div>
                <div className="metric-val">{status?.project_id || t('overview.uninitialized')}</div>
                <div className="metric-sub">{t('overview.engine', { engine: status?.engine || '—' })}</div>
              </div>
              <div className="metric-tile">
                <div className="metric-label">{t('overview.keyLabel')}</div>
                <div style={{ marginTop: 8 }}>
                  {status?.key_fingerprint ? (
                    <CopyChip
                      value={status.key_fingerprint}
                      copiedMsg={t('toast.copied')}
                      copyFailedMsg={t('toast.copyFailed')}
                      onCopied={(m) => pushToast('ok', m)}
                    />
                  ) : (
                    <span className="badge badge-danger">{t('overview.keyMissing')}</span>
                  )}
                </div>
                <div className="metric-sub">{t('overview.keyHint')}</div>
              </div>
              <div className="metric-tile">
                <div className="metric-label">{t('overview.walLabel')}</div>
                <div style={{ marginTop: 8 }}>
                  <span className={`badge ${isDirty ? 'badge-warn' : 'badge-ok'}`}>
                    {isDirty ? <AlertTriangle size={12} /> : <CheckCircle2 size={12} />}
                    {status?.staging?.state || 'CLEAN'}
                  </span>
                </div>
                <div className="metric-sub">{isDirty ? t('overview.walDirty') : t('overview.walClean')}</div>
              </div>
              <div className="metric-tile">
                <div className="metric-label">{t('overview.sealsLabel')}</div>
                <div className="metric-val">{status?.seal_count ?? 0}</div>
                <div className="metric-sub">evidence_*.seal</div>
              </div>
            </div>

            <section className="card">
              <div className="card-header">
                <h2 className="card-title">
                  <ShieldCheck size={17} color="var(--accent)" /> {t('wal.title')}
                </h2>
                <div className="row">
                  <Button
                    id="stage-apply-btn"
                    variant="primary"
                    loading={stagingBusy === 'apply'}
                    disabledReason={stageApplyDisabledReason}
                    onUnavailableClick={handleUnavailable}
                    icon={<Play size={14} />}
                    onClick={handleStageApply}
                  >
                    {t('wal.apply')}
                  </Button>
                  <Button
                    id="stage-restore-btn"
                    variant={isDirty ? 'danger' : 'default'}
                    loading={stagingBusy === 'restore'}
                    disabledReason={stageRestoreDisabledReason}
                    onUnavailableClick={handleUnavailable}
                    icon={<RotateCcw size={14} />}
                    onClick={() => handleStageRestore(false)}
                  >
                    {t('wal.restore')}
                  </Button>
                </div>
              </div>

              <div className="wal-pipeline" aria-label={t('overview.walLabel')}>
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
                    <strong>{t('wal.conflictTitle')}</strong> {restoreConflicts.join(', ')} {t('wal.conflictHint')}
                  </div>
                  <Button size="sm" variant="danger" onClick={() => handleStageRestore(true)}>
                    {t('wal.forceRestore')}
                  </Button>
                </div>
              )}
            </section>

            <section className="card">
              <div className="card-header">
                <h2 className="card-title">
                  <KeyRound size={17} color="var(--accent)" /> {t('config.title')}
                </h2>
                <Button
                  id="save-config-btn"
                  variant="primary"
                  size="sm"
                  loading={savingConfig}
                  disabledReason={saveConfigDisabledReason}
                  onUnavailableClick={handleUnavailable}
                  icon={<Save size={14} />}
                  onClick={handleSaveConfig}
                >
                  {t('config.save')}
                </Button>
              </div>
              <textarea
                id="config-yaml-editor"
                className="textarea textarea-code"
                value={configYAML}
                onChange={(e) => setConfigYAML(e.target.value)}
                placeholder={t('config.placeholder')}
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
                    {t('audit.targetLabel')}
                  </label>
                  <input
                    id="audit-target-input"
                    className="input"
                    value={auditTarget}
                    onChange={(e) => setAuditTarget(e.target.value)}
                    placeholder={t('audit.targetPlaceholder')}
                  />
                </div>
                <div>
                  <label className="field-label" htmlFor="audit-engine-select">
                    {t('audit.engineLabel')}
                  </label>
                  <select
                    id="audit-engine-select"
                    className="select"
                    value={auditEngine}
                    onChange={(e) => setAuditEngine(e.target.value)}
                  >
                    <option value="">{t('audit.engineAuto')}</option>
                    <option value="unity">{t('audit.engineUnity')}</option>
                    <option value="godot">{t('audit.engineGodot')}</option>
                    <option value="generic">{t('audit.engineGeneric')}</option>
                  </select>
                </div>
                <div>
                  <Button
                    id="run-audit-btn"
                    variant="primary"
                    loading={auditLoading}
                    disabledReason={auditDisabledReason}
                    onUnavailableClick={handleUnavailable}
                    icon={<ShieldAlert size={15} />}
                    onClick={handleRunAudit}
                    style={{ width: '100%' }}
                  >
                    {t('audit.runBtn')}
                  </Button>
                </div>
              </div>
            </section>

            {auditResult && (
              <>
                <div className="grid-3">
                  <div className="metric-tile">
                    <div className="metric-label">{t('audit.highCard')}</div>
                    <div className="metric-val" style={{ color: auditResult.report.high.length ? 'var(--danger)' : 'var(--ok)' }}>
                      {auditResult.report.high.length}
                    </div>
                  </div>
                  <div className="metric-tile">
                    <div className="metric-label">{t('audit.warnCard')}</div>
                    <div className="metric-val" style={{ color: 'var(--warn)' }}>
                      {auditResult.report.warnings.length}
                    </div>
                  </div>
                  <div className="metric-tile">
                    <div className="metric-label">{t('audit.passCard')}</div>
                    <div className="metric-val" style={{ color: 'var(--ok)' }}>
                      {auditResult.report.passed.length}
                    </div>
                  </div>
                </div>

                {auditResult.report.high.length > 0 && (
                  <section className="card">
                    <div className="card-header">
                      <h2 className="card-title" style={{ color: 'var(--danger)' }}>
                        <XCircle size={17} /> {t('audit.highSection')}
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
                              <div style={{ marginTop: 4, fontSize: 12.5, color: 'var(--ink-secondary)' }}>
                                {t('audit.remediation', { text: f.remediation })}
                              </div>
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
                        <AlertTriangle size={17} /> {t('audit.warnSection')}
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
                      <CheckCircle2 size={17} /> {t('audit.passSection')}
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
                  <SlidersHorizontal size={17} color="var(--accent)" /> {t('lab.controlsTitle')}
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
                  {t('lab.sampleBtn')}
                </Button>
              </div>

              <Dropzone
                accept="image/png,image/jpeg,image/webp"
                title={t('lab.dropTitle')}
                subtitle={t('lab.dropSub', { name: labFilename })}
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
                  <span>{t('lab.strength')}</span>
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
                  <span>{t('lab.jpeg')}</span>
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
                  <span>{t('lab.crop')}</span>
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
                {t('lab.runBtn')}
              </Button>

              {labResult && !labResult.skipped && (
                <div className="stack" style={{ gap: 8 }}>
                  <div className="list-item">
                    <span>{t('lab.psnrLabel')}</span>
                    <span className={`badge ${labResult.psnr >= 38 ? 'badge-ok' : 'badge-warn'}`}>
                      {labResult.psnr.toFixed(2)} dB · {t('lab.blocksUnit', { count: labResult.blocks_used })}
                    </span>
                  </div>
                  <div className="list-item">
                    <span>{t('lab.cleanExtract')}</span>
                    <span className={`badge ${labResult.clean_extract?.matched ? 'badge-ok' : 'badge-danger'}`}>
                      {labResult.clean_extract?.matched
                        ? t('lab.hitPct', { pct: Math.round((labResult.clean_extract.confidence || 0) * 100) })
                        : t('lab.miss')}
                    </span>
                  </div>
                  <div className="list-item">
                    <span>{t('lab.jpegExtract', { q: labResult.jpeg_attack?.quality ?? labJPEG })}</span>
                    <span className={`badge ${labResult.jpeg_attack?.result?.matched ? 'badge-ok' : 'badge-danger'}`}>
                      {labResult.jpeg_attack?.result?.matched
                        ? t('lab.hitJpeg', { ecc: labResult.jpeg_attack.result.ecc_fixed })
                        : t('lab.miss')}
                    </span>
                  </div>
                  <div className="list-item">
                    <span>{t('lab.cropExtract', { off: labResult.crop_attack?.offset_x ?? labCrop })}</span>
                    <span className={`badge ${labResult.crop_attack?.result?.matched ? 'badge-ok' : 'badge-danger'}`}>
                      {labResult.crop_attack?.result?.matched
                        ? t('lab.hitCrop', {
                            x: labResult.crop_attack.result.phase_x,
                            y: labResult.crop_attack.result.phase_y,
                          })
                        : t('lab.miss')}
                    </span>
                  </div>
                </div>
              )}
            </section>

            <section className="card stack">
              <div className="card-header" style={{ marginBottom: 0 }}>
                <h2 className="card-title">{t('lab.visualTitle')}</h2>
                <SegmentedControl
                  value={labView}
                  onChange={setLabView}
                  options={[
                    { value: 'compare_heat', label: t('lab.tabHeat') },
                    { value: 'compare_wm', label: t('lab.tabWm') },
                    { value: 'heatmap', label: t('lab.tabPureHeat') },
                  ]}
                />
              </div>

              {labResult?.skipped ? (
                <div style={{ padding: 28, textAlign: 'center', color: 'var(--warn)' }}>
                  <AlertTriangle size={28} style={{ marginBottom: 8 }} />
                  <div style={{ fontWeight: 600 }}>{t('lab.guardTriggered')}</div>
                  <div style={{ fontSize: 13, marginTop: 4 }}>
                    {t('lab.guardReason', { reason: labResult.guard_reason || '' })}
                  </div>
                </div>
              ) : labResult?.watermarked_png_b64 && labResult?.heatmap_png_b64 ? (
                <>
                  {labView === 'compare_heat' && (
                    <ImageComparator
                      leftSrc={labResult.original_png_b64}
                      rightSrc={labResult.heatmap_png_b64}
                      leftLabel={t('lab.origLabel')}
                      rightLabel={t('lab.heatLabel')}
                    />
                  )}
                  {labView === 'compare_wm' && (
                    <ImageComparator
                      leftSrc={labResult.original_png_b64}
                      rightSrc={labResult.watermarked_png_b64}
                      leftLabel={t('lab.origLabel')}
                      rightLabel={t('lab.wmLabel', { psnr: labResult.psnr.toFixed(1) })}
                    />
                  )}
                  {labView === 'heatmap' && (
                    <div className="compare-frame" style={{ cursor: 'default' }}>
                      <img src={labResult.heatmap_png_b64} alt={t('lab.heatLabel')} className="compare-img" />
                      <span className="compare-tag" style={{ left: 10 }}>
                        {t('lab.pureHeatTag')}
                      </span>
                    </div>
                  )}
                </>
              ) : (
                <div style={{ padding: 48, textAlign: 'center', color: 'var(--ink-muted)' }}>{t('lab.emptyHint')}</div>
              )}
            </section>
          </div>
        )}

        {/* TAB 4: EVIDENCE SEALS */}
        {tab === 'seals' && (
          <div className="grid-2 view-enter" style={{ alignItems: 'start' }}>
            <section className="card">
              <div className="card-header">
                <h2 className="card-title">{t('seals.listTitle', { count: seals.length })}</h2>
                <Button size="sm" loading={sealsLoading} icon={<RefreshCw size={13} />} onClick={refreshSeals}>
                  {t('action.refresh')}
                </Button>
              </div>
              {seals.length === 0 ? (
                <div style={{ padding: 28, textAlign: 'center', color: 'var(--ink-muted)', fontSize: 13.5 }}>
                  {t('seals.empty')}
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
                            {s.public_ok ? t('seals.publicOk') : t('seals.publicBad')}
                          </span>
                          {s.has_rfc3161 && <span className="badge badge-accent">RFC 3161</span>}
                        </div>
                        <div style={{ fontSize: 12, color: 'var(--ink-muted)', marginTop: 4 }}>{s.created_at}</div>
                        <div style={{ marginTop: 8 }}>
                          <CopyChip
                            value={s.seal_sha256}
                            display={`sha256:${s.seal_sha256.slice(0, 18)}…`}
                            copiedMsg={t('toast.copied')}
                            copyFailedMsg={t('toast.copyFailed')}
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
                <h2 className="card-title">{t('seals.detailTitle')}</h2>
                {inspectLoading && <span className="badge badge-accent">{t('seals.decrypting')}</span>}
              </div>
              {!selectedSeal ? (
                <div style={{ padding: 36, textAlign: 'center', color: 'var(--ink-muted)', fontSize: 13.5 }}>
                  {t('seals.detailEmpty')}
                </div>
              ) : (
                <div className="stack" style={{ gap: 12 }}>
                  <div className="row" style={{ justifyContent: 'space-between' }}>
                    <span className="badge badge-ok">{t('seals.aeadOk')}</span>
                    <span style={{ fontSize: 12, fontFamily: 'var(--font-mono)', color: 'var(--ink-muted)' }}>
                      build_tag={selectedSeal.payload.build_tag}
                    </span>
                  </div>
                  <table className="data-table">
                    <thead>
                      <tr>
                        <th>{t('seals.colPath')}</th>
                        <th>{t('seals.colTag')}</th>
                        <th>{t('seals.colPsnr')}</th>
                        <th>{t('seals.colProvider')}</th>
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
                      {t('seals.canaryNote', { count: selectedSeal.payload.canaries.length })}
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
                title={t('forensics.dropTitle')}
                subtitle={t('forensics.dropSub')}
                onFiles={async (files) => {
                  const loaded = await Promise.all(
                    files.map(async (f) => ({
                      name: f.name,
                      size: f.size,
                      content_b64: await readFileAsBase64(f),
                    })),
                  );
                  setSuspectFiles((prev) => [...prev, ...loaded]);
                  pushToast('info', t('forensics.toastAdded', { count: loaded.length }));
                }}
              />

              <div className="row" style={{ justifyContent: 'space-between' }}>
                <div className="row" style={{ gap: 6 }}>
                  {suspectFiles.map((f, idx) => (
                    <span key={idx} className="badge badge-neutral">
                      {f.name}
                    </span>
                  ))}
                </div>
                <div className="row">
                  <Button
                    id="clear-forensics-btn"
                    size="sm"
                    variant="ghost"
                    disabledReason={forensicsClearDisabledReason}
                    onUnavailableClick={handleUnavailable}
                    onClick={() => {
                      setSuspectFiles([]);
                      setForensicsResult(null);
                    }}
                  >
                    {t('forensics.clear')}
                  </Button>
                  <Button
                    id="export-html-report-btn"
                    size="sm"
                    disabledReason={forensicsExportDisabledReason}
                    onUnavailableClick={handleUnavailable}
                    icon={<Download size={14} />}
                    onClick={handleDownloadHTMLReport}
                  >
                    {t('forensics.exportBtn')}
                  </Button>
                  <Button
                    id="run-forensics-btn"
                    variant="primary"
                    loading={forensicsLoading}
                    disabledReason={forensicsRunDisabledReason}
                    onUnavailableClick={handleUnavailable}
                    icon={<SearchCheck size={15} />}
                    onClick={handleRunForensics}
                  >
                    {t('forensics.runBtn')}
                  </Button>
                </div>
              </div>
            </section>

            {forensicsResult && (
              <section className="card">
                <div className="card-header">
                  <h2 className="card-title">
                    {t('forensics.resultTitle', {
                      matched: forensicsResult.report.matched_files,
                      total: forensicsResult.report.total_files,
                      seals: forensicsResult.report.seals_loaded,
                    })}
                  </h2>
                </div>

                <table className="data-table">
                  <thead>
                    <tr>
                      <th>{t('forensics.colFile')}</th>
                      <th>{t('forensics.colMode')}</th>
                      <th>{t('forensics.colVerdict')}</th>
                      <th>{t('forensics.colDetail')}</th>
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
                            <span className="badge badge-ok">{t('forensics.verdictHit')}</span>
                          ) : (
                            <span className="badge badge-neutral">{t('forensics.verdictMiss')}</span>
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
                                  {t('forensics.pvalue', {
                                    p: r.p_value.toExponential(2),
                                    hits: r.matched_tails ?? 0,
                                    total: r.total_candidates ?? 0,
                                  })}
                                </span>
                              )}
                              {r.original_asset && (
                                <span>
                                  {t('forensics.origAsset', { path: r.original_asset, buildId: r.build_id || '' })}
                                </span>
                              )}
                              {r.seal_sha256 && (
                                <CopyChip
                                  value={r.seal_sha256}
                                  display={`seal:${r.seal_sha256.slice(0, 16)}…`}
                                  copiedMsg={t('toast.copied')}
                                  copyFailedMsg={t('toast.copyFailed')}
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

        {/* TAB 6: STARTUP & ERROR LOGS */}
        {tab === 'logs' && (
          <div className="stack view-enter">
            <section className="card">
              <div className="card-header">
                <div className="row" style={{ gap: 10 }}>
                  <SegmentedControl
                    value={logFilter}
                    onChange={setLogFilter}
                    options={[
                      { value: 'all', label: `${t('logs.filterAll')} (${logEntries.length})` },
                      { value: 'errors', label: `${t('logs.filterErrors')} (${warnErrorCount})` },
                    ]}
                  />
                  {logFile ? (
                    <CopyChip
                      value={logFile}
                      display={logFile}
                      copiedMsg={t('toast.copied')}
                      copyFailedMsg={t('toast.copyFailed')}
                      onCopied={(m) => pushToast('ok', m)}
                    />
                  ) : (
                    <span style={{ fontSize: 12, color: 'var(--ink-muted)' }}>{t('logs.fileNone')}</span>
                  )}
                </div>
                <div className="row">
                  <Button
                    id="logs-refresh-btn"
                    size="sm"
                    loading={logsLoading}
                    icon={<RefreshCw size={13} />}
                    onClick={refreshLogs}
                  >
                    {t('action.refresh')}
                  </Button>
                  <Button
                    id="logs-copy-btn"
                    size="sm"
                    disabledReason={logEntries.length === 0 ? t('logs.copyDisabled') : undefined}
                    onUnavailableClick={handleUnavailable}
                    icon={<Copy size={13} />}
                    onClick={handleCopyAllLogs}
                  >
                    {t('logs.copyAll')}
                  </Button>
                  <Button
                    id="logs-clear-btn"
                    size="sm"
                    variant="ghost"
                    disabledReason={logEntries.length === 0 ? t('logs.clearDisabled') : undefined}
                    onUnavailableClick={handleUnavailable}
                    icon={<Trash2 size={13} />}
                    onClick={handleClearLogs}
                  >
                    {t('logs.clearBtn')}
                  </Button>
                </div>
              </div>

              {visibleLogs.length === 0 ? (
                <div style={{ padding: 32, textAlign: 'center', color: 'var(--ink-muted)', fontSize: 13.5 }}>
                  {t('logs.empty')}
                </div>
              ) : (
                <div className="log-list">
                  {[...visibleLogs].reverse().map((e) => (
                    <div key={e.id} className="log-row" data-level={e.level}>
                      <span style={{ color: 'var(--ink-muted)' }}>{e.time.replace('T', ' ').replace('Z', '')}</span>
                      <span>
                        <span
                          className={`badge ${
                            e.level === 'error' ? 'badge-danger' : e.level === 'warn' ? 'badge-warn' : 'badge-neutral'
                          }`}
                        >
                          {e.level.toUpperCase()}
                        </span>
                      </span>
                      <span style={{ color: 'var(--ink-secondary)' }}>{e.source}</span>
                      <div style={{ wordBreak: 'break-word' }}>
                        <strong>{e.message}</strong>
                        {e.detail && <div style={{ color: 'var(--ink-secondary)', marginTop: 2 }}>{e.detail}</div>}
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </section>
          </div>
        )}
      </main>

      <ToastHost
        toasts={toasts}
        dismissHint={t('toast.dismissHint')}
        onDismiss={(id) => setToasts((prev) => prev.filter((x) => x.id !== id))}
      />
    </div>
  );
}
