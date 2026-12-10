import type { Service } from "../services/types";

export const legacyCampusServiceId = "campus";

export function isTaskServiceEnabled(services: Service[], serviceId: string) {
  if (serviceId === legacyCampusServiceId) {
    return services.length > 0 && services.every((service) => service.enabled);
  }
  return services.some(
    (service) => service.id === serviceId && service.enabled,
  );
}
