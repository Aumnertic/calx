import type { SVGProps } from "react";

type P = SVGProps<SVGSVGElement>;
const base = (props: P) => ({
  width: 20, height: 20, viewBox: "0 0 20 20", fill: "none", stroke: "currentColor",
  strokeWidth: 1.6, strokeLinecap: "round" as const, strokeLinejoin: "round" as const, "aria-hidden": true, ...props,
});

export const Plus = (p: P) => <svg {...base(p)}><path d="M10 4.5v11M4.5 10h11" /></svg>;
export const More = (p: P) => <svg {...base(p)} fill="currentColor" stroke="none"><circle cx="4.5" cy="10" r="1.4" /><circle cx="10" cy="10" r="1.4" /><circle cx="15.5" cy="10" r="1.4" /></svg>;
export const Play = (p: P) => <svg {...base(p)} fill="currentColor" stroke="none"><path d="M7 4.8v10.4a.6.6 0 0 0 .9.5l8.2-5.2a.6.6 0 0 0 0-1L7.9 4.3a.6.6 0 0 0-.9.5Z" /></svg>;
export const Check = (p: P) => <svg {...base(p)}><path d="m4.5 10.5 3.5 3.5 7.5-8" /></svg>;
export const Close = (p: P) => <svg {...base(p)}><path d="m5.5 5.5 9 9M14.5 5.5l-9 9" /></svg>;
export const Cup = (p: P) => <svg {...base(p)}><path d="M4 8h10v3.5A4.5 4.5 0 0 1 9.5 16h-1A4.5 4.5 0 0 1 4 11.5V8Z" /><path d="M14 9h1.2a2 2 0 0 1 0 4H14" /><path d="M7 3.5c0 1 1 1 1 2M10.5 3.5c0 1 1 1 1 2" /></svg>;
export const Back = (p: P) => <svg {...base(p)}><path d="M8 5 3.5 9.5 8 14" /><path d="M4 9.5h7.5a5 5 0 0 1 5 5v.5" /></svg>;
export const Pause = (p: P) => <svg {...base(p)}><path d="M7.5 5v10M12.5 5v10" /></svg>;
export const Pencil = (p: P) => <svg {...base(p)}><path d="M12.8 4.2 15.8 7.2 7.5 15.5H4.5v-3l8.3-8.3Z" /></svg>;
export const Skip = (p: P) => <svg {...base(p)}><path d="M5 5.5 11 10l-6 4.5v-9ZM14.5 5v10" /></svg>;
export const Trash = (p: P) => <svg {...base(p)}><path d="M4.5 6h11M8 6V4.5h4V6M6 6l.7 9.5h6.6L14 6" /></svg>;
export const Sun = (p: P) => <svg {...base(p)}><circle cx="10" cy="10" r="3.2" /><path d="M10 2.8v1.6M10 15.6v1.6M2.8 10h1.6M15.6 10h1.6M4.9 4.9l1.1 1.1M14 14l1.1 1.1M4.9 15.1 6 14M14 6l1.1-1.1" /></svg>;
export const Moon = (p: P) => <svg {...base(p)}><path d="M15.5 12.2A6 6 0 0 1 7.8 4.5a6 6 0 1 0 7.7 7.7Z" /></svg>;
export const Sliders = (p: P) => <svg {...base(p)}><path d="M4 6h7M14 6h2M4 14h2M9 14h7" /><circle cx="12.5" cy="6" r="1.6" /><circle cx="7.5" cy="14" r="1.6" /></svg>;
export const Link = (p: P) => <svg {...base(p)}><path d="M8.5 11.5a3 3 0 0 0 4.2 0l2.3-2.3a3 3 0 0 0-4.2-4.2l-.8.8" /><path d="M11.5 8.5a3 3 0 0 0-4.2 0L5 10.8A3 3 0 0 0 9.2 15l.8-.8" /></svg>;
export const Exit = (p: P) => <svg {...base(p)}><path d="M8 4.5H5.5a1 1 0 0 0-1 1v9a1 1 0 0 0 1 1H8M11.5 6.5 15 10l-3.5 3.5M15 10H8" /></svg>;
export const Eye = (p: P) => <svg {...base(p)}><path d="M2.5 10s2.7-5 7.5-5 7.5 5 7.5 5-2.7 5-7.5 5-7.5-5-7.5-5Z" /><circle cx="10" cy="10" r="2.2" /></svg>;
export const Inbox = (p: P) => <svg {...base(p)}><path d="M3.5 11 5.5 5h9l2 6v4a1 1 0 0 1-1 1h-11a1 1 0 0 1-1-1v-4Z" /><path d="M3.5 11h4l1 2h3l1-2h4" /></svg>;
export const Copy = (p: P) => <svg {...base(p)}><rect x="7" y="7" width="8.5" height="8.5" rx="1.5" /><path d="M13 7V5.5A1 1 0 0 0 12 4.5H5.5a1 1 0 0 0-1 1V12a1 1 0 0 0 1 1H7" /></svg>;
export const ArrowUpRight = (p: P) => <svg {...base(p)}><path d="M7 13 13 7M8 7h5v5" /></svg>;
export const Reopen = (p: P) => <svg {...base(p)}><path d="M4.5 10a5.5 5.5 0 1 0 1.8-4.1" /><path d="M4.5 4.5v3h3" /></svg>;
export const Palette = (p: P) => <svg {...base(p)}><path d="M10 3.5a6.5 6.5 0 1 0 0 13c1 0 1.5-.6 1.5-1.3 0-1-.9-1.2-.9-2.1 0-.7.6-1.1 1.3-1.1h1.6a3 3 0 0 0 3-3c0-3-2.9-5.5-6.5-5.5Z" /><circle cx="6.8" cy="9" r=".9" fill="currentColor" /><circle cx="9.5" cy="6.5" r=".9" fill="currentColor" /><circle cx="13" cy="7.5" r=".9" fill="currentColor" /></svg>;
export const Chevron = (p: P) => <svg {...base(p)}><path d="m8 5 5 5-5 5" /></svg>;
export const Calendar = (p: P) => <svg {...base(p)}><rect x="3.5" y="4.5" width="13" height="12" rx="2" /><path d="M6.5 2.8v3M13.5 2.8v3M3.5 8.5h13" /></svg>;
export const Clock = (p: P) => <svg {...base(p)}><circle cx="10" cy="10" r="6.5" /><path d="M10 6.5V10l2.4 1.6" /></svg>;
export const Help = (p: P) => <svg {...base(p)}><circle cx="10" cy="10" r="6.8" /><path d="M8.1 8.1a2 2 0 1 1 2.8 1.8c-.6.3-.9.7-.9 1.4v.4" /><circle cx="10" cy="14" r=".7" fill="currentColor" stroke="none" /></svg>;
