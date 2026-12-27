import React, { useEffect, useMemo, useRef, useState } from 'react';
import { useT } from '../../i18n';
import { errorMessage } from '../../lib/bridge';
import { clockTime, iptvApi, KEEP_CONTEXT, type IptvProgramme, type IptvReplayInfo } from '../../lib/iptv';
import { Icon } from '../icons/Icon';
import { useTicker, type PlayerController } from './usePlayer';
import { FlatSlider } from './Scrubber';

/** Re-renders every 30 s so programme states move. */
function useNow(): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const id = window.setInterval(() => setNow(Date.now()), 30000);
    return () => window.clearInterval(id);
  }, []);
  return now;
}

function dayStart(now: number, offset: number): number {
  const d = new Date(now);
  d.setHours(0, 0, 0, 0);
  d.setDate(d.getDate() - offset);
  return d.getTime();
}

/**
 * A replayed IPTV programme's bar in the player: the programme's start and
 * stop clock times around a scrubber from start to stop. Dragging asks the
 * catch-up address for a new starting time; the end of the programme goes on
 * to the next guide entry or back to live.
 */
export const ReplayBar: React.FC<{ ctl: PlayerController }> = ({ ctl }) => {
  const tr = useT();
  const s = ctl.snap;
  const clock = ctl.clock;
  const total = s.duration > 0 ? s.duration : 0;
  const [dragging, setDragging] = useState<number | null>(null);
  // snap.timePos only moves the layout on a seek; the clock is the live
  // playhead between mpv's reports, as on the file scrubber.
  const [, setTick] = useState(0);
  useTicker(() => setTick((n) => (n + 1) % 1000000));
  const startMs = s.replayStartMs ?? 0;
  const stopMs = s.replayStopMs ?? 0;
  const shown = dragging !== null ? dragging : Math.max(0, Math.min(total, clock.now()));
  const commit = () => {
    if (dragging === null) return;
    const v = dragging;
    setDragging(null);
    if (total > 0) ctl.seek(v, false);
  };
  const start = clockTime(startMs + shown * 1000);
  return (
    <div className="absolute inset-0 flex min-w-0 items-center gap-3 pr-4 pl-4">
      <span className="flex shrink-0 items-center gap-2">
        <span className="text-white/85">
          <Icon name="history" size={13} still />
        </span>
        <span className="text-[11px] font-bold tracking-[0.08em] text-white">{tr('iptv.player.replay')}</span>
      </span>
      <span className="t-xs min-w-0 max-w-[30%] shrink truncate font-semibold text-white/90" title={s.title}>
        {s.title}
      </span>
      <span className="t-num shrink-0 text-[12px] text-white/55">{clockTime(startMs)}</span>
      <div
        className="min-w-[80px] flex-1"
        onPointerUp={commit}
        onPointerCancel={() => setDragging(null)}
        onKeyUp={commit}
      >
        <FlatSlider
          value={Math.round(shown)}
          max={Math.max(1, Math.round(total))}
          onChange={(v) => setDragging(Math.max(0, Math.min(total, v)))}
          ariaLabel={tr('iptv.player.replaySeekAria')}
          className="w-full"
        />
      </div>
      <span className="t-num shrink-0 text-[12px] text-white/55">{clockTime(stopMs)}</span>
      {dragging !== null && <span className="t-num shrink-0 text-[12px] text-white/75">{start}</span>}
      <span className="flex-1" />
      <button
        type="button"
        onClick={() => {
          if (ctl.kind === 'sim' || !s.channelId) return;
          void iptvApi.play(s.channelId, KEEP_CONTEXT).catch(() => {});
        }}
        className="ease-ui t-xs flex h-7 shrink-0 items-center gap-1.5 rounded-full px-3 font-semibold text-white hover:bg-white/20"
        style={{ background: 'rgba(255,255,255,0.12)' }}
      >
        <Icon name="tv" size={12} still />
        {tr('iptv.player.backToLive')}
      </button>
    </div>
  );
};

function programmeOfDay(list: IptvProgramme[], now: number, offset: number): IptvProgramme[] {
  const from = dayStart(now, offset);
  const to = dayStart(now, offset - 1);
  return list.filter((p) => p.start >= from && p.start < to);
}

/**
 * The guide of the playing channel for replay: the last Days days of
 * programmes by day; a past programme opens in catch-up from its start, the
 * one on now goes back to live, later ones are not playable yet.
 */
export const GuideCard: React.FC<{ ctl: PlayerController; maxH: number; onClose?: () => void }> = ({ ctl, maxH, onClose }) => {
  const tr = useT();
  const channelId = ctl.snap.channelId ?? '';
  const now = useNow();
  const [info, setInfo] = useState<IptvReplayInfo | null>(null);
  const [err, setErr] = useState('');
  const [day, setDay] = useState(0);
  useEffect(() => {
    if (ctl.kind === 'sim' || !channelId) {
      setInfo(null);
      return;
    }
    let alive = true;
    setErr('');
    void iptvApi
      .replayGuide(channelId)
      .then((d) => alive && setInfo(d))
      .catch((e) => {
        if (!alive) return;
        setInfo(null);
        setErr(errorMessage(e));
      });
    return () => {
      alive = false;
    };
  }, [channelId, ctl.kind]);

  // Today plus the days before it, oldest first (today at the right).
  const tabs = useMemo(() => {
    if (!info?.catchup) return [];
    return Array.from({ length: Math.max(0, info.days) + 1 }, (_, k) => Math.max(0, info.days) - k);
  }, [info]);

  const replayStartMs = ctl.snap.replay && ctl.snap.channelId === channelId ? (ctl.snap.replayStartMs ?? 0) : 0;
  const chosenRef = useRef<HTMLButtonElement | null>(null);

  // Open on the replaying programme's day so it is shown and selected; without
  // one, today when it has programmes, else the newest day that has.
  useEffect(() => {
    if (!info?.catchup) return;
    const nowMs = Date.now();
    const days = Math.max(0, info.days);
    if (replayStartMs > 0) {
      for (let i = 0; i <= days; i++) {
        if (replayStartMs >= dayStart(nowMs, i) && replayStartMs < dayStart(nowMs, i - 1)) {
          if (programmeOfDay(info.programmes, nowMs, i).length > 0) {
            setDay(i);
            return;
          }
          break;
        }
      }
    }
    for (let i = 0; i <= days; i++) {
      if (programmeOfDay(info.programmes, nowMs, i).length > 0) {
        setDay(i);
        return;
      }
    }
    setDay(0);
  }, [info, channelId, replayStartMs]);

  // Bring the replaying entry into view when its day opens.
  useEffect(() => {
    chosenRef.current?.scrollIntoView?.({ block: 'nearest' });
  }, [info, day]);

  const list = useMemo(() => {
    if (!info?.catchup) return [];
    return programmeOfDay(info.programmes, now, day);
  }, [info, now, day]);

  const playLive = () => {
    if (ctl.kind === 'sim' || !channelId) return;
    void iptvApi.play(channelId, KEEP_CONTEXT).then(() => onClose?.()).catch((e) => setErr(errorMessage(e)));
  };
  const playReplay = (p: IptvProgramme) => {
    if (ctl.kind === 'sim' || !channelId) return;
    setErr('');
    void iptvApi.replay(channelId, KEEP_CONTEXT, p.start).then(() => onClose?.()).catch((e) => setErr(errorMessage(e)));
  };

  const dayLabel = (i: number) => {
    if (i === 0) return tr('iptv.player.today');
    const d = new Date(dayStart(now, i));
    const mm = String(d.getMonth() + 1).padStart(2, '0');
    const dd = String(d.getDate()).padStart(2, '0');
    return `${mm}-${dd}`;
  };
  const oldestStart = dayStart(now, Math.max(0, info?.days ?? 0));

  return (
    <div className="flex flex-col" style={{ maxHeight: maxH }}>
      <div className="flex h-12 shrink-0 items-center gap-3 pr-3 pl-4">
        <span className="t-base shrink-0 font-semibold text-white">{tr('iptv.player.guide')}</span>
        {info?.name && <span className="t-xs min-w-0 truncate text-white/45">{info.number > 0 ? `${info.number}  ${info.name}` : info.name}</span>}
      </div>
      {err && <div className="t-xs px-4 pb-2 text-[color:var(--err)]">{err}</div>}
      {info === null ? (
        <div className="flex justify-center py-6">
          <span className="busy-ring" />
        </div>
      ) : !info.catchup ? (
        <div className="t-xs px-4 py-5 text-white/45">{tr('iptv.player.replayNoChannel')}</div>
      ) : info.programmes.length === 0 ? (
        <div className="t-xs px-4 py-5 text-white/45">{tr('iptv.player.replayNoGuide')}</div>
      ) : (
        <>
          <div className="grid shrink-0 gap-1 px-3 pb-2" style={{ gridTemplateColumns: `repeat(${Math.max(1, tabs.length)}, minmax(0, 1fr))` }}>
            {tabs.map((off) => (
              <button
                key={off}
                type="button"
                onClick={() => setDay(off)}
                className={`ease-ui t-xs t-num h-7 w-full min-w-0 rounded-full px-0 text-center font-medium ${day === off ? 'text-white' : 'text-white/50 hover:text-white/80'}`}
                style={{ background: day === off ? 'rgba(255,255,255,0.16)' : 'rgba(255,255,255,0.06)' }}
              >
                {dayLabel(off)}
              </button>
            ))}
          </div>
          <div className="scroll-area min-h-0 flex-1 space-y-0.5 px-1.5 pb-1.5" style={{ scrollbarGutter: 'auto' }}>
            {list.length === 0 && <div className="t-xs px-3 py-4 text-white/45">{tr('iptv.player.replayNoGuide')}</div>}
            {list.map((p) => {
              const ended = p.stop <= now;
              const airing = p.start <= now && now < p.stop;
              const expired = ended && p.start < oldestStart;
              const selected = Boolean(ctl.snap.replay && ctl.snap.replayStartMs === p.start && ctl.snap.channelId === channelId);
              const disabled = !airing && (!ended || expired);
              return (
                <button
                  key={p.start}
                  ref={selected ? chosenRef : undefined}
                  type="button"
                  disabled={disabled}
                  onClick={() => (airing ? playLive() : playReplay(p))}
                  className="card-row !gap-3 !py-[7px] disabled:opacity-40"
                  data-on={selected}
                  title={p.desc ? `${p.title}\n${p.desc}` : p.title}
                >
                  <span className="t-num w-[42px] shrink-0 text-right text-[11px] font-semibold text-white/55">{clockTime(p.start)}</span>
                  <span className="min-w-0 flex-1">
                    <span className="t-xs block truncate font-semibold text-white/90">{p.title}</span>
                    <span className="t-xs mt-0.5 block text-white/40">
                      {clockTime(p.start)} – {clockTime(p.stop)}
                      {airing ? ` · ${tr('iptv.player.liveNow')}` : expired ? ` · ${tr('iptv.player.replayExpired')}` : ''}
                    </span>
                  </span>
                  {airing ? (
                    <span className="iptv-live-dot shrink-0" />
                  ) : ended && !expired ? (
                    <span className="flex shrink-0 items-center gap-1 text-[11px] font-medium text-white/65">
                      <Icon name="play" size={11} still />
                      {tr('iptv.player.replay')}
                    </span>
                  ) : null}
                </button>
              );
            })}
          </div>
        </>
      )}
    </div>
  );
};
