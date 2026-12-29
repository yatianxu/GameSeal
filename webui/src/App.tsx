import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  AlertTriangle,
  Archive,
  CheckCircle2,
  Copy,
  Download,
  FileCode2,
  FileJson,
  FileSearch,
  FolderArchive,
  Image as ImageIcon,
  KeyRound,
  Languages,
  Layers,
  Lock,
  Moon,
  Play,
  RefreshCw,
  Rocket,
  RotateCcw,
  Save,
  ScrollText,
  Settings2,
  Shield,
  ShieldAlert,
  ShieldCheck,
  Sparkles,
  Sun,
  Terminal,
  Trash2,
  Wrench,
  XCircle,
} from 'lucide-react';
import {
  api,
  hasToken,
  initSessionToken,
  setManualToken,
  type ApplyResult,
  type AuditResponse,
  type BatchProtectResponse,
  type ForensicsResponse,
  type JSONDiffResult,
  type LabPreviewResponse,
  type LogEntry,
  type RestoreResult,
  type ScanReport,
  type SealInspectResponse,
  type SealSummary,
  type StatusResponse,
  type ToolchainReport,
} from './api';
import { Button, CopyChip, Dropzone, ImageComparator, SegmentedControl, ToastHost, type ToastItem, type ToastKind } from './components/ui';
import { useI18n, type MessageKey } from './i18n';

type NavKey = 'quick' | 'release' | 'toolchain' | 'forensics' | 'settings';
type QuickMode = 'image' | 'json' | 'batch';
type LabView = 'heat' | 'wm' | 'pureHeat';
type LogFilter = 'all' | 'issues';

const WAL_STATES = ['CLEAN', 'PREPARING', 'APPLYING', 'APPLIED', 'RESTORING'] as const;

const SAMPLE_BALANCE_JSON = JSON.stringify(
  {
    version: '1.0.0',
    units: Array.from({ length: 20 }, (_, i) => ({
      id: `hero_${i + 1}`,
      hp: Number((100.5 + i * 12.25).toFixed(2)),
      attack: Number((18.75 + i * 2.5).toFixed(2)),
      crit_rate: Number((0.15 + (i % 5) * 0.05).toFixed(2)),
    })),
  },
  null,
  2,
);

function fileToBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => {
      const s = String(reader.result || '');
      const idx = s.indexOf(',');
      resolve(idx >= 0 ? s.slice(idx + 1) : s);
    };
    reader.onerror = () => reject(reader.error);
    reader.readAsDataURL(file);
  });
}

function toDataURL(val: string, mime = 'image/png'): string {
  return val.startsWith('data:') ? val : `data:${mime};base64,${val}`;
}

function downloadBase64File(b64OrDataURL: string, filename: string, mime: string) {
  const comma = b64OrDataURL.indexOf(',');
  const b64 = b64OrDataURL.startsWith('data:') && comma >= 0 ? b64OrDataURL.slice(comma + 1) : b64OrDataURL;
  const binary = atob(b64);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i++) {
    bytes[i] = binary.charCodeAt(i);
  }
  const blob = new Blob([bytes], { type: mime });
  downloadBlob(blob, filename);
}

function downloadTextFile(text: string, filename: string, mime: string) {
  downloadBlob(new Blob([text], { type: mime }), filename);
}

function downloadBlob(blob: Blob, filename: string) {
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  a.click();
  window.setTimeout(() => URL.revokeObjectURL(url), 1000);
}

function formatBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  return `${(n / (1024 * 1024)).toFixed(2)} MB`;
}

function formatPValue(p: number): string {
  if (!Number.isFinite(p) || p <= 0) return '< 1e-12';
  return p < 0.001 ? p.toExponential(2) : p.toFixed(4);
}

export function App() {
  const { locale, toggleLocale, t } = useI18n();
  const [ready, setReady] = useState(() => Boolean(initSessionToken()));
  const [tokenInput, setTokenInput] = useState('');
  const [nav, setNav] = useState<NavKey>('quick');
  const [theme, setTheme] = useState<'light' | 'dark'>(() =>
    window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light',
  );
  const [toasts, setToasts] = useState<ToastItem[]>([]);

  // Core shared state
  const [status, setStatus] = useState<StatusResponse | null>(null);
  const [scan, setScan] = useState<ScanReport | null>(null);
  const [toolchain, setToolchain] = useState<ToolchainReport | null>(null);
  const [seals, setSeals] = useState<SealSummary[]>([]);
  const [logs, setLogs] = useState<LogEntry[]>([]);
  const [logFile, setLogFile] = useState('');
  const [loadingStatus, setLoadingStatus] = useState(false);

  // Quick Init state
  const [initId, setInitId] = useState('my-indie-game');
  const [initEngine, setInitEngine] = useState<'unity' | 'godot' | 'generic'>('unity');
  const [initBusy, setInitBusy] = useState(false);

  // Tab 1: Quick Protect & Diff Export
  const [quickMode, setQuickMode] = useState<QuickMode>('image');
  const [selectedAssetPath, setSelectedAssetPath] = useState<string>('');
  const [labFilename, setLabFilename] = useState('sample_character.png');
  const [labRelPath, setLabRelPath] = useState('');
  const [labImgB64, setLabImgB64] = useState('');
  const [labStrength, setLabStrength] = useState(14);
  const [labJpegQ, setLabJpegQ] = useState(80);
  const [labCropOff, setLabCropOff] = useState(5);
  const [labView, setLabView] = useState<LabView>('heat');
  const [labBusy, setLabBusy] = useState(false);
  const [labRes, setLabRes] = useState<LabPreviewResponse | null>(null);

  const [jsonFilename, setJsonFilename] = useState('balance_sample.json');
  const [jsonBusy, setJsonBusy] = useState(false);
  const [jsonDiff, setJsonDiff] = useState<JSONDiffResult | null>(null);

  const [batchFiles, setBatchFiles] = useState<Array<{ name: string; content_b64: string; size: number }>>([]);
  const [batchIncludeHeat, setBatchIncludeHeat] = useState(true);
  const [batchBusy, setBatchBusy] = useState(false);
  const [batchRes, setBatchRes] = useState<BatchProtectResponse | null>(null);

  // Tab 2: 4-Step Release Pipeline
  const [auditTarget, setAuditTarget] = useState('.');
  const [auditEngine, setAuditEngine] = useState('auto');
  const [auditBusy, setAuditBusy] = useState(false);
  const [auditRes, setAuditRes] = useState<AuditResponse | null>(null);

  const [buildId, setBuildId] = useState('');
  const [applyBusy, setApplyBusy] = useState(false);
  const [applyRes, setApplyRes] = useState<ApplyResult | null>(null);
  const [buildBusy, setBuildBusy] = useState(false);
  const [buildOutput, setBuildOutput] = useState<{ ok: boolean; command: string; output: string } | null>(null);
  const [restoreBusy, setRestoreBusy] = useState(false);
  const [restoreRes, setRestoreRes] = useState<RestoreResult | null>(null);

  // Tab 3: Toolchain
  const [pckBusy, setPckBusy] = useState(false);
  const [pckResult, setPckResult] = useState<{ key_hex: string; snippet: string } | null>(null);

  // Tab 4: Forensics & Evidence Vault
  const [verifyFiles, setVerifyFiles] = useState<Array<{ name: string; content_b64: string; size: number }>>([]);
  const [verifyBusy, setVerifyBusy] = useState(false);
  const [verifyRes, setVerifyRes] = useState<ForensicsResponse | null>(null);
  const [selectedSeal, setSelectedSeal] = useState<string>('');
  const [sealDetail, setSealDetail] = useState<SealInspectResponse | null>(null);
  const [sealBusy, setSealBusy] = useState(false);

  // Tab 5: Settings & Logs
  const [yamlText, setYamlText] = useState('');
  const [savingYaml, setSavingYaml] = useState(false);
  const [logFilter, setLogFilter] = useState<LogFilter>('all');

  const pushToast = useCallback((kind: ToastKind, text: string) => {
    const id = Date.now() + Math.random();
    setToasts((prev) => [...prev.slice(-3), { id, kind, text }]);
    window.setTimeout(() => {
      setToasts((prev) => prev.filter((item) => item.id !== id));
    }, 4200);
  }, []);

  const notifyUnavailable = useCallback(
    (reason: string) => {
      pushToast('warn', reason);
      if (hasToken()) {
        void api.reportClientLog('warn', 'Unavailable button clicked', reason);
      }
    },
    [pushToast],
  );

  useEffect(() => {
    document.documentElement.setAttribute('data-theme', theme);
  }, [theme]);

  useEffect(() => {
    const onError = (ev: ErrorEvent) => {
      if (hasToken()) void api.reportClientLog('error', ev.message || 'Unhandled client error', `${ev.filename}:${ev.lineno}`);
    };
    const onRejection = (ev: PromiseRejectionEvent) => {
      if (hasToken()) void api.reportClientLog('error', 'Unhandled promise rejection', String(ev.reason));
    };
    window.addEventListener('error', onError);
    window.addEventListener('unhandledrejection', onRejection);
    return () => {
      window.removeEventListener('error', onError);
      window.removeEventListener('unhandledrejection', onRejection);
    };
  }, []);

  const refreshLogs = useCallback(async () => {
    if (!hasToken()) return;
    try {
      const l = await api.getLogs();
      setLogs(l.entries || []);
      setLogFile(l.log_file || '');
    } catch {
      // ignore background poll failures
    }
  }, []);

  const refreshAll = useCallback(
    async (silent = false) => {
      if (!hasToken()) return;
      setLoadingStatus(true);
      try {
        const [st, sc, tc, sl, lg] = await Promise.all([
          api.getStatus(),
          api.scanAssets().catch(() => null),
          api.getToolchain().catch(() => null),
          api.listSeals().catch(() => ({ seals: [] })),
          api.getLogs().catch(() => ({ entries: [], log_file: '' })),
        ]);
        setStatus(st);
        setScan(sc);
        setToolchain(tc);
        setSeals(sl.seals || []);
        setLogs(lg.entries || []);
        setLogFile(lg.log_file || st.log_file || '');
        if (st.config_loaded) {
          const cfg = await api.getConfig().catch(() => null);
          if (cfg) setYamlText(cfg.yaml);
        }
        if (!silent) pushToast('info', t('toast.refreshed'));
      } catch (err) {
        pushToast('error', t('status.loadFail', { err: (err as Error).message }));
      } finally {
        setLoadingStatus(false);
      }
    },
    [pushToast, t],
  );

  useEffect(() => {
    if (ready) {
      void refreshAll(true);
    }
  }, [ready, refreshAll]);

  // Keyboard shortcuts 1-5
  useEffect(() => {
    const order: NavKey[] = ['quick', 'release', 'toolchain', 'forensics', 'settings'];
    const onKey = (e: KeyboardEvent) => {
      const tag = (e.target as HTMLElement)?.tagName;
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return;
      const idx = Number(e.key) - 1;
      if (idx >= 0 && idx < order.length) setNav(order[idx]);
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);

  // Auto-load sample watermark preview when first opening Quick Protect
  const runLabPreview = useCallback(
    async (opts?: {
      relPath?: string;
      imgB64?: string;
      filename?: string;
      useSample?: boolean;
      strength?: number;
      jpegQ?: number;
      cropOff?: number;
    }) => {
      setLabBusy(true);
      try {
        const rel = opts?.relPath !== undefined ? opts.relPath : labRelPath;
        const b64 = opts?.imgB64 !== undefined ? opts.imgB64 : labImgB64;
        const fname = opts?.filename ?? labFilename;
        const useSample = opts?.useSample ?? (!rel && !b64);
        const res = await api.previewWatermark({
          rel_path: useSample ? undefined : rel || undefined,
          image_b64: useSample || rel ? undefined : b64 || undefined,
          filename: fname,
          strength: opts?.strength ?? labStrength,
          jpeg_quality: opts?.jpegQ ?? labJpegQ,
          crop_offset: opts?.cropOff ?? labCropOff,
          use_sample: useSample,
        });
        setLabRes(res);
        if (res.skipped) {
          pushToast('warn', t('lab.toastSkipped', { reason: res.guard_reason || 'guard' }));
        } else {
          pushToast('ok', t('lab.toastOk', { psnr: res.psnr.toFixed(2) }));
        }
      } catch (err) {
        pushToast('error', t('lab.toastFailed', { err: (err as Error).message }));
      } finally {
        setLabBusy(false);
        void refreshLogs();
      }
    },
    [labRelPath, labImgB64, labFilename, labStrength, labJpegQ, labCropOff, pushToast, refreshLogs, t],
  );

  useEffect(() => {
    if (ready && nav === 'quick' && !labRes && !labBusy) {
      void runLabPreview({ useSample: true, filename: 'sample_character.png', relPath: '', imgB64: '' });
    }
  }, [ready, nav, labRes, labBusy, runLabPreview]);

  const runJSONPreview = useCallback(
    async (opts: { relPath?: string; filename?: string; content?: string }) => {
      setJsonBusy(true);
      try {
        const res = await api.previewJSON({
          rel_path: opts.relPath,
          filename: opts.filename,
          content: opts.content,
        });
        setJsonDiff(res);
        setJsonFilename(res.filename);
      } catch (err) {
        pushToast('error', (err as Error).message);
      } finally {
        setJsonBusy(false);
        void refreshLogs();
      }
    },
    [pushToast, refreshLogs],
  );

  // Handlers
  const handleInit = async () => {
    setInitBusy(true);
    try {
      const res = await api.initProject(initId.trim(), initEngine);
      pushToast('ok', t('init.success', { fp: res.key_fingerprint }));
      await refreshAll(true);
    } catch (err) {
      pushToast('error', t('init.failed', { err: (err as Error).message }));
    } finally {
      setInitBusy(false);
      void refreshLogs();
    }
  };

  const handleSelectScannedAsset = (relPath: string, kind: 'image' | 'json') => {
    setSelectedAssetPath(relPath);
    if (kind === 'image') {
      setQuickMode('image');
      setLabRelPath(relPath);
      setLabImgB64('');
      setLabFilename(relPath);
      void runLabPreview({ relPath, imgB64: '', filename: relPath, useSample: false });
    } else {
      setQuickMode('json');
      void runJSONPreview({ relPath, filename: relPath });
    }
  };

  const handleExportProjectZip = async () => {
    setBatchBusy(true);
    try {
      const res = await api.protectBatch({
        use_project: true,
        include_heatmap: batchIncludeHeat,
        strength: labStrength,
      });
      setBatchRes(res);
      downloadBase64File(res.zip_b64, res.zip_name, 'application/zip');
      pushToast(
        'ok',
        t('quick.batchDone', {
          zip: res.zip_name,
          img: res.result.protected_images,
          skip: res.result.skipped_images,
          json: res.result.canary_files,
        }),
      );
      await refreshAll(true);
    } catch (err) {
      pushToast('error', (err as Error).message);
    } finally {
      setBatchBusy(false);
      void refreshLogs();
    }
  };

  const handleBatchDroppedZip = async () => {
    setBatchBusy(true);
    try {
      const res = await api.protectBatch({
        use_project: false,
        include_heatmap: batchIncludeHeat,
        strength: labStrength,
        files: batchFiles.map(({ name, content_b64 }) => ({ name, content_b64 })),
      });
      setBatchRes(res);
      downloadBase64File(res.zip_b64, res.zip_name, 'application/zip');
      pushToast(
        'ok',
        t('quick.batchDone', {
          zip: res.zip_name,
          img: res.result.protected_images,
          skip: res.result.skipped_images,
          json: res.result.canary_files,
        }),
      );
    } catch (err) {
      pushToast('error', (err as Error).message);
    } finally {
      setBatchBusy(false);
      void refreshLogs();
    }
  };

  const handleAudit = async () => {
    setAuditBusy(true);
    try {
      const res = await api.runAudit(auditTarget.trim(), auditEngine);
      setAuditRes(res);
      if (res.blocking) {
        pushToast('error', t('audit.toastBlocked', { count: res.report.high.length }));
      } else {
        pushToast('ok', t('audit.toastPassed', { passed: res.report.passed.length, warnings: res.report.warnings.length }));
      }
    } catch (err) {
      pushToast('error', t('audit.toastFailed', { err: (err as Error).message }));
    } finally {
      setAuditBusy(false);
      void refreshLogs();
    }
  };

  const handleStageApply = async () => {
    setApplyBusy(true);
    try {
      const res = await api.stageApply(buildId.trim());
      setApplyRes(res);
      setRestoreRes(null);
      pushToast('ok', t('wal.applyOk', { buildId: res.build_id, images: res.protected_images, canaries: res.canary_files }));
      await refreshAll(true);
    } catch (err) {
      pushToast('error', t('wal.applyFailed', { err: (err as Error).message }));
    } finally {
      setApplyBusy(false);
      void refreshLogs();
    }
  };

  const handleRunBuild = async () => {
    setBuildBusy(true);
    try {
      const res = await api.runConfiguredBuild();
      setBuildOutput(res);
      if (res.ok) {
        pushToast('ok', t('rel.runBuildOk'));
      } else {
        pushToast('warn', t('rel.runBuildFail', { err: 'non-zero exit' }));
      }
    } catch (err) {
      pushToast('error', t('rel.runBuildFail', { err: (err as Error).message }));
    } finally {
      setBuildBusy(false);
      void refreshLogs();
    }
  };

  const handleStageRestore = async (force = false) => {
    setRestoreBusy(true);
    try {
      const res = await api.stageRestore(force);
      setRestoreRes(res);
      if (res.conflicts && res.conflicts.length > 0) {
        pushToast('warn', t('wal.restoreConflict', { count: res.conflicts.length }));
      } else if (res.was_dirty) {
        pushToast('ok', t('wal.restoreOk', { count: res.restored }));
      } else {
        pushToast('info', t('wal.restoreAlreadyClean'));
      }
      await refreshAll(true);
    } catch (err) {
      pushToast('error', t('wal.restoreFailed', { err: (err as Error).message }));
    } finally {
      setRestoreBusy(false);
      void refreshLogs();
    }
  };

  const handleDownloadSeal = async (file: string) => {
    try {
      const blob = await api.downloadSealBlob(file);
      downloadBlob(blob, file);
      pushToast('ok', t('quick.toastDownloadOk', { name: file }));
    } catch (err) {
      pushToast('error', (err as Error).message);
    }
  };

  const handleGeneratePCKKey = async () => {
    setPckBusy(true);
    try {
      const res = await api.generateGodotPCKKey();
      setPckResult(res);
      pushToast('ok', t('tc.godotKeyOk'));
    } catch (err) {
      pushToast('error', (err as Error).message);
    } finally {
      setPckBusy(false);
    }
  };

  const handleInspectSeal = async (file: string) => {
    setSelectedSeal(file);
    setSealBusy(true);
    try {
      const res = await api.inspectSeal(file);
      setSealDetail(res);
      pushToast('ok', t('seals.toastInspectOk', { buildId: res.build_id }));
    } catch (err) {
      pushToast('error', t('seals.toastInspectFail', { err: (err as Error).message }));
    } finally {
      setSealBusy(false);
      void refreshLogs();
    }
  };

  const handleVerifyForensics = async () => {
    setVerifyBusy(true);
    try {
      const res = await api.verifyForensics(verifyFiles.map(({ name, content_b64 }) => ({ name, content_b64 })));
      setVerifyRes(res);
      if (res.report.matched_files > 0) {
        pushToast('ok', t('forensics.toastHit', { matched: res.report.matched_files, total: res.report.total_files }));
      } else {
        pushToast('warn', t('forensics.toastNoHit'));
      }
    } catch (err) {
      pushToast('error', t('forensics.toastFail', { err: (err as Error).message }));
    } finally {
      setVerifyBusy(false);
      void refreshLogs();
    }
  };

  const handleSaveConfig = async () => {
    setSavingYaml(true);
    try {
      await api.putConfig(yamlText);
      pushToast('ok', t('config.saveOk'));
      await refreshAll(true);
    } catch (err) {
      pushToast('error', t('config.saveFailed', { err: (err as Error).message }));
    } finally {
      setSavingYaml(false);
      void refreshLogs();
    }
  };

  const handleClearLogs = async () => {
    await api.clearLogs();
    setLogs([]);
    pushToast('info', t('logs.toastCleared'));
  };

  const handleCopyAllLogs = async () => {
    const text = logs
      .map((l) => `[${l.time}] [${l.level}] [${l.source}] ${l.message}${l.detail ? ` | ${l.detail}` : ''}`)
      .join('\n');
    try {
      await navigator.clipboard.writeText(text);
      pushToast('ok', t('toast.copied'));
    } catch {
      pushToast('warn', t('toast.copyFailed'));
    }
  };

  const issueCount = useMemo(() => logs.filter((l) => l.level === 'error' || l.level === 'warn').length, [logs]);
  const visibleLogs = useMemo(() => {
    const list = logFilter === 'issues' ? logs.filter((l) => l.level === 'error' || l.level === 'warn') : logs;
    return [...list].reverse();
  }, [logs, logFilter]);

  const navItems: Array<{ key: NavKey; labelKey: MessageKey; icon: React.ReactNode; kbd: string; badge?: number }> = [
    { key: 'quick', labelKey: 'nav.quick', icon: <Sparkles size={17} />, kbd: '1' },
    { key: 'release', labelKey: 'nav.release', icon: <Rocket size={17} />, kbd: '2' },
    { key: 'toolchain', labelKey: 'nav.toolchain', icon: <Wrench size={17} />, kbd: '3' },
    { key: 'forensics', labelKey: 'nav.forensics', icon: <FileSearch size={17} />, kbd: '4' },
    { key: 'settings', labelKey: 'nav.settings', icon: <Settings2 size={17} />, kbd: '5', badge: issueCount },
  ];

  // Token Gate
  if (!ready) {
    const tokenDisabledReason = tokenInput.trim().length === 0 ? t('token.emptyReason') : undefined;
    return (
      <div style={{ minHeight: '100vh', display: 'grid', placeItems: 'center', padding: 24 }}>
        <div className="card" style={{ maxWidth: 460, width: '100%' }}>
          <div className="row" style={{ justifyContent: 'space-between', marginBottom: 14 }}>
            <div className="row">
              <div className="brand-mark">
                <Shield size={18} />
              </div>
              <div>
                <div className="brand-title">{t('brand.console')}</div>
                <div className="brand-sub">{t('brand.loopback')}</div>
              </div>
            </div>
            <Button
              size="sm"
              variant="ghost"
              icon={<Languages size={14} />}
              onClick={() => toggleLocale()}
              title={t('action.langSwitch')}
            >
              {locale === 'zh-CN' ? 'EN' : '中文'}
            </Button>
          </div>
          <p style={{ fontSize: 13.5, color: 'var(--ink-secondary)', marginTop: 0 }}>{t('token.desc')}</p>
          <input
            className="input"
            placeholder={t('token.placeholder')}
            value={tokenInput}
            onChange={(e) => setTokenInput(e.target.value)}
            style={{ fontFamily: 'var(--font-mono)', marginBottom: 12 }}
          />
          <Button
            variant="primary"
            style={{ width: '100%' }}
            disabledReason={tokenDisabledReason}
            onUnavailableClick={notifyUnavailable}
            onClick={() => {
              setManualToken(tokenInput);
              setReady(true);
            }}
          >
            {t('token.connect')}
          </Button>
        </div>
        <ToastHost
          toasts={toasts}
          onDismiss={(id) => setToasts((p) => p.filter((x) => x.id !== id))}
          dismissHint={t('toast.dismissHint')}
        />
      </div>
    );
  }

  const pageMeta: Record<NavKey, { title: string; desc: string }> = {
    quick: { title: t('page.quick.title'), desc: t('page.quick.desc') },
    release: { title: t('page.release.title'), desc: t('page.release.desc') },
    toolchain: { title: t('page.toolchain.title'), desc: t('page.toolchain.desc') },
    forensics: { title: t('page.forensics.title'), desc: t('page.forensics.desc') },
    settings: { title: t('page.settings.title'), desc: t('page.settings.desc') },
  };

  // Explicit disabledReason for every conditionally unavailable action
  const initDisabledReason = initId.trim().length < 3 ? t('init.disabledEmpty') : undefined;
  const projectZipDisabledReason =
    !status?.config_loaded || !status?.key_configured || !scan || (scan.protectable_images === 0 && scan.canary_json_files === 0)
      ? t('quick.exportProjectDisabled')
      : undefined;
  const wmDownloadDisabledReason = !labRes || labRes.skipped || !labRes.watermarked_png_b64 ? t('quick.downloadDisabled') : undefined;
  const jsonDownloadDisabledReason = !jsonDiff || !jsonDiff.protected_json ? t('quick.downloadJSONDisabled') : undefined;
  const batchDropDisabledReason = batchFiles.length === 0 ? t('quick.batchDisabledEmpty') : undefined;

  const auditDisabledReason = auditTarget.trim().length === 0 ? t('audit.disabledNoTarget') : undefined;
  const applyDisabledReason = !status?.config_loaded
    ? t('wal.applyDisabledNoInit')
    : status.staging.dirty
      ? t('wal.applyDisabledDirty', { state: status.staging.state })
      : undefined;
  const runBuildDisabledReason = !toolchain?.packaging.has_build_cmd ? t('rel.runBuildDisabled') : undefined;
  const restoreDisabledReason = !status?.staging.dirty ? t('wal.restoreDisabledClean') : undefined;
  const latestSeal = seals.length > 0 ? seals[0].file : '';
  const latestSealDisabledReason = !latestSeal ? t('rel.downloadSealDisabled') : undefined;

  const verifyRunDisabledReason = !status?.config_loaded
    ? t('forensics.disabledNoInit')
    : verifyFiles.length === 0
      ? t('forensics.disabledNoFiles')
      : undefined;
  const verifyClearDisabledReason = verifyFiles.length === 0 ? t('forensics.disabledClearEmpty') : undefined;
  const verifyExportDisabledReason = !verifyRes ? t('forensics.exportDisabled') : undefined;
  const saveConfigDisabledReason = !status?.config_loaded
    ? t('config.disabledNoInit')
    : yamlText.trim().length === 0
      ? t('config.disabledEmpty')
      : undefined;
  const clearLogsDisabledReason = logs.length === 0 ? t('logs.clearDisabled') : undefined;
  const copyLogsDisabledReason = logs.length === 0 ? t('logs.copyDisabled') : undefined;

  const step1State = auditRes ? (auditRes.blocking ? 'active' : 'done') : 'active';
  const step2State = status?.staging.dirty ? 'done' : applyRes ? 'done' : 'active';
  const step3State = status?.staging.dirty ? 'active' : buildOutput?.ok ? 'done' : 'pending';
  const step4State = restoreRes && restoreRes.was_dirty && (!restoreRes.conflicts || restoreRes.conflicts.length === 0)
    ? 'done'
    : status?.staging.dirty
      ? 'active'
      : 'pending';

  return (
    <div className="app-shell">
      {/* Frosted Sidebar */}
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
              key={item.key}
              type="button"
              className="nav-item"
              data-active={nav === item.key ? 'true' : 'false'}
              onClick={() => setNav(item.key)}
            >
              {item.icon}
              <span>{t(item.labelKey)}</span>
              {item.badge && item.badge > 0 ? (
                <span className="nav-badge">{item.badge}</span>
              ) : (
                <span className="nav-kbd">{item.kbd}</span>
              )}
            </button>
          ))}
        </nav>

        <div className="sidebar-footer">
          <div className="row" style={{ justifyContent: 'space-between' }}>
            <span style={{ fontWeight: 600 }}>{t('sidebar.securityTitle')}</span>
            <span className="badge badge-ok">127.0.0.1</span>
          </div>
          <div style={{ color: 'var(--ink-muted)', lineHeight: 1.45 }}>{t('sidebar.securityNote')}</div>
          {status?.key_fingerprint && (
            <CopyChip
              value={status.key_fingerprint}
              copiedMsg={t('toast.copied')}
              copyFailedMsg={t('toast.copyFailed')}
              onCopied={(m) => pushToast('ok', m)}
            />
          )}
        </div>
      </aside>

      {/* Main Content */}
      <main className="main-area">
        <header className="topbar">
          <div>
            <h1 className="page-title">{pageMeta[nav].title}</h1>
            <p className="page-desc">{pageMeta[nav].desc}</p>
          </div>
          <div className="topbar-actions">
            {status && (
              <span className={`badge ${status.staging.dirty ? 'badge-warn' : 'badge-ok'}`}>
                {status.staging.dirty ? <AlertTriangle size={12} /> : <CheckCircle2 size={12} />}
                {status.staging.state}
              </span>
            )}
            <Button
              size="sm"
              icon={<Languages size={14} />}
              title={t('action.langSwitch')}
              onClick={() => {
                const next = toggleLocale();
                pushToast('info', next === 'zh-CN' ? '已切换至简体中文' : 'Switched to English');
              }}
            >
              {locale === 'zh-CN' ? 'EN' : '中文'}
            </Button>
            <Button
              size="sm"
              icon={<RefreshCw size={14} className={loadingStatus ? 'spin' : ''} />}
              onClick={() => void refreshAll(false)}
            >
              {t('action.refresh')}
            </Button>
            <Button
              size="sm"
              className="icon-btn"
              title={theme === 'dark' ? t('action.themeToLight') : t('action.themeToDark')}
              aria-label={theme === 'dark' ? t('action.themeToLight') : t('action.themeToDark')}
              onClick={() => {
                const next = theme === 'dark' ? 'light' : 'dark';
                setTheme(next);
                pushToast('info', next === 'dark' ? t('toast.themeDark') : t('toast.themeLight'));
              }}
            >
              {theme === 'dark' ? <Sun size={15} /> : <Moon size={15} />}
            </Button>
          </div>
        </header>

        {/* Quick Init Banner when project is not yet initialized */}
        {status && !status.config_loaded && (
          <div className="card" style={{ marginBottom: 16, borderColor: 'var(--accent)', background: 'var(--accent-soft)' }}>
            <div className="card-header" style={{ marginBottom: 8 }}>
              <h2 className="card-title">
                <KeyRound size={16} color="var(--accent)" />
                {t('init.bannerTitle')}
              </h2>
            </div>
            <p style={{ fontSize: 13, color: 'var(--ink-secondary)', marginTop: 0, marginBottom: 12 }}>
              {t('init.bannerDesc')}
            </p>
            <div className="row">
              <input
                className="input"
                style={{ maxWidth: 280 }}
                value={initId}
                onChange={(e) => setInitId(e.target.value)}
                placeholder={t('init.projectPlaceholder')}
              />
              <select
                className="select"
                style={{ maxWidth: 160 }}
                value={initEngine}
                onChange={(e) => setInitEngine(e.target.value as 'unity' | 'godot' | 'generic')}
              >
                <option value="unity">Unity</option>
                <option value="godot">Godot</option>
                <option value="generic">Generic</option>
              </select>
              <Button
                variant="primary"
                loading={initBusy}
                disabledReason={initDisabledReason}
                onUnavailableClick={notifyUnavailable}
                onClick={() => void handleInit()}
              >
                {t('init.btn')}
              </Button>
            </div>
          </div>
        )}

        {/* ==================== TAB 1: QUICK PROTECT & DIFF EXPORT ==================== */}
        {nav === 'quick' && (
          <section className="stack view-enter">
            {/* Asset Protection Radar */}
            <div className="grid-4">
              <div className="metric-tile">
                <div className="metric-label">{t('quick.radarProtectable')}</div>
                <div className="metric-val" style={{ color: 'var(--accent)' }}>
                  {scan?.protectable_images ?? 0}
                </div>
                <div className="metric-sub">8×8 DCT + RS(16,8)</div>
              </div>
              <div className="metric-tile">
                <div className="metric-label">{t('quick.radarGuarded')}</div>
                <div className="metric-val" style={{ color: 'var(--ok)' }}>
                  {scan?.guarded_images ?? 0}
                </div>
                <div className="metric-sub">{t('quick.radarGuardedSub')}</div>
              </div>
              <div className="metric-tile">
                <div className="metric-label">{t('quick.radarJSON')}</div>
                <div className="metric-val">{scan?.canary_json_files ?? 0}</div>
                <div className="metric-sub">Level 1 + Level 2</div>
              </div>
              <div className="metric-tile">
                <div className="metric-label">{t('quick.radarEngine')}</div>
                <div className="metric-val" style={{ fontSize: 16, textTransform: 'uppercase' }}>
                  {status?.engine || '—'} · {status?.project_id || 'N/A'}
                </div>
                <div className="metric-sub">{status?.key_fingerprint || '—'}</div>
              </div>
            </div>

            {/* Project Asset Scanner + One-Click Export All ZIP */}
            <div className="card">
              <div className="card-header">
                <h2 className="card-title">
                  <FolderArchive size={16} color="var(--accent)" />
                  {t('quick.scanTitle')}
                </h2>
                <div className="row">
                  <Button size="sm" icon={<RefreshCw size={13} />} onClick={() => void refreshAll(false)}>
                    {t('quick.scanBtn')}
                  </Button>
                  <Button
                    size="sm"
                    variant="primary"
                    icon={<Download size={14} />}
                    loading={batchBusy}
                    disabledReason={projectZipDisabledReason}
                    onUnavailableClick={notifyUnavailable}
                    onClick={() => void handleExportProjectZip()}
                  >
                    {t('quick.exportProjectZip')}
                  </Button>
                </div>
              </div>

              {!scan || scan.items.length === 0 ? (
                <div style={{ fontSize: 13, color: 'var(--ink-muted)' }}>{t('quick.scanEmpty')}</div>
              ) : (
                <div className="asset-list">
                  {scan.items.map((item) => (
                    <div
                      key={item.rel_path}
                      className="list-item list-item-clickable"
                      data-selected={selectedAssetPath === item.rel_path ? 'true' : 'false'}
                      onClick={() => handleSelectScannedAsset(item.rel_path, item.kind)}
                    >
                      <div className="row" style={{ gap: 8 }}>
                        {item.kind === 'image' ? (
                          <ImageIcon size={15} color="var(--accent)" />
                        ) : (
                          <FileJson size={15} color="var(--ok)" />
                        )}
                        <div>
                          <div style={{ fontFamily: 'var(--font-mono)', fontSize: 12.5, fontWeight: 600 }}>
                            {item.rel_path}
                          </div>
                          <div style={{ fontSize: 11.5, color: 'var(--ink-muted)' }}>
                            {formatBytes(item.size_bytes)}
                            {item.kind === 'image' && item.width ? ` · ${item.width}×${item.height}` : ''}
                            {item.kind === 'json' ? ` · ${item.float_count ?? 0} floats` : ''}
                          </div>
                        </div>
                      </div>
                      {item.action === 'protect' ? (
                        <span className="badge badge-ok">{t('quick.badgeProtect')}</span>
                      ) : item.action === 'skip_guarded' ? (
                        <span className="badge badge-warn">
                          {t('quick.badgeGuarded', { reason: item.guard_reason || 'guard' })}
                        </span>
                      ) : (
                        <span className="badge badge-neutral">{t('quick.badgeNoFloats')}</span>
                      )}
                    </div>
                  ))}
                </div>
              )}
            </div>

            {/* 3-Mode Interactive Workbench */}
            <div className="row" style={{ justifyContent: 'space-between' }}>
              <SegmentedControl
                value={quickMode}
                onChange={(v) => {
                  setQuickMode(v);
                  if (v === 'json' && !jsonDiff && !jsonBusy) {
                    void runJSONPreview({ filename: 'balance_sample.json', content: SAMPLE_BALANCE_JSON });
                  }
                }}
                options={[
                  { value: 'image', label: t('quick.modeImage') },
                  { value: 'json', label: t('quick.modeJSON') },
                  { value: 'batch', label: t('quick.modeBatch') },
                ]}
              />
            </div>

            {/* Mode A: Image Watermark & Export */}
            {quickMode === 'image' && (
              <div className="grid-2" style={{ alignItems: 'start' }}>
                <div className="card stack">
                  <div className="card-header" style={{ marginBottom: 0 }}>
                    <h2 className="card-title">
                      <ImageIcon size={16} color="var(--accent)" />
                      {labFilename}
                    </h2>
                    <Button
                      size="sm"
                      onClick={() => {
                        setLabRelPath('');
                        setLabImgB64('');
                        setLabFilename('sample_character.png');
                        setSelectedAssetPath('');
                        void runLabPreview({ useSample: true, filename: 'sample_character.png', relPath: '', imgB64: '' });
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
                      const f = files[0];
                      const b64 = await fileToBase64(f);
                      setLabRelPath('');
                      setLabFilename(f.name);
                      setLabImgB64(b64);
                      setSelectedAssetPath('');
                      void runLabPreview({ relPath: '', imgB64: b64, filename: f.name, useSample: false });
                    }}
                  />

                  <div>
                    <div className="field-label">
                      <span>{t('lab.strength')}</span>
                      <span style={{ fontFamily: 'var(--font-mono)' }}>{labStrength}</span>
                    </div>
                    <input
                      className="range"
                      type="range"
                      min={6}
                      max={32}
                      step={1}
                      value={labStrength}
                      onChange={(e) => setLabStrength(Number(e.target.value))}
                    />
                  </div>
                  <div className="grid-2">
                    <div>
                      <div className="field-label">
                        <span>{t('lab.jpeg')}</span>
                        <span style={{ fontFamily: 'var(--font-mono)' }}>Q{labJpegQ}</span>
                      </div>
                      <input
                        className="range"
                        type="range"
                        min={50}
                        max={95}
                        step={5}
                        value={labJpegQ}
                        onChange={(e) => setLabJpegQ(Number(e.target.value))}
                      />
                    </div>
                    <div>
                      <div className="field-label">
                        <span>{t('lab.crop')}</span>
                        <span style={{ fontFamily: 'var(--font-mono)' }}>{labCropOff}px</span>
                      </div>
                      <input
                        className="range"
                        type="range"
                        min={1}
                        max={15}
                        step={1}
                        value={labCropOff}
                        onChange={(e) => setLabCropOff(Number(e.target.value))}
                      />
                    </div>
                  </div>

                  <div className="row">
                    <Button
                      variant="primary"
                      loading={labBusy}
                      icon={<Sparkles size={14} />}
                      onClick={() => void runLabPreview()}
                    >
                      {t('lab.runBtn')}
                    </Button>
                    <Button
                      icon={<Download size={14} />}
                      disabledReason={wmDownloadDisabledReason}
                      onUnavailableClick={notifyUnavailable}
                      onClick={() => {
                        if (!labRes?.watermarked_png_b64) return;
                        const base = labRes.filename.replace(/^.*[\\/]/, '').replace(/\.[^.]+$/, '');
                        const outName = `${base}_watermarked.png`;
                        downloadBase64File(labRes.watermarked_png_b64, outName, 'image/png');
                        pushToast('ok', t('quick.toastDownloadOk', { name: outName }));
                      }}
                    >
                      {t('quick.downloadWM')}
                    </Button>
                    <Button
                      icon={<Download size={14} />}
                      disabledReason={wmDownloadDisabledReason}
                      onUnavailableClick={notifyUnavailable}
                      onClick={() => {
                        if (!labRes?.heatmap_png_b64) return;
                        const base = labRes.filename.replace(/^.*[\\/]/, '').replace(/\.[^.]+$/, '');
                        const outName = `${base}_heatmap20x.png`;
                        downloadBase64File(labRes.heatmap_png_b64, outName, 'image/png');
                        pushToast('ok', t('quick.toastDownloadOk', { name: outName }));
                      }}
                    >
                      {t('quick.downloadHeat')}
                    </Button>
                  </div>

                  {labRes && !labRes.skipped && (
                    <div className="stack" style={{ gap: 8 }}>
                      <div className="list-item">
                        <span>{t('lab.psnrLabel')}</span>
                        <span className={`badge ${labRes.psnr >= 38 ? 'badge-ok' : 'badge-warn'}`}>
                          {labRes.psnr.toFixed(2)} dB · {t('lab.blocksUnit', { count: labRes.blocks_used })}
                        </span>
                      </div>
                      <div className="list-item">
                        <span>{t('lab.cleanExtract')}</span>
                        <span className={`badge ${labRes.clean_extract?.matched ? 'badge-ok' : 'badge-danger'}`}>
                          {labRes.clean_extract?.matched
                            ? t('lab.hitPct', { pct: (labRes.clean_extract.confidence * 100).toFixed(0) })
                            : t('lab.miss')}
                        </span>
                      </div>
                      {labRes.jpeg_attack && (
                        <div className="list-item">
                          <span>{t('lab.jpegExtract', { q: labRes.jpeg_attack.quality })}</span>
                          <span className={`badge ${labRes.jpeg_attack.result.matched ? 'badge-ok' : 'badge-warn'}`}>
                            {labRes.jpeg_attack.result.matched
                              ? t('lab.hitJpeg', { ecc: labRes.jpeg_attack.result.ecc_fixed })
                              : t('lab.miss')}
                          </span>
                        </div>
                      )}
                      {labRes.crop_attack && (
                        <div className="list-item">
                          <span>{t('lab.cropExtract', { off: labRes.crop_attack.offset_x })}</span>
                          <span className={`badge ${labRes.crop_attack.result.matched ? 'badge-ok' : 'badge-warn'}`}>
                            {labRes.crop_attack.result.matched
                              ? t('lab.hitCrop', { x: labRes.crop_attack.result.phase_x, y: labRes.crop_attack.result.phase_y })
                              : t('lab.miss')}
                          </span>
                        </div>
                      )}
                    </div>
                  )}
                </div>

                {/* Right Comparator */}
                <div className="card stack">
                  <div className="card-header" style={{ marginBottom: 0 }}>
                    <h2 className="card-title">
                      {labRes ? `${labRes.width}×${labRes.height}` : '—'}
                    </h2>
                    <SegmentedControl
                      value={labView}
                      onChange={setLabView}
                      options={[
                        { value: 'heat', label: t('lab.tabHeat') },
                        { value: 'wm', label: t('lab.tabWm') },
                        { value: 'pureHeat', label: t('lab.tabPureHeat') },
                      ]}
                    />
                  </div>

                  {labRes?.skipped ? (
                    <div
                      style={{
                        padding: 24,
                        borderRadius: 'var(--radius-md)',
                        background: 'var(--warn-soft)',
                        border: '1px solid rgba(217, 119, 6, 0.35)',
                        textAlign: 'center',
                      }}
                    >
                      <AlertTriangle size={28} color="var(--warn)" style={{ marginBottom: 8 }} />
                      <div style={{ fontWeight: 700, fontSize: 15 }}>{t('lab.guardTriggered')}</div>
                      <div style={{ fontSize: 13, color: 'var(--ink-secondary)', marginTop: 6 }}>
                        {t('lab.guardReason', { reason: labRes.guard_reason || 'guard' })}
                      </div>
                      {labRes.original_png_b64 && (
                        <img
                          src={toDataURL(labRes.original_png_b64)}
                          alt={labRes.filename}
                          style={{ maxHeight: 220, marginTop: 14, borderRadius: 8 }}
                        />
                      )}
                    </div>
                  ) : labRes && labRes.watermarked_png_b64 && labRes.heatmap_png_b64 ? (
                    labView === 'pureHeat' ? (
                      <div className="compare-frame" style={{ cursor: 'default' }}>
                        <img
                          src={toDataURL(labRes.heatmap_png_b64)}
                          alt="20x heatmap"
                          className="compare-img"
                        />
                        <span className="compare-tag" style={{ left: 10 }}>
                          {t('lab.pureHeatTag')}
                        </span>
                      </div>
                    ) : (
                      <ImageComparator
                        leftSrc={toDataURL(labRes.original_png_b64)}
                        rightSrc={toDataURL(labView === 'heat' ? labRes.heatmap_png_b64 : labRes.watermarked_png_b64)}
                        leftLabel={t('lab.origLabel')}
                        rightLabel={
                          labView === 'heat'
                            ? t('lab.heatLabel')
                            : t('lab.wmLabel', { psnr: labRes.psnr.toFixed(2) })
                        }
                      />
                    )
                  ) : null}
                </div>
              </div>
            )}

            {/* Mode B: JSON Canary Diff & Export */}
            {quickMode === 'json' && (
              <div className="card stack">
                <div className="card-header" style={{ marginBottom: 0 }}>
                  <h2 className="card-title">
                    <FileJson size={16} color="var(--ok)" />
                    {jsonFilename}
                  </h2>
                  <div className="row">
                    <Button
                      size="sm"
                      loading={jsonBusy}
                      onClick={() => void runJSONPreview({ filename: 'balance_sample.json', content: SAMPLE_BALANCE_JSON })}
                    >
                      {t('quick.jsonSampleBtn')}
                    </Button>
                    <Button
                      size="sm"
                      variant="primary"
                      icon={<Download size={14} />}
                      disabledReason={jsonDownloadDisabledReason}
                      onUnavailableClick={notifyUnavailable}
                      onClick={() => {
                        if (!jsonDiff) return;
                        const base = jsonDiff.filename.replace(/^.*[\\/]/, '').replace(/\.json$/i, '');
                        const outName = `${base}_canary.json`;
                        downloadTextFile(jsonDiff.protected_json, outName, 'application/json;charset=utf-8');
                        pushToast('ok', t('quick.toastDownloadOk', { name: outName }));
                      }}
                    >
                      {t('quick.downloadJSON')}
                    </Button>
                  </div>
                </div>

                <Dropzone
                  accept=".json,application/json"
                  title={t('quick.jsonDropTitle')}
                  subtitle={t('quick.jsonDropSub')}
                  onFiles={async (files) => {
                    const f = files[0];
                    const text = await f.text();
                    void runJSONPreview({ filename: f.name, content: text });
                  }}
                />

                {jsonDiff && (
                  <>
                    <div className="row">
                      <span className="badge badge-accent">
                        {t('quick.jsonMutated', {
                          count: jsonDiff.mutated_count,
                          err: jsonDiff.max_rel_error_pct.toFixed(5),
                        })}
                      </span>
                      <span className={`badge ${jsonDiff.level2_matched ? 'badge-ok' : 'badge-warn'}`}>
                        {jsonDiff.level2_matched
                          ? t('quick.jsonLevel2Ok', { p: formatPValue(jsonDiff.simulated_p_value) })
                          : t('quick.jsonLevel2Low', { count: jsonDiff.mutated_count })}
                      </span>
                    </div>

                    <div style={{ overflowX: 'auto' }}>
                      <table className="data-table">
                        <thead>
                          <tr>
                            <th>{t('quick.colField')}</th>
                            <th>{t('quick.colOrig')}</th>
                            <th>{t('quick.colWm')}</th>
                            <th>{t('quick.colErr')}</th>
                            <th>{t('quick.colTail')}</th>
                          </tr>
                        </thead>
                        <tbody>
                          {jsonDiff.entries.slice(0, 40).map((e) => (
                            <tr key={e.json_path}>
                              <td style={{ fontFamily: 'var(--font-mono)', fontSize: 12 }}>{e.json_path}</td>
                              <td style={{ fontFamily: 'var(--font-mono)' }}>{e.original}</td>
                              <td style={{ fontFamily: 'var(--font-mono)', color: 'var(--accent)', fontWeight: 600 }}>
                                {e.watermarked}
                              </td>
                              <td style={{ fontFamily: 'var(--font-mono)' }}>{e.rel_error_pct.toFixed(5)}%</td>
                              <td>
                                <span className="badge badge-ok" style={{ fontFamily: 'var(--font-mono)' }}>
                                  …{e.controlled_tail}
                                </span>
                              </td>
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    </div>
                  </>
                )}
              </div>
            )}

            {/* Mode C: Batch Drag-and-Drop ZIP Export */}
            {quickMode === 'batch' && (
              <div className="card stack">
                <Dropzone
                  accept="image/png,image/jpeg,image/webp,.json"
                  multiple
                  title={t('quick.batchDropTitle')}
                  subtitle={t('quick.batchDropSub')}
                  onFiles={async (files) => {
                    const loaded = await Promise.all(
                      files.map(async (f) => ({ name: f.name, size: f.size, content_b64: await fileToBase64(f) })),
                    );
                    setBatchFiles((prev) => [...prev, ...loaded]);
                  }}
                />

                {batchFiles.length > 0 && (
                  <div className="row">
                    {batchFiles.map((f, idx) => (
                      <span key={`${f.name}-${idx}`} className="badge badge-neutral">
                        {f.name} ({formatBytes(f.size)})
                      </span>
                    ))}
                  </div>
                )}

                <div className="row" style={{ justifyContent: 'space-between' }}>
                  <label className="row" style={{ fontSize: 13, cursor: 'pointer' }}>
                    <input
                      type="checkbox"
                      checked={batchIncludeHeat}
                      onChange={(e) => setBatchIncludeHeat(e.target.checked)}
                    />
                    <span>{t('quick.batchIncludeHeat')}</span>
                  </label>
                  <div className="row">
                    <Button
                      size="sm"
                      disabledReason={batchFiles.length === 0 ? t('forensics.disabledClearEmpty') : undefined}
                      onUnavailableClick={notifyUnavailable}
                      onClick={() => setBatchFiles([])}
                    >
                      {t('forensics.clear')}
                    </Button>
                    <Button
                      variant="primary"
                      icon={<Download size={14} />}
                      loading={batchBusy}
                      disabledReason={batchDropDisabledReason}
                      onUnavailableClick={notifyUnavailable}
                      onClick={() => void handleBatchDroppedZip()}
                    >
                      {t('quick.batchRunBtn')}
                    </Button>
                  </div>
                </div>

                {batchRes && (
                  <div className="stack" style={{ gap: 10 }}>
                    <div className="row">
                      <span className="badge badge-ok">{batchRes.zip_name}</span>
                      <span className="badge badge-accent">{batchRes.result.seal_file}</span>
                      <CopyChip
                        value={batchRes.result.seal_sha256}
                        display={`SHA-256 ${batchRes.result.seal_sha256.slice(0, 16)}…`}
                        copiedMsg={t('toast.copied')}
                        copyFailedMsg={t('toast.copyFailed')}
                        onCopied={(m) => pushToast('ok', m)}
                      />
                    </div>
                    <table className="data-table">
                      <thead>
                        <tr>
                          <th>{t('seals.colPath')}</th>
                          <th>Status</th>
                          <th>Metrics</th>
                          <th>{t('seals.colProvider')}</th>
                        </tr>
                      </thead>
                      <tbody>
                        {batchRes.result.items.map((it) => (
                          <tr key={it.rel_path}>
                            <td style={{ fontFamily: 'var(--font-mono)', fontSize: 12 }}>{it.rel_path}</td>
                            <td>
                              <span
                                className={`badge ${
                                  it.status === 'protected'
                                    ? 'badge-ok'
                                    : it.status === 'skipped_guarded'
                                      ? 'badge-warn'
                                      : 'badge-neutral'
                                }`}
                              >
                                {it.status}
                              </span>
                            </td>
                            <td style={{ fontFamily: 'var(--font-mono)', fontSize: 12 }}>
                              {it.psnr ? `PSNR ${it.psnr.toFixed(2)} dB` : it.mutated_floats ? `${it.mutated_floats} floats` : it.guard_reason || '—'}
                            </td>
                            <td>{it.provider}</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}
              </div>
            )}
          </section>
        )}

        {/* ==================== TAB 2: 4-STEP ENCRYPTED RELEASE PIPELINE ==================== */}
        {nav === 'release' && (
          <section className="stack view-enter">
            {/* Live WAL State Bar */}
            <div className="card">
              <div className="wal-pipeline">
                {WAL_STATES.map((s) => (
                  <div
                    key={s}
                    className="wal-step"
                    data-current={status?.staging.state === s ? 'true' : 'false'}
                    data-clean={s === 'CLEAN' ? 'true' : 'false'}
                  >
                    {s}
                  </div>
                ))}
              </div>
            </div>

            {/* Step 1: Pre-release Leak Audit */}
            <div className="card step-card stack" data-state={step1State}>
              <div className="card-header" style={{ marginBottom: 0 }}>
                <h2 className="card-title">
                  <span className="step-badge">1</span>
                  {t('rel.step1Title')}
                </h2>
              </div>
              <p style={{ margin: 0, fontSize: 13, color: 'var(--ink-secondary)' }}>{t('rel.step1Desc')}</p>
              <div className="row">
                <input
                  className="input"
                  style={{ maxWidth: 260, fontFamily: 'var(--font-mono)' }}
                  value={auditTarget}
                  onChange={(e) => setAuditTarget(e.target.value)}
                  placeholder="."
                />
                <select
                  className="select"
                  style={{ maxWidth: 150 }}
                  value={auditEngine}
                  onChange={(e) => setAuditEngine(e.target.value)}
                >
                  <option value="auto">{t('audit.engineAuto')}</option>
                  <option value="unity">Unity</option>
                  <option value="godot">Godot</option>
                </select>
                <Button
                  variant="primary"
                  icon={<ShieldAlert size={14} />}
                  loading={auditBusy}
                  disabledReason={auditDisabledReason}
                  onUnavailableClick={notifyUnavailable}
                  onClick={() => void handleAudit()}
                >
                  {t('audit.runBtn')}
                </Button>
              </div>
              {auditRes && (
                <div className="stack" style={{ gap: 10 }}>
                  <div className="grid-3">
                    <div className="metric-tile">
                      <div className="metric-label">{t('audit.highCard')}</div>
                      <div className="metric-val" style={{ color: auditRes.report.high.length ? 'var(--danger)' : 'var(--ok)' }}>
                        {auditRes.report.high.length}
                      </div>
                    </div>
                    <div className="metric-tile">
                      <div className="metric-label">{t('audit.warnCard')}</div>
                      <div className="metric-val" style={{ color: 'var(--warn)' }}>
                        {auditRes.report.warnings.length}
                      </div>
                    </div>
                    <div className="metric-tile">
                      <div className="metric-label">{t('audit.passCard')}</div>
                      <div className="metric-val" style={{ color: 'var(--ok)' }}>
                        {auditRes.report.passed.length}
                      </div>
                    </div>
                  </div>
                  {[...auditRes.report.high, ...auditRes.report.warnings].map((f, idx) => (
                    <div key={`${f.rule_id}-${idx}`} className="list-item">
                      <div>
                        <div style={{ fontWeight: 600, fontSize: 13 }}>{f.message}</div>
                        {f.remediation && (
                          <div style={{ fontSize: 12, color: 'var(--ink-secondary)', marginTop: 4 }}>
                            {t('audit.remediation', { text: f.remediation })}
                          </div>
                        )}
                      </div>
                      <span className={`badge ${f.severity === 'high' ? 'badge-danger' : 'badge-warn'}`}>{f.rule_id}</span>
                    </div>
                  ))}
                </div>
              )}
            </div>

            {/* Step 2: Safe Backup & Inject */}
            <div className="card step-card stack" data-state={step2State}>
              <div className="card-header" style={{ marginBottom: 0 }}>
                <h2 className="card-title">
                  <span className="step-badge">2</span>
                  {t('rel.step2Title')}
                </h2>
              </div>
              <p style={{ margin: 0, fontSize: 13, color: 'var(--ink-secondary)' }}>{t('rel.step2Desc')}</p>
              <div className="row">
                <input
                  className="input"
                  style={{ maxWidth: 260, fontFamily: 'var(--font-mono)' }}
                  value={buildId}
                  onChange={(e) => setBuildId(e.target.value)}
                  placeholder="build_id (optional, e.g. v1.0.0)"
                />
                <Button
                  variant="primary"
                  icon={<Layers size={14} />}
                  loading={applyBusy}
                  disabledReason={applyDisabledReason}
                  onUnavailableClick={notifyUnavailable}
                  onClick={() => void handleStageApply()}
                >
                  {t('wal.apply')}
                </Button>
              </div>
              {applyRes && (
                <div className="row">
                  <span className="badge badge-ok">{applyRes.build_id}</span>
                  <span className="badge badge-neutral">
                    {applyRes.protected_images} img · {applyRes.skipped_images} skipped · {applyRes.canary_files} JSON
                  </span>
                  <CopyChip
                    value={applyRes.seal_sha256}
                    display={`seal ${applyRes.seal_sha256.slice(0, 14)}…`}
                    copiedMsg={t('toast.copied')}
                    copyFailedMsg={t('toast.copyFailed')}
                    onCopied={(m) => pushToast('ok', m)}
                  />
                </div>
              )}
            </div>

            {/* Step 3: Final Encrypted Packaging Guide */}
            <div className="card step-card stack" data-state={step3State}>
              <div className="card-header" style={{ marginBottom: 0 }}>
                <h2 className="card-title">
                  <span className="step-badge">3</span>
                  {t('rel.step3Title')}
                </h2>
                {toolchain && <span className="badge badge-accent">{toolchain.packaging.engine.toUpperCase()}</span>}
              </div>
              <p style={{ margin: 0, fontSize: 13, color: 'var(--ink-secondary)' }}>{t('rel.step3Desc')}</p>

              {toolchain && (
                <>
                  <ol className="checklist">
                    {(locale === 'zh-CN' ? toolchain.packaging.checklist_zh : toolchain.packaging.checklist_en).map((line, i) => (
                      <li key={i}>{line}</li>
                    ))}
                  </ol>
                  <div style={{ fontSize: 12.5, color: 'var(--ink-muted)', marginTop: 4 }}>{t('rel.wrapTip')}</div>
                  <div className="row">
                    <CopyChip
                      value={toolchain.packaging.wrap_command}
                      copiedMsg={t('toast.copied')}
                      copyFailedMsg={t('toast.copyFailed')}
                      onCopied={(m) => pushToast('ok', m)}
                    />
                  </div>
                </>
              )}

              <div className="row">
                <Button
                  icon={<Play size={14} />}
                  loading={buildBusy}
                  disabledReason={runBuildDisabledReason}
                  onUnavailableClick={notifyUnavailable}
                  onClick={() => void handleRunBuild()}
                >
                  {t('rel.runBuildBtn')}
                </Button>
              </div>
              {buildOutput && <pre className="code-block">{`$ ${buildOutput.command}\n${buildOutput.output}`}</pre>}
            </div>

            {/* Step 4: One-Click Safe Restore + SHA-256 Proof */}
            <div className="card step-card stack" data-state={step4State}>
              <div className="card-header" style={{ marginBottom: 0 }}>
                <h2 className="card-title">
                  <span className="step-badge">4</span>
                  {t('rel.step4Title')}
                </h2>
              </div>
              <p style={{ margin: 0, fontSize: 13, color: 'var(--ink-secondary)' }}>{t('rel.step4Desc')}</p>
              <div className="row">
                <Button
                  variant="primary"
                  icon={<RotateCcw size={14} />}
                  loading={restoreBusy}
                  disabledReason={restoreDisabledReason}
                  onUnavailableClick={notifyUnavailable}
                  onClick={() => void handleStageRestore(false)}
                >
                  {t('wal.restore')}
                </Button>
                <Button
                  icon={<Download size={14} />}
                  disabledReason={latestSealDisabledReason}
                  onUnavailableClick={notifyUnavailable}
                  onClick={() => void handleDownloadSeal(latestSeal)}
                >
                  {t('rel.downloadLatestSeal')}
                </Button>
              </div>

              {restoreRes?.conflicts && restoreRes.conflicts.length > 0 && (
                <div
                  className="row"
                  style={{
                    justifyContent: 'space-between',
                    padding: 12,
                    borderRadius: 'var(--radius-sm)',
                    background: 'var(--warn-soft)',
                    border: '1px solid rgba(217, 119, 6, 0.3)',
                  }}
                >
                  <div style={{ fontSize: 13 }}>
                    <strong>{t('wal.conflictTitle')}</strong>
                    {restoreRes.conflicts.join(', ')}. {t('wal.conflictHint')}
                  </div>
                  <Button size="sm" variant="danger" onClick={() => void handleStageRestore(true)}>
                    {t('wal.forceRestore')}
                  </Button>
                </div>
              )}

              {restoreRes?.verified_files && restoreRes.verified_files.length > 0 && (
                <div className="stack" style={{ gap: 8 }}>
                  <div style={{ fontSize: 13, fontWeight: 600, color: 'var(--ok)' }}>{t('rel.verifiedTitle')}</div>
                  <table className="data-table">
                    <thead>
                      <tr>
                        <th>{t('seals.colPath')}</th>
                        <th>Original SHA-256</th>
                        <th>Restored SHA-256</th>
                        <th>Exact</th>
                      </tr>
                    </thead>
                    <tbody>
                      {restoreRes.verified_files.map((vf) => (
                        <tr key={vf.rel_path}>
                          <td style={{ fontFamily: 'var(--font-mono)', fontSize: 12 }}>{vf.rel_path}</td>
                          <td style={{ fontFamily: 'var(--font-mono)', fontSize: 11.5 }}>{vf.original_sha256.slice(0, 16)}…</td>
                          <td style={{ fontFamily: 'var(--font-mono)', fontSize: 11.5 }}>{vf.restored_sha256.slice(0, 16)}…</td>
                          <td>
                            <span className={`badge ${vf.byte_exact ? 'badge-ok' : 'badge-danger'}`}>
                              {vf.byte_exact ? 'SHA-256 MATCH' : 'MISMATCH'}
                            </span>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </div>
          </section>
        )}

        {/* ==================== TAB 3: HARDENING & TOOLCHAIN (PRD §7) ==================== */}
        {nav === 'toolchain' && (
          <section className="stack view-enter">
            <div className="card stack">
              <div className="card-header" style={{ marginBottom: 0 }}>
                <h2 className="card-title">
                  <Wrench size={16} color="var(--accent)" />
                  {t('tc.externalTitle')}
                </h2>
                {toolchain && (
                  <span className="badge badge-accent">Active Provider: {toolchain.active_wm_provider}</span>
                )}
              </div>
              <p style={{ margin: 0, fontSize: 13, color: 'var(--ink-secondary)' }}>{t('tc.externalDesc')}</p>

              <div className="grid-2">
                {(toolchain?.external_wheels || []).map((w) => (
                  <div key={w.id} className="card stack" style={{ padding: 16, gap: 10 }}>
                    <div className="row" style={{ justifyContent: 'space-between' }}>
                      <strong style={{ fontSize: 14.5 }}>{w.name}</strong>
                      <span
                        className={`badge ${
                          w.active ? 'badge-ok' : w.detected ? 'badge-accent' : 'badge-warn'
                        }`}
                      >
                        {w.active ? t('tc.statusActive') : w.detected ? t('tc.statusDetected') : t('tc.statusMissing')}
                      </span>
                    </div>
                    <div className="row">
                      <span className="badge badge-neutral">{w.license}</span>
                      <span className="badge badge-neutral">{w.isolation}</span>
                    </div>
                    <div style={{ fontSize: 13, color: 'var(--ink-primary)' }}>
                      {locale === 'zh-CN' ? w.summary_zh : w.summary_en}
                    </div>
                    <div style={{ fontSize: 12.5, color: 'var(--ink-secondary)' }}>
                      <strong>{t('tc.protects')}</strong>
                      {locale === 'zh-CN' ? w.protects_zh : w.protects_en}
                    </div>
                    <div style={{ fontSize: 12.5, color: 'var(--ink-secondary)' }}>
                      <strong>{t('tc.setup')}</strong>
                      {locale === 'zh-CN' ? w.setup_hint_zh : w.setup_hint_en}
                    </div>
                    {w.install_cmd && (
                      <CopyChip
                        value={w.install_cmd}
                        copiedMsg={t('toast.copied')}
                        copyFailedMsg={t('toast.copyFailed')}
                        onCopied={(m) => pushToast('ok', m)}
                      />
                    )}
                    {w.config_snippet && <pre className="code-block">{w.config_snippet}</pre>}
                  </div>
                ))}
              </div>
            </div>

            {/* Interactive Godot PCK AES-256 Key Generator */}
            <div className="card stack">
              <div className="card-header" style={{ marginBottom: 0 }}>
                <h2 className="card-title">
                  <KeyRound size={16} color="var(--ok)" />
                  {t('tc.godotKeyTitle')}
                </h2>
                <Button
                  variant="primary"
                  size="sm"
                  loading={pckBusy}
                  icon={<Lock size={14} />}
                  onClick={() => void handleGeneratePCKKey()}
                >
                  {t('tc.godotKeyBtn')}
                </Button>
              </div>
              <p style={{ margin: 0, fontSize: 13, color: 'var(--ink-secondary)' }}>{t('tc.godotKeyDesc')}</p>
              {pckResult && (
                <div className="stack" style={{ gap: 8 }}>
                  <CopyChip
                    value={pckResult.key_hex}
                    copiedMsg={t('toast.copied')}
                    copyFailedMsg={t('toast.copyFailed')}
                    onCopied={(m) => pushToast('ok', m)}
                  />
                  <pre className="code-block">{pckResult.snippet}</pre>
                </div>
              )}
            </div>

            {/* Built-in 6 Pure-Go Core Libraries */}
            <div className="card">
              <div className="card-header">
                <h2 className="card-title">
                  <ShieldCheck size={16} color="var(--ok)" />
                  {t('tc.builtinTitle')}
                </h2>
              </div>
              <table className="data-table">
                <thead>
                  <tr>
                    <th>Module</th>
                    <th>License</th>
                    <th>Role</th>
                    <th>Status</th>
                  </tr>
                </thead>
                <tbody>
                  {(toolchain?.builtin_libraries || []).map((lib) => (
                    <tr key={lib.module}>
                      <td style={{ fontFamily: 'var(--font-mono)', fontSize: 12 }}>{lib.module}</td>
                      <td>
                        <span className="badge badge-neutral">{lib.license}</span>
                      </td>
                      <td>{locale === 'zh-CN' ? lib.role_zh : lib.role_en}</td>
                      <td>
                        <span className="badge badge-ok">{lib.status}</span>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </section>
        )}

        {/* ==================== TAB 4: FORENSICS & EVIDENCE VAULT ==================== */}
        {nav === 'forensics' && (
          <section className="stack view-enter">
            <div className="card stack">
              <Dropzone
                accept="image/png,image/jpeg,image/webp,.json"
                multiple
                title={t('forensics.dropTitle')}
                subtitle={t('forensics.dropSub')}
                onFiles={async (files) => {
                  const loaded = await Promise.all(
                    files.map(async (f) => ({ name: f.name, size: f.size, content_b64: await fileToBase64(f) })),
                  );
                  setVerifyFiles((prev) => [...prev, ...loaded]);
                  pushToast('info', t('forensics.toastAdded', { count: loaded.length }));
                }}
              />
              {verifyFiles.length > 0 && (
                <div className="row">
                  {verifyFiles.map((f, idx) => (
                    <span key={`${f.name}-${idx}`} className="badge badge-neutral">
                      {f.name} ({formatBytes(f.size)})
                    </span>
                  ))}
                </div>
              )}
              <div className="row">
                <Button
                  variant="primary"
                  icon={<FileSearch size={14} />}
                  loading={verifyBusy}
                  disabledReason={verifyRunDisabledReason}
                  onUnavailableClick={notifyUnavailable}
                  onClick={() => void handleVerifyForensics()}
                >
                  {t('forensics.runBtn')}
                </Button>
                <Button
                  icon={<Download size={14} />}
                  disabledReason={verifyExportDisabledReason}
                  onUnavailableClick={notifyUnavailable}
                  onClick={() => {
                    if (!verifyRes) return;
                    downloadTextFile(verifyRes.html_report, 'gameseal-forensics-report.html', 'text/html;charset=utf-8');
                    pushToast('ok', t('forensics.toastExported'));
                  }}
                >
                  {t('forensics.exportBtn')}
                </Button>
                <Button
                  variant="ghost"
                  disabledReason={verifyClearDisabledReason}
                  onUnavailableClick={notifyUnavailable}
                  onClick={() => {
                    setVerifyFiles([]);
                    setVerifyRes(null);
                  }}
                >
                  {t('forensics.clear')}
                </Button>
              </div>

              {verifyRes && (
                <div className="stack" style={{ gap: 10 }}>
                  <div style={{ fontWeight: 600, fontSize: 13.5 }}>
                    {t('forensics.resultTitle', {
                      matched: verifyRes.report.matched_files,
                      total: verifyRes.report.total_files,
                      seals: verifyRes.report.seals_loaded,
                    })}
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
                      {verifyRes.report.results.map((r, i) => (
                        <tr key={`${r.path}-${i}`}>
                          <td style={{ fontFamily: 'var(--font-mono)', fontSize: 12 }}>{r.path}</td>
                          <td>
                            <span className="badge badge-neutral">{r.mode}</span>
                          </td>
                          <td>
                            <span className={`badge ${r.matched ? 'badge-ok' : 'badge-danger'}`}>
                              {r.matched ? t('forensics.verdictHit') : t('forensics.verdictMiss')}
                            </span>
                          </td>
                          <td style={{ fontSize: 12.5 }}>
                            {r.kind === 'json' && r.p_value !== undefined && (
                              <div>
                                {t('forensics.pvalue', {
                                  p: formatPValue(r.p_value),
                                  hits: r.matched_tails ?? 0,
                                  total: r.total_candidates ?? 0,
                                })}
                              </div>
                            )}
                            {r.kind === 'image' && r.matched && (
                              <div>
                                Confidence {((r.confidence ?? 0) * 100).toFixed(0)}% · RS ECC {r.ecc_fixed ?? 0}B · φ=
                                {r.phase_x ?? 0},{r.phase_y ?? 0}
                              </div>
                            )}
                            {r.original_asset && (
                              <div style={{ color: 'var(--accent)', fontFamily: 'var(--font-mono)', fontSize: 11.5 }}>
                                {t('forensics.origAsset', { path: r.original_asset, buildId: r.build_id || '—' })}
                              </div>
                            )}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </div>

            {/* Evidence Vault */}
            <div className="grid-2" style={{ alignItems: 'start' }}>
              <div className="card stack">
                <div className="card-header" style={{ marginBottom: 0 }}>
                  <h2 className="card-title">
                    <Archive size={16} color="var(--accent)" />
                    {t('seals.listTitle', { count: seals.length })}
                  </h2>
                </div>
                {seals.length === 0 ? (
                  <div style={{ fontSize: 13, color: 'var(--ink-muted)' }}>{t('seals.empty')}</div>
                ) : (
                  seals.map((s) => (
                    <div
                      key={s.file}
                      className="list-item list-item-clickable"
                      data-selected={selectedSeal === s.file ? 'true' : 'false'}
                      onClick={() => void handleInspectSeal(s.file)}
                    >
                      <div>
                        <div style={{ fontFamily: 'var(--font-mono)', fontSize: 12.5, fontWeight: 600 }}>{s.file}</div>
                        <div style={{ fontSize: 11.5, color: 'var(--ink-muted)', marginTop: 2 }}>
                          {s.build_id} · {s.created_at}
                        </div>
                      </div>
                      <div className="row" style={{ gap: 6 }}>
                        <span className={`badge ${s.public_ok ? 'badge-ok' : 'badge-danger'}`}>
                          {s.public_ok ? t('seals.publicOk') : t('seals.publicBad')}
                        </span>
                        <Button
                          size="sm"
                          icon={<Download size={12} />}
                          onClick={(e) => {
                            e.stopPropagation();
                            void handleDownloadSeal(s.file);
                          }}
                        >
                          {t('seals.download')}
                        </Button>
                      </div>
                    </div>
                  ))
                )}
              </div>

              <div className="card stack">
                <div className="card-header" style={{ marginBottom: 0 }}>
                  <h2 className="card-title">
                    <Lock size={16} color="var(--ok)" />
                    {t('seals.detailTitle')}
                  </h2>
                </div>
                {sealBusy ? (
                  <div style={{ fontSize: 13, color: 'var(--ink-muted)' }}>{t('seals.decrypting')}</div>
                ) : !sealDetail ? (
                  <div style={{ fontSize: 13, color: 'var(--ink-muted)' }}>{t('seals.detailEmpty')}</div>
                ) : (
                  <div className="stack" style={{ gap: 10 }}>
                    <div className="row">
                      <span className="badge badge-ok">{t('seals.aeadOk')}</span>
                      <CopyChip
                        value={sealDetail.seal_sha256}
                        display={`SHA-256 ${sealDetail.seal_sha256.slice(0, 14)}…`}
                        copiedMsg={t('toast.copied')}
                        copyFailedMsg={t('toast.copyFailed')}
                        onCopied={(m) => pushToast('ok', m)}
                      />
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
                        {sealDetail.payload.assets.map((a) => (
                          <tr key={a.rel_path}>
                            <td style={{ fontFamily: 'var(--font-mono)', fontSize: 12 }}>{a.rel_path}</td>
                            <td style={{ fontFamily: 'var(--font-mono)' }}>{a.asset_tag}</td>
                            <td>{a.psnr ? `${a.psnr.toFixed(2)} dB` : '—'}</td>
                            <td>{a.provider}</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                    {sealDetail.payload.canaries && sealDetail.payload.canaries.length > 0 && (
                      <div style={{ fontSize: 12.5, color: 'var(--ink-secondary)' }}>
                        {t('seals.canaryNote', { count: sealDetail.payload.canaries.length })}
                      </div>
                    )}
                  </div>
                )}
              </div>
            </div>
          </section>
        )}

        {/* ==================== TAB 5: SETTINGS & LOGS ==================== */}
        {nav === 'settings' && (
          <section className="stack view-enter">
            <div className="card stack">
              <div className="card-header" style={{ marginBottom: 0 }}>
                <h2 className="card-title">
                  <FileCode2 size={16} color="var(--accent)" />
                  {t('config.title')}
                </h2>
                <Button
                  variant="primary"
                  size="sm"
                  icon={<Save size={14} />}
                  loading={savingYaml}
                  disabledReason={saveConfigDisabledReason}
                  onUnavailableClick={notifyUnavailable}
                  onClick={() => void handleSaveConfig()}
                >
                  {t('config.save')}
                </Button>
              </div>
              <textarea
                className="textarea textarea-code"
                value={yamlText}
                onChange={(e) => setYamlText(e.target.value)}
                placeholder={t('config.placeholder')}
              />
            </div>

            <div className="card stack">
              <div className="card-header" style={{ marginBottom: 0 }}>
                <h2 className="card-title">
                  <ScrollText size={16} color="var(--accent)" />
                  {t('logs.title')}
                </h2>
                <div className="row">
                  <SegmentedControl
                    value={logFilter}
                    onChange={setLogFilter}
                    options={[
                      { value: 'all', label: `${t('logs.filterAll')} (${logs.length})` },
                      { value: 'issues', label: `${t('logs.filterErrors')} (${issueCount})` },
                    ]}
                  />
                  <Button
                    size="sm"
                    icon={<Copy size={13} />}
                    disabledReason={copyLogsDisabledReason}
                    onUnavailableClick={notifyUnavailable}
                    onClick={() => void handleCopyAllLogs()}
                  >
                    {t('logs.copyAll')}
                  </Button>
                  <Button
                    size="sm"
                    variant="ghost"
                    icon={<Trash2 size={13} />}
                    disabledReason={clearLogsDisabledReason}
                    onUnavailableClick={notifyUnavailable}
                    onClick={() => void handleClearLogs()}
                  >
                    {t('logs.clearBtn')}
                  </Button>
                </div>
              </div>

              {logFile && (
                <div className="row" style={{ fontSize: 12, color: 'var(--ink-muted)' }}>
                  <Terminal size={13} />
                  <CopyChip
                    value={logFile}
                    copiedMsg={t('toast.copied')}
                    copyFailedMsg={t('toast.copyFailed')}
                    onCopied={(m) => pushToast('ok', m)}
                  />
                </div>
              )}

              {visibleLogs.length === 0 ? (
                <div style={{ fontSize: 13, color: 'var(--ink-muted)' }}>{t('logs.empty')}</div>
              ) : (
                <div className="log-list">
                  {visibleLogs.map((entry) => (
                    <div key={entry.id} className="log-row" data-level={entry.level}>
                      <span style={{ color: 'var(--ink-muted)' }}>{entry.time}</span>
                      <span
                        className={`badge ${
                          entry.level === 'error'
                            ? 'badge-danger'
                            : entry.level === 'warn'
                              ? 'badge-warn'
                              : 'badge-neutral'
                        }`}
                        style={{ justifySelf: 'start' }}
                      >
                        {entry.level === 'error' && <XCircle size={11} />}
                        {entry.level === 'warn' && <AlertTriangle size={11} />}
                        {entry.level}
                      </span>
                      <span style={{ color: 'var(--ink-secondary)' }}>{entry.source}</span>
                      <div>
                        <div style={{ fontWeight: 550 }}>{entry.message}</div>
                        {entry.detail && (
                          <div style={{ color: 'var(--ink-muted)', marginTop: 2, wordBreak: 'break-all' }}>{entry.detail}</div>
                        )}
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </div>
          </section>
        )}
      </main>

      <ToastHost
        toasts={toasts}
        onDismiss={(id) => setToasts((p) => p.filter((x) => x.id !== id))}
        dismissHint={t('toast.dismissHint')}
      />
    </div>
  );
}
