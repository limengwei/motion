import { defineConfig } from "vite";
import vue from "@vitejs/plugin-vue";
import wails from "@wailsio/runtime/plugins/vite";

// https://vitejs.dev/config/
export default defineConfig({
  server: {
    host: "127.0.0.1",
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
  },
  plugins: [{name: "motion-preview-fonts", configureServer(server) {
    server.middlewares.use("/motion/fonts/", (_req, res, next) => {
      res.setHeader("Access-Control-Allow-Origin", "*");
      next();
    });
  }}, vue(), wails("./bindings")],
});
