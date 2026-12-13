// Frame decoding for the remote desktop protocol (internal/desktop/session.go).
//   1 = JPEG tile  [1][u16 x][u16 y][u16 w][u16 h][jpeg]
//   2 = frame end  [2][u32 seq]
//   3 = H.264 AU   [3][u8 key][u32 seq][annex-b]

export interface Sink { ctx: CanvasRenderingContext2D; ack: (seq: number) => void; onFrame: () => void; onError: (msg: string) => void; }

export class JpegDecoder {
  private chain: Promise<void> = Promise.resolve();
  constructor(private s: Sink) {}
  push(buf: ArrayBuffer) {
    const v = new DataView(buf);
    if (v.getUint8(0) === 1) {
      const x = v.getUint16(1), y = v.getUint16(3);
      const blob = new Blob([new Uint8Array(buf, 9)], { type: 'image/jpeg' });
      const bmp = createImageBitmap(blob);
      this.chain = this.chain.then(async () => {
        try { const b = await bmp; this.s.ctx.drawImage(b, x, y); b.close(); } catch { /* skip bad tile */ }
      });
    } else if (v.getUint8(0) === 2) {
      const seq = v.getUint32(1);
      this.chain = this.chain.then(() => { this.s.ack(seq); this.s.onFrame(); });
    }
  }
  close() {}
}

export const h264Supported = () => typeof (window as any).VideoDecoder === 'function';

/** codecFromSPS builds "avc1.PPCCLL" from the first SPS NAL in an Annex-B access unit. */
function codecFromSPS(au: Uint8Array): string | null {
  for (let i = 0; i + 4 < au.length; i++) {
    if (au[i] === 0 && au[i + 1] === 0 && (au[i + 2] === 1 || (au[i + 2] === 0 && au[i + 3] === 1))) {
      const s = au[i + 2] === 1 ? i + 3 : i + 4;
      if ((au[s] & 0x1f) === 7 && s + 3 < au.length) {
        const h = (n: number) => n.toString(16).padStart(2, '0');
        return `avc1.${h(au[s + 1])}${h(au[s + 2])}${h(au[s + 3])}`;
      }
    }
  }
  return null;
}

export class H264Decoder {
  private dec: any = null;
  private seqs: number[] = [];
  private configured = false;
  private ts = 0;
  constructor(private s: Sink, private w: () => [number, number]) {}
  push(buf: ArrayBuffer) {
    const v = new DataView(buf);
    if (v.getUint8(0) !== 3) return;
    const key = v.getUint8(1) === 1;
    const seq = v.getUint32(2);
    const au = new Uint8Array(buf, 6);
    if (!this.configured) {
      if (!key) { this.s.ack(seq); return; }
      const codec = codecFromSPS(au) ?? 'avc1.42E01F';
      const VD = (window as any).VideoDecoder;
      this.dec = new VD({
        output: (f: any) => {
          const [w, h] = this.w();
          this.s.ctx.drawImage(f, 0, 0, w, h);
          f.close();
          const q = this.seqs.shift();
          if (q != null) this.s.ack(q);
          this.s.onFrame();
        },
        error: (e: Error) => this.s.onError('Video decoding failed: ' + e.message),
      });
      this.dec.configure({ codec, optimizeForLatency: true, hardwareAcceleration: 'prefer-hardware' });
      this.configured = true;
    }
    if (this.dec.state !== 'configured') return;
    this.seqs.push(seq);
    const Chunk = (window as any).EncodedVideoChunk;
    this.dec.decode(new Chunk({ type: key ? 'key' : 'delta', timestamp: (this.ts += 16666), data: au }));
  }
  reset() { try { this.dec?.close(); } catch { /* closed */ } this.dec = null; this.configured = false; this.seqs = []; }
  close() { this.reset(); }
}
