import {
  ClerkProvider,
  useAuth,
  useClerk,
  useSSO,
} from '@clerk/clerk-expo';
import { tokenCache } from '@clerk/clerk-expo/token-cache';
import type { OAuthStrategy } from '@clerk/types';
import { createContext, useCallback, useContext, useMemo, useState } from 'react';
import type { PropsWithChildren } from 'react';

import type { TokenProvider } from './session';

type AuthContextValue = {
  isConfigured: boolean;
  isLoaded: boolean;
  isSignedIn: boolean;
  getToken: TokenProvider;
  signInWithProvider: (strategy: Extract<OAuthStrategy, 'oauth_google' | 'oauth_apple'>) => Promise<void>;
  signOut: () => Promise<void>;
  error: string | null;
};

const unavailableAuth: AuthContextValue = {
  isConfigured: false,
  isLoaded: true,
  isSignedIn: false,
  getToken: async () => null,
  signInWithProvider: async () => {
    throw new Error('Clerk publishable key is not configured');
  },
  signOut: async () => undefined,
  error: null,
};

const AuthContext = createContext<AuthContextValue>(unavailableAuth);

function ClerkAuthBridge({ children }: PropsWithChildren) {
  const { getToken: getClerkToken, isLoaded, isSignedIn } = useAuth();
  const { signOut: clerkSignOut } = useClerk();
  const { startSSOFlow } = useSSO();
  const [error, setError] = useState<string | null>(null);

  const getToken = useCallback<TokenProvider>(
    () => getClerkToken(),
    [getClerkToken],
  );

  const signInWithProvider = useCallback(
    async (strategy: Extract<OAuthStrategy, 'oauth_google' | 'oauth_apple'>) => {
      setError(null);
      try {
        const { createdSessionId, setActive } = await startSSOFlow({ strategy });
        if (!createdSessionId || !setActive) {
          throw new Error('provider sign-in did not create a session');
        }
        await setActive({ session: createdSessionId });
      } catch (cause) {
        setError(cause instanceof Error ? cause.message : 'provider sign-in failed');
        throw cause;
      }
    },
    [startSSOFlow],
  );

  const signOut = useCallback(async () => {
    setError(null);
    await clerkSignOut();
  }, [clerkSignOut]);

  const value = useMemo<AuthContextValue>(
    () => ({
      isConfigured: true,
      isLoaded,
      isSignedIn: Boolean(isSignedIn),
      getToken,
      signInWithProvider,
      signOut,
      error,
    }),
    [error, getToken, isLoaded, isSignedIn, signInWithProvider, signOut],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function AuthProvider({
  children,
  publishableKey,
}: PropsWithChildren<{ publishableKey?: string }>) {
  if (!publishableKey) {
    return <AuthContext.Provider value={unavailableAuth}>{children}</AuthContext.Provider>;
  }

  return (
    <ClerkProvider publishableKey={publishableKey} tokenCache={tokenCache}>
      <ClerkAuthBridge>{children}</ClerkAuthBridge>
    </ClerkProvider>
  );
}

export function useAppAuth(): AuthContextValue {
  return useContext(AuthContext);
}
