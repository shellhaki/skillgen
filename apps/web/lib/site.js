// Site-wide constants. The dashboard talks to the registry API only.
export const SITE = {
  name: 'skillgen',
  tagline: 'Read a codebase once, turn it into agent skills.',
  description:
    'Skills live in a registry, stay fresh through diff-only regeneration, ' +
    'and reach agents as tiny stubs that fetch the latest version on demand.',
};

export function registryBase() {
  return (
    process.env.NEXT_PUBLIC_REGISTRY_URL ?? 'http://127.0.0.1:18714'
  ).replace(/\/$/, '');
}

export function deliveryBase() {
  return (
    process.env.NEXT_PUBLIC_DELIVERY_URL ?? registryBase()
  ).replace(/\/$/, '');
}

export const NAV = [
  { href: '/', label: 'Home' },
  { href: '/dashboard', label: 'Dashboard' },
  { href: '/docs', label: 'Docs' },
];
