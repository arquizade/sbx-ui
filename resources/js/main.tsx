import { createInertiaApp } from "@inertiajs/react";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "../css/app.css";

const el = document.getElementById("root");
if (!el) throw new Error("#root missing from index.html");

// The dashboard is a single Inertia page: its tabs and data are managed by the
// React app, while the server owns the shell, routing and asset versioning.
void createInertiaApp({
  id: "root",
  resolve: async () => (await import("./pages/Dashboard")).default,
  setup({ el, App, props }) {
    createRoot(el).render(
      <StrictMode>
        <App {...props} />
      </StrictMode>,
    );
  },
  progress: { color: "#4ade80" },
});
