import createFetchClient from "openapi-fetch";
import createClient from "openapi-react-query";
import type { paths } from "./api.gen";

// The browser never holds the token: the proxy in front adds it (ADR 0035).
export const fetchClient = createFetchClient<paths>({ baseUrl: "/" });
export const $api = createClient(fetchClient);
