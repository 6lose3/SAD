export type Fault = { code: string; message: string; requestId?: string };
export class ApiError extends Error {
  constructor(public fault: Fault) {
    super(fault.message);
  }
}
