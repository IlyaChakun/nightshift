import "@radix-ui/themes/styles.css";
import "./app.css";
import { Theme } from "@radix-ui/themes";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { RouterProvider } from "@tanstack/react-router";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { router } from "./router";

// The open screen polls every 30 seconds; the default of not refetching in a hidden tab stays on.
const queryClient = new QueryClient({
  defaultOptions: { queries: { refetchInterval: 30_000, refetchIntervalInBackground: false, retry: 1 } },
});

const root = document.getElementById("root");
if (root) {
  createRoot(root).render(
    <StrictMode>
      <QueryClientProvider client={queryClient}>
        <Theme accentColor="indigo" grayColor="slate" appearance="inherit">
          <RouterProvider router={router} />
        </Theme>
      </QueryClientProvider>
    </StrictMode>,
  );
}
