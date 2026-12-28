import type { SVGProps } from "react";

const base = (props: SVGProps<SVGSVGElement>) => ({
  width: 16, height: 16, viewBox: "0 0 16 16", fill: "none", stroke: "currentColor",
  strokeWidth: 1.6, strokeLinecap: "round" as const, strokeLinejoin: "round" as const, "aria-hidden": true, ...props,
});

export const ChevronLeft = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><path d="M10 3.5 5.5 8l4.5 4.5" /></svg>;
export const ChevronRight = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><path d="M6 3.5 10.5 8 6 12.5" /></svg>;
export const ChevronDown = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><path d="M3.5 6 8 10.5 12.5 6" /></svg>;
export const Plus = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><path d="M8 3v10M3 8h10" /></svg>;
export const Close = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><path d="m4 4 8 8M12 4l-8 8" /></svg>;
export const Pin = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><path d="M8 14s4.5-4 4.5-7.5a4.5 4.5 0 0 0-9 0C3.5 10 8 14 8 14Z" /><circle cx="8" cy="6.5" r="1.6" /></svg>;
export const Clock = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><circle cx="8" cy="8" r="5.8" /><path d="M8 4.8V8l2.2 1.4" /></svg>;
export const Note = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><path d="M3.5 4h9M3.5 8h9M3.5 12h5.5" /></svg>;
export const Repeat = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><path d="M11.5 2.5 13.5 4.5l-2 2" /><path d="M2.5 8V7a2.5 2.5 0 0 1 2.5-2.5h8.5" /><path d="M4.5 13.5 2.5 11.5l2-2" /><path d="M13.5 8v1a2.5 2.5 0 0 1-2.5 2.5H2.5" /></svg>;
export const Inbox = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><path d="M2.5 9.5 4 3.5h8l1.5 6v3h-11v-3Z" /><path d="M2.5 9.5h3.2l.8 1.5h3l.8-1.5h3.2" /></svg>;
export const Check = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><path d="m3.5 8.5 3 3 6-7" /></svg>;
export const Trash = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><path d="M3 4.5h10M6.5 4.5V3h3v1.5M4.5 4.5l.6 8.5h5.8l.6-8.5" /></svg>;
export const Edit = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><path d="M10.5 3 13 5.5 6 12.5H3.5V10L10.5 3Z" /></svg>;
export const Target = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><circle cx="8" cy="8" r="5.8" /><circle cx="8" cy="8" r="2.8" /><circle cx="8" cy="8" r="0.9" fill="currentColor" /></svg>;
export const Timeline = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><path d="M4 3v10" /><circle cx="4" cy="4.5" r="1.4" fill="currentColor" /><circle cx="4" cy="11" r="1.4" /><path d="M7.5 4.5h5.5M7.5 8h4M7.5 11.5h5" /></svg>;
export const ArrowUpRight = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><path d="M4.5 11.5 11.5 4.5M6 4.5h5.5V10" /></svg>;
export const Search = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><circle cx="7.2" cy="7.2" r="4.4" /><path d="m10.5 10.5 3 3" /></svg>;
export const Flag = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><path d="M3.8 2.8v10.5M3.8 3.2h7.6l-1.6 2.6 1.6 2.6H3.8" /></svg>;
export const Pause = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><path d="M6 4v8M10 4v8" /></svg>;
export const Reopen = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><path d="M3 6.5V3h3.5" /><path d="M3.4 3.4A5.5 5.5 0 1 1 2.8 9" /></svg>;
export const Archive = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><rect x="2.3" y="3" width="11.4" height="2.8" rx="0.8" /><path d="M3.4 5.8v6.4a1 1 0 0 0 1 1h7.2a1 1 0 0 0 1-1V5.8M6.5 8.6h3" /></svg>;
export const LinkIcon = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><path d="M6.8 9.2 9.2 6.8" /><path d="M5.6 11.8 4.4 13a2.4 2.4 0 0 1-3.4-3.4l1.6-1.6a2.4 2.4 0 0 1 3.4 0" transform="translate(1 -1)" /><path d="m9.4 4.2 1.2-1.2a2.4 2.4 0 0 1 3.4 3.4l-1.6 1.6a2.4 2.4 0 0 1-3.4 0" transform="translate(-0.6 0.6)" /></svg>;
export const Play = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><path d="M5 3.6 12.2 8 5 12.4V3.6Z" fill="currentColor" strokeLinejoin="round" /></svg>;
export const Coffee = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><path d="M3 6.5h8v3.2a3.2 3.2 0 0 1-3.2 3.2H6.2A3.2 3.2 0 0 1 3 9.7V6.5Z" /><path d="M11 7.3h1.3a1.7 1.7 0 0 1 0 3.4H11" /><path d="M5.2 3.5c0 .9.6 1.1.6 1.9M8.2 3.5c0 .9.6 1.1.6 1.9" /></svg>;
export const Sliders = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><path d="M3 4.5h10M3 8h10M3 11.5h10" /><circle cx="6" cy="4.5" r="1.4" fill="currentColor" /><circle cx="10.5" cy="8" r="1.4" fill="currentColor" /><circle cx="7" cy="11.5" r="1.4" fill="currentColor" /></svg>;
export const SkipForward = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><path d="M3.5 4.2 9.2 8l-5.7 3.8V4.2Z" /><path d="M12 4.2v7.6" /></svg>;
export const Copy = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><rect x="5.2" y="5.2" width="7.8" height="7.8" rx="1.6" /><path d="M10.8 5.2V4a1.4 1.4 0 0 0-1.4-1.4H4A1.4 1.4 0 0 0 2.6 4v5.4A1.4 1.4 0 0 0 4 10.8h1.2" /></svg>;
export const Eye = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><path d="M1.8 8s2.4-4 6.2-4 6.2 4 6.2 4-2.4 4-6.2 4-6.2-4-6.2-4Z" /><circle cx="8" cy="8" r="1.8" /></svg>;
export const CalendarIcon = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><rect x="2.5" y="3.5" width="11" height="10" rx="1.8" /><path d="M2.5 6.8h11M5.5 2.2v2.4M10.5 2.2v2.4" /></svg>;
export const Spark = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><path d="M8 2.2 9.5 6.5 13.8 8 9.5 9.5 8 13.8 6.5 9.5 2.2 8 6.5 6.5 8 2.2Z" /></svg>;
export const Lock = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><rect x="3.5" y="7" width="9" height="6.5" rx="1.5" /><path d="M5.5 7V5.2a2.5 2.5 0 0 1 5 0V7" /></svg>;
export const Wind = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><path d="M2.5 6.2h7.2a1.8 1.8 0 1 0-1.8-1.8M2.5 9.2h9.5a1.8 1.8 0 1 1-1.8 1.8M2.5 12.2h4.8" /></svg>;
export const Sun = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><circle cx="8" cy="8" r="3" /><path d="M8 2v1.6M8 12.4V14M2 8h1.6M12.4 8H14M3.8 3.8l1.1 1.1M11.1 11.1l1.1 1.1M12.2 3.8l-1.1 1.1M4.9 11.1l-1.1 1.1" /></svg>;
export const Moon = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><path d="M12.8 9.8A5.2 5.2 0 1 1 6.2 3.2a4.3 4.3 0 0 0 6.6 6.6Z" /></svg>;
export const Palette = (p: SVGProps<SVGSVGElement>) => <svg {...base(p)}><path d="M8 2.4a5.6 5.6 0 1 0 0 11.2h.9a1.4 1.4 0 0 0 1-2.4 1.3 1.3 0 0 1 1-2.2h1.3A1.8 1.8 0 0 0 14 7.2 5.4 5.4 0 0 0 8 2.4Z" /><circle cx="5.4" cy="7.2" r="0.7" fill="currentColor" /><circle cx="7.6" cy="5.2" r="0.7" fill="currentColor" /><circle cx="10.4" cy="6" r="0.7" fill="currentColor" /></svg>;
