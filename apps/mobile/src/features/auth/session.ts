export type TokenProvider = () => Promise<string | null>;

export class UnauthenticatedError extends Error {
  constructor() {
    super('authentication required');
    this.name = 'UnauthenticatedError';
  }
}
