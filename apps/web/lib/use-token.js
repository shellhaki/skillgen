'use client';
// Dashboard token storage: writes need `Authorization: Bearer <token>`.
// The token never leaves the browser except as that header to the registry.
import { useCallback, useEffect, useState } from 'react';

const KEY = 'skillgen.token';

export function loadToken() {
  if (typeof window === 'undefined') return '';
  try {
    return window.localStorage.getItem(KEY) ?? '';
  } catch {
    return '';
  }
}

export function useToken() {
  const [token, setTokenState] = useState('');
  useEffect(() => setTokenState(loadToken()), []);
  const setToken = useCallback((value) => {
    setTokenState(value);
    try {
      if (value) window.localStorage.setItem(KEY, value);
      else window.localStorage.removeItem(KEY);
    } catch {
      // storage unavailable; token still works for this session
    }
  }, []);
  return [token, setToken];
}

export function statusVariant(status) {
  switch (status) {
    case 'done':
      return 'success';
    case 'failed':
      return 'danger';
    case 'queued':
    case 'claimed':
      return 'info';
    default:
      return 'warning';
  }
}
