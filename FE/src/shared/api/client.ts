import { ApiError, type Fault } from "./errors";

export async function api<T>(
  path: string,
  body?: unknown,
  signal?: AbortSignal,
  method?: "POST" | "PUT" | "PATCH" | "DELETE",
): Promise<T> {
  const response = await fetch(`/api/${path}`, {
    method: method ?? (body === undefined ? "GET" : "POST"),
    credentials: "same-origin",
    headers:
      body === undefined
        ? undefined
        : {
            "Content-Type":
              body instanceof Blob ? body.type : "application/json",
          },
    body:
      body === undefined
        ? undefined
        : body instanceof Blob
          ? body
          : JSON.stringify(body),
    signal,
  });
  const envelope = (await response.json()) as { data: T; error?: Fault };
  if (!response.ok) throw new ApiError(envelope.error!);
  return envelope.data;
}
