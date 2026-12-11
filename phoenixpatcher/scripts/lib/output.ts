import { lstatSync } from "node:fs";
import { link, rename } from "node:fs/promises";

export function checkOutput(destination: string, force: boolean, type: "file" | "directory" = "file") {
    const existing = lstatSync(destination, { throwIfNoEntry: false });
    if (!existing) {
        return false;
    }
    if (!force) {
        throw new Error(`Output path already exists: ${destination}. Use --force (-f) to overwrite it.`);
    }
    if (type === "directory" ? !existing.isDirectory() : !existing.isFile()) {
        const description = type === "directory" ? "directory" : "regular file";
        throw new Error(`Output path is not a ${description}: ${destination}`);
    }
    return true;
}

export async function publishFile(staging: string, destination: string, force: boolean) {
    checkOutput(destination, force);
    if (force) {
        await rename(staging, destination);
    } else {
        await link(staging, destination);
    }
}
