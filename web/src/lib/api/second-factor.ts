import { apiClient } from "@/lib/api-client";

/** The three second-factor calls of the admin area (`/v1/admin/second-factor/*`), typed from the contract. */
export function enrolSecondFactor(): ReturnType<typeof apiClient.request<"/v1/admin/second-factor/enrol", "post">> {
  return apiClient.request("/v1/admin/second-factor/enrol", "post");
}

export function confirmSecondFactor(code: string): Promise<undefined> {
  return apiClient.request("/v1/admin/second-factor/confirm", "post", { body: { code } });
}

export function verifySecondFactor(code: string): Promise<undefined> {
  return apiClient.request("/v1/admin/second-factor/verify", "post", { body: { code } });
}
