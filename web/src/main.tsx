import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { newQueryClient } from "@/api/queries";
import { App, newRouter } from "@/app/App";
import "@/styles/index.css";

const container = document.getElementById("root");
if (container) {
  createRoot(container).render(
    <StrictMode>
      <App router={newRouter()} client={newQueryClient()} />
    </StrictMode>,
  );
}
