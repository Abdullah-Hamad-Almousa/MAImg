export interface Rect { x: number; y: number; width: number; height: number }
export interface Shape { rect: Rect; color: string }
export interface Info {
  name?: string;
  width: number;
  height: number;
  format: string;
  frameCount: number;
  delays: number[];
  loopCount: number;
}
interface Bridge {
  open(): Promise<Info | null>;
  openWebsite(): Promise<void>;
  preview(frame: number): Promise<string>;
  exportImage(options: { crop: Rect; shapes: Shape[] }): Promise<boolean>;
  cancelExport?(): Promise<void>;
}
declare global { interface Window { maiimg?: Bridge } }
export function bridge(): Bridge {
  if (!window.maiimg) throw new Error('The desktop image service is unavailable.');
  return window.maiimg;
}
