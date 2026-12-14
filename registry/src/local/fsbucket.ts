// Local-dev Bucket over the filesystem. Objects live under
// <root>/skills/<tag>/v<N>/<path> mirroring the R2 layout, with a sidecar
// .content-type file per object. Node-only module.

import { mkdirSync, readFileSync, writeFileSync, existsSync } from "node:fs";
import { dirname, join, resolve, sep } from "node:path";
import type { Bucket, ObjectBody } from "../store/store.ts";

export class FsBucket implements Bucket {
  private root: string;
  constructor(root: string) {
    this.root = root;
  }

  private objectPath(key: string): string {
    const full = resolve(join(this.root, key));
    if (full !== this.root && !full.startsWith(this.root + sep)) {
      throw new Error(`bucket key escapes root: ${key}`);
    }
    return full;
  }

  async put(key: string, bytes: Uint8Array, contentType: string): Promise<void> {
    const full = this.objectPath(key);
    mkdirSync(dirname(full), { recursive: true });
    writeFileSync(full, bytes);
    writeFileSync(full + ".content-type", contentType);
  }

  async get(key: string): Promise<ObjectBody | null> {
    const full = this.objectPath(key);
    if (!existsSync(full)) return null;
    const bytes = new Uint8Array(readFileSync(full));
    const meta = full + ".content-type";
    const contentType = existsSync(meta) ? readFileSync(meta, "utf-8") : "application/octet-stream";
    return { bytes, contentType };
  }
}
