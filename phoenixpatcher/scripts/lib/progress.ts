import { stripVTControlCharacters } from "node:util";

import type { Progress } from "../../src/shared/progress.ts";

export function trackBytes(onProgress: (completed: number) => void, onChunk?: (chunk: Uint8Array) => void) {
    let completed = 0;
    onProgress(completed);

    return new TransformStream<Uint8Array, Uint8Array>({
        transform(chunk, controller) {
            onChunk?.(chunk);
            completed += chunk.length;
            onProgress(completed);
            controller.enqueue(chunk);
        }
    });
}

export function createProgressDisplay() {
    const output = process.stderr;
    const interactive = output.isTTY && process.env.TERM !== "dumb";
    const color = interactive && output.hasColors();
    let active = false;
    let lastUpdate = -Infinity;

    function fit(text: string, width: number) {
        if (width <= 0) {
            return "";
        }
        const plain = stripVTControlCharacters(text).replace(/\p{Cc}/gu, "?");
        if (plain.length <= width) {
            return plain;
        }
        const head = Math.ceil((width - 1) / 2);
        const tail = width - 1 - head;
        return plain.slice(0, head) + "…" + plain.slice(plain.length - tail);
    }

    function draw(line: string) {
        output.write("\r\x1b[K" + line);
        active = true;
    }

    return {
        message(status: string) {
            if (interactive) {
                draw(fit(status, (output.columns || 80) - 1));
                lastUpdate = -Infinity;
            } else {
                console.error(status);
            }
        },
        update({ status, completed, total }: Progress) {
            if (!interactive) {
                return;
            }
            const now = performance.now();
            if (completed < total && now - lastUpdate < 100) {
                return;
            }
            lastUpdate = now;

            const fraction = Math.min(1, completed / total);
            const percent = String(Math.floor(fraction * 100)).padStart(3);
            const columns = output.columns || 80;
            const width = Math.max(1, Math.min(24, Math.floor(columns / 3), columns - 8));
            const filled = Math.floor(fraction * width);
            const done = "█".repeat(filled);
            const remaining = "░".repeat(width - filled);
            const bar = color ? `\x1b[36m${done}\x1b[2m${remaining}\x1b[0m` : done + remaining;
            const label = fit(status, columns - width - 8);
            draw(`${bar} ${percent}%  ${label}`);
        },
        finish() {
            if (active) {
                output.write("\n");
                active = false;
            }
        },
        clear() {
            if (active) {
                output.write("\r\x1b[K");
                active = false;
            }
        }
    };
}
