import { useSyncExternalStore } from "react";
import type {
  Connection, FlowSettings, FlowSnapshot, Occurrence, ShareLinkResponse, SheetState, TimeProfilesResponse, WorkdayItem,
} from "./types";

export interface Toast {
  id: number;
  message: string;
  undo?: () => void;
}

function detectShareToken(): string | null {
  if (typeof window === "undefined") return null;
  const match = window.location.pathname.match(/^\/s\/([^/]+)\/?$/);
  if (!match) return null;
  try {
    return decodeURIComponent(match[1]);
  } catch {
    return match[1];
  }
}

const INITIAL_SHARE_TOKEN = detectShareToken();

export interface CalState {
  /** Strictly true when booted on /s/:token public share route. */
  readOnly: boolean;
  shareToken: string | null;
  shareInvalid: boolean;
  authenticated: boolean;
  authChecked: boolean;
  reloginUrl: string;
  connection: Connection;
  /** first successful load done — afterwards we never show a blank loading page */
  ready: boolean;
  flow: FlowSnapshot | null;
  /** server now_ms - client Date.now() at last snapshot fetch */
  clockOffsetMs: number;
  flowBusy: boolean;
  /** what the user just tapped, so the UI can respond before the server round-trip */
  pending: { kind: "working" | "resting" | "free"; todoId?: string | null; eventId?: string | null } | null;
  sheet: SheetState | null;
  settingsOpen: boolean;
  helpOpen: boolean;
  upcomingOpen: boolean;
  upcomingLoading: boolean;
  upcomingEvents: Occurrence[];
  upcomingWorkdays: WorkdayItem[];
  timeProfiles: TimeProfilesResponse | null;
  flowSettings: FlowSettings | null;
  shareLink: ShareLinkResponse | null;
  toast: Toast | null;
  notice: string;
  /** todo ids deleted locally, awaiting the undo window before the server cancel */
  hidden: string[];
}

let state: CalState = {
  readOnly: INITIAL_SHARE_TOKEN !== null,
  shareToken: INITIAL_SHARE_TOKEN,
  shareInvalid: false,
  authenticated: false,
  authChecked: INITIAL_SHARE_TOKEN !== null,
  reloginUrl: "/auth/login",
  connection: "offline",
  ready: false,
  flow: null,
  clockOffsetMs: 0,
  flowBusy: false,
  pending: null,
  sheet: null,
  settingsOpen: false,
  helpOpen: false,
  upcomingOpen: false,
  upcomingLoading: false,
  upcomingEvents: [],
  upcomingWorkdays: [],
  timeProfiles: null,
  flowSettings: null,
  shareLink: null,
  toast: null,
  notice: "",
  hidden: [],
};

const listeners = new Set<() => void>();
const subscribe = (listener: () => void) => {
  listeners.add(listener);
  return () => listeners.delete(listener);
};

export const getState = () => state;

export function setState(patch: Partial<CalState> | ((current: CalState) => Partial<CalState>)) {
  state = { ...state, ...(typeof patch === "function" ? patch(state) : patch) };
  listeners.forEach((listener) => listener());
}

/** Select a stable slice of state. Selectors must return existing references, not new objects. */
export function useCal<T>(selector: (current: CalState) => T): T {
  return useSyncExternalStore(subscribe, () => selector(state));
}
