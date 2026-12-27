import React, { useEffect, useRef, useState } from 'react';
import { useApp } from '../context/AppStore';
import { errorMessage, isMyGoDesktop, onDesktopEvent } from '../lib/bridge';
import { formatBytes } from '../lib/servers';
import { appApi, mpvVersionLabel, previewAppInfo, REPO_URL, vLabel, type AppInfo, type DataDirProgress } from '../lib/appUpdate';
import { Button, SettingGroup, SettingRow } from './ui/Primitives';
import { Icon, type IconName } from './icons/Icon';
import { Sheet } from './ui/Overlay';
import { BrandMark } from './Sidebar';
import { openOnboarding } from './Onboarding';
import { useT } from '../i18n';

/** A settings row whose description can hold more than text (a path, a progress bar). */
const Row: React.FC<{ icon: IconName; label: string; desc?: React.ReactNode; searchDesc?: string; control?: React.ReactNode; last?: boolean; extra?: React.ReactNode }> = ({ icon, label, desc, searchDesc, control, last, extra }) => (
  <div className={`relative flex min-h-[56px] items-center justify-between gap-4 px-4 py-3 ${last ? '' : 'hairline-b'}`} data-setting={label} data-setting-desc={searchDesc || undefined} data-setting-icon={icon}>
    <div className="flex min-w-0 flex-1 items-center gap-3">
      <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full" style={{ background: 'var(--ctl-base)', color: 'var(--ink-2)' }}>
        <Icon name={icon} size={16} still />
      </span>
      <div className="min-w-0 flex-1">
        <div className="t-base font-medium" style={{ color: 'var(--ink-1)' }}>
          {label}
        </div>
        {desc}
      </div>
    </div>
    {control && <div className="flex shrink-0 items-center gap-2">{control}</div>}
    {extra}
  </div>
);

const Bar: React.FC<{ value: number; running?: boolean }> = ({ value, running }) => (
  <div className="scrape-progress mt-2" data-running={running || undefined}>
    <div className="scrape-bar">
      <span style={{ width: `${Math.max(0, Math.min(100, value * 100))}%`, background: 'var(--accent)' }} />
    </div>
  </div>
);

type MoveAsk = { path: string; folder: string };

export const AboutSection: React.FC = () => {
  const tr = useT();
  const { showToast } = useApp();
  const desktop = isMyGoDesktop();
  const [info, setInfo] = useState<AppInfo | null>(() => (desktop ? null : previewAppInfo()));
  // Browser preview: ?datamove=confirm|copying opens the move sheet.
  const previewMove = desktop ? null : new URLSearchParams(window.location.search).get('datamove');
  const [ask, setAsk] = useState<MoveAsk | null>(() => (previewMove ? { path: 'D:/MyPlayerGO', folder: 'D:/' } : null));
  const [prog, setProg] = useState<DataDirProgress | null>(() => (previewMove === 'copying' ? { phase: 'copying', bytes: 412_000_000, total: 1_180_000_000 } : null));
  const shownAsk = useRef<MoveAsk | null>(null);
  if (ask) shownAsk.current = ask;

  useEffect(() => {
    if (!desktop) return;
    void appApi
      .info()
      .then(setInfo)
      .catch(() => {});
    return onDesktopEvent<DataDirProgress>('myplayergo:datadir', setProg);
  }, [desktop]);

  const version = info ? (/^\d/.test(info.version) ? tr('settings.about.version', { version: vLabel(info.version) }) : tr('settings.about.devVersion')) : '';
  const open = (url: string) => () => desktop && void appApi.openExternal(url).catch((e) => showToast(errorMessage(e)));

  const pick = async () => {
    if (!desktop) return;
    try {
      const folder = await appApi.pickFolder(tr('settings.about.pickMoveTitle'));
      if (!folder) return;
      const path = await appApi.dataDirTarget(folder);
      setProg(null);
      setAsk({ path, folder });
    } catch (e) {
      showToast(errorMessage(e));
    }
  };
  const start = async () => {
    if (!ask) return;
    try {
      setProg({ phase: 'copying', bytes: 0, total: 0 });
      await appApi.dataDirMove(ask.folder);
    } catch (e) {
      setProg({ phase: 'failed', bytes: 0, total: 0, error: errorMessage(e) });
    }
  };
  const busy = prog?.phase === 'copying' || prog?.phase === 'restarting';
  const a = shownAsk.current;

  return (
    <>
      <div className="card flex items-center gap-4 p-5">
        <BrandMark size={56} />
        <div className="min-w-0 flex-1">
          <div className="t-lg font-semibold">MyPlayerGO</div>
          <div className="t-xs t-num mt-0.5" style={{ color: 'var(--ink-3)', userSelect: 'text' }}>
            {version}
          </div>
        </div>
        <Button size="sm" variant="ghost" icon="sparkles" onClick={openOnboarding}>
          {tr('onboarding.reopen')}
        </Button>
      </div>

      <SettingGroup title={tr('settings.about.groupProject')}>
        <SettingRow
          icon="globe"
          label={tr('settings.about.repoLabel')}
          control={
            <Button size="sm" variant="ghost" glyph="arrow-up-right" onClick={open(info?.repoUrl || REPO_URL)}>
              github.com/WhiteBr1ck/MyPlayerGO
            </Button>
          }
        />
        <SettingRow
          icon="circle-alert"
          label={tr('settings.about.feedbackLabel')}
          control={
            <Button size="sm" variant="ghost" glyph="arrow-up-right" onClick={open((info?.repoUrl || REPO_URL) + '/issues')}>
              GitHub Issues
            </Button>
          }
        />
        <SettingRow
          icon="clipboard"
          label={tr('settings.about.licenseLabel')}
          control={
            <Button size="sm" variant="ghost" glyph="arrow-up-right" onClick={open((info?.repoUrl || REPO_URL) + '/blob/main/LICENSE')}>
              GPL-3.0
            </Button>
          }
        />
        <SettingRow
          icon="layers"
          label={tr('settings.about.thirdPartyLabel')}
          control={
            <Button size="sm" variant="ghost" glyph="arrow-up-right" onClick={open((info?.repoUrl || REPO_URL) + '/blob/main/THIRD_PARTY_NOTICES.md')}>
              {tr('settings.about.view')}
            </Button>
          }
        />
        <SettingRow
          icon="disc"
          label={tr('settings.general.engineLabel')}
          control={
            <span className="t-sm t-num" style={{ color: 'var(--ink-2)', userSelect: 'text' }}>
              {mpvVersionLabel(info?.mpvVersion || '')}
            </span>
          }
        />
        <SettingRow
          icon="eye-off"
          label={tr('settings.about.privacyLabel')}
          control={
            <span className="t-xs block max-w-[440px] text-right" style={{ color: 'var(--ink-3)' }}>
              {tr('settings.about.privacyDesc')}
            </span>
          }
        />
        {/* TMDB's required notice, on the right like the other rows' values. */}
        <SettingRow
          icon="film"
          label={tr('settings.about.metadataLabel')}
          last
          control={
            <span className="t-xs block max-w-[440px] text-right" style={{ color: 'var(--ink-3)' }}>
              {tr('settings.about.metadataDesc')}
            </span>
          }
        />
      </SettingGroup>

      <SettingGroup title={tr('settings.about.groupData')}>
        <Row
          icon="folder"
          label={tr('settings.general.dataDirLabel')}
          last
          desc={
            <>
              <div className="t-xs t-mono mt-0.5 truncate" style={{ color: 'var(--ink-3)', userSelect: 'text' }}>
                {info?.dataDir || ''}
              </div>
              {info?.dataDirMissing && (
                <div className="t-xs mt-0.5" style={{ color: 'var(--warn)' }}>
                  {tr('settings.about.dataDirMissing', { path: info.dataDirMissing })}
                </div>
              )}
              {info?.dataMoveError && (
                <div className="t-xs mt-0.5" style={{ color: 'var(--err)' }}>
                  {tr('settings.about.dataMoveFailed', { error: info.dataMoveError })}
                </div>
              )}
            </>
          }
          control={
            <>
              <Button size="sm" onClick={() => desktop && void appApi.dataDirOpen().catch((e) => showToast(errorMessage(e)))}>
                {tr('common.open')}
              </Button>
              <Button size="sm" onClick={() => void pick()}>
                {tr('settings.about.dataDirMove')}
              </Button>
            </>
          }
        />
      </SettingGroup>

      <Sheet
        open={ask !== null}
        onClose={() => !busy && setAsk(null)}
        dismissible={!busy}
        width={480}
        title={tr('settings.about.moveTitle')}
        footer={
          prog?.phase === 'copying' || prog?.phase === 'restarting' ? null : (
            <>
              <span className="flex-1" />
              <Button onClick={() => setAsk(null)}>{prog?.phase === 'failed' ? tr('common.close') : tr('common.cancel')}</Button>
              {prog?.phase !== 'failed' && (
                <Button variant="primary" onClick={() => void start()}>
                  {tr('settings.about.moveConfirm')}
                </Button>
              )}
            </>
          )
        }
      >
        <div className="space-y-4">
          <div>
            <div className="t-xs mb-1 font-semibold" style={{ color: 'var(--ink-3)' }}>
              {tr('settings.about.moveTo')}
            </div>
            <div className="t-sm t-mono break-all" style={{ color: 'var(--ink-1)', userSelect: 'text' }}>
              {a?.path}
            </div>
          </div>
          {prog?.phase === 'copying' || prog?.phase === 'restarting' ? (
            <div>
              <Bar value={prog.phase === 'restarting' ? 1 : prog.total > 0 ? prog.bytes / prog.total : 0} running={prog.phase === 'copying'} />
              <div className="t-xs t-num mt-1.5" style={{ color: 'var(--ink-3)' }}>
                {prog.phase === 'restarting' ? tr('settings.about.restarting') : tr('settings.about.copying', { done: formatBytes(prog.bytes), total: formatBytes(prog.total) })}
              </div>
            </div>
          ) : prog?.phase === 'failed' ? (
            <div className="t-sm" style={{ color: 'var(--err)' }}>
              {prog.error}
            </div>
          ) : (
            <div className="t-sm" style={{ color: 'var(--ink-2)' }}>
              {tr('settings.about.moveNote')}
            </div>
          )}
        </div>
      </Sheet>
    </>
  );
};
