/*
 * Sample CUSTOM plugin for the Vencord DEVELOPMENT build.
 *
 * Copy this folder into a Vencord checkout at src/userplugins/helloPhoenixDev/,
 * rename the plugin, run `pnpm watch` (or `pnpm build --dev`), then install
 * with the Installer:  VencordInstallerCli --install-dev <vencord>/dist
 *
 * Anything under src/userplugins/ is auto-globbed into dev builds
 * (scripts/build/common.mjs -> globPlugins) and shows up in
 * Discord Settings -> Vencord -> Plugins. No registration needed.
 */

import { definePluginSettings } from "@api/Settings";
import { Logger } from "@utils/Logger";
import definePlugin, { OptionType } from "@utils/types";
import { FluxDispatcher } from "@webpack/common";

const logger = new Logger("HelloPhoenixDev");

const settings = definePluginSettings({
    greetOnStart: {
        type: OptionType.BOOLEAN,
        description: "Log a greeting when the plugin starts",
        default: true
    },
    shout: {
        type: OptionType.BOOLEAN,
        description: "Log the first words of every message you receive",
        default: false
    }
});

export default definePlugin({
    name: "HelloPhoenixDev",
    description: "Sample custom plugin for the Vencord dev build. Logs to the console and can peek at messages.",
    authors: [{ name: "Matei02355", id: 0n }],
    settings,

    start() {
        if (settings.store.greetOnStart) {
            logger.info("Hello from your custom plugin! Edit src/userplugins/helloPhoenixDev/index.ts and rebuild with pnpm watch.");
        }
        if (settings.store.shout) {
            FluxDispatcher.addInterceptor((e: any) => {
                if (e.type === "MESSAGE_CREATE") {
                    logger.info("Message:", String(e.message?.content ?? "").slice(0, 80));
                }
                return false; // never block the original event
            });
        }
    },

    stop() {
        logger.info("HelloPhoenixDev stopped.");
    }
});
