/** About page: the app's version, data folder and mpv (AppInfo in internal/service/datadir.go). */
export interface AppInfo {
  version: string;
  /** Set up by the installer: updates install themselves. */
  installed: boolean;
  dataDir: string;
  defaultDataDir: string;
  dataDirMissing?: string;
  dataMoveError?: string;
  mpvVersion: string;
  repoUrl: string;
}

/** A data move or import (myplayergo:datadir). */
export interface DataDirProgress {
  phase: 'copying' | 'restarting' | 'failed';
  bytes: number;
  total: number;
  error?: string;
}

export const REPO_URL = 'https://github.com/WhiteBr1ck/MyPlayerGO';

async function call<T>(method: string, ...args: unknown[]): Promise<T> {
  if (!window.mygo?.call) throw new Error(`Desktop bridge unavailable for ${method}`);
  return (await window.mygo.call(`AppAPI.${method}`, ...args)) as T;
}

export const appApi = {
  info: () => call<AppInfo>('AppInfo'),
  dataDirOpen: () => call<void>('DataDirOpen'),
  /** Where data moved to folder would go (folder itself, or folder\\MyPlayerGO when it isn't empty). */
  dataDirTarget: (folder: string) => call<string>('DataDirTarget', folder),
  dataDirMove: (folder: string) => call<void>('DataDirMove', folder),
  pickFolder: (title: string) => call<string>('PickFolder', title),
  openExternal: (url: string) => call<void>('OpenExternal', url),
};

export function previewAppInfo(): AppInfo {
  return {
    version: '0.0.1',
    installed: true,
    dataDir: 'C:\\Users\\you\\AppData\\Roaming\\MyPlayerGO',
    defaultDataDir: 'C:\\Users\\you\\AppData\\Roaming\\MyPlayerGO',
    mpvVersion: 'mpv v0.42.0-229-gd32c910be Copyright (C) 2000-2026 mpv/MPlayer/mplayer2 projects',
    repoUrl: REPO_URL,
  };
}

/** "mpv v0.42.0-229-g..." -> "mpv 0.42.0". */
export function mpvVersionLabel(raw: string): string {
  const m = /v?(\d+\.\d+(?:\.\d+)?)/.exec(raw || '');
  return m ? `mpv ${m[1]}` : 'mpv';
}

/** "0.0.3" -> "v0.0.3": versions are written with a v everywhere. */
export function vLabel(v?: string): string {
  const s = (v || '').trim().replace(/^[vV]/, '');
  return s ? `v${s}` : '';
}
